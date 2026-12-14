package billingclient

import (
	"context"
	"testing"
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
