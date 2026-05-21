// income-analyzer — второй агент в цепочке кредитного скоринга.
// Подписан на subject "scoring.income", считает PTI/DTI, оценивает
// стабильность дохода и публикует результат в "scoring.risk.request".
//
// "scoring.risk.request" — это subject для аукциона: оркестратор соберёт
// ставки от риск-оценщиков и выберет одного. Сам income-analyzer
// аукцион не реализует, а просто публикует заявку с обогащением.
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

	"github.com/sagapov/lab13/income-analyzer/internal/income"
	"github.com/sagapov/lab13/income-analyzer/internal/model"
	"github.com/sagapov/lab13/income-analyzer/internal/tracing"
)

const (
	subjectIn  = "scoring.income"
	subjectOut = "scoring.risk.request"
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

	shutdown, err := tracing.Setup(ctx, "income-analyzer")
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
		agentID = "income-1"
	}

	var processed atomic.Int64
	go heartbeat(ctx, nc, agentID, &processed)

	tr := tracing.Tracer("income-analyzer")
	prop := propagation.TraceContext{}

	sub, err := nc.QueueSubscribe(subjectIn, "income-analyzer", func(m *nats.Msg) {
		var env envelope
		if err := json.Unmarshal(m.Data, &env); err != nil {
			logger.Error("decode envelope", "err", err)
			return
		}

		msgCtx := prop.Extract(context.Background(), env.Carrier)
		msgCtx, span := tr.Start(msgCtx, "income-analyzer.process")
		span.SetAttributes(
			attribute.String("task.id", env.Payload.TaskID),
			attribute.String("client.id", env.Payload.Client.ID),
		)

		out := income.Analyze(env.Payload)
		span.SetAttributes(
			attribute.Float64("income.pti", out.IncomeAnalysis.PTI),
			attribute.Float64("income.dti", out.IncomeAnalysis.DTI),
			attribute.String("income.stability", out.IncomeAnalysis.IncomeStability),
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
			logger.Info("income analysed",
				"task_id", out.TaskID,
				"pti", out.IncomeAnalysis.PTI,
				"dti", out.IncomeAnalysis.DTI,
				"stability", out.IncomeAnalysis.IncomeStability)
		}
		span.End()
	})
	if err != nil {
		logger.Error("subscribe", "err", err)
		os.Exit(1)
	}
	defer func() { _ = sub.Drain() }()

	logger.Info("income-analyzer ready",
		"agent_id", agentID, "subject", subjectIn)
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
				"role":      "income-analyzer",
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
