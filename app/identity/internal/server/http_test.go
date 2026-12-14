package server

import (
	"context"
	"encoding/json"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	billingv1 "micro-one-api/api/billing/v1"
	commonv1 "micro-one-api/api/common/v1"
	"micro-one-api/app/identity/internal/biz"
	identitydata "micro-one-api/app/identity/internal/data"
	"micro-one-api/pkg/jsonx"
	"micro-one-api/platform/security"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestIdentityHTTPRegisterLoginAndSelf(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, nil)

	// M5: a client-supplied group must be ignored on public registration.
	registerReq := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"alice","password":"password123","email":"alice@example.com","group":"vip"}`))
	registerRec := httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)
	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	if !strings.Contains(registerRec.Body.String(), `"success":true`) {
		t.Fatalf("register failed: %s", registerRec.Body.String())
	}

	loginReq := httptest.NewRequest(http.MethodPost, "/api/user/login", strings.NewReader(`{"username":"alice","password":"password123"}`))
	loginRec := httptest.NewRecorder()
	srv.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status = %d, body=%s", loginRec.Code, loginRec.Body.String())
	}
	body := loginRec.Body.String()
	if !strings.Contains(body, `"token"`) {
		t.Fatalf("login response missing token: %s", body)
	}

	token := extractJSONField(body, "token")
	selfReq := httptest.NewRequest(http.MethodGet, "/api/user/self", nil)
	selfReq.Header.Set("Authorization", "Bearer "+token)
	selfRec := httptest.NewRecorder()
	srv.ServeHTTP(selfRec, selfReq)
	if selfRec.Code != http.StatusOK {
		t.Fatalf("self status = %d, body=%s", selfRec.Code, selfRec.Body.String())
	}
	if !strings.Contains(selfRec.Body.String(), `"username":"alice"`) {
		t.Fatalf("self response mismatch: %s", selfRec.Body.String())
	}
	// The attacker-supplied "vip" group must have been replaced with "default".
	if !strings.Contains(selfRec.Body.String(), `"group":"default"`) {
		t.Fatalf("self response must show default group, not client-supplied: %s", selfRec.Body.String())
	}
	var self struct {
		Data struct {
			Role int32 `json:"role"`
		} `json:"data"`
	}
	if err := jsonx.Unmarshal(selfRec.Body.Bytes(), &self); err != nil {
		t.Fatal(err)
	}
	if self.Data.Role != biz.RoleCommonUser {
		t.Fatalf("registered user's self role = %d, want %d", self.Data.Role, biz.RoleCommonUser)
	}
}

func TestSelfListsBoundOAuthProviders(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, nil)

	registerReq := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"alice","password":"password123","email":"alice@example.com"}`))
	registerRec := httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)
	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	loginReq := httptest.NewRequest(http.MethodPost, "/api/user/login", strings.NewReader(`{"username":"alice","password":"password123"}`))
	loginRec := httptest.NewRecorder()
	srv.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status = %d, body=%s", loginRec.Code, loginRec.Body.String())
	}
	token := extractJSONField(loginRec.Body.String(), "token")
	registered, err := repo.FindUserByUsername(context.Background(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	userID := registered.ID

	selfReq := httptest.NewRequest(http.MethodGet, "/api/user/self", nil)
	selfReq.Header.Set("Authorization", "Bearer "+token)
	selfRec := httptest.NewRecorder()
	srv.ServeHTTP(selfRec, selfReq)
	if selfRec.Code != http.StatusOK || !strings.Contains(selfRec.Body.String(), `"oauth_providers":[]`) {
		t.Fatalf("self before bind status = %d, body=%s", selfRec.Code, selfRec.Body.String())
	}

	now := time.Now().Unix()
	if err := repo.CreateOAuthIdentity(context.Background(), &biz.OAuthIdentity{
		UserID: userID, Provider: "github", ProviderID: "gh-1", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	selfReq = httptest.NewRequest(http.MethodGet, "/api/user/self", nil)
	selfReq.Header.Set("Authorization", "Bearer "+token)
	selfRec = httptest.NewRecorder()
	srv.ServeHTTP(selfRec, selfReq)
	if selfRec.Code != http.StatusOK {
		t.Fatalf("self after bind status = %d, body=%s", selfRec.Code, selfRec.Body.String())
	}
	if !strings.Contains(selfRec.Body.String(), `"oauth_providers":["github"]`) {
		t.Fatalf("self after bind missing bound provider: %s", selfRec.Body.String())
	}
}

type selfOAuthReadErrorRepo struct{ biz.IdentityRepo }

func (*selfOAuthReadErrorRepo) FindOAuthIdentityByUserProvider(context.Context, int64, string) (*biz.OAuthIdentity, error) {
	return nil, context.DeadlineExceeded
}

func TestSelfRejectsUnavailableOAuthBindingState(t *testing.T) {
	repo := &selfOAuthReadErrorRepo{IdentityRepo: identitydata.NewMemoryRepositoryForTest()}
	uc := biz.NewIdentityUsecase(repo, nil)
	if _, err := uc.Register(context.Background(), "alice", "password123", "alice@example.test", "default"); err != nil {
		t.Fatal(err)
	}
	_, token, err := uc.Login(context.Background(), "alice", "password123", "")
	if err != nil {
		t.Fatal(err)
	}
	registry := oauth.NewProviderRegistry()
	registry.Register(&fakeOAuthProvider{name: "github", providerID: "gh-1"})
	srv := NewHTTPServer(":0", uc, registry)
	req := httptest.NewRequest(http.MethodGet, "/api/user/self", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unavailable OAuth state must not appear unbound: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRequestRemoteIPOnlyTrustsConfiguredProxies(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.9:1234"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	t.Setenv("IDENTITY_TRUSTED_PROXY_CIDRS", "10.0.0.0/8")
	if got := requestRemoteIP(req); got != "203.0.113.9" {
		t.Fatalf("untrusted requestRemoteIP() = %q, want direct peer", got)
	}

	req.RemoteAddr = "10.0.0.5:1234"
	req.Header.Set("X-Forwarded-For", "198.51.100.7")
	if got := requestRemoteIP(req); got != "198.51.100.7" {
		t.Fatalf("trusted requestRemoteIP() = %q, want forwarded client", got)
	}
}

func TestIdentityHTTPAffCodeRequiresAuth(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/user/aff", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestIdentityHTTPAffCodeReturnsUserCode(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	if _, err := uc.Register(context.Background(), "alice", "password123", "alice@example.com", "default"); err != nil {
		t.Fatal(err)
	}
	_, authToken, err := uc.Login(context.Background(), "alice", "password123", "")
	if err != nil {
		t.Fatal(err)
	}
	srv := NewHTTPServer(":0", uc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/user/aff", nil)
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"success":true`) || extractJSONField(rec.Body.String(), "data") == "" {
		t.Fatalf("aff response mismatch: %s", rec.Body.String())
	}
}

func TestIdentityHTTPAffTransferReturnsDisabledCompatibilityResponse(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/user/aff_transfer", strings.NewReader(`{"quota":1000000}`))
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"success":false`) || !strings.Contains(rec.Body.String(), "aff transfer is not supported") {
		t.Fatalf("aff transfer response mismatch: %s", rec.Body.String())
	}
}

func TestIdentityHTTPRegisterAcceptsAffCode(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	inviter, err := uc.Register(context.Background(), "alice", "password123", "alice@example.com", "default")
	if err != nil {
		t.Fatal(err)
	}
	srv := newHTTPServerWithVerifiedEmail(":0", uc)

	registerReq := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"bob","password":"password123","email":"bob@example.com","verification_code":"verified","aff_code":"`+inviter.AffCode+`"}`))
	registerRec := httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)

	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	if !strings.Contains(registerRec.Body.String(), `"success":true`) {
		t.Fatalf("register failed: %s", registerRec.Body.String())
	}
	bob, err := repo.FindUserByUsername(context.Background(), "bob")
	if err != nil {
		t.Fatal(err)
	}
	if bob.InviterID != inviter.ID {
		t.Fatalf("inviter id = %d, want %d", bob.InviterID, inviter.ID)
	}
}

func TestIdentityHTTPRegisterWithAffCodeCreditsInvitationBonusViaBilling(t *testing.T) {
	t.Setenv("INVITEE_BONUS_AMOUNT", "25")
	t.Setenv("INVITER_BONUS_AMOUNT", "50")
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	inviter, err := uc.Register(context.Background(), "alice", "password123", "alice@example.com", "default")
	if err != nil {
		t.Fatal(err)
	}
	billingClient := &identityHTTPBillingClient{}
	srv := newHTTPServerWithVerifiedEmail(":0", uc, billingClient)

	registerReq := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"bob","password":"password123","email":"bob@example.com","verification_code":"verified","aff_code":"`+inviter.AffCode+`"}`))
	registerRec := httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)

	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	bob, err := repo.FindUserByUsername(context.Background(), "bob")
	if err != nil {
		t.Fatal(err)
	}
	if len(billingClient.topUpCalls) != 2 {
		t.Fatalf("topup calls = %d, want 2: %#v", len(billingClient.topUpCalls), billingClient.topUpCalls)
	}
	invitee := billingClient.topUpCalls[0]
	if invitee.UserID != strconv.FormatInt(bob.ID, 10) || invitee.Amount != 25 || invitee.OperatorID != "system_invitation" || invitee.Remark != "invitation invitee bonus" {
		t.Fatalf("invitee credit = %#v", invitee)
	}
	inviterCall := billingClient.topUpCalls[1]
	wantRemark := "invitation inviter bonus, invitee=" + strconv.FormatInt(bob.ID, 10)
	if inviterCall.UserID != strconv.FormatInt(inviter.ID, 10) || inviterCall.Amount != 50 || inviterCall.OperatorID != "system_invitation" || inviterCall.Remark != wantRemark {
		t.Fatalf("inviter credit = %#v", inviterCall)
	}
}

func TestUnverifiedRegistrationDoesNotPayInvitationRewards(t *testing.T) {
	t.Setenv("INVITEE_BONUS_AMOUNT", "25")
	t.Setenv("INVITER_BONUS_AMOUNT", "50")
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	inviter, err := uc.Register(context.Background(), "alice", "password123", "alice@example.com", "default")
	if err != nil {
		t.Fatal(err)
	}
	billingClient := &identityHTTPBillingClient{}
	srv := NewHTTPServer(":0", uc, nil, billingClient)
	r := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"bob","password":"password123","email":"bob@example.com","aff_code":"`+inviter.AffCode+`"}`))
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"success":true`) {
		t.Fatalf("register: %d %s", w.Code, w.Body.String())
	}
	if len(billingClient.topUpCalls) != 0 {
		t.Fatalf("unverified invitation paid: %+v", billingClient.topUpCalls)
	}
}

func TestIdentityHTTPRegisterCreditsNewUserRewardFromSystemOption(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	repo.SeedSystemOptionForTest("AmountForNewUser", "50000")
	uc := biz.NewIdentityUsecase(repo, nil)
	billingClient := &identityHTTPBillingClient{}
	srv := NewHTTPServer(":0", uc, nil, billingClient)

	registerReq := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"carol","password":"password123","email":"carol@example.com"}`))
	registerRec := httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)

	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	if !strings.Contains(registerRec.Body.String(), `"success":true`) {
		t.Fatalf("register failed: %s", registerRec.Body.String())
	}
	carol, err := repo.FindUserByUsername(context.Background(), "carol")
	if err != nil {
		t.Fatal(err)
	}
	if len(billingClient.topUpCalls) != 1 {
		t.Fatalf("topup calls = %d, want 1: %#v", len(billingClient.topUpCalls), billingClient.topUpCalls)
	}
	call := billingClient.topUpCalls[0]
	if call.UserID != strconv.FormatInt(carol.ID, 10) || call.Amount != 50000 || call.OperatorID != "system_register" {
		t.Fatalf("new user credit = %#v", call)
	}
}

func TestIdentityHTTPRegisterWithAffCodeCreditsAllRewardsFromSystemOptions(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	repo.SeedSystemOptionForTest("AmountForNewUser", "50000")
	repo.SeedSystemOptionForTest("AmountForInviter", "30000")
	repo.SeedSystemOptionForTest("AmountForInvitee", "10000")
	// Env fallbacks must be ignored once the options are configured.
	t.Setenv("INVITEE_BONUS_AMOUNT", "25")
	t.Setenv("INVITER_BONUS_AMOUNT", "50")
	uc := biz.NewIdentityUsecase(repo, nil)
	inviter, err := uc.Register(context.Background(), "alice", "password123", "alice@example.com", "default")
	if err != nil {
		t.Fatal(err)
	}
	billingClient := &identityHTTPBillingClient{}
	srv := newHTTPServerWithVerifiedEmail(":0", uc, billingClient)

	registerReq := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"bob","password":"password123","email":"bob@example.com","verification_code":"verified","aff_code":"`+inviter.AffCode+`"}`))
	registerRec := httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)

	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	bob, err := repo.FindUserByUsername(context.Background(), "bob")
	if err != nil {
		t.Fatal(err)
	}
	if len(billingClient.topUpCalls) != 3 {
		t.Fatalf("topup calls = %d, want 3: %#v", len(billingClient.topUpCalls), billingClient.topUpCalls)
	}
	newUser := billingClient.topUpCalls[0]
	if newUser.UserID != strconv.FormatInt(bob.ID, 10) || newUser.Amount != 50000 || newUser.OperatorID != "system_register" {
		t.Fatalf("new user credit = %#v", newUser)
	}
	invitee := billingClient.topUpCalls[1]
	if invitee.UserID != strconv.FormatInt(bob.ID, 10) || invitee.Amount != 10000 || invitee.OperatorID != "system_invitation" {
		t.Fatalf("invitee credit = %#v", invitee)
	}
	inviterCall := billingClient.topUpCalls[2]
	if inviterCall.UserID != strconv.FormatInt(inviter.ID, 10) || inviterCall.Amount != 30000 || inviterCall.OperatorID != "system_invitation" {
		t.Fatalf("inviter credit = %#v", inviterCall)
	}
}

func TestIdentityHTTPRegisterOptionZeroDisablesEnvFallback(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	repo.SeedSystemOptionForTest("AmountForInvitee", "0")
	repo.SeedSystemOptionForTest("AmountForInviter", "0")
	t.Setenv("INVITEE_BONUS_AMOUNT", "25")
	t.Setenv("INVITER_BONUS_AMOUNT", "50")
	uc := biz.NewIdentityUsecase(repo, nil)
	inviter, err := uc.Register(context.Background(), "alice", "password123", "alice@example.com", "default")
	if err != nil {
		t.Fatal(err)
	}
	billingClient := &identityHTTPBillingClient{}
	srv := newHTTPServerWithVerifiedEmail(":0", uc, billingClient)

	registerReq := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"bob","password":"password123","email":"bob@example.com","verification_code":"verified","aff_code":"`+inviter.AffCode+`"}`))
	registerRec := httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)

	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	if len(billingClient.topUpCalls) != 0 {
		t.Fatalf("expected no topup calls when options are explicitly 0, got %#v", billingClient.topUpCalls)
	}
}

func TestIdentityHTTPRegisterWithAffCodeCreditsLegacyInvitationBonusEnv(t *testing.T) {
	t.Setenv("INVITEE_BONUS_QUOTA", "25")
	t.Setenv("INVITER_BONUS_QUOTA", "50")
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	inviter, err := uc.Register(context.Background(), "alice", "password123", "alice@example.com", "default")
	if err != nil {
		t.Fatal(err)
	}
	billingClient := &identityHTTPBillingClient{}
	srv := newHTTPServerWithVerifiedEmail(":0", uc, billingClient)

	registerReq := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"bob","password":"password123","email":"bob@example.com","verification_code":"verified","aff_code":"`+inviter.AffCode+`"}`))
	registerRec := httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)

	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	if len(billingClient.topUpCalls) != 2 {
		t.Fatalf("topup calls = %d, want 2: %#v", len(billingClient.topUpCalls), billingClient.topUpCalls)
	}
	if billingClient.topUpCalls[0].Amount != 25 || billingClient.topUpCalls[1].Amount != 50 {
		t.Fatalf("legacy invitation credits = %#v", billingClient.topUpCalls)
	}
}

func TestIdentityHTTPRegisterWithAffCodeSkipsCreditWhenBonusesZero(t *testing.T) {
	t.Setenv("INVITEE_BONUS_AMOUNT", "")
	t.Setenv("INVITER_BONUS_AMOUNT", "0")
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	inviter, err := uc.Register(context.Background(), "alice", "password123", "alice@example.com", "default")
	if err != nil {
		t.Fatal(err)
	}
	billingClient := &identityHTTPBillingClient{}
	srv := newHTTPServerWithVerifiedEmail(":0", uc, billingClient)

	registerReq := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"bob","password":"password123","email":"bob@example.com","verification_code":"verified","aff_code":"`+inviter.AffCode+`"}`))
	registerRec := httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)

	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	if len(billingClient.topUpCalls) != 0 {
		t.Fatalf("expected no topup calls, got %#v", billingClient.topUpCalls)
	}
}

func TestIdentityHTTPRegisterWithoutAffCodeSkipsBillingCredit(t *testing.T) {
	t.Setenv("INVITEE_BONUS_AMOUNT", "25")
	t.Setenv("INVITER_BONUS_AMOUNT", "50")
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	billingClient := &identityHTTPBillingClient{}
	srv := NewHTTPServer(":0", uc, nil, billingClient)

	registerReq := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"carol","password":"password123","email":"carol@example.com"}`))
	registerRec := httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)

	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	if len(billingClient.topUpCalls) != 0 {
		t.Fatalf("expected no topup calls without aff_code, got %#v", billingClient.topUpCalls)
	}
}

func TestIdentityHTTPRegisterRejectsInvalidAffCode(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, nil)

	registerReq := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"bob","password":"password123","email":"bob@example.com","aff_code":"NONE"}`))
	registerRec := httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)

	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	if !strings.Contains(registerRec.Body.String(), `"success":false`) {
		t.Fatalf("expected failed registration: %s", registerRec.Body.String())
	}
}

func TestIdentityHTTPRegisterCanBeDisabled(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServerWithRegistrationPolicy(":0", uc, nil, RegistrationPolicy{Enabled: false})

	registerReq := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"alice","password":"password123","email":"alice@example.com"}`))
	registerRec := httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)

	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	if !strings.Contains(registerRec.Body.String(), `"success":false`) || !strings.Contains(registerRec.Body.String(), "registration disabled") {
		t.Fatalf("registration disabled response mismatch: %s", registerRec.Body.String())
	}
}

func TestIdentityHTTPRegisterEnforcesEmailDomainWhitelist(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServerWithRegistrationPolicy(":0", uc, nil, RegistrationPolicy{
		Enabled:                       true,
		EmailDomainRestrictionEnabled: true,
		EmailDomainWhitelist:          []string{"example.com", "corp.test"},
	})

	registerReq := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"alice","password":"password123","email":"alice@blocked.test"}`))
	registerRec := httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)

	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	if !strings.Contains(registerRec.Body.String(), `"success":false`) || !strings.Contains(registerRec.Body.String(), "email domain is not allowed") {
		t.Fatalf("domain restriction response mismatch: %s", registerRec.Body.String())
	}

	registerReq = httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"bob","password":"password123","email":"bob@example.com"}`))
	registerRec = httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)

	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	if !strings.Contains(registerRec.Body.String(), `"success":true`) {
		t.Fatalf("allowed domain registration failed: %s", registerRec.Body.String())
	}
}

func TestIdentityHTTPRegisterEnforcesTurnstileWhenEnabled(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	verifier := &fakeTurnstileVerifier{acceptedToken: "pass"}
	srv := NewHTTPServerWithRegistrationPolicy(":0", uc, nil, RegistrationPolicy{
		Enabled:                true,
		TurnstileCheckEnabled:  true,
		TurnstileSecret:        "secret",
		TurnstileVerifyHandler: verifier,
	})

	registerReq := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"alice","password":"password123","email":"alice@example.com","turnstile_token":"bad"}`))
	registerReq.RemoteAddr = "203.0.113.10:1234"
	registerRec := httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)

	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	if !strings.Contains(registerRec.Body.String(), `"success":false`) || !strings.Contains(registerRec.Body.String(), "turnstile verification failed") {
		t.Fatalf("turnstile reject response mismatch: %s", registerRec.Body.String())
	}
	if verifier.remoteIP != "203.0.113.10" {
		t.Fatalf("turnstile remote ip = %q, want 203.0.113.10", verifier.remoteIP)
	}

	registerReq = httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(`{"username":"bob","password":"password123","email":"bob@example.com","turnstile_token":"pass"}`))
	registerRec = httptest.NewRecorder()
	srv.ServeHTTP(registerRec, registerReq)

	if registerRec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body=%s", registerRec.Code, registerRec.Body.String())
	}
	if !strings.Contains(registerRec.Body.String(), `"success":true`) {
		t.Fatalf("turnstile accepted registration failed: %s", registerRec.Body.String())
	}
}

func TestIdentityHTTPEmailBindRequiresAuth(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/oauth/email/bind?email=new@example.com&code=123456", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestIdentityHTTPEmailBindRejectsInvalidCode(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/oauth/email/bind?email=new@example.com&code=bad", nil)
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"success":false`) {
		t.Fatalf("bind response mismatch: %s", rec.Body.String())
	}
}

func TestIdentityHTTPEmailBindUpdatesEmail(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	user, authToken := registerAndLoginForHTTPTest(t, uc)
	deliverer := newCapturingCodeDeliverer()
	srv := newHTTPServerWithDeliverer(":0", uc, deliverer)

	verifyReq := httptest.NewRequest(http.MethodGet, "/api/verification?email=new@example.com", nil)
	verifyRec := httptest.NewRecorder()
	srv.ServeHTTP(verifyRec, verifyReq)
	if verifyRec.Code != http.StatusOK {
		t.Fatalf("verification status = %d, body=%s", verifyRec.Code, verifyRec.Body.String())
	}
	// C2 fix: the code must NOT be in the response; it is delivered out-of-band.
	if extractJSONField(verifyRec.Body.String(), "verification_code") != "" {
		t.Fatalf("verification code must not be echoed in response: %s", verifyRec.Body.String())
	}
	code := deliverer.verificationCodes["new@example.com"]
	if code == "" {
		t.Fatalf("verification code not delivered: %s", verifyRec.Body.String())
	}

	bindReq := httptest.NewRequest(http.MethodGet, "/api/oauth/email/bind?email=new@example.com&code="+code, nil)
	bindReq.Header.Set("Authorization", "Bearer "+authToken)
	bindRec := httptest.NewRecorder()
	srv.ServeHTTP(bindRec, bindReq)
	if bindRec.Code != http.StatusOK {
		t.Fatalf("bind status = %d, body=%s", bindRec.Code, bindRec.Body.String())
	}
	if !strings.Contains(bindRec.Body.String(), `"success":true`) {
		t.Fatalf("bind response mismatch: %s", bindRec.Body.String())
	}

	selfReq := httptest.NewRequest(http.MethodGet, "/api/user/self", nil)
	selfReq.Header.Set("Authorization", "Bearer "+authToken)
	selfRec := httptest.NewRecorder()
	srv.ServeHTTP(selfRec, selfReq)
	if selfRec.Code != http.StatusUnauthorized {
		t.Fatalf("old session status = %d, want 401 after changing recovery email", selfRec.Code)
	}
	_, authToken, err := uc.Login(context.Background(), user.Username, "password123", "127.0.0.1")
	if err != nil {
		t.Fatalf("login after email change: %v", err)
	}
	selfReq = httptest.NewRequest(http.MethodGet, "/api/user/self", nil)
	selfReq.Header.Set("Authorization", "Bearer "+authToken)
	selfRec = httptest.NewRecorder()
	srv.ServeHTTP(selfRec, selfReq)
	if selfRec.Code != http.StatusOK {
		t.Fatalf("self status = %d, body=%s", selfRec.Code, selfRec.Body.String())
	}
	if !strings.Contains(selfRec.Body.String(), `"email":"new@example.com"`) {
		t.Fatalf("self response missing new email: %s", selfRec.Body.String())
	}
}

func TestIdentityHTTPSelfUpdateRequiresAuth(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, nil)

	req := httptest.NewRequest(http.MethodPut, "/api/user/self", strings.NewReader(`{"username":"alice2"}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestIdentityHTTPSelfUpdateChangesCurrentUser(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil)

	// M7: changing username+password now requires current_password.
	updateReq := httptest.NewRequest(http.MethodPut, "/api/user/self", strings.NewReader(`{"username":"alice2","display_name":"Alice Two","password":"newpass123","current_password":"password123"}`))
	updateReq.Header.Set("Authorization", "Bearer "+authToken)
	updateRec := httptest.NewRecorder()
	srv.ServeHTTP(updateRec, updateReq)

	if updateRec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body=%s", updateRec.Code, updateRec.Body.String())
	}
	if !strings.Contains(updateRec.Body.String(), `"success":true`) {
		t.Fatalf("update response mismatch: %s", updateRec.Body.String())
	}

	// Without current_password the sensitive change must be rejected.
	noCurReq := httptest.NewRequest(http.MethodPut, "/api/user/self", strings.NewReader(`{"username":"alice3","current_password":""}`))
	noCurReq.Header.Set("Authorization", "Bearer "+authToken)
	noCurRec := httptest.NewRecorder()
	srv.ServeHTTP(noCurRec, noCurReq)
	if !strings.Contains(noCurRec.Body.String(), `"success":false`) {
		t.Fatalf("update without current_password should fail: %s", noCurRec.Body.String())
	}

	_, newToken, err := uc.Login(context.Background(), "alice2", "newpass123", "")
	if err != nil {
		t.Fatalf("login with updated credentials failed: %v", err)
	}
	selfReq := httptest.NewRequest(http.MethodGet, "/api/user/self", nil)
	selfReq.Header.Set("Authorization", "Bearer "+newToken)
	selfRec := httptest.NewRecorder()
	srv.ServeHTTP(selfRec, selfReq)

	if selfRec.Code != http.StatusOK {
		t.Fatalf("self status = %d, body=%s", selfRec.Code, selfRec.Body.String())
	}
	if !strings.Contains(selfRec.Body.String(), `"username":"alice2"`) || !strings.Contains(selfRec.Body.String(), `"display_name":"Alice Two"`) {
		t.Fatalf("self response mismatch: %s", selfRec.Body.String())
	}
}

func TestIdentityHTTPSelfDeleteRequiresAuth(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, nil)

	req := httptest.NewRequest(http.MethodDelete, "/api/user/self", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestIdentityHTTPSelfDeleteRemovesCurrentUser(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil)

	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/user/self", nil)
	deleteReq.Header.Set("Authorization", "Bearer "+authToken)
	deleteRec := httptest.NewRecorder()
	srv.ServeHTTP(deleteRec, deleteReq)

	if deleteRec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body=%s", deleteRec.Code, deleteRec.Body.String())
	}
	if !strings.Contains(deleteRec.Body.String(), `"success":true`) {
		t.Fatalf("delete response mismatch: %s", deleteRec.Body.String())
	}

	selfReq := httptest.NewRequest(http.MethodGet, "/api/user/self", nil)
	selfReq.Header.Set("Authorization", "Bearer "+authToken)
	selfRec := httptest.NewRecorder()
	srv.ServeHTTP(selfRec, selfReq)

	if selfRec.Code != http.StatusUnauthorized {
		t.Fatalf("self status after delete = %d, want 401, body=%s", selfRec.Code, selfRec.Body.String())
	}
}

func TestIdentityHTTPDashboardRequiresAuth(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, nil, &identityHTTPBillingClient{})

	req := httptest.NewRequest(http.MethodGet, "/api/user/dashboard", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestIdentityHTTPDashboardRequiresBillingClient(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/user/dashboard", nil)
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"success":false`) {
		t.Fatalf("dashboard response mismatch: %s", rec.Body.String())
	}
}

func TestIdentityHTTPUserLogsUsesAuthenticatedUser(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	user, authToken := registerAndLoginForHTTPTest(t, uc)
	billingClient := &identityHTTPBillingClient{}
	srv := NewHTTPServer(":0", uc, nil, billingClient)

	req := httptest.NewRequest(http.MethodGet, "/api/user/logs?page=1&page_size=20&type=consume&user_id=999", nil)
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	if billingClient.lastLedgerRequest == nil {
		t.Fatal("expected billing ListLedger to be called")
	}
	if billingClient.lastLedgerRequest.GetUserId() != strconv.FormatInt(user.ID, 10) {
		t.Fatalf("ledger user_id = %q, want authenticated user %d", billingClient.lastLedgerRequest.GetUserId(), user.ID)
	}
	if billingClient.lastLedgerRequest.GetType() != "consume" {
		t.Fatalf("ledger type = %q, want consume", billingClient.lastLedgerRequest.GetType())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"success":true`) || !strings.Contains(body, `"type":"consume"`) {
		t.Fatalf("logs response mismatch: %s", body)
	}
	for _, want := range []string{`"model_name":"mimo-v2.5"`, `"prompt_tokens":10`, `"completion_tokens":15`, `"cache_read_tokens":4`, `"endpoint":"/v1/chat/completions"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("logs response missing %s: %s", want, body)
		}
	}
	if strings.Contains(body, `"type":"recharge"`) {
		t.Fatalf("logs response should apply type filter: %s", body)
	}
}

func TestIdentityHTTPDashboardReturnsAccountSnapshot(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil, &identityHTTPBillingClient{
		snapshot: &commonv1.AccountSnapshot{
			Balance:      1000,
			UsedAmount:   100,
			RequestCount: 10,
			Group:        "default",
			GroupRatio:   1,
			FrozenAmount: 0,
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/user/dashboard", nil)
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`"success":true`,
		`"balance":1000`,
		`"used_amount":100`,
		`"request_count":10`,
		`"group":"default"`,
		`"group_ratio":1`,
		`"frozen_amount":0`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("dashboard response missing %s: %s", want, body)
		}
	}
}

// TestIdentityHTTPDashboardTodayAmountUsesLedgerAmount verifies that the dashboard
// sums |ledger.amount| (actual cost) rather than ledger.quota (raw token count)
// for today_amount and the 7-day usage chart. This is a regression test for the bug
// where models with per-token pricing (ModelPrices) showed inflated "today consumption"
// because raw token counts were displayed as dollar amounts.
func TestIdentityHTTPDashboardTodayAmountUsesLedgerAmount(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)

	// Simulate mimo-v2.5-pro pricing: 1M input-only tokens at $0.435/1M tokens.
	// 1000000 * $0.435/1000000 = $0.435 -> 0.435 * 10000 = 4350 amount units.
	// The aggregate RPC returns |amount| (4350) directly, not raw token count (1000000).
	todayStr := time.Now().UTC().Format("2006-01-02")
	srv := NewHTTPServer(":0", uc, nil, &identityHTTPBillingClient{
		snapshot: &commonv1.AccountSnapshot{
			Balance:      100000,
			UsedAmount:   4350,
			RequestCount: 1,
			Group:        "default",
			GroupRatio:   1,
		},
		aggregateResponse: &billingv1.AggregateLedgerByDateResponse{
			Daily: []*billingv1.DailyUsage{
				{
					Date:             todayStr,
					Quota:            4350,
					PromptTokens:     1000000,
					CompletionTokens: 0,
					CacheReadTokens:  250000,
					Count:            1,
					ElapsedTime:      100,
				},
			},
			Models: []*billingv1.ModelUsage{
				{Model: "mimo-v2.5-pro", Tokens: 1000000},
			},
			TotalQuota:            4350,
			TotalPromptTokens:     1000000,
			TotalCompletionTokens: 0,
			TotalCount:            1,
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/user/dashboard", nil)
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Data struct {
			UsedAmount            int64 `json:"used_amount"`
			TodayAmount           int64 `json:"today_amount"`
			TodayPromptTokens     int64 `json:"today_prompt_tokens"`
			TodayCompletionTokens int64 `json:"today_completion_tokens"`
			TodayCacheReadTokens  int64 `json:"today_cache_read_tokens"`
			Usage                 []struct {
				Date             string `json:"date"`
				Amount           int64  `json:"amount"`
				PromptTokens     int64  `json:"prompt_tokens"`
				CompletionTokens int64  `json:"completion_tokens"`
				CacheReadTokens  int64  `json:"cache_read_tokens"`
			} `json:"usage"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v, body=%s", err, rec.Body.String())
	}
	d := resp.Data

	// today_amount must be |amount| (4350), NOT quota (1000000)
	if d.TodayAmount != 4350 {
		t.Errorf("today_amount = %d, want 4350 (|amount|)", d.TodayAmount)
	}
	// used_amount from account snapshot should match
	if d.UsedAmount != 4350 {
		t.Errorf("used_amount = %d, want 4350", d.UsedAmount)
	}
	// Token counts should still reflect raw values
	if d.TodayPromptTokens != 1000000 {
		t.Errorf("today_prompt_tokens = %d, want 1000000", d.TodayPromptTokens)
	}
	if d.TodayCompletionTokens != 0 {
		t.Errorf("today_completion_tokens = %d, want 0", d.TodayCompletionTokens)
	}
	if d.TodayCacheReadTokens != 250000 {
		t.Errorf("today_cache_read_tokens = %d, want 250000", d.TodayCacheReadTokens)
	}

	// Verify 7-day usage chart also uses |amount|, not quota
	for _, u := range d.Usage {
		if u.Date == todayStr {
			if u.Amount != 4350 {
				t.Errorf("usage[%s].amount = %d, want 4350 (|amount|), not 1000000 (raw tokens)", todayStr, u.Amount)
			}
			if u.PromptTokens != 1000000 {
				t.Errorf("usage[%s].prompt_tokens = %d, want 1000000", todayStr, u.PromptTokens)
			}
			if u.CacheReadTokens != 250000 {
				t.Errorf("usage[%s].cache_read_tokens = %d, want 250000", todayStr, u.CacheReadTokens)
			}
		}
	}
}

func TestIdentityHTTPUserReadOnlyCompatibilityAliases(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil, &identityHTTPBillingClient{
		snapshot: &commonv1.AccountSnapshot{
			Balance:      1000,
			UsedAmount:   100,
			RequestCount: 10,
			Group:        "default",
			GroupRatio:   1,
			FrozenAmount: 0,
		},
	})

	cases := []struct {
		path string
		want string
	}{
		{"/api/user/quota", `"balance":1000`},
		{"/api/user/models", `"data"`},
		{"/api/user/invitation", `"success":true`},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set("Authorization", "Bearer "+authToken)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200, body=%s", tc.path, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%s response missing %s: %s", tc.path, tc.want, rec.Body.String())
		}
	}
}

func TestIdentityHTTPAvailableModelsReturnsDefaultsWhenTokenIsUnrestricted(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/user/available_models", nil)
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Success bool     `json:"success"`
		Data    []string `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v, body=%s", err, rec.Body.String())
	}
	if !body.Success || !containsString(body.Data, "gpt-4o-mini") || !containsString(body.Data, "deepseek-chat") {
		t.Fatalf("available models response mismatch: %+v body=%s", body, rec.Body.String())
	}
}

func containsString(values []string, want string) bool {
	return slices.Contains(values, want)
}

func TestIdentityHTTPDashboardBillingUsageReturnsOpenAIShape(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil, &identityHTTPBillingClient{
		snapshot: &commonv1.AccountSnapshot{
			Balance:    1000,
			UsedAmount: 123,
		},
	})

	for _, path := range []string{"/dashboard/billing/usage", "/v1/dashboard/billing/usage"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+authToken)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200, body=%s", path, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		for _, want := range []string{
			`"object":"list"`,
			`"total_usage":12300`,
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s response missing %s: %s", path, want, body)
			}
		}
	}
}

func TestIdentityHTTPDashboardBillingSubscriptionReturnsOpenAIShape(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil, &identityHTTPBillingClient{
		snapshot: &commonv1.AccountSnapshot{
			Balance:    1000,
			UsedAmount: 123,
		},
	})

	for _, path := range []string{"/dashboard/billing/subscription", "/v1/dashboard/billing/subscription"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+authToken)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200, body=%s", path, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		for _, want := range []string{
			`"object":"billing_subscription"`,
			`"has_payment_method":false`,
			`"soft_limit_usd":1000`,
			`"hard_limit_usd":1000`,
			`"system_hard_limit_usd":1000`,
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s response missing %s: %s", path, want, body)
			}
		}
	}
}

func TestIdentityHTTPDashboardBillingSubscriptionRequiresAuth(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, nil, &identityHTTPBillingClient{})

	req := httptest.NewRequest(http.MethodGet, "/dashboard/billing/subscription", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"type":"one_api_error"`) {
		t.Fatalf("error response mismatch: %s", rec.Body.String())
	}
}

func TestIdentityHTTPTopUpRequiresAuth(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, nil, &identityHTTPBillingClient{})

	req := httptest.NewRequest(http.MethodPost, "/api/user/topup", strings.NewReader(`{"key":"CODE-1000"}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestIdentityHTTPTopUpRejectsEmptyKey(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil, &identityHTTPBillingClient{})

	req := httptest.NewRequest(http.MethodPost, "/api/user/topup", strings.NewReader(`{"key":""}`))
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"success":false`) {
		t.Fatalf("topup response mismatch: %s", rec.Body.String())
	}
}

func TestIdentityHTTPTopUpReturnsRedeemedAmount(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	billingClient := &identityHTTPBillingClient{
		redeemResponse: &billingv1.RedeemCodeResponse{Success: true, Amount: 1000, NewBalance: 2000},
	}
	srv := NewHTTPServer(":0", uc, nil, billingClient)

	req := httptest.NewRequest(http.MethodPost, "/api/user/topup", strings.NewReader(`{"key":"CODE-1000"}`))
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	if billingClient.redeemCode != "CODE-1000" {
		t.Fatalf("redeem code = %q, want CODE-1000", billingClient.redeemCode)
	}
	if !strings.Contains(rec.Body.String(), `"success":true`) || !strings.Contains(rec.Body.String(), `"data":1000`) {
		t.Fatalf("topup response mismatch: %s", rec.Body.String())
	}
}

func TestIdentityHTTPTopUpReturnsBillingFailure(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil, &identityHTTPBillingClient{
		redeemResponse: &billingv1.RedeemCodeResponse{Success: false, ErrorMessage: "invalid code"},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/user/topup", strings.NewReader(`{"key":"BAD"}`))
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"success":false`) || !strings.Contains(rec.Body.String(), `"message":"invalid code"`) {
		t.Fatalf("topup response mismatch: %s", rec.Body.String())
	}
}

func TestIdentityHTTPOnlinePaymentCompatibilityRoutesAreDisabled(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	billingClient := &identityHTTPBillingClient{
		createOrderResponse: &billingv1.PaymentOrderResponse{
			Success: true,
			Order: &billingv1.PaymentOrder{
				TradeNo:   "PAY-TEST",
				PayUrl:    "mock://payment/PAY-TEST",
				AssetType: "balance",
			},
		},
	}
	srv := NewHTTPServer(":0", uc, nil, billingClient)

	for _, tc := range []struct {
		path string
		body string
	}{
		{"/api/user/amount", `{"amount":10,"payment_method":"alipay","quote_version":"` + rechargeQuoteVersion(1000, 1000000) + `"}`},
		{"/api/user/pay", `{"amount":10,"payment_method":"alipay","quote_version":"` + rechargeQuoteVersion(1000, 1000000) + `"}`},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+authToken)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200, body=%s", tc.path, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"success":true`) || !strings.Contains(rec.Body.String(), `"trade_no":"PAY-TEST"`) {
			t.Fatalf("%s response mismatch: %s", tc.path, rec.Body.String())
		}
	}
	if len(billingClient.createOrderCalls) != 2 {
		t.Fatalf("CreatePaymentOrder calls = %d, want 2", len(billingClient.createOrderCalls))
	}
	for _, call := range billingClient.createOrderCalls {
		if call.GetChannel() != "alipay" || call.GetAssetType() != "balance" || call.GetCurrency() != "CNY" {
			t.Fatalf("payment order request mismatch: %+v", call)
		}
		if call.GetMoneyCents() != 1000 {
			t.Fatalf("money cents = %d, want 1000", call.GetMoneyCents())
		}
		if call.GetAssetAmount() != 1000000 {
			t.Fatalf("asset amount = %d, want 1000000", call.GetAssetAmount())
		}
	}
}

func TestIdentityHTTPCreatePaymentOrderUsesRechargeMultiplier(t *testing.T) {
	for _, tc := range []struct {
		rate       string
		input      string
		moneyCents int64
		amount     int64
	}{
		{"3", "10", 1000, 300000},
		{"NaN", "10", 1000, 1000000},
		{"+Inf", "10", 1000, 1000000},
		{"1.00185", "1", 100, 10019},
	} {
		t.Run(tc.rate, func(t *testing.T) {
			t.Setenv("RECHARGE_AMOUNT_MULTIPLIER", tc.rate)
			repo := identitydata.NewMemoryRepositoryForTest()
			uc := biz.NewIdentityUsecase(repo, nil)
			_, authToken := registerAndLoginForHTTPTest(t, uc)
			billingClient := &identityHTTPBillingClient{}
			srv := NewHTTPServer(":0", uc, nil, billingClient)

			req := httptest.NewRequest(http.MethodPost, "/api/user/pay", strings.NewReader(`{"amount":`+tc.input+`,"payment_method":"alipay","quote_version":"`+rechargeQuoteVersion(tc.moneyCents, tc.amount)+`"}`))
			req.Header.Set("Authorization", "Bearer "+authToken)
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), `"success":true`) {
				t.Fatalf("payment response mismatch: %s", rec.Body.String())
			}
			if len(billingClient.createOrderCalls) != 1 {
				t.Fatalf("CreatePaymentOrder calls = %d, want 1", len(billingClient.createOrderCalls))
			}
			call := billingClient.createOrderCalls[0]
			if call.GetMoneyCents() != tc.moneyCents {
				t.Fatalf("money cents = %d, want %d", call.GetMoneyCents(), tc.moneyCents)
			}
			if call.GetAssetAmount() != tc.amount {
				t.Fatalf("asset amount = %d, want %d", call.GetAssetAmount(), tc.amount)
			}
		})
	}
}

func TestIdentityHTTPUserPaymentOrdersFiltersToAuthenticatedUser(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	user, authToken := registerAndLoginForHTTPTest(t, uc)
	billingClient := &identityHTTPBillingClient{}
	srv := NewHTTPServer(":0", uc, nil, billingClient)

	req := httptest.NewRequest(http.MethodGet, "/api/user/payment/orders?page=2&page_size=50&user_id=999&status=paid&channel=alipay&trade_no=PAY", nil)
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	got := billingClient.lastPaymentListReq
	if got == nil {
		t.Fatal("ListPaymentOrders was not called")
	}
	if got.GetUserId() != strconv.FormatInt(user.ID, 10) {
		t.Fatalf("user_id = %q, want authenticated user %d", got.GetUserId(), user.ID)
	}
	if got.GetPage() != 2 || got.GetPageSize() != 50 || got.GetStatus() != "paid" || got.GetChannel() != "alipay" || got.GetTradeNo() != "PAY" {
		t.Fatalf("ListPaymentOrders request mismatch: %+v", got)
	}
	if !strings.Contains(rec.Body.String(), `"trade_no":"PAY-USER"`) {
		t.Fatalf("response missing payment order: %s", rec.Body.String())
	}
}

func TestIdentityHTTPAdminSelfPaymentOrdersAreScoped(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	user, err := uc.Register(context.Background(), "admin", "password123", "admin@example.com", "default")
	if err != nil {
		t.Fatal(err)
	}
	user.Role = biz.RoleAdminUser
	if err := repo.UpdateUser(context.Background(), user); err != nil {
		t.Fatal(err)
	}
	_, authToken, err := uc.Login(context.Background(), user.Username, "password123", "")
	if err != nil {
		t.Fatal(err)
	}
	billingClient := &identityHTTPBillingClient{}
	srv := NewHTTPServer(":0", uc, nil, billingClient)

	req := httptest.NewRequest(http.MethodGet, "/api/user/payment/orders?page=1&page_size=20&user_id=999", nil)
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	got := billingClient.lastPaymentListReq
	if got == nil {
		t.Fatal("ListPaymentOrders was not called")
	}
	if got.GetUserId() != strconv.FormatInt(user.ID, 10) {
		t.Fatalf("user_id = %q, want authenticated admin's own ID", got.GetUserId())
	}
}

func TestIdentityHTTPUserPaymentOrderDetailRefreshesAndScopesOrder(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	user, authToken := registerAndLoginForHTTPTest(t, uc)
	billingClient := &identityHTTPBillingClient{
		paymentGetResponse: &billingv1.PaymentOrderResponse{
			Success: true,
			Order: &billingv1.PaymentOrder{
				UserId:           strconv.FormatInt(user.ID, 10),
				TradeNo:          "PAY-DETAIL",
				Channel:          "alipay",
				AssetAmount:      1000000,
				MoneyCents:       1000,
				Currency:         "CNY",
				Status:           "paid",
				AssetIssueStatus: "issued",
			},
		},
	}
	srv := NewHTTPServer(":0", uc, nil, billingClient)

	req := httptest.NewRequest(http.MethodGet, "/api/user/payment/orders/PAY-DETAIL", nil)
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	if billingClient.lastPaymentGetReq == nil || billingClient.lastPaymentGetReq.GetTradeNo() != "PAY-DETAIL" {
		t.Fatalf("GetPaymentOrderByTradeNo request mismatch: %+v", billingClient.lastPaymentGetReq)
	}
	if !strings.Contains(rec.Body.String(), `"trade_no":"PAY-DETAIL"`) || !strings.Contains(rec.Body.String(), `"status":"paid"`) {
		t.Fatalf("response mismatch: %s", rec.Body.String())
	}
}

func TestIdentityHTTPUserPaymentOrderDetailRejectsOtherUser(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	billingClient := &identityHTTPBillingClient{
		paymentGetResponse: &billingv1.PaymentOrderResponse{
			Success: true,
			Order: &billingv1.PaymentOrder{
				UserId:  "999",
				TradeNo: "PAY-OTHER",
			},
		},
	}
	srv := NewHTTPServer(":0", uc, nil, billingClient)

	req := httptest.NewRequest(http.MethodGet, "/api/user/payment/orders/PAY-OTHER", nil)
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403, body=%s", rec.Code, rec.Body.String())
	}
}

func TestIdentityHTTPTokenCRUD(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	user, err := uc.Register(httptest.NewRequest(http.MethodGet, "/", nil).Context(), "alice", "password123", "alice@example.com", "default")
	if err != nil {
		t.Fatal(err)
	}
	loginUser, authToken, err := uc.Login(httptest.NewRequest(http.MethodGet, "/", nil).Context(), user.Username, "password123", "")
	if err != nil || loginUser.ID != user.ID {
		t.Fatalf("login error = %v", err)
	}
	srv := NewHTTPServer(":0", uc, nil)

	createReq := httptest.NewRequest(http.MethodPost, "/api/token/", strings.NewReader(`{"name":"test-token","models":["gpt-4o-mini"]}`))
	createReq.Header.Set("Authorization", "Bearer "+authToken)
	createRec := httptest.NewRecorder()
	srv.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("create token status = %d, body=%s", createRec.Code, createRec.Body.String())
	}
	if !strings.Contains(createRec.Body.String(), `"key"`) {
		t.Fatalf("create token response missing key: %s", createRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/token/", nil)
	listReq.Header.Set("Authorization", "Bearer "+authToken)
	listRec := httptest.NewRecorder()
	srv.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list token status = %d, body=%s", listRec.Code, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), `"total":1`) {
		t.Fatalf("list token response mismatch: %s", listRec.Body.String())
	}
	if strings.Contains(listRec.Body.String(), authToken) {
		t.Fatalf("list token response exposed session token: %s", listRec.Body.String())
	}
}

func TestIdentityHTTPSessionTokenIsNotAPIToken(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil)

	listReq := httptest.NewRequest(http.MethodGet, "/api/token/", nil)
	listReq.Header.Set("Authorization", "Bearer "+authToken)
	listRec := httptest.NewRecorder()
	srv.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body=%s", listRec.Code, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), `"total":0`) {
		t.Fatalf("list should not include the session token as an API key: %s", listRec.Body.String())
	}

	if _, err := uc.GetAuthSnapshot(context.Background(), authToken, ""); err == nil {
		t.Fatal("session token should not be accepted as an API auth snapshot")
	}

	selfReq := httptest.NewRequest(http.MethodGet, "/api/user/self", nil)
	selfReq.Header.Set("Authorization", "Bearer "+authToken)
	selfRec := httptest.NewRecorder()
	srv.ServeHTTP(selfRec, selfReq)
	if selfRec.Code != http.StatusOK {
		t.Fatalf("session should remain valid after rejected delete, status = %d, body=%s", selfRec.Code, selfRec.Body.String())
	}
}

func TestIdentityHTTPTokenPathGetAndDelete(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil)

	createReq := httptest.NewRequest(http.MethodPost, "/api/token/", strings.NewReader(`{"name":"path-token","models":["gpt-4o-mini"]}`))
	createReq.Header.Set("Authorization", "Bearer "+authToken)
	createRec := httptest.NewRecorder()
	srv.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("create status = %d, body=%s", createRec.Code, createRec.Body.String())
	}
	tokenID := extractJSONNumberField(createRec.Body.String(), "id")
	if tokenID == "" {
		t.Fatalf("token id missing: %s", createRec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/token/"+tokenID, nil)
	getReq.Header.Set("Authorization", "Bearer "+authToken)
	getRec := httptest.NewRecorder()
	srv.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status = %d, body=%s", getRec.Code, getRec.Body.String())
	}
	if !strings.Contains(getRec.Body.String(), `"name":"path-token"`) {
		t.Fatalf("get response mismatch: %s", getRec.Body.String())
	}
	if !strings.Contains(getRec.Body.String(), `"masked_key":`) || strings.Contains(getRec.Body.String(), `"key":`) {
		t.Fatalf("get must not expose a token as a reusable key: %s", getRec.Body.String())
	}

	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/token/"+tokenID, nil)
	deleteReq.Header.Set("Authorization", "Bearer "+authToken)
	deleteRec := httptest.NewRecorder()
	srv.ServeHTTP(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body=%s", deleteRec.Code, deleteRec.Body.String())
	}
	if !strings.Contains(deleteRec.Body.String(), `"success":true`) {
		t.Fatalf("delete response mismatch: %s", deleteRec.Body.String())
	}
}

func TestIdentityHTTPTokenSearchRoute(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil)

	for _, name := range []string{"alpha-token", "beta-token"} {
		req := httptest.NewRequest(http.MethodPost, "/api/token/", strings.NewReader(`{"name":"`+name+`"}`))
		req.Header.Set("Authorization", "Bearer "+authToken)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("create %s status = %d, body=%s", name, rec.Code, rec.Body.String())
		}
	}

	searchReq := httptest.NewRequest(http.MethodGet, "/api/token/search?keyword=alpha", nil)
	searchReq.Header.Set("Authorization", "Bearer "+authToken)
	searchRec := httptest.NewRecorder()
	srv.ServeHTTP(searchRec, searchReq)
	if searchRec.Code != http.StatusOK {
		t.Fatalf("search status = %d, body=%s", searchRec.Code, searchRec.Body.String())
	}
	body := searchRec.Body.String()
	if !strings.Contains(body, `"name":"alpha-token"`) || strings.Contains(body, `"name":"beta-token"`) {
		t.Fatalf("search response mismatch: %s", body)
	}
}

func TestIdentityHTTPTokenUpdateAcceptsBodyID(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil)

	createReq := httptest.NewRequest(http.MethodPost, "/api/token/", strings.NewReader(`{"name":"old-name"}`))
	createReq.Header.Set("Authorization", "Bearer "+authToken)
	createRec := httptest.NewRecorder()
	srv.ServeHTTP(createRec, createReq)
	tokenID := extractJSONNumberField(createRec.Body.String(), "id")
	if tokenID == "" {
		t.Fatalf("token id missing: %s", createRec.Body.String())
	}

	updateReq := httptest.NewRequest(http.MethodPut, "/api/token/", strings.NewReader(`{"id":`+tokenID+`,"name":"new-name","models":["gpt-4o-mini"],"status":1}`))
	updateReq.Header.Set("Authorization", "Bearer "+authToken)
	updateRec := httptest.NewRecorder()
	srv.ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body=%s", updateRec.Code, updateRec.Body.String())
	}
	if !strings.Contains(updateRec.Body.String(), `"success":true`) || !strings.Contains(updateRec.Body.String(), `"name":"new-name"`) {
		t.Fatalf("update response mismatch: %s", updateRec.Body.String())
	}
	if !strings.Contains(updateRec.Body.String(), `"masked_key":`) || strings.Contains(updateRec.Body.String(), `"key":`) {
		t.Fatalf("update must not expose a token as a reusable key: %s", updateRec.Body.String())
	}
}

func TestIdentityHTTPTokenOneAPIFields(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil)

	createReq := httptest.NewRequest(http.MethodPost, "/api/token/", strings.NewReader(`{
		"name":"field-token",
		"models":["gpt-4o-mini"],
		"remain_quota":500,
		"unlimited_quota":true,
		"subnet":"192.168.0.0/16"
	}`))
	createReq.Header.Set("Authorization", "Bearer "+authToken)
	createRec := httptest.NewRecorder()
	srv.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("create status = %d, body=%s", createRec.Code, createRec.Body.String())
	}
	body := createRec.Body.String()
	for _, want := range []string{
		`"created_time":`,
		`"accessed_time":`,
		`"used_quota":0`,
		`"unlimited_quota":true`,
		`"subnet":"192.168.0.0/16"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("create response missing %s: %s", want, body)
		}
	}

	tokenID := extractJSONNumberField(body, "id")
	updateReq := httptest.NewRequest(http.MethodPut, "/api/token/", strings.NewReader(`{
		"id":`+tokenID+`,
		"name":"field-token-updated",
		"status":1,
		"remain_quota":250,
		"unlimited_quota":false,
		"subnet":"10.0.0.0/8"
	}`))
	updateReq.Header.Set("Authorization", "Bearer "+authToken)
	updateRec := httptest.NewRecorder()
	srv.ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body=%s", updateRec.Code, updateRec.Body.String())
	}
	updateBody := updateRec.Body.String()
	// H2: unlimited_quota:false is now respected on update instead of being
	// silently forced to true.
	for _, want := range []string{
		`"remain_quota":250`,
		`"unlimited_quota":false`,
		`"subnet":"10.0.0.0/8"`,
	} {
		if !strings.Contains(updateBody, want) {
			t.Fatalf("update response missing %s: %s", want, updateBody)
		}
	}
}

func TestIdentityHTTPPasswordReset(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	if _, err := uc.Register(context.Background(), "alice", "password123", "alice@example.com", "default"); err != nil {
		t.Fatal(err)
	}
	deliverer := newCapturingCodeDeliverer()
	srv := newHTTPServerWithDeliverer(":0", uc, deliverer)

	resetReq := httptest.NewRequest(http.MethodGet, "/api/reset_password?email=alice@example.com", nil)
	resetRec := httptest.NewRecorder()
	srv.ServeHTTP(resetRec, resetReq)
	if resetRec.Code != http.StatusOK {
		t.Fatalf("reset request status = %d, body=%s", resetRec.Code, resetRec.Body.String())
	}
	// C1 fix: the reset token must NOT be in the response.
	if extractJSONField(resetRec.Body.String(), "token") != "" {
		t.Fatalf("reset token must not be echoed in response: %s", resetRec.Body.String())
	}
	resetToken := waitForResetToken(t, deliverer, "alice@example.com")
	if resetToken == "" {
		t.Fatalf("reset token not delivered: %s", resetRec.Body.String())
	}

	confirmReq := httptest.NewRequest(http.MethodPost, "/api/user/reset", strings.NewReader(`{"email":"alice@example.com","token":"`+resetToken+`","password":"newpass123"}`))
	confirmRec := httptest.NewRecorder()
	srv.ServeHTTP(confirmRec, confirmReq)
	if confirmRec.Code != http.StatusOK {
		t.Fatalf("confirm status = %d, body=%s", confirmRec.Code, confirmRec.Body.String())
	}
	if !strings.Contains(confirmRec.Body.String(), `"success":true`) {
		t.Fatalf("password reset failed: %s", confirmRec.Body.String())
	}

	if _, _, err := uc.Login(context.Background(), "alice", "newpass123", ""); err != nil {
		t.Fatalf("login with reset password failed: %v", err)
	}

	// Reuse of a one-time token must fail.
	reuseRec := httptest.NewRecorder()
	srv.ServeHTTP(reuseRec, httptest.NewRequest(http.MethodPost, "/api/user/reset", strings.NewReader(`{"email":"alice@example.com","token":"`+resetToken+`","password":"anotherpass123"}`)))
	if !strings.Contains(reuseRec.Body.String(), `"success":false`) {
		t.Fatalf("one-time reset token must not be reusable: %s", reuseRec.Body.String())
	}
}

func TestIdentityHTTPOAuthLegacyAliasRedirects(t *testing.T) {
	registry := oauth.NewProviderRegistry()
	registry.Register(oauth.NewGitHubProvider(oauth.Config{
		ClientID:    "client-id",
		RedirectURL: "http://localhost/callback",
	}))
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, registry)

	req := httptest.NewRequest(http.MethodGet, "/api/oauth/github", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302, body=%s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); !strings.Contains(location, "github.com/login/oauth/authorize") {
		t.Fatalf("unexpected redirect location: %s", location)
	}
}

func TestIdentityHTTPOAuthAuthorizeRejectsUnsafeRedirectURL(t *testing.T) {
	registry := oauth.NewProviderRegistry()
	registry.Register(&fakeOAuthProvider{name: "unsafe", authURL: "javascript:alert(1)"})
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/oauth/unsafe/authorize", nil)
	rec := httptest.NewRecorder()
	handleOAuth(rec, req, registry, uc, nil)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500, body=%s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "" {
		t.Fatalf("unsafe redirect location was set: %s", location)
	}
	if cookies := rec.Result().Cookies(); len(cookies) != 0 {
		t.Fatalf("oauth state cookie should not be set on unsafe redirect: %+v", cookies)
	}
}

func TestSafeOAuthAuthorizeURL(t *testing.T) {
	for _, rawURL := range []string{"https://oauth.example.com/authorize", "http://localhost/oauth"} {
		if !isSafeOAuthAuthorizeURL(rawURL) {
			t.Fatalf("isSafeOAuthAuthorizeURL(%q) = false", rawURL)
		}
	}
	for _, rawURL := range []string{"javascript:alert(1)", "/relative/path", "https://user:pass@oauth.example.com/authorize"} {
		if isSafeOAuthAuthorizeURL(rawURL) {
			t.Fatalf("isSafeOAuthAuthorizeURL(%q) = true", rawURL)
		}
	}
}

func TestIdentityHTTPOAuthStateReturnsStateAndCookie(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/oauth/state", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"success":true`) || !strings.Contains(rec.Body.String(), `"state"`) {
		t.Fatalf("state response mismatch: %s", rec.Body.String())
	}
	if cookie := rec.Result().Cookies(); len(cookie) == 0 || cookie[0].Name != "oauth_state" {
		t.Fatalf("oauth state cookie was not set: %+v", cookie)
	}
}

func TestIdentityHTTPOneAPIOAuthAliasesAreStableWhenProviderDisabled(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, nil)

	for _, path := range []string{"/api/oauth/oidc", "/api/oauth/lark", "/api/oauth/lark/bind", "/api/oauth/wechat", "/api/oauth/wechat/bind", "/api/oauth/telegram/login", "/api/oauth/telegram/bind"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200, body=%s", path, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"success":false`) || !strings.Contains(rec.Body.String(), "disabled") {
			t.Fatalf("%s disabled response mismatch: %s", path, rec.Body.String())
		}
	}
}

func TestIdentityHTTPOneAPIOIDCAliasRedirectsWhenProviderEnabled(t *testing.T) {
	registry := oauth.NewProviderRegistry()
	registry.Register(oauth.NewOIDCProvider(oauth.OIDCConfig{
		ClientID:     "client-id",
		RedirectURL:  "http://localhost/v1/oauth/oidc/callback",
		AuthorizeURL: "https://idp.example.com/oauth2/authorize",
		TokenURL:     "https://idp.example.com/oauth2/token",
		UserInfoURL:  "https://idp.example.com/oauth2/userinfo",
	}))
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, registry)

	req := httptest.NewRequest(http.MethodGet, "/api/oauth/oidc", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302, body=%s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); !strings.Contains(location, "idp.example.com/oauth2/authorize") {
		t.Fatalf("unexpected redirect location: %s", location)
	}
}

func TestIdentityHTTPOAuthBindRequiresAuthenticatedUser(t *testing.T) {
	registry := oauth.NewProviderRegistry()
	registry.Register(&fakeOAuthProvider{name: "wechat", providerID: "openid-1"})
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	srv := NewHTTPServer(":0", uc, registry)

	req := httptest.NewRequest(http.MethodGet, "/api/oauth/wechat/bind?code=oauth-code", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body=%s", rec.Code, rec.Body.String())
	}
}

func TestIdentityHTTPOAuthBindBrowserRedirectFlow(t *testing.T) {
	registry := oauth.NewProviderRegistry()
	registry.Register(&fakeOAuthProvider{name: "wechat", providerID: "openid-1"})
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, registry)

	startReq := httptest.NewRequest(http.MethodGet, "/api/oauth/wechat/bind", nil)
	startReq.Header.Set("Authorization", "Bearer "+authToken)
	startRec := httptest.NewRecorder()
	srv.ServeHTTP(startRec, startReq)

	if startRec.Code != http.StatusOK {
		t.Fatalf("start status = %d, want 200, body=%s", startRec.Code, startRec.Body.String())
	}
	authURL := extractJSONField(startRec.Body.String(), "auth_url")
	if !strings.Contains(authURL, "https://oauth.example.com/authorize?") {
		t.Fatalf("auth_url missing or invalid: %s", startRec.Body.String())
	}
	cookies := startRec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != "oauth_state" || cookies[0].Value == "" {
		t.Fatalf("oauth state cookie was not set: %+v", cookies)
	}
	state := cookies[0].Value

	callbackReq := httptest.NewRequest(http.MethodGet, "/v1/oauth/wechat/callback?code=oauth-code&state="+state, nil)
	callbackReq.AddCookie(cookies[0])
	callbackRec := httptest.NewRecorder()
	srv.ServeHTTP(callbackRec, callbackReq)

	if callbackRec.Code != http.StatusFound {
		t.Fatalf("callback status = %d, want 302, body=%s", callbackRec.Code, callbackRec.Body.String())
	}
	if location := callbackRec.Header().Get("Location"); location != "/profile?oauth_bind=success&provider=wechat" {
		t.Fatalf("unexpected redirect location: %s", location)
	}
	if _, err := repo.FindOAuthIdentity(context.Background(), "wechat", "openid-1"); err != nil {
		t.Fatalf("bound identity was not persisted: %v", err)
	}
}

func TestIdentityHTTPOAuthBindUpdatesCurrentUser(t *testing.T) {
	for _, tt := range []struct {
		provider   string
		providerID string
		path       string
	}{
		{provider: "github", providerID: "gh-1", path: "/api/oauth/github/bind?code=oauth-code"},
		{provider: "oidc", providerID: "sub-1", path: "/api/oauth/oidc/bind?code=oauth-code"},
		{provider: "lark", providerID: "open-1", path: "/api/oauth/lark/bind?code=oauth-code"},
		{provider: "wechat", providerID: "openid-1", path: "/api/oauth/wechat/bind?code=oauth-code"},
	} {
		t.Run(tt.provider, func(t *testing.T) {
			registry := oauth.NewProviderRegistry()
			registry.Register(&fakeOAuthProvider{name: tt.provider, providerID: tt.providerID})
			repo := identitydata.NewMemoryRepositoryForTest()
			uc := biz.NewIdentityUsecase(repo, nil)
			_, authToken := registerAndLoginForHTTPTest(t, uc)
			srv := NewHTTPServer(":0", uc, registry)

			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			req.Header.Set("Authorization", "Bearer "+authToken)
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), `"success":true`) {
				t.Fatalf("bind response mismatch: %s", rec.Body.String())
			}
			if _, err := repo.FindOAuthIdentity(context.Background(), tt.provider, tt.providerID); err != nil {
				t.Fatalf("bound identity was not persisted: %v", err)
			}
		})
	}
}

func TestIdentityHTTPOAuthBindRejectsDuplicateProviderIdentity(t *testing.T) {
	registry := oauth.NewProviderRegistry()
	registry.Register(&fakeOAuthProvider{name: "lark", providerID: "union-1"})
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	if _, _, _, err := uc.OAuthLogin(context.Background(), "lark", "union-1", "bob", "bob@example.com", "Bob"); err != nil {
		t.Fatal(err)
	}
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, registry)

	req := httptest.NewRequest(http.MethodGet, "/api/oauth/lark/bind?code=oauth-code", nil)
	req.Header.Set("Authorization", "Bearer "+authToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"success":false`) || !strings.Contains(rec.Body.String(), "already bound") {
		t.Fatalf("duplicate bind response mismatch: %s", rec.Body.String())
	}
}

type identityHTTPBillingClient struct {
	billingv1.BillingServiceClient
	snapshot            *commonv1.AccountSnapshot
	redeemResponse      *billingv1.RedeemCodeResponse
	createOrderResponse *billingv1.PaymentOrderResponse
	redeemCode          string
	topUpCalls          []capturedTopUp
	createOrderCalls    []*billingv1.CreatePaymentOrderRequest
	lastLedgerRequest   *billingv1.ListLedgerRequest
	lastPaymentListReq  *billingv1.ListPaymentOrdersRequest
	lastPaymentGetReq   *billingv1.GetPaymentOrderByTradeNoRequest
	paymentGetResponse  *billingv1.PaymentOrderResponse
	ledgerEntries       []*commonv1.LedgerEntry // custom entries; nil = use default
	aggregateResponse   *billingv1.AggregateLedgerByDateResponse
}

type capturedTopUp struct {
	UserID     string
	Amount     int64
	OperatorID string
	Remark     string
}

type fakeTurnstileVerifier struct {
	acceptedToken string
	remoteIP      string
}

type fakeOAuthProvider struct {
	name       string
	providerID string
	authURL    string
}

func (p *fakeOAuthProvider) Name() string { return p.name }

func (p *fakeOAuthProvider) AuthURL(state string) string {
	if p.authURL != "" {
		return p.authURL
	}
	return "https://oauth.example.com/authorize?state=" + state
}

func (p *fakeOAuthProvider) Exchange(ctx context.Context, code string) (*oauth.UserInfo, error) {
	return &oauth.UserInfo{
		Provider:    p.name,
		ProviderID:  p.providerID,
		Username:    p.name + "-user",
		Email:       p.name + "@example.com",
		DisplayName: p.name + " user",
	}, nil
}

func (v *fakeTurnstileVerifier) VerifyTurnstile(ctx context.Context, secret, token, remoteIP string) error {
	v.remoteIP = remoteIP
	if token != v.acceptedToken {
		return biz.ErrInvalidToken
	}
	return nil
}

func (c *identityHTTPBillingClient) GetAccountSnapshot(ctx context.Context, req *billingv1.GetAccountSnapshotRequest, opts ...grpc.CallOption) (*billingv1.GetAccountSnapshotResponse, error) {
	return &billingv1.GetAccountSnapshotResponse{Snapshot: c.snapshot}, nil
}

func (c *identityHTTPBillingClient) RedeemCode(ctx context.Context, req *billingv1.RedeemCodeRequest, opts ...grpc.CallOption) (*billingv1.RedeemCodeResponse, error) {
	c.redeemCode = req.Code
	if c.redeemResponse == nil {
		return &billingv1.RedeemCodeResponse{Success: true}, nil
	}
	return c.redeemResponse, nil
}

func (c *identityHTTPBillingClient) CreatePaymentOrder(ctx context.Context, req *billingv1.CreatePaymentOrderRequest, opts ...grpc.CallOption) (*billingv1.PaymentOrderResponse, error) {
	c.createOrderCalls = append(c.createOrderCalls, req)
	if c.createOrderResponse == nil {
		return &billingv1.PaymentOrderResponse{Success: true, Order: &billingv1.PaymentOrder{TradeNo: "PAY-TEST", PayUrl: "mock://payment/PAY-TEST"}}, nil
	}
	return c.createOrderResponse, nil
}

func (c *identityHTTPBillingClient) GetPaymentOrderByTradeNo(ctx context.Context, req *billingv1.GetPaymentOrderByTradeNoRequest, opts ...grpc.CallOption) (*billingv1.PaymentOrderResponse, error) {
	c.lastPaymentGetReq = req
	if c.paymentGetResponse != nil {
		return c.paymentGetResponse, nil
	}
	return &billingv1.PaymentOrderResponse{
		Success: true,
		Order: &billingv1.PaymentOrder{
			Id:               7,
			UserId:           "1",
			TradeNo:          req.GetTradeNo(),
			Channel:          "alipay",
			AssetType:        "balance",
			AssetAmount:      1000000,
			MoneyCents:       1000,
			Currency:         "CNY",
			Status:           "paid",
			AssetIssueStatus: "issued",
			CreatedAt:        timestamppb.Now(),
		},
	}, nil
}

func (c *identityHTTPBillingClient) MarkPaymentOrderPaid(ctx context.Context, req *billingv1.MarkPaymentOrderPaidRequest, opts ...grpc.CallOption) (*billingv1.PaymentOrderResponse, error) {
	return &billingv1.PaymentOrderResponse{}, nil
}

func (c *identityHTTPBillingClient) ListPaymentOrders(ctx context.Context, req *billingv1.ListPaymentOrdersRequest, opts ...grpc.CallOption) (*billingv1.ListPaymentOrdersResponse, error) {
	c.lastPaymentListReq = req
	return &billingv1.ListPaymentOrdersResponse{
		Orders: []*billingv1.PaymentOrder{
			{
				Id:               7,
				UserId:           req.GetUserId(),
				TradeNo:          "PAY-USER",
				Channel:          "alipay",
				AssetType:        "balance",
				AssetAmount:      1000000,
				MoneyCents:       1000,
				Currency:         "CNY",
				Status:           "paid",
				AssetIssueStatus: "issued",
				CreatedAt:        timestamppb.Now(),
			},
		},
		Total: 1,
	}, nil
}

func (c *identityHTTPBillingClient) TopUpQuota(ctx context.Context, req *billingv1.TopUpQuotaRequest, opts ...grpc.CallOption) (*billingv1.TopUpQuotaResponse, error) {
	c.topUpCalls = append(c.topUpCalls, capturedTopUp{
		UserID:     req.GetUserId(),
		Amount:     req.GetAmount(),
		OperatorID: req.GetOperatorId(),
		Remark:     req.GetRemark(),
	})
	return &billingv1.TopUpQuotaResponse{Success: true, NewBalance: req.GetAmount()}, nil
}

func (c *identityHTTPBillingClient) ListLedger(ctx context.Context, req *billingv1.ListLedgerRequest, opts ...grpc.CallOption) (*billingv1.ListLedgerResponse, error) {
	c.lastLedgerRequest = req
	if c.ledgerEntries != nil {
		return &billingv1.ListLedgerResponse{
			Entries: c.ledgerEntries,
			Total:   int64(len(c.ledgerEntries)),
		}, nil
	}
	entries := []*commonv1.LedgerEntry{
		{
			Id:               "1",
			UserId:           req.GetUserId(),
			Type:             "consume",
			Amount:           -25,
			BalanceAfter:     975,
			ReferenceId:      "res-1",
			Remark:           "model=mimo-v2.5, tokens=25",
			CreatedAt:        timestamppb.Now(),
			TokenName:        "token-1",
			ModelName:        "mimo-v2.5",
			Quota:            25,
			PromptTokens:     10,
			CompletionTokens: 15,
			CacheReadTokens:  4,
			ChannelId:        2,
			ElapsedTime:      123,
			Endpoint:         "/v1/chat/completions",
		},
		{
			Id:           "2",
			UserId:       req.GetUserId(),
			Type:         "recharge",
			Amount:       1000,
			BalanceAfter: 1000,
			ReferenceId:  "topup-1",
			Remark:       "manual",
			CreatedAt:    timestamppb.Now(),
		},
	}
	if req.GetType() != "" {
		filtered := make([]*commonv1.LedgerEntry, 0, len(entries))
		for _, entry := range entries {
			if entry.GetType() == req.GetType() {
				filtered = append(filtered, entry)
			}
		}
		entries = filtered
	}
	return &billingv1.ListLedgerResponse{
		Entries: entries,
		Total:   int64(len(entries)),
	}, nil
}

func (c *identityHTTPBillingClient) AggregateLedgerByDate(ctx context.Context, req *billingv1.AggregateLedgerByDateRequest, opts ...grpc.CallOption) (*billingv1.AggregateLedgerByDateResponse, error) {
	if c.aggregateResponse != nil {
		return c.aggregateResponse, nil
	}
	// Default: empty aggregation
	return &billingv1.AggregateLedgerByDateResponse{
		Daily:  []*billingv1.DailyUsage{},
		Models: []*billingv1.ModelUsage{},
	}, nil
}

func registerAndLoginForHTTPTest(t *testing.T, uc *biz.IdentityUsecase) (*biz.User, string) {
	t.Helper()
	user, err := uc.Register(context.Background(), "alice", "password123", "alice@example.com", "default")
	if err != nil {
		t.Fatal(err)
	}
	_, authToken, err := uc.Login(context.Background(), user.Username, "password123", "")
	if err != nil {
		t.Fatal(err)
	}
	return user, authToken
}

// capturingCodeDeliverer records the code/token delivered out-of-band so
// tests can complete a verification/reset flow without the code being
// present in the HTTP response (C1/C2 fix).
type capturingCodeDeliverer struct {
	mu                sync.Mutex
	challenges        *httpChallengeRepo
	verificationCodes map[string]string
	resetTokens       map[string]string
}

func newCapturingCodeDeliverer() *capturingCodeDeliverer {
	return &capturingCodeDeliverer{
		verificationCodes: make(map[string]string),
		resetTokens:       make(map[string]string),
	}
}

func (c *capturingCodeDeliverer) DeliverVerificationCode(_ context.Context, email, code string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.verificationCodes[email] = code
	return nil
}

func (c *capturingCodeDeliverer) DeliverResetToken(_ context.Context, email, token string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resetTokens[email] = token
	return nil
}

// newHTTPServerWithDeliverer builds a server whose registration policy wires
// the capturing deliverer, so tests can read codes out-of-band.
func newHTTPServerWithDeliverer(addr string, uc *biz.IdentityUsecase, d CodeDeliverer) *khttp.Server {
	repo := newHTTPChallengeRepo()
	if mail, ok := d.(*capturingCodeDeliverer); ok {
		mail.challenges = repo
	}
	return NewHTTPServerWithRegistrationPolicy(addr, uc, nil, RegistrationPolicy{Enabled: true, Challenges: biz.NewEmailChallengeUsecase(repo, d)})
}

func extractJSONField(body, key string) string {
	prefix := `"` + key + `":"`
	_, after, ok := strings.Cut(body, prefix)
	if !ok {
		return ""
	}
	rest := after
	before0, _, ok0 := strings.Cut(rest, `"`)
	if !ok0 {
		return ""
	}
	return before0
}

func extractJSONNumberField(body, key string) string {
	prefix := `"` + key + `":`
	_, after, ok := strings.Cut(body, prefix)
	if !ok {
		return ""
	}
	rest := after
	end := 0
	for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
		end++
	}
	return rest[:end]
}

// TestIdentityHTTPTokenCreateDefaultsUnlimited verifies that creating a token
// with only {"name"} (no quota fields) produces an unlimited-quota token, not
// a zero-quota token that is immediately TOKEN_EXHAUSTED. This is the default
// path for the frontend, which posts only the name.
func TestIdentityHTTPTokenCreateDefaultsUnlimited(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	_, authToken := registerAndLoginForHTTPTest(t, uc)
	srv := NewHTTPServer(":0", uc, nil)

	// Frontend sends only the name — no remain_quota, no unlimited_quota.
	createReq := httptest.NewRequest(http.MethodPost, "/api/token/", strings.NewReader(`{"name":"frontend-default"}`))
	createReq.Header.Set("Authorization", "Bearer "+authToken)
	createRec := httptest.NewRecorder()
	srv.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("create status = %d, body=%s", createRec.Code, createRec.Body.String())
	}
	body := createRec.Body.String()
	if !strings.Contains(body, `"unlimited_quota":true`) {
		t.Fatalf("token created without quota fields must default to unlimited, got: %s", body)
	}
	if !strings.Contains(body, `"key":"`) {
		t.Fatalf("create response missing key: %s", body)
	}

	// Extract the key value and verify it is usable (not born exhausted).
	keyStart := strings.Index(body, `"key":"`) + len(`"key":"`)
	keyEnd := strings.Index(body[keyStart:], `"`)
	if keyStart < 0 || keyEnd < 0 {
		t.Fatalf("could not extract key from: %s", body)
	}
	tokenKey := body[keyStart : keyStart+keyEnd]

	_, err := uc.GetAuthSnapshot(context.Background(), tokenKey, "")
	if err != nil {
		t.Fatalf("default-created token failed validation (would be 401 in production): %v", err)
	}
}

func TestIdentityHTTPTokenRenamePreservesQuotaMode(t *testing.T) {
	repo := identitydata.NewMemoryRepositoryForTest()
	uc := biz.NewIdentityUsecase(repo, nil)
	user, session := registerAndLoginForHTTPTest(t, uc)
	token, err := uc.CreateAccessToken(context.Background(), user.ID, "unlimited", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewHTTPServer(":0", uc, nil)
	for _, tt := range []struct {
		body      string
		unlimited bool
	}{
		{`{"name":"renamed"}`, true},
		{`{"unlimited_quota":false,"remain_quota":250}`, false},
	} {
		req := httptest.NewRequest(http.MethodPut, "/api/token/"+strconv.FormatInt(token.ID, 10), strings.NewReader(tt.body))
		req.Header.Set("Authorization", "Bearer "+session)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"success":true`) {
			t.Fatalf("update status=%d body=%s", rec.Code, rec.Body.String())
		}
		got, err := repo.FindTokenByID(context.Background(), user.ID, token.ID)
		if err != nil || got.UnlimitedQuota != tt.unlimited {
			t.Fatalf("quota mode after %s = %+v, %v", tt.body, got, err)
		}
	}
}
