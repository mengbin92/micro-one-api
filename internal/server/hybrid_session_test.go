package server

import (
	relayprovider "micro-one-api/domain/upstream/provider"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	khttp "github.com/go-kratos/kratos/v3/transport/http"
	relaybiz "micro-one-api/internal/biz"
)

func TestSessionScopePrecedesForwardOnAllRoutes(t *testing.T) {
	for _, orch := range []bool{false, true} {
		for _, route := range []string{"/v1/chat/completions", "/v1/responses", "/v1/messages"} {
			prefix := "legacy"
			if orch {
				prefix = "orchestrator"
			}
			t.Run(prefix+route, func(t *testing.T) {
				account := stickyCodexPlan(42, 1).Account
				account.SessionWindowLimitUSD = 1
				billing := &rawBillingClient{}
				uc := relaybiz.NewRelayUsecase(adaptorFailoverIdentity{}, &adaptorFailoverChannelClient{accounts: []*relaybiz.SubscriptionAccount{account}}, nil, nil)
				s := NewHTTPServer(nil, nil, billing, relayprovider.NewProviderFactory(time.Second), uc)
				s.SetHybridAdaptorEnabled(true)
				upstream := 0
				s.SetOAuthHTTPClient(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					upstream++
					return newJSONResponse(`{"id":"r","object":"response","model":"gpt-5","status":"completed","output":[{"type":"message","id":"m","role":"assistant","content":[{"type":"output_text","text":"ok"}]}]}`), nil
				})})
				body := `{"model":"gpt-5","messages":[{"role":"user","content":"hi"}],"stream":false}`
				if route == "/v1/responses" {
					body = `{"model":"gpt-5","input":"hi","stream":false}`
				}
				if route == "/v1/messages" {
					body = `{"model":"gpt-5","max_tokens":80,"messages":[{"role":"user","content":"hi"}],"stream":false}`
				}
				r := httptest.NewRequest(http.MethodPost, route, strings.NewReader(body))
				s.SetSubscriptionSessionStickyEnabled(true)
				if orch {
					s.SetRelayOrchestratorEnabled(true)
					s.SetRelayOrchestratorTokenHMACAllowlist(relayOrchestratorTestHMACKey, []string{relayOrchestratorTestDigest("dummy")})
				}
				hash := strings.Repeat("a", 257)
				r.Header.Set("X-Session-Hash", hash)
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("Authorization", "Bearer dummy")
				rec := httptest.NewRecorder()
				srv := khttp.NewServer()
				s.RegisterRoutes(srv)
				srv.ServeHTTP(rec, r)
				t.Logf("http=%d reservations=%d upstream_requests=%d", rec.Code, len(billing.reserveRequests), upstream)
				if rec.Code != 400 || len(billing.reserveRequests) > 0 || upstream > 0 {
					t.Errorf("body=%q", rec.Body.String())
				}
			})
		}
	}
}
