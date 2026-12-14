package billingclient

import (
	"context"
	"errors"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"testing"
	"testing/synctest"
	"time"

	billingv1 "micro-one-api/api/billing/v1"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

type observingLeaseClient struct {
	billingv1.BillingServiceClient
	seen chan *billingv1.RenewQuotaReservationRequest
}

func (c observingLeaseClient) RenewQuotaReservation(_ context.Context, req *billingv1.RenewQuotaReservationRequest, _ ...grpc.CallOption) (*billingv1.RenewQuotaReservationResponse, error) {
	c.seen <- req
	return &billingv1.RenewQuotaReservationResponse{LeaseExpiresAtUnix: time.Now().Add(time.Minute).Unix()}, nil
}

func TestReservationHeartbeatBindsRequestAndStopsWithContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	client := observingLeaseClient{seen: make(chan *billingv1.RenewQuotaReservationRequest, 1)}
	r := &billingv1.ReserveQuotaResponse{
		ReservationId: "hold", RequestId: "attempt", LeaseExpiresAtUnix: time.Now().Add(2 * time.Second).Unix(),
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		KeepReservationActive(ctx, client, "7001", r)
	}()
	select {
	case got := <-client.seen:
		require.Equal(t, "hold", got.GetReservationId())
		require.Equal(t, "attempt", got.GetRequestId())
		require.Equal(t, "7001", got.GetUserId())
	case <-ctx.Done():
		t.Fatal("lease renewal did not reach Billing")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("lease worker did not stop after the request ended")
	}
}

type leaseDecisionClient struct {
	billingv1.BillingServiceClient
	calls  int
	result string
}

func (c *leaseDecisionClient) RenewQuotaReservation(ctx context.Context, _ *billingv1.RenewQuotaReservationRequest, _ ...grpc.CallOption) (*billingv1.RenewQuotaReservationResponse, error) {
	c.calls++
	switch c.result {
	case "closed":
		return nil, kratoserrors.Conflict(billingv1.RoutingBillingErrorReason_SETTLEMENT_RESERVATION_CLOSED.String(), "closed")
	case "transient":
		if c.calls == 1 {
			return nil, errors.New("transient")
		}
	case "timeout":
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return &billingv1.RenewQuotaReservationResponse{LeaseExpiresAtUnix: time.Now().Add(time.Minute).Unix()}, nil
}
func TestLeaseLossAndRecovery(t *testing.T) {
	for _, kind := range []string{"closed", "timeout", "transient"} {
		t.Run(kind, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
				defer cancel()
				client := &leaseDecisionClient{result: kind}
				r := &billingv1.ReserveQuotaResponse{ReservationId: "r", RequestId: "a", LeaseExpiresAtUnix: time.Now().Add(2 * time.Second).Unix()}
				err := KeepReservationActive(ctx, client, "1", r)
				if kind == "transient" {
					require.NoError(t, err)
					require.Greater(t, client.calls, 1)
				} else {
					require.ErrorIs(t, err, ErrReservationLost)
					require.Equal(t, 1, client.calls)
				}
			})
		})
	}
}
