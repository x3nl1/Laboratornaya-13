package state

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// memStore — in-memory заглушка, реализующая Store.
// Используется только в тестах: проверяем, что код, написанный
// против интерфейса, ведёт себя одинаково при любом backend'e.
type memStore struct {
	mu        sync.Mutex
	processed int64
	load      int
	cache     map[string]float64
}

func newMem() *memStore { return &memStore{cache: map[string]float64{}} }

func (m *memStore) IncProcessed(_ context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.processed++
	return m.processed, nil
}
func (m *memStore) GetProcessed(_ context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.processed, nil
}
func (m *memStore) SetLoad(_ context.Context, load int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.load = load
	return nil
}
func (m *memStore) GetLoad(_ context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.load, nil
}
func (m *memStore) CacheScore(_ context.Context, taskID string, score float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cache[taskID] = score
	return nil
}
func (m *memStore) LookupScore(_ context.Context, taskID string) (float64, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.cache[taskID]
	return v, ok, nil
}
func (m *memStore) Ping(_ context.Context) error { return nil }
func (m *memStore) Close() error                 { return nil }

// Гарантируем, что заглушка реально удовлетворяет интерфейсу.
var _ Store = (*memStore)(nil)

func TestMemStore_IncProcessedIsMonotonic(t *testing.T) {
	s := newMem()
	ctx := context.Background()
	for i := int64(1); i <= 5; i++ {
		got, err := s.IncProcessed(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if got != i {
			t.Fatalf("got %d, want %d", got, i)
		}
	}
}

func TestMemStore_LoadRoundTrip(t *testing.T) {
	s := newMem()
	ctx := context.Background()
	if err := s.SetLoad(ctx, 7); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetLoad(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got != 7 {
		t.Fatalf("got load=%d, want 7", got)
	}
}

func TestMemStore_CacheLookup(t *testing.T) {
	s := newMem()
	ctx := context.Background()

	if _, ok, _ := s.LookupScore(ctx, "missing"); ok {
		t.Fatal("expected miss for missing key")
	}

	if err := s.CacheScore(ctx, "t-1", 0.42); err != nil {
		t.Fatal(err)
	}
	score, ok, err := s.LookupScore(ctx, "t-1")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || score != 0.42 {
		t.Fatalf("got score=%v ok=%v, want 0.42 true", score, ok)
	}
}

// Контракт-тест на параллелизм: счётчик не должен терять инкременты.
func TestMemStore_ConcurrentInc(t *testing.T) {
	s := newMem()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	const N = 100
	var wg sync.WaitGroup
	wg.Add(N)
	for i := 0; i < N; i++ {
		go func() {
			defer wg.Done()
			if _, err := s.IncProcessed(ctx); err != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("inc: %v", err)
			}
		}()
	}
	wg.Wait()
	got, _ := s.GetProcessed(ctx)
	if got != N {
		t.Fatalf("got %d, want %d", got, N)
	}
}
