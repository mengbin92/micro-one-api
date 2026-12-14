package biz

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestAccountRPMLimiter_UnlimitedWhenLimitNonPositive(t *testing.T) {
	l := NewAccountRPMLimiter()
	for i := range 100 {
		if !l.TryAcquire(context.Background(), 7, 0) {
			t.Fatalf("limit=0 must be unlimited, acquire %d failed", i)
		}
	}
}

func TestAccountRPMLimiter_EnforcesRollingMinute(t *testing.T) {
	l := NewAccountRPMLimiter()
	now := time.Unix(1710000000, 0)
	l.now = func() time.Time { return now }

	if !l.TryAcquire(context.Background(), 42, 2) {
		t.Fatal("first request should pass")
	}
	if !l.TryAcquire(context.Background(), 42, 2) {
		t.Fatal("second request should pass")
	}
	if l.TryAcquire(context.Background(), 42, 2) {
		t.Fatal("third request in the same minute should be blocked")
	}
	now = now.Add(61 * time.Second)
	if !l.TryAcquire(context.Background(), 42, 2) {
		t.Fatal("window expiry should restore capacity")
	}
}

func TestAccountRPMLimiter_Concurrent(t *testing.T) {
	l := NewAccountRPMLimiter()
	const id, limit = int64(1), int32(4)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var granted int32
	for range 64 {
		wg.Go(func() {
			if l.TryAcquire(context.Background(), id, limit) {
				mu.Lock()
				granted++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if granted != limit {
		t.Fatalf("granted=%d, want %d", granted, limit)
	}
}
