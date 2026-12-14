package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"micro-one-api/domain/authorization"
	billingdomain "micro-one-api/domain/billing"
	"micro-one-api/domain/execution"
	"micro-one-api/domain/requesttrace"
	"micro-one-api/domain/routing"
	subscriptionbiz "micro-one-api/domain/subscription/biz"
	"micro-one-api/pkg/jsonx"
	"micro-one-api/platform/authz"
	"micro-one-api/platform/billingdto"
	"net/http"
	"time"

	"micro-one-api/platform/routingdto"

	billingv1 "micro-one-api/api/billing/v1"
	commonv1 "micro-one-api/api/common/v1"
	"micro-one-api/app/billing/internal/biz"
	"micro-one-api/pkg/safecast"
	applogger "micro-one-api/platform/logging"
	"micro-one-api/platform/metrics"
	"micro-one-api/platform/security/serviceidentity"

	"go.uber.org/zap"

	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type BillingService struct {
	ownerAuth  *authz.Client
	commerceUc *biz.SubscriptionCommerce
	billingv1.UnimplementedBillingServiceServer
	uc                     *biz.BillingUsecase
	asyncUc                *biz.AsyncBillingUsecase // optional; nil = synchronous path
	reporter               biz.SettlementSideEffectReporter
	durableQuotaWritebacks bool
	paymentUc              *biz.PaymentUsecase
	alipayVerifier         biz.PaymentNotifyVerifier
	wechatVerifier         biz.WechatPaymentProvider
	// expectedAlipayAppID is the locally-configured Alipay merchant app id.
	// HandleAlipayNotify cross-checks it against the app_id carried in the
	// signature-verified notify params to catch order-substitution /
	// misconfigured-app scenarios the signature alone does not cover
	// (code-review 2026-07-30 billing-L5). Empty = app id not configured,
	// in which case the cross-check is skipped (legacy behaviour).
	expectedAlipayAppID string
	reconUc             *biz.ReconciliationUsecase
	refundUc            *biz.RefundUsecase
	reportUc            *biz.SubscriptionReportUsecase
}

func NewBillingService(uc *biz.BillingUsecase, reconUc *biz.ReconciliationUsecase, paymentUc *biz.PaymentUsecase, alipayVerifier biz.PaymentNotifyVerifier) *BillingService {
	return &BillingService{uc: uc, reconUc: reconUc, paymentUc: paymentUc, alipayVerifier: alipayVerifier}
}

// SetExpectedAlipayAppID wires the locally-configured Alipay merchant app id
// used by HandleAlipayNotify to cross-check the app_id in the verified notify
// params (code-review 2026-07-30 billing-L5). Optional; when unset the app_id
// cross-check is skipped (legacy behaviour) but the amount cross-check still
// runs when the notify carries a total_amount.
func (s *BillingService) SetExpectedAlipayAppID(appID string) {
	if s == nil {
		return
	}
	s.expectedAlipayAppID = appID
}

// SetRefundUsecase wires the refund coordinator. Optional; when unset the
// RefundPaymentOrder RPC returns not-configured.
func (s *BillingService) SetRefundUsecase(uc *biz.RefundUsecase) {
	if s == nil {
		return
	}
	s.refundUc = uc
}

// SetSubscriptionReportUsecase wires the operational report builder.
func (s *BillingService) SetSubscriptionReportUsecase(uc *biz.SubscriptionReportUsecase) {
	if s == nil {
		return
	}
	s.reportUc = uc
	if uc != nil {
		uc.SetAuthorization(s.ownerAuth)
	}
}

// SetAsyncBillingUsecase wires the async billing coordinator. When set, the
// CommitQuota RPC enqueues a settlement task and returns a provisional
// response immediately instead of blocking on the DB; the background worker
// runs the full CommitQuotaWithUsageAndSplit pipeline. When unset (nil),
// CommitQuota falls back to the original synchronous path.
func (s *BillingService) SetAsyncBillingUsecase(uc *biz.AsyncBillingUsecase) {
	if s == nil {
		return
	}
	s.asyncUc = uc
}

func (s *BillingService) SetSettlementSideEffectReporter(reporter biz.SettlementSideEffectReporter) {
	if s == nil {
		return
	}
	s.reporter = reporter
}

func (s *BillingService) EnableDurableQuotaWritebacks() {
	s.durableQuotaWritebacks = true
}

func (s *BillingService) ReserveQuota(ctx context.Context, req *billingv1.ReserveQuotaRequest) (*billingv1.ReserveQuotaResponse, error) {
	if req == nil || req.UserId == "" || req.RequestId == "" || req.Model == "" || req.EstimatedTokens < 0 {
		return nil, biz.ErrRoutingContextInvalid
	}
	if !billingdomain.ValidRequestedServiceTier(req.RequestedServiceTier) || len(req.RequestedServiceTier) > 32 {
		return nil, biz.ErrServiceTierUnsupported
	}
	ctx = billingdomain.WithServiceTierRequest(ctx, billingdomain.ServiceTierRequest{RequestedServiceTier: req.RequestedServiceTier, Protocol: req.ServiceTierProtocol, InputTokenBound: req.InputTokenBound, OutputTokenBound: req.OutputTokenBound, Version: req.ServiceTierPricingVersion})
	if req.CostBound != nil {
		ctx = routing.WithCostBound(ctx, routing.CostBound{Protocol: req.CostBound.Protocol, InputTokens: req.CostBound.InputTokens, UpstreamModel: req.CostBound.UpstreamModel, AudioUnits: req.CostBound.AudioUnits})
	}
	if req.AttemptNumber < 0 || len(req.RootRequestId) > 128 || len(req.UpstreamModelId) > 255 || (req.SourceKind != "" && req.SourceKind != "channel" && req.SourceKind != "subscription") {
		return nil, biz.ErrRoutingContextInvalid
	}
	trace := requesttrace.Attempt{RootRequestID: req.RootRequestId, Number: req.AttemptNumber, SourceKind: req.SourceKind, UpstreamModelID: req.UpstreamModelId}
	if trace.RootRequestID == "" {
		trace.RootRequestID = req.RequestId
	}
	if len(trace.RootRequestID) > 128 {
		return nil, biz.ErrRoutingContextInvalid
	}
	if trace.Number == 0 {
		trace.Number = 1
	}
	ctx = requesttrace.WithAttempt(ctx, trace)
	if req.ExecutionDeliveryVersion != 0 || req.UsageContractVersion != 0 || req.SettlementPolicyVersion != "" {
		if req.ExecutionDeliveryVersion != execution.Version || req.UsageContractVersion != 2 || req.SettlementPolicyVersion != execution.Policy {
			return nil, biz.ErrSettlementReceiptInvalid
		}
		var err error
		if s.asyncUc == nil {
			return nil, biz.ErrSettlementReceiptUnavailable
		}
		ctx, err = s.uc.PrepareExecution(ctx, req.RequestId, req.ChannelId, req.SubscriptionAccountId)
		if err != nil {
			return nil, err
		}
	}
	reservation, err := s.uc.ReserveQuota(ctx, req.UserId, req.RequestId, req.EstimatedTokens, req.Model, req.ChannelId, req.SubscriptionAccountId, routingdto.ContextFromProto(req.RoutingContext))
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		if req.RoutingContext != nil || errors.Is(err, biz.ErrRoutingContextConflict) || errors.Is(err, biz.ErrServiceTierUnsupported) || errors.Is(err, biz.ErrServiceTierBoundRequired) || errors.Is(err, biz.ErrRequestSnapshotUnavailable) {
			return nil, err
		}
		return &billingv1.ReserveQuotaResponse{
			Success:      false,
			ErrorMessage: err.Error(),
		}, nil
	}
	if req.ExecutionDeliveryVersion != 0 && (!reservation.IsReserved() || reservation.RequestSnapshot == nil || reservation.RequestSnapshot.Execution == nil) {
		return nil, biz.ErrSettlementReservationClosed
	}
	// The relay layer and any debugging tools read the cost-dimension
	// split off the response. We forward the raw float USD as int64
	// nanodollars (USD * 1e9) so the wire type is a stable integer
	// regardless of float precision; the relay converts back to a
	// display USD when needed.
	resp := &billingv1.ReserveQuotaResponse{
		ServiceTierContractVersion: 1,
		DurableQuotaWritebacks:     s.durableQuotaWritebacks,
		RootRequestId:              reservation.RootRequestID,
		AttemptNumber:              reservation.AttemptNumber,
		RequestId:                  reservation.RequestID,
		SourceKind:                 reservation.SourceKind,
		UpstreamModelId:            reservation.UpstreamModelID,
		Success:                    true,
		ReservationId:              reservation.ReservationID,
		ReservedAmount:             reservation.Amount,
		BalanceAmountQuota:         reservation.BalanceAmount, // Deprecated compatibility field.
		SubscriptionId:             reservation.SubscriptionID,
		BalanceAmount:              reservation.BalanceAmount,
	}
	if reservation.IsReserved() && req.ExecutionDeliveryVersion == 0 && !reservation.ExpiredAt.IsZero() {
		resp.LeaseExpiresAtUnix = reservation.ExpiredAt.Unix()
	}

	if snapshot := reservation.RequestSnapshot; snapshot != nil {
		if snapshot.ServiceTier != nil {
			resp.ServiceTierPricingVersion = 1
		}
		if snapshot.Execution != nil {
			full, loadErr := s.uc.StoredExecutionIntent(ctx, reservation.ReservationID)
			if loadErr != nil {
				return nil, loadErr
			}
			resp.ExecutionIntentJson, err = jsonx.Marshal(full)
			if err != nil {
				return nil, err
			}
			resp.ExecutionDeliveryVersion = 1
			resp.UsageContractVersion = 2
			resp.SettlementPolicyVersion = snapshot.Execution.Policy
		}
		resp.RequestSnapshotVersion = snapshot.Version
		resp.RequestSnapshotHash, err = snapshot.Digest()
		if err != nil {
			return nil, err
		}
		if snapshot.Routing != nil {
			resp.RoutingContextHash = snapshot.Routing.Digest()
		}
	}
	if reservation.SubscriptionAmountUSD > 0 {
		// Convert to nanodollars for stable int64 transport.
		resp.SubscriptionAmountUsd = int64(reservation.SubscriptionAmountUSD * 1e9)
	}
	return resp, nil
}

func (s *BillingService) GetRoutingCapabilities(ctx context.Context, _ *billingv1.GetRoutingCapabilitiesRequest) (*billingv1.GetRoutingCapabilitiesResponse, error) {
	var version int32
	if s.uc.RoutingSnapshotsAvailable() {
		version = 2
	}
	var receiptVersion int32
	if s.asyncUc.DurableReceiptsAvailable(ctx) {
		receiptVersion = biz.SettlementReceiptVersionV1
	}
	executionVersion, usageVersion := int32(0), int32(0)
	policy := ""
	if s.asyncUc != nil && s.uc.ExecutionAvailable(ctx) {
		executionVersion, usageVersion, policy = 1, 2, execution.Policy
	}
	return &billingv1.GetRoutingCapabilitiesResponse{ServiceTierPricingVersion: 1, AudioInputPricingVersion: 1, AudioInputActualUnits: true, ExecutionDeliveryVersion: executionVersion, UsageContractVersion: usageVersion, SettlementPolicyVersion: policy, SettlementReceiptVersion: receiptVersion, RequestSnapshotVersion: version, FixedRouting: version == 2, SubscriptionContracts: version == 2 && subscriptionbiz.EntitlementsEnabled(), UserPriceOverrides: version == 2 && subscriptionbiz.EntitlementsEnabled()}, nil
}

func (s *BillingService) SetUserRoutingPrice(ctx context.Context, req *billingv1.SetUserRoutingPriceRequest) (*billingv1.SetUserRoutingPriceReply, error) {
	if req.Reason != "" {
		ctx = authorization.WithWriteReason(ctx, req.Reason)
	}
	if req.ExpectedVersion != nil {
		ctx = biz.WithExpectedWriteVersion(ctx, *req.ExpectedVersion)
	}
	version, err := s.uc.SetUserRoutingPrice(ctx, req.GetUserId(), req.GetRoutingGroupId(), req.GetPriceRatio())
	if err != nil {
		return nil, err
	}
	return &billingv1.SetUserRoutingPriceReply{Version: version}, nil
}

func (s *BillingService) ClearUserRoutingPrice(ctx context.Context, req *billingv1.ClearUserRoutingPriceRequest) (*billingv1.ClearUserRoutingPriceReply, error) {
	if req.Reason != "" {
		ctx = authorization.WithWriteReason(ctx, req.Reason)
	}
	if req.ExpectedVersion != nil {
		ctx = biz.WithExpectedWriteVersion(ctx, *req.ExpectedVersion)
	}
	if err := s.uc.ClearUserRoutingPrice(ctx, req.GetUserId(), req.GetRoutingGroupId()); err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return nil, err
	}
	return &billingv1.ClearUserRoutingPriceReply{}, nil
}

func (s *BillingService) CheckRoutingSettlement(ctx context.Context, req *billingv1.CheckRoutingSettlementRequest) (*billingv1.CheckRoutingSettlementReply, error) {
	settlement, err := s.uc.CheckRoutingSettlement(ctx, req.GetUserId(), req.GetRoutingGroupId())
	if err != nil {
		return nil, err
	}
	return &billingv1.CheckRoutingSettlementReply{Allowed: settlement.Allowed, Reason: settlement.Reason}, nil
}

func (s *BillingService) CommitQuota(ctx context.Context, req *billingv1.CommitQuotaRequest) (*billingv1.CommitQuotaResponse, error) {
	if req == nil || req.UsageContractVersion == 2 {
		return nil, biz.ErrSettlementReceiptInvalid
	}
	if len(req.ActualServiceTier) > 64 || (req.ServiceTierStatus != "" && req.ServiceTierStatus != "reported" && req.ServiceTierStatus != "missing" && req.ServiceTierStatus != "unknown" && req.ServiceTierStatus != "conflict") {
		return nil, biz.ErrServiceTierUnsupported
	}
	if req.GetQuotaTokenId() < 0 || !billingdomain.ValidSessionScope(req.GetSessionGroup(), req.GetSessionHash()) || req.GetSessionWindowSeconds() < 0 || req.GetSessionWindowSeconds() > 86400 {
		return nil, biz.ErrSettlementReceiptInvalid
	}
	usage := billingdto.CommitUsage(req)

	task := &biz.SettleTask{
		RequestID: req.ReservationId, ReservationID: req.ReservationId,
		Model: req.UpstreamModelId, SubscriptionAccountID: req.SubscriptionAccountId,
		ActualTokens: req.ActualTokens, Success: req.Success, Usage: usage, Timestamp: time.Now(),
		SettlementReceiptVersion: req.SettlementReceiptVersion, SettlementEventID: req.SettlementEventId, SettlementPayloadDigest: req.SettlementPayloadSha256,
	}
	if req.SettlementReceiptVersion != 0 || req.SettlementEventId != "" || req.SettlementPayloadSha256 != "" {
		if s.asyncUc == nil {
			return nil, biz.ErrSettlementReceiptUnavailable
		}
		receipt, err := s.asyncUc.AcceptSettlement(ctx, task)
		if err != nil {
			return nil, err
		}
		reply := &billingv1.CommitQuotaResponse{
			Success: receipt.SettlementAccepted, AsyncEnqueued: receipt.SettlementAccepted && !receipt.Settled, CommittedAmount: receipt.CommittedAmount,
			SettlementReceipt: &billingv1.SettlementReceipt{Version: receipt.Version, EventId: receipt.EventID, PayloadSha256: receipt.PayloadDigest, Status: receipt.Status, Received: receipt.Received, SettlementAccepted: receipt.SettlementAccepted, Settled: receipt.Settled},
		}
		if !receipt.SettlementAccepted {
			reply.ErrorMessage = "reservation is closed to settlement: " + receipt.Status
		}
		return reply, nil
	}

	// Async path: enqueue the settlement task and return a provisional
	// success response immediately. The background worker runs the full
	// commit pipeline (reservation state machine,
	// wallet settlement, ledger, subscription usage). A nil asyncUc falls
	// back to the synchronous path below. When the caller reports a failed
	// request (Success=false) we never enqueue: a release must be
	// synchronous so the caller observes the released reservation and does
	// not proceed against a frozen amount.
	if s.asyncUc != nil && req.Success && req.ActualAudioUnits == 0 && !req.GetRequireFinalAmount() {
		// Code-review 2026-07-30 billing-L2: a missing reservation_id on the
		// success path is a client contract violation that previously let the
		// request through with a provisional success while the worker's
		// settlement silently failed to find a reservation
		// (the usage was free). We now reject synchronously so the caller is
		// forced to retry with the reservation id it obtained at reserve time;
		// the missing-id counter still fires for monitoring.
		if req.ReservationId == "" {
			metrics.AsyncBillingMissingReservationID.Inc()
			return &billingv1.CommitQuotaResponse{
				Success:      false,
				ErrorMessage: "reservation_id is required for async commit on the success path",
			}, nil
		}
		if err := s.asyncUc.Settle(ctx, task); err != nil {
			if errors.Is(err, biz.ErrSettlementReservationClosed) || errors.Is(err, biz.ErrSettlementAlreadyAccepted) || errors.Is(err, biz.ErrSettlementPayloadConflict) {
				return nil, err
			}
			return &billingv1.CommitQuotaResponse{Success: false, ErrorMessage: fmt.Sprintf("async settlement not accepted: %v", err)}, nil
		}
		return &billingv1.CommitQuotaResponse{
			Success:                true,
			CommittedAmount:        0, // provisional; authoritative amount written by the worker
			AsyncEnqueued:          true,
			DurableQuotaWritebacks: s.durableQuotaWritebacks,
		}, nil
	}

	// v0.18 P2 C5: instrument the SYNC commit path only. The async branch
	// above returns before this point (the actual settlement happens in the
	// worker, which observes mode=async in runCommitPipeline), so the sync
	// histogram only sees real synchronous commits — placing the Observe in
	// CommitQuotaWithUsage would double-count async commits into the sync
	// label (review 2026-08-11).
	commitStart := time.Now()
	committedAmount, refundAmount, result, err := s.uc.CommitQuotaWithUsageAndSplit(ctx, req.ReservationId, req.ActualTokens, req.Success, usage)
	if metrics.BillingCommitDuration != nil {
		metrics.BillingCommitDuration.WithLabelValues("sync").Observe(time.Since(commitStart).Seconds())
	}
	if errors.Is(err, biz.ErrSettlementReservationClosed) || errors.Is(err, biz.ErrSettlementAlreadyAccepted) || errors.Is(err, biz.ErrSettlementPayloadConflict) {
		return nil, err
	}
	if errors.Is(err, biz.ErrSettlementReceiptUnavailable) {
		// Receipt or reservation storage could not confirm the outcome.
		return nil, biz.ErrSettlementReceiptUnavailable
	}
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return &billingv1.CommitQuotaResponse{
			Success:      false,
			ErrorMessage: err.Error(),
		}, nil
	}
	if s.reporter != nil && req.Success && req.SubscriptionAccountId > 0 && committedAmount > 0 {
		if reportErr := s.reporter.RecordSubscriptionAccountQuotaUsage(ctx, req.SubscriptionAccountId, req.ReservationId, float64(committedAmount)/float64(biz.AmountScale), time.Now()); reportErr != nil {
			applogger.Log.Warn("subscription account quota reporting failed", zap.String("reservation_id", req.ReservationId), zap.Error(reportErr))
		}
	}

	return &billingv1.CommitQuotaResponse{
		Success:                true,
		CommittedAmount:        committedAmount,
		RefundAmount:           refundAmount,
		SubscriptionCost:       result.SubscriptionCost,
		DurableQuotaWritebacks: s.durableQuotaWritebacks,
		BalanceCost:            result.BalanceCost,
	}, nil
}

func (s *BillingService) RenewQuotaReservation(ctx context.Context, req *billingv1.RenewQuotaReservationRequest) (*billingv1.RenewQuotaReservationResponse, error) {
	if !serviceidentity.HasSystemCapability(ctx, billingv1.BillingService_RenewQuotaReservation_FullMethodName) {
		return nil, authorization.ErrDenied
	}
	if req.GetReservationId() == "" || req.GetUserId() == "" || req.GetRequestId() == "" || len(req.GetRequestId()) > 128 {
		return nil, biz.ErrRoutingContextInvalid
	}
	expires, err := s.uc.RenewQuotaReservation(ctx, req.GetReservationId(), req.GetUserId(), req.GetRequestId())
	if err != nil {
		return nil, err
	}
	return &billingv1.RenewQuotaReservationResponse{LeaseExpiresAtUnix: expires.Unix()}, nil
}

func (s *BillingService) ReleaseQuota(ctx context.Context, req *billingv1.ReleaseQuotaRequest) (*billingv1.ReleaseQuotaResponse, error) {
	err := s.uc.ReleaseQuota(ctx, req.ReservationId, req.Reason)
	if err != nil {
		if authz.IsAuthorizationError(err) || errors.Is(err, biz.ErrSettlementAlreadyAccepted) {
			return nil, err
		}
		return &billingv1.ReleaseQuotaResponse{
			Success:      false,
			ErrorMessage: err.Error(),
		}, nil
	}

	return &billingv1.ReleaseQuotaResponse{
		Success: true,
	}, nil
}

func (s *BillingService) GetAccountSnapshot(ctx context.Context, req *billingv1.GetAccountSnapshotRequest) (*billingv1.GetAccountSnapshotResponse, error) {
	account, err := s.uc.GetAccountSnapshot(ctx, req.UserId)
	if err != nil {
		return nil, err
	}

	return &billingv1.GetAccountSnapshotResponse{
		Snapshot: &commonv1.AccountSnapshot{
			UserId:       account.UserID,
			Balance:      account.Balance,
			UsedAmount:   account.UsedAmount,
			RequestCount: account.RequestCount,
			Group:        account.Group,
			GroupRatio:   account.GroupRatio(),
			FrozenAmount: account.FrozenAmount,
		},
	}, nil
}

func (s *BillingService) BatchGetAccountSnapshots(ctx context.Context, req *billingv1.BatchGetAccountSnapshotsRequest) (*billingv1.BatchGetAccountSnapshotsResponse, error) {
	accounts, err := s.uc.BatchGetAccountSnapshots(ctx, req.GetUserIds())
	if err != nil {
		return nil, err
	}

	snapshots := make(map[string]*commonv1.AccountSnapshot, len(accounts))
	for userID, account := range accounts {
		snapshots[userID] = &commonv1.AccountSnapshot{
			UserId:       account.UserID,
			Balance:      account.Balance,
			UsedAmount:   account.UsedAmount,
			RequestCount: account.RequestCount,
			Group:        account.Group,
			GroupRatio:   account.GroupRatio(),
			FrozenAmount: account.FrozenAmount,
		}
	}

	return &billingv1.BatchGetAccountSnapshotsResponse{
		Snapshots: snapshots,
	}, nil
}

func (s *BillingService) TopUpQuota(ctx context.Context, req *billingv1.TopUpQuotaRequest) (*billingv1.TopUpQuotaResponse, error) {
	newQuota, err := s.uc.TopUpQuota(ctx, req.UserId, req.OperatorId, req.Amount, req.Remark, req.RequestId)
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		// Idempotency conflict must surface as a gRPC AlreadyExists error so
		// the caller (admin-api) can map it to HTTP 409 Conflict instead of a
		// business failure (v0.18 P0 design §5.4). Swallowing it into
		// Success:false would lose the error type and yield HTTP 200.
		if errors.Is(err, biz.ErrDuplicateRequest) {
			return nil, status.Error(codes.AlreadyExists, err.Error())
		}
		return &billingv1.TopUpQuotaResponse{
			Success:      false,
			ErrorMessage: err.Error(),
		}, nil
	}

	return &billingv1.TopUpQuotaResponse{
		Success:    true,
		NewBalance: newQuota,
	}, nil
}

func (s *BillingService) PurchaseSubscription(ctx context.Context, req *billingv1.PurchaseSubscriptionRequest) (*billingv1.PurchaseSubscriptionResponse, error) {
	newQuota, err := s.uc.PurchaseSubscription(ctx, req.UserId, req.PriceAmount, req.GroupId, req.Remark, req.RequestId)
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		// Same as TopUpQuota: surface the idempotency conflict as gRPC
		// AlreadyExists so the caller maps it to HTTP 409 (v0.18 P0 §5.4).
		if errors.Is(err, biz.ErrDuplicateRequest) {
			return nil, status.Error(codes.AlreadyExists, err.Error())
		}
		return &billingv1.PurchaseSubscriptionResponse{
			Success:      false,
			ErrorMessage: err.Error(),
		}, nil
	}

	return &billingv1.PurchaseSubscriptionResponse{
		Success:    true,
		NewBalance: newQuota,
	}, nil
}

func (s *BillingService) CreateRedeemCode(ctx context.Context, req *billingv1.CreateRedeemCodeRequest) (*billingv1.CreateRedeemCodeResponse, error) {
	if req.Reason != "" {
		ctx = authorization.WithWriteReason(ctx, req.Reason)
	}
	err := s.uc.CreateRedeemCode(ctx, req.Code, req.Name, req.Amount, req.Count, req.OperatorId)
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return &billingv1.CreateRedeemCodeResponse{
			Success:      false,
			ErrorMessage: err.Error(),
		}, nil
	}

	return &billingv1.CreateRedeemCodeResponse{
		Success: true,
	}, nil
}

func (s *BillingService) CreateRedeemCodesBatch(ctx context.Context, req *billingv1.CreateRedeemCodesBatchRequest) (*billingv1.CreateRedeemCodesBatchResponse, error) {
	if req.Reason != "" {
		ctx = authorization.WithWriteReason(ctx, req.Reason)
	}
	codes, err := s.uc.CreateRedeemCodesBatch(ctx, req.Name, req.Amount, req.Count, req.OperatorId)
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return &billingv1.CreateRedeemCodesBatchResponse{
			Success:      false,
			ErrorMessage: err.Error(),
		}, nil
	}

	return &billingv1.CreateRedeemCodesBatchResponse{
		Success: true,
		Codes:   codes,
	}, nil
}

func (s *BillingService) GetRedeemCode(ctx context.Context, req *billingv1.GetRedeemCodeRequest) (*billingv1.GetRedeemCodeResponse, error) {
	code, err := s.uc.GetRedeemCode(ctx, req.Code)
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return &billingv1.GetRedeemCodeResponse{
			ErrorMessage: err.Error(),
		}, nil
	}

	return &billingv1.GetRedeemCodeResponse{
		RedeemCode: &commonv1.RedeemCode{Revision: code.Revision,
			Code:      code.Code,
			Name:      code.Name,
			Amount:    code.Amount,
			Count:     code.Count,
			Status:    code.Status,
			CreatedBy: code.CreatedBy,
			CreatedAt: toProtoTimestamp(code.CreatedAt),
			UpdatedAt: toProtoTimestamp(code.UpdatedAt),
		},
	}, nil
}

func redeemCodeListOptions(req *billingv1.ListRedeemCodesRequest) (biz.RedeemCodeListOptions, error) {
	if req == nil {
		return biz.RedeemCodeListOptions{}, nil
	}
	options := biz.RedeemCodeListOptions{
		Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status,
		Sort: req.Sort, Order: strings.ToLower(req.Order),
	}
	if options.Status != nil && (*options.Status < biz.RedeemCodeStatusDisabled || *options.Status > biz.RedeemCodeStatusUsed) {
		return biz.RedeemCodeListOptions{}, status.Error(codes.InvalidArgument, "invalid redeem code status")
	}
	switch options.Sort {
	case "", "code", "name", "amount", "status", "created_at":
	default:
		return biz.RedeemCodeListOptions{}, status.Error(codes.InvalidArgument, "invalid redeem code sort field")
	}
	if options.Order != "" && options.Order != "asc" && options.Order != "desc" {
		return biz.RedeemCodeListOptions{}, status.Error(codes.InvalidArgument, "invalid redeem code sort direction")
	}
	return options, nil
}

func (s *BillingService) ListRedeemCodes(ctx context.Context, req *billingv1.ListRedeemCodesRequest) (*billingv1.ListRedeemCodesResponse, error) {
	options, err := redeemCodeListOptions(req)
	if err != nil {
		return nil, err
	}
	codes, total, err := s.uc.ListRedeemCodes(ctx, options)
	if err != nil {
		return nil, err
	}

	redeemCodes := make([]*commonv1.RedeemCode, len(codes))
	for i, code := range codes {
		redeemCodes[i] = &commonv1.RedeemCode{Revision: code.Revision,
			Code:      code.Code,
			Name:      code.Name,
			Amount:    code.Amount,
			Count:     code.Count,
			Status:    code.Status,
			CreatedBy: code.CreatedBy,
			CreatedAt: toProtoTimestamp(code.CreatedAt),
			UpdatedAt: toProtoTimestamp(code.UpdatedAt),
		}
	}

	return &billingv1.ListRedeemCodesResponse{
		Codes: redeemCodes,
		Total: total,
	}, nil
}

func (s *BillingService) SearchRedeemCodes(ctx context.Context, req *billingv1.SearchRedeemCodesRequest) (*billingv1.SearchRedeemCodesResponse, error) {
	codes, err := s.uc.SearchRedeemCodes(ctx, req.Keyword)
	if err != nil {
		return nil, err
	}

	redeemCodes := make([]*commonv1.RedeemCode, len(codes))
	for i, code := range codes {
		redeemCodes[i] = &commonv1.RedeemCode{Revision: code.Revision,
			Code:      code.Code,
			Name:      code.Name,
			Amount:    code.Amount,
			Count:     code.Count,
			Status:    code.Status,
			CreatedBy: code.CreatedBy,
			CreatedAt: toProtoTimestamp(code.CreatedAt),
			UpdatedAt: toProtoTimestamp(code.UpdatedAt),
		}
	}

	return &billingv1.SearchRedeemCodesResponse{
		Codes: redeemCodes,
	}, nil
}

func (s *BillingService) UpdateRedeemCode(ctx context.Context, req *billingv1.UpdateRedeemCodeRequest) (*billingv1.UpdateRedeemCodeResponse, error) {
	if req.Reason != "" {
		ctx = authorization.WithWriteReason(ctx, req.Reason)
	}
	if req.ExpectedRevision != nil {
		ctx = biz.WithExpectedWriteVersion(ctx, *req.ExpectedRevision)
	}
	err := s.uc.UpdateRedeemCode(ctx, req.Code, req.Name, req.Amount, req.Status)
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return &billingv1.UpdateRedeemCodeResponse{
			Success:      false,
			ErrorMessage: err.Error(),
		}, nil
	}

	return &billingv1.UpdateRedeemCodeResponse{
		Success: true,
	}, nil
}

func (s *BillingService) DeleteRedeemCode(ctx context.Context, req *billingv1.DeleteRedeemCodeRequest) (*billingv1.DeleteRedeemCodeResponse, error) {
	if req.Reason != "" {
		ctx = authorization.WithWriteReason(ctx, req.Reason)
	}
	if req.ExpectedRevision != nil {
		ctx = biz.WithExpectedWriteVersion(ctx, *req.ExpectedRevision)
	}
	err := s.uc.DeleteRedeemCode(ctx, req.Code)
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return &billingv1.DeleteRedeemCodeResponse{
			Success:      false,
			ErrorMessage: err.Error(),
		}, nil
	}

	return &billingv1.DeleteRedeemCodeResponse{
		Success: true,
	}, nil
}

func (s *BillingService) RedeemCode(ctx context.Context, req *billingv1.RedeemCodeRequest) (*billingv1.RedeemCodeResponse, error) {
	amount, newQuota, err := s.uc.RedeemCode(ctx, req.UserId, req.Code)
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return &billingv1.RedeemCodeResponse{
			Success:      false,
			ErrorMessage: err.Error(),
		}, nil
	}

	return &billingv1.RedeemCodeResponse{
		Success:    true,
		Amount:     amount,
		NewBalance: newQuota,
	}, nil
}

func (s *BillingService) ListLedger(ctx context.Context, req *billingv1.ListLedgerRequest) (*billingv1.ListLedgerResponse, error) {
	page := req.Page
	pageSize := req.PageSize
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	// Allow up to 1000 for dashboard/statistics queries
	if pageSize > 1000 {
		pageSize = 1000
	}

	var ledgers []*biz.Ledger
	var total int64
	var err error

	// Parse time range
	var startTime, endTime time.Time
	if req.GetStartTime().IsValid() {
		startTime = req.GetStartTime().AsTime()
	}
	if req.GetEndTime().IsValid() {
		endTime = req.GetEndTime().AsTime()
	}

	ledgerType := req.GetType()
	orderBy, order, orderErr := normalizeLedgerOrder(req.GetOrderBy())
	if orderErr != nil {
		return nil, orderErr
	}
	ledgers, total, err = s.uc.ListLedgersWithOptions(ctx, biz.LedgerListOptions{
		UserID: req.UserId, Page: page, PageSize: pageSize, Type: ledgerType,
		StartTime: startTime, EndTime: endTime, SubscriptionAccountID: req.GetSubscriptionAccountId(),
		OrderBy: orderBy, Order: order,
	})
	if err != nil {
		return nil, err
	}

	snapshots, err := s.uc.LedgerRequestSnapshots(ctx, ledgers)
	if err != nil {
		return nil, err
	}
	entries := make([]*commonv1.LedgerEntry, len(ledgers))
	for i, ledger := range ledgers {
		var groupID int64
		var groupKey, hash string
		if snap := snapshots[ledger.ReferenceID]; snap != nil {
			groupKey = snap.GroupKey
			hash, err = snap.Digest()
			if err != nil {
				return nil, err
			}
			if snap.Routing != nil {
				groupID = snap.Routing.GroupID
			}
		}
		entries[i] = &commonv1.LedgerEntry{
			CostFieldsVisible:    ledger.CostFieldsVisible,
			PricingFieldsVisible: ledger.PricingFieldsVisible,
			RoutingGroupId:       groupID, RoutingGroupKey: groupKey, RequestSnapshotHash: hash,
			Id:                     fmt.Sprintf("%d", ledger.ID),
			UserId:                 ledger.UserID,
			Amount:                 ledger.Amount,
			BalanceAfter:           ledger.BalanceAfter,
			Type:                   ledger.Type,
			ReferenceId:            ledger.ReferenceID,
			Remark:                 ledger.Remark,
			CreatedAt:              toProtoTimestamp(ledger.CreatedAt),
			TokenName:              ledger.TokenName,
			ModelName:              ledger.ModelName,
			Quota:                  ledger.Quota,
			PromptTokens:           ledger.PromptTokens,
			CompletionTokens:       ledger.CompletionTokens,
			CacheReadTokens:        ledger.CacheReadTokens,
			CacheCreation_5MTokens: ledger.CacheCreation5mTokens,
			CacheCreation_1HTokens: ledger.CacheCreation1hTokens,
			PromptCost:             ledger.PromptCost,
			CompletionCost:         ledger.CompletionCost,
			CacheReadCost:          ledger.CacheReadCost,
			CacheCreation_5MCost:   ledger.CacheCreation5mCost,
			CacheCreation_1HCost:   ledger.CacheCreation1hCost,
			ShadowCost:             ledger.ShadowCost,
			ChannelId:              ledger.ChannelID,
			SubscriptionAccountId:  ledger.SubscriptionAccountID,
			ElapsedTime:            ledger.ElapsedTime,
			IsStream:               ledger.IsStream,
			Endpoint:               ledger.Endpoint,
			CostSource:             ledger.CostSource,
			SubscriptionCost:       ledger.SubscriptionCost,
			BalanceCost:            ledger.BalanceCost,
			LedgerDedupeKey:        ledger.LedgerDedupeKey,
			Username:               ledger.Username,
			UncachedInputTokens:    ledger.UncachedInputTokens,
			ReportedPromptTokens:   ledger.ReportedPromptTokens,
			ReportedTotalTokens:    ledger.ReportedTotalTokens,
			BillableTotalTokens:    ledger.BillableTotalTokens,
			UsageSemantics:         ledger.UsageSemantics,
			UsageProtocol:          ledger.UsageProtocol,
			UsageFieldShape:        ledger.UsageFieldShape,
			UsageParseStatus:       ledger.UsageParseStatus,
			UsageContractVersion:   ledger.UsageContractVersion,
			CanonicalPresent:       ledger.CanonicalPresent,
			UsageDecisionReason:    ledger.UsageDecisionReason,
			SubsetCandidateCost:    ledger.SubsetCandidateCost,
			ExclusiveCandidateCost: ledger.ExclusiveCandidateCost,
			PricingConfigHash:      ledger.PricingConfigHash,
			RequestedServiceTier:   ledger.RequestedServiceTier,
			ActualServiceTier:      ledger.ActualServiceTier,
			ServiceTierStatus:      ledger.ServiceTierStatus,
			BilledServiceTier:      ledger.BilledServiceTier,
			ServiceTierPolicy:      ledger.ServiceTierPolicy,
			ServiceTierConfigHash:  ledger.ServiceTierConfigHash,
			LongContextPolicy:      ledger.LongContextPolicy,
			PricingTimeBand:        ledger.PricingTimeBand,
			PricingTimezone:        ledger.PricingTimezone,
			PricingTimeUnix:        ledger.PricingTimeUnix,

			LongContextThreshold:   ledger.LongContextThreshold,
			LongContextTier:        ledger.LongContextTier,
			LongContextInputTokens: ledger.LongContextInputTokens,
		}
	}

	return &billingv1.ListLedgerResponse{
		Entries: entries,
		Total:   total,
	}, nil
}

func normalizeLedgerOrder(value string) (string, string, error) {
	parts := strings.Fields(strings.ToLower(strings.TrimSpace(value)))
	if len(parts) == 0 {
		return "created_at", "desc", nil
	}
	allowed := map[string]bool{"id": true, "user_id": true, "type": true, "amount": true, "balance_after": true, "reference_id": true, "created_at": true}
	if len(parts) > 2 || !allowed[parts[0]] {
		return "", "", status.Error(codes.InvalidArgument, "invalid ledger order_by")
	}
	direction := "asc"
	if len(parts) == 2 {
		direction = parts[1]
	}
	if direction != "asc" && direction != "desc" {
		return "", "", status.Error(codes.InvalidArgument, "invalid ledger order direction")
	}
	return parts[0], direction, nil
}

func (s *BillingService) GetLedgerEntry(ctx context.Context, req *billingv1.GetLedgerEntryRequest) (*billingv1.GetLedgerEntryResponse, error) {
	ledger, err := s.uc.GetLedgerByID(ctx, req.GetId())
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		if errors.Is(err, biz.ErrLedgerNotFound) {
			return nil, status.Errorf(codes.NotFound, "ledger entry not found")
		}
		return nil, status.Errorf(codes.Internal, "failed to get ledger entry: %v", err)
	}

	// Resolve the pricing evidence for the detail view (§9 admin usage detail:
	// show the actual per-bucket unit prices, never amounts reverse-derived
	// "prices"). A missing snapshot for a pre-088 hash is not an error — the
	// row simply predates the evidence table — but a genuine lookup failure
	// must be visible: it is an audit-coverage gap, not a rendering detail.
	ctx, err = s.uc.PrepareLedgerPricingVisibility(ctx, []*biz.Ledger{ledger})
	if err != nil {
		return nil, err
	}
	var pricingSnapshot *commonv1.PricingSnapshot
	if ledger.PricingFieldsVisible && ledger.PricingConfigHash != "" {
		snap, snapErr := s.uc.GetPricingSnapshot(ctx, ledger.PricingConfigHash)
		if snapErr == nil && snap != nil {
			pricingSnapshot = pricingSnapshotToProto(snap)
		} else if snapErr != nil && !errors.Is(snapErr, biz.ErrPricingSnapshotNotFound) {
			applogger.Log.Warn("ledger detail: pricing snapshot lookup failed",
				zap.String("ledger_id", fmt.Sprintf("%d", ledger.ID)),
				zap.String("pricing_config_hash", ledger.PricingConfigHash),
				zap.Error(snapErr),
			)
		}
	}

	requestSnapshot, err := s.uc.GetRequestSnapshot(ctx, ledger.ReferenceID)
	if err != nil {
		return nil, err
	}
	var snapshotHash, snapshotJSON, groupKey string
	var groupID int64
	if ledger.CostFieldsVisible && requestSnapshot != nil {
		snapshotHash, err = requestSnapshot.Digest()
		if err != nil {
			return nil, err
		}
		snapshotView := ledgerRequestSnapshotView(requestSnapshot)
		encoded, err := jsonx.Marshal(snapshotView)
		if err != nil {
			return nil, err
		}
		snapshotJSON, groupKey = string(encoded), requestSnapshot.GroupKey
		if requestSnapshot.Routing != nil {
			groupID = requestSnapshot.Routing.GroupID
		}
	}
	return &billingv1.GetLedgerEntryResponse{
		Entry: &commonv1.LedgerEntry{
			CostFieldsVisible:      ledger.CostFieldsVisible,
			PricingFieldsVisible:   ledger.PricingFieldsVisible,
			RoutingGroupId:         groupID,
			RoutingGroupKey:        groupKey,
			RequestSnapshotHash:    snapshotHash,
			RequestSnapshotJson:    snapshotJSON,
			Id:                     fmt.Sprintf("%d", ledger.ID),
			UserId:                 ledger.UserID,
			Amount:                 ledger.Amount,
			BalanceAfter:           ledger.BalanceAfter,
			Type:                   ledger.Type,
			ReferenceId:            ledger.ReferenceID,
			Remark:                 ledger.Remark,
			CreatedAt:              toProtoTimestamp(ledger.CreatedAt),
			TokenName:              ledger.TokenName,
			ModelName:              ledger.ModelName,
			Quota:                  ledger.Quota,
			PromptTokens:           ledger.PromptTokens,
			CompletionTokens:       ledger.CompletionTokens,
			CacheReadTokens:        ledger.CacheReadTokens,
			CacheCreation_5MTokens: ledger.CacheCreation5mTokens,
			CacheCreation_1HTokens: ledger.CacheCreation1hTokens,
			PromptCost:             ledger.PromptCost,
			CompletionCost:         ledger.CompletionCost,
			CacheReadCost:          ledger.CacheReadCost,
			CacheCreation_5MCost:   ledger.CacheCreation5mCost,
			CacheCreation_1HCost:   ledger.CacheCreation1hCost,
			ShadowCost:             ledger.ShadowCost,
			ChannelId:              ledger.ChannelID,
			SubscriptionAccountId:  ledger.SubscriptionAccountID,
			ElapsedTime:            ledger.ElapsedTime,
			IsStream:               ledger.IsStream,
			Endpoint:               ledger.Endpoint,
			CostSource:             ledger.CostSource,
			SubscriptionCost:       ledger.SubscriptionCost,
			BalanceCost:            ledger.BalanceCost,
			LedgerDedupeKey:        ledger.LedgerDedupeKey,
			Username:               ledger.Username,
			UncachedInputTokens:    ledger.UncachedInputTokens,
			ReportedPromptTokens:   ledger.ReportedPromptTokens,
			ReportedTotalTokens:    ledger.ReportedTotalTokens,
			BillableTotalTokens:    ledger.BillableTotalTokens,
			UsageSemantics:         ledger.UsageSemantics,
			UsageProtocol:          ledger.UsageProtocol,
			UsageFieldShape:        ledger.UsageFieldShape,
			UsageParseStatus:       ledger.UsageParseStatus,
			UsageContractVersion:   ledger.UsageContractVersion,
			CanonicalPresent:       ledger.CanonicalPresent,
			UsageDecisionReason:    ledger.UsageDecisionReason,
			SubsetCandidateCost:    ledger.SubsetCandidateCost,
			ExclusiveCandidateCost: ledger.ExclusiveCandidateCost,
			PricingConfigHash:      ledger.PricingConfigHash,
			RequestedServiceTier:   ledger.RequestedServiceTier,
			ActualServiceTier:      ledger.ActualServiceTier,
			ServiceTierStatus:      ledger.ServiceTierStatus,
			BilledServiceTier:      ledger.BilledServiceTier,
			ServiceTierPolicy:      ledger.ServiceTierPolicy,
			ServiceTierConfigHash:  ledger.ServiceTierConfigHash,
			LongContextPolicy:      ledger.LongContextPolicy,
			PricingTimeBand:        ledger.PricingTimeBand,
			PricingTimezone:        ledger.PricingTimezone,
			PricingTimeUnix:        ledger.PricingTimeUnix,

			LongContextThreshold:   ledger.LongContextThreshold,
			LongContextTier:        ledger.LongContextTier,
			LongContextInputTokens: ledger.LongContextInputTokens,
			PricingSnapshot:        pricingSnapshot,
		},
	}, nil
}

// pricingSnapshotToProto maps the persisted pricing evidence onto the wire DTO.
func pricingSnapshotToProto(snap *biz.PricingSnapshot) *commonv1.PricingSnapshot {
	if snap == nil {
		return nil
	}
	return &commonv1.PricingSnapshot{
		ConfigHash:            snap.ConfigHash,
		ServiceTier:           snap.ServiceTier,
		ServiceTierPolicy:     snap.ServiceTierPolicy,
		ServiceTierConfigHash: snap.ServiceTierConfigHash,
		LongContextPolicy:     snap.LongContextPolicy,
		PricingTimeBand:       snap.PricingTimeBand,
		PricingTimezone:       snap.PricingTimezone,

		LongContextThreshold:  snap.LongContextThreshold,
		LongContextTier:       snap.LongContextTier,
		ModelName:             snap.ModelName,
		InputPrice:            snap.InputPrice,
		OutputPrice:           snap.OutputPrice,
		CacheReadPrice:        snap.CacheReadPrice,
		CacheCreation_5MPrice: snap.CacheCreation5mPrice,
		CacheCreation_1HPrice: snap.CacheCreation1hPrice,
		GroupRatio:            snap.GroupRatio,
		CacheCreationMode:     snap.CacheCreationMode,
		SnapshotVersion:       snap.SnapshotVersion,
		CreatedAt:             toProtoTimestamp(snap.CreatedAt),
	}
}

func (s *BillingService) AggregateLedgerByDate(ctx context.Context, req *billingv1.AggregateLedgerByDateRequest) (*billingv1.AggregateLedgerByDateResponse, error) {
	ledgerType := req.GetType()
	if ledgerType == "" {
		ledgerType = "consume"
	}

	var startTime, endTime time.Time
	if req.GetStartTime().IsValid() {
		startTime = req.GetStartTime().AsTime()
	}
	if req.GetEndTime().IsValid() {
		endTime = req.GetEndTime().AsTime()
	}

	daily, models, err := s.uc.AggregateLedgerByDate(ctx, req.GetUserId(), ledgerType, startTime, endTime)
	if err != nil {
		return nil, err
	}

	dailyProto := make([]*billingv1.DailyUsage, len(daily))
	var totalQuota, totalPrompt, totalCompletion, totalCacheRead, totalCount int64
	for i, d := range daily {
		dailyProto[i] = &billingv1.DailyUsage{
			Date:                   d.Date,
			Quota:                  d.Quota,
			PromptTokens:           d.PromptTokens,
			CompletionTokens:       d.CompletionTokens,
			CacheReadTokens:        d.CacheReadTokens,
			CacheCreation_5MTokens: d.CacheCreation5mTokens,
			CacheCreation_1HTokens: d.CacheCreation1hTokens,
			UncachedInputTokens:    d.UncachedInputTokens,
			BillableTotalTokens:    d.BillableTotalTokens,
			Count:                  d.Count,
			ElapsedTime:            d.ElapsedTime,
		}
		totalQuota += d.Quota
		totalPrompt += d.PromptTokens
		totalCompletion += d.CompletionTokens
		totalCacheRead += d.CacheReadTokens
		totalCount += d.Count
	}

	modelsProto := make([]*billingv1.ModelUsage, len(models))
	for i, m := range models {
		modelsProto[i] = &billingv1.ModelUsage{
			Model:  m.Model,
			Tokens: m.Tokens,
		}
	}

	return &billingv1.AggregateLedgerByDateResponse{
		Daily:                 dailyProto,
		Models:                modelsProto,
		TotalQuota:            totalQuota,
		TotalPromptTokens:     totalPrompt,
		TotalCompletionTokens: totalCompletion,
		TotalCacheReadTokens:  totalCacheRead,
		TotalCount:            totalCount,
	}, nil
}

func (s *BillingService) AggregateUsage(ctx context.Context, req *billingv1.AggregateUsageRequest) (*billingv1.AggregateUsageResponse, error) {
	filter := biz.UsageFilter{
		GroupBy:               req.GetGroupBy(),
		UserID:                req.GetUserId(),
		ChannelID:             req.GetChannelId(),
		SubscriptionAccountID: req.GetSubscriptionAccountId(),
		Model:                 req.GetModel(),
		Type:                  req.GetType(),
		Limit:                 int(req.GetLimit()),
	}
	if req.GetStartTime().IsValid() {
		filter.StartTime = req.GetStartTime().AsTime()
	}
	if req.GetEndTime().IsValid() {
		filter.EndTime = req.GetEndTime().AsTime()
	}

	buckets, totals, err := s.uc.AggregateUsage(ctx, filter)
	if err != nil {
		return nil, err
	}

	bucketsProto := make([]*billingv1.UsageBucket, len(buckets))
	for i, b := range buckets {
		bucketsProto[i] = &billingv1.UsageBucket{
			UserId:                 b.UserID,
			ChannelId:              b.ChannelID,
			SubscriptionAccountId:  b.SubscriptionAccountID,
			Model:                  b.Model,
			TokenName:              b.TokenName,
			Type:                   b.Type,
			Day:                    b.Day,
			Hour:                   b.Hour,
			Quota:                  b.Quota,
			CostFieldsVisible:      b.CostFieldsVisible,
			UpstreamCost:           b.UpstreamCost,
			GrossProfit:            b.GrossProfit,
			PromptTokens:           b.PromptTokens,
			CompletionTokens:       b.CompletionTokens,
			CacheReadTokens:        b.CacheReadTokens,
			CacheCreation_5MTokens: b.CacheCreation5mTokens,
			CacheCreation_1HTokens: b.CacheCreation1hTokens,
			Count:                  b.Count,
			ElapsedTime:            b.ElapsedTime,
		}
	}

	if totals == nil {
		totals = &biz.UsageTotals{}
	}
	return &billingv1.AggregateUsageResponse{
		Buckets: bucketsProto,
		Totals: &billingv1.UsageTotals{
			Quota:                  totals.Quota,
			CostFieldsVisible:      totals.CostFieldsVisible,
			UpstreamCost:           totals.UpstreamCost,
			GrossProfit:            totals.GrossProfit,
			PromptTokens:           totals.PromptTokens,
			CompletionTokens:       totals.CompletionTokens,
			CacheReadTokens:        totals.CacheReadTokens,
			CacheCreation_5MTokens: totals.CacheCreation5mTokens,
			CacheCreation_1HTokens: totals.CacheCreation1hTokens,
			Count:                  totals.Count,
			ElapsedTime:            totals.ElapsedTime,
		},
	}, nil
}

func firstPositiveInt64(values ...int64) int64 {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

func (s *BillingService) CreatePaymentOrder(ctx context.Context, req *billingv1.CreatePaymentOrderRequest) (*billingv1.PaymentOrderResponse, error) {
	if s.paymentUc == nil {
		return &billingv1.PaymentOrderResponse{Success: false, ErrorMessage: "payment service is not configured"}, nil
	}
	order, err := s.paymentUc.CreateOrder(ctx, biz.CreatePaymentOrderRequest{
		RequestID:   req.GetRequestId(),
		UserID:      req.GetUserId(),
		Channel:     req.GetChannel(),
		AssetType:   req.GetAssetType(),
		AssetAmount: req.GetAssetAmount(),
		MoneyCents:  req.GetMoneyCents(),
		Currency:    req.GetCurrency(),
		GroupID:     req.GetGroupId(),
		PlanID:      req.GetPlanId(),
	})
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return &billingv1.PaymentOrderResponse{Success: false, ErrorMessage: err.Error()}, nil
	}
	return &billingv1.PaymentOrderResponse{Success: true, Order: toProtoPaymentOrder(order)}, nil
}

func (s *BillingService) GetPaymentOrderByTradeNo(ctx context.Context, req *billingv1.GetPaymentOrderByTradeNoRequest) (*billingv1.PaymentOrderResponse, error) {
	if s.paymentUc == nil {
		return &billingv1.PaymentOrderResponse{Success: false, ErrorMessage: "payment service is not configured"}, nil
	}
	order, err := s.paymentUc.GetOrderByTradeNo(ctx, req.GetTradeNo())
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return &billingv1.PaymentOrderResponse{Success: false, ErrorMessage: err.Error()}, nil
	}
	if order == nil {
		return &billingv1.PaymentOrderResponse{Success: false, ErrorMessage: "payment order not found"}, nil
	}
	return &billingv1.PaymentOrderResponse{Success: true, Order: toProtoPaymentOrder(order)}, nil
}

func (s *BillingService) MarkPaymentOrderPaid(ctx context.Context, req *billingv1.MarkPaymentOrderPaidRequest) (*billingv1.PaymentOrderResponse, error) {
	if err := authz.RequireSystem(ctx, s.ownerAuth, "billing.payments.read", "/api.billing.v1.BillingService/MarkPaymentOrderPaid"); err != nil {
		return nil, err
	}
	if s.paymentUc == nil {
		return &billingv1.PaymentOrderResponse{Success: false, ErrorMessage: "payment service is not configured"}, nil
	}
	order, err := s.paymentUc.MarkOrderPaid(ctx, req.GetTradeNo(), req.GetProviderTradeNo())
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return &billingv1.PaymentOrderResponse{Success: false, ErrorMessage: err.Error()}, nil
	}
	return &billingv1.PaymentOrderResponse{Success: true, Order: toProtoPaymentOrder(order)}, nil
}

// MarkPaymentOrderAssetIssued claims a paid order's asset issuance
// (pending -> issued, atomic under row lock). claimed=true in the response
// means THIS call won the claim and the caller may fulfil the asset; on
// fulfilment failure the caller MUST call UnmarkPaymentOrderAssetIssued to
// release the claim. claimed=false means the caller lost (already issued) or
// the order is not issuable — the caller decides from order.asset_issue_status
// (code-review M10).
func (s *BillingService) MarkPaymentOrderAssetIssued(ctx context.Context, req *billingv1.MarkPaymentOrderAssetIssuedRequest) (*billingv1.PaymentOrderResponse, error) {
	if err := authz.RequireSystem(ctx, s.ownerAuth, "billing.payments.read", "/api.billing.v1.BillingService/MarkPaymentOrderAssetIssued"); err != nil {
		return nil, err
	}
	if s.paymentUc == nil {
		return &billingv1.PaymentOrderResponse{Success: false, ErrorMessage: "payment service is not configured"}, nil
	}
	order, claimed, err := s.paymentUc.MarkOrderAssetIssued(ctx, req.GetTradeNo(), req.GetUserId())
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return &billingv1.PaymentOrderResponse{Success: false, ErrorMessage: err.Error()}, nil
	}
	if order == nil {
		return &billingv1.PaymentOrderResponse{Success: false, ErrorMessage: "payment order not found"}, nil
	}
	return &billingv1.PaymentOrderResponse{Success: true, Order: toProtoPaymentOrder(order), Claimed: claimed}, nil
}

// UnmarkPaymentOrderAssetIssued releases a previously claimed order back to
// pending (compensation for a failed fulfilment). No-op when already pending,
// so it is safe to call unconditionally on the failure path.
func (s *BillingService) UnmarkPaymentOrderAssetIssued(ctx context.Context, req *billingv1.UnmarkPaymentOrderAssetIssuedRequest) (*billingv1.PaymentOrderResponse, error) {
	if err := authz.RequireSystem(ctx, s.ownerAuth, "billing.payments.read", "/api.billing.v1.BillingService/UnmarkPaymentOrderAssetIssued"); err != nil {
		return nil, err
	}
	if s.paymentUc == nil {
		return &billingv1.PaymentOrderResponse{Success: false, ErrorMessage: "payment service is not configured"}, nil
	}
	order, _, err := s.paymentUc.UnmarkOrderAssetIssued(ctx, req.GetTradeNo())
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return &billingv1.PaymentOrderResponse{Success: false, ErrorMessage: err.Error()}, nil
	}
	if order == nil {
		return &billingv1.PaymentOrderResponse{Success: false, ErrorMessage: "payment order not found"}, nil
	}
	return &billingv1.PaymentOrderResponse{Success: true, Order: toProtoPaymentOrder(order)}, nil
}

func (s *BillingService) ListPaymentOrders(ctx context.Context, req *billingv1.ListPaymentOrdersRequest) (*billingv1.ListPaymentOrdersResponse, error) {
	if s.paymentUc == nil {
		return &billingv1.ListPaymentOrdersResponse{}, nil
	}
	orders, total, err := s.paymentUc.ListOrders(ctx, biz.ListPaymentOrdersRequest{
		Page:      req.GetPage(),
		PageSize:  req.GetPageSize(),
		UserID:    req.GetUserId(),
		Status:    req.GetStatus(),
		Channel:   req.GetChannel(),
		TradeNo:   req.GetTradeNo(),
		StartTime: req.GetStartTime(),
		EndTime:   req.GetEndTime(),
	})
	if err != nil {
		return nil, err
	}
	resp := &billingv1.ListPaymentOrdersResponse{Total: total}
	for _, order := range orders {
		resp.Orders = append(resp.Orders, toProtoPaymentOrder(order))
	}
	return resp, nil
}

func (s *BillingService) HandleAlipayNotify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeNotifyResponse(w, false)
		return
	}
	if s.alipayVerifier == nil {
		writeNotifyResponse(w, false)
		return
	}
	notify, err := s.alipayVerifier.VerifyNotify(r.Context(), parseFormValues(r))
	if err != nil {
		writeNotifyResponse(w, false)
		return
	}
	if !notify.Success {
		writeNotifyResponse(w, true)
		return
	}
	if s.paymentUc == nil {
		writeNotifyResponse(w, false)
		return
	}
	// Code-review 2026-07-30 billing-L5: cross-check the signature-verified
	// notify against the local order before marking the order paid. The
	// Alipay signature guarantees the params were not tampered with in
	// transit, but it does NOT guarantee the (signed) out_trade_no /
	// total_amount / app_id belong to *this* deployment's order book.
	// A replayed, misrouted, or misconfigured-app callback would otherwise
	// flip any matching local order to paid. We reject (and let Alipay
	// retry) when:
	//   - the notify carries an app_id that does not match the configured
	//     merchant app id (catches misconfigured-app / substitution);
	//   - the notify carries a total_amount that does not match the local
	//     order's MoneyCents (catches amount substitution).
	if mismatch := s.crossCheckAlipayNotify(r.Context(), notify); mismatch != "" {
		writeNotifyResponse(w, false)
		return
	}
	order, err := s.paymentUc.AcceptVerifiedNotify(r.Context(), notify)
	if err != nil {
		writeNotifyResponse(w, false)
		return
	}
	applogger.Log.Info("alipay notify accepted",
		zap.String("order_sha256", fmt.Sprintf("%x", sha256.Sum256([]byte(notify.TradeNo)))),
		zap.String("order_status", order.Status),
		zap.String("asset_issue_status", order.AssetIssueStatus))
	writeNotifyResponse(w, true)
}

// crossCheckAlipayNotify validates the signature-verified Alipay notify
// against the local order book and the locally-configured merchant app id.
// It returns a non-empty human-readable reason string when the notify must be
// rejected (and an empty string when it is safe to proceed). The reason is
// used only for logging at the call site; it is never returned to Alipay.
func (s *BillingService) crossCheckAlipayNotify(ctx context.Context, notify *biz.PaymentNotify) string {
	if notify == nil {
		return "nil notify"
	}
	// app_id cross-check: skip when the deployment has not configured a
	// merchant app id (preserves legacy behaviour for unconfigured installs).
	if s.expectedAlipayAppID != "" &&
		!strings.EqualFold(s.expectedAlipayAppID, notify.AppID) {
		return fmt.Sprintf("alipay app_id mismatch: notify=%q configured=%q", notify.AppID, s.expectedAlipayAppID)
	}
	// The usecase checks amount and channel against the local order without
	// requiring a user session or querying the provider from this callback.
	return ""
}

func (s *BillingService) RefundPaymentOrder(ctx context.Context, req *billingv1.RefundPaymentOrderRequest) (*billingv1.RefundPaymentOrderResponse, error) {
	if s.refundUc == nil {
		return &billingv1.RefundPaymentOrderResponse{Success: false, ErrorMessage: "refund service is not configured"}, nil
	}
	res, err := s.refundUc.RefundSubscriptionOrder(ctx, biz.RefundRequest{
		TradeNo:  req.GetTradeNo(),
		Reason:   req.GetReason(),
		Policy:   biz.RefundPolicy(req.GetPolicy()),
		Operator: req.GetOperatorId(),
	})
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return &billingv1.RefundPaymentOrderResponse{Success: false, ErrorMessage: err.Error()}, nil
	}
	return &billingv1.RefundPaymentOrderResponse{
		Success:              true,
		RefundedQuota:        res.RefundedQuota,
		BalanceAfter:         res.BalanceAfter,
		SubscriptionId:       res.SubscriptionID,
		SubscriptionAction:   res.SubscriptionAct,
		LedgerDedupeKey:      res.LedgerDedupeKey,
		ExternalRefundStatus: res.ExternalRefundStatus,
	}, nil
}

func (s *BillingService) SubscriptionOperationReport(ctx context.Context, req *billingv1.SubscriptionOperationReportRequest) (*billingv1.SubscriptionOperationReportResponse, error) {
	if s.reportUc == nil {
		return &billingv1.SubscriptionOperationReportResponse{Success: false, ErrorMessage: "report service is not configured"}, nil
	}
	var startTime, endTime time.Time
	if req.GetStartTime() > 0 {
		startTime = time.Unix(req.GetStartTime(), 0)
	}
	if req.GetEndTime() > 0 {
		endTime = time.Unix(req.GetEndTime(), 0)
	}
	report, err := s.reportUc.BuildReport(ctx, startTime, endTime, req.GetPlanId(), req.GetGroupId(), req.GetUserId())
	if err != nil {
		if authz.IsAuthorizationError(err) {
			return nil, err
		}
		return &billingv1.SubscriptionOperationReportResponse{Success: false, ErrorMessage: err.Error()}, nil
	}
	resp := &billingv1.SubscriptionOperationReportResponse{
		Success:            true,
		TotalRevenueQuota:  report.TotalRevenueQuota,
		TotalRefundedQuota: report.TotalRefundedQuota,
	}
	for _, r := range report.Rows {
		resp.Rows = append(resp.Rows, &billingv1.PlanOperationRow{
			PlanId:                 r.PlanID,
			PlanName:               r.PlanName,
			GroupId:                r.GroupID,
			NewPurchaseCount:       r.NewPurchaseCount,
			RenewalCount:           r.RenewalCount,
			RefundCount:            r.RefundCount,
			RevenueQuota:           r.RevenueQuota,
			RefundedQuota:          r.RefundedQuota,
			ActiveSubscriptions:    r.ActiveSubscriptions,
			ExpiredSubscriptions:   r.ExpiredSubscriptions,
			RevokedSubscriptions:   r.RevokedSubscriptions,
			SubscriptionUsageQuota: r.SubscriptionUsageQuota,
			BalanceFallbackQuota:   r.BalanceFallbackQuota,
		})
	}
	return resp, nil
}

func toProtoPaymentOrder(order *biz.PaymentOrder) *billingv1.PaymentOrder {
	if order == nil {
		return nil
	}
	return &billingv1.PaymentOrder{
		Id:               order.ID,
		UserId:           order.UserID,
		TradeNo:          order.TradeNo,
		Channel:          order.Channel,
		AssetType:        order.AssetType,
		AssetAmount:      order.AssetAmount,
		MoneyCents:       order.MoneyCents,
		Currency:         order.Currency,
		Status:           order.Status,
		ProviderTradeNo:  order.ProviderTradeNo,
		ProviderPayload:  order.ProviderPayload,
		PayUrl:           order.PayURL,
		AssetIssueStatus: order.AssetIssueStatus,
		GroupId:          order.GroupID,
		PlanId:           order.PlanID,
		PlanSnapshot:     order.PlanSnapshot,
		PaidAt:           toProtoTimestampPtr(order.PaidAt),
		CreatedAt:        toProtoTimestamp(order.CreatedAt),
		UpdatedAt:        toProtoTimestamp(order.UpdatedAt),
	}
}

func toProtoTimestamp(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return &timestamppb.Timestamp{
		Seconds: t.Unix(),
		Nanos:   int32(t.Nanosecond()), // #nosec G115 -- Nanosecond returns [0, 999999999].
	}
}

func toProtoTimestampPtr(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return toProtoTimestamp(*t)
}

func parseFormValues(r *http.Request) map[string]string {
	if err := r.ParseForm(); err != nil {
		return parseQueryValues(r)
	}
	params := make(map[string]string, len(r.Form))
	for key, values := range r.Form {
		if len(values) > 0 {
			params[key] = values[0]
		}
	}
	for key, values := range r.URL.Query() {
		if _, ok := params[key]; !ok && len(values) > 0 {
			params[key] = values[0]
		}
	}
	return params
}

func parseQueryValues(r *http.Request) map[string]string {
	params := map[string]string{}
	for key, values := range r.URL.Query() {
		if len(values) > 0 {
			params[key] = values[0]
		}
	}
	return params
}

func writeNotifyResponse(w http.ResponseWriter, ok bool) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if ok {
		_, _ = w.Write([]byte("success"))
		return
	}
	_, _ = w.Write([]byte("fail"))
}

// HandleReconciliation triggers a billing reconciliation and returns the result as JSON.
func (s *BillingService) HandleReconciliation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	result, err := s.reconUc.RunReconciliation(r.Context())
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = jsonx.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = jsonx.NewEncoder(w).Encode(result)
}

func (s *BillingService) ListReconciliationRuns(ctx context.Context, req *billingv1.ListReconciliationRunsRequest) (*billingv1.ListReconciliationRunsResponse, error) {
	runs, total, err := s.reconUc.ListReconciliationRuns(ctx, req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, err
	}
	resp := &billingv1.ListReconciliationRunsResponse{Total: total}
	for _, run := range runs {
		item, err := reconciliationRunToProto(run)
		if err != nil {
			return nil, err
		}
		resp.Runs = append(resp.Runs, item)
	}
	return resp, nil
}

func (s *BillingService) GetReconciliationRun(ctx context.Context, req *billingv1.GetReconciliationRunRequest) (*billingv1.GetReconciliationRunResponse, error) {
	run, err := s.reconUc.GetReconciliationRun(ctx, req.GetRunId())
	if err != nil {
		return nil, err
	}
	if run == nil {
		return &billingv1.GetReconciliationRunResponse{}, nil
	}
	item, err := reconciliationRunToProto(run)
	if err != nil {
		return nil, err
	}
	return &billingv1.GetReconciliationRunResponse{Run: item}, nil
}

func reconciliationRunToProto(run *biz.ReconciliationResult) (*billingv1.ReconciliationRun, error) {
	if run == nil {
		return nil, nil
	}
	expiredCleaned, err := safecast.IntToInt32(run.ExpiredCleaned)
	if err != nil {
		return nil, err
	}
	totalAccounts, err := safecast.IntToInt32(run.TotalAccounts)
	if err != nil {
		return nil, err
	}
	totalChannels, err := safecast.IntToInt32(run.TotalChannels)
	if err != nil {
		return nil, err
	}
	totalReservations, err := safecast.IntToInt32(run.TotalReservations)
	if err != nil {
		return nil, err
	}
	discrepancyCount, err := safecast.IntToInt32(run.DiscrepancyCount())
	if err != nil {
		return nil, err
	}
	out := &billingv1.ReconciliationRun{IssuesVisible: run.IssuesVisible,
		RunId:             run.RunID,
		RunAt:             run.RunAt.Unix(),
		ExpiredCleaned:    expiredCleaned,
		TotalAccounts:     totalAccounts,
		TotalChannels:     totalChannels,
		TotalReservations: totalReservations,
		DiscrepancyCount:  discrepancyCount,
		Status:            run.Status,
		ErrorMessage:      run.ErrorMessage,
	}
	for _, d := range run.AccountInconsistencies {
		out.Discrepancies = append(out.Discrepancies, &billingv1.ReconciliationDiscrepancy{
			Type:            biz.ReconciliationDiscrepancyTypeAccount,
			UserId:          d.UserID,
			ExpectedQuota:   d.ExpectedQuota,
			ActualQuota:     d.ActualQuota,
			LedgerNetAmount: d.LedgerNetAmount,
			FrozenQuota:     d.FrozenQuota,
		})
	}
	for _, d := range run.ChannelInconsistencies {
		out.Discrepancies = append(out.Discrepancies, &billingv1.ReconciliationDiscrepancy{
			Type:              biz.ReconciliationDiscrepancyTypeChannel,
			ChannelId:         d.ChannelID,
			ExpectedUsedQuota: d.ExpectedUsedQuota,
			ActualUsedQuota:   d.ActualUsedQuota,
			LedgerQuota:       d.LedgerQuota,
			UpstreamCost:      d.UpstreamCost,
			Difference:        d.Difference,
		})
	}
	for _, d := range run.LogInconsistencies {
		out.Discrepancies = append(out.Discrepancies, &billingv1.ReconciliationDiscrepancy{
			Type:        biz.ReconciliationDiscrepancyTypeLog,
			LedgerCount: d.LedgerCount,
			LogCount:    d.LogCount,
			LedgerQuota: d.LedgerQuota,
			LogQuota:    d.LogQuota,
			CountDiff:   d.CountDiff,
			QuotaDiff:   d.QuotaDiff,
		})
	}
	for _, d := range run.SubscriptionInconsistencies {
		out.Discrepancies = append(out.Discrepancies, &billingv1.ReconciliationDiscrepancy{Type: biz.ReconciliationDiscrepancyTypeSubscription, UserId: fmt.Sprintf("%d", d.UserID), SubscriptionId: d.SubscriptionID, Window: d.Window, WindowStart: d.WindowStart, SubscriptionUsedUsd: d.SubscriptionUsedUSD, LedgerSubscriptionCost: d.LedgerSubscriptionCost, SubscriptionDifference: d.Difference})
	}
	for _, d := range run.ReceivableInconsistencies {
		out.Discrepancies = append(out.Discrepancies, &billingv1.ReconciliationDiscrepancy{Type: biz.ReconciliationDiscrepancyTypeReceivable, UserId: d.UserID, PendingReceivableQuota: d.PendingReceivableQuota, OverdraftQuota: d.OverdraftQuota, Difference: d.Difference})
	}
	for _, d := range run.RefundInconsistencies {
		item := &billingv1.ReconciliationDiscrepancy{
			Type: biz.ReconciliationDiscrepancyTypeRefund, TradeNo: d.TradeNo, UserId: d.UserID,
			RefundedOrderCount: d.RefundedOrderCount, RefundedOrderMoneyCents: d.RefundedOrderMoneyCents,
			ReversalLedgerCount: d.ReversalLedgerCount, ReversalLedgerAmount: d.ReversalLedgerAmount, MoneyCentsDiff: d.MoneyCentsDiff,
		}
		// Historical runs contain only the aggregate CNY-cent difference.
		// Do not imply they also recorded the newer fixed-amount comparison.
		if d.TradeNo != "" || d.UserID != "" || d.ExpectedRefundAmount != 0 || d.AmountDiff != 0 {
			item.ExpectedQuota, item.ActualQuota, item.Difference = d.ExpectedRefundAmount, d.ReversalLedgerAmount, d.AmountDiff
		}
		out.Discrepancies = append(out.Discrepancies, item)
	}
	for _, d := range run.StuckIssuanceInconsistencies {
		out.Discrepancies = append(out.Discrepancies, &billingv1.ReconciliationDiscrepancy{Type: biz.ReconciliationDiscrepancyTypeStuckIssuance, TradeNo: d.TradeNo, UserId: d.UserID, GroupId: d.GroupID, PlanId: d.PlanID, MoneyCents: d.MoneyCents, StuckSince: d.StuckSince.Unix()})
	}
	return out, nil
}

func (s *BillingService) SetOwnerAuthorization(c *authz.Client) {
	s.ownerAuth = c
	if s.reconUc != nil {
		s.reconUc.SetAuthorization(c)
	}
	if s.reportUc != nil {
		s.reportUc.SetAuthorization(c)
	}
}
func (s *BillingService) OwnerAuthorizationClient() *authz.Client { return s.ownerAuth }

func (s *BillingService) RecordExecutionEvidence(ctx context.Context, req *billingv1.RecordExecutionEvidenceRequest) (*billingv1.RecordExecutionEvidenceResponse, error) {
	if req == nil || len(req.EventJson) == 0 || len(req.EventJson) > execution.MaxEventBytes {
		return nil, biz.ErrSettlementReceiptInvalid
	}
	var e execution.Event
	if jsonx.Unmarshal(req.EventJson, &e) != nil {
		return nil, biz.ErrSettlementReceiptInvalid
	}
	r, err := s.uc.AcceptExecution(ctx, e, req.PayloadSha256)
	if err != nil {
		return nil, err
	}
	return &billingv1.RecordExecutionEvidenceResponse{Received: r.Received, SettlementAccepted: r.SettlementAccepted, Settled: r.Settled, Status: r.Status, PayloadSha256: r.Digest, CommittedAmount: r.Amount, RealTrafficComparisonJson: r.Comparison}, nil
}
