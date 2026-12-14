package data

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/redis/go-redis/v9"
)

type fakeAccountRPMRedis struct {
	mu      sync.Mutex
	events  map[string]map[string]int64
	evalErr error
}

func newFakeAccountRPMRedis() *fakeAccountRPMRedis {
	return &fakeAccountRPMRedis{events: make(map[string]map[string]int64)}
}

func (f *fakeAccountRPMRedis) Eval(_ context.Context, _ string, keys []string, args ...any) *redis.Cmd {
	if f.evalErr != nil {
		return redis.NewCmdResult(int64(0), f.evalErr)
	}
	key := keys[0]
	cutoff := toInt64(args[0])
	limit := toInt64(args[1])
	now := toInt64(args[2])
	member, _ := args[3].(string)

	f.mu.Lock()
	defer f.mu.Unlock()
	accountEvents := f.events[key]
	if accountEvents == nil {
		accountEvents = make(map[string]int64)
		f.events[key] = accountEvents
	}
	for m, ts := range accountEvents {
		if ts <= cutoff {
			delete(accountEvents, m)
		}
	}
	if int64(len(accountEvents)) >= limit {
		return redis.NewCmdResult(int64(0), nil)
	}
	accountEvents[member] = now
	return redis.NewCmdResult(int64(1), nil)
}

func TestRedisAccountRPMLimiter_SharedAcrossInstances(t *testing.T) {
	store := newFakeAccountRPMRedis()
	replicaA := newRedisAccountRPMLimiter(store, "a")
	replicaB := newRedisAccountRPMLimiter(store, "b")

	if !replicaA.TryAcquire(context.Background(), 42, 1) {
		t.Fatal("first replica should acquire the only rpm slot")
	}
	if replicaB.TryAcquire(context.Background(), 42, 1) {
		t.Fatal("second replica must observe the shared Redis rpm limit")
	}
}

func TestRedisUserRPMLimiter_SeparateKeyspaceFromAccountRPM(t *testing.T) {
	store := newFakeAccountRPMRedis()
	accountLimiter := newRedisRPMLimiter(store, accountRPMKeyPrefix, "account")
	userLimiter := newRedisRPMLimiter(store, userRPMKeyPrefix, "user")

	if !accountLimiter.TryAcquire(context.Background(), 42, 1) {
		t.Fatal("account rpm acquire should succeed")
	}
	if !userLimiter.TryAcquire(context.Background(), 42, 1) {
		t.Fatal("user rpm with the same numeric id must use a separate keyspace")
	}
}

func TestRedisAccountRPMLimiter_FallsBackToMemoryOnAcquireError(t *testing.T) {
	store := newFakeAccountRPMRedis()
	store.evalErr = errors.New("redis unavailable")
	limiter := newRedisAccountRPMLimiter(store, "a")

	if !limiter.TryAcquire(context.Background(), 7, 1) {
		t.Fatal("first fallback memory acquire should succeed")
	}
	if limiter.TryAcquire(context.Background(), 7, 1) {
		t.Fatal("fallback memory limiter should still enforce the account rpm limit")
	}
}

func TestNewRedisAccountRPMLimiter_NilClient(t *testing.T) {
	if l := NewRedisAccountRPMLimiter(nil); l != nil {
		t.Fatalf("NewRedisAccountRPMLimiter(nil) = %v, want nil", l)
	}
}

// TestRedisAccountRPMLimiter_MultiReplicaFailOpenExceedsCap is the M8 (RPM
// half) regression, mirroring the concurrency-limiter fail-open test: with
// Redis down each replica's RPM budget is enforced locally (per-replica), so
// the global budget is N × limit. The assertion pins the documented trade-off
// so a future replica-count-aware cap must update it deliberately.
func TestRedisAccountRPMLimiter_MultiReplicaFailOpenExceedsCap(t *testing.T) {
	store := newFakeAccountRPMRedis()
	store.evalErr = errors.New("redis unavailable")

	replicaA := newRedisAccountRPMLimiter(store, "a")
	replicaB := newRedisAccountRPMLimiter(store, "b")

	if !replicaA.TryAcquire(context.Background(), 7, 1) {
		t.Fatal("replica A fallback acquire should succeed")
	}
	if !replicaB.TryAcquire(context.Background(), 7, 1) {
		t.Fatal("replica B fallback acquire must also succeed (per-replica fail-open)")
	}
	// Each replica still enforces its own budget locally.
	if replicaA.TryAcquire(context.Background(), 7, 1) {
		t.Fatal("replica A local fallback must still enforce rpm limit=1")
	}
	if replicaB.TryAcquire(context.Background(), 7, 1) {
		t.Fatal("replica B local fallback must still enforce rpm limit=1")
	}

	// Recovery: the shared Redis budget is authoritative again.
	store.evalErr = nil
	if !replicaA.TryAcquire(context.Background(), 8, 1) {
		t.Fatal("replica A should acquire via Redis after recovery")
	}
	if replicaB.TryAcquire(context.Background(), 8, 1) {
		t.Fatal("replica B must observe the shared Redis budget after recovery")
	}
}
