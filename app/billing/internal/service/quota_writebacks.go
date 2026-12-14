package service

import (
	"context"
	"errors"
	"fmt"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"time"

	identityv1 "micro-one-api/api/identity/v1"
	"micro-one-api/app/billing/internal/biz"
)

type quotaWritebackDelivery struct {
	identity identityv1.IdentityServiceClient
	session  func(context.Context, string, string, int64, string, float64, time.Duration) error
}

func NewQuotaWritebackDelivery(identity identityv1.IdentityServiceClient, session func(context.Context, string, string, int64, string, float64, time.Duration) error) *quotaWritebackDelivery {
	return &quotaWritebackDelivery{identity: identity, session: session}
}

func (d *quotaWritebackDelivery) DeliverQuotaWriteback(ctx context.Context, w biz.QuotaWriteback) error {
	var tokenErr, sessionErr error
	if w.TokenID > 0 {
		reply, err := d.identity.ConsumeTokenQuota(ctx, &identityv1.ConsumeTokenQuotaRequest{
			UserId: w.UserID, TokenId: w.TokenID, Amount: w.Tokens, ReservationId: w.ReservationID,
		})
		tokenErr = err
		if tokenErr == nil && !reply.GetSuccess() {
			tokenErr = fmt.Errorf("Identity rejected token quota writeback")
		}
	}
	if ttl := time.Until(time.Unix(w.SessionUntil, 0)); w.SessionHash != "" && ttl >= time.Millisecond {
		sessionErr = d.session(ctx, w.SessionGroup, w.SessionHash, w.AccountID, w.ReservationID, float64(w.Amount)/float64(biz.AmountScale), ttl)
	}
	if sessionErr == nil && tokenErr != nil {
		reason := kerrors.Reason(tokenErr)
		switch reason {
		case identityv1.QuotaReceiptErrorReason_QUOTA_RECEIPT_AMOUNT_CONFLICT.String(), identityv1.QuotaReceiptErrorReason_QUOTA_RECEIPT_TARGET_MISSING.String():
			return &biz.QuotaWritebackReview{Reason: reason}
		}
	}
	return errors.Join(tokenErr, sessionErr)
}
