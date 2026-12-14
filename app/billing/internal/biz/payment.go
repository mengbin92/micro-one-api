package biz

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"micro-one-api/domain/authorization"
	"strconv"
	"sync"
	"time"

	subscriptionbiz "micro-one-api/domain/subscription/biz"
)

const (
	PaymentOrderStatusPending = "pending"
	PaymentOrderStatusPaid    = "paid"
	PaymentOrderStatusClosed  = "closed"

	PaymentAssetIssueStatusPending = "pending"
	PaymentAssetIssueStatusIssued  = "issued"

	PaymentAssetTypeBalance      = "balance"
	PaymentAssetTypeSubscription = "subscription"

	PaymentChannelMock   = "mock"
	PaymentChannelAlipay = "alipay"
	PaymentChannelWechat = "wechat"
)

type PaymentOrder struct {
	ID               int64
	UserID           string
	TradeNo          string
	Channel          string
	AssetType        string
	AssetAmount      int64
	MoneyCents       int64
	Currency         string
	Status           string
	ProviderTradeNo  string
	ProviderPayload  string
	ProviderClaim    string // Internal fencing token for a bounded Native prepay attempt.
	PayURL           string
	AssetIssueStatus string
	GroupID          int64 // Subscription group ID for auto-assignment after payment
	PlanID           int64 // Subscription plan ID for plan-based auto-assignment
	// PlanSnapshot holds the immutable purchase-time view of the plan. It is
	// populated at order creation so fulfillment does not depend on the live
	// plan row (which may be taken off-shelf or edited while the order is
	// pending). Legacy group orders also freeze their price and duration here.
	PlanSnapshot string
	// SubscriptionID is the id of the subscription granted by this order. It is
	// written by the assigner at MarkOrderPaid time and persisted so refunds can
	// resolve the exact subscription to revoke/shorten deterministically (phase
	// 2.3 traceability). Zero for balance orders or orders not yet fulfilled.
	SubscriptionID int64
	// RefundReason holds the free-text reason a refund was applied. It is
	// persisted on a dedicated column so the original ProviderPayload (which
	// may encode the subscription_id used for refund traceability) is
	// preserved (code-review 2026-07-30 billing-L4).
	RefundReason string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	PaidAt       *time.Time
}

type CreatePaymentOrderRequest struct {
	RequestID   string
	UserID      string
	Channel     string
	AssetType   string
	AssetAmount int64
	MoneyCents  int64
	Currency    string
	GroupID     int64 // Optional: subscription group ID for auto-assignment
	PlanID      int64 // Optional: subscription plan ID for auto-assignment
}

type ListPaymentOrdersRequest struct {
	Reconcile bool
	AfterID   int64
	Page      int32
	PageSize  int32
	UserID    string
	Status    string
	Channel   string
	TradeNo   string
	StartTime int64
	EndTime   int64
}

type PaymentProviderOrder struct {
	PayURL          string
	Payload         string
	ProviderTradeNo string
}

type PaymentProviderStatus struct {
	Currency        string
	TotalAmount     int64
	TradeNo         string
	ProviderTradeNo string
	TradeStatus     string
	Paid            bool
	Closed          bool
}

// PaymentReconcileReport describes one bounded pending-order scan. Query
// failures remain visible so operators can distinguish "still pending" from
// "provider could not be checked".
type PaymentReconcileReport struct {
	Scanned       int
	Paid          int
	Closed        int
	StillPending  int
	QueryFailures int
}

type PaymentNotify struct {
	Currency        string
	TradeNo         string
	ProviderTradeNo string
	Success         bool
	Channel         string
	Raw             map[string]string
	// TotalAmount is the provider-reported payment amount (in minor units,
	// e.g. cents) carried from the verified notify params so the caller can
	// cross-check it against the local order's MoneyCents before marking
	// the order paid (code-review 2026-07-30 billing-L5). Zero when the
	// provider does not report an amount.
	TotalAmount int64
	// AppID is the provider-reported merchant app id from the verified notify
	// params. The caller cross-checks it against the locally configured app
	// id to catch order-substitution / misconfigured-app attacks. Empty when
	// the provider does not send an app id.
	AppID string
	// SellerID is the provider-reported seller / payee id from the verified
	// notify params. The caller may cross-check it against the configured
	// seller id. Empty when the provider does not report a seller id.
	SellerID string
}

type PaymentRepo interface {
	CreateOrder(ctx context.Context, order *PaymentOrder) (*PaymentOrder, error)
	GetOrderByTradeNo(ctx context.Context, tradeNo string) (*PaymentOrder, error)
	// AttachProviderResult persists the provider-side identifiers (pay URL,
	// provider trade no, payload) on the pre-inserted pending order after the
	// provider order was created. It returns the reloaded order.
	AttachProviderResult(ctx context.Context, order *PaymentOrder) (*PaymentOrder, error)
	// DeletePendingOrder removes a pre-inserted placeholder that never reached
	// the provider (or whose provider result could not be persisted) so a
	// retry can recreate it. It only deletes rows still pending with no
	// provider trade number. Best-effort: callers ignore the error.
	DeletePendingOrder(ctx context.Context, tradeNo string) error
	ListOrders(ctx context.Context, req ListPaymentOrdersRequest) ([]*PaymentOrder, int64, error)
	MarkOrderPaid(ctx context.Context, tradeNo, providerTradeNo string, issue func(*PaymentOrder, subscriptionbiz.Tx) error) (*PaymentOrder, bool, error)
	MarkOrderClosed(ctx context.Context, tradeNo, providerTradeNo string) (*PaymentOrder, bool, error)
	// MarkOrderRefunded transitions a paid order to refunded, running the
	// revert callback inside the same transaction. Idempotent.
	MarkOrderRefunded(ctx context.Context, tradeNo, reason string, revert func(context.Context, *PaymentOrder, subscriptionbiz.Tx) error) (*PaymentOrder, bool, error)
	// MarkOrderAssetIssued atomically claims a paid order's asset issuance
	// (asset_issue_status pending -> issued) under a row lock, so concurrent
	// callers cannot both claim the same order (code-review M10). ok is true
	// only when THIS call performed the transition. ok=false means the order is
	// not claimable — callers inspect the returned order's AssetIssueStatus to
	// distinguish "already issued" from "refunded / not paid / wrong user".
	MarkOrderAssetIssued(ctx context.Context, tradeNo, userID string) (*PaymentOrder, bool, error)
	// UnmarkOrderAssetIssued compensates a failed issuance (issued -> pending)
	// under a row lock so the order can be claimed and retried. ok is true only
	// when THIS call performed the transition; no-op (ok=false) when the order
	// is absent or already pending.
	UnmarkOrderAssetIssued(ctx context.Context, tradeNo string) (*PaymentOrder, bool, error)
}

type PaymentProviderClaimRepo interface {
	ClaimProviderOrder(context.Context, string) (*PaymentOrder, error)
}

type PaymentProvider interface {
	CreateOrder(ctx context.Context, order *PaymentOrder) (*PaymentProviderOrder, error)
}

type PaymentStatusQuerier interface {
	QueryOrder(ctx context.Context, order *PaymentOrder) (*PaymentProviderStatus, error)
}

type PaymentNotifyVerifier interface {
	VerifyNotify(ctx context.Context, params map[string]string) (*PaymentNotify, error)
}

type PaymentUsecase struct {
	reconcileMu       sync.Mutex
	reconcileAfterID  int64
	authorization     authorization.Resolver
	purchaseValidator interface {
		ValidateRenewalContract(context.Context, int64, int64, *subscriptionbiz.SubscriptionContract) error
	}
	repo        PaymentRepo
	provider    PaymentProvider
	issuer      PaymentAssetIssuer
	assigner    SubscriptionAssigner // Optional: assigns subscription after payment
	snapshotter PlanSnapshotter      // Optional: captures plan snapshot at order creation
}

type PaymentAssetIssuer interface {
	IssueBalance(ctx context.Context, order *PaymentOrder) error
	// IssueBalanceInTx issues the balance top-up inside the caller's
	// transaction so the wallet credit commits or rolls back with the
	// payment order status transition (code-review 2026-07-30 H2).
	// Implementations that cannot run in-tx may fall back to the
	// standalone IssueBalance path, in which case the caller must not
	// claim atomicity.
	IssueBalanceInTx(ctx context.Context, tx subscriptionbiz.Tx, order *PaymentOrder) error
}

// SubscriptionAssigner is an optional interface that payment issuers can
// implement to automatically assign subscriptions after payment.
type SubscriptionAssigner interface {
	// AssignSubscriptionAfterPayment is the legacy non-tx entry point used
	// by in-memory test fakes.
	AssignSubscriptionAfterPayment(ctx context.Context, order *PaymentOrder) error
	// AssignSubscriptionAfterPaymentInTx fulfils the subscription grant
	// inside the caller's transaction so the grant and the payment order
	// status transition commit atomically (code-review 2026-07-30
	// billing-H2). Implementations may fall back to the non-tx path when
	// tx is nil.
	AssignSubscriptionAfterPaymentInTx(ctx context.Context, tx subscriptionbiz.Tx, order *PaymentOrder) error
}

func NewPaymentUsecase(repo PaymentRepo, provider PaymentProvider, issuer PaymentAssetIssuer) *PaymentUsecase {
	return &PaymentUsecase{repo: repo, provider: provider, issuer: issuer}
}

// NewPaymentUsecaseWithSnapshotter wires a plan snapshotter so subscription
// orders capture an immutable plan view at creation time. The snapshot makes
// fulfillment independent of later on/off-shelf changes to the plan row.
func NewPaymentUsecaseWithSnapshotter(repo PaymentRepo, provider PaymentProvider, issuer PaymentAssetIssuer, snapshotter PlanSnapshotter) *PaymentUsecase {
	return &PaymentUsecase{repo: repo, provider: provider, issuer: issuer, snapshotter: snapshotter}
}

// NewPaymentUsecaseWithAssigner creates a PaymentUsecase with subscription assignment support.
func NewPaymentUsecaseWithAssigner(repo PaymentRepo, provider PaymentProvider, issuer PaymentAssetIssuer, assigner SubscriptionAssigner) *PaymentUsecase {
	return &PaymentUsecase{repo: repo, provider: provider, issuer: issuer, assigner: assigner}
}

// NewPaymentUsecaseWithAssignerAndSnapshotter wires both the subscription
// assigner and the plan snapshotter. This is the production constructor used
// by billing-service so plan-backed subscription orders are off-shelf-safe.
func NewPaymentUsecaseWithAssignerAndSnapshotter(repo PaymentRepo, provider PaymentProvider, issuer PaymentAssetIssuer, assigner SubscriptionAssigner, snapshotter PlanSnapshotter) *PaymentUsecase {
	return &PaymentUsecase{repo: repo, provider: provider, issuer: issuer, assigner: assigner, snapshotter: snapshotter}
}

// SetPlanSnapshotter installs a plan snapshotter on an already-constructed
// usecase. Used by wiring paths that build the usecase before the snapshotter.
func (uc *PaymentUsecase) SetPlanSnapshotter(snapshotter PlanSnapshotter) {
	if uc == nil {
		return
	}
	uc.snapshotter = snapshotter
}

func (uc *PaymentUsecase) CreateOrder(ctx context.Context, req CreatePaymentOrderRequest) (*PaymentOrder, error) {
	if authorization.External(ctx) {
		var err error
		ctx, err = authorization.PrepareSelf(ctx, uc.authorization, "billing.self", "billing.payment.read")
		if err != nil {
			return nil, err
		}
		if _, iam := authorization.QueryScopeFromContext(ctx, "billing.payment.read"); iam {
			facts, err := accountFacts(req.UserID)
			if err != nil {
				return nil, err
			}
			if err := authorization.Require(ctx, "billing.payment.read", facts); err != nil {
				return nil, err
			}
		}
	}
	if err := validateCreatePaymentOrderRequest(req); err != nil {
		return nil, err
	}
	if routed, ok := uc.provider.(*routedPaymentProvider); ok {
		if _, enabled := routed.providers[req.Channel]; !enabled || (req.Channel == PaymentChannelWechat && !routed.wechatEnabled) {
			return nil, fmt.Errorf("payment channel %q is not configured", req.Channel)
		}
	}

	keyed := subscriptionbiz.EntitlementsEnabled() && req.AssetType == PaymentAssetTypeSubscription
	tradeNo := generatePaymentTradeNo(req.UserID)
	keyedRecharge := req.AssetType == PaymentAssetTypeBalance && req.RequestID != ""
	if keyedRecharge {
		tradeNo = subscriptionbiz.RechargeOrderTradeNo(req.UserID, req.Channel, req.RequestID)
	}
	if keyed {
		if req.RequestID == "" || len(req.RequestID) > 128 || req.PlanID <= 0 || uc.snapshotter == nil {
			return nil, ErrRoutingContextInvalid
		}
		sum := sha256.Sum256([]byte(req.UserID + ":" + req.RequestID))
		tradeNo = fmt.Sprintf("S%x", sum[:20])
	}
	if keyed || keyedRecharge {
		existing, err := uc.repo.GetOrderByTradeNo(ctx, tradeNo)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return uc.reusePaymentOrder(ctx, existing, req)
		}
	}

	currency := req.Currency
	if currency == "" {
		currency = "CNY"
	}
	order := &PaymentOrder{
		UserID:           req.UserID,
		TradeNo:          tradeNo,
		Channel:          req.Channel,
		AssetType:        req.AssetType,
		AssetAmount:      req.AssetAmount,
		MoneyCents:       req.MoneyCents,
		Currency:         currency,
		Status:           PaymentOrderStatusPending,
		AssetIssueStatus: PaymentAssetIssueStatusPending,
		GroupID:          req.GroupID,
		PlanID:           req.PlanID,
		CreatedAt:        time.Now(),
		UpdatedAt:        time.Now(),
	}
	// Phase 2: capture the plan snapshot at creation time so fulfillment is
	// decoupled from later on/off-shelf changes. Balance orders leave the
	// column NULL; group-only subscriptions capture their snapshot below.
	if order.AssetType == PaymentAssetTypeSubscription && order.PlanID > 0 && uc.snapshotter != nil {
		snapshot, snapErr := uc.snapshotter.CapturePlanSnapshot(ctx, order.PlanID)
		if snapErr != nil {
			return nil, fmt.Errorf("capture plan snapshot: %w", snapErr)
		}
		if snapshot.PriceConversion != nil {
			if order.Currency != "CNY" {
				return nil, ErrRoutingContextInvalid
			}
			if snapshot.PriceQuota <= 0 || snapshot.PriceQuota > math.MaxInt64/100 || snapshot.ValidityDays <= 0 {
				return nil, subscriptionbiz.ErrSubscriptionPlanNotSaleable
			}
			order.MoneyCents = snapshot.PriceQuota * 100
			order.AssetAmount = int64(snapshot.ValidityDays)
		}
		if keyed {
			if snapshot.PlanID <= 0 || snapshot.PriceQuota <= 0 || snapshot.PriceQuota > math.MaxInt64/100 || snapshot.ValidityDays <= 0 {
				return nil, subscriptionbiz.ErrSubscriptionPlanNotSaleable
			}
			if uc.purchaseValidator == nil {
				return nil, ErrRequestSnapshotUnavailable
			}
			user, err := strconv.ParseInt(req.UserID, 10, 64)
			if err != nil {
				return nil, ErrRoutingContextInvalid
			}
			if err := uc.purchaseValidator.ValidateRenewalContract(ctx, user, snapshot.GroupID, snapshot.Contract); err != nil {
				return nil, err
			}
			order.MoneyCents = snapshot.PriceQuota * 100
			order.AssetAmount = int64(snapshot.ValidityDays)
			order.GroupID = snapshot.GroupID
		}
		ApplyPlanSnapshotToOrder(order, snapshot)
	}
	if order.AssetType == PaymentAssetTypeSubscription && order.PlanID == 0 {
		groupSnapshotter, ok := uc.assigner.(GroupSnapshotter)
		if !ok {
			return nil, ErrRequestSnapshotUnavailable
		}
		snapshot, err := groupSnapshotter.CaptureGroupSnapshot(ctx, order.GroupID)
		if err != nil {
			return nil, err
		}
		if order.Currency != "CNY" {
			return nil, ErrRoutingContextInvalid
		}
		if snapshot.PriceQuota <= 0 || snapshot.PriceQuota > math.MaxInt64/100 || snapshot.ValidityDays <= 0 {
			return nil, subscriptionbiz.ErrSubscriptionPlanNotSaleable
		}
		order.MoneyCents = snapshot.PriceQuota * 100
		order.AssetAmount = int64(snapshot.ValidityDays)
		ApplyPlanSnapshotToOrder(order, snapshot)
	}
	// Pre-insert the row before calling the provider: the deterministic
	// trade_no unique key turns concurrent duplicate (user, request) calls
	// into a single provider order — the loser's insert fails and it
	// returns the winner's row instead of minting an orphan provider
	// order that the database dedupe would discard anyway.
	created, err := uc.repo.CreateOrder(ctx, order)
	if err != nil {
		if existing, lookupErr := uc.repo.GetOrderByTradeNo(ctx, tradeNo); lookupErr == nil && existing != nil {
			return uc.reusePaymentOrder(ctx, existing, req)
		}
		return nil, err
	}
	order = created
	return uc.createProviderOrder(ctx, order)
}

func (uc *PaymentUsecase) createProviderOrder(ctx context.Context, order *PaymentOrder) (*PaymentOrder, error) {
	if order.Channel == PaymentChannelWechat {
		claims, ok := uc.repo.(PaymentProviderClaimRepo)
		if !ok {
			return nil, errors.New("payment provider claim storage is unavailable")
		}
		var err error
		order, err = claims.ClaimProviderOrder(ctx, order.TradeNo)
		if err != nil {
			return nil, err
		}
		if order == nil {
			return nil, errors.New("payment order not found")
		}
		if order.ProviderClaim == "" {
			return order, nil
		}
	}
	providerOrder, err := uc.provider.CreateOrder(ctx, order)
	if err != nil {
		// A remote timeout can follow successful acceptance; keep the order for reconciliation.
		if order.Channel == PaymentChannelWechat {
			return order, nil
		}
		_ = uc.repo.DeletePendingOrder(ctx, order.TradeNo)
		return nil, err
	}
	if providerOrder != nil {
		order.PayURL = providerOrder.PayURL
		order.ProviderPayload = providerOrder.Payload
		order.ProviderTradeNo = providerOrder.ProviderTradeNo
	}
	attached, err := uc.repo.AttachProviderResult(ctx, order)
	if err != nil {
		return nil, err
	}
	return attached, nil
}

func (uc *PaymentUsecase) GetOrderByTradeNo(ctx context.Context, tradeNo string) (*PaymentOrder, error) {
	var authErr error
	ctx, authErr = prepareBilling(ctx, uc.authorization, "billing.payments.read", "billing.payment.read")
	if authErr != nil {
		return nil, authErr
	}
	if tradeNo == "" {
		return nil, errors.New("trade_no is required")
	}
	order, err := uc.repo.GetOrderByTradeNo(ctx, tradeNo)
	if err != nil || order == nil {
		return order, err
	}
	if _, iam := authorization.QueryScopeFromContext(ctx, "billing.payment.read"); iam {
		facts, err := paymentFacts(order)
		if err != nil {
			return nil, err
		}
		if err := authorization.Require(ctx, "billing.payment.read", facts); err != nil {
			return nil, err
		}
	}
	return uc.refreshProviderStatus(ctx, order)
}

func (uc *PaymentUsecase) ListOrders(ctx context.Context, req ListPaymentOrdersRequest) ([]*PaymentOrder, int64, error) {
	var authErr error
	ctx, authErr = prepareBilling(ctx, uc.authorization, "billing.payments.list", "billing.payment.list")
	if authErr != nil {
		return nil, 0, authErr
	}
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 20
	}
	if req.PageSize > 100 {
		req.PageSize = 100
	}
	return uc.repo.ListOrders(ctx, req)
}

// ReconcilePendingOrders actively converges provider callbacks that were lost.
// The scan is bounded and only touches provider-backed pending orders; normal
// user reads remain a separate path.
func (uc *PaymentUsecase) ReconcilePendingOrders(ctx context.Context, limit int32) (PaymentReconcileReport, error) {
	if uc == nil || uc.repo == nil {
		return PaymentReconcileReport{}, errors.New("payment service is not configured")
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	uc.reconcileMu.Lock()
	defer uc.reconcileMu.Unlock()
	orders, _, err := uc.repo.ListOrders(ctx, ListPaymentOrdersRequest{Page: 1, PageSize: limit, Status: PaymentOrderStatusPending, Reconcile: true, AfterID: uc.reconcileAfterID})
	if err != nil {
		return PaymentReconcileReport{}, err
	}
	if len(orders) < int(limit) {
		uc.reconcileAfterID = 0
	} else {
		uc.reconcileAfterID = orders[len(orders)-1].ID
	}
	report := PaymentReconcileReport{Scanned: len(orders)}
	for _, order := range orders {
		updated, err := uc.refreshProviderStatus(ctx, order)
		if err != nil {
			report.QueryFailures++
			continue
		}
		switch updated.Status {
		case PaymentOrderStatusPaid:
			report.Paid++
		case PaymentOrderStatusClosed:
			report.Closed++
		case PaymentOrderStatusPending:
			report.StillPending++
		}
	}
	return report, nil
}

// AcceptVerifiedNotify is called only after provider signature verification.
// Callbacks have no user session: read the local order directly, without the
// user-read authorization or provider refresh that could issue assets early.
func (uc *PaymentUsecase) AcceptVerifiedNotify(ctx context.Context, notify *PaymentNotify) (*PaymentOrder, error) {
	if notify == nil || notify.TotalAmount <= 0 {
		return nil, errors.New("payment notify amount is required")
	}
	order, err := uc.repo.GetOrderByTradeNo(ctx, notify.TradeNo)
	if err != nil {
		return nil, err
	}
	if order == nil || order.Channel != notify.Channel || order.MoneyCents != notify.TotalAmount || !notify.Success ||
		(order.Channel == PaymentChannelWechat && (notify.Currency != order.Currency || notify.ProviderTradeNo == "")) {
		return nil, errors.New("payment notify does not match local order")
	}
	return uc.MarkOrderPaid(ctx, notify.TradeNo, notify.ProviderTradeNo)
}

func (uc *PaymentUsecase) MarkOrderPaid(ctx context.Context, tradeNo, providerTradeNo string) (*PaymentOrder, error) {
	if tradeNo == "" {
		return nil, errors.New("trade_no is required")
	}
	// Code-review 2026-07-30 billing-H2: the issue callback now receives the
	// outer *gorm.DB so the wallet credit (IssueBalanceInTx) and the
	// subscription grant (AssignSubscriptionAfterPaymentInTx) commit or roll
	// back with the payment order status transition. A failure after the grant
	// (e.g. the payment_orders Updates or the commit) now rolls back the
	// wallet/subscription credit, so a replayed payment callback cannot
	// double-credit.
	order, _, err := uc.repo.MarkOrderPaid(ctx, tradeNo, providerTradeNo, func(order *PaymentOrder, tx subscriptionbiz.Tx) error {
		if order.AssetType == PaymentAssetTypeBalance {
			if tx != nil {
				if err := uc.issuer.IssueBalanceInTx(ctx, tx, order); err != nil {
					return err
				}
			} else {
				if err := uc.issuer.IssueBalance(ctx, order); err != nil {
					return err
				}
			}
		}
		if order.AssetType == PaymentAssetTypeSubscription {
			if order.PlanID <= 0 && order.GroupID <= 0 {
				return errors.New("subscription group_id is required")
			}
			if uc.assigner == nil {
				return errors.New("subscription assigner is not configured")
			}
			if err := uc.assigner.AssignSubscriptionAfterPaymentInTx(ctx, tx, order); err != nil {
				return fmt.Errorf("assign subscription after payment: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, errors.New("payment order not found")
	}
	return order, nil
}

// MarkOrderAssetIssued claims the asset issuance of a paid order
// (pending -> issued, atomic under row lock). The caller must fulfil the asset
// (grant the subscription / credit the balance) only when ok is true, and MUST
// call UnmarkOrderAssetIssued to release the claim if fulfilment fails. This is
// the idempotency seam for the admin completion endpoint (code-review M10): a
// concurrent or replayed completion can only ever win the claim once, so the
// asset cannot be double-issued.
func (uc *PaymentUsecase) MarkOrderAssetIssued(ctx context.Context, tradeNo, userID string) (*PaymentOrder, bool, error) {
	if tradeNo == "" {
		return nil, false, errors.New("trade_no is required")
	}
	return uc.repo.MarkOrderAssetIssued(ctx, tradeNo, userID)
}

// UnmarkOrderAssetIssued releases a previously claimed order back to pending
// (issued -> pending, atomic under row lock). It is a no-op when the order is
// already pending, so the compensation path is safe to call unconditionally
// after a failed fulfilment.
func (uc *PaymentUsecase) UnmarkOrderAssetIssued(ctx context.Context, tradeNo string) (*PaymentOrder, bool, error) {
	if tradeNo == "" {
		return nil, false, errors.New("trade_no is required")
	}
	return uc.repo.UnmarkOrderAssetIssued(ctx, tradeNo)
}

func (uc *PaymentUsecase) refreshProviderStatus(ctx context.Context, order *PaymentOrder) (*PaymentOrder, error) {
	if order.Status != PaymentOrderStatusPending || (order.Channel != PaymentChannelAlipay && order.Channel != PaymentChannelWechat) {
		return order, nil
	}
	querier, ok := uc.provider.(PaymentStatusQuerier)
	if !ok {
		return order, nil
	}
	status, err := querier.QueryOrder(ctx, order)
	if err != nil {
		return order, fmt.Errorf("query payment provider status: %w", err)
	}
	if status == nil {
		return order, errors.New("payment provider returned empty status")
	}
	return uc.applyProviderStatus(ctx, order, status)
}

func (uc *PaymentUsecase) applyProviderStatus(ctx context.Context, order *PaymentOrder, status *PaymentProviderStatus) (*PaymentOrder, error) {
	providerTradeNo := firstNonEmptyString(status.ProviderTradeNo, order.ProviderTradeNo)
	if status.Paid {
		if status.TradeNo != order.TradeNo || status.TotalAmount != order.MoneyCents ||
			(order.Channel == PaymentChannelWechat && (status.Currency != order.Currency || status.ProviderTradeNo == "")) {
			return order, errors.New("payment provider order or amount does not match local order")
		}
		paid, err := uc.MarkOrderPaid(ctx, order.TradeNo, providerTradeNo)
		if err != nil {
			return nil, err
		}
		return paid, nil
	}
	if status.Closed {
		if status.TradeNo != order.TradeNo {
			return order, errors.New("payment provider order does not match local order")
		}
		closed, _, err := uc.repo.MarkOrderClosed(ctx, order.TradeNo, providerTradeNo)
		if err != nil {
			return nil, err
		}
		if closed != nil {
			return closed, nil
		}
	}
	return order, nil
}

func validateCreatePaymentOrderRequest(req CreatePaymentOrderRequest) error {
	if req.UserID == "" {
		return errors.New("user_id is required")
	}
	if req.AssetType != PaymentAssetTypeBalance && req.AssetType != PaymentAssetTypeSubscription {
		return fmt.Errorf("unsupported payment asset type %q", req.AssetType)
	}
	if req.AssetType == PaymentAssetTypeBalance && len(req.RequestID) > 128 {
		return fmt.Errorf("payment request_id exceeds 128 characters")
	}
	if req.AssetAmount <= 0 {
		return errors.New("asset_amount must be positive")
	}
	if req.MoneyCents <= 0 {
		return errors.New("money_cents must be positive")
	}
	switch req.Channel {
	case PaymentChannelMock, PaymentChannelAlipay:
		return nil
	case PaymentChannelWechat:
		if req.MoneyCents > 100000000 || req.AssetType != PaymentAssetTypeBalance || (req.Currency != "" && req.Currency != "CNY") || req.RequestID == "" || len(req.RequestID) > 128 {
			return errors.New("wechat requires a CNY balance order and request_id (1..128 characters)")
		}
		return nil
	default:
		return fmt.Errorf("unsupported payment channel %q", req.Channel)
	}
}

func generatePaymentTradeNo(userID string) string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("PAY%s%d", userID, time.Now().UnixNano())
	}
	return fmt.Sprintf("PAY%s%s%d", userID, hex.EncodeToString(b[:]), time.Now().Unix())
}

type balancePaymentAssetIssuer struct {
	billing *BillingUsecase
}

func NewPaymentAssetIssuer(billing *BillingUsecase) PaymentAssetIssuer {
	return &balancePaymentAssetIssuer{billing: billing}
}

func (i *balancePaymentAssetIssuer) IssueBalance(ctx context.Context, order *PaymentOrder) error {
	if i == nil || i.billing == nil {
		return errors.New("payment asset issuer is not configured")
	}
	// The trade_no is carried as the idempotency requestId so the recharge
	// ledger dedupe key is `topup:{user}:payment:{trade_no}` — a replayed
	// callback cannot double-credit even if the MarkOrderPaid guard were
	// bypassed (v0.18 P0 double guard).
	_, err := i.billing.TopUpQuota(ctx, order.UserID, "payment", order.AssetAmount, "payment:"+order.TradeNo, "payment:"+order.TradeNo)
	return err
}

func (i *balancePaymentAssetIssuer) IssueBalanceInTx(ctx context.Context, tx subscriptionbiz.Tx, order *PaymentOrder) error {
	if i == nil || i.billing == nil {
		return errors.New("payment asset issuer is not configured")
	}
	_, err := i.billing.TopUpQuotaInTx(ctx, tx, order.UserID, "payment", order.AssetAmount, "payment:"+order.TradeNo, "payment:"+order.TradeNo)
	return err
}

type mockPaymentProvider struct{}

func NewMockPaymentProvider() PaymentProvider {
	return &mockPaymentProvider{}
}

func (p *mockPaymentProvider) CreateOrder(ctx context.Context, order *PaymentOrder) (*PaymentProviderOrder, error) {
	return &PaymentProviderOrder{
		PayURL:  fmt.Sprintf("mock://payment/%s", order.TradeNo),
		Payload: fmt.Sprintf(`{"trade_no":"%s","channel":"%s"}`, order.TradeNo, order.Channel),
	}, nil
}

type routedPaymentProvider struct {
	providers     map[string]PaymentProvider
	wechatEnabled bool
}

func NewConfiguredPaymentProvider(cfg PaymentConfig, wechat WechatPaymentProvider) PaymentProvider {
	routed := &routedPaymentProvider{providers: map[string]PaymentProvider{
		PaymentChannelMock: NewMockPaymentProvider(),
	}}
	if cfg.Alipay.Enabled {
		routed.providers[PaymentChannelAlipay] = NewAlipayPaymentProvider(cfg.Alipay)
	}
	routed.wechatEnabled = cfg.Wechat.Enabled
	if wechat != nil {
		routed.providers[PaymentChannelWechat] = wechat
	}
	return routed
}

func (p *routedPaymentProvider) CreateOrder(ctx context.Context, order *PaymentOrder) (*PaymentProviderOrder, error) {
	if p == nil || len(p.providers) == 0 {
		return nil, errors.New("payment provider is not configured")
	}
	provider, ok := p.providers[order.Channel]
	if !ok || (order.Channel == PaymentChannelWechat && !p.wechatEnabled) {
		return nil, fmt.Errorf("payment channel %q is not configured", order.Channel)
	}
	return provider.CreateOrder(ctx, order)
}

func (p *routedPaymentProvider) QueryOrder(ctx context.Context, order *PaymentOrder) (*PaymentProviderStatus, error) {
	if p == nil || order == nil {
		return nil, nil
	}
	provider, ok := p.providers[order.Channel]
	if !ok {
		return nil, nil
	}
	querier, ok := provider.(PaymentStatusQuerier)
	if !ok {
		return nil, nil
	}
	return querier.QueryOrder(ctx, order)
}

func matchPaymentOrder(order *PaymentOrder, req CreatePaymentOrderRequest) (*PaymentOrder, error) {
	if req.AssetType == PaymentAssetTypeBalance && (order.MoneyCents != req.MoneyCents || order.AssetAmount != req.AssetAmount || order.Currency != firstNonEmptyString(req.Currency, "CNY")) {
		return nil, ErrRoutingContextConflict
	}
	if order.UserID != req.UserID || order.PlanID != req.PlanID || order.Channel != req.Channel || order.AssetType != req.AssetType {
		return nil, ErrRoutingContextConflict
	}
	if order.AssetType == PaymentAssetTypeSubscription && order.PlanSnapshot != "" {
		snapshot, err := DecodePlanSnapshot(order.PlanSnapshot)
		if err != nil {
			return nil, err
		}
		if snapshot.PriceConversion != nil && (order.Currency != "CNY" || (req.Currency != "" && req.Currency != "CNY")) {
			return nil, ErrRoutingContextInvalid
		}
	}
	return order, nil
}

func (uc *PaymentUsecase) SetSubscriptionPurchaseValidator(v interface {
	ValidateRenewalContract(context.Context, int64, int64, *subscriptionbiz.SubscriptionContract) error
}) {
	uc.purchaseValidator = v
}

// PaymentChannelInfo exposes capabilities without exposing provider credentials.
type PaymentChannelInfo struct {
	Channel     string
	DisplayName string
	Currency    string
	AssetTypes  []string
}

func (uc *PaymentUsecase) ListPaymentChannels() []PaymentChannelInfo {
	channels := []PaymentChannelInfo{}
	routed, ok := uc.provider.(*routedPaymentProvider)
	if !ok {
		return channels
	}
	if _, ok := routed.providers[PaymentChannelAlipay]; ok {
		channels = append(channels, PaymentChannelInfo{Channel: PaymentChannelAlipay, DisplayName: "Alipay", Currency: "CNY", AssetTypes: []string{PaymentAssetTypeBalance, PaymentAssetTypeSubscription}})
	}
	if _, ok := routed.providers[PaymentChannelWechat]; ok && routed.wechatEnabled {
		channels = append(channels, PaymentChannelInfo{Channel: PaymentChannelWechat, DisplayName: "WeChat Pay", Currency: "CNY", AssetTypes: []string{PaymentAssetTypeBalance}})
	}
	return channels
}

// Re-enter Native prepay with the original order only after a verified unpaid query.
func (uc *PaymentUsecase) reusePaymentOrder(ctx context.Context, order *PaymentOrder, req CreatePaymentOrderRequest) (*PaymentOrder, error) {
	order, err := matchPaymentOrder(order, req)
	if err != nil {
		return nil, err
	}
	if order.Channel != PaymentChannelWechat || order.Status != PaymentOrderStatusPending || order.PayURL != "" {
		return order, nil
	}
	querier, ok := uc.provider.(PaymentStatusQuerier)
	if !ok {
		return order, nil
	}
	status, err := querier.QueryOrder(ctx, order)
	if err != nil || status == nil {
		return order, nil
	}
	updated, err := uc.applyProviderStatus(ctx, order, status)
	if err != nil {
		return nil, err
	}
	if updated.Status == PaymentOrderStatusPending && (status.TradeStatus == "NOTPAY" || status.TradeStatus == "ORDER_NOT_EXIST") {
		return uc.createProviderOrder(ctx, updated)
	}
	return updated, nil
}
