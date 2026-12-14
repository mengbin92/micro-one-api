package server

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"micro-one-api/domain/requesttrace"
	"micro-one-api/domain/routing"
	"net/http"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"micro-one-api/pkg/jsonx"

	billingv1 "micro-one-api/api/billing/v1"
	relaycredential "micro-one-api/domain/upstream/credential"
	"micro-one-api/domain/upstream/evidence"
	relayprovider "micro-one-api/domain/upstream/provider"
	relayadaptor "micro-one-api/internal/adaptor"
	relaybiz "micro-one-api/internal/biz"
	"micro-one-api/internal/passthrough"
	relayquota "micro-one-api/internal/quota"
	applogger "micro-one-api/platform/logging"
	"micro-one-api/platform/metrics"
)

// formatToEndpoint maps relayadaptor.Format to the actual HTTP endpoint path
// that the client called. This ensures the usage log shows the user-facing endpoint
// rather than the internal format identifier. The adaptor path is only reached
// from the three inbound routes below; any other format falls back to the raw
// format identifier so a mismatch is visible instead of silently mislabeled.
func formatToEndpoint(format relayadaptor.Format) string {
	switch format {
	case relayadaptor.FormatOpenAIChatCompletions:
		return "/v1/chat/completions"
	case relayadaptor.FormatOpenAIResponses:
		return "/v1/responses"
	case relayadaptor.FormatAnthropicMessages:
		return "/v1/messages"
	default:
		return string(format)
	}
}

// handleChatCompletionsViaAdaptor is the feature-flag-gated request path for
// subscription-account channels (Codex / Claude OAuth). It resolves the real
// subscription-account metadata from the selected channel, builds a
// RelayContext, and drives the full ConvertRequest → BuildUpstreamRequest →
// upstream call → ConvertResponse / ConvertStreamResponse pipeline.
//
// It is intentionally a thin, self-contained path: it does not participate in
// the RetryExecutor (subscription accounts are selected explicitly and retried
// via a different mechanism in later phases), and it performs only
// best-effort quota accounting. The goal of the MVP is to validate that the
// Responses-hub + mimicry + credential layers compose end-to-end.
func (s *HTTPServer) handleChatCompletionsViaAdaptor(
	w http.ResponseWriter,
	r *http.Request,
	plan *relaybiz.RelayPlan,
	clientModel string,
	rawBody []byte,
	sessionHash string,
) {
	s.handleSubscriptionAccountViaAdaptor(w, r, plan, clientModel, rawBody, relayadaptor.FormatOpenAIChatCompletions, sessionHash)
}

func (s *HTTPServer) handleAnthropicMessagesViaAdaptor(
	w http.ResponseWriter,
	r *http.Request,
	plan *relaybiz.RelayPlan,
	clientModel string,
	rawBody []byte,
	sessionHash string,
) {
	s.handleSubscriptionAccountViaAdaptor(w, r, plan, clientModel, rawBody, relayadaptor.FormatAnthropicMessages, sessionHash)
}

func (s *HTTPServer) handleResponsesCreateLikeViaAdaptor(
	w http.ResponseWriter,
	r *http.Request,
	plan *relaybiz.RelayPlan,
	clientModel string,
	rawBody []byte,
	sessionHash string,
) {
	s.handleSubscriptionAccountViaAdaptor(w, r, plan, clientModel, rawBody, relayadaptor.FormatOpenAIResponses, sessionHash)
}

func (s *HTTPServer) handleSubscriptionAccountViaAdaptor(
	w http.ResponseWriter,
	r *http.Request,
	plan *relaybiz.RelayPlan,
	clientModel string,
	rawBody []byte,
	inbound relayadaptor.Format,
	sessionHash string,
) {
	adaptorStartedAt := time.Now()
	if plan == nil || plan.Channel == nil {
		s.finalizeSelectionDirect(plan, "error", "", false, nil, time.Since(adaptorStartedAt))
		s.writeError(w, http.StatusInternalServerError, "no channel selected")
		return
	}
	if plan.Auth == nil {
		s.finalizeSelectionDirect(plan, "error", "", false, nil, time.Since(adaptorStartedAt))
		s.writeError(w, http.StatusInternalServerError, "no auth selected")
		return
	}

	maxAttempts := s.subscriptionFailoverMaxAttempts()
	failedAccounts := make(map[int64]bool, maxAttempts)
	current := plan
	var lastErr error
	// Track fallback info for the selection recorder (code review HIGH-2).
	switched := false
	var firstFailErr error
	var finalSuccess bool

	rootID := generateRequestID()
	if plan.SelectionEvent != nil && plan.SelectionEvent.RootRequestID != "" {
		rootID = plan.SelectionEvent.RootRequestID
	}
	attemptNumber := int32(1)
	for range maxAttempts {
		if current == nil || current.Channel == nil {
			break
		}
		attemptCtx := channelAttemptContext(r.Context(), rootID, attemptNumber, current.Channel, current.ResolvedModel)
		result := s.runSubscriptionAttempt(r.WithContext(attemptCtx), current, clientModel, rawBody, inbound, sessionHash)
		attemptNumber += result.attemptCount
		if result.retryable {
			if !s.relayUsecase.AllowUpstreamRetry(current.Channel) {
				result.write(w)
				return
			}
			accountID := subscriptionAccountIDFromPlan(current)
			if accountID > 0 {
				failedAccounts[accountID] = true
				// Local relay limits mean the account is healthy, just currently
				// unavailable: fail over to a sibling but never cool it down.
				// Rate-limit outcomes (429/423/529) are likewise transient "account
				// busy" states, NOT faults: the same-account retry in
				// runSubscriptionAttempt already backed off before we got here, and
				// cooling the account down would make a single-account pool surface
				// 503 "no available channel" for the whole cool-down window. So
				// rate-limited accounts are excluded for THIS request (failover)
				// but never cooled.
				if !result.concurrencyFull && !result.rpmFull && !result.sessionWindowFull && !isSubscriptionRateLimitStatus(result.statusCode) {
					s.blockRuntimeAccount(r.Context(), accountID, result.statusCode, result.err)
				}
			}
			if firstFailErr == nil {
				firstFailErr = result.err
			}
			lastErr = result.err
			selectCtx, endSelect := requesttrace.Phase(r.Context(), "route.reselect")
			next, err := s.selectSubscriptionFailoverPlan(selectCtx, plan, current, clientModel, failedAccounts)
			endSelect(err)
			if err == nil && next != nil && next.Channel != nil && subscriptionAccountIDFromPlan(next) != accountID {
				switched = true
				metrics.RelaySubscriptionFailoverTotal.WithLabelValues(subscriptionRetryReason(result), "switched").Inc()
				current = next
				continue
			}
			metrics.RelaySubscriptionFailoverTotal.WithLabelValues(subscriptionRetryReason(result), "exhausted").Inc()
		}
		// Bind the conversation to the account that actually served it (success
		// only), so the next turn reuses it for prompt-cache hits. A failover
		// switch naturally rebinds to the sibling that succeeded.
		if subscriptionAttemptSucceeded(result) {
			finalSuccess = true
			// Responses uses the WS scheduler for stickiness, but shares metering.
			if inbound != relayadaptor.FormatOpenAIResponses {
				s.bindSubscriptionSession(r.Context(), plan.Auth.Group, sessionHash, current)
			}
		}
		result.write(w)
		// Finalize the selection observation with the execution outcome.
		resultLabel := "success"
		fallbackReason := ""
		if !finalSuccess {
			resultLabel = "error"
		}
		if switched && firstFailErr != nil {
			fallbackReason = relaybiz.ClassifyRetryFallbackReason(firstFailErr)
		}
		s.finalizeSelectionDirect(plan, resultLabel, fallbackReason, switched, current.Channel, time.Since(adaptorStartedAt))
		recordRelayRetryOutcome(r.Context(), switched, result.err, fallbackReason)
		return
	}
	// All attempts exhausted without success.
	resultLabel := "error"
	fallbackReason := ""
	if switched && firstFailErr != nil {
		fallbackReason = relaybiz.ClassifyRetryFallbackReason(firstFailErr)
	}
	var finalChannel *relaybiz.Channel
	if current != nil {
		finalChannel = current.Channel
	}
	s.finalizeSelectionDirect(plan, resultLabel, fallbackReason, switched, finalChannel, time.Since(adaptorStartedAt))
	recordRelayRetryOutcome(r.Context(), switched, lastErr, fallbackReason)
	if lastErr != nil {
		s.writeError(w, http.StatusBadGateway, fmt.Sprintf("upstream call: %v", lastErr))
		return
	}
	s.writeError(w, http.StatusBadGateway, "no subscription account available")
}

const (
	// subscriptionSameAccountMaxRetries bounds how many times a transient
	// same-account error (409/423) is retried in place before escalating to
	// cross-account failover.
	subscriptionSameAccountMaxRetries = 3
	// subscriptionSameAccountRetryDelay is the fixed pause between same-account
	// retries.
	subscriptionSameAccountRetryDelay = 500 * time.Millisecond
)

// runSubscriptionAttempt executes one subscription-account request against the
// current plan and transparently retries a small number of times on the SAME
// account for transient 409/423 responses. If those retries are exhausted the
// result is escalated to cross-account failover (result.retryable) so the caller
// can try a sibling account. Cross-account failover itself is handled by the
// caller.
func (s *HTTPServer) runSubscriptionAttempt(r *http.Request, current *relaybiz.RelayPlan, clientModel string, rawBody []byte, inbound relayadaptor.Format, sessionHash string) subscriptionAdaptorResult {
	if !validRelaySession(current, sessionHash) {
		return subscriptionAdaptorResult{statusCode: http.StatusBadRequest, attemptCount: 1, err: fmt.Errorf(invalidSessionScope), write: func(w http.ResponseWriter) { s.writeError(w, http.StatusBadRequest, invalidSessionScope) }}
	}
	if err := rejectUnsupportedServiceTier(r.Context()); err != nil {
		return subscriptionAdaptorResult{statusCode: http.StatusBadRequest, err: err, write: func(w http.ResponseWriter) { s.writeError(w, http.StatusBadRequest, err.Error()) }}
	}
	trace := requesttrace.FromContext(r.Context())
	attemptCount := int32(1)
	result := s.executeAndMeter(r.Context(), current, clientModel, r.Header.Clone(), rawBody, inbound, sessionHash)
	for tries := 0; result.retryableSameAccount && tries < subscriptionSameAccountMaxRetries; tries++ {
		if !s.relayUsecase.AllowUpstreamRetry(current.Channel) {
			break
		}
		metrics.RelaySubscriptionFailoverTotal.WithLabelValues("same_account", "retried").Inc()
		if !sleepCtx(r.Context(), relaybiz.JitteredRetryDelay(subscriptionSameAccountRetryDelay)) {
			break // client/context cancelled: stop retrying
		}
		trace.Number++
		attemptCount++
		result = s.executeAndMeter(requesttrace.WithAttempt(r.Context(), trace), current, clientModel, r.Header.Clone(), rawBody, inbound, sessionHash)
	}
	if result.retryableSameAccount {
		// Same-account retries exhausted: escalate to cross-account failover.
		// 409/423 carry a zero runtime-block duration, so the caller excludes the
		// account for this request without cooling it down.
		result.retryable = true
	}
	result.attemptCount = attemptCount
	return result
}

// executeAndMeter runs a single subscription-account request and records the
// adaptor request metric for that attempt.
func (s *HTTPServer) executeAndMeter(ctx context.Context, current *relaybiz.RelayPlan, clientModel string, header http.Header, rawBody []byte, inbound relayadaptor.Format, sessionHash string) (timingResult subscriptionAdaptorResult) {
	defer func() {
		if timingResult.err != nil {
			number := requesttrace.FromContext(ctx).Number
			requesttrace.RecordAttempt(ctx, requesttrace.TimingAttempt{Number: number, Outcome: requesttrace.Outcome(timingResult.err)})
			requesttrace.FinishAttempt(ctx, number, requesttrace.Outcome(timingResult.err))
		}
	}()
	attemptStartedAt := time.Now()
	result := s.executeSubscriptionAccountViaAdaptor(ctx, current, clientModel, header, rawBody, inbound, sessionHash)
	if result.upstreamAttempted && requesttrace.FromContext(ctx).Number <= 1 {
		s.relayUsecase.RecordPrimaryAttempt(current.Channel)
	}
	metrics.RelaySubscriptionAdaptorRequestsTotal.WithLabelValues(subscriptionMetricPlatform(current), string(inbound), subscriptionAdaptorMetricResult(result)).Inc()
	// Capacity/configuration controls are separate from availability counters.
	// Successful streams report only after a verified terminal, below.
	if result.upstreamAttempted && (!result.upstreamSucceeded || !result.streaming || result.err != nil) && s != nil && s.relayUsecase != nil {
		outcome := relaybiz.UpstreamHealthDisposition(ctx, subscriptionAdaptorModelHealthError(result))
		if current.Account != nil && current.Account.UpstreamConfigurationRevision != "" {
			s.relayUsecase.RecordUpstreamResult(ctx, subscriptionObservationChannel(current), subscriptionAdaptorModelHealthError(result), time.Since(attemptStartedAt).Milliseconds(), attemptStartedAt)
		} else if outcome != relayprovider.HealthNeutral {
			_ = s.relayUsecase.RecordSubscriptionAccountHealth(ctx, subscriptionAccountIDFromPlan(current), outcome == relayprovider.HealthSuccess)
		}
	}
	// Passive MODEL health. This path replaces RetryExecutor wholesale for
	// subscription-account channels, so without an explicit record here the
	// model dimension of admin/model-health stays empty for every subscription
	// route while only the account dimension above is populated. Guarded on
	// upstreamAttempted so local admission failures (concurrency / RPM / session
	// window / credential resolution) never masquerade as model-route evidence.
	if result.upstreamAttempted && (!result.upstreamSucceeded || !result.streaming || result.err != nil) && s != nil && s.relayUsecase != nil {
		s.relayUsecase.RecordSubscriptionModelHealth(
			ctx,
			current.Channel,
			subscriptionAccountIDFromPlan(current),
			current.ModelHealthID(),
			current.BaseModel(),
			subscriptionAdaptorModelHealthError(result),
			time.Since(attemptStartedAt).Milliseconds(),
		)
	}
	return result
}

// subscriptionAdaptorModelHealthError shapes one adaptor attempt into the error
// RelayUsecase.RecordSubscriptionModelHealth classifies for the model
// dimension. A 2xx upstream response yields nil: a local failure after the
// upstream already answered (stream conversion, quota commit) proves nothing
// about the model route. For a non-2xx the adaptor keeps only a bare
// "upstream returned status N" error, whose status the shared UpstreamStatus
// extractor cannot recover from the message text, so the status is re-attached
// as a typed *relaybiz.RetryableError. Outcomes the shared disposition then
// declines (4xx policy rejections, 409/423 account-busy) are deliberately
// recorded as no evidence, matching the RetryExecutor path.
func subscriptionAdaptorModelHealthError(result subscriptionAdaptorResult) error {
	if result.upstreamSucceeded {
		if relaybiz.IsPostForwardError(result.err) {
			return result.err
		}
		return nil
	}
	cause := result.err
	if cause == nil {
		cause = fmt.Errorf("subscription adaptor upstream attempt failed")
	}
	return &relaybiz.RetryableError{Status: result.statusCode, Err: cause}
}

func subscriptionObservationChannel(plan *relaybiz.RelayPlan) *relaybiz.Channel {
	if plan == nil || plan.Channel == nil {
		return nil
	}
	ch := *plan.Channel
	ch.SubscriptionAccountID = subscriptionAccountIDFromPlan(plan)
	if plan.Account != nil {
		ch.UpstreamConfigurationRevision = plan.Account.UpstreamConfigurationRevision
		ch.HealthProbeID = plan.Account.HealthProbeID
	}
	ch.UpstreamModelID = relaybiz.ResolveChannelModel(&ch, plan.BaseModel())
	return &ch
}

// isSubscriptionRateLimitStatus reports whether an upstream status means "the
// account is busy / being rate limited" rather than "the account is broken".
// Such outcomes must not feed the account circuit breaker; they are managed by
// the short runtime cool-down plus cross-account failover.
func isSubscriptionRateLimitStatus(statusCode int) bool {
	return statusCode == http.StatusTooManyRequests ||
		statusCode == http.StatusLocked ||
		statusCode == passthrough.StatusOverloaded
}

// sleepCtx waits for d or until ctx is cancelled. It returns true if the full
// delay elapsed, false if the context was cancelled first.
func sleepCtx(ctx context.Context, d time.Duration) (waited bool) {
	_, end := requesttrace.Phase(ctx, "retry.backoff")
	defer func() {
		if waited {
			end(nil)
		} else {
			end(ctx.Err())
		}
	}()
	if d <= 0 {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

type subscriptionAdaptorResult struct {
	attemptCount int32
	statusCode   int
	err          error
	// retryable marks a failure that should fail over to a DIFFERENT account
	// (429/529/5xx/network). The failing account is added to the exclusion set
	// and cooled down via the runtime blocker.
	retryable bool
	// retryableSameAccount marks a transient failure (409/423) that should be
	// retried a few times on the SAME account before failing over. The account is
	// NOT cooled down and does NOT count against the cross-account switch budget.
	retryableSameAccount bool
	// concurrencyFull marks that the account was at its in-process concurrency
	// limit, so no upstream call was made. It fails over to another account but,
	// unlike a real upstream error, must not cool the account down.
	concurrencyFull bool
	// rpmFull marks that the account exhausted its configured local RPM window,
	// so no upstream call was made and the account must not be cooled down.
	rpmFull bool
	// sessionWindowFull marks that the session already exhausted this account's
	// configured cost window, so no upstream call was made.
	sessionWindowFull bool
	// upstreamAttempted distinguishes real provider outcomes from local
	// admission/conversion failures. Only real attempts feed account health.
	upstreamAttempted bool
	streaming         bool
	upstreamSucceeded bool
	body              []byte
	header            http.Header
	write             func(http.ResponseWriter)
}

type subscriptionAccountQuotaRecorder interface {
	RecordAccountQuotaSnapshot(ctx context.Context, accountID int64, snapshot *relayquota.CodexSnapshot) error
	AutoPauseAccount(ctx context.Context, accountID int64, reason string) error
}

func (s *HTTPServer) executeSubscriptionAccountViaAdaptor(
	ctx context.Context,
	plan *relaybiz.RelayPlan,
	clientModel string,
	inboundHeader http.Header,
	rawBody []byte,
	inbound relayadaptor.Format,
	sessionHash string,
) subscriptionAdaptorResult {
	startedAt := time.Now()
	result := subscriptionAdaptorResult{
		statusCode: http.StatusInternalServerError,
		write: func(w http.ResponseWriter) {
			s.writeError(w, http.StatusInternalServerError, "subscription adaptor failed")
		},
	}

	ad, ok := relayadaptor.GetAdaptor(plan.Channel.Type)
	if !ok {
		result.statusCode = http.StatusBadGateway
		result.err = fmt.Errorf("no adaptor registered for subscription channel type")
		result.write = func(w http.ResponseWriter) {
			s.writeError(w, http.StatusBadGateway, gatewayErrorMessage(http.StatusBadGateway))
		}
		return result
	}

	// Enforce the account's concurrency limit before doing any work.
	// A full account fails over to a sibling (concurrencyFull) rather than being
	// cooled down: it is healthy, just busy. The slot is held for the entire
	// upstream call — including the full lifetime of a streamed response — and
	// released via slotTransferred/releaseSlot below.
	accountID := subscriptionAccountIDFromPlan(plan)
	var concurrencyLimit int32
	if plan.Account != nil {
		concurrencyLimit = plan.Account.Concurrency
	}
	releaseSlot, acquired := s.accountConcurrency.TryAcquire(ctx, accountID, concurrencyLimit)
	if !acquired {
		result.statusCode = http.StatusServiceUnavailable
		result.err = fmt.Errorf("subscription account %d at concurrency limit %d", accountID, concurrencyLimit)
		result.retryable = true
		result.concurrencyFull = true
		result.write = func(w http.ResponseWriter) {
			s.writeError(w, http.StatusServiceUnavailable, "all subscription accounts busy")
		}
		return result
	}
	// Weight loop closure: notify channel-service that this replica now holds
	// a slot, so its selector de-rates the account on the per-process view
	// (memory limiter / Redis-fallback scenarios where the cross-replica
	// LoadOracle reads zero). Detached reports survive request cancellation.
	releaseTelemetry := s.relayUsecase.AcquireSubscriptionAccountSlot(ctx, accountID)
	// releaseSlotWithReport pairs the local limiter release with the matching
	// channel-side slot feedback. Both the limiter release and the report are
	// guarded by a single sync.Once, so the pair is fully idempotent even if
	// the control flow (defer vs. transferred result.write) calls it twice.
	var reportOnce sync.Once
	releaseSlotWithReport := func() {
		reportOnce.Do(func() {
			releaseSlot()
			releaseTelemetry()
		})
	}
	// Released on every early return via defer; for the two terminal success
	// paths (stream + non-stream) ownership is transferred into result.write and
	// slotTransferred is set so the defer does not release the slot early.
	slotTransferred := false
	defer func() {
		if !slotTransferred {
			releaseSlotWithReport()
		}
	}()

	var rpmLimit int32
	if plan.Account != nil {
		rpmLimit = plan.Account.RPMLimit
	}
	if s.accountRPM == nil {
		s.accountRPM = relaybiz.NewAccountRPMLimiter()
	}
	if !s.accountRPM.TryAcquire(ctx, accountID, rpmLimit) {
		result.statusCode = http.StatusServiceUnavailable
		result.err = fmt.Errorf("subscription account %d at rpm limit %d", accountID, rpmLimit)
		result.retryable = true
		result.rpmFull = true
		result.write = func(w http.ResponseWriter) {
			s.writeError(w, http.StatusServiceUnavailable, "all subscription accounts rpm limited")
		}
		return result
	}

	var sessionWindowLimitUSD float64
	if plan.Account != nil {
		sessionWindowLimitUSD = plan.Account.SessionWindowLimitUSD
	}
	if s.sessionWindow == nil {
		s.sessionWindow = newSubscriptionSessionWindowStore(nil)
	}
	if s.sessionWindow.Exceeded(ctx, plan.Auth.Group, sessionHash, accountID, sessionWindowLimitUSD) {
		result.statusCode = http.StatusServiceUnavailable
		result.err = fmt.Errorf("subscription account %d at session window limit %.6f", accountID, sessionWindowLimitUSD)
		result.retryable = true
		result.sessionWindowFull = true
		result.write = func(w http.ResponseWriter) {
			s.writeError(w, http.StatusServiceUnavailable, "all subscription accounts session-window limited")
		}
		return result
	}

	// Selection RPCs intentionally redact account secrets. Keep the selected
	// account's public metadata in the plan, but resolve its real credential via
	// the internal secrets RPC immediately before the upstream call. Legacy
	// channel-only plans retain the channel metadata fallback.
	meta := fallbackSubscriptionAccountMetadata(plan, plan.Channel)
	if plan.Account != nil {
		meta = subscriptionAccountMetadataFromPlan(plan.Account)
		if s.accountResolver != nil {
			resolved, resolveErr := s.accountResolver.Resolve(ctx, plan.Account.ID)
			if resolveErr != nil {
				result.statusCode = http.StatusBadGateway
				result.err = fmt.Errorf("resolve subscription account credential: %w", resolveErr)
				result.write = func(w http.ResponseWriter) {
					s.writeError(w, http.StatusBadGateway, gatewayErrorMessage(http.StatusBadGateway))
				}
				return result
			}
			if resolved == nil || strings.TrimSpace(resolved.AccessToken) == "" {
				result.statusCode = http.StatusBadGateway
				result.err = fmt.Errorf("resolve subscription account credential: empty access token")
				result.write = func(w http.ResponseWriter) {
					s.writeError(w, http.StatusBadGateway, gatewayErrorMessage(http.StatusBadGateway))
				}
				return result
			}
			meta = resolved
		}
	} else if s.accountResolver != nil {
		if resolved, err := s.accountResolver.Resolve(ctx, plan.Channel.ID); err == nil && resolved != nil {
			meta = resolved
		}
	}

	// Build the relay context with the real account identity. Account.ID keys
	// the credential/identity caches; AccountID is the upstream account id
	// (chatgpt-account-id / Claude metadata user_id).
	rc := &relayadaptor.RelayContext{
		InboundFormat: inbound,
		ClientModel:   clientModel,
		ResolvedModel: plan.ResolvedModel,
		Channel:       plan.Channel,
		Account: &relayadaptor.AccountRef{
			ID:          meta.ID,
			Platform:    string(meta.Platform),
			AccountType: accountTypeOrDefault(meta.AccountType),
			GroupID:     meta.GroupID,
			AccountID:   meta.AccountID,
			AccessToken: meta.AccessToken,
			Fingerprint: meta.Fingerprint,
		},
		UserID:        plan.Auth.UserID,
		InboundHeader: inboundHeader.Clone(),
		RawBody:       rawBody,
	}
	// Carry the configured upstream HTTP client so the OAuth path respects the
	// gateway's timeout/proxy/transport settings instead of silently falling
	// back to http.DefaultClient.
	if s.oauthHTTPClient != nil {
		rc.HTTPClient = s.oauthHTTPClient
	}
	ad.Init(rc)

	// Convert the inbound request body to the upstream format.
	if err := relayprovider.ValidateEndpoint(plan.Channel.Type, string(inbound)); err != nil {
		result.statusCode = http.StatusNotImplemented
		result.err = err
		result.write = func(w http.ResponseWriter) {
			s.writeError(w, http.StatusNotImplemented, "protocol capability unavailable")
		}
		return result
	}
	upstreamFmt, upstreamBody, err := convertRequestObserved(ctx, ad, rc, inbound, ensureRawModel(rawBody, plan.ResolvedModel))
	if err != nil {
		result.statusCode = mapUpstreamError(relaybiz.UpstreamStatus(err))
		result.err = fmt.Errorf("adaptor convert request: %w", err)
		result.write = func(w http.ResponseWriter) {
			if s.writeCapabilityError(w, err) {
				return
			}
			s.writeError(w, http.StatusBadGateway, gatewayErrorMessage(http.StatusBadGateway))
		}
		return result
	}
	// (reservation happens after BuildUpstreamRequest so a build error does not
	//  leak a reservation; see below.)

	// Build the upstream http.Request (includes identity mimicry + OAuth token).
	upstreamReq, err := ad.BuildUpstreamRequest(ctx, rc, upstreamFmt, upstreamBody)
	if err != nil {
		result.statusCode = http.StatusBadGateway
		result.err = fmt.Errorf("adaptor build request: %w", err)
		result.write = func(w http.ResponseWriter) {
			s.writeError(w, http.StatusBadGateway, gatewayErrorMessage(http.StatusBadGateway))
		}
		return result
	}
	if err := relayprovider.ValidateBaseURL(upstreamReq.URL.String()); err != nil {
		result.statusCode = http.StatusBadGateway
		result.err = fmt.Errorf("validate upstream URL: %w", err)
		result.write = func(w http.ResponseWriter) {
			s.writeError(w, http.StatusBadGateway, gatewayErrorMessage(http.StatusBadGateway))
		}
		return result
	}

	// Determine whether the client requested streaming.
	isStream := false
	var probe map[string]any
	if err := jsonx.Unmarshal(rawBody, &probe); err == nil {
		if v, ok := probe["stream"].(bool); ok {
			isStream = v
		}
	}

	// Use the relay context's client (configured timeout/transport) rather than
	// http.DefaultClient so the OAuth path inherits the gateway's upstream
	// settings. Fall back to the same SSRF-safe client when none is configured.
	client := rc.HTTPClient
	if client == nil {
		client = relayprovider.NewHTTPClient(30 * time.Second)
	}
	if isStream {
		client = relayprovider.StreamHTTPClient(client)
	}

	requestID := generateRequestID()
	channelID := fmt.Sprintf("%d", plan.Channel.ID)
	var reservation *billingv1.ReserveQuotaResponse
	accountUsage := s.billingClient != nil
	if accountUsage {
		trace := requesttrace.FromContext(ctx)
		if trace.RootRequestID == "" {
			trace.RootRequestID, trace.Number = requestID, 1
		}
		trace.SourceKind, trace.UpstreamModelID = upstreamCostKeyInputsFromPlan(plan)
		ctx = requesttrace.WithAttempt(ctx, trace)
		billingModel := s.BillingModelName(clientModel, plan.ResolvedModel, plan.ResolvedModel)
		var reserveErr error
		reservation, reserveErr = s.reserveQuota(ctx, fmt.Sprintf("%d", plan.Auth.UserID), requestID,
			estimateRawTokens(rawBody), billingModel, channelID, subscriptionAccountIDFromPlan(plan), plan.Auth.RoutingContext)
		if reserveErr != nil {
			if message, ok := serviceTierAdmissionMessage(reserveErr); ok {
				result.statusCode = http.StatusBadRequest
				result.err = fmt.Errorf("reserve quota: %w", reserveErr)
				result.write = func(w http.ResponseWriter) {
					s.writeError(w, http.StatusBadRequest, message)
				}
				return result
			}
			result.statusCode = http.StatusPaymentRequired
			result.err = fmt.Errorf("reserve quota: %w", reserveErr)
			result.write = func(w http.ResponseWriter) {
				s.writeError(w, http.StatusPaymentRequired, gatewayErrorMessage(http.StatusPaymentRequired))
			}
			return result
		}
	}
	result.upstreamAttempted = true
	result.streaming = isStream
	ctx = s.observeNativeUsage(ctx, plan.Channel, requestID, plan.ResolvedModel)
	upstreamReq = upstreamReq.WithContext(ctx)
	protocol := string(upstreamFmt)
	if upstreamFmt == relayadaptor.FormatOpenAIChatCompletions {
		protocol = "openai_chat"
	}
	resp, err := evidence.Do(client, upstreamReq, protocol)
	if err != nil {
		if accountUsage {
			_ = s.releaseQuota(ctx, reservation.GetReservationId(), "upstream call failed")
		}
		result.statusCode = http.StatusBadGateway
		result.err = fmt.Errorf("upstream call: %w", err)
		result.retryable = true
		result.write = func(w http.ResponseWriter) {
			s.writeError(w, http.StatusBadGateway, gatewayErrorMessage(http.StatusBadGateway))
		}
		return result
	}

	result.upstreamSucceeded = resp.StatusCode >= 200 && resp.StatusCode < 300
	if !result.upstreamSucceeded {
		if accountUsage {
			_ = s.releaseQuota(ctx, reservation.GetReservationId(), "upstream rejected request")
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_, _ = io.Copy(io.Discard, resp.Body) // drain so the connection can be reused
		_ = resp.Body.Close()
		s.recordCodexQuotaSnapshot(ctx, plan, body)
		upstreamErr := passthrough.Classify(resp.StatusCode, body)
		applogger.Log.Warn("subscription upstream rejected request",
			zap.Int("status_code", resp.StatusCode),
			zap.String("platform", string(meta.Platform)),
			zap.Int64("channel_id", plan.Channel.ID),
			zap.Int64("subscription_account_id", meta.ID),
			zap.String("model", clientModel),
			zap.String("upstream_error", applogger.SanitizeAndTruncate(string(body), 2048)),
		)
		result.statusCode = resp.StatusCode
		result.body = body
		result.header = resp.Header.Clone()
		result.err = classifyExecutorCapabilityError(formatToEndpoint(inbound), &relayprovider.UpstreamHTTPError{StatusCode: resp.StatusCode, Body: body, RetryAfter: relayprovider.ParseRetryAfter(resp.Header.Get("Retry-After"), time.Now())})
		result.retryable = upstreamErr.RetryableAcrossAccounts()
		result.retryableSameAccount = upstreamErr.RetryableOnSameAccount()
		if relaybiz.IsProtocolCapabilityMismatch(result.err) {
			result.retryable = false
			result.retryableSameAccount = false
			result.statusCode = http.StatusNotImplemented
		}
		result.write = func(w http.ResponseWriter) {
			setErrorChannel(w, plan.Channel)
			if relaybiz.IsProtocolCapabilityMismatch(result.err) {
				s.writeNotImplemented(w, "protocol capability unavailable")
				return
			}
			if upstreamErr.ShouldPassthrough() {
				metrics.RelayUpstreamPassthroughTotal.WithLabelValues(string(upstreamErr.Kind), fmt.Sprint(resp.StatusCode)).Inc()
				writeUpstreamPassthrough(w, resp.StatusCode, resp.Header, body)
				return
			}
			s.writeError(w, resp.StatusCode, sanitizeUpstreamError(resp.StatusCode, result.err))
		}
		return result
	}

	if isStream {
		_, reader, err := convertStreamObserved(ctx, ad, rc, upstreamFmt, resp)
		if err != nil {
			_ = resp.Body.Close()
			if accountUsage {
				_ = s.releaseQuota(ctx, reservation.ReservationId, "adaptor convert stream error")
			}
			result.statusCode = http.StatusInternalServerError
			result.err = relaybiz.MarkUnverifiedResponseError(fmt.Errorf("adaptor convert stream: %w", err))
			result.write = func(w http.ResponseWriter) {
				s.writeError(w, http.StatusInternalServerError, gatewayErrorMessage(http.StatusInternalServerError))
			}
			return result
		}
		// Tee the converted SSE through a usage tracker so we can commit real
		// token counts. The converted output is already in the client's
		// protocol (chat/anthropic/responses), whose usage objects
		// extractRawUsage understands.
		estimatedUsage := estimateRawUsage(rawBody)
		usageTracker := newRawStreamUsageTracker(estimatedUsage)
		if inbound == relayadaptor.FormatOpenAIResponses {
			usageTracker = newResponsesStreamUsageTracker(estimatedUsage)
		}
		result.statusCode = http.StatusOK
		slotTransferred = true // slot released when the stream finishes, below
		result.write = func(w http.ResponseWriter) {
			defer releaseSlotWithReport()
			defer resp.Body.Close()
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Connection", "keep-alive")
			w.WriteHeader(http.StatusOK)
			terminal := &streamTerminalTracker{endpoint: streamEndpointForPath(formatToEndpoint(inbound))}
			observed := io.TeeReader(reader, terminal)
			var copyErr error
			if flusher, ok := w.(http.Flusher); ok {
				_, copyErr = io.Copy(&flushWriter{w: w, flusher: flusher, usageTracker: usageTracker}, observed)
			} else {
				_, copyErr = io.Copy(&streamUsageWriter{w: w, usageTracker: usageTracker}, observed)
			}
			if closer, ok := reader.(io.Closer); ok {
				_ = closer.Close()
			}
			if copyErr != nil || ctx.Err() != nil || !terminal.Success() {
				s.relayUsecase.RecordUpstreamResult(ctx, subscriptionObservationChannel(plan), fmt.Errorf("stream closed before verified completion"), time.Since(startedAt).Milliseconds(), startedAt)
				setRelayObservationResult(ctx, "stream_error")
				if accountUsage {
					_ = s.releaseQuota(ctx, reservation.ReservationId, "incomplete upstream stream")
				}
				return
			}
			s.relayUsecase.RecordUpstreamResult(ctx, subscriptionObservationChannel(plan), nil, time.Since(startedAt).Milliseconds(), startedAt)
			s.relayUsecase.RecordSubscriptionModelHealth(ctx, plan.Channel, subscriptionAccountIDFromPlan(plan), plan.ModelHealthID(), plan.BaseModel(), nil, time.Since(startedAt).Milliseconds())
			if accountUsage {
				actualUsage := usageTracker.Usage()
				logInput := usageLogInput{
					UserID:                plan.Auth.UserID,
					TokenID:               plan.Auth.TokenID,
					TokenName:             plan.Auth.TokenName,
					RequestID:             requestID,
					Endpoint:              formatToEndpoint(inbound),
					ModelName:             s.BillingModelName(clientModel, plan.ResolvedModel, plan.ResolvedModel),
					Quota:                 actualUsage.TotalTokens,
					PromptTokens:          actualUsage.PromptTokens,
					CompletionTokens:      actualUsage.CompletionTokens,
					CacheReadTokens:       actualUsage.CacheReadTokens,
					CacheCreation5mTokens: actualUsage.CacheCreation5mTokens,
					CacheCreation1hTokens: actualUsage.CacheCreation1hTokens,
					ChannelID:             plan.Channel.ID,
					SubscriptionAccountID: subscriptionAccountIDFromPlan(plan),
					Group:                 plan.Auth.Group,
					SessionHash:           sessionHash,
					SessionWindowLimitUSD: sessionWindowLimitUSD,
					IsStream:              true,
					ElapsedTime:           time.Since(startedAt).Milliseconds(),
				}
				// v0.11.0 Phase 2 §2.2: stable upstream cost-key inputs.
				logInput.applyPlanInputs(plan)
				logInput.applyReservation(reservation)
				logInput.applyEnvelope(envelopeFromRawUsage(actualUsage))
				compareNativeUsageShadow(ctx, logInput.Usage)
				if err := s.commitQuotaAfterResponseObserved(ctx, reservation.ReservationId, actualUsage.TotalTokens, true, logInput); err != nil {
					s.logPostResponseCommitError(err)
				} else {
					s.ingestUsageLogAfterResponse(logInput, ctx)
				}
			}
		}
		return result
	}

	// Non-streaming: convert and write. Capture the raw upstream body first so
	// the codex quota snapshot is parsed from the upstream rate-limit fields
	// (used_percent / window_minutes / primary_over_secondary_percent), which the
	// client-facing conversion strips. Restore resp.Body so ConvertResponse still
	// sees the full payload.
	rawUpstream, readErr := io.ReadAll(io.LimitReader(resp.Body, relayprovider.MaxUpstreamResponseBody))
	_ = resp.Body.Close()
	if readErr != nil {
		if accountUsage {
			_ = s.releaseQuota(ctx, reservation.ReservationId, "read upstream body error")
		}
		result.statusCode = http.StatusBadGateway
		result.err = fmt.Errorf("read upstream body: %w", readErr)
		result.write = func(w http.ResponseWriter) {
			s.writeError(w, http.StatusBadGateway, gatewayErrorMessage(http.StatusBadGateway))
		}
		return result
	}
	resp.Body = io.NopCloser(bytes.NewReader(rawUpstream))
	_, outBody, err := convertResponseObserved(ctx, ad, rc, upstreamFmt, resp)
	if err != nil {
		if accountUsage {
			_ = s.releaseQuota(ctx, reservation.ReservationId, "adaptor convert response error")
		}
		result.statusCode = http.StatusInternalServerError
		result.err = relaybiz.MarkUnverifiedResponseError(fmt.Errorf("adaptor convert response: %w", err))
		result.write = func(w http.ResponseWriter) {
			s.writeError(w, http.StatusInternalServerError, gatewayErrorMessage(http.StatusInternalServerError))
		}
		return result
	}
	s.recordCodexQuotaSnapshot(ctx, plan, rawUpstream)
	result.statusCode = http.StatusOK
	slotTransferred = true // slot released when the response has been written, below
	result.write = func(w http.ResponseWriter) {
		defer releaseSlotWithReport()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(outBody) // #nosec G705 -- adaptor output is JSON and nosniff is set above.

		// Commit real usage from the converted response body.
		if accountUsage {
			usage := extractRawUsage(outBody, estimateRawTokens(rawBody))
			logInput := usageLogInput{
				UserID:                plan.Auth.UserID,
				TokenID:               plan.Auth.TokenID,
				TokenName:             plan.Auth.TokenName,
				RequestID:             requestID,
				Endpoint:              formatToEndpoint(inbound),
				ModelName:             s.BillingModelName(clientModel, plan.ResolvedModel, plan.ResolvedModel),
				Quota:                 usage.TotalTokens,
				PromptTokens:          usage.PromptTokens,
				CompletionTokens:      usage.CompletionTokens,
				CacheReadTokens:       usage.CacheReadTokens,
				CacheCreation5mTokens: usage.CacheCreation5mTokens,
				CacheCreation1hTokens: usage.CacheCreation1hTokens,
				ChannelID:             plan.Channel.ID,
				SubscriptionAccountID: subscriptionAccountIDFromPlan(plan),
				Group:                 plan.Auth.Group,
				SessionHash:           sessionHash,
				SessionWindowLimitUSD: sessionWindowLimitUSD,
				ElapsedTime:           time.Since(startedAt).Milliseconds(),
			}
			// v0.11.0 Phase 2 §2.2: stable upstream cost-key inputs.
			logInput.applyPlanInputs(plan)
			logInput.applyReservation(reservation)
			logInput.applyEnvelope(envelopeFromRawUsage(usage))
			compareNativeUsageShadow(ctx, logInput.Usage)
			if err := s.commitQuotaAfterResponseObserved(ctx, reservation.ReservationId, usage.TotalTokens, true, logInput); err != nil {
				s.logPostResponseCommitError(err)
			} else {
				s.ingestUsageLogAfterResponse(logInput, ctx)
			}
		}
	}
	return result
}

func (s *HTTPServer) subscriptionFailoverMaxAttempts() int {
	if s == nil || s.wsPoolCfg.failoverMaxSwitches <= 0 {
		return 3
	}
	return s.wsPoolCfg.failoverMaxSwitches + 1
}

// subscriptionAttemptSucceeded reports whether a terminal adaptor result was a
// successful upstream response (2xx, not a retryable/failed attempt). Only these
// bind a session -> account stickiness record.
func subscriptionAttemptSucceeded(result subscriptionAdaptorResult) bool {
	return result.err == nil && !result.retryable && result.statusCode >= 200 && result.statusCode < 300
}

// bindSubscriptionSession records that this conversation was served by the given
// subscription account so the next turn reuses it (docs #7). It is a no-op
// unless session stickiness is enabled with a sticky store and a non-empty
// session hash. The prior binding is read to classify the outcome: "hit" when
// the served account was already the bound one, "rebind" otherwise (including
// the first bind of a session).
func (s *HTTPServer) bindSubscriptionSession(ctx context.Context, group, sessionHash string, served *relaybiz.RelayPlan) {
	if s == nil || !s.subscriptionSessionStickyEnabled || s.wsSticky == nil {
		return
	}
	sessionHash = strings.TrimSpace(sessionHash)
	if sessionHash == "" {
		return
	}
	servedID := subscriptionAccountIDFromPlan(served)
	if servedID <= 0 {
		return
	}
	if served != nil && served.Auth != nil {
		sessionHash = routing.SessionKey(served.Auth.RoutingContext, sessionHash)
	}
	prior := s.wsSticky.LookupSessionChannel(ctx, group, sessionHash)
	s.wsSticky.BindSessionChannel(ctx, group, sessionHash, servedID, s.openAIWSStickyTTL())
	result := "rebind"
	if prior == servedID {
		result = "hit"
	}
	metrics.RelaySubscriptionStickyTotal.WithLabelValues(result, subscriptionMetricPlatform(served)).Inc()
}

func (s *HTTPServer) blockRuntimeAccount(ctx context.Context, accountID int64, statusCode int, err error) {
	if s == nil || s.runtimeBlocker == nil || accountID <= 0 {
		return
	}
	duration := s.runtimeBlockDuration(statusCode)
	if duration <= 0 {
		return
	}
	reason := fmt.Sprintf("status=%d", statusCode)
	if err != nil {
		reason = err.Error()
	}
	_ = s.runtimeBlocker.Block(ctx, accountID, time.Now().Add(duration), reason)
	metrics.RelayRuntimeBlocksTotal.WithLabelValues(subscriptionRetryReason(subscriptionAdaptorResult{statusCode: statusCode, err: err})).Inc()
	metrics.RelayRuntimeBlockActive.Set(float64(s.runtimeBlocker.Metrics().ActiveSize))
}

func (s *HTTPServer) selectSubscriptionFailoverPlan(ctx context.Context, base, current *relaybiz.RelayPlan, clientModel string, failed map[int64]bool) (*relaybiz.RelayPlan, error) {
	if s == nil || s.relayUsecase == nil || base == nil || base.Auth == nil {
		return nil, fmt.Errorf("relay usecase unavailable")
	}
	if err := relaybiz.RecheckRoutingAdmission(ctx, base.Auth, clientModel); err != nil {
		return nil, err
	}
	// pass the GLOBALLY-resolved model (pre-channel-mapping),
	// not base.ResolvedModel (which already carries account A's mapping).
	// SelectSubscriptionFailover recomputes the new account's mapping from
	// this base; feeding A's mapped name would stack mappings and send B
	// upstream a model name A produced.
	resolvedModel := base.BaseModel()
	if resolvedModel == "" && current != nil {
		resolvedModel = current.BaseModel()
	}
	next, err := s.relayUsecase.SelectSubscriptionFailover(ctx, base.Auth.Group, clientModel, resolvedModel, failed)
	if err != nil {
		return nil, err
	}
	next.Auth = base.Auth
	return next, nil
}

func isSubscriptionRuntimeRetryableStatus(statusCode int) bool {
	return statusCode == http.StatusTooManyRequests || statusCode >= 500
}

func writeUpstreamPassthrough(w http.ResponseWriter, statusCode int, header http.Header, body []byte) {
	if contentType := header.Get("Content-Type"); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	} else {
		w.Header().Set("Content-Type", "application/json")
	}
	if retryAfter := header.Get("Retry-After"); retryAfter != "" {
		w.Header().Set("Retry-After", retryAfter)
	}
	w.WriteHeader(statusCode)
	_, _ = w.Write(body)
}

func (s *HTTPServer) recordCodexQuotaSnapshot(ctx context.Context, plan *relaybiz.RelayPlan, body []byte) {
	if s == nil || plan == nil || plan.Account == nil || plan.Account.Platform != "codex" {
		return
	}
	if s.accountQuotaRecorder == nil {
		metrics.RelayCodexQuotaSnapshotsTotal.WithLabelValues("recorder_missing").Inc()
		return
	}
	snapshot, ok := relayquota.ParseCodexSnapshot(body, time.Now())
	if !ok {
		metrics.RelayCodexQuotaSnapshotsTotal.WithLabelValues("parse_miss").Inc()
		return
	}
	accountID := plan.Account.ID
	if accountID <= 0 {
		return
	}
	if snapshot.PrimaryUsedPercent != nil {
		metrics.RelayCodexQuotaUsedPercent.WithLabelValues("primary").Set(*snapshot.PrimaryUsedPercent)
	}
	if snapshot.SecondaryUsedPercent != nil {
		metrics.RelayCodexQuotaUsedPercent.WithLabelValues("secondary").Set(*snapshot.SecondaryUsedPercent)
	}
	if err := s.accountQuotaRecorder.RecordAccountQuotaSnapshot(ctx, accountID, snapshot); err != nil {
		metrics.RelayCodexQuotaSnapshotsTotal.WithLabelValues("record_error").Inc()
		return
	}
	metrics.RelayCodexQuotaSnapshotsTotal.WithLabelValues("recorded").Inc()
	if relayquota.ShouldAutoPause(snapshot, 95, 100) {
		if err := s.accountQuotaRecorder.AutoPauseAccount(ctx, accountID, "codex quota exhausted"); err != nil {
			metrics.RelayCodexQuotaSnapshotsTotal.WithLabelValues("auto_pause_error").Inc()
			return
		}
		metrics.RelayCodexQuotaSnapshotsTotal.WithLabelValues("auto_paused").Inc()
	}
}

func subscriptionMetricPlatform(plan *relaybiz.RelayPlan) string {
	if plan != nil && plan.Account != nil && plan.Account.Platform != "" {
		return plan.Account.Platform
	}
	if plan != nil && plan.Channel != nil {
		switch plan.Channel.Type {
		case relayprovider.ChannelTypeCodexOAuth:
			return "codex"
		case relayprovider.ChannelTypeClaudeOAuth:
			return "claude"
		case relayprovider.ChannelTypeZhipuPlan:
			return "zhipu"
		case relayprovider.ChannelTypeMinimaxPlan:
			return "minimax"
		case relayprovider.ChannelTypeKimiOAuth:
			return "kimi"
		}
	}
	return "unknown"
}

func subscriptionAdaptorMetricResult(result subscriptionAdaptorResult) string {
	if result.statusCode >= 200 && result.statusCode < 300 && result.err == nil {
		return "success"
	}
	if result.retryable {
		return "retryable_" + statusClass(result.statusCode)
	}
	if result.statusCode > 0 {
		return statusClass(result.statusCode)
	}
	return "error"
}

func subscriptionRetryReason(result subscriptionAdaptorResult) string {
	if result.concurrencyFull {
		return "concurrency"
	}
	if result.rpmFull {
		return "rpm"
	}
	if result.sessionWindowFull {
		return "session_window"
	}
	if result.retryableSameAccount {
		return "same_account"
	}
	if result.statusCode == http.StatusTooManyRequests {
		return "429"
	}
	if result.statusCode == passthrough.StatusOverloaded {
		return "529"
	}
	if result.statusCode > 0 {
		return statusClass(result.statusCode)
	}
	if result.err != nil {
		return "network_error"
	}
	return "unknown"
}

func statusClass(statusCode int) string {
	switch {
	case statusCode >= 500:
		return "5xx"
	case statusCode >= 400:
		return "4xx"
	case statusCode >= 300:
		return "3xx"
	case statusCode >= 200:
		return "2xx"
	default:
		return "network_error"
	}
}

// runtimeBlockDuration returns how long to cool an account down for a given
// upstream status, honouring the configured overrides (SetRuntimeBlockDurations)
// and falling back to the built-in defaults (429=5s, 401=2m, 5xx=2m). Other
// statuses are not blocked.
func (s *HTTPServer) runtimeBlockDuration(statusCode int) time.Duration {
	var cfg runtimeBlockConfig
	if s != nil {
		cfg = s.runtimeBlockCfg
	}
	switch {
	case statusCode == http.StatusTooManyRequests:
		if cfg.rateLimited > 0 {
			return cfg.rateLimited
		}
		return 5 * time.Second
	case statusCode == passthrough.StatusOverloaded:
		if cfg.overloaded > 0 {
			return cfg.overloaded
		}
		return 30 * time.Second
	case statusCode == http.StatusUnauthorized:
		if cfg.unauthorized > 0 {
			return cfg.unauthorized
		}
		return 2 * time.Minute
	case statusCode >= 500:
		if cfg.serverError > 0 {
			return cfg.serverError
		}
		return 2 * time.Minute
	}
	return 0
}

// accountTypeOrDefault returns the subscription account type, defaulting to
// "oauth" for legacy records that do not carry an explicit account_type.
func accountTypeOrDefault(t string) string {
	if t == "" {
		return "oauth"
	}
	return t
}

// subscriptionAccountMetadataFromPlan projects the first-class subscription
// account selected during planning into the metadata the relay context needs.
// This is the canonical path: the access token, upstream account id and
// fingerprint all come from the account entity, not from the generic channel.
func subscriptionAccountMetadataFromPlan(a *relaybiz.SubscriptionAccount) *relaycredential.SubscriptionAccountMetadata {
	if a == nil {
		return nil
	}
	platform := relaycredential.PlatformClaude
	switch a.Platform {
	case "codex":
		platform = relaycredential.PlatformCodex
	case "claude":
		platform = relaycredential.PlatformClaude
	case "zhipu":
		platform = relaycredential.PlatformZhipu
	case "minimax":
		platform = relaycredential.PlatformMinimax
	case "kimi":
		platform = relaycredential.PlatformKimi
	}
	return &relaycredential.SubscriptionAccountMetadata{
		ID:          a.ID,
		AccessToken: a.AccessToken,
		AccountID:   a.AccountID,
		Platform:    platform,
		AccountType: accountTypeOrDefault(a.AccountType),
		Fingerprint: a.Fingerprint,
		GroupID:     a.Group,
	}
}

// subscriptionAccountIDFromPlan returns the real subscription account id
// selected during planning, or 0 for ordinary API-key channels.
func subscriptionAccountIDFromPlan(plan *relaybiz.RelayPlan) int64 {
	if plan == nil || plan.Account == nil {
		return 0
	}
	return plan.Account.ID
}

// subscriptionAccountIDFromChannel returns the subscription account id of the
// channel that actually executed the request. Use this in retry/failover paths
// where the original plan may have selected a different source.
func subscriptionAccountIDFromChannel(ch *relaybiz.Channel) int64 {
	if ch == nil {
		return 0
	}
	return ch.SubscriptionAccountID
}

// Freeze the actual outgoing model, including passthrough and per-source mappings.
func upstreamCostKeyInputsFromPlan(plan *relaybiz.RelayPlan) (sourceKind, upstreamModelID string) {
	if plan == nil {
		return "", ""
	}
	if plan.Account != nil {
		model := strings.TrimSpace(plan.ResolvedModel)
		if model == "" {
			model = strings.TrimSpace(plan.Account.UpstreamModelID)
		}
		return relaybiz.UpstreamSourceSubscription, model
	}
	if plan.Channel != nil {
		model := strings.TrimSpace(plan.ResolvedModel)
		if model == "" {
			model = relaybiz.ResolveChannelModel(plan.Channel, plan.BaseModel())
		}
		source := relaybiz.UpstreamSourceChannel
		if plan.Channel.SubscriptionAccountID > 0 {
			source = relaybiz.UpstreamSourceSubscription
		}
		return source, model
	}
	return "", ""
}

// isPromptExclusiveChannel reports whether the selected upstream uses
// mutually-exclusive prompt / cache_read / cache_creation token buckets
// (ADR §3.3 — Anthropic Messages API and all Anthropic-compatible providers:
func isPromptExclusiveChannel(plan *relaybiz.RelayPlan) bool {
	return relaybiz.IsPromptExclusiveChannel(plan)
}

func isPromptExclusiveChannelType(chType int32) bool {
	return relaybiz.IsPromptExclusiveChannelType(chType)
}

func fallbackSubscriptionAccountMetadata(plan *relaybiz.RelayPlan, ch *relaybiz.Channel) *relaycredential.SubscriptionAccountMetadata {
	meta := &relaycredential.SubscriptionAccountMetadata{
		ID:       ch.ID,
		GroupID:  ch.Group,
		Platform: relaycredential.PlatformClaude,
	}
	meta.AccountID = fmt.Sprintf("%d", ch.ID)
	switch ch.Type {
	case relayprovider.ChannelTypeCodexOAuth:
		meta.Platform = relaycredential.PlatformCodex
	case relayprovider.ChannelTypeClaudeOAuth:
		meta.Platform = relaycredential.PlatformClaude
	case relayprovider.ChannelTypeZhipuPlan:
		meta.Platform = relaycredential.PlatformZhipu
	case relayprovider.ChannelTypeMinimaxPlan:
		meta.Platform = relaycredential.PlatformMinimax
	case relayprovider.ChannelTypeKimiOAuth:
		meta.Platform = relaycredential.PlatformKimi
	}
	meta.AccessToken = ch.Key
	return meta
}
