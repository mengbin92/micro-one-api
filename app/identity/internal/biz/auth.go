package biz

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"micro-one-api/platform/metrics"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	identityv1 "micro-one-api/api/identity/v1"
	"micro-one-api/domain/authorization"
	"micro-one-api/domain/routing"
	"micro-one-api/domain/upstream/provider"
	"micro-one-api/platform/audit"
	sessionauth "micro-one-api/platform/security/auth"
)

const (
	UserStatusEnabled  int32 = 1
	UserStatusDisabled int32 = 2

	// User role scale mirrors upstream one-api so existing semantics carry
	// over: only admin-or-higher can manage the platform; root is the
	// bootstrap account and cannot be demoted by other admins.
	RoleGuestUser  int32 = 0
	RoleCommonUser int32 = 1
	RoleAdminUser  int32 = 10
	RoleRootUser   int32 = 100

	TokenStatusEnabled   int32 = 1
	TokenStatusDisabled  int32 = 2
	TokenStatusExpired   int32 = 3
	TokenStatusExhausted int32 = 4
)

var (
	ErrInvalidToken         = errors.New("invalid token")
	ErrTokenExpired         = errors.New("token expired")
	ErrTokenExhausted       = errors.New("token exhausted")
	ErrTokenQuotaInvalid    = errors.New("token quota must be positive for a limited key")
	ErrQuotaReceiptConflict = kerrors.Conflict(identityv1.QuotaReceiptErrorReason_QUOTA_RECEIPT_AMOUNT_CONFLICT.String(), "quota receipt amount conflicts with original")
	ErrQuotaTargetMissing   = kerrors.NotFound(identityv1.QuotaReceiptErrorReason_QUOTA_RECEIPT_TARGET_MISSING.String(), "quota target not found")
	ErrTokenDisabled        = errors.New("token disabled")
	ErrTokenInUse           = errors.New("cannot delete current session token")
	ErrUserDisabled         = errors.New("user disabled")
	ErrTokenSubnetViolation = errors.New("token subnet restriction violated")
	ErrUserNotFound         = errors.New("user not found")
	ErrTokenNotFound        = errors.New("token not found")
	ErrTokenNameRequired    = errors.New("token name is required")
	ErrUserExists           = errors.New("user already exists")
	ErrInvalidPassword      = errors.New("invalid password")
	ErrOAuthUserNotFound    = errors.New("oauth user not found")
	ErrOAuthAlreadyBound    = errors.New("oauth identity already bound")
	// ErrSessionRevoked is returned when a session JWT predates the user's
	// current password epoch (review M6): the token was issued before the
	// password changed / a forced logout, so it must no longer be honored.
	ErrSessionRevoked = errors.New("session revoked")
)

type User struct {
	AuthorizationRevision, AuthorizationPolicyRevision uint64
	DefaultRoutingGroupID                              int64
	RoutingAccessRevision                              int64
	PublicGroupAccess                                  string
	ID                                                 int64
	Username                                           string
	DisplayName                                        string
	Email                                              string
	ContactFieldsVisible                               bool
	Group                                              string
	Status                                             int32
	Role                                               int32
	PasswordHash                                       string
	OAuthProvider                                      string
	OAuthID                                            string
	Balance                                            int64
	AffCode                                            string
	InviterID                                          int64
	// PasswordChangedAt is the unix epoch (milliseconds) of the most recent
	// password change. It is embedded in session JWTs as `pwd_epoch`; any
	// session token whose epoch predates this value is rejected on
	// validation (review M6). This lets a password change / reset / logout
	// invalidate previously-issued sessions without a server-side revocation
	// list. Zero means "never set / migration", treated as no constraint.
	PasswordChangedAt int64
}

// IsAdmin reports whether the user has admin-or-higher privileges. Use this
// instead of comparing Username, so admins remain admins after renaming.
func (u *User) IsAdmin() bool {
	return u != nil && u.Role >= RoleAdminUser
}

// IsRoot reports whether the user is the bootstrap root account. Root is
// effectively an admin that other admins cannot demote.
func (u *User) IsRoot() bool {
	return u != nil && u.Role >= RoleRootUser
}

type OAuthIdentity struct {
	ID         int64
	UserID     int64
	Provider   string
	ProviderID string
	CreatedAt  int64
	UpdatedAt  int64
}

type Token struct {
	RoutingMode     string
	RoutingGroupID  int64
	RoutingGroupIDs []int64
	RoutingRevision int64
	ID              int64
	UserID          int64
	Name            string
	// Key holds the plaintext key at creation time (returned to the caller
	// exactly once). When loaded from storage it holds only a short display
	// prefix (first 8 + last 4 chars) — never the full secret — so a DB
	// leak cannot authenticate as the user.
	Key string
	// KeyHash is the HMAC-SHA256 of the full plaintext key, stored in the
	// key_hash column and used for O(1) lookups on the ValidateToken hot path.
	KeyHash        string
	Status         int32
	ExpiredAt      int64
	RemainQuota    int64
	UnlimitedQuota bool
	UsedQuota      int64
	AccessedAt     int64
	Subnet         string
	Models         []string
	CreatedAt      int64
}

// AuthSnapshot is the minimum authorization view returned to relay-gateway.
type AuthSnapshot struct {
	RoutingFacts  *routing.SubjectFacts
	UserID        int64
	TokenID       int64
	TokenName     string
	Group         string
	AllowedModels []string
	UserEnabled   bool
	TokenEnabled  bool
}

type UserSessionClaims = sessionauth.UserSessionClaims

type IdentityRepo interface {
	FindTokenByKey(ctx context.Context, key string) (*Token, error)
	FindUserByID(ctx context.Context, userID int64) (*User, error)
	FindUserByUsername(ctx context.Context, username string) (*User, error)
	FindUserByEmail(ctx context.Context, email string) (*User, error)
	FindUserByAffCode(ctx context.Context, affCode string) (*User, error)
	FindUserByOAuth(ctx context.Context, provider, oauthID string) (*User, error)
	FindOAuthIdentity(ctx context.Context, provider, providerID string) (*OAuthIdentity, error)
	FindOAuthIdentityByUserProvider(ctx context.Context, userID int64, provider string) (*OAuthIdentity, error)
	CreateOAuthIdentity(ctx context.Context, identity *OAuthIdentity) error
	CreateUser(ctx context.Context, user *User) error
	UpdateUser(ctx context.Context, user *User) error
	DeleteUser(ctx context.Context, userID int64) error
	IncreaseUserBalance(ctx context.Context, userID int64, amount int64) error
	// GetSystemOption reads a key from the shared system_options table.
	// It returns ("", nil) when the key is not configured.
	GetSystemOption(ctx context.Context, key string) (string, error)
	CreateToken(ctx context.Context, token *Token) error
	FindTokenByID(ctx context.Context, userID, tokenID int64) (*Token, error)
	ListTokens(ctx context.Context, userID int64, page, pageSize int32, keyword string) ([]*Token, int64, error)
	UpdateToken(ctx context.Context, token *Token, opts UpdateAccessTokenOptions) error
	// ConsumeTokenQuota atomically decrements RemainQuota and increments
	// UsedQuota for the given token, returning the updated RemainQuota.
	// When RemainQuota reaches 0 the caller should mark the token
	// exhausted. The decrement is clamped at 0 (never goes negative).
	ConsumeTokenQuota(ctx context.Context, userID, tokenID, amount int64) (remaining int64, err error)
	DeleteToken(ctx context.Context, userID, tokenID int64) error
	ListUsers(ctx context.Context, page, pageSize int32, keyword, group string, status int32) ([]*User, int64, error)
	CountUsers(ctx context.Context) (int64, error)
}

type TokenQuotaDedupeRepo interface {
	ConsumeTokenQuotaWithDedupe(ctx context.Context, userID, tokenID, amount int64, reservationID string) (remaining int64, applied bool, err error)
}

// loginAttempt tracks failed login attempts for rate limiting
type loginAttempt struct {
	count    int
	lastSeen time.Time
}

// LoginRateLimiter is the cross-replica failed-login state owned by the data
// layer. IdentityUsecase keeps its bounded in-process limiter as a fallback
// when the shared store is unavailable.
type LoginRateLimiter interface {
	LoginFailureCount(ctx context.Context, key string) (int64, error)
	RecordLoginFailure(ctx context.Context, key string, window time.Duration) error
	ClearLoginFailures(ctx context.Context, keys ...string) error
}

type IdentityUsecase struct {
	security                SecurityRepo
	securityChallenges      ChallengeRepo
	stepUp                  StepUpRepo
	passkeys                PasskeyRepo
	passkeyCeremonies       PasskeyCeremonyRepo
	iam                     IAMRuntimeRepo
	iamRunner               IAMTxRunner
	routingGroups           RoutingGroupReader
	repo                    IdentityRepo
	auditor                 *audit.Auditor
	now                     func() time.Time
	defaultQuota            int64
	sessionSecret           []byte
	sessionIssuer           string
	sessionDuration         time.Duration
	loginLimiter            map[string]*loginAttempt
	loginMutex              sync.Mutex
	distributedLoginLimiter LoginRateLimiter
}

const (
	maxLoginAttempts   = 5
	loginLockoutTime   = 5 * time.Minute
	loginLimiterCap    = 100_000 // hard ceiling on the in-memory login limiter (review L2)
	loginSweepInterval = 10 * time.Minute
)

// NewIdentityUsecase creates the identity usecase. auditor is the audit sink
// for login/logout events; it is injected (not a package singleton) so tests
// can assert on emitted events and the enabled flag is configurable.
func NewIdentityUsecase(repo IdentityRepo, auditor *audit.Auditor) *IdentityUsecase {
	defaultQuota := int64(1000000) // 1M tokens
	if v := os.Getenv("DEFAULT_USER_QUOTA"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			defaultQuota = n
		}
	}
	sessionSecret := []byte(os.Getenv("JWT_SECRET_KEY"))
	if len(sessionSecret) == 0 {
		sessionSecret = make([]byte, 32)
		if _, err := rand.Read(sessionSecret); err != nil {
			panic("crypto/rand failed: " + err.Error())
		}
	}
	sessionIssuer := os.Getenv("JWT_ISSUER")
	if sessionIssuer == "" {
		sessionIssuer = "micro-one-api"
	}
	sessionDuration := 24 * time.Hour
	if v := os.Getenv("USER_JWT_TOKEN_DURATION"); v != "" {
		if duration, err := time.ParseDuration(v); err == nil && duration > 0 {
			sessionDuration = duration
		}
	} else if v := os.Getenv("JWT_TOKEN_DURATION"); v != "" {
		if duration, err := time.ParseDuration(v); err == nil && duration > 0 {
			sessionDuration = duration
		}
	}
	if auditor == nil {
		auditor = audit.NewAuditor(true)
	}
	uc := &IdentityUsecase{
		repo:            repo,
		auditor:         auditor,
		now:             time.Now,
		defaultQuota:    defaultQuota,
		sessionSecret:   sessionSecret,
		sessionIssuer:   sessionIssuer,
		sessionDuration: sessionDuration,
		loginLimiter:    make(map[string]*loginAttempt),
	}
	uc.distributedLoginLimiter, _ = repo.(LoginRateLimiter)
	return uc
}

// ValidateToken validates an API access token. clientIP is the caller's
// remote IP (best-effort, may be empty when unavailable); when non-empty and
// the token carries a Subnet CIDR restriction, the IP must fall within the
// CIDR or the token is rejected (review M1 — previously the field was
// accepted/persisted but never enforced).
func (uc *IdentityUsecase) ValidateToken(ctx context.Context, key, clientIP string) (*Token, error) {
	if strings.TrimSpace(key) == "" {
		return nil, ErrInvalidToken
	}
	token, err := uc.repo.FindTokenByKey(ctx, key)
	if err != nil {
		return nil, err
	}
	if token.Status == TokenStatusExpired {
		return nil, ErrTokenExpired
	}
	if token.Status == TokenStatusExhausted {
		return nil, ErrTokenExhausted
	}
	if token.Status != TokenStatusEnabled {
		return nil, ErrTokenDisabled
	}
	if token.ExpiredAt > 0 && token.ExpiredAt <= uc.now().Unix() {
		return nil, ErrTokenExpired
	}
	if !tokenSubnetAllows(token.Subnet, clientIP) {
		return nil, ErrTokenSubnetViolation
	}
	// High #5: enforce per-key quota. A limited key (UnlimitedQuota=false)
	// whose RemainQuota has been exhausted is rejected so a leaked key
	// cannot draw indefinitely. Previously these fields were persisted but
	// never checked, making the "limited quota" UI promise a no-op.
	if !token.UnlimitedQuota && token.RemainQuota <= 0 {
		return nil, ErrTokenExhausted
	}
	return token, nil
}

// GetAuthSnapshot validates the token and returns the authorization view
// relay-gateway consumes. clientIP is forwarded to ValidateToken for the
// optional Subnet CIDR check (review M1).
func (uc *IdentityUsecase) GetAuthSnapshot(ctx context.Context, key, clientIP string) (*AuthSnapshot, error) {
	token, err := uc.ValidateToken(ctx, key, clientIP)
	if err != nil {
		return nil, err
	}
	user, err := uc.repo.FindUserByID(ctx, token.UserID)
	if err != nil {
		return nil, err
	}
	if user.Status != UserStatusEnabled {
		return nil, ErrUserDisabled
	}
	var facts *routing.SubjectFacts
	if !RoutingV2Enabled() && (token.RoutingMode == "fixed" || token.RoutingMode == "ordered") {
		return nil, ErrRoutingFactsUnavailable
	}
	if RoutingV2Enabled() {
		repo, ok := uc.repo.(RoutingFactsRepo)
		if !ok {
			return nil, ErrRoutingFactsUnavailable
		}
		facts, err = repo.GetRoutingFacts(ctx, user.ID, token.ID, user.Group)
		if err != nil {
			return nil, err
		}
	}
	return &AuthSnapshot{
		RoutingFacts:  facts,
		UserID:        user.ID,
		TokenID:       token.ID,
		TokenName:     token.Name,
		Group:         user.Group,
		AllowedModels: append([]string(nil), token.Models...),
		UserEnabled:   true,
		TokenEnabled:  true,
	}, nil
}

func (uc *IdentityUsecase) ValidateSessionToken(ctx context.Context, raw string) (*User, error) {
	a, err := uc.authenticateSession(raw)
	if err != nil {
		return nil, err
	}
	if uc.iam != nil {
		var user User
		var mode string
		err = uc.iamRunner.ReadIAMSnapshot(ctx, func(ctx context.Context, tx IAMTx) error {
			p, e := uc.iam.Policy(ctx, tx)
			if e != nil {
				return e
			}
			mode = p.Mode
			if p.Cutover == "blocked" || p.Cutover == "verified" {
				return ErrIAMCutoverBlocked
			}
			user, e = uc.iam.User(ctx, tx, a.UserID)
			if e != nil {
				return e
			}
			return checkIAMIdentity(a, user, uc.now())
		})
		if err != nil {
			return nil, err
		}
		if mode == "iam" {
			snap, e := uc.GetSessionAuthorization(ctx, raw, authorization.Platform())
			if e != nil {
				return nil, e
			}
			if snap.Session.ActivationState != "active" {
				return nil, ErrIAMConstraintsViolated
			}
			user = snap.User
			user.Role = RoleGuestUser
		}
		return &user, nil
	}
	user, err := uc.repo.FindUserByID(ctx, a.UserID)
	if err != nil {
		return nil, err
	}
	if err = checkIAMIdentity(a, *user, uc.now()); err != nil {
		return nil, err
	}
	return user, nil
}

func (uc *IdentityUsecase) GetSessionSnapshot(ctx context.Context, token string) (*AuthSnapshot, error) {
	user, err := uc.ValidateSessionToken(ctx, token)
	if err != nil {
		return nil, err
	}
	return &AuthSnapshot{
		UserID:       user.ID,
		TokenID:      0,
		TokenName:    "web-session",
		Group:        user.Group,
		UserEnabled:  true,
		TokenEnabled: true,
	}, nil
}

func (uc *IdentityUsecase) GetUser(ctx context.Context, userID int64) (*User, error) {
	return uc.repo.FindUserByID(ctx, userID)
}

// BoundOAuthProviders reflects the same stored identities accepted by OAuthLogin.
func (uc *IdentityUsecase) BoundOAuthProviders(ctx context.Context, user *User, providers []string) ([]string, error) {
	if user == nil || user.ID <= 0 {
		return nil, ErrUserNotFound
	}
	bound := make([]string, 0, len(providers))
	for _, provider := range providers {
		if user.OAuthProvider == provider && user.OAuthID != "" {
			bound = append(bound, provider)
			continue
		}
		identity, err := uc.repo.FindOAuthIdentityByUserProvider(ctx, user.ID, provider)
		if errors.Is(err, ErrOAuthUserNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if identity != nil {
			bound = append(bound, provider)
		}
	}
	return bound, nil
}

// checkLoginRateLimit checks if the given key is rate-limited due to too
// many failed attempts. The key is composed by loginRateKey (username+IP),
// so both per-username and per-IP spraying are bounded (review L2).
func (uc *IdentityUsecase) checkLoginRateLimit(ctx context.Context, key string) error {
	if key == "" {
		return nil
	}
	limit := maxLoginAttempts
	if uc.distributedLoginLimiter != nil {
		count, err := uc.distributedLoginLimiter.LoginFailureCount(ctx, key)
		if err == nil {
			if count >= maxLoginAttempts {
				return fmt.Errorf("too many failed login attempts, try again later")
			}
			return nil
		}
		metrics.LoginLimiterDegraded.WithLabelValues("read").Inc()
		limit = 1
	}

	uc.loginMutex.Lock()
	defer uc.loginMutex.Unlock()

	attempt, exists := uc.loginLimiter[key]
	if !exists {
		return nil
	}

	// Clean up expired entries
	if uc.now().Sub(attempt.lastSeen) > loginLockoutTime {
		delete(uc.loginLimiter, key)
		return nil
	}

	if attempt.count >= limit {
		return fmt.Errorf("too many failed login attempts, try again later")
	}

	return nil
}

// recordLoginFailure increments the failed login attempt counter for the key.
// To keep loginLimiter bounded (review L2), a single sweep of expired entries
// runs every loginSweepInterval; this prevents an attacker spamming unique
// usernames from growing the map without bound.
func (uc *IdentityUsecase) recordLoginFailure(ctx context.Context, key string) {
	if key == "" {
		return
	}
	if uc.distributedLoginLimiter != nil {
		if err := uc.distributedLoginLimiter.RecordLoginFailure(ctx, key, loginLockoutTime); err == nil {
			return
		}
		metrics.LoginLimiterDegraded.WithLabelValues("write").Inc()
	}

	uc.loginMutex.Lock()
	defer uc.loginMutex.Unlock()

	// Opportunistic sweep: bounded growth so unique-username spraying cannot
	// exhaust memory (the dedicated Cleanup loop also runs periodically).
	if len(uc.loginLimiter) > loginLimiterCap {
		uc.sweepLoginLimiterLocked()
	}

	attempt, exists := uc.loginLimiter[key]
	if !exists {
		uc.loginLimiter[key] = &loginAttempt{count: 1, lastSeen: uc.now()}
		return
	}

	// Reset if lockout period has passed
	if uc.now().Sub(attempt.lastSeen) > loginLockoutTime {
		uc.loginLimiter[key] = &loginAttempt{count: 1, lastSeen: uc.now()}
		return
	}

	attempt.count++
	attempt.lastSeen = uc.now()
}

// clearLoginAttempts removes rate limit state for a successful login.
func (uc *IdentityUsecase) clearLoginAttempts(key string) {
	uc.loginMutex.Lock()
	defer uc.loginMutex.Unlock()
	delete(uc.loginLimiter, key)
}

func (uc *IdentityUsecase) clearDistributedLoginAttempts(ctx context.Context, keys ...string) {
	if uc.distributedLoginLimiter != nil {
		if err := uc.distributedLoginLimiter.ClearLoginFailures(ctx, keys...); err != nil {
			metrics.LoginLimiterDegraded.WithLabelValues("clear").Inc()
		}
	}
}

// sweepLoginLimiterLocked drops all entries whose lockout window has elapsed.
// Caller must hold loginMutex.
func (uc *IdentityUsecase) sweepLoginLimiterLocked() {
	now := uc.now()
	for k, a := range uc.loginLimiter {
		if now.Sub(a.lastSeen) > loginLockoutTime {
			delete(uc.loginLimiter, k)
		}
	}
}

// Login authenticates a user and returns a session token. clientIP is the
// caller's best-effort remote IP; it is folded into the rate-limit key so a
// single attacker cannot password-spray across many usernames from one IP
// (review L2) and per-username spraying from many IPs is still capped.
func (uc *IdentityUsecase) Login(ctx context.Context, username, password, clientIP string) (*User, string, error) {
	if username == "" || password == "" {
		return nil, "", ErrInvalidPassword
	}

	// Medium #9: check BOTH the per-IP and per-username rate-limit buckets.
	// A single IP spraying many usernames and a single username being stuffed
	// from many IPs are each independently capped at maxLoginAttempts.
	ipKey, userKey := loginRateKeys(username, clientIP)
	if err := uc.checkLoginRateLimit(ctx, ipKey); err != nil {
		uc.auditor.LogUserLogin(ctx, 0, username, clientIP, false)
		return nil, "", err
	}
	if err := uc.checkLoginRateLimit(ctx, userKey); err != nil {
		uc.auditor.LogUserLogin(ctx, 0, username, clientIP, false)
		return nil, "", err
	}

	// recordBothFailures records the failure in both buckets.
	recordBothFailures := func() {
		if ipKey != "" {
			uc.recordLoginFailure(ctx, ipKey)
		}
		uc.recordLoginFailure(ctx, userKey)
	}

	user, err := uc.repo.FindUserByUsername(ctx, username)
	if err != nil || user == nil {
		// L2: unknown users run a dummy bcrypt compare so the response time
		// does not reveal whether the username exists (timing oracle).
		uc.dummyBcryptCompare()
		recordBothFailures()
		uc.auditor.LogUserLogin(ctx, 0, username, clientIP, false)
		return nil, "", ErrInvalidPassword
	}
	if user.Status != UserStatusEnabled {
		recordBothFailures()
		uc.auditor.LogUserLogin(ctx, user.ID, username, clientIP, false)
		return nil, "", ErrUserDisabled
	}
	if user.PasswordHash == "" {
		recordBothFailures()
		uc.auditor.LogUserLogin(ctx, user.ID, username, clientIP, false)
		return nil, "", ErrInvalidPassword
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		recordBothFailures()
		uc.auditor.LogUserLogin(ctx, user.ID, username, clientIP, false)
		return nil, "", ErrInvalidPassword
	}

	// Clear both buckets on success.
	if ipKey != "" {
		uc.clearLoginAttempts(ipKey)
	}
	uc.clearLoginAttempts(userKey)
	uc.clearDistributedLoginAttempts(ctx, ipKey, userKey)

	token, err := uc.completePrimaryAuthentication(ctx, user)
	if err != nil {
		return nil, "", err
	}
	uc.auditor.LogUserLogin(ctx, user.ID, username, clientIP, true)
	return user, token, nil
}

func (uc *IdentityUsecase) Register(ctx context.Context, username, password, email, group string) (*User, error) {
	return uc.RegisterWithAffCode(ctx, username, password, email, group, "")
}

// System option keys (admin UI "系统选项") for registration rewards, stored in
// quota units. The QuotaFor* keys are legacy one-api aliases kept for
// backward compatibility with older deployments.
const (
	OptionAmountForNewUser = "AmountForNewUser"
	OptionAmountForInviter = "AmountForInviter"
	OptionAmountForInvitee = "AmountForInvitee"
	optionQuotaForNewUser  = "QuotaForNewUser"
	optionQuotaForInviter  = "QuotaForInviter"
	optionQuotaForInvitee  = "QuotaForInvitee"
)

// RegistrationRewards holds the configured registration reward amounts in
// quota units. The Set flags distinguish "option not configured" (callers may
// fall back to legacy env vars) from "configured as 0" (explicitly disabled).
type RegistrationRewards struct {
	NewUser    int64
	Inviter    int64
	Invitee    int64
	NewUserSet bool
	InviterSet bool
	InviteeSet bool
}

// GetRegistrationRewards resolves the registration reward amounts from the
// shared system options, honoring the legacy QuotaFor* aliases. Read failures
// degrade to zero so registration is never blocked by the options store.
func (uc *IdentityUsecase) GetRegistrationRewards(ctx context.Context) RegistrationRewards {
	var rewards RegistrationRewards
	rewards.NewUser, rewards.NewUserSet = uc.registrationReward(ctx, OptionAmountForNewUser, optionQuotaForNewUser)
	rewards.Inviter, rewards.InviterSet = uc.registrationReward(ctx, OptionAmountForInviter, optionQuotaForInviter)
	rewards.Invitee, rewards.InviteeSet = uc.registrationReward(ctx, OptionAmountForInvitee, optionQuotaForInvitee)
	return rewards
}

func (uc *IdentityUsecase) registrationReward(ctx context.Context, keys ...string) (int64, bool) {
	for _, key := range keys {
		raw, err := uc.repo.GetSystemOption(ctx, key)
		if err != nil || strings.TrimSpace(raw) == "" {
			continue
		}
		amount, parseErr := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if parseErr != nil || amount < 0 {
			// Configured but invalid/negative: treat as explicitly disabled
			// rather than falling through to env defaults.
			return 0, true
		}
		return amount, true
	}
	return 0, false
}

func (uc *IdentityUsecase) RegisterWithAffCode(ctx context.Context, username, password, email, group, affCode string) (*User, error) {
	group = registrationGroup(group)
	existing, _ := uc.repo.FindUserByUsername(ctx, username)
	if existing != nil {
		return nil, ErrUserExists
	}
	var inviter *User
	if strings.TrimSpace(affCode) != "" {
		found, err := uc.repo.FindUserByAffCode(ctx, strings.TrimSpace(affCode))
		if err != nil {
			return nil, fmt.Errorf("invalid aff code")
		}
		inviter = found
	}
	if len(password) < 8 {
		return nil, fmt.Errorf("password must be at least 8 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	newAffCode, err := uc.generateUniqueAffCode(ctx)
	if err != nil {
		return nil, err
	}
	user := &User{
		Username:     username,
		DisplayName:  username,
		Email:        email,
		Group:        group,
		Status:       UserStatusEnabled,
		Role:         RoleCommonUser,
		PasswordHash: string(hash),
		AffCode:      newAffCode,
	}
	if inviter != nil {
		user.InviterID = inviter.ID
	}
	if err := uc.createUser(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

func (uc *IdentityUsecase) GetOrCreateAffCode(ctx context.Context, userID int64) (string, error) {
	user, err := uc.repo.FindUserByID(ctx, userID)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(user.AffCode) != "" {
		return user.AffCode, nil
	}
	code, err := uc.generateUniqueAffCode(ctx)
	if err != nil {
		return "", err
	}
	if err := uc.mutateLegacyAccount(ctx, userID, "account.self.aff_code", []string{"aff_code"}, func(u *User) error {
		if u.AffCode != "" {
			code = u.AffCode
		} else {
			u.AffCode = code
		}
		return nil
	}); err != nil {
		return "", err
	}
	return code, nil
}

func (uc *IdentityUsecase) generateUniqueAffCode(ctx context.Context) (string, error) {
	for range 5 {
		code := uc.generateAffCode()
		if _, err := uc.repo.FindUserByAffCode(ctx, code); errors.Is(err, ErrUserNotFound) {
			return code, nil
		}
	}
	return "", fmt.Errorf("failed to generate unique aff code")
}

func (uc *IdentityUsecase) generateAffCode() string {
	const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, 8)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(letters))))
		if err != nil {
			b[i] = letters[time.Now().UnixNano()%int64(len(letters))]
			continue
		}
		b[i] = letters[n.Int64()]
	}
	return string(b)
}

type CreateAccessTokenOptions struct {
	RoutingMode     string
	RoutingGroupID  int64
	RoutingGroupIDs []int64
	RemainQuota     int64
	UnlimitedQuota  bool
	Subnet          string
}

type UpdateAccessTokenOptions struct {
	Name           string
	Models         []string
	ExpireAt       int64
	Status         int32
	RemainQuota    int64
	UnlimitedQuota *bool
	Subnet         *string
}

var ErrRestrictedRoutingTokenInvalid = kerrors.BadRequest(identityv1.RoutingIdentityErrorReason_RESTRICTED_ROUTING_TOKEN_INVALID.String(), "a fixed group, explicit model IDs, future expiration in Unix seconds and positive quota are required")

func (uc *IdentityUsecase) CreateRestrictedRoutingToken(ctx context.Context, userID int64, name string, groupID int64, models []string, expireAt, remainQuota int64) (*Token, error) {
	// Stay within the representable calendar range and reject millisecond timestamps.
	const maxUnixSecond = 253402300799 // 9999-12-31T23:59:59Z
	if userID <= 0 || strings.TrimSpace(name) == "" || groupID <= 0 || len(models) == 0 || expireAt <= uc.now().Unix() || expireAt > maxUnixSecond || remainQuota <= 0 {
		return nil, ErrRestrictedRoutingTokenInvalid
	}
	for _, model := range models {
		// Token models are stored as CSV and matched one ID at a time by Relay.
		if provider.ModelName(model) == "" || strings.TrimSpace(model) != model || strings.ContainsAny(model, ",\x00\r\n") {
			return nil, ErrRestrictedRoutingTokenInvalid
		}
	}
	return uc.CreateAccessToken(ctx, userID, name, models, expireAt, CreateAccessTokenOptions{RoutingMode: "fixed", RoutingGroupID: groupID, RemainQuota: remainQuota})
}

func (uc *IdentityUsecase) CreateAccessToken(ctx context.Context, userID int64, name string, models []string, expireAt int64, opts ...CreateAccessTokenOptions) (*Token, error) {
	if err := uc.RequireStepUp(ctx, authorization.Credential(ctx), false); err != nil {
		return nil, err
	}
	user, err := uc.repo.FindUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.Status != UserStatusEnabled {
		return nil, ErrUserDisabled
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrTokenNameRequired
	}
	options := CreateAccessTokenOptions{RemainQuota: uc.defaultQuota, UnlimitedQuota: true}
	if len(opts) > 0 {
		options = opts[0]
		if options.RemainQuota == 0 && options.UnlimitedQuota {
			// Caller did not pin a finite quota; keep the default allowance.
			options.RemainQuota = uc.defaultQuota
		}
		// H2: respect the caller's UnlimitedQuota/RemainQuota rather than
		// silently forcing unlimited. Previously both create and update
		// overwrote unlimited_quota=true, defeating the per-key quota UI.
		// Guard against a degenerate "finite but zero" token: a limited key
		// with RemainQuota <= 0 is born exhausted and can never be used,
		// because ValidateToken rejects it before the first request. Refuse
		// the creation explicitly instead of persisting a dead key.
		if !options.UnlimitedQuota && options.RemainQuota <= 0 {
			return nil, ErrTokenQuotaInvalid
		}
	}
	if options.RoutingMode == "" {
		options.RoutingMode = "inherit"
	}
	validRouting := routing.ValidPolicy(options.RoutingMode, options.RoutingGroupID)
	if options.RoutingMode == "ordered" {
		validRouting = routing.ValidOrderedPolicy(options.RoutingMode, options.RoutingGroupID, options.RoutingGroupIDs)
	} else if len(options.RoutingGroupIDs) > 0 {
		validRouting = false
	}
	if !validRouting || (options.RoutingMode != "inherit" && !RoutingV2Enabled()) {
		return nil, ErrRoutingDefaultInvalid
	}
	now := uc.now().Unix()
	plaintextKey := uc.generateToken()
	token := &Token{
		RoutingMode: options.RoutingMode, RoutingGroupID: options.RoutingGroupID, RoutingGroupIDs: options.RoutingGroupIDs, RoutingRevision: 1,
		UserID:         userID,
		Name:           name,
		Key:            plaintextKey,
		KeyHash:        HashTokenKey(plaintextKey),
		Status:         TokenStatusEnabled,
		ExpiredAt:      expireAt,
		RemainQuota:    options.RemainQuota,
		UnlimitedQuota: options.UnlimitedQuota,
		Subnet:         options.Subnet,
		Models:         models,
		CreatedAt:      now,
		AccessedAt:     now,
	}
	if uc.security != nil && os.Getenv("IDENTITY_STEP_UP_ENABLED") == "true" {
		actor, err := uc.authenticateSession(authorization.Credential(ctx))
		if err != nil {
			return nil, err
		}
		err = uc.runtimeWrite(ctx, "credential.token.create", strconv.FormatInt(userID, 10), "verified self token creation", actor, func(ctx context.Context, tx IAMTx) error {
			current, e := uc.iam.User(ctx, tx, userID)
			if e != nil {
				return e
			}
			if e = uc.checkSecuritySession(ctx, tx, actor, current); e != nil {
				return e
			}
			if e = uc.requireStepUpTx(ctx, tx, actor, false); e != nil {
				return e
			}
			return uc.security.CreateToken(ctx, tx, token)
		})
		if err != nil {
			return nil, err
		}
		return token, nil
	}
	if err := uc.repo.CreateToken(ctx, token); err != nil {
		return nil, err
	}
	return token, nil
}

func (uc *IdentityUsecase) ListAccessTokens(ctx context.Context, userID int64, page, pageSize int32, keyword string) ([]*Token, int64, error) {
	if _, err := uc.repo.FindUserByID(ctx, userID); err != nil {
		return nil, 0, err
	}
	// L8: return the repo's authoritative total instead of the filtered page
	// length. Both the DB and memory repos already exclude empty-name tokens
	// from their count, so the page length was always <= pageSize and broke
	// pagination past the first page.
	tokens, total, err := uc.repo.ListTokens(ctx, userID, page, pageSize, keyword)
	if err != nil {
		return nil, 0, err
	}
	return tokens, total, nil
}

func (uc *IdentityUsecase) GetAccessToken(ctx context.Context, userID, tokenID int64) (*Token, error) {
	token, err := uc.repo.FindTokenByID(ctx, userID, tokenID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(token.Name) == "" {
		return nil, ErrTokenNotFound
	}
	return token, nil
}

func (uc *IdentityUsecase) UpdateAccessToken(ctx context.Context, userID, tokenID int64, name string, models []string, expireAt int64, status int32, remainQuota int64, unlimitedQuota bool) (*Token, error) {
	return uc.UpdateAccessTokenWithOptions(ctx, userID, tokenID, UpdateAccessTokenOptions{
		Name:           name,
		Models:         models,
		ExpireAt:       expireAt,
		Status:         status,
		RemainQuota:    remainQuota,
		UnlimitedQuota: &unlimitedQuota,
	})
}

func (uc *IdentityUsecase) UpdateAccessTokenWithOptions(ctx context.Context, userID, tokenID int64, opts UpdateAccessTokenOptions) (*Token, error) {
	if opts.Status != 0 && opts.Status != TokenStatusEnabled && opts.Status != TokenStatusDisabled && opts.Status != TokenStatusExpired && opts.Status != TokenStatusExhausted {
		return nil, ErrInvalidToken
	}
	if opts.Subnet != nil && strings.TrimSpace(*opts.Subnet) != "" {
		if _, _, err := net.ParseCIDR(strings.TrimSpace(*opts.Subnet)); err != nil {
			return nil, ErrInvalidToken
		}
	}
	token, err := uc.repo.FindTokenByID(ctx, userID, tokenID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(token.Name) == "" {
		return nil, ErrTokenNotFound
	}
	if opts.Name != "" {
		token.Name = opts.Name
	}
	if opts.Models != nil {
		token.Models = opts.Models
	}
	if opts.ExpireAt != 0 {
		token.ExpiredAt = opts.ExpireAt
	}
	if opts.Status != 0 {
		token.Status = opts.Status
	}
	if opts.RemainQuota >= 0 {
		token.RemainQuota = opts.RemainQuota
	}
	if opts.UnlimitedQuota != nil {
		token.UnlimitedQuota = *opts.UnlimitedQuota
	}
	if opts.Subnet != nil {
		token.Subnet = strings.TrimSpace(*opts.Subnet)
	}
	if err := uc.repo.UpdateToken(ctx, token, opts); err != nil {
		return nil, err
	}
	return uc.repo.FindTokenByID(ctx, userID, tokenID)
}

// ConsumeTokenQuota deducts `amount` from the token's RemainQuota and adds it
// to UsedQuota. Unlimited keys are a no-op. When the remaining quota reaches
// zero the token is marked TokenStatusExhausted so subsequent ValidateToken
// calls reject it. This is the per-key enforcement path that was previously
// missing (review High #5): the relay gateway calls this after billing settles
// so a limited key cannot exceed its configured quota even if the user wallet
// still has balance.
func (uc *IdentityUsecase) ConsumeTokenQuota(ctx context.Context, userID, tokenID, amount int64) (int64, error) {
	if amount <= 0 {
		return 0, nil
	}
	token, err := uc.repo.FindTokenByID(ctx, userID, tokenID)
	if err != nil {
		return 0, err
	}
	if token.UnlimitedQuota {
		return -1, nil
	}
	remaining, err := uc.repo.ConsumeTokenQuota(ctx, userID, tokenID, amount)
	if err != nil {
		return 0, err
	}
	return remaining, nil
}

func (uc *IdentityUsecase) ConsumeTokenQuotaWithDedupe(ctx context.Context, userID, tokenID, amount int64, reservationID string) (int64, error) {
	if amount <= 0 {
		return 0, nil
	}
	if dedupe, ok := uc.repo.(TokenQuotaDedupeRepo); ok && strings.TrimSpace(reservationID) != "" {
		remaining, _, err := dedupe.ConsumeTokenQuotaWithDedupe(ctx, userID, tokenID, amount, reservationID)
		return remaining, err
	}
	return uc.ConsumeTokenQuota(ctx, userID, tokenID, amount)
}

func (uc *IdentityUsecase) DeleteAccessToken(ctx context.Context, userID, tokenID int64) error {
	token, err := uc.repo.FindTokenByID(ctx, userID, tokenID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(token.Name) == "" {
		return ErrTokenNotFound
	}
	return uc.repo.DeleteToken(ctx, userID, tokenID)
}

func (uc *IdentityUsecase) DeleteAccessTokenForAuth(ctx context.Context, auth *AuthSnapshot, tokenID int64) error {
	if auth == nil {
		return ErrInvalidToken
	}
	if auth.TokenID == tokenID {
		return ErrTokenInUse
	}
	return uc.DeleteAccessToken(ctx, auth.UserID, tokenID)
}

func (uc *IdentityUsecase) ListUsers(ctx context.Context, page, pageSize int32, keyword, group string, status int32) ([]*User, int64, error) {
	return uc.repo.ListUsers(ctx, page, pageSize, keyword, group, status)
}

func (uc *IdentityUsecase) CreateUser(ctx context.Context, username, displayName, email, password, group string, quota int64) (*User, error) {
	existing, _ := uc.repo.FindUserByUsername(ctx, username)
	if existing != nil {
		return nil, ErrUserExists
	}
	user := &User{
		Username:    username,
		DisplayName: displayName,
		Email:       email,
		Group:       group,
		Status:      UserStatusEnabled,
		Role:        RoleCommonUser,
	}
	if password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		user.PasswordHash = string(hash)
	}
	if err := uc.createAccount(ctx, user, false); err != nil {
		return nil, err
	}
	return user, nil
}

func (uc *IdentityUsecase) UpdateUser(ctx context.Context, userID int64, displayName, email, group string, status int32) error {
	var verify func(context.Context, IAMTx) error
	if email != "" {
		if err := uc.RequireStepUp(ctx, authorization.Credential(ctx), true); err != nil {
			return err
		}
		if uc.security != nil && (os.Getenv("IDENTITY_STEP_UP_ENABLED") == "true" || os.Getenv("IDENTITY_MFA_REQUIRE_ADMIN") == "true") {
			actor, err := uc.authenticateSession(authorization.Credential(ctx))
			if err != nil {
				return err
			}
			verify = func(ctx context.Context, tx IAMTx) error {
				operator, err := uc.iam.User(ctx, tx, actor.UserID)
				if err != nil {
					return err
				}
				if err := uc.checkSecuritySession(ctx, tx, actor, operator); err != nil {
					return err
				}
				return uc.requireStepUpTx(ctx, tx, actor, true)
			}
		}
	}
	// Owner facts for a routing change are resolved before the replayable callback.
	target := User{Group: group}
	if group != "" {
		if err := uc.bindLegacyGroup(ctx, &target); err != nil {
			return err
		}
	}
	return uc.mutateLegacyAccountChecked(ctx, userID, "account.update", []string{"display_name", "email", "group", "status"}, verify, func(user *User) error {
		if user.IsRoot() && status != UserStatusEnabled {
			return ErrIAMProtected
		}
		if displayName != "" {
			user.DisplayName = displayName
		}
		if email != "" {
			user.Email = email
		}
		if group != "" {
			user.Group = group
			user.DefaultRoutingGroupID = target.DefaultRoutingGroupID
		}
		user.Status = status
		return nil
	})
}

var (
	ErrInvalidRole           = errors.New("invalid role")
	ErrCannotChangeRootRole  = errors.New("cannot change root user role")
	ErrOperatorNotAdmin      = errors.New("operator is not an admin")
	ErrCannotChangeSelf      = errors.New("operator cannot change own role")
	ErrCannotOutrankOperator = errors.New("target role would meet or exceed operator role")
)

// SetRole updates a user's role. The new role must be one of the named
// constants (Guest/Common/Admin); promoting to root via this path is not
// allowed — the root account is only created by bootstrap. Demoting an
// existing root user is also refused so an admin cannot accidentally lock
// every operator out of the system.
//
// When operator is non-nil it MUST already be loaded from the database
// (transport layer decides where it came from — JWT, header, etc.). The
// following checks apply:
//   - operator must be admin or higher
//   - operator cannot change its own role
//   - operator must strictly outrank the target user (you cannot demote
//     someone at or above your own rank)
//   - new role must be strictly below operator's role (you cannot promote
//     someone to your own level or above)
//
// The persistent A4 runtime requires a verified, authoritative operator for
// this legacy role mutation. Nil remains a compatibility seam for explicit
// memory development/tests; credential rescue uses its dedicated usecase.
func (uc *IdentityUsecase) SetRole(ctx context.Context, operator *User, userID int64, role int32) (*User, error) {
	switch role {
	case RoleGuestUser, RoleCommonUser, RoleAdminUser:
	default:
		return nil, ErrInvalidRole
	}
	if operator != nil {
		if !operator.IsAdmin() {
			return nil, ErrOperatorNotAdmin
		}
		if operator.ID == userID {
			return nil, ErrCannotChangeSelf
		}
		if role >= operator.Role {
			return nil, ErrCannotOutrankOperator
		}
	}
	var result *User
	verify := func(ctx context.Context, tx IAMTx) error {
		if operator == nil {
			return ErrOperatorNotAdmin
		}
		authoritative, err := uc.iam.User(ctx, tx, operator.ID)
		if err != nil {
			return err
		}
		if authoritative.Status != UserStatusEnabled || !authoritative.IsAdmin() {
			return ErrOperatorNotAdmin
		}
		if role >= authoritative.Role {
			return ErrCannotOutrankOperator
		}
		operator = &authoritative
		return nil
	}
	err := uc.mutateLegacyAccountChecked(ctx, userID, "account.role", []string{"role"}, verify, func(user *User) error {
		if user.IsRoot() {
			return ErrCannotChangeRootRole
		}
		if operator != nil {
			if user.Role >= operator.Role {
				return ErrCannotOutrankOperator
			}
		}
		user.Role = role
		copy := *user
		result = &copy
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ErrCurrentPasswordRequired is returned when UpdateSelf attempts a
// sensitive change (username or password) without confirming the current
// password. This stops a stolen session token from locking out the real
// user by changing the password.
var ErrCurrentPasswordRequired = errors.New("current password is required to change username or password")

func (uc *IdentityUsecase) UpdateSelf(ctx context.Context, userID int64, username, displayName, password, currentPassword string, updateDisplayName bool) error {
	if password != "" || username != "" {
		if err := uc.RequireStepUp(ctx, authorization.Credential(ctx), false); err != nil {
			return err
		}
	}
	var passwordHash string
	if password != "" {
		h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		passwordHash = string(h)
	}
	return uc.mutateLegacyAccount(ctx, userID, "account.self.update", []string{"username", "display_name", "password"}, func(user *User) error {
		// M7: changing username or password is a sensitive mutation. Require
		// the current password (verified against the stored bcrypt hash) so a
		// stolen/unattended session cannot lock out the real owner. Display
		// name edits are cosmetic and stay session-gated only.
		sensitiveChange := (username != "" && username != user.Username) || password != ""
		if sensitiveChange {
			if currentPassword == "" {
				return ErrCurrentPasswordRequired
			}
			if user.PasswordHash == "" {
				return ErrInvalidPassword
			}
			if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(currentPassword)); err != nil {
				return ErrInvalidPassword
			}
		}
		if username != "" && username != user.Username {
			if uc.iam == nil {
				existing, err := uc.repo.FindUserByUsername(ctx, username)
				if err == nil && existing != nil && existing.ID != userID {
					return ErrUserExists
				}
				if err != nil && !errors.Is(err, ErrUserNotFound) {
					return err
				}
			} // Persistent uniqueness is enforced by the same transaction's write.
			user.Username = username
		}
		if updateDisplayName {
			user.DisplayName = displayName
		}
		if password != "" {
			if len(password) < 8 {
				return fmt.Errorf("password must be at least 8 characters")
			}
			user.PasswordHash = passwordHash
			// M6: a password change revokes all previously-issued sessions by
			// advancing the stored epoch past the PwdEpoch stamped in any
			// outstanding JWT.
			user.PasswordChangedAt = nextPasswordEpoch(user.PasswordChangedAt, uc.now())
		}
		return nil
	})
}

func (uc *IdentityUsecase) UpdateSelfEmail(ctx context.Context, userID int64, email string) error {
	if err := uc.RequireStepUp(ctx, authorization.Credential(ctx), false); err != nil {
		return err
	}
	if strings.TrimSpace(email) == "" {
		return fmt.Errorf("email is required")
	}
	return uc.mutateLegacyAccount(ctx, userID, "account.self.email", []string{"email"}, func(user *User) error { user.Email = email; return nil })
}
func (uc *IdentityUsecase) DeleteUser(ctx context.Context, userID int64) error {
	if uc.iam == nil {
		return uc.repo.DeleteUser(ctx, userID)
	}
	return uc.runtimeWrite(ctx, "account.delete", strconv.FormatInt(userID, 10), "legacy account deletion", authorization.Actor{ServiceID: "identity-legacy-account"}, func(ctx context.Context, tx IAMTx) error {
		p, err := uc.iam.Policy(ctx, tx)
		if err != nil {
			return err
		}
		if p.CheckWrite(authorization.LegacyAccountWrite, false) != nil {
			return ErrIAMCutoverBlocked
		}
		u, err := uc.iam.User(ctx, tx, userID)
		if err != nil {
			return err
		}
		if u.IsRoot() {
			return ErrIAMProtected
		}
		if err = uc.iam.DeleteAccount(ctx, tx, userID); err != nil {
			return err
		}
		return uc.iam.AdvancePolicy(ctx, tx, p.PolicyRevision, false)
	})
}
func (uc *IdentityUsecase) ResetPasswordByEmail(ctx context.Context, email, password string) error {
	mode, err := uc.AuthorizationMode(ctx)
	if err != nil {
		return err
	}
	if mode == "iam" {
		return uc.resetIAMPasswordByEmail(ctx, email, password)
	}
	proof, ok := ctx.Value(emailRecoveryKey{}).(emailRecoveryProof)
	now := uc.now()
	if !ok || proof.UserID <= 0 || email == "" || proof.Email != email || proof.VerifiedAt.After(now.Add(time.Second)) || now.Sub(proof.VerifiedAt) > time.Minute {
		return ErrInvalidToken
	}
	if len(password) < 8 || len(password) > 72 {
		return ErrInvalidPassword
	}
	user, err := uc.repo.FindUserByEmail(ctx, email)
	if err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return uc.mutateLegacyAccount(ctx, user.ID, "account.password.reset", []string{"password"}, func(u *User) error {
		if u.ID != proof.UserID || !strings.EqualFold(strings.TrimSpace(u.Email), email) || u.PasswordChangedAt != proof.PasswordEpoch {
			return ErrIAMRevisionConflict
		}
		if u.Status != UserStatusEnabled {
			return ErrUserDisabled
		}
		u.PasswordHash = string(hash)
		u.PasswordChangedAt = nextPasswordEpoch(u.PasswordChangedAt, uc.now())
		return nil
	})
}
func (uc *IdentityUsecase) InvalidateAllSessions(ctx context.Context, userID int64) error {
	return uc.mutateLegacyAccount(ctx, userID, "account.self.logout.all", []string{"password_epoch"}, func(u *User) error {
		u.PasswordChangedAt = nextPasswordEpoch(u.PasswordChangedAt, uc.now())
		return nil
	})
}

func (uc *IdentityUsecase) generateToken() string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, 32)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(letters))))
		if err != nil {
			panic("crypto/rand failed: " + err.Error())
		}
		b[i] = letters[n.Int64()]
	}
	return string(b)
}

// tokenHashSecret returns the HMAC key used to hash access-token keys. It
// prefers the dedicated TOKEN_HASH_KEY, falls back to JWT_SECRET_KEY (so
// deployments that already rotate a JWT secret get token-key rotation for
// free). Token hashing fails closed when neither key is configured.
// Rotating the secret invalidates every existing token (keys can no longer
// be looked up), which is the desired break-glass behaviour.
func tokenHashSecret() []byte {
	if v := os.Getenv("TOKEN_HASH_KEY"); v != "" {
		return []byte(v)
	}
	if v := os.Getenv("JWT_SECRET_KEY"); v != "" {
		return []byte(v)
	}
	panic("TOKEN_HASH_KEY or JWT_SECRET_KEY is required for token hashing")
}

// HashTokenKey returns the lowercase hex HMAC-SHA256 of a plaintext token
// key. HMAC is deterministic for a given key+secret, so ValidateToken can
// hash the incoming bearer token and look it up by key_hash in O(1).
func HashTokenKey(key string) string {
	mac := hmac.New(sha256.New, tokenHashSecret())
	mac.Write([]byte(key))
	return hex.EncodeToString(mac.Sum(nil))
}

// TokenDisplayPrefix returns a short, non-secret slice of a plaintext key
// (first 8 + last 4 chars) that preserves the existing masked-key display
// ("abcd****wxyz") without storing enough to authenticate.
func TokenDisplayPrefix(key string) string {
	if len(key) <= 12 {
		return key
	}
	return key[:8] + key[len(key)-4:]
}

func (uc *IdentityUsecase) generateSessionToken(user *User) (string, error) {
	if user == nil || user.ID <= 0 {
		return "", ErrUserNotFound
	}
	now := uc.now()
	claims := UserSessionClaims{
		UserID:    user.ID,
		Username:  user.Username,
		Role:      user.Role,
		TokenType: "user_session",
		// Stamp the current password epoch so the validator can reject this
		// session once the password changes / a forced logout bumps the
		// epoch (review M6).
		PwdEpoch:  user.PasswordChangedAt,
		ID:        uc.generateToken(),
		Issuer:    uc.sessionIssuer,
		Subject:   strconv.FormatInt(user.ID, 10),
		Audience:  []string{"micro-one-api-web"},
		ExpiresAt: jwt.NewNumericDate(now.Add(uc.sessionDuration)),
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(uc.sessionSecret)
}

// OAuthLogin finds or creates a user by OAuth provider identity, then returns
// a token. created reports whether this call registered a brand-new user (so
// the transport layer can grant the new-user registration reward).
func (uc *IdentityUsecase) OAuthLogin(ctx context.Context, provider, oauthID, username, email, displayName string) (user *User, token string, created bool, err error) {
	identity, err := uc.repo.FindOAuthIdentity(ctx, provider, oauthID)
	if err != nil && !errors.Is(err, ErrOAuthUserNotFound) {
		return nil, "", false, err
	}
	if identity != nil {
		user, err = uc.repo.FindUserByID(ctx, identity.UserID)
		if err != nil {
			return nil, "", false, err
		}
	}
	if user == nil {
		user, err = uc.repo.FindUserByOAuth(ctx, provider, oauthID)
	}
	if err != nil && !errors.Is(err, ErrOAuthUserNotFound) {
		return nil, "", false, err
	}

	if user == nil {
		// Create new OAuth user
		if displayName == "" {
			displayName = username
		}
		digest := sha256.Sum256([]byte(provider + ":" + oauthID))
		base := []rune(username)
		if len(base) > 19 {
			base = base[:19]
		}
		fallbackUsername := string(base) + "-" + hex.EncodeToString(digest[:6])
		existing, lookupErr := uc.repo.FindUserByUsername(ctx, username)
		if lookupErr != nil && !errors.Is(lookupErr, ErrUserNotFound) {
			return nil, "", false, lookupErr
		}
		if existing != nil {
			username = fallbackUsername
		}
		user = &User{
			Username:      username,
			DisplayName:   displayName,
			Email:         email,
			Group:         "default",
			Status:        UserStatusEnabled,
			Role:          RoleCommonUser,
			OAuthProvider: provider,
			OAuthID:       oauthID,
		}
		user.Group = registrationGroup(user.Group)
		for attempt := 0; ; attempt++ {
			err := uc.createUser(ctx, user)
			if err == nil {
				break
			}
			if !errors.Is(err, ErrUserExists) || attempt >= 2 {
				return nil, "", false, err
			}
			user.Username = string(base) + "-" + uc.generateToken()[:12]
		}
		created = true
		_, identityErr := uc.repo.FindOAuthIdentity(ctx, provider, oauthID)
		if errors.Is(identityErr, ErrOAuthUserNotFound) && uc.iam == nil {
			now := uc.now().Unix()
			if err := uc.repo.CreateOAuthIdentity(ctx, &OAuthIdentity{
				UserID:     user.ID,
				Provider:   provider,
				ProviderID: oauthID,
				CreatedAt:  now,
				UpdatedAt:  now,
			}); err != nil {
				return nil, "", false, err
			}
		} else if identityErr != nil {
			return nil, "", false, identityErr
		}
	}

	if user.Status != UserStatusEnabled {
		return nil, "", false, ErrUserDisabled
	}

	token, err = uc.completePrimaryAuthentication(ctx, user)
	if err != nil {
		return nil, "", false, err
	}
	if err = uc.attestOAuthSession(ctx, user, token); err != nil {
		return nil, "", false, err
	}

	return user, token, created, nil
}

func (uc *IdentityUsecase) BindOAuthIdentity(ctx context.Context, userID int64, provider, oauthID string) (*User, error) {
	provider = strings.TrimSpace(provider)
	oauthID = strings.TrimSpace(oauthID)
	if provider == "" || oauthID == "" {
		return nil, ErrOAuthUserNotFound
	}
	if uc.iam != nil {
		return uc.bindIAMOAuthIdentity(ctx, userID, provider, oauthID)
	}
	user, err := uc.repo.FindUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.Status != UserStatusEnabled {
		return nil, ErrUserDisabled
	}
	boundIdentity, err := uc.repo.FindOAuthIdentity(ctx, provider, oauthID)
	if err != nil && !errors.Is(err, ErrOAuthUserNotFound) {
		return nil, err
	}
	if boundIdentity != nil && boundIdentity.UserID != userID {
		return nil, ErrOAuthAlreadyBound
	}
	userProviderIdentity, err := uc.repo.FindOAuthIdentityByUserProvider(ctx, userID, provider)
	if err != nil && !errors.Is(err, ErrOAuthUserNotFound) {
		return nil, err
	}
	if userProviderIdentity != nil && userProviderIdentity.ProviderID != oauthID {
		return nil, ErrOAuthAlreadyBound
	}
	legacyUser, err := uc.repo.FindUserByOAuth(ctx, provider, oauthID)
	if err != nil && !errors.Is(err, ErrOAuthUserNotFound) {
		return nil, err
	}
	if legacyUser != nil && legacyUser.ID != userID {
		return nil, ErrOAuthAlreadyBound
	}
	if userProviderIdentity == nil {
		now := uc.now().Unix()
		if err := uc.repo.CreateOAuthIdentity(ctx, &OAuthIdentity{
			UserID:     userID,
			Provider:   provider,
			ProviderID: oauthID,
			CreatedAt:  now,
			UpdatedAt:  now,
		}); err != nil {
			return nil, err
		}
	}
	return user, nil
}

func SplitCSVPtr(input *string) []string {
	if input == nil {
		return nil
	}
	return splitCSV(*input)
}

func splitCSV(input string) []string {
	raw := strings.Split(input, ",")
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func nextPasswordEpoch(current int64, now time.Time) int64 {
	next := now.UnixMilli()
	if next <= current {
		return current + 1
	}
	return next
}

// loginRateKeys returns the per-IP and per-username rate-limit keys for a
// login attempt. Tracking both independently (review Medium #9) means:
//   - a single attacker IP is capped at maxLoginAttempts across ALL usernames
//     (password spraying from one IP);
//   - a single username is capped at maxLoginAttempts across ALL IPs
//     (credential stuffing from a botnet).
//
// When no IP is available only the username key is used (preserving the
// previous behavior so login still works behind proxies that strip it).
func loginRateKeys(username, clientIP string) (ipKey, userKey string) {
	if clientIP != "" {
		ipKey = "ip:" + clientIP
	}
	userKey = "user:" + username
	return ipKey, userKey
}

// dummyBcryptCompare performs a throwaway bcrypt comparison with a fixed hash.
// Unknown usernames hit this path so their response time matches a real
// failed login, closing the username-enumeration timing oracle (review L2).
var dummyLoginHash = func() string {
	h, _ := bcrypt.GenerateFromPassword([]byte("timing-equalization-fixed-secret"), bcrypt.DefaultCost)
	return string(h)
}()

func (uc *IdentityUsecase) dummyBcryptCompare() {
	_ = bcrypt.CompareHashAndPassword([]byte(dummyLoginHash), []byte(""))
}

// tokenSubnetAllows reports whether clientIP is permitted by the token's
// optional Subnet CIDR restriction (review M1). An empty subnet disables the
// restriction (backwards compatible). An empty clientIP is allowed only when
// no restriction is set; when a restriction exists but the caller cannot
// supply an IP, the token is rejected (fail-closed) so the field is never a
// silent no-op.
func tokenSubnetAllows(subnet, clientIP string) bool {
	subnet = strings.TrimSpace(subnet)
	if subnet == "" {
		return true
	}
	clientIP = strings.TrimSpace(clientIP)
	if clientIP == "" {
		return false
	}
	// Accept host-qualified CIDRs (e.g. "10.0.0.5/24") by extracting the network.
	_, ipNet, err := net.ParseCIDR(strings.TrimSpace(subnet))
	if err != nil {
		// Not a valid CIDR — do not silently bypass the configured restriction.
		return false
	}
	ip := net.ParseIP(clientIP)
	if ip == nil {
		return false
	}
	return ipNet.Contains(ip)
}

// SweepLoginLimiter is the periodic cleanup entry point that bounds the
// in-memory login limiter. It is safe to call from a background ticker.
func (uc *IdentityUsecase) SweepLoginLimiter() {
	uc.loginMutex.Lock()
	defer uc.loginMutex.Unlock()
	uc.sweepLoginLimiterLocked()
}
