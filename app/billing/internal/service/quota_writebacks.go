package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	identityv1 "micro-one-api/api/identity/v1"
	"micro-one-api/app/billing/internal/biz"
	"micro-one-api/platform/sessionquota"
)

type quotaWritebackDelivery struct {
	identity identityv1.IdentityServiceClient
	redis    *redis.Client
}

func NewQuotaWritebackDelivery(identity identityv1.IdentityServiceClient, redisClient *redis.Client) *quotaWritebackDelivery {
	return &quotaWritebackDelivery{identity: identity, redis: redisClient}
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
		key := sessionquota.Key(w.SessionGroup, w.SessionHash, w.AccountID)
		dedupe := sessionquota.DedupeKey(w.SessionGroup, w.SessionHash, w.AccountID, w.ReservationID)
		sessionErr = sessionquota.Record(ctx, d.redis, key, dedupe, float64(w.Amount)/float64(biz.AmountScale), ttl)
	}
	return errors.Join(tokenErr, sessionErr)
}
