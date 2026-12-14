package biz

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	billingdomain "micro-one-api/domain/billing"
	subscriptionbiz "micro-one-api/domain/subscription/biz"
	applogger "micro-one-api/platform/logging"

	"go.uber.org/zap"
)

type QuotaWriteback struct {
	ReservationID string
	UserID        int64
	TokenID       int64
	Tokens        int64
	SessionGroup  string
	SessionHash   string
	AccountID     int64
	Amount        int64
	SessionUntil  int64
	NextAttempt   int64
}

// QuotaWritebackReview marks an authoritative rejection after the other
// independent delivery (if any) has succeeded. Preserve the row for reconciliation.
type QuotaWritebackReview struct{ Reason string }

func (e *QuotaWritebackReview) Error() string { return e.Reason }

type QuotaWritebackRepo interface {
	HoldQuotaWriteback(context.Context, QuotaWriteback, string) error
	ClaimQuotaWriteback(context.Context, time.Time) (*QuotaWriteback, error)
	AcknowledgeQuotaWriteback(context.Context, QuotaWriteback) error
}

type quotaWritebackDelivery interface {
	DeliverQuotaWriteback(context.Context, QuotaWriteback) error
}

func (uc *BillingUsecase) queueQuotaWriteback(ctx context.Context, tx subscriptionbiz.Tx, reservation *Reservation, usage LedgerUsage, tokens, cost int64) error {
	now := uc.Now()
	w := QuotaWriteback{ReservationID: reservation.ReservationID, NextAttempt: now.Unix()}
	if usage.QuotaTokenID > 0 && tokens > 0 {
		w.UserID, _ = strconv.ParseInt(reservation.UserID, 10, 64)
		if w.UserID <= 0 || (reservation.RequestSnapshot != nil && reservation.RequestSnapshot.Routing != nil &&
			reservation.RequestSnapshot.Routing.TokenID != usage.QuotaTokenID) {
			return ErrSettlementReceiptInvalid
		}
		w.TokenID, w.Tokens = usage.QuotaTokenID, tokens
	}
	if cost > 0 && usage.SubscriptionAccountID > 0 && usage.SessionWindowSeconds > 0 && strings.TrimSpace(usage.SessionHash) != "" {
		if usage.SessionWindowSeconds > 86400 || !billingdomain.ValidSessionScope(usage.SessionGroup, usage.SessionHash) {
			return ErrSettlementReceiptInvalid
		}
		w.SessionGroup, w.SessionHash = usage.SessionGroup, usage.SessionHash
		w.AccountID, w.Amount = usage.SubscriptionAccountID, cost
		w.SessionUntil = now.Add(time.Duration(usage.SessionWindowSeconds) * time.Second).Unix()
	}
	if w.TokenID == 0 && w.SessionHash == "" {
		return nil
	}
	repo, ok := uc.reservationRepo.(interface {
		InsertQuotaWriteback(context.Context, subscriptionbiz.Tx, QuotaWriteback) error
	})
	if !ok {
		return ErrSettlementReceiptUnavailable
	}
	return repo.InsertQuotaWriteback(ctx, tx, w)
}

type QuotaWritebackWorker struct {
	repo     QuotaWritebackRepo
	delivery quotaWritebackDelivery
	workers  sync.WaitGroup
}

func NewQuotaWritebackWorker(repo QuotaWritebackRepo, delivery quotaWritebackDelivery) *QuotaWritebackWorker {
	return &QuotaWritebackWorker{repo: repo, delivery: delivery}
}

func (w *QuotaWritebackWorker) Start(ctx context.Context) {
	for range 8 {
		w.workers.Go(func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for ctx.Err() == nil {
				if w.processOne(ctx) {
					continue
				}
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		})
	}
}

func (w *QuotaWritebackWorker) Wait() { w.workers.Wait() }

func (w *QuotaWritebackWorker) processOne(ctx context.Context) bool {
	defer func() {
		if recovered := recover(); recovered != nil {
			applogger.Log.Error("quota writeback panic", zap.Any("panic", recovered), zap.Stack("stack"))
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	task, err := w.repo.ClaimQuotaWriteback(ctx, time.Now())
	if err != nil {
		if ctx.Err() == nil {
			applogger.Log.Warn("claim committed quota writeback", zap.Error(err))
		}
		return false
	}
	if task == nil {
		return false
	}
	if err = w.delivery.DeliverQuotaWriteback(ctx, *task); err == nil {
		err = w.repo.AcknowledgeQuotaWriteback(ctx, *task)
	} else if review, ok := errors.AsType[*QuotaWritebackReview](err); ok {
		err = w.repo.HoldQuotaWriteback(ctx, *task, review.Reason)
		if err == nil {
			applogger.Log.Error("committed quota writeback requires review", zap.String("reservation_id", task.ReservationID), zap.String("reason", review.Reason))
		}
	}
	if err != nil {
		applogger.Log.Warn("committed quota writeback pending retry", zap.String("reservation_id", task.ReservationID), zap.Error(err))
	}
	return true
}
