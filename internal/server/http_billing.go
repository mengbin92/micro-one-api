package server

import (
	"context"
	stderrors "errors"
	"fmt"
	"micro-one-api/domain/execution"
	"micro-one-api/domain/requesttrace"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"go.uber.org/zap"

	billingv1 "micro-one-api/api/billing/v1"
	channelv1 "micro-one-api/api/channel/v1"
	identityv1 "micro-one-api/api/identity/v1"
	billingdomain "micro-one-api/domain/billing"
	"micro-one-api/domain/routing"
	subscriptionbiz "micro-one-api/domain/subscription/biz"
	relaybiz "micro-one-api/internal/biz"
	"micro-one-api/platform/billingclient"
	applogger "micro-one-api/platform/logging"
	"micro-one-api/platform/metrics"
	"micro-one-api/platform/routingdto"

	"micro-one-api/pkg/safecast"
)

// canonicalUsageProducerEnabled reports the §5.3 relay producer feature gate
// (RELAY_CANONICAL_USAGE_PRODUCER). It must stay OFF until every billing/log
// consumer instance is upgraded to the v1 contract; regardless of the gate,
// the legacy token fields are always dual-written with their OLD meanings so
// mixed-version fleets keep behaving identically. Read per call so tests and
// rollout switches take effect without a restart of the process context.
func canonicalUsageProducerEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("RELAY_CANONICAL_USAGE_PRODUCER"))) {
	case "1", "true", "on", "enabled":
		return true
	}
	return false
}

// usageEnvelopeToProto maps the parser verdict onto the v1 wire envelope
// (§6.2). Candidates travel with ambiguous verdicts so billing can settle at
// the lower candidate cost without re-deriving semantics.
func usageEnvelopeToProto(env relaybiz.UsageEnvelope) *billingv1.UsageEnvelope {
	out := &billingv1.UsageEnvelope{
		Reported: &billingv1.ReportedUsageV1{
			PromptTokens:           env.Reported.PromptTokens,
			OutputTokens:           env.Reported.OutputTokens,
			CacheReadTokens:        env.Reported.CacheReadTokens,
			CacheCreation_5MTokens: env.Reported.CacheCreation5mTokens,
			CacheCreation_1HTokens: env.Reported.CacheCreation1hTokens,
			TotalTokens:            env.Reported.TotalTokens,
			SourceProtocol:         env.Reported.SourceProtocol,
			FieldShape:             env.Reported.FieldShape,
		},
		Semantics:      string(env.Semantics),
		ParseStatus:    string(env.ParseStatus),
		DecisionReason: env.DecisionReason,
	}
	if env.Canonical != nil {
		out.Canonical = canonicalUsageToProto(*env.Canonical)
	}
	if env.SubsetCandidate != nil {
		out.SubsetCandidate = canonicalUsageToProto(*env.SubsetCandidate)
	}
	if env.ExclusiveCandidate != nil {
		out.ExclusiveCandidate = canonicalUsageToProto(*env.ExclusiveCandidate)
	}
	return out
}

func canonicalUsageToProto(u relaybiz.CanonicalUsage) *billingv1.CanonicalUsageV1 {
	return &billingv1.CanonicalUsageV1{
		UncachedInputTokens:    u.UncachedInputTokens,
		CacheReadTokens:        u.CacheReadTokens,
		CacheCreation_5MTokens: u.CacheCreation5mTokens,
		CacheCreation_1HTokens: u.CacheCreation1hTokens,
		OutputTokens:           u.OutputTokens,
	}
}

// 配额管理方法

func postResponseContext() (context.Context, context.CancelFunc) {
	return detachedBillingContext(context.Background())
}

func detachedBillingContext(parent context.Context) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	return context.WithTimeout(context.WithoutCancel(parent), postResponseWriteTimeout)
}

func (s *HTTPServer) commitQuotaAfterResponseObserved(parent context.Context, reservationID string, actualTokens int64, success bool, details ...usageLogInput) error {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := detachedBillingContext(context.WithoutCancel(parent))
	defer cancel()
	return s.commitQuota(ctx, reservationID, actualTokens, success, details...)
}

func (s *HTTPServer) ingestUsageLogAfterResponse(in usageLogInput, parents ...context.Context) {
	var parent context.Context = context.Background()
	if len(parents) > 0 && parents[0] != nil {
		parent = parents[0]
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), postResponseWriteTimeout)
	defer cancel()
	s.ingestUsageLog(ctx, in)
}

func (s *HTTPServer) logPostResponseCommitError(err error) {
	if err != nil {
		applogger.Log.Warn("failed to commit quota after response was written", zap.Error(err))
	}
}

func validRelaySession(plan *relaybiz.RelayPlan, hash string) bool {
	return hash == "" || (plan != nil && plan.Auth != nil && billingdomain.ValidSessionScope(plan.Auth.Group, hash))
}

const invalidSessionScope = "invalid session scope"

func (s *HTTPServer) reserveQuota(ctx context.Context, userID, requestID string, estimatedTokens int64, model, channelID string, subscriptionAccountID int64, contexts ...*routing.ResolvedRoutingContext) (*billingv1.ReserveQuotaResponse, error) {
	trace := requesttrace.FromContext(ctx)
	if trace.RootRequestID == "" {
		trace.RootRequestID = requestID
	}
	if trace.Number == 0 {
		trace.Number = 1
	}
	ctx = requesttrace.EnsureAttempt(ctx, trace.Number)
	var routingContext *routing.ResolvedRoutingContext
	if len(contexts) > 0 {
		routingContext = contexts[0]
	}
	if relaybiz.RoutingContextV2Enabled() && routingContext == nil {
		return nil, fmt.Errorf("missing resolved routing context")
	}
	var billingCaps *billingv1.GetRoutingCapabilitiesResponse
	if routingContext != nil {
		if err := routingContext.Validate(); err != nil {
			return nil, err
		}
		capability, err := s.billingClient.GetRoutingCapabilities(ctx, &billingv1.GetRoutingCapabilitiesRequest{})
		billingCaps = capability
		if err != nil || capability.GetRequestSnapshotVersion() != 2 || (routingContext.TokenMode == "fixed" && !capability.GetFixedRouting()) || (subscriptionbiz.EntitlementsEnabled() && !capability.GetSubscriptionContracts()) {
			metrics.RoutingAdmissionRejected.WithLabelValues("reserve", "billing_capability").Inc()
			applogger.Log.Warn("routing admission rejected", zap.String("operation", "reserve"), zap.String("reason", "billing_capability"), zap.String("user_id", userID), zap.Int64("token_id", routingContext.TokenID), zap.String("request_id", requestID), zap.Error(err))
			return nil, fmt.Errorf("billing routing capability unavailable")
		}
	}
	// P3 #6: the model name used for billing is derived from the configured
	// billing_model_source. Callers ALREADY apply BillingModelName at each
	// call site (chat/anthropic/responses/ws) before passing the result as
	// `model` here — this function does NOT re-apply the source. The
	// "internal" name passed in is therefore the billing model name for the
	// configured source, not necessarily plan.ResolvedModel. The client-
	// facing name is threaded via the request context separately where needed.
	req := &billingv1.ReserveQuotaRequest{
		RootRequestId:         trace.RootRequestID,
		AttemptNumber:         trace.Number,
		SourceKind:            trace.SourceKind,
		UpstreamModelId:       trace.UpstreamModelID,
		RoutingContext:        routingdto.ContextToProto(routingContext),
		UserId:                userID,
		RequestId:             requestID,
		EstimatedTokens:       estimatedTokens,
		Model:                 model,
		ChannelId:             channelID,
		SubscriptionAccountId: subscriptionAccountID,
	}
	tier := billingdomain.GetServiceTierRequest(ctx)
	if tier.Protocol == "" {
		tier.Protocol = "unsupported"
	}
	req.RequestedServiceTier, req.ServiceTierProtocol = tier.RequestedServiceTier, tier.Protocol
	req.InputTokenBound, req.OutputTokenBound = tier.InputTokenBound, tier.OutputTokenBound
	req.ServiceTierPricingVersion = billingdomain.ServiceTierPricingVersion
	expectsTierContract := tier.Protocol == "openai_chat" || tier.Protocol == "openai_responses" || tier.RequestedServiceTier == "priority" || tier.RequestedServiceTier == "flex"
	if expectsTierContract {
		if billingCaps == nil {
			var capabilityErr error
			billingCaps, capabilityErr = s.billingClient.GetRoutingCapabilities(ctx, &billingv1.GetRoutingCapabilitiesRequest{})
			if capabilityErr != nil {
				return nil, fmt.Errorf("billing service_tier capability unavailable: %w", capabilityErr)
			}
		}
		if billingCaps.GetServiceTierPricingVersion() != billingdomain.ServiceTierPricingVersion {
			return nil, fmt.Errorf("billing service_tier capability unavailable")
		}
	}
	bound := routing.GetCostBound(ctx)
	if bound.Protocol == routing.StepAudioTTSWSProtocol && (!bound.Valid() || !billingCaps.GetAudioInputActualUnits()) {
		return nil, fmt.Errorf("billing streaming audio capability unavailable")
	}
	pilot := executionPilot(trace.SourceKind, channelID, subscriptionAccountID, trace.UpstreamModelID)
	if pilot && bound.AudioUnits > 0 {
		return nil, fmt.Errorf("metered audio does not support the native execution pilot")
	}
	if bound.Valid() {
		if bound.AudioUnits > 0 && (routingContext == nil || billingCaps.GetAudioInputPricingVersion() != 1) {
			return nil, fmt.Errorf("billing metered audio capability unavailable")
		}
		req.CostBound = &billingv1.RequestCostBound{Protocol: bound.Protocol, InputTokens: bound.InputTokens, UpstreamModel: bound.UpstreamModel, AudioUnits: bound.AudioUnits}
	}
	if pilot {
		if s.executionDelivery == nil {
			return nil, fmt.Errorf("durable execution storage unavailable")
		}
		caps := billingCaps
		if caps == nil {
			var err error
			caps, err = s.billingClient.GetRoutingCapabilities(ctx, &billingv1.GetRoutingCapabilitiesRequest{})
			if err != nil {
				return nil, err
			}
		}
		if caps == nil || caps.ExecutionDeliveryVersion != 1 || caps.UsageContractVersion != 2 || caps.SettlementPolicyVersion != execution.Policy {
			return nil, fmt.Errorf("billing execution capability unavailable")
		}
		channelCaps, err := s.channelClient.GetUsageCapabilities(ctx, &channelv1.GetUsageCapabilitiesRequest{})
		if err != nil {
			return nil, err
		}
		if channelCaps == nil || channelCaps.UsageContractVersion != 2 {
			return nil, fmt.Errorf("channel usage v2 capability unavailable")
		}
		req.ExecutionDeliveryVersion = 1
		req.UsageContractVersion = 2
		req.SettlementPolicyVersion = execution.Policy
	}
	resp, err := s.billingClient.ReserveQuota(ctx, req)
	if err != nil {
		recordRelayQuotaOutcome(ctx, "reserve_error")
		return nil, err
	}
	if resp == nil || !resp.GetSuccess() {
		recordRelayQuotaOutcome(ctx, "reserve_error")
		return resp, stderrors.New(billingErrorMessage(resp, "reserve quota failed"))
	}
	if bound.AudioUnits > 0 && strings.TrimSpace(resp.ReservationId) == "" {
		recordRelayQuotaOutcome(ctx, "reserve_error")
		return nil, fmt.Errorf("billing returned no metered audio reservation ID")
	}
	if expectsTierContract && (resp.GetServiceTierContractVersion() != billingdomain.ServiceTierPricingVersion || ((tier.RequestedServiceTier == "priority" || tier.RequestedServiceTier == "flex") && resp.GetServiceTierPricingVersion() != billingdomain.ServiceTierPricingVersion)) {
		if resp.ReservationId != "" {
			_ = s.releaseQuota(ctx, resp.ReservationId, "billing service_tier contract mismatch")
		}
		return nil, fmt.Errorf("billing service_tier contract mismatch")
	}
	if routingContext != nil && (resp.RequestSnapshotVersion != 2 || resp.RoutingContextHash != routingContext.Digest() || len(resp.RequestSnapshotHash) != 64) {
		if resp.ReservationId != "" {
			_ = s.releaseQuota(ctx, resp.ReservationId, "billing routing capability mismatch")
		}
		return nil, fmt.Errorf("billing routing snapshot mismatch")
	}
	// Older billing replicas do not echo attempt metadata during rolling
	// upgrades. Preserve the submitted identity for detached logs and WS retries.
	if resp.RootRequestId == "" {
		resp.RootRequestId = req.RootRequestId
	}
	if resp.AttemptNumber == 0 {
		resp.AttemptNumber = req.AttemptNumber
	}
	if resp.RequestId == "" {
		resp.RequestId = req.RequestId
	}
	if resp.SourceKind == "" {
		resp.SourceKind = req.SourceKind
	}
	if resp.UpstreamModelId == "" {
		resp.UpstreamModelId = req.UpstreamModelId
	}
	if err := s.prepareDurableAttempt(ctx, resp); err != nil {
		if !stderrors.Is(err, relaybiz.ErrExecutionAlreadyAdmitted) {
			_ = s.releaseQuota(ctx, resp.ReservationId, "local execution intent unavailable")
		}
		return nil, err
	}
	s.keepReservationActive(ctx, userID, resp)
	recordRelayQuotaOutcome(ctx, "reserve_success")
	return resp, nil
}

// The WebSocket write context ends after response.create is sent. Renew
// with the relay pump's cancellation context for the rest of the turn.
type reservationLeaseParent struct{}

func stopUncoveredExecution(ctx context.Context, id string) {
	applogger.Log.Error("quota coverage lost; reconcile request", zap.String("reservation_id", id))
	setRelayObservationResult(ctx, "quota_error")
	if budget, ok := ctx.Value(requestBudgetKey{}).(*requestBudget); ok && budget.abort != nil {
		budget.abort(billingclient.ErrReservationLost)
	}
}

func (s *HTTPServer) keepReservationActive(ctx context.Context, userID string, r *billingv1.ReserveQuotaResponse) {
	if r.GetLeaseExpiresAtUnix() == 0 || r.GetExecutionDeliveryVersion() != 0 {
		return
	}
	if parent, ok := ctx.Value(reservationLeaseParent{}).(context.Context); ok {
		ctx = parent
	}
	leaseCtx, cancel := context.WithCancel(ctx)
	if _, exists := s.reservationLeases.LoadOrStore(r.GetReservationId(), context.CancelFunc(cancel)); exists {
		cancel()
		return
	}
	go func() {
		defer cancel()
		err := billingclient.KeepReservationActive(leaseCtx, s.billingClient, userID, r)
		if _, active := s.reservationLeases.LoadAndDelete(r.GetReservationId()); active && err != nil && leaseCtx.Err() == nil {
			stopUncoveredExecution(ctx, r.GetReservationId())
		}
	}()
}

func (s *HTTPServer) stopReservationLease(id string) {
	if cancel, ok := s.reservationLeases.LoadAndDelete(id); ok {
		cancel.(context.CancelFunc)()
	}
}

func (s *HTTPServer) commitQuota(ctx context.Context, reservationID string, actualTokens int64, success bool, details ...usageLogInput) error {
	_, err := s.commitQuotaWithResponse(ctx, reservationID, actualTokens, success, details...)
	return err
}

func (s *HTTPServer) commitQuotaWithResponse(ctx context.Context, reservationID string, actualTokens int64, success bool, details ...usageLogInput) (*billingv1.CommitQuotaResponse, error) {
	s.stopReservationLease(reservationID)
	if value, ok := s.executionAttempts.Load(reservationID); ok && len(details) > 0 {
		a := value.(*durableAttempt)
		a.mu.Lock()
		u := nativeV2Envelope(a.last)
		a.mu.Unlock()
		details[0].applyEnvelope(u)
		actualTokens = u.BillableTotal()
	}
	if len(details) > 0 && details[0].Usage != nil {
		// Canonical (or conservative ambiguous-candidate) total is the only
		// count allowed into settlement and downstream usage counters. Raw
		// reported totals may omit exclusive cache tokens or double-count
		// subset cache tokens when the upstream omitted total_tokens.
		if canonicalTotal := details[0].billableTokens(); canonicalTotal > 0 {
			actualTokens = canonicalTotal
		}
	}
	req := &billingv1.CommitQuotaRequest{
		ReservationId: reservationID,
		ActualTokens:  actualTokens,
		Success:       success,
	}
	if len(details) > 0 {
		detail := details[0]
		req.ActualAudioUnits = detail.ActualAudioUnits
		req.TokenName = usageTokenName(detail)
		req.Endpoint = detail.Endpoint
		req.PromptTokens = detail.PromptTokens
		req.CompletionTokens = detail.CompletionTokens
		req.CacheReadTokens = detail.CacheReadTokens
		req.CacheCreation_5MTokens = detail.CacheCreation5mTokens
		req.CacheCreation_1HTokens = detail.CacheCreation1hTokens
		req.ElapsedTime = detail.ElapsedTime
		req.IsStream = detail.IsStream
		req.SubscriptionAccountId = detail.SubscriptionAccountID
		req.QuotaTokenId = detail.TokenID
		if detail.SubscriptionAccountID > 0 && detail.SessionWindowLimitUSD > 0 && strings.TrimSpace(detail.SessionHash) != "" {
			if !billingdomain.ValidSessionScope(detail.Group, detail.SessionHash) {
				applogger.Log.Error("invalid session scope after forward", zap.String("reservation_id", reservationID))
				return nil, stderrors.New(invalidSessionScope)
			}
			req.RequireFinalAmount = true
			req.SessionGroup, req.SessionHash = detail.Group, detail.SessionHash
			req.SessionWindowSeconds = min(86400, max(1, int64(s.openAIWSStickyTTL()/time.Second)))
		}
		// v0.11.0 Phase 2 §2.2: stable upstream cost-key inputs.
		req.UpstreamModelId = detail.UpstreamModelID
		req.SourceKind = detail.SourceKind
		req.PromptExclusive = detail.PromptExclusive
		req.ActualServiceTier, req.ServiceTierStatus = detail.ActualServiceTier, detail.ServiceTierStatus
		// §5.3 dual-write: the v1 envelope is sent only when the producer
		// feature gate is on; the legacy fields above always keep their old
		// meanings so old billing consumers are unaffected.
		if detail.Usage != nil && (canonicalUsageProducerEnabled() || detail.TierPricing || detail.Usage.Reported.SourceProtocol == "gemini") {
			req.UsageContractVersion = relaybiz.UsageContractVersionV1
			req.Usage = usageEnvelopeToProto(*detail.Usage)
		}
	}
	billingCtx, cancel := detachedBillingContext(ctx)
	defer cancel()
	_, durable := s.executionAttempts.Load(reservationID)
	resp, err := s.commitQuotaRPCWithRetry(billingCtx, req, durable && success)
	recoveredCommit := false
	if kratoserrors.Reason(err) == billingv1.RoutingBillingErrorReason_SETTLEMENT_PAYLOAD_CONFLICT.String() {
		recordRelayQuotaOutcome(ctx, "commit_error")
		return nil, err
	}
	if err != nil {
		// The commit RPC is idempotent server-side (in-tx row-locked re-entry
		// returns the stored result), but a transport error may still hide an
		// already-persisted commit. Ask billing for the attempt's durable
		// state before declaring settlement lost: a confirmed commit continues
		// the normal success path (usage log, channel counters) instead of
		// leaking a served-but-unlogged request, and an unconfirmed state is
		// logged for operator follow-up instead of silently falling through.
		// The quota outcome is emitted once at the end of the settlement so a
		// recovered commit cannot double-count it.
		if recovered, state := s.recoverCommittedQuota(ctx, reservationID, details...); recovered != nil {
			recoveredCommit = true
			applogger.Log.Info("quota commit recovered from billing attempt state",
				zap.String("reservation_id", reservationID),
				zap.Int64("committed_amount", recovered.GetCommittedAmount()),
				zap.String("attempt_status", state))
			resp = recovered
		} else {
			recordRelayQuotaOutcome(ctx, "commit_error")
			setRelayObservationResult(ctx, "quota_error")
			// Post-forward commit failures must be operator-visible: the upstream
			// already served the request, the reservation is left to the expiry
			// sweeper, and without a log line the only trace is the client's 502.
			applogger.Log.Warn("quota commit RPC failed after upstream served request",
				zap.String("reservation_id", reservationID),
				zap.String("attempt_state", state),
				zap.Error(err))
			return nil, err
		}
	}
	if len(details) > 0 {
		// §5.2: feed the usage-semantics quarantine with the final attempt's
		// parser verdict. Best-effort — billing has already committed. Use a
		// fresh detached, bounded context: three failed commit RPCs may have
		// consumed the commit context's deadline, and the client may disconnect
		// immediately after receiving the response. Neither must cancel the
		// quarantine verdict for the final attempt.
		verdictCtx, verdictCancel := detachedBillingContext(ctx)
		s.reportUsageSemanticVerdict(verdictCtx, details[0])
		verdictCancel()
	}
	if resp == nil || !resp.GetSuccess() {
		recordRelayQuotaOutcome(ctx, "commit_error")
		setRelayObservationResult(ctx, "quota_error")
		return resp, stderrors.New(billingErrorMessage(resp, "commit quota failed"))
	}
	// A failed upstream attempt is released/refunded by billing and therefore
	// has no consume ledger. Do not increment channel/model/token counters for
	// it; doing so was the source of the persistent channel-vs-ledger drift.
	if !success {
		if len(details) > 0 {
			// A final upstream failure is a completed user-request outcome even
			// though it has no billable usage. Keep it in model statistics so
			// error rates have a real denominator; retries that later succeed
			// only report the final successful outcome here.
			s.recordModelUsage(ctx, details[0].ModelName, 0, details[0].ElapsedTime, true)
		}
		recordRelayQuotaOutcome(ctx, "commit_failure_settlement")
		return resp, nil
	}
	// Phase 2.1 async billing: when the billing service enqueues the
	// settlement instead of committing synchronously, the returned amounts are
	// provisional (committed_amount=0). Downstream usage accounting must not
	// rely on provisional values; the worker will finalize the ledger and
	// subscription usage on its own.
	if resp.GetAsyncEnqueued() {
		applogger.Log.Info("commit quota enqueued for async settlement", zap.String("reservation_id", reservationID), zap.Int64("actual_tokens", actualTokens))
		// Channel token usage does not depend on the provisional
		// committed_amount; record it now so the channel stats stay accurate
		// even when billing is settled asynchronously. Subscription-account
		// and session-window accounting must still wait for the authoritative
		// worker result, so they are skipped here.
		if len(details) > 0 {
			s.recordChannelUsageFromDetail(ctx, details[0], actualTokens, reservationID)
			s.recordModelUsage(ctx, details[0].ModelName, actualTokens, details[0].ElapsedTime, false)
			// High #5: consume per-key token quota even on the async path.
			if !resp.GetDurableQuotaWritebacks() {
				s.consumeTokenQuota(ctx, details[0].UserID, details[0].TokenID, actualTokens, reservationID)
			}
		}
		recordRelayQuotaOutcome(ctx, "commit_async")
		return resp, nil
	}
	if len(details) > 0 {
		detail := details[0]
		s.recordChannelUsageFromDetail(ctx, detail, actualTokens, reservationID)
		s.recordModelUsage(ctx, detail.ModelName, actualTokens, detail.ElapsedTime, false)
		costUSD := amountUnitsToUSD(resp.GetCommittedAmount())
		s.recordSubscriptionAccountQuotaUsage(ctx, detail.SubscriptionAccountID, reservationID, costUSD)
		s.recordSubscriptionSessionWindowUsage(ctx, detail, reservationID, costUSD)
		// recordSubscriptionUsage is a no-op on the dual-track
		// path: the billing layer's CommitQuotaWithUsage already
		// wrote the subscription usage via the row-locked
		// RecordUsageForSubscriptionInTx call inside the same
		// transaction. Recording again would double-count the
		// window. The legacy path is preserved.
		s.recordSubscriptionUsage(ctx, detail.UserID, actualTokens)
		// Enforce per-key quota after billing settles. Persistent identity
		// failures fail-close this token in the relay until validation recovers.
		if !resp.GetDurableQuotaWritebacks() {
			s.consumeTokenQuota(ctx, detail.UserID, detail.TokenID, actualTokens, reservationID)
		}
	}
	// Exactly one quota outcome per settlement. A recovered commit keeps its
	// own label for operator visibility instead of adding a second increment.
	if recoveredCommit {
		recordRelayQuotaOutcome(ctx, "commit_recovered")
	} else {
		recordRelayQuotaOutcome(ctx, "commit_success")
	}
	return resp, nil
}

const (
	relayCommitMaxAttempts            = 3
	relayCommitRetryBaseDelay         = 50 * time.Millisecond
	relayCommitRecoveryPageSize int32 = 100 // billing clamps page_size to <=100
	relayCommitRecoveryMaxPages int32 = 3
	// Mirrors app/billing/internal/biz.ReservationStatusCommitted. That package
	// is internal to billing-service and cannot be imported by relay-gateway.
	relayAttemptStatusCommitted = "committed"
)

// commitQuotaRPCWithRetry commits with a bounded number of attempts. Billing
// commit is idempotent (in-tx row-locked re-entry returns the stored result),
// so transport retries cannot double-charge; the first success, business
// failure, or context deadline stops the loop.
func (s *HTTPServer) commitQuotaRPCWithRetry(ctx context.Context, req *billingv1.CommitQuotaRequest, durable bool) (*billingv1.CommitQuotaResponse, error) {
	var lastErr error
	for attempt := 0; attempt < relayCommitMaxAttempts; attempt++ {
		// A previous attempt may have consumed the detached commit budget;
		// never start another financial RPC on an already-dead context.
		if ctx.Err() != nil {
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, ctx.Err()
		}
		var resp *billingv1.CommitQuotaResponse
		var err error
		if durable {
			resp, err = s.durableCommit(ctx, req)
		} else {
			resp, err = s.billingClient.CommitQuota(ctx, req)
		}
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if reason := kratoserrors.Reason(err); reason == billingv1.RoutingBillingErrorReason_SETTLEMENT_RESERVATION_CLOSED.String() || reason == billingv1.RoutingBillingErrorReason_SETTLEMENT_PAYLOAD_CONFLICT.String() {
			break
		}
		if attempt == relayCommitMaxAttempts-1 {
			break
		}
		timer := time.NewTimer(time.Duration(attempt+1) * relayCommitRetryBaseDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, lastErr
		case <-timer.C:
		}
	}
	return nil, lastErr
}

// recoverCommittedQuota reads the attempt's durable billing state after every
// commit retry failed. It returns a synthetic commit response when the
// reservation is already committed server-side (the RPC response was lost
// after the persist), plus the observed state for logging; the caller then
// continues the normal success path so the served request is neither
// double-charged nor missing its usage log. A nil response means the state is
// unconfirmed — settlement genuinely unresolved and left to the expiry sweeper
// plus operator follow-up. The returned state is always a non-empty diagnostic
// token so the failure log can be triaged without a second query.
func (s *HTTPServer) recoverCommittedQuota(ctx context.Context, reservationID string, details ...usageLogInput) (*billingv1.CommitQuotaResponse, string) {
	if s == nil || s.billingClient == nil || len(details) == 0 {
		return nil, "recovery_unavailable"
	}
	detail := details[0]
	rootID := detail.RootRequestID
	if rootID == "" {
		// First attempts persist root_request_id = request_id; legacy paths
		// without a root default the same way.
		rootID = detail.RequestID
	}
	if detail.UserID == 0 || rootID == "" {
		return nil, "recovery_identity_missing"
	}
	recoverCtx, cancel := detachedBillingContext(ctx)
	defer cancel()
	// billing orders attempts by attempt_number ASC, so a retried request's
	// reservation can be beyond the first page. Walk a bounded number of
	// pages instead of assuming the first page contains it.
	for page := int32(1); page <= relayCommitRecoveryMaxPages; page++ {
		resp, err := s.billingClient.ListRequestAttempts(recoverCtx, &billingv1.ListRequestAttemptsRequest{
			UserId:        strconv.FormatInt(detail.UserID, 10),
			RootRequestId: rootID,
			Page:          page,
			PageSize:      relayCommitRecoveryPageSize,
		})
		if err != nil {
			applogger.Log.Warn("quota commit recovery state read failed",
				zap.String("reservation_id", reservationID), zap.Int32("page", page), zap.Error(err))
			return nil, "state_read_failed"
		}
		for _, item := range resp.GetItems() {
			if item.GetReservationId() != reservationID {
				continue
			}
			if item.GetStatus() != relayAttemptStatusCommitted {
				if state := item.GetStatus(); state != "" {
					return nil, state
				}
				return nil, "status_unknown"
			}
			// ListRequestAttempts blanks ActualCost (and flags
			// CostFieldsVisible=false) when the caller lacks the
			// billing.account.cost.read scope. Synthesizing a success with a
			// zero amount would silently skip subscription/session-window
			// accounting, so stay on the conservative commit_error path and
			// let the operator fix the service identity's scope instead.
			if !item.GetCostFieldsVisible() {
				return nil, "committed_cost_hidden"
			}
			return &billingv1.CommitQuotaResponse{
				Success:         true,
				CommittedAmount: item.GetActualCost(),
			}, item.GetStatus()
		}
		if int64(page*relayCommitRecoveryPageSize) >= resp.GetTotal() {
			break
		}
	}
	return nil, "reservation_not_found"
}

func (s *HTTPServer) recordSubscriptionAccountQuotaUsage(ctx context.Context, accountID int64, reservationID string, costUSD float64) {
	if s == nil || s.channelClient == nil || accountID <= 0 || costUSD <= 0 {
		return
	}
	channelCtx, cancel := detachedBillingContext(ctx)
	defer cancel()
	resp, err := s.channelClient.RecordSubscriptionAccountQuotaUsage(channelCtx, &channelv1.RecordSubscriptionAccountQuotaUsageRequest{
		AccountId:     accountID,
		CostUsd:       costUSD,
		ReservationId: reservationID,
		CostSource:    "billing_commit",
	})
	if err != nil {
		applogger.Log.Warn("failed to record subscription account quota usage", zap.Int64("account_id", accountID), zap.Error(err))
		return
	}
	if resp != nil && !resp.GetSuccess() {
		applogger.Log.Warn("subscription account quota usage rejected", zap.Int64("account_id", accountID), zap.String("message", resp.GetMessage()))
	}
}

func (s *HTTPServer) recordSubscriptionSessionWindowUsage(ctx context.Context, detail usageLogInput, reservationID string, costUSD float64) {
	if s == nil || detail.SubscriptionAccountID <= 0 || detail.SessionWindowLimitUSD <= 0 || strings.TrimSpace(detail.SessionHash) == "" || costUSD <= 0 {
		return
	}
	if s.sessionWindow == nil {
		s.sessionWindow = newSubscriptionSessionWindowStore(nil)
	}
	s.sessionWindow.RecordUsage(ctx, detail.Group, detail.SessionHash, detail.SubscriptionAccountID, reservationID, costUSD, s.openAIWSStickyTTL())
}

// consumeTokenQuota is the per-key quota enforcement path (review High #5).
// It calls identity-service to decrement the token's RemainQuota by `amount`.
// Billing has already committed when this runs, so transient failures are
// retried. Persistent failure fail-closes the token locally until identity can
// be checked again instead of allowing unmetered follow-up requests.
func (s *HTTPServer) consumeTokenQuota(ctx context.Context, userID, tokenID, amount int64, reservationID string) {
	if s == nil || s.identityClient == nil || tokenID <= 0 || amount <= 0 {
		return
	}
	tokenCtx, cancel := detachedBillingContext(ctx)
	defer cancel()
	var resp *identityv1.ConsumeTokenQuotaReply
	var err error
	consumed := false
	for attempt := 0; attempt < 3; attempt++ {
		resp, err = s.identityClient.ConsumeTokenQuota(tokenCtx, &identityv1.ConsumeTokenQuotaRequest{
			UserId: userID, TokenId: tokenID, Amount: amount, ReservationId: reservationID,
		})
		if err == nil && resp != nil && resp.GetSuccess() {
			consumed = true
			break
		}
		if attempt < 2 {
			timer := time.NewTimer(time.Duration(attempt+1) * 50 * time.Millisecond)
			select {
			case <-tokenCtx.Done():
				timer.Stop()
				attempt = 2
			case <-timer.C:
			}
		}
	}
	if !consumed {
		if s.tokenQuotaBlocker != nil {
			s.tokenQuotaBlocker.BlockTokenQuota(tokenID, time.Minute)
		}
		fields := []zap.Field{zap.Int64("token_id", tokenID)}
		if err != nil {
			fields = append(fields, zap.Error(err))
		} else if resp != nil {
			fields = append(fields, zap.String("message", resp.GetMessage()))
		}
		applogger.Log.Warn("consume token quota failed; token temporarily blocked", fields...)
		return
	}
	if s.tokenQuotaBlocker != nil {
		if resp.GetRemaining() == 0 {
			s.tokenQuotaBlocker.BlockTokenQuota(tokenID, time.Hour)
		} else {
			s.tokenQuotaBlocker.ClearTokenQuotaBlock(tokenID)
		}
	}
}

func (s *HTTPServer) recordSubscriptionUsage(ctx context.Context, userID int64, amount int64) {
	// Billing CommitQuotaWithUsage records subscription usage transactionally.
	// Keeping a relay-side write would double-count subscription windows.
	metrics.SubscriptionUsageRecordsTotal.WithLabelValues("skipped").Inc()
}

// recordChannelUsageFromDetail records channel token usage only for
// traffic that actually executed on a real channel. Subscription-sourced
// traffic (SourceKind == "subscription") is billed through the dedicated
// subscription-account / session-window paths; its ChannelID is a synthetic
// value derived from the subscription account id, so recording it as a
// channel would always fail with "channel not found" on the channel-service
// side. Model-usage stats apply to both sources and are handled separately.
func (s *HTTPServer) recordChannelUsageFromDetail(ctx context.Context, detail usageLogInput, quota int64, reservationIDs ...string) {
	if detail.SourceKind == relaybiz.UpstreamSourceSubscription {
		metrics.SubscriptionUsageRecordsTotal.WithLabelValues("skipped_channel_stats").Inc()
		return
	}
	reservationID := ""
	if len(reservationIDs) > 0 {
		reservationID = reservationIDs[0]
	}
	s.recordChannelUsage(ctx, detail.ChannelID, quota, reservationID)
}

func (s *HTTPServer) recordChannelUsage(ctx context.Context, channelID int64, quota int64, reservationID string) {
	if s.channelClient == nil || channelID <= 0 || quota <= 0 {
		return
	}
	channelCtx, cancel := detachedBillingContext(ctx)
	defer cancel()
	var resp *channelv1.RecordChannelUsageResponse
	var err error
	for attempt := range 3 {
		resp, err = s.channelClient.RecordChannelUsage(channelCtx, &channelv1.RecordChannelUsageRequest{
			ChannelId:     channelID,
			Quota:         quota,
			ReservationId: reservationID,
		})
		if err == nil && resp != nil && resp.GetSuccess() {
			return
		}
		if attempt < 2 {
			time.Sleep(time.Duration(attempt+1) * 50 * time.Millisecond)
		}
	}
	fields := []zap.Field{zap.Int64("channel_id", channelID), zap.Int64("quota", quota), zap.String("reservation_id", reservationID)}
	if err != nil {
		fields = append(fields, zap.Error(err))
	} else if resp != nil {
		fields = append(fields, zap.String("message", resp.GetMessage()))
	}
	applogger.Log.Warn("failed to record channel usage after retries", fields...)
}

// recordModelUsage records a usage event to the model usage stats table via
// the channel-service gRPC client. Best-effort: errors are logged but never
// propagated. Called from commitQuotaWithResponse (the shared post-response
// billing path) alongside recordChannelUsage so model stats stay in sync
// with channel stats. All HTTP entry points (chat, anthropic, responses,
// raw, ws, adaptor) go through commitQuota -> commitQuotaWithResponse, so
// a single call site here covers every path without double-counting.
func (s *HTTPServer) recordModelUsage(ctx context.Context, modelID string, tokenCount int64, latencyMs int64, isError bool) {
	if s.channelClient == nil || modelID == "" {
		return
	}
	channelCtx, cancel := detachedBillingContext(ctx)
	defer cancel()
	req := &channelv1.RecordModelUsageRequest{
		ModelId:      modelID,
		TokenCount:   tokenCount,
		AvgLatency:   safecast.Int64ToInt32Saturating(latencyMs),
		RequestCount: 1,
	}
	if isError {
		req.ErrorCount = 1
	}
	resp, err := s.channelClient.RecordModelUsage(channelCtx, req)
	if err != nil {
		applogger.Log.Warn("failed to record model usage", zap.String("model", modelID), zap.Error(err))
		return
	}
	if resp != nil && !resp.GetSuccess() {
		applogger.Log.Warn("failed to record model usage", zap.String("model", modelID), zap.String("message", resp.GetMessage()))
	}
}

func usageTokenName(in usageLogInput) string {
	if strings.TrimSpace(in.TokenName) != "" {
		return strings.TrimSpace(in.TokenName)
	}
	return fmt.Sprintf("token-%d", in.TokenID)
}

// reportUsageSemanticVerdict feeds the §5.2 quarantine control plane with the
// FINAL attempt's parser verdict (never the initial plan's guess). Failures
// are logged, never propagated: billing has already committed and a
// control-plane blip must not affect the user.
func (s *HTTPServer) reportUsageSemanticVerdict(ctx context.Context, detail usageLogInput) {
	if s == nil || s.channelClient == nil || detail.Usage == nil {
		return
	}
	env := detail.Usage
	if env.ParseStatus != relaybiz.UsageParseVerified && env.ParseStatus != relaybiz.UsageParseAmbiguous && env.ParseStatus != "unsupported" && env.ParseStatus != "invalid" && env.ParseStatus != "missing" {
		return
	}
	sourceKind := detail.SourceKind
	var sourceID int64
	if sourceKind == relaybiz.UpstreamSourceSubscription {
		sourceID = detail.SubscriptionAccountID
	} else {
		sourceKind = relaybiz.UpstreamSourceChannel
		sourceID = detail.ChannelID
	}
	if sourceID <= 0 || strings.TrimSpace(detail.UpstreamModelID) == "" {
		return
	}
	if env.ParseStatus == relaybiz.UsageParseAmbiguous && metrics.UsageSemanticSourceIsolationTotal != nil {
		metrics.UsageSemanticSourceIsolationTotal.WithLabelValues(sourceKind, "ambiguous_reported").Inc()
	}
	resp, err := s.channelClient.RecordUsageSemanticVerdict(ctx, &channelv1.RecordUsageSemanticVerdictRequest{
		SourceKind:      sourceKind,
		SourceId:        sourceID,
		UpstreamModelId: detail.UpstreamModelID,
		AdapterProtocol: env.Reported.SourceProtocol,
		ParseStatus:     string(env.ParseStatus),
		Reason:          env.DecisionReason,
	})
	if err != nil {
		applogger.Log.Warn("failed to report usage semantic verdict",
			zap.String("source_kind", sourceKind), zap.Int64("source_id", sourceID), zap.Error(err))
		return
	}
	if resp != nil && resp.GetBlocked() {
		if metrics.UsageSemanticSourceIsolationTotal != nil {
			metrics.UsageSemanticSourceIsolationTotal.WithLabelValues(sourceKind, "blocked").Inc()
		}
		applogger.Log.Warn("usage semantic source blocked by quarantine",
			zap.String("source_kind", sourceKind),
			zap.Int64("source_id", sourceID),
			zap.String("upstream_model_id", detail.UpstreamModelID),
			zap.Int64("blocked_until_ms", resp.GetBlockedUntil()),
		)
	}
}

func (s *HTTPServer) releaseQuota(ctx context.Context, reservationID, reason string) error {
	s.stopReservationLease(reservationID)
	if value, ok := s.executionAttempts.Load(reservationID); ok {
		a := value.(*durableAttempt)
		a.mu.Lock()
		if a.expiry != nil {
			a.expiry.Reset(time.Minute)
		}
		a.mu.Unlock()
	}
	req := &billingv1.ReleaseQuotaRequest{
		ReservationId: reservationID,
		Reason:        reason,
	}
	billingCtx, cancel := detachedBillingContext(ctx)
	defer cancel()
	resp, err := s.billingClient.ReleaseQuota(billingCtx, req)
	if err != nil {
		recordRelayQuotaOutcome(ctx, "release_error")
		return err
	}
	if resp == nil || !resp.GetSuccess() {
		recordRelayQuotaOutcome(ctx, "release_error")
		return stderrors.New(billingErrorMessage(resp, "release quota failed"))
	}
	recordRelayQuotaOutcome(ctx, "release_success")
	return nil
}

// reserveFailure classifies a failed reservation. A service-tier admission
// rejection is decided before any upstream attempt: report it as the client
// error it is, do not retry it, and do not count it against a source's health.
// Every other reservation failure keeps the historical 402 quota semantics.
func reserveFailure(err error) error {
	if _, ok := serviceTierAdmissionMessage(err); ok {
		retryable := false
		return &relaybiz.RetryableError{Status: http.StatusBadRequest, Err: err, Retryable: &retryable, NoUpstreamAttempt: true}
	}
	return &relaybiz.RetryableError{Status: http.StatusPaymentRequired, Err: err}
}

func billingErrorMessage(resp billingFailure, fallback string) string {
	if resp == nil {
		return fallback
	}
	if msg := strings.TrimSpace(resp.GetErrorMessage()); msg != "" {
		return msg
	}
	return fallback
}

type billingFailure interface {
	GetErrorMessage() string
}
