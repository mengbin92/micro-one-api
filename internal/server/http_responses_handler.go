package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	relayprovider "micro-one-api/domain/upstream/provider"
	relaybiz "micro-one-api/internal/biz"
)

func (s *HTTPServer) handleResponsesRelay(w http.ResponseWriter, r *http.Request) {
	// Codex Responses WebSocket: when the client sends an Upgrade: websocket
	// request against /v1/responses, hand off to the WS forwarder instead of
	// the HTTP/SSE path. This is the ingress point for the new Responses WS
	// protocol used by the Codex CLI.
	if isOpenAIWSUpgradeRequest(r) {
		s.handleResponsesWebSocket(r.Context(), w, r)
		return
	}

	upstreamPath := r.URL.Path
	if strings.HasPrefix(upstreamPath, "/v1/") {
		upstreamPath = strings.TrimPrefix(upstreamPath, "/v1")
	}

	if r.URL.Path == "/v1/responses" || r.URL.Path == "/v1/responses/input_tokens" || r.URL.Path == "/v1/responses/compact" {
		if r.Method != http.MethodPost {
			s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		s.handleResponsesCreateLike(w, r, upstreamPath)
		return
	}

	responseID, ok := parseResponsesResourcePath(r.Method, r.URL.Path)
	if !ok {
		s.writeError(w, http.StatusNotFound, "response not found")
		return
	}
	s.handleResponsesResource(w, r, upstreamPath, responseID)
}

func (s *HTTPServer) handleResponsesCreateLike(w http.ResponseWriter, r *http.Request, upstreamPath string) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		s.writeError(w, http.StatusUnauthorized, "missing authorization header")
		return
	}
	if !strings.HasPrefix(authHeader, "Bearer ") {
		s.writeError(w, http.StatusUnauthorized, "invalid authorization header format")
		return
	}
	token := strings.TrimPrefix(authHeader, "Bearer ")
	if token == "" {
		s.writeError(w, http.StatusUnauthorized, "missing token")
		return
	}

	body, err := readRouteRequestBody(r)
	if err != nil {
		s.writeRequestBodyError(w, r, err)
		return
	}
	setRelayObservationStream(r.Context(), isRawStreamRequest(body))

	clientModel := extractRawModel(body)
	previousResponseID := extractPreviousResponseID(body)
	sessionHash := extractSessionHashFromRequest(r, body)
	if clientModel == "" {
		if previousRoute, ok := s.lookupResponseRouteWithSticky(r.Context(), token, "", previousResponseID); ok {
			s.forwardResponsesToStoredRoute(w, r, upstreamPath, body, token, previousRoute, isRawStreamRequest(body))
			return
		}
		s.writeError(w, http.StatusBadRequest, "model is required")
		return
	}

	var plan *relaybiz.RelayPlan
	if s.wsScheduler != nil {
		plan, err = s.wsScheduler.ResolvePlan(r.Context(), token, clientModel, previousResponseID, sessionHash)
	} else {
		plan, err = s.relayUsecase.Plan(r.Context(), relaybiz.RelayRequest{
			ClientIP: relayClientIP(r),
			Token:    token,
			Model:    clientModel,
		})
	}
	if err != nil {
		s.handleRelayPlanError(w, err)
		return
	}
	if err := s.checkUserRPM(r.Context(), plan.Auth.UserID); err != nil {
		s.writeUserRPMError(w)
		return
	}
	if s.hybridAdaptorEnabled && plan.Channel != nil && isSubscriptionChannel(plan.Channel.Type) {
		s.handleResponsesCreateLikeViaAdaptor(w, r, plan, clientModel, body, sessionHash)
		return
	}
	upstreamBody := rewriteRawModel(body, plan.ResolvedModel)

	var upstreamResp *relayprovider.RawResponse
	var responseChannel *relaybiz.Channel
	retryStartedAt := time.Now()
	retryExecutor := s.relayUsecase.NewRetryExecutor()
	result := retryExecutor.ExecuteWithCandidates(r.Context(), plan, subscriptionAccountIDFromPlan(plan), func(ctx context.Context, ch *relaybiz.Channel) error {
		startedAt := time.Now()
		requestID := generateRequestID()
		// re-apply the retried channel's per-channel model mapping so
		// the upstream body and billing use the new channel's mapping.
		currentResolvedModel := relaybiz.ResolveChannelModel(ch, plan.BaseModel()) // recompute from global model
		retriedBody := rewriteRawModel(upstreamBody, currentResolvedModel)
		billingModel := s.BillingModelName(clientModel, plan.ResolvedModel, currentResolvedModel)
		protocol := "unsupported"
		if r.URL.Path == "/v1/responses" {
			protocol = "openai_responses"
		}
		// The submitted bytes still contain duplicate keys that model
		// rewriting would otherwise collapse before pricing admission.
		ctx = tierAttemptContext(ctx, body, protocol, ch)
		reservation, reserveErr := s.reserveQuota(
			ctx,
			fmt.Sprintf("%d", plan.Auth.UserID),
			requestID,
			estimateRawTokens(retriedBody),
			billingModel,
			fmt.Sprintf("%d", ch.ID),
			subscriptionAccountIDFromChannel(ch),
			plan.Auth.RoutingContext,
		)
		if reserveErr != nil {
			return reserveFailure(reserveErr)
		}
		if reservation.ServiceTierPricingVersion == 1 {
			if _, limitErr := tierOutputLimit(ctx); limitErr != nil {
				_ = s.releaseQuota(ctx, reservation.ReservationId, "invalid bounded pricing request")
				return reserveFailure(limitErr)
			}
		}
		releaseChannel, slotErr := s.relayUsecase.AcquireChannelSlot(ctx, ch)
		if slotErr != nil {
			_ = s.releaseQuota(ctx, reservation.ReservationId, "channel slot admission rejected")
			return slotErr
		}
		defer releaseChannel()
		ctx = s.observeNativeUsage(ctx, ch, requestID, currentResolvedModel)

		if isRawStreamRequest(body) {
			streamResp, streamErr := s.forwardResponsesRawStream(ctx, ch, r.Method, upstreamPath, r.URL.RawQuery, r.Header.Clone(), retriedBody)
			if streamErr != nil {
				terminalErr := streamErr
				logResponsesUpstreamFailure(ctx, r.URL.Path, true, "native", streamErr)
				_ = s.releaseQuota(ctx, reservation.ReservationId, "upstream stream error")
				return terminalErr
			}
			usage := newResponsesStreamUsageTracker(estimateRawUsage(upstreamBody))
			if reservation.ServiceTierPricingVersion == 1 {
				usage = newTierResponsesStreamUsageTracker()
			}
			completed := writeRawStreamResponse(w, streamResp, usage)
			if !completed || ctx.Err() != nil {
				_ = s.releaseTierQuota(ctx, reservation, tierAttemptLog(plan, ch, reservation, billingModel, r.URL.Path, true, startedAt), usage.tier, "incomplete_or_cancelled_stream")
				return relayStreamInterrupted(ctx, nil)
			}
			actualUsage := usage.Usage()
			usageEnvelope := envelopeFromRawUsage(actualUsage)
			if reservation.ServiceTierPricingVersion == 1 && usage.SawUsage() {
				usageEnvelope = envelopeFromCompleteTierResponsesUsage(actualUsage)
			}
			if reservation.ServiceTierPricingVersion == 1 && (!usage.SawUsage() || usageEnvelope.ParseStatus != relaybiz.UsageParseVerified) {
				_ = s.releaseTierQuota(ctx, reservation, tierAttemptLog(plan, ch, reservation, billingModel, r.URL.Path, true, startedAt), usage.tier, "service_tier_usage_missing")
				upstreamResp, responseChannel = &relayprovider.RawResponse{StatusCode: streamResp.StatusCode}, ch
				return nil
			}
			logInput := usageLogInput{
				UserID:           plan.Auth.UserID,
				TokenID:          plan.Auth.TokenID,
				TokenName:        plan.Auth.TokenName,
				RequestID:        requestID,
				Endpoint:         r.URL.Path,
				ModelName:        s.BillingModelName(clientModel, plan.ResolvedModel, currentResolvedModel),
				Quota:            actualUsage.TotalTokens,
				PromptTokens:     actualUsage.PromptTokens,
				CompletionTokens: actualUsage.CompletionTokens,
				CacheReadTokens:  actualUsage.CacheReadTokens,
				ChannelID:        ch.ID,
				ElapsedTime:      time.Since(startedAt).Milliseconds(),
				IsStream:         true,

				PromptExclusive: isPromptExclusiveChannelType(ch.Type)}
			logInput.applyChannelInputs(ch)
			logInput.applyReservation(reservation)
			logInput.applyTier(ctx, usage.tier)
			logInput.applyEnvelope(usageEnvelope)
			compareNativeUsageShadow(ctx, logInput.Usage)
			if err := s.commitQuotaAfterResponseObserved(ctx, reservation.ReservationId, actualUsage.TotalTokens, true, logInput); err != nil {
				s.logPostResponseCommitError(err)
			} else {
				logUpstreamUsage(logInput)
				s.ingestUsageLogAfterResponse(logInput, r.Context())
			}
			upstreamResp = &relayprovider.RawResponse{StatusCode: streamResp.StatusCode}
			responseChannel = ch
			if responseID := usage.ResponseID(); responseID != "" {
				s.storeResponseRoute(responseID, responseRoute{Model: clientModel, GlobalModel: plan.BaseModel(), ResolvedModel: currentResolvedModel, Channel: *ch, UserID: plan.Auth.UserID, TokenID: plan.Auth.TokenID, RoutingGroupID: resolvedGroupID(plan.Auth), SubscriptionAccountID: subscriptionAccountIDFromChannel(ch)})
			}
			return nil
		}

		resp, forwardErr := s.forwardResponsesRaw(ctx, ch, r.Method, upstreamPath, r.URL.RawQuery, r.Header.Clone(), retriedBody)
		if forwardErr != nil {
			terminalErr := forwardErr
			logResponsesUpstreamFailure(ctx, r.URL.Path, false, "native", forwardErr)
			_ = s.releaseQuota(ctx, reservation.ReservationId, "upstream error")
			return terminalErr
		}

		usage := extractRawUsage(resp.Body, estimateRawTokens(retriedBody))
		usageEnvelope := envelopeFromRawUsage(usage)
		completeTierUsage := true
		if reservation.ServiceTierPricingVersion == 1 {
			usage, completeTierUsage = completeTierResponsesUsage(resp.Body)
			usageEnvelope = envelopeFromCompleteTierResponsesUsage(usage)
		}
		if reservation.ServiceTierPricingVersion == 1 && (!completeTierUsage || usageEnvelope.ParseStatus != relaybiz.UsageParseVerified) {
			var tier tierObservation
			tier.observeJSON(resp.Body)
			_ = s.releaseTierQuota(ctx, reservation, tierAttemptLog(plan, ch, reservation, billingModel, r.URL.Path, false, startedAt), tier, "service_tier_usage_missing")
			upstreamResp, responseChannel = resp, ch
			return nil
		}
		logInput := usageLogInput{
			UserID:           plan.Auth.UserID,
			TokenID:          plan.Auth.TokenID,
			TokenName:        plan.Auth.TokenName,
			RequestID:        requestID,
			Endpoint:         r.URL.Path,
			ModelName:        s.BillingModelName(clientModel, plan.ResolvedModel, currentResolvedModel),
			Quota:            usage.TotalTokens,
			PromptTokens:     usage.PromptTokens,
			CompletionTokens: usage.CompletionTokens,
			CacheReadTokens:  usage.CacheReadTokens,
			ChannelID:        ch.ID,
			ElapsedTime:      time.Since(startedAt).Milliseconds(),
			IsStream:         false,

			PromptExclusive: isPromptExclusiveChannelType(ch.Type)}
		logInput.applyChannelInputs(ch)
		logInput.applyReservation(reservation)
		var tier tierObservation
		tier.observeJSON(resp.Body)
		logInput.applyTier(ctx, tier)
		logInput.applyEnvelope(usageEnvelope)
		compareNativeUsageShadow(ctx, logInput.Usage)
		if err := s.commitQuota(ctx, reservation.ReservationId, usage.TotalTokens, true, logInput); err != nil {
			return relaybiz.MarkPostForwardError(err)
		}
		logUpstreamUsage(logInput)
		s.ingestUsageLog(ctx, logInput)
		upstreamResp = resp
		responseChannel = ch
		return nil
	})

	// Finalize routing selection outcome (code review #1/#2).
	s.finalizeSelectionFromResult(plan, result, time.Since(retryStartedAt))
	recordRelayRetryOutcome(r.Context(), result.Fallback, result.Err, result.FallbackReason)
	if errors.Is(result.Err, errRelayStreamInterrupted) {
		return
	}

	if result.Err != nil {
		setErrorChannel(w, result.Channel)
		logResponsesUpstreamFailure(r.Context(), r.URL.Path, isRawStreamRequest(body), "terminal", result.Err)
		s.writeResponsesUpstreamError(w, result.Err)
		return
	}
	if upstreamResp == nil || responseChannel == nil {
		s.writeError(w, http.StatusBadGateway, "upstream service error")
		return
	}

	if s.wsScheduler != nil {
		s.wsScheduler.BindSession(r.Context(), &relaybiz.RelayPlan{
			Auth:          plan.Auth,
			Channel:       responseChannel,
			GlobalModel:   plan.BaseModel(),
			ResolvedModel: plan.ResolvedModel,
			Account:       plan.Account,
		}, sessionHash)
	}
	if upstreamResp.Body == nil {
		return
	}
	if responseID := extractResponseID(upstreamResp.Body); responseID != "" {
		route := responseRoute{
			Model: clientModel, GlobalModel: plan.BaseModel(), ResolvedModel: plan.ResolvedModel,
			Channel: *responseChannel, UserID: plan.Auth.UserID, TokenID: plan.Auth.TokenID, RoutingGroupID: resolvedGroupID(plan.Auth),
			SubscriptionAccountID: subscriptionAccountIDFromChannel(responseChannel),
		}
		// v0.11.0 review M2: when the executed channel belongs to the planned
		// subscription account, store the account object so the next turn does
		// not need to re-resolve it via RPC.
		if route.SubscriptionAccountID > 0 && plan.Account != nil && plan.Account.ID == route.SubscriptionAccountID {
			route.Account = plan.Account
		}
		s.storeResponseRoute(responseID, route)
	}
	writeRawResponse(w, upstreamResp)
}

func (s *HTTPServer) handleResponsesResource(w http.ResponseWriter, r *http.Request, upstreamPath, responseID string) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		s.writeError(w, http.StatusUnauthorized, "missing authorization header")
		return
	}
	if !strings.HasPrefix(authHeader, "Bearer ") {
		s.writeError(w, http.StatusUnauthorized, "invalid authorization header format")
		return
	}
	token := strings.TrimPrefix(authHeader, "Bearer ")
	if token == "" {
		s.writeError(w, http.StatusUnauthorized, "missing token")
		return
	}

	route, ok := s.lookupResponseRoute(responseID)
	if !ok {
		s.writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{
				"message": "response route not found",
				"type":    "invalid_request_error",
				"param":   "response_id",
				"code":    "response_not_found",
			},
		})
		return
	}

	body, err := readRouteRequestBody(r)
	if err != nil {
		s.writeRequestBodyError(w, r, err)
		return
	}
	s.forwardResponsesToStoredRoute(w, r, upstreamPath, body, token, route, false)
}

func (s *HTTPServer) forwardResponsesToStoredRoute(w http.ResponseWriter, r *http.Request, upstreamPath string, body []byte, token string, route responseRoute, stream bool) {
	authSnapshot, err := s.getAuthSnapshotForGroup(r.Context(), token, route.RoutingGroupID)
	if err != nil {
		s.handleIdentityError(w, err)
		return
	}
	if route.UserID != 0 && route.UserID != authSnapshot.UserId {
		s.writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{
				"message": "response route not found",
				"type":    "invalid_request_error",
				"param":   "response_id",
				"code":    "response_not_found",
			},
		})
		return
	}
	refreshed, allowed := s.refreshStoredResponseRoute(r.Context(), authSnapshot, route.Model, route)
	if !allowed {
		s.writeError(w, http.StatusNotFound, "response route not found")
		return
	}
	route = refreshed
	admitted, admissionErr := s.relayUsecase.AdmitUpstreamExecution(r.Context(), &route.Channel)
	if admissionErr != nil {
		s.writeResponsesUpstreamError(w, admissionErr)
		return
	}
	route.Channel = *admitted
	healthReported := false
	defer func() {
		if !healthReported && route.Channel.HealthProbeID != "" {
			s.relayUsecase.RecordUpstreamResult(r.Context(), &route.Channel, fmt.Errorf("upstream attempt ended before verified completion"), 0, time.Now())
		}
	}()
	if err := s.checkUserRPM(r.Context(), authSnapshot.UserId); err != nil {
		s.writeUserRPMError(w)
		return
	}

	requestID := generateRequestID()
	resolvedModel := routeResolvedModel(route)
	r = r.WithContext(channelAttemptContext(r.Context(), requestID, 1, &route.Channel, resolvedModel))
	billingModel := s.BillingModelName(route.Model, routeResolvedModel(route), resolvedModel)
	reservation, err := s.reserveAuthenticatedQuota(
		r.Context(),
		fmt.Sprintf("%d", authSnapshot.UserId),
		requestID,
		estimateRawTokens(body),
		billingModel,
		fmt.Sprintf("%d", route.Channel.ID),
		route.SubscriptionAccountID,
		authSnapshot,
		route.RoutingGroupID,
	)
	if err != nil {
		s.writeError(w, http.StatusPaymentRequired, "quota reservation failed")
		return
	}

	startedAt := time.Now()
	releaseChannel, slotErr := s.relayUsecase.AcquireChannelSlot(r.Context(), &route.Channel)
	if slotErr != nil {
		_ = s.releaseQuota(r.Context(), reservation.ReservationId, "channel slot admission rejected")
		s.writeResponsesUpstreamError(w, slotErr)
		return
	}
	defer releaseChannel()
	r = r.WithContext(s.observeNativeUsage(r.Context(), &route.Channel, requestID, resolvedModel))
	if stream {
		streamResp, err := s.forwardResponsesRawStream(r.Context(), &route.Channel, r.Method, upstreamPath, r.URL.RawQuery, r.Header.Clone(), body)
		if err != nil {
			s.relayUsecase.RecordUpstreamResult(r.Context(), &route.Channel, err, time.Since(startedAt).Milliseconds(), startedAt)
			healthReported = true
			terminalErr := err
			logResponsesUpstreamFailure(r.Context(), r.URL.Path, true, "native", err)
			_ = s.releaseQuota(r.Context(), reservation.ReservationId, "upstream stream error")
			logResponsesUpstreamFailure(r.Context(), r.URL.Path, true, "terminal", terminalErr)
			s.writeResponsesUpstreamError(w, terminalErr)
			return
		}
		usage := newResponsesStreamUsageTracker(estimateRawUsage(body))
		completed := writeRawStreamResponse(w, streamResp, usage)
		if !completed || r.Context().Err() != nil {
			_ = s.releaseQuota(r.Context(), reservation.ReservationId, "incomplete upstream stream")
			_ = relayStreamInterrupted(r.Context(), nil)
			return
		}
		s.relayUsecase.RecordUpstreamResult(r.Context(), &route.Channel, nil, time.Since(startedAt).Milliseconds(), startedAt)
		healthReported = true
		actualUsage := usage.Usage()
		logInput := usageLogInput{
			UserID:                authSnapshot.UserId,
			TokenID:               authSnapshot.TokenId,
			TokenName:             authSnapshot.TokenName,
			RequestID:             requestID,
			Endpoint:              r.URL.Path,
			ModelName:             s.BillingModelName(route.Model, resolvedModel, resolvedModel),
			Quota:                 actualUsage.TotalTokens,
			PromptTokens:          actualUsage.PromptTokens,
			CompletionTokens:      actualUsage.CompletionTokens,
			CacheReadTokens:       actualUsage.CacheReadTokens,
			ChannelID:             route.Channel.ID,
			SubscriptionAccountID: route.SubscriptionAccountID,
			ElapsedTime:           time.Since(startedAt).Milliseconds(),
			IsStream:              true,

			PromptExclusive: isPromptExclusiveChannelType(route.Channel.Type)}
		logInput.applyChannelInputs(&route.Channel)
		logInput.applyReservation(reservation)
		logInput.applyEnvelope(envelopeFromRawUsage(actualUsage))
		compareNativeUsageShadow(r.Context(), logInput.Usage)
		if err := s.commitQuotaAfterResponseObserved(r.Context(), reservation.ReservationId, actualUsage.TotalTokens, true, logInput); err != nil {
			s.logPostResponseCommitError(err)
		} else {
			s.ingestUsageLogAfterResponse(logInput, r.Context())
		}
		if responseID := usage.ResponseID(); responseID != "" {
			route.UserID = authSnapshot.UserId
			s.storeResponseRoute(responseID, route)
		}
		return
	}

	resp, err := s.forwardResponsesRaw(r.Context(), &route.Channel, r.Method, upstreamPath, r.URL.RawQuery, r.Header.Clone(), body)
	healthErr := err
	if healthErr == nil && (r.Method != http.MethodPost || upstreamPath != "/responses") {
		healthErr = fmt.Errorf("stored response metadata does not verify inference recovery")
	}
	s.relayUsecase.RecordUpstreamResult(r.Context(), &route.Channel, healthErr, time.Since(startedAt).Milliseconds(), startedAt)
	healthReported = true
	if err != nil {
		terminalErr := err
		logResponsesUpstreamFailure(r.Context(), r.URL.Path, false, "native", err)
		_ = s.releaseQuota(r.Context(), reservation.ReservationId, "upstream error")
		logResponsesUpstreamFailure(r.Context(), r.URL.Path, false, "terminal", terminalErr)
		s.writeResponsesUpstreamError(w, terminalErr)
		return
	}

	usage := extractRawUsage(resp.Body, estimateRawTokens(body))
	logInput := usageLogInput{
		UserID:                authSnapshot.UserId,
		TokenID:               authSnapshot.TokenId,
		TokenName:             authSnapshot.TokenName,
		RequestID:             requestID,
		Endpoint:              r.URL.Path,
		ModelName:             s.BillingModelName(route.Model, resolvedModel, resolvedModel),
		Quota:                 usage.TotalTokens,
		PromptTokens:          usage.PromptTokens,
		CompletionTokens:      usage.CompletionTokens,
		CacheReadTokens:       usage.CacheReadTokens,
		ChannelID:             route.Channel.ID,
		SubscriptionAccountID: route.SubscriptionAccountID,
		ElapsedTime:           time.Since(startedAt).Milliseconds(),
		IsStream:              false,

		PromptExclusive: isPromptExclusiveChannelType(route.Channel.Type)}
	logInput.applyChannelInputs(&route.Channel)
	logInput.applyReservation(reservation)
	logInput.applyEnvelope(envelopeFromRawUsage(usage))
	compareNativeUsageShadow(r.Context(), logInput.Usage)
	if err := s.commitQuota(r.Context(), reservation.ReservationId, usage.TotalTokens, true, logInput); err != nil {
		s.writeError(w, http.StatusPaymentRequired, "billing commit failed")
		return
	}
	s.ingestUsageLog(r.Context(), logInput)
	if responseID := extractResponseID(resp.Body); responseID != "" {
		route.UserID = authSnapshot.UserId
		s.storeResponseRoute(responseID, route)
	}
	writeRawResponse(w, resp)
}
