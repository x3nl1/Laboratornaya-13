// risk-evaluator — третий агент в цепочке. Считает риск, хранит счётчики
// и кэш в Redis, участвует в аукционе за задачу.
//
// Subjects:
//   - auction.bid.req                — broadcast: оркестратор запрашивает ставку;
//   - auction.bid.resp.<task_id>     — агент отвечает ставкой;
//   - scoring.risk.<evaluator_id>    — победитель получает заявку на обработку;
//   - scoring.decision               — публикуется готовая оценка;
//   - agent.heartbeat                — периодические сигналы для дашборда.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"

	"github.com/sagapov/lab13/risk-evaluator/internal/model"
	"github.com/sagapov/lab13/risk-evaluator/internal/risk"
	"github.com/sagapov/lab13/risk-evaluator/internal/state"
	"github.com/sagapov/lab13/risk-evaluator/internal/tracing"
)

const (
	subjectBidReq   = "auction.bid.req"
	subjectBidResp  = "auction.bid.resp"
	subjectRiskBase = "scoring.risk"
	subjectOut      = "scoring.decision"
	subjectHB       = "agent.heartbeat"
)

type envelope struct {
	Carrier propagation.MapCarrier `json:"carrier"`
	Payload model.Application      `json:"payload"`
}

// bidRequest — оркестратор шлёт сюда задачу для оценки её агентами.
type bidRequest struct {
	TaskID string `json:"task_id"`
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	ctx, cancel := signal.NotifyContext(context.Background(),
		syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	agentID := os.Getenv("AGENT_ID")
	if agentID == "" {
		// Если нет — генерим по hostname (Docker дает уникальное имя контейнера).
		hn, _ := os.Hostname()
		agentID = "risk-" + hn
	}
	skill, _ := strconv.ParseFloat(os.Getenv("SKILL"), 64)
	if skill <= 0 {
		skill = 0.8
	}

	shutdown, err := tracing.Setup(ctx, "risk-evaluator")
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

	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "localhost:6379"
	}
	store := state.New(redisURL, agentID)
	defer store.Close()

	if err := store.Ping(ctx); err != nil {
		logger.Warn("redis ping failed; continuing without persistence",
			"err", err)
	} else {
		// Восстанавливаем счётчик при старте.
		if v, err := store.GetProcessed(ctx); err == nil {
			logger.Info("restored state from redis",
				"agent_id", agentID, "processed", v)
		}
	}

	// inFlight — текущая нагрузка для аукциона.
	var inFlight atomic.Int64
	var processed atomic.Int64

	go heartbeat(ctx, nc, agentID, &processed, &inFlight)

	tr := tracing.Tracer("risk-evaluator")
	prop := propagation.TraceContext{}

	// 1. Подписка на запрос ставки от оркестратора.
	bidSub, err := nc.Subscribe(subjectBidReq, func(m *nats.Msg) {
		var req bidRequest
		if err := json.Unmarshal(m.Data, &req); err != nil {
			logger.Error("decode bid req", "err", err)
			return
		}
		bid := risk.MakeBid(req.TaskID, agentID, skill, int(inFlight.Load()))
		data, _ := json.Marshal(bid)
		respSubject := fmt.Sprintf("%s.%s", subjectBidResp, req.TaskID)
		if err := nc.Publish(respSubject, data); err != nil {
			logger.Error("publish bid", "err", err)
			return
		}
		logger.Info("bid sent",
			"task_id", req.TaskID,
			"cost", bid.Cost,
			"load", bid.Load,
			"available", bid.Available)
	})
	if err != nil {
		logger.Error("subscribe bid", "err", err)
		os.Exit(1)
	}
	defer func() { _ = bidSub.Drain() }()

	// 2. Подписка на персональный subject — победитель аукциона получает задачу.
	personalSubject := fmt.Sprintf("%s.%s", subjectRiskBase, agentID)
	taskSub, err := nc.Subscribe(personalSubject, func(m *nats.Msg) {
		inFlight.Add(1)
		_ = store.SetLoad(ctx, int(inFlight.Load()))
		defer func() {
			inFlight.Add(-1)
			_ = store.SetLoad(ctx, int(inFlight.Load()))
		}()

		var env envelope
		if err := json.Unmarshal(m.Data, &env); err != nil {
			logger.Error("decode envelope", "err", err)
			return
		}

		msgCtx := prop.Extract(context.Background(), env.Carrier)
		msgCtx, span := tr.Start(msgCtx, "risk-evaluator.process")
		span.SetAttributes(
			attribute.String("task.id", env.Payload.TaskID),
			attribute.String("agent.id", agentID),
		)

		// Сначала смотрим в кэш — если задача уже считалась, вернём результат.
		if cached, ok, err := store.LookupScore(msgCtx, env.Payload.TaskID); err == nil && ok {
			env.Payload.Risk = model.Risk{
				Score:       cached,
				EvaluatorID: agentID,
				Factors:     []string{"from_cache"},
			}
			span.SetAttributes(attribute.Bool("cache.hit", true))
			logger.Info("cache hit", "task_id", env.Payload.TaskID)
		} else {
			out := risk.Apply(env.Payload, agentID)
			env.Payload = out
			_ = store.CacheScore(msgCtx, out.TaskID, out.Risk.Score)
			span.SetAttributes(attribute.Float64("risk.score", out.Risk.Score))
		}

		if cnt, err := store.IncProcessed(msgCtx); err == nil {
			processed.Store(cnt)
		} else {
			processed.Add(1)
		}

		nextCarrier := propagation.MapCarrier{}
		prop.Inject(msgCtx, nextCarrier)
		nextEnv := envelope{Carrier: nextCarrier, Payload: env.Payload}
		data, _ := json.Marshal(nextEnv)
		if err := nc.Publish(subjectOut, data); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			logger.Error("publish next", "err", err)
		} else {
			logger.Info("risk evaluated",
				"task_id", env.Payload.TaskID,
				"score", env.Payload.Risk.Score,
				"factors", env.Payload.Risk.Factors)
		}
		span.End()
	})
	if err != nil {
		logger.Error("subscribe personal", "err", err)
		os.Exit(1)
	}
	defer func() { _ = taskSub.Drain() }()

	logger.Info("risk-evaluator ready",
		"agent_id", agentID, "skill", skill,
		"task_subject", personalSubject)
	<-ctx.Done()
	logger.Info("shutting down")
}

func heartbeat(ctx context.Context, nc *nats.Conn, agentID string,
	processed, inFlight *atomic.Int64) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			hb := map[string]any{
				"agent_id":  agentID,
				"role":      "risk-evaluator",
				"processed": processed.Load(),
				"in_flight": inFlight.Load(),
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
