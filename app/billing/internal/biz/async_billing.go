package biz

import (
	"context"
	"errors"
	"fmt"
	"micro-one-api/domain/requesttrace"
	"sync"
	"time"

	"go.uber.org/zap"

	applogger "micro-one-api/platform/logging"
	"micro-one-api/platform/metrics"
)

// AsyncBillingUsecase provides a non-blocking billing path.
// Accepted tasks are recovered from the durable task store.
type AsyncBillingUsecase struct {
	syncUc       *BillingUsecase  // Fallback to sync billing
	settleQueue  chan *SettleTask // async settlement queue
	workerWg     sync.WaitGroup
	workerCtx    context.Context
	workerCancel context.CancelFunc
	taskMu       sync.RWMutex
	closed       bool // Protected by taskMu during both enqueue and shutdown.
	taskStore    SettlementTaskStore
	reporter     SettlementSideEffectReporter
}

// SettleTask represents a settlement task to be processed asynchronously.
// The task carries the full commit inputs so the background worker can run
// the complete CommitQuotaWithUsageAndSplit pipeline (reservation lifecycle,
// wallet settlement, ledger, subscription usage) instead of writing raw
// ledger entries that would bypass the reservation state machine.
type SettleTask struct {
	Telemetry requesttrace.Carrier `json:"-"`
	ClaimID   string               `json:"-"`
	RequestID string
	// ReservationID is the authoritative key for the commit pipeline.
	ReservationID         string
	UserID                string
	Model                 string
	ChannelID             string
	SubscriptionAccountID int64
	ActualTokens          int64
	// Success mirrors CommitQuotaRequest.Success: false → release reservation.
	Success bool
	// Usage carries the per-request usage detail forwarded from the relay.
	Usage                    LedgerUsage
	Cost                     int64
	Timestamp                time.Time
	SettlementReceiptVersion int32  `json:",omitempty"`
	SettlementEventID        string `json:",omitempty"`
	SettlementPayloadDigest  string `json:",omitempty"`
	AcceptedPayloadDigest    string `json:",omitempty"`
}

// SettlementTaskStore is the durable recovery boundary for async settlement.
type SettlementTaskStore interface {
	SaveTask(context.Context, *SettleTask) error
	ListPending(context.Context, int) ([]*SettleTask, error)
	MarkCompleted(context.Context, string, string) error
	MarkFailed(context.Context, string, string, string, time.Time) error
}

// SettlementTaskStatusReader exposes the current task state for the
// settlement_current trace query. It is a separate interface so the recovery
// pipeline contract stays unchanged.
type SettlementTaskStatusReader interface {
	TaskStatusByReservation(context.Context, string) (string, error)
}

type SettlementSideEffectReporter interface {
	RecordSubscriptionAccountQuotaUsage(context.Context, int64, string, float64, time.Time) error
}

func NewAsyncBillingUsecase(syncUc *BillingUsecase, queueSize int, store SettlementTaskStore, reporter SettlementSideEffectReporter) *AsyncBillingUsecase {
	ctx, cancel := context.WithCancel(context.Background())
	uc := &AsyncBillingUsecase{
		syncUc: syncUc, workerCtx: ctx, workerCancel: cancel, taskStore: store, reporter: reporter,
	}
	if store == nil {
		uc.settleQueue = make(chan *SettleTask, queueSize)
	}
	uc.startWorkers()
	return uc
}

// Settle performs the actual billing asynchronously. The provided ctx's
// values are preserved for the fallback (queue-full or post-Close)
// synchronous path so tracing survives, but its cancellation is dropped —
// the caller may be shutting down by then, and a canceled ctx would skip
// billing for an already-served request (REVIEW_v1 P1-5). The background
// worker runs the full CommitQuotaWithUsageAndSplit pipeline so the
// reservation lifecycle, wallet settlement, ledger entry and subscription
// usage write all happen exactly as on the synchronous path; only the gRPC
// caller is unblocked before the DB work completes.
func (uc *AsyncBillingUsecase) Settle(ctx context.Context, task *SettleTask) error {
	if task == nil {
		return fmt.Errorf("settlement task is nil")
	}
	if task.Telemetry.AcceptedAtMS == 0 {
		task.Telemetry = requesttrace.Capture(ctx)
	}
	if err := task.ValidateReceipt(); err != nil {
		return err
	}
	if store := uc.taskStore; store != nil {
		var persistErr error
		var receipt *SettlementReceipt
		persistCtx, cancel := detachedSettleContext(ctx)
		if intake, ok := store.(DurableSettlementTaskStore); ok {
			receipt, persistErr = intake.AcceptTask(persistCtx, task)
		} else {
			persistErr = store.SaveTask(persistCtx, task)
		}
		cancel()
		if persistErr == nil && receipt != nil {
			if !receipt.SettlementAccepted {
				return ErrSettlementReservationClosed
			}
			return nil // Recovery claims the immutable stored payload.
		}
		if err := persistErr; err != nil {
			metrics.AsyncBillingDroppedFlushes.Inc()
			applogger.Log.Error("persist async settlement before enqueue", zap.String("reservation_id", task.ReservationID), zap.Error(err))
			if errors.Is(err, ErrSettlementPayloadConflict) || errors.Is(err, ErrSettlementReservationClosed) || errors.Is(err, ErrSettlementReceiptInvalid) || task.SettlementReceiptVersion > 0 {
				return err
			}
			fallbackCtx, cancel := detachedSettleContext(ctx)
			fallbackErr := uc.settleSync(fallbackCtx, task)
			cancel()
			return fallbackErr
		}
	}
	// After Close() the worker has exited (or is about to). Any further
	// Settle must not rely on the queue: there is no consumer, so an
	// enqueued task would be silently dropped. Fall back to the
	// synchronous commit pipeline instead. The pipeline is idempotent
	// (see CommitQuotaWithUsageAndSplit -> CASReservationStatus), so
	// concurrent retries are safe. The commit keeps the caller's context
	// values (tracing) but drops cancellation: by the time this runs during
	// shutdown the caller's ctx is often already canceled, which would
	// silently skip billing for a served request.
	if uc.taskStore == nil && uc.enqueueSettlement(task) {
		metrics.AsyncBillingQueueSize.WithLabelValues().Set(float64(len(uc.settleQueue)))
		return nil
	}
	metrics.AsyncBillingFallbackToSync.WithLabelValues().Inc()
	fallbackCtx, cancel := detachedSettleContext(ctx)
	defer cancel()
	return uc.settleSync(fallbackCtx, task)
}

func (uc *AsyncBillingUsecase) enqueueSettlement(task *SettleTask) bool {
	uc.taskMu.RLock()
	defer uc.taskMu.RUnlock()
	if uc.closed {
		return false
	}
	select {
	case uc.settleQueue <- task:
		return true
	default:
		return false
	}
}

// detachedSettleContext keeps the caller's context values (trace spans) but
// shields the synchronous commit pipeline from caller cancellation, with a
// bounded deadline so a wedged commit cannot outlive the drain window.
func detachedSettleContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
}

// settleSync performs synchronous settlement as fallback. It runs the full
// commit pipeline so the reservation reaches the same terminal state as the
// background worker would produce. It is nil-safe: if no sync use case is
// configured (e.g. in tests / partial wiring), it records the drop via
// metrics rather than nil-panic'ing.
func (uc *AsyncBillingUsecase) settleSync(ctx context.Context, task *SettleTask) error {
	start := time.Now()
	defer func() {
		lag := time.Since(task.Timestamp)
		metrics.BillingSettlementLag.Observe(lag.Seconds())
		metrics.AsyncBillingSettlementDuration.WithLabelValues("sync").Observe(time.Since(start).Seconds())
	}()

	if uc.syncUc == nil {
		metrics.AsyncBillingDroppedFlushes.Inc()
		applogger.Log.Warn("async settlement skipped (no sync use case)", zap.String("reservation_id", task.ReservationID))
		return fmt.Errorf("sync billing usecase is unavailable")
	}
	return uc.runCommitPipeline(ctx, task)
}

// runCommitPipeline runs the authoritative CommitQuotaWithUsage
// pipeline for a settle task. It is shared by the background worker and the
// queue-full synchronous fallback so both paths produce identical state.
// Errors are logged and counted via metrics; they cannot be returned to the
// original gRPC caller, which has already been released with a provisional
// response.
//
// Idempotency / exactly-once settlement:
//
//	The relay returns a provisional success to the client BEFORE the worker
//	runs this pipeline, so a worker crash or a retry (e.g. queue-full sync
//	fallback racing with the worker draining the same task) could in
//	principle call CommitQuotaWithUsage twice for the same
//	reservation id. The pipeline is safe under such re-entry because the
//	reservation state machine transitions through Compare-And-Set calls
//	(CASReservationStatus):
//
//	  reserved -> committing  (CAS: only one caller wins)
//	  committing -> committed (CAS: only the winner of the first CAS)
//
//	The losing CAS path reads the current row status and returns the stored
//	result without re-applying wallet deduction, ledger write or subscription
//	usage. As a result the ledger and wallet are mutated at most once even if
//	runCommitPipeline is invoked multiple times. The relevant code lives in
//	BillingUsecase.commitQuotaInternal (see the "Concurrent or retry" branch).
//	If that CAS guard is ever weakened, this async path becomes unsafe.
func (uc *AsyncBillingUsecase) runCommitPipeline(ctx context.Context, task *SettleTask) error {
	if err := task.ValidateReceipt(); err != nil {
		return err
	}
	// v0.18 P2 C5: observe the async commit duration. The sync entry point
	// (BillingService.CommitQuota, service layer) observes mode=sync after the
	// async branch returns early. The Observe is deliberately NOT in
	// the shared billing usecase because both sync and async modes call it —
	// placing it there would double-count async commits into the sync label.
	// The async worker runs the same commit pipeline but is labelled async so
	// the baseline can separate the two paths.
	commitStart := time.Now()
	defer func() {
		if metrics.BillingCommitDuration != nil {
			metrics.BillingCommitDuration.WithLabelValues("async").Observe(time.Since(commitStart).Seconds())
		}
	}()
	committed, _, err := uc.syncUc.CommitQuotaWithUsage(
		ctx,
		task.ReservationID,
		task.ActualTokens,
		task.Success,
		task.Usage,
	)
	if err != nil {
		metrics.AsyncBillingDroppedFlushes.Inc()
		applogger.Log.Warn("async settlement error", zap.String("reservation_id", task.ReservationID), zap.Error(err))
		return err
	}
	if task.Success && task.SubscriptionAccountID > 0 && committed > 0 {
		if uc.reporter == nil {
			return fmt.Errorf("subscription account quota reporter is unavailable")
		}
		if err := uc.reporter.RecordSubscriptionAccountQuotaUsage(ctx, task.SubscriptionAccountID, task.ReservationID, float64(committed)/float64(AmountScale), task.Timestamp); err != nil {
			applogger.Log.Warn("async subscription account quota reporting failed", zap.String("reservation_id", task.ReservationID), zap.Error(err))
			return err
		}
	}

	return nil
}

// startWorkers starts background settlement workers.
func (uc *AsyncBillingUsecase) startWorkers() {
	// Settlement processor
	uc.workerWg.Add(1)
	go func() {
		defer uc.workerWg.Done()
		if uc.taskStore != nil {
			uc.settlementRecoveryWorker()
		} else {
			uc.settlementWorker()
		}
	}()

}

func (uc *AsyncBillingUsecase) settlementRecoveryWorker() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for uc.workerCtx.Err() == nil {
		ctx, cancel := context.WithTimeout(uc.workerCtx, 30*time.Second)
		tasks, err := uc.taskStore.ListPending(ctx, 1)
		cancel()
		if err != nil && uc.workerCtx.Err() == nil {
			applogger.Log.Error("load pending async settlement", zap.Error(err))
		}
		if len(tasks) > 0 && err == nil {
			uc.processSettlement(tasks[0])
			continue
		}
		select {
		case <-uc.workerCtx.Done():
			return
		case <-ticker.C:
		}
	}
}

// settlementWorker processes settlement tasks from the queue.
func (uc *AsyncBillingUsecase) settlementWorker() {
	defer func() {
		// On shutdown, drain anything still in the queue so we do not
		// leave reservations stuck in reserved. Close() also drains but
		// doing it here means a process that exits without calling Close
		// (e.g. a crashed test or an os.Exit path) still flushes.
		for {
			select {
			case task := <-uc.settleQueue:
				uc.processSettlement(task)
			default:
				return
			}
		}
	}()
	for {
		select {
		case <-uc.workerCtx.Done():
			return
		case task := <-uc.settleQueue:
			metrics.AsyncBillingQueueSize.WithLabelValues().Set(float64(len(uc.settleQueue)))
			uc.processSettlement(task)
		}
	}
}

// processSettlement processes a single settlement task on the background
// worker. It runs the full CommitQuotaWithUsageAndSplit pipeline so the
// reservation, wallet, ledger and subscription usage all advance exactly as
// on the synchronous path.
func (uc *AsyncBillingUsecase) processSettlement(task *SettleTask) {
	start := time.Now()
	defer func() {
		lag := time.Since(task.Timestamp)
		metrics.BillingSettlementLag.Observe(lag.Seconds())
		metrics.AsyncBillingSettlementDuration.WithLabelValues("async").Observe(time.Since(start).Seconds())
	}()

	if uc.syncUc == nil {
		metrics.AsyncBillingDroppedFlushes.Inc()
		applogger.Log.Warn("async settlement skipped (no sync use case)", zap.String("reservation_id", task.ReservationID))
		return
	}
	// Use the worker's detached context so the settlement survives the
	// caller's request scope. The commit pipeline is idempotent; a retried
	// reservation short-circuits inside the state machine.
	//
	// A panic inside runCommitPipeline (e.g. a nil-pointer in a repo method)
	// must NOT crash the whole settlement worker goroutine, which would take
	// down the entire billing-service and cause intermittent relay 402s.
	// Recover, log, and continue processing the next task; the reservation
	// remains in the "committed/committing" state and is reconciled by the
	// periodic reconciliation job.
	var taskErr error
	var endTask func(error)
	// Recover before ending telemetry so a panicked commit is never exported
	// as a successful settlement. Keep panic details in the existing logs.
	defer func() {
		if r := recover(); r != nil {
			taskErr = errors.New("async settlement panic")
			metrics.AsyncBillingDroppedFlushes.Inc()
			applogger.Log.Error("async settlement panic recovered",
				zap.String("reservation_id", task.ReservationID),
				zap.Any("panic", r),
				zap.Stack("stack"),
			)
		}
		if endTask != nil {
			endTask(taskErr)
		}
	}()
	// Close cancels workerCtx to stop accepting queue work, but queued billing
	// still has to commit. A bounded detached context also covers the drain.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(uc.workerCtx), 30*time.Second)
	defer cancel()
	ctx, endTask = requesttrace.StartTask(ctx, task.Telemetry, "settlement.worker")
	taskErr = uc.runCommitPipeline(ctx, task)
	if uc.taskStore == nil || task.ClaimID == "" {
		return
	}
	var finishErr error
	if taskErr != nil {
		finishErr = uc.taskStore.MarkFailed(ctx, task.ReservationID, task.ClaimID, taskErr.Error(), time.Now().Add(time.Minute))
	} else {
		finishErr = uc.taskStore.MarkCompleted(ctx, task.ReservationID, task.ClaimID)
	}
	if finishErr != nil && !errors.Is(finishErr, ErrSettlementClaimLost) {
		applogger.Log.Error("finish async settlement claim", zap.String("reservation_id", task.ReservationID), zap.Error(finishErr))
	}

}

// Close closes the async billing use case and waits for workers to finish.
func (uc *AsyncBillingUsecase) Close() error {
	uc.taskMu.Lock()
	uc.closed = true
	uc.taskMu.Unlock()
	uc.workerCancel()
	uc.workerWg.Wait()
	// The recovery worker may have queued tasks while the settlement worker was draining.
	for {
		select {
		case task := <-uc.settleQueue:
			uc.processSettlement(task)
		default:
			return nil
		}
	}
}
