// data-collector — первый агент в цепочке кредитного скоринга.
// Подписан на subject "scoring.collect", валидирует и обогащает заявку,
// публикует результат в "scoring.income".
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

	"github.com/sagapov/lab13/data-collector/internal/collector"
	"github.com/sagapov/lab13/data-collector/internal/model"
	"github.com/sagapov/lab13/data-collector/internal/tracing"
)

const (
	subjectIn  = "scoring.collect"
	subjectOut = "scoring.income"
	subjectHB  = "agent.heartbeat"
)

// envelope — обёртка для передачи trace-контекста через NATS.
// NATS-сообщение само не несёт OTEL-контекст, поэтому пропагируем его
// через заголовки (тут — через carrier-карту в JSON).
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

	shutdown, err := tracing.Setup(ctx, "data-collector")
	if err != nil {
		logger.Error("init tracing", "err", err)
		// Не падаем: трассировка опциональна.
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
		agentID = "collector-1"
	}

	var processed atomic.Int64
	go heartbeat(ctx, nc, agentID, &processed)

	tr := tracing.Tracer("data-collector")
	prop := propagation.TraceContext{}

	sub, err := nc.QueueSubscribe(subjectIn, "data-collector", func(m *nats.Msg) {
		var env envelope
		if err := json.Unmarshal(m.Data, &env); err != nil {
			logger.Error("decode envelope", "err", err)
			return
		}
		// Восстанавливаем trace-контекст из заголовков.
		msgCtx := prop.Extract(context.Background(), env.Carrier)
		msgCtx, span := tr.Start(msgCtx, "data-collector.process")
		span.SetAttributes(
			attribute.String("task.id", env.Payload.TaskID),
			attribute.String("client.id", env.Payload.Client.ID),
		)

		out, err := collector.Process(env.Payload)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			span.End()
			logger.Error("invalid application",
				"task_id", env.Payload.TaskID, "err", err)
			// Сообщаем оркестратору об ошибке.
			publishFailure(nc, env.Payload.TaskID, err.Error())
			return
		}

		// Пропагируем тот же контекст дальше.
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
			logger.Info("application enriched",
				"task_id", out.TaskID,
				"client_id", out.Client.ID,
				"blacklisted", out.Enrichment.Blacklisted)
		}
		span.End()
	})
	if err != nil {
		logger.Error("subscribe", "err", err)
		os.Exit(1)
	}
	defer func() { _ = sub.Drain() }()

	logger.Info("data-collector ready", "agent_id", agentID, "subject", subjectIn)
	<-ctx.Done()
	logger.Info("shutting down")
}

func publishFailure(nc *nats.Conn, taskID, reason string) {
	payload := map[string]any{
		"task_id": taskID,
		"stage":   "data-collector",
		"error":   reason,
	}
	data, _ := json.Marshal(payload)
	_ = nc.Publish("scoring.failed", data)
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
				"role":      "data-collector",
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
