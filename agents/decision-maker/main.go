// decision-maker — четвёртый агент в цепочке. Принимает решение
// (approved / rejected / manual_review), считает ставку и сумму.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"

	"github.com/sagapov/lab13/decision-maker/internal/decision"
	"github.com/sagapov/lab13/decision-maker/internal/model"
	"github.com/sagapov/lab13/decision-maker/internal/tracing"
)

const (
	subjectIn  = "scoring.decision"
	subjectOut = "scoring.explain"
	subjectHB  = "agent.heartbeat"
)

type envelope struct {
	Carrier propagation.MapCarrier `json:"carrier"`
	Payload model.Application      `json:"payload"`
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	ctx, cancel := signal.NotifyContext(context.Background(),
		syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	shutdown, err := tracing.Setup(ctx, "decision-maker")
	if err != nil {
		logger.Error("init tracing", "err", err)
	} else {
		defer func() {
			ctx, c := context.WithTimeout(context.Background(), 3*time.Second)
			defer c()
			_ = shutdown(ctx)
		}()
	}

	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		natsURL = nats.DefaultURL
	}
	nc, err := nats.Connect(natsURL,
		nats.MaxReconnects(-1),
		nats.ReconnectWait(2*time.Second),
	)
	if err != nil {
		logger.Error("nats connect", "err", err)
		os.Exit(1)
	}
	defer nc.Close()
	logger.Info("connected to NATS", "url", natsURL)

	agentID := os.Getenv("AGENT_ID")
	if agentID == "" {
		agentID = "decision-1"
	}

	var processed atomic.Int64
	go heartbeat(ctx, nc, agentID, &processed)

	tr := tracing.Tracer("decision-maker")
	prop := propagation.TraceContext{}

	sub, err := nc.QueueSubscribe(subjectIn, "decision-maker", func(m *nats.Msg) {
		var env envelope
		if err := json.Unmarshal(m.Data, &env); err != nil {
			logger.Error("decode envelope", "err", err)
			return
		}

		msgCtx := prop.Extract(context.Background(), env.Carrier)
		msgCtx, span := tr.Start(msgCtx, "decision-maker.process")
		span.SetAttributes(
			attribute.String("task.id", env.Payload.TaskID),
			attribute.Float64("risk.score", env.Payload.Risk.Score),
		)

		out := decision.Apply(env.Payload)
		span.SetAttributes(
			attribute.String("decision.outcome", out.Decision.Outcome),
			attribute.Float64("decision.amount", out.Decision.ApprovedAmount),
		)

		nextCarrier := propagation.MapCarrier{}
		prop.Inject(msgCtx, nextCarrier)
		nextEnv := envelope{Carrier: nextCarrier, Payload: out}
		data, _ := json.Marshal(nextEnv)
		if err := nc.Publish(subjectOut, data); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			logger.Error("publish next", "err", err)
		} else {
			processed.Add(1)
			logger.Info("decision made",
				"task_id", out.TaskID,
				"outcome", out.Decision.Outcome,
				"amount", out.Decision.ApprovedAmount,
				"rate", out.Decision.InterestRate)
		}
		span.End()
	})
	if err != nil {
		logger.Error("subscribe", "err", err)
		os.Exit(1)
	}
	defer func() { _ = sub.Drain() }()

	logger.Info("decision-maker ready", "agent_id", agentID, "subject", subjectIn)
	<-ctx.Done()
	logger.Info("shutting down")
}

func heartbeat(ctx context.Context, nc *nats.Conn, agentID string, counter *atomic.Int64) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			hb := map[string]any{
				"agent_id":  agentID,
				"role":      "decision-maker",
				"processed": counter.Load(),
				"ts":        time.Now().Unix(),
			}
			data, _ := json.Marshal(hb)
			if err := nc.Publish(subjectHB, data); err != nil &&
				!errors.Is(err, nats.ErrConnectionClosed) {
				slog.Warn("heartbeat publish", "err", err)
			}
		}
	}
}
