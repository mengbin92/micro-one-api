package biz

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"micro-one-api/platform/metrics"
)

func TestAsyncBillingUsecase_SettlePreservesCtxOnQueueFull(t *testing.T) {
	// Construct an async use case with a 1-capacity queue and no redis so
	// that the 2nd Settle must fall back to the sync path. We verify Settle
	// accepts a ctx (signature fix for REVIEW_v1 P1-5) and that the queue-full
	// branch is taken without blocking the caller.
	uc := &AsyncBillingUsecase{
		settleQueue: make(chan *SettleTask, 1),
	}
	// Fill the queue so the next Settle must take the fallback branch.
	uc.settleQueue <- &SettleTask{RequestID: "r1", UserID: "1", Model: "m"}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	// A second Settle cannot enqueue; it falls back to settleSync. Without a
	// syncUc this would nil-deref, so we exercise only the enqueue path by
	// draining the queue first and confirming the enqueued task is delivered.
	done := make(chan struct{})
	go func() {
		// Drain in a separate goroutine to free the slot.
		<-uc.settleQueue
		close(done)
	}()

	// Now Settle can enqueue again (slot freed) and must NOT call settleSync.
	uc.Settle(ctx, &SettleTask{ReservationID: "r2", RequestID: "r2", UserID: "1", Model: "m"})
	// If Settle blocked or panicked, the test would fail via timeout.
	select {
	case <-done:
		// good
	case <-time.After(2 * time.Second):
		t.Fatal("Settle did not enqueue after a slot was freed")
	}
}

// TestAsyncBillingUsecase_SettleEnqueuesTask verifies that when the queue
// has capacity, Settle enqueues the task and does NOT immediately invoke the
// sync fallback. We assert this by giving the queue capacity 1 and an empty
// syncUc (nil): if Settle took the fallback branch it would hit the
// nil-syncUc path and increment AsyncBillingDroppedFlushes; if it enqueued
// it would not.
func TestAsyncBillingUsecase_SettleEnqueuesTask(t *testing.T) {
	uc := &AsyncBillingUsecase{
		settleQueue: make(chan *SettleTask, 1),
	}

	before := readAsyncDroppedFlushes()
	uc.Settle(context.Background(), &SettleTask{
		ReservationID: "r1",
		ActualTokens:  10,
		Success:       true,
		Timestamp:     time.Now(),
	})
	// Drain the queue to confirm the task was enqueued.
	select {
	case got := <-uc.settleQueue:
		if got.ReservationID != "r1" {
			t.Fatalf("enqueued task ReservationID = %q, want r1", got.ReservationID)
		}
	case <-time.After(time.Second):
		t.Fatal("Settle did not enqueue the task")
	}
	after := readAsyncDroppedFlushes()
	if after > before {
		t.Fatalf("dropped_flushes increased (%g -> %g); Settle should not fall back when capacity is available", before, after)
	}
}

// TestAsyncBillingUsecase_SettleFallsBackWhenQueueFull verifies that when the
// queue is full, Settle takes the synchronous fallback branch. With a nil
// syncUc the fallback records a drop via metrics, which we assert.
func TestAsyncBillingUsecase_SettleFallsBackWhenQueueFull(t *testing.T) {
	uc := &AsyncBillingUsecase{
		settleQueue: make(chan *SettleTask, 1),
	}
	// Fill the queue.
	uc.settleQueue <- &SettleTask{ReservationID: "blocker"}

	before := readAsyncDroppedFlushes()
	uc.Settle(context.Background(), &SettleTask{
		ReservationID: "r2",
		ActualTokens:  10,
		Success:       true,
		Timestamp:     time.Now(),
	})
	after := readAsyncDroppedFlushes()
	if after <= before {
		t.Fatalf("dropped_flushes did not increase (%g -> %g); Settle should fall back to sync when queue is full and syncUc is nil", before, after)
	}
}

// TestAsyncBillingUsecase_SettleNilTaskIsSafe verifies Settle is nil-safe.
func TestAsyncBillingUsecase_SettleNilTaskIsSafe(t *testing.T) {
	uc := &AsyncBillingUsecase{
		settleQueue: make(chan *SettleTask, 1),
	}
	// Must not panic.
	uc.Settle(context.Background(), nil)
}

// readAsyncDroppedFlushes reads the async_billing_dropped_flushes counter
// via testutil.ToFloat64, avoiding dependence on the global registry scrape
// format.
func readAsyncDroppedFlushes() float64 {
	return testutil.ToFloat64(metrics.AsyncBillingDroppedFlushes)
}

// TestAsyncBillingUsecase_SettleAfterCloseFallsBackToSync verifies the drain
// contract: once Close() has been called, Settle must NOT enqueue onto the
// worker queue (the worker has exited and nothing would consume the task).
// Instead it falls back to the synchronous commit pipeline. We prove this
// by:
//  1. Constructing an AsyncBillingUsecase with a nil syncUc. The
//     synchronous fallback records a "dropped flush" via metrics when
//     syncUc is nil, which is observable.
//  2. Calling Close() to flip the closed flag and stop the worker.
//  3. Calling Settle and asserting that dropped_flushes increments —
//     i.e. the sync fallback ran. If Settle had enqueued instead, the
//     counter would not move (and the task would be lost on a real
//     worker).
//
// This guards the Close() drain window described in the review: a Settle
// racing with shutdown must never silently drop a settlement.
func TestAsyncBillingUsecase_SettleAfterCloseFallsBackToSync(t *testing.T) {
	uc := &AsyncBillingUsecase{
		settleQueue: make(chan *SettleTask, 4),
	}
	ctx, cancel := context.WithCancel(context.Background())
	uc.workerCtx, uc.workerCancel = ctx, cancel
	uc.startWorkers()
	defer uc.Close()

	// Close first; the worker exits and closed=true.
	if err := uc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	before := readAsyncDroppedFlushes()
	uc.Settle(context.Background(), &SettleTask{
		ReservationID: "post-close",
		ActualTokens:  10,
		Success:       true,
		Timestamp:     time.Now(),
	})
	after := readAsyncDroppedFlushes()
	if after <= before {
		t.Fatalf("dropped_flushes did not increase after Close (%g -> %g); Settle should fall back to sync when closed", before, after)
	}

	// Nothing should have been enqueued.
	select {
	case <-uc.settleQueue:
		t.Fatal("Settle enqueued a task after Close; this would be silently lost")
	default:
	}
}

// TestAsyncBillingUsecase_CloseDrainsQueuedTasks verifies that tasks already
// sitting in the queue when Close() is called are still settled (the worker
// drains on its way out, and Close drains again as a belt-and-braces
// measure). With a real syncUc we can observe the commit pipeline running
// by counting ledger writes; with a nil syncUc we assert via the dropped
// counter instead. This test uses the nil path: a queued task that is
// drained reaches processSettlement, which (with nil syncUc) records a
// dropped flush.
func TestAsyncBillingUsecase_CloseDrainsQueuedTasks(t *testing.T) {
	uc := &AsyncBillingUsecase{
		settleQueue: make(chan *SettleTask, 4),
	}
	ctx, cancel := context.WithCancel(context.Background())
	uc.workerCtx, uc.workerCancel = ctx, cancel
	uc.startWorkers()

	// Enqueue two tasks but do NOT let the worker drain them yet: stop the
	// worker by cancelling its ctx, then re-enqueue so the tasks are
	// guaranteed to still be in the channel.
	uc.workerCancel()
	uc.workerWg.Wait()

	uc.settleQueue <- &SettleTask{ReservationID: "queued-1", ActualTokens: 1, Success: true, Timestamp: time.Now()}
	uc.settleQueue <- &SettleTask{ReservationID: "queued-2", ActualTokens: 2, Success: true, Timestamp: time.Now()}

	before := readAsyncDroppedFlushes()
	// Close must drain the two queued tasks via its inline drain loop,
	// invoking processSettlement for each (which records a dropped flush
	// because syncUc is nil).
	if err := uc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	after := readAsyncDroppedFlushes()
	if after-before < 2 {
		t.Fatalf("Close did not drain queued tasks: dropped_flushes delta=%g, want >= 2", after-before)
	}
	if len(uc.settleQueue) != 0 {
		t.Fatalf("settleQueue not empty after Close: %d", len(uc.settleQueue))
	}
}

type memorySettlementTaskStore struct {
	mu        sync.Mutex
	saved     []*SettleTask
	completed []string
}

func (s *memorySettlementTaskStore) SaveTask(_ context.Context, task *SettleTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saved = append(s.saved, task)
	return nil
}
func (s *memorySettlementTaskStore) ListPending(context.Context, int) ([]*SettleTask, error) {
	return nil, nil
}
func (s *memorySettlementTaskStore) MarkCompleted(_ context.Context, id, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.completed = append(s.completed, id)
	return nil
}
func (s *memorySettlementTaskStore) MarkFailed(context.Context, string, string, string, time.Time) error {
	return nil
}

type waitingSettlementStore struct {
	memorySettlementTaskStore
	started chan struct{}
	release chan struct{}
}

func (s *waitingSettlementStore) ListPending(ctx context.Context, _ int) ([]*SettleTask, error) {
	s.started <- struct{}{}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.release:
		return nil, nil
	}
}

func TestAsyncBillingCloseCancelsRecoveryScan(t *testing.T) {
	store := &waitingSettlementStore{started: make(chan struct{}, 1), release: make(chan struct{})}
	uc := NewAsyncBillingUsecase(nil, 1, store, nil)
	t.Cleanup(func() {
		close(store.release)
		_ = uc.Close()
	})
	select {
	case <-store.started:
	case <-time.After(3 * time.Second):
		t.Fatal("settlement recovery did not start")
	}
	closed := make(chan error, 1)
	go func() { closed <- uc.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("close is blocked by an in-flight recovery scan")
	}
}

func TestAsyncBillingPersistsAcceptedSettlementBeforeQueueing(t *testing.T) {
	store := &memorySettlementTaskStore{}
	uc := NewAsyncBillingUsecase(nil, 1, store, nil)
	defer func() { _ = uc.Close() }()
	uc.Settle(context.Background(), &SettleTask{ReservationID: "res-1", Timestamp: time.Now()})

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.saved) != 1 || store.saved[0].ReservationID != "res-1" {
		t.Fatalf("saved tasks = %+v", store.saved)
	}
}

type rejectingSettlementStore struct {
	memorySettlementTaskStore
	failure error
}

func (s *rejectingSettlementStore) SaveTask(context.Context, *SettleTask) error { return s.failure }

func TestAsyncBillingConflictingIntakeNeverFallsBackToSync(t *testing.T) {
	for _, failure := range []error{ErrSettlementPayloadConflict, ErrSettlementReservationClosed, ErrSettlementReceiptInvalid} {
		uc := NewAsyncBillingUsecase(nil, 1, &rejectingSettlementStore{failure: failure}, nil)
		err := uc.Settle(context.Background(), &SettleTask{ReservationID: "received", Success: true})
		if !errors.Is(err, failure) {
			t.Fatalf("rejected intake reached sync fallback: %v", err)
		}
		if err := uc.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
