package service

import (
	"context"
	"errors"
	"testing"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
	identityv1 "micro-one-api/api/identity/v1"
	"micro-one-api/app/billing/internal/biz"
)

type quotaRejection struct {
	identityv1.IdentityServiceClient
	err error
}

func (c quotaRejection) ConsumeTokenQuota(context.Context, *identityv1.ConsumeTokenQuotaRequest, ...grpc.CallOption) (*identityv1.ConsumeTokenQuotaReply, error) {
	return nil, c.err
}

func TestQuotaWritebackRequiresAuthoritativeRejection(t *testing.T) {
	reason := identityv1.QuotaReceiptErrorReason_QUOTA_RECEIPT_TARGET_MISSING.String()
	lost := status.Convert(kerrors.NotFound(reason, "missing")).Err()
	transient := errors.New("temporary failure")
	var sessionErr error
	session := func(context.Context, string, string, int64, string, float64, time.Duration) error { return sessionErr }
	task := biz.QuotaWriteback{TokenID: 1, SessionHash: "s", SessionUntil: time.Now().Add(time.Hour).Unix(), Amount: 10}
	delivery := NewQuotaWritebackDelivery(quotaRejection{err: lost}, session)
	var review *biz.QuotaWritebackReview
	require.ErrorAs(t, delivery.DeliverQuotaWriteback(t.Context(), task), &review)
	require.Equal(t, reason, review.Reason)
	sessionErr = transient
	require.ErrorIs(t, delivery.DeliverQuotaWriteback(t.Context(), task), transient)
	sessionErr = nil
	delivery = NewQuotaWritebackDelivery(quotaRejection{err: transient}, session)
	require.ErrorIs(t, delivery.DeliverQuotaWriteback(t.Context(), task), transient)
}
