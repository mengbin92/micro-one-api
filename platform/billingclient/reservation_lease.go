package billingclient

import (
	"context"
	"errors"
	"time"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"go.uber.org/zap"

	billingv1 "micro-one-api/api/billing/v1"
	applogger "micro-one-api/platform/logging"
)

var ErrReservationLost = errors.New("quota reservation no longer covers execution")

// KeepReservationActive returns nil on normal cancellation. A closed or
// unconfirmed expired hold must stop the execution, not just its heartbeat.
func KeepReservationActive(ctx context.Context, client billingv1.BillingServiceClient, userID string, r *billingv1.ReserveQuotaResponse) (result error) {
	if r.GetLeaseExpiresAtUnix() == 0 || r.GetExecutionDeliveryVersion() != 0 {
		return nil
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			result = ErrReservationLost
			applogger.Log.Error("quota reservation renewal panic", zap.String("reservation_id", r.GetReservationId()), zap.Any("panic", recovered))
		}
	}()
	request := &billingv1.RenewQuotaReservationRequest{ReservationId: r.GetReservationId(), UserId: userID, RequestId: r.GetRequestId()}
	expires := time.Unix(r.GetLeaseExpiresAtUnix(), 0)
	for ctx.Err() == nil {
		remaining := time.Until(expires)
		if remaining <= 0 {
			return ErrReservationLost
		}
		delay := min(time.Minute, max(time.Second/4, remaining/2))
		timer := time.NewTimer(min(remaining, delay))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
		if !time.Now().Before(expires) {
			return ErrReservationLost
		}
		attempt, cancel := context.WithTimeout(ctx, min(time.Until(expires), 5*time.Second))
		lease, err := client.RenewQuotaReservation(attempt, request)
		cancel()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			applogger.Log.Warn("unable to renew quota hold", zap.String("reservation_id", request.ReservationId), zap.Error(err))
			if kratoserrors.Reason(err) == billingv1.RoutingBillingErrorReason_SETTLEMENT_RESERVATION_CLOSED.String() {
				return ErrReservationLost
			}
			continue
		}
		next := time.Unix(lease.GetLeaseExpiresAtUnix(), 0)
		if !next.After(expires) {
			// The last renewal is capped by Billing's hard deadline.
			timer := time.NewTimer(time.Until(next))
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return nil
			case <-timer.C:
				return ErrReservationLost
			}
		}
		expires = next
	}
	return nil
}
