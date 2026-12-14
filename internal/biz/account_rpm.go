package biz

import (
	"context"
	"errors"
	"micro-one-api/domain/requesttrace"
	"sync"
	"time"
)

// AccountRPMLimiter caps relay dispatch attempts per rolling minute for a
// subscription account. A non-positive limit means unlimited.
type AccountRPMLimiter interface {
	TryAcquire(ctx context.Context, accountID int64, limit int32) bool
}

type MemoryAccountRPMLimiter struct {
	mu     sync.Mutex
	events map[int64][]int64
	now    func() time.Time
}

func NewAccountRPMLimiter() *MemoryAccountRPMLimiter {
	return &MemoryAccountRPMLimiter{
		events: make(map[int64][]int64),
		now:    time.Now,
	}
}

func (l *MemoryAccountRPMLimiter) TryAcquire(ctx context.Context, accountID int64, limit int32) (admitted bool) {
	ctx, endTiming := requesttrace.Phase(ctx, "admission.check")
	defer func() {
		if admitted {
			endTiming(nil)
		} else {
			endTiming(errors.New("rejected"))
		}
	}()
	if l == nil || limit <= 0 || accountID <= 0 {
		return true
	}
	now := time.Now()
	if l.now != nil {
		now = l.now()
	}
	nowMs := now.UnixMilli()
	cutoff := now.Add(-time.Minute).UnixMilli()

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.events == nil {
		l.events = make(map[int64][]int64)
	}
	kept := pruneRPMEvents(l.events[accountID], cutoff)
	if len(kept) >= int(limit) {
		l.events[accountID] = kept
		return false
	}
	kept = append(kept, nowMs)
	l.events[accountID] = kept
	return true
}

func pruneRPMEvents(events []int64, cutoff int64) []int64 {
	idx := 0
	for idx < len(events) && events[idx] <= cutoff {
		idx++
	}
	if idx > 0 {
		copy(events, events[idx:])
		events = events[:len(events)-idx]
	}
	return events
}

var _ AccountRPMLimiter = (*MemoryAccountRPMLimiter)(nil)
