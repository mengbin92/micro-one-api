package billingclient

import (
	"context"
	"time"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"go.uber.org/zap"

	billingv1 "micro-one-api/api/billing/v1"
	applogger "micro-one-api/platform/logging"
)

// KeepReservationActive renews a live ordinary hold until the request ends or
// Billing closes the lease. The Billing service owns the hard deadline.
func KeepReservationActive(ctx context.Context, client billingv1.BillingServiceClient, userID string, r *billingv1.ReserveQuotaResponse) {
	if r.GetLeaseExpiresAtUnix() == 0 || r.GetExecutionDeliveryVersion() != 0 {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			applogger.Log.Error("quota reservation renewal panic", zap.String("reservation_id", r.GetReservationId()), zap.Any("panic", recovered))
		}
	}()
	request := &billingv1.RenewQuotaReservationRequest{
		ReservationId: r.GetReservationId(), UserId: userID, RequestId: r.GetRequestId(),
	}
	expires := time.Unix(r.GetLeaseExpiresAtUnix(), 0)
	for ctx.Err() == nil {
		remaining := time.Until(expires)
		if remaining <= 0 {
			return
		}
		timer := time.NewTimer(min(time.Minute, remaining/2))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		lease, err := client.RenewQuotaReservation(attempt, request)
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				applogger.Log.Warn("unable to renew quota hold", zap.String("reservation_id", request.GetReservationId()), zap.Error(err))
			}
			if kratoserrors.Reason(err) == billingv1.RoutingBillingErrorReason_SETTLEMENT_RESERVATION_CLOSED.String() {
				return
			}
			// Near expiry, an unconfirmed renewal can no longer be retried
			// without spinning while the reservation becomes ineligible.
			if time.Until(expires) < 5*time.Second {
				return
			}
			continue
		}
		next := time.Unix(lease.GetLeaseExpiresAtUnix(), 0)
		if !next.After(expires) && remaining <= time.Minute {
			return
		}
		expires = next
	}
}
