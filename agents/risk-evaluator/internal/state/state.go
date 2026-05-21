// Package state хранит метрики risk-evaluator в Redis:
//   - счётчик обработанных задач (per-agent),
//   - кэш последних оценок (taskID -> score),
//   - текущая нагрузка (для аукциона).
//
// При перезапуске агент восстанавливает счётчики из Redis.
package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Store — абстракция над Redis. Нужна, чтобы main был тестируем
// без поднятого редиса.
type Store interface {
	IncProcessed(ctx context.Context) (int64, error)
	GetProcessed(ctx context.Context) (int64, error)
	SetLoad(ctx context.Context, load int) error
	GetLoad(ctx context.Context) (int, error)
	CacheScore(ctx context.Context, taskID string, score float64) error
	LookupScore(ctx context.Context, taskID string) (float64, bool, error)
	Ping(ctx context.Context) error
	Close() error
}

// RedisStore — реальная реализация поверх go-redis.
type RedisStore struct {
	rdb     *redis.Client
	agentID string
}

// New создаёт RedisStore. addr формата "host:port".
func New(addr, agentID string) *RedisStore {
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	return &RedisStore{rdb: rdb, agentID: agentID}
}

func (s *RedisStore) keyProcessed() string { return fmt.Sprintf("risk:%s:processed", s.agentID) }
func (s *RedisStore) keyLoad() string      { return fmt.Sprintf("risk:%s:load", s.agentID) }
func (s *RedisStore) keyCache(t string) string {
	return fmt.Sprintf("risk:cache:%s", t)
}

// IncProcessed атомарно увеличивает счётчик обработанных задач.
func (s *RedisStore) IncProcessed(ctx context.Context) (int64, error) {
	return s.rdb.Incr(ctx, s.keyProcessed()).Result()
}

func (s *RedisStore) GetProcessed(ctx context.Context) (int64, error) {
	v, err := s.rdb.Get(ctx, s.keyProcessed()).Result()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(v, 10, 64)
}

func (s *RedisStore) SetLoad(ctx context.Context, load int) error {
	return s.rdb.Set(ctx, s.keyLoad(), load, time.Minute).Err()
}

func (s *RedisStore) GetLoad(ctx context.Context) (int, error) {
	v, err := s.rdb.Get(ctx, s.keyLoad()).Result()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(v)
}

// cachedScore — структура для JSON-сериализации в Redis.
type cachedScore struct {
	Score float64   `json:"score"`
	When  time.Time `json:"when"`
}

func (s *RedisStore) CacheScore(ctx context.Context, taskID string, score float64) error {
	data, err := json.Marshal(cachedScore{Score: score, When: time.Now().UTC()})
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, s.keyCache(taskID), data, 24*time.Hour).Err()
}

func (s *RedisStore) LookupScore(ctx context.Context, taskID string) (float64, bool, error) {
	raw, err := s.rdb.Get(ctx, s.keyCache(taskID)).Result()
	if errors.Is(err, redis.Nil) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	var c cachedScore
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return 0, false, err
	}
	return c.Score, true, nil
}

func (s *RedisStore) Ping(ctx context.Context) error { return s.rdb.Ping(ctx).Err() }
func (s *RedisStore) Close() error                   { return s.rdb.Close() }
