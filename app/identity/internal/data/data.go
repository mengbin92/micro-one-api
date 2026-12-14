package data

import (
	"context"
	"errors"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"micro-one-api/app/identity/internal/biz"
	"micro-one-api/domain/authorization"
	"micro-one-api/platform/database/xdb"
	applogger "micro-one-api/platform/logging"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Data owns the long-lived identity clients shared by account and IAM repositories.
// IAM constructors never open a second pool.
type Data struct {
	db    *gorm.DB
	redis *redis.Client
}

type Repository struct {
	*Data
	usersByID           map[int64]*biz.User
	tokensByHash        map[string]*biz.Token
	oauthIdentities     map[string]*biz.OAuthIdentity
	nextOAuthIdentityID int64
	lastTokenID         int64
	nextUserID          int64
	systemOptions       map[string]string
	identityLock        sync.RWMutex
	publicRequests      map[string]publicRequestCount
	quotaReceipts       map[quotaReceiptKey]tokenQuotaDedupeModel
}

type userModel struct {
	DefaultRoutingGroupID int64  `gorm:"column:default_routing_group_id"`
	RoutingAccessRevision int64  `gorm:"column:routing_access_revision"`
	PublicGroupAccess     string `gorm:"column:public_group_access"`
	ID                    int64  `gorm:"column:id"`
	Username              string `gorm:"column:username;uniqueIndex"`
	DisplayName           string `gorm:"column:display_name"`
	Email                 string `gorm:"column:email"`
	Group                 string `gorm:"column:group"`
	Status                int32  `gorm:"column:status"`
	Role                  int32  `gorm:"column:role"`
	PasswordHash          string `gorm:"column:password_hash"`
	OAuthProvider         string `gorm:"column:oauth_provider;index"`
	OAuthID               string `gorm:"column:oauth_id;index"`
	Balance               int64  `gorm:"column:balance"`
	AffCode               string `gorm:"column:aff_code;uniqueIndex"`
	InviterID             int64  `gorm:"column:inviter_id;index"`
	PasswordChangedAt     int64  `gorm:"column:password_changed_at"`
}

func (userModel) TableName() string { return "users" }

type tokenModel struct {
	RoutingMode     string  `gorm:"column:routing_mode"`
	RoutingGroupID  *int64  `gorm:"column:routing_group_id"`
	RoutingRevision int64   `gorm:"column:routing_revision"`
	ID              int64   `gorm:"column:id"`
	UserID          int64   `gorm:"column:user_id"`
	Name            string  `gorm:"column:name"`
	Key             string  `gorm:"column:key"`
	KeyHash         string  `gorm:"column:key_hash"`
	Status          int32   `gorm:"column:status"`
	CreatedTime     int64   `gorm:"column:created_time"`
	AccessedTime    int64   `gorm:"column:accessed_time"`
	ExpiredTime     int64   `gorm:"column:expired_time"`
	RemainQuota     int64   `gorm:"column:remain_quota"`
	UnlimitedQuota  int32   `gorm:"column:unlimited_quota"`
	UsedQuota       int64   `gorm:"column:used_quota"`
	Models          *string `gorm:"column:models"`
	Subnet          *string `gorm:"column:subnet"`
	CreatedAt       int64   `gorm:"column:created_at"`
}

type tokenQuotaDedupeModel struct {
	ID            int64  `gorm:"column:id;primaryKey;autoIncrement"`
	ReservationID string `gorm:"column:reservation_id;uniqueIndex:uq_token_quota_dedupe"`
	UserID        int64  `gorm:"column:user_id;uniqueIndex:uq_token_quota_dedupe"`
	TokenID       int64  `gorm:"column:token_id;uniqueIndex:uq_token_quota_dedupe"`
	Amount        int64  `gorm:"column:amount"`
	Remaining     int64  `gorm:"column:remaining"`
	CreatedAt     int64  `gorm:"column:created_at"`
}

func (tokenQuotaDedupeModel) TableName() string { return "identity_token_quota_dedupe" }

func (tokenModel) TableName() string { return "tokens" }

type oauthIdentityModel struct {
	ID         int64  `gorm:"column:id"`
	UserID     int64  `gorm:"column:user_id"`
	Provider   string `gorm:"column:provider"`
	ProviderID string `gorm:"column:provider_id"`
	CreatedAt  int64  `gorm:"column:created_at"`
	UpdatedAt  int64  `gorm:"column:updated_at"`
}

func (oauthIdentityModel) TableName() string { return "user_oauth_identities" }

func NewRepositoryFromEnv(driver string, dsn ...string) (*Repository, error) {
	var dbDSN string
	if len(dsn) > 0 && dsn[0] != "" {
		dbDSN = dsn[0]
	} else {
		dbDSN = os.Getenv("IDENTITY_SQL_DSN")
		if dbDSN == "" {
			dbDSN = os.Getenv("SQL_DSN")
		}
	}
	if dbDSN == "" {
		if allowMemoryRepository() {
			return newMemoryRepository(), nil
		}
		return nil, errors.New("identity database DSN is required; set IDENTITY_SQL_DSN/SQL_DSN or IDENTITY_MEMORY_MODE=true for development")
	}
	// Schema isolation (Phase 2.4): effective schema comes from the wire
	// argument, the per-service env var, or the global DATABASE_SCHEMA fallback.
	schema := xdb.ResolveSchema("", "IDENTITY_SCHEMA", "DATABASE_SCHEMA")
	if len(dsn) > 1 && dsn[1] != "" {
		schema = dsn[1]
	}
	db, err := xdb.Open(xdb.DatabaseConfig{Driver: xdb.NormalizeDriver(driver, dbDSN), DSN: dbDSN, Schema: schema})
	if err != nil {
		return nil, err
	}
	redisAddr := os.Getenv("REDIS_ADDR")
	redisPassword := os.Getenv("REDIS_PASSWORD")
	rdb := xdb.NewRedisClient(redisAddr, redisPassword)
	if rdb != nil {
		if pingErr := rdb.Ping(context.Background()).Err(); pingErr != nil {
			_ = rdb.Close()
			rdb = nil
			applogger.Log.Warn("identity-service Redis unavailable; continuing without Redis-backed features",
				zap.String("component", "identity.data"), zap.Error(pingErr))
		}
	}
	rep := NewRepository(&Data{db: db, redis: rdb})
	// L6: hash any pre-migration plaintext keys into key_hash and truncate the
	// stored key to a display prefix, erasing plaintext from disk. Runs once;
	// subsequent boots find zero pending rows.
	rep.BackfillTokenHashes(context.Background())
	return rep, nil
}

func allowMemoryRepository() bool {
	allowed, _ := strconv.ParseBool(os.Getenv("IDENTITY_MEMORY_MODE"))
	return allowed
}

func NewRepository(d *Data) *Repository {
	if d == nil {
		d = &Data{}
	}
	return &Repository{
		Data:                d,
		usersByID:           make(map[int64]*biz.User),
		tokensByHash:        make(map[string]*biz.Token),
		oauthIdentities:     make(map[string]*biz.OAuthIdentity),
		nextOAuthIdentityID: 1,
		nextUserID:          1,
	}
}

func newMemoryRepository() *Repository { return NewRepository(&Data{}) }

func NewMemoryRepositoryForTest() *Repository {
	return newMemoryRepository()
}

func (r *Repository) FindTokenByKey(ctx context.Context, key string) (*biz.Token, error) {
	if r.db != nil {
		return r.findTokenByKeyDB(ctx, key)
	}
	return r.findTokenByKeyMemory(ctx, key)
}

func (r *Repository) FindUserByID(ctx context.Context, userID int64) (*biz.User, error) {
	if r.db != nil {
		return r.findUserByIDDB(ctx, userID)
	}
	return r.findUserByIDMemory(ctx, userID)
}

func (r *Repository) FindUserByUsername(ctx context.Context, username string) (*biz.User, error) {
	if r.db != nil {
		return r.findUserByUsernameDB(ctx, username)
	}
	r.identityLock.RLock()
	defer r.identityLock.RUnlock()
	for _, u := range r.usersByID {
		if u.Username == username {
			cloned := *u
			return &cloned, nil
		}
	}
	return nil, biz.ErrUserNotFound
}

func (r *Repository) FindUserByEmail(ctx context.Context, email string) (*biz.User, error) {
	if r.db != nil {
		return r.findUserByEmailDB(ctx, email)
	}
	r.identityLock.RLock()
	defer r.identityLock.RUnlock()
	var match *biz.User
	for _, u := range r.usersByID {
		if email != "" && strings.EqualFold(strings.TrimSpace(u.Email), strings.TrimSpace(email)) {
			if match != nil {
				return nil, biz.ErrInvalidToken
			}
			cloned := *u
			match = &cloned
		}
	}
	if match != nil {
		return match, nil
	}
	return nil, biz.ErrUserNotFound
}

func (r *Repository) FindUserByAffCode(ctx context.Context, affCode string) (*biz.User, error) {
	if r.db != nil {
		return r.findUserByAffCodeDB(ctx, affCode)
	}
	r.identityLock.RLock()
	defer r.identityLock.RUnlock()
	for _, u := range r.usersByID {
		if u.AffCode == affCode {
			cloned := *u
			return &cloned, nil
		}
	}
	return nil, biz.ErrUserNotFound
}

func (r *Repository) FindUserByOAuth(ctx context.Context, provider, oauthID string) (*biz.User, error) {
	if r.db != nil {
		return r.findUserByOAuthDB(ctx, provider, oauthID)
	}
	r.identityLock.RLock()
	defer r.identityLock.RUnlock()
	for _, u := range r.usersByID {
		if u.OAuthProvider == provider && u.OAuthID == oauthID {
			cloned := *u
			return &cloned, nil
		}
	}
	return nil, biz.ErrOAuthUserNotFound
}

func (r *Repository) FindOAuthIdentity(ctx context.Context, provider, providerID string) (*biz.OAuthIdentity, error) {
	if r.db != nil {
		return r.findOAuthIdentityDB(ctx, provider, providerID)
	}
	r.identityLock.RLock()
	defer r.identityLock.RUnlock()
	identity, ok := r.oauthIdentities[oauthIdentityKey(provider, providerID)]
	if !ok {
		return nil, biz.ErrOAuthUserNotFound
	}
	cloned := *identity
	return &cloned, nil
}

func (r *Repository) FindOAuthIdentityByUserProvider(ctx context.Context, userID int64, provider string) (*biz.OAuthIdentity, error) {
	if r.db != nil {
		return r.findOAuthIdentityByUserProviderDB(ctx, userID, provider)
	}
	r.identityLock.RLock()
	defer r.identityLock.RUnlock()
	for _, identity := range r.oauthIdentities {
		if identity.UserID == userID && identity.Provider == provider {
			cloned := *identity
			return &cloned, nil
		}
	}
	return nil, biz.ErrOAuthUserNotFound
}

func (r *Repository) CreateOAuthIdentity(ctx context.Context, identity *biz.OAuthIdentity) error {
	if r.db != nil {
		return biz.ErrIAMProtected
	} // Persistent writes require the policy-locked account usecase.
	r.identityLock.Lock()
	defer r.identityLock.Unlock()
	if r.oauthIdentities == nil {
		r.oauthIdentities = make(map[string]*biz.OAuthIdentity)
	}
	key := oauthIdentityKey(identity.Provider, identity.ProviderID)
	if _, ok := r.oauthIdentities[key]; ok {
		return biz.ErrOAuthAlreadyBound
	}
	for _, existing := range r.oauthIdentities {
		if existing.UserID == identity.UserID && existing.Provider == identity.Provider {
			return biz.ErrOAuthAlreadyBound
		}
	}
	if r.nextOAuthIdentityID <= 0 {
		r.nextOAuthIdentityID = int64(len(r.oauthIdentities) + 1)
	}
	cloned := *identity
	cloned.ID = r.nextOAuthIdentityID
	r.nextOAuthIdentityID++
	r.oauthIdentities[key] = &cloned
	identity.ID = cloned.ID
	return nil
}

func (r *Repository) CreateUser(ctx context.Context, user *biz.User) error {
	if r.db != nil {
		return biz.ErrIAMProtected
	} // Persistent writes require the policy-locked account usecase.
	r.identityLock.Lock()
	defer r.identityLock.Unlock()
	for _, existing := range r.usersByID {
		if existing.Username == user.Username || emailConflicts(existing.Email, user.Email) {
			return biz.ErrUserExists
		}
	}
	if r.nextUserID <= 0 {
		r.nextUserID = 1
		for id := range r.usersByID {
			if id >= r.nextUserID {
				r.nextUserID = id + 1
			}
		}
	}
	user.ID = r.nextUserID
	r.nextUserID++
	r.usersByID[user.ID] = new(*user)
	return nil
}

func (r *Repository) UpdateUser(ctx context.Context, user *biz.User) error {
	if r.db != nil {
		return biz.ErrIAMProtected
	} // Persistent writes require the policy-locked account usecase.
	r.identityLock.Lock()
	defer r.identityLock.Unlock()
	if _, ok := r.usersByID[user.ID]; !ok {
		return biz.ErrUserNotFound
	}
	if r.usersByID[user.ID].Email != user.Email {
		for id, existing := range r.usersByID {
			if id != user.ID && emailConflicts(existing.Email, user.Email) {
				return biz.ErrUserExists
			}
		}
	}
	r.usersByID[user.ID] = new(*user)
	return nil
}

func (r *Repository) DeleteUser(ctx context.Context, userID int64) error {
	if r.db != nil {
		return biz.ErrIAMProtected
	} // Persistent writes require the policy-locked account usecase.
	r.identityLock.Lock()
	defer r.identityLock.Unlock()
	if _, ok := r.usersByID[userID]; !ok {
		return biz.ErrUserNotFound
	}
	delete(r.usersByID, userID)
	return nil
}

func (r *Repository) IncreaseUserBalance(ctx context.Context, userID int64, amount int64) error {
	if r.db != nil {
		return r.increaseUserBalanceDB(ctx, userID, amount)
	}
	r.identityLock.Lock()
	defer r.identityLock.Unlock()
	user, ok := r.usersByID[userID]
	if !ok {
		return biz.ErrUserNotFound
	}
	user.Balance += amount
	return nil
}

// systemOptionsTables locates the shared system_options table. one-api
// semantics treat system_options as a single global table owned by the admin
// service: with schema isolation (ADMIN_SCHEMA set, or the production
// oneapi_admin convention) it lives in the admin schema; in shared-database
// deployments it sits in the service's own database. The own-schema name is
// tried first so shared deployments never touch the admin-qualified name.
func systemOptionsTables() []string {
	if schema := strings.TrimSpace(os.Getenv("ADMIN_SCHEMA")); schema != "" {
		return []string{schema + ".system_options"}
	}
	return []string{"system_options", "oneapi_admin.system_options"}
}

// GetSystemOption reads a value from the shared system_options table (owned
// by the admin service). It returns ("", nil) when the key is not configured
// so callers can fall back to their own defaults, and only errors when no
// candidate table was readable at all.
func (r *Repository) GetSystemOption(ctx context.Context, key string) (string, error) {
	if r.db == nil {
		r.identityLock.RLock()
		defer r.identityLock.RUnlock()
		return r.systemOptions[key], nil
	}
	readable := false
	var firstErr error
	for _, table := range systemOptionsTables() {
		value, err := r.getSystemOptionFrom(ctx, table, key)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		readable = true
		if value != "" {
			return value, nil
		}
	}
	if !readable && firstErr != nil {
		applogger.Log.Warn("identity: system_options unreadable; option-driven features degrade to defaults",
			zap.String("key", key), zap.Error(firstErr))
		return "", firstErr
	}
	return "", nil
}

func (r *Repository) getSystemOptionFrom(ctx context.Context, table, key string) (string, error) {
	var row struct {
		Value string `gorm:"column:option_value"`
	}
	err := r.db.WithContext(ctx).Table(table).Select("option_value").Where("option_key = ?", key).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return row.Value, nil
}

// SeedSystemOptionForTest sets a system option in the in-memory store so
// tests can exercise option-driven behavior without a database.
func (r *Repository) SeedSystemOptionForTest(key, value string) {
	r.identityLock.Lock()
	defer r.identityLock.Unlock()
	if r.systemOptions == nil {
		r.systemOptions = make(map[string]string)
	}
	r.systemOptions[key] = value
}

func (r *Repository) CreateToken(ctx context.Context, token *biz.Token) error {
	if r.db != nil {
		return r.createTokenDB(ctx, token)
	}
	r.identityLock.Lock()
	defer r.identityLock.Unlock()
	r.lastTokenID++
	token.ID = r.lastTokenID
	// L6: memory store keys by hash to mirror the DB. The DO keeps the
	// plaintext Key so CreateAccessToken can return it once to the caller.
	if token.KeyHash == "" {
		token.KeyHash = biz.HashTokenKey(token.Key)
	}
	stored := cloneMemoryToken(token)
	stored.Key = biz.TokenDisplayPrefix(token.Key)
	r.tokensByHash[token.KeyHash] = stored
	return nil
}

func (r *Repository) FindTokenByID(ctx context.Context, userID, tokenID int64) (*biz.Token, error) {
	if r.db != nil {
		return r.findTokenByIDDB(ctx, userID, tokenID)
	}
	r.identityLock.RLock()
	defer r.identityLock.RUnlock()
	for _, token := range r.tokensByHash {
		if token.ID == tokenID && token.UserID == userID {
			return cloneMemoryToken(token), nil
		}
	}
	return nil, biz.ErrTokenNotFound
}

func (r *Repository) ListTokens(ctx context.Context, userID int64, page, pageSize int32, keyword string) ([]*biz.Token, int64, error) {
	page = max(page, 1)
	if pageSize <= 0 {
		pageSize = 20
	}
	if r.db != nil {
		return r.listTokensDB(ctx, userID, page, pageSize, keyword)
	}
	r.identityLock.RLock()
	defer r.identityLock.RUnlock()
	var tokens []*biz.Token
	for _, token := range r.tokensByHash {
		if token.UserID != userID {
			continue
		}
		if strings.TrimSpace(token.Name) == "" {
			continue
		}
		if keyword != "" && !strings.Contains(token.Name, keyword) {
			continue
		}
		tokens = append(tokens, cloneMemoryToken(token))
	}
	total := int64(len(tokens))
	start := (int64(page) - 1) * int64(pageSize)
	if start >= total {
		return []*biz.Token{}, total, nil
	}
	sort.Slice(tokens, func(i, j int) bool { return tokens[i].ID > tokens[j].ID })
	end := min(start+int64(pageSize), total)
	return tokens[start:end], total, nil
}

func (r *Repository) UpdateToken(ctx context.Context, token *biz.Token, opts biz.UpdateAccessTokenOptions) error {
	if r.db != nil {
		return r.updateTokenDB(ctx, token, opts)
	}
	r.identityLock.Lock()
	defer r.identityLock.Unlock()
	for _, existing := range r.tokensByHash {
		if existing.ID == token.ID && existing.UserID == token.UserID {
			if opts.Name != "" {
				existing.Name = token.Name
			}
			if opts.Status != 0 {
				existing.Status = token.Status
			}
			if opts.ExpireAt != 0 {
				existing.ExpiredAt = token.ExpiredAt
			}
			if opts.RemainQuota >= 0 {
				existing.RemainQuota = token.RemainQuota
			}
			if opts.UnlimitedQuota != nil {
				existing.UnlimitedQuota = token.UnlimitedQuota
			}
			if opts.Models != nil {
				existing.Models = append([]string(nil), token.Models...)
			}
			if opts.Subnet != nil {
				existing.Subnet = token.Subnet
			}
			return nil
		}
	}
	return biz.ErrTokenNotFound
}

// ConsumeTokenQuota settles usage without a reservation ID for legacy callers.
func (r *Repository) ConsumeTokenQuota(ctx context.Context, userID, tokenID, amount int64) (int64, error) {
	if r.db != nil {
		return r.consumeTokenQuotaDB(ctx, userID, tokenID, amount)
	}
	remaining, _, err := r.consumeTokenQuotaMemory(userID, tokenID, amount, "")
	return remaining, err
}

type quotaReceiptKey struct {
	userID, tokenID int64
	reservationID   string
}

func (receipt tokenQuotaDedupeModel) replay(amount int64) (int64, error) {
	if receipt.Amount != amount {
		return 0, biz.ErrQuotaReceiptConflict
	}
	return receipt.Remaining, nil
}

func (r *Repository) consumeTokenQuotaMemory(userID, tokenID, amount int64, reservationID string) (int64, bool, error) {
	r.identityLock.Lock()
	defer r.identityLock.Unlock()
	key := quotaReceiptKey{userID, tokenID, reservationID}
	if receipt, ok := r.quotaReceipts[key]; ok {
		remaining, err := receipt.replay(amount)
		return remaining, false, err
	}
	for _, token := range r.tokensByHash {
		if token.ID != tokenID || token.UserID != userID {
			continue
		}
		remaining := int64(-1)
		if !token.UnlimitedQuota {
			consumed := min(amount, token.RemainQuota)
			token.RemainQuota -= consumed
			token.UsedQuota += consumed
			if token.RemainQuota == 0 {
				token.Status = biz.TokenStatusExhausted
			}
			remaining = token.RemainQuota
		}
		if reservationID != "" {
			if r.quotaReceipts == nil {
				r.quotaReceipts = make(map[quotaReceiptKey]tokenQuotaDedupeModel)
			}
			r.quotaReceipts[key] = tokenQuotaDedupeModel{Amount: amount, Remaining: remaining}
		}
		return remaining, true, nil
	}
	return 0, false, biz.ErrTokenNotFound
}

// ConsumeTokenQuotaWithDedupe applies a quota decrement once per billing
// reservation. The claim and token update share one transaction so a lost RPC
// response can be retried without charging the key twice.
func (r *Repository) ConsumeTokenQuotaWithDedupe(ctx context.Context, userID, tokenID, amount int64, reservationID string) (int64, bool, error) {
	if strings.TrimSpace(reservationID) == "" {
		remaining, err := r.ConsumeTokenQuota(ctx, userID, tokenID, amount)
		return remaining, err == nil, err
	}
	if r.db == nil {
		return r.consumeTokenQuotaMemory(userID, tokenID, amount, reservationID)
	}
	var remaining int64
	applied := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize all settlements and quota-mode edits on this token before
		// checking the reservation, including its first unlimited settlement.
		var token tokenModel
		tokenErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", tokenID, userID).First(&token).Error
		if tokenErr != nil && !errors.Is(tokenErr, gorm.ErrRecordNotFound) {
			return tokenErr
		}
		// An immutable receipt can outlive its token if the delivery ACK was lost.
		var existing tokenQuotaDedupeModel
		findErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("reservation_id = ? AND user_id = ? AND token_id = ?", reservationID, userID, tokenID).
			First(&existing).Error
		if findErr == nil {
			var replayErr error
			remaining, replayErr = existing.replay(amount)
			return replayErr
		}
		if !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return findErr
		}
		if tokenErr != nil {
			return biz.ErrTokenNotFound
		}
		remaining = -1
		if token.UnlimitedQuota == 0 {
			consumed := min(amount, token.RemainQuota)
			remaining = token.RemainQuota - consumed
			if err := tx.Model(&token).Updates(map[string]any{"remain_quota": remaining, "used_quota": gorm.Expr("used_quota + ?", consumed), "status": gorm.Expr("CASE WHEN ? = 0 THEN ? ELSE status END", remaining, biz.TokenStatusExhausted)}).Error; err != nil {
				return err
			}
		}
		claim := tokenQuotaDedupeModel{ReservationID: reservationID, UserID: userID, TokenID: tokenID, Amount: amount, Remaining: remaining, CreatedAt: time.Now().Unix()}
		if err := tx.Create(&claim).Error; err != nil {
			return err
		}
		applied = true
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	return remaining, applied, nil
}

func (r *Repository) DeleteToken(ctx context.Context, userID, tokenID int64) error {
	if r.db != nil {
		return r.deleteTokenDB(ctx, userID, tokenID)
	}
	r.identityLock.Lock()
	defer r.identityLock.Unlock()
	for key, token := range r.tokensByHash {
		if token.ID == tokenID && token.UserID == userID {
			delete(r.tokensByHash, key)
			return nil
		}
	}
	return biz.ErrTokenNotFound
}

func (r *Repository) ListUsers(ctx context.Context, page, pageSize int32, keyword, group string, status int32) ([]*biz.User, int64, error) {
	page = max(page, 1)
	if pageSize <= 0 {
		pageSize = 20
	}
	if r.db != nil {
		return r.listUsersDB(ctx, page, pageSize, keyword, group, status)
	}
	if _, scoped := authorization.QueryScopeFromContext(ctx, "identity.user.list"); scoped {
		return nil, 0, biz.ErrIAMDependencyUnavailable
	}
	r.identityLock.RLock()
	defer r.identityLock.RUnlock()
	var users []*biz.User
	for _, u := range r.usersByID {
		if keyword != "" && !strings.Contains(u.Username, keyword) {
			continue
		}
		if group != "" && u.Group != group {
			continue
		}
		if status != 0 && u.Status != status {
			continue
		}
		cloned := *u
		users = append(users, &cloned)
	}
	total := int64(len(users))
	start := (int64(page) - 1) * int64(pageSize)
	if start >= total {
		return []*biz.User{}, total, nil
	}
	sort.Slice(users, func(i, j int) bool { return users[i].ID > users[j].ID })
	end := min(start+int64(pageSize), total)
	return users[start:end], total, nil
}

func (r *Repository) findTokenByKeyDB(ctx context.Context, key string) (*biz.Token, error) {
	hash := biz.HashTokenKey(key)
	var model tokenModel
	if err := r.db.WithContext(ctx).Where("key_hash = ?", hash).First(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, biz.ErrTokenNotFound
		}
		return nil, err
	}
	return tokenModelToBiz(model), nil
}

func (r *Repository) findTokenByIDDB(ctx context.Context, userID, tokenID int64) (*biz.Token, error) {
	var model tokenModel
	if err := r.db.WithContext(ctx).Where("id = ? AND user_id = ?", tokenID, userID).First(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, biz.ErrTokenNotFound
		}
		return nil, err
	}
	return tokenModelToBiz(model), nil
}

func (r *Repository) findUserByIDDB(ctx context.Context, userID int64) (*biz.User, error) {
	var model userModel
	if err := r.db.WithContext(ctx).Where("id = ?", userID).First(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, biz.ErrUserNotFound
		}
		return nil, err
	}
	return userModelToBiz(model), nil
}

func (r *Repository) findUserByUsernameDB(ctx context.Context, username string) (*biz.User, error) {
	var model userModel
	if err := r.db.WithContext(ctx).Where("username = ?", username).First(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, biz.ErrUserNotFound
		}
		return nil, err
	}
	return userModelToBiz(model), nil
}

func (r *Repository) findUserByEmailDB(ctx context.Context, email string) (*biz.User, error) {
	if strings.TrimSpace(email) == "" {
		return nil, biz.ErrUserNotFound
	}
	var models []userModel
	if err := r.db.WithContext(ctx).Where("LOWER(TRIM(email)) = ?", strings.ToLower(strings.TrimSpace(email))).Limit(2).Find(&models).Error; err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return nil, biz.ErrUserNotFound
	}
	if len(models) != 1 {
		return nil, biz.ErrInvalidToken
	}
	return userModelToBiz(models[0]), nil
}

func (r *Repository) findUserByAffCodeDB(ctx context.Context, affCode string) (*biz.User, error) {
	var model userModel
	if err := r.db.WithContext(ctx).Where("aff_code = ?", affCode).First(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, biz.ErrUserNotFound
		}
		return nil, err
	}
	return userModelToBiz(model), nil
}

func (r *Repository) findUserByOAuthDB(ctx context.Context, provider, oauthID string) (*biz.User, error) {
	var model userModel
	if err := r.db.WithContext(ctx).Where("oauth_provider = ? AND oauth_id = ?", provider, oauthID).First(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, biz.ErrOAuthUserNotFound
		}
		return nil, err
	}
	return userModelToBiz(model), nil
}

func (r *Repository) findOAuthIdentityDB(ctx context.Context, provider, providerID string) (*biz.OAuthIdentity, error) {
	var model oauthIdentityModel
	if err := r.db.WithContext(ctx).Where("provider = ? AND provider_id = ?", provider, providerID).First(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, biz.ErrOAuthUserNotFound
		}
		return nil, err
	}
	return oauthIdentityModelToBiz(model), nil
}

func (r *Repository) findOAuthIdentityByUserProviderDB(ctx context.Context, userID int64, provider string) (*biz.OAuthIdentity, error) {
	var model oauthIdentityModel
	if err := r.db.WithContext(ctx).Where("user_id = ? AND provider = ?", userID, provider).First(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, biz.ErrOAuthUserNotFound
		}
		return nil, err
	}
	return oauthIdentityModelToBiz(model), nil
}

func (r *Repository) createOAuthIdentityDB(ctx context.Context, identity *biz.OAuthIdentity) error {
	model := oauthIdentityModel{
		UserID:     identity.UserID,
		Provider:   identity.Provider,
		ProviderID: identity.ProviderID,
		CreatedAt:  identity.CreatedAt,
		UpdatedAt:  identity.UpdatedAt,
	}
	if err := r.db.WithContext(ctx).Create(&model).Error; err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			return biz.ErrOAuthAlreadyBound
		}
		return err
	}
	identity.ID = model.ID
	return nil
}

func (r *Repository) createUserDB(ctx context.Context, user *biz.User) error {
	model := userModel{
		Username:          user.Username,
		DisplayName:       user.DisplayName,
		Email:             user.Email,
		Group:             user.Group,
		Status:            user.Status,
		Role:              user.Role,
		PasswordHash:      user.PasswordHash,
		OAuthProvider:     user.OAuthProvider,
		OAuthID:           user.OAuthID,
		Balance:           user.Balance,
		AffCode:           user.AffCode,
		InviterID:         user.InviterID,
		PasswordChangedAt: user.PasswordChangedAt,
	}
	if biz.RoutingV2Enabled() {
		return r.createRoutingUserDB(ctx, user, &model)
	}
	if err := r.db.WithContext(ctx).Omit("DefaultRoutingGroupID", "RoutingAccessRevision", "PublicGroupAccess").Create(&model).Error; err != nil {
		return err
	}
	user.ID = model.ID
	return nil
}

func (r *Repository) increaseUserBalanceDB(ctx context.Context, userID int64, amount int64) error {
	result := r.db.WithContext(ctx).Model(&userModel{}).
		Where("id = ?", userID).
		Update("balance", gorm.Expr("balance + ?", amount))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return biz.ErrUserNotFound
	}
	return nil
}

func (r *Repository) createTokenDB(ctx context.Context, token *biz.Token) error {
	// L6: store only a non-secret display prefix in the `key` column and the
	// HMAC hash in `key_hash` (indexed). The plaintext key never reaches disk;
	// the prefix preserves the masked-key UI ("abcd****wxyz").
	model := tokenModel{
		RoutingMode: token.RoutingMode, RoutingRevision: token.RoutingRevision,
		UserID:         token.UserID,
		Name:           token.Name,
		Key:            biz.TokenDisplayPrefix(token.Key),
		KeyHash:        token.KeyHash,
		Status:         token.Status,
		ExpiredTime:    token.ExpiredAt,
		RemainQuota:    token.RemainQuota,
		UnlimitedQuota: boolInt(token.UnlimitedQuota),
		UsedQuota:      token.UsedQuota,
		Models:         new(strings.Join(token.Models, ",")),
		Subnet:         new(token.Subnet),
		CreatedAt:      token.CreatedAt,
		CreatedTime:    token.CreatedAt,
		AccessedTime:   token.AccessedAt,
	}
	if token.RoutingGroupID > 0 {
		model.RoutingGroupID = &token.RoutingGroupID
	}
	query := r.db.WithContext(ctx)
	if !biz.RoutingV2Enabled() {
		query = query.Omit("RoutingMode", "RoutingGroupID", "RoutingRevision")
	}
	ordered := biz.RoutingV2Enabled() && token.RoutingMode == "ordered" && len(token.RoutingGroupIDs) > 0
	if ordered {
		// Token row and its ordered candidate list commit atomically.
		if err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&model).Error; err != nil {
				return err
			}
			return replaceTokenGroupOrders(tx, model.ID, token.RoutingGroupIDs)
		}); err != nil {
			return err
		}
	} else if err := query.Create(&model).Error; err != nil {
		return err
	}
	token.ID = model.ID
	return nil
}

func (r *Repository) listTokensDB(ctx context.Context, userID int64, page, pageSize int32, keyword string) ([]*biz.Token, int64, error) {
	var models []tokenModel
	query := r.db.WithContext(ctx).Model(&tokenModel{}).Where("user_id = ? AND TRIM(COALESCE(name, '')) <> ''", userID)
	if keyword != "" {
		like := "%" + escapeLike(keyword) + "%"
		// L6: key is now a hashed column, so keyword search is name-only.
		query = query.Where("name LIKE ? ESCAPE '!'", like)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset := (int64(page) - 1) * int64(pageSize)
	if offset >= total {
		return []*biz.Token{}, total, nil
	}
	if err := query.Order("id DESC").Offset(int(offset)).Limit(int(pageSize)).Find(&models).Error; err != nil {
		return nil, 0, err
	}
	tokens := make([]*biz.Token, len(models))
	for i, model := range models {
		tokens[i] = tokenModelToBiz(model)
	}
	return tokens, total, nil
}

func (r *Repository) updateTokenDB(ctx context.Context, token *biz.Token, opts biz.UpdateAccessTokenOptions) error {
	updates := map[string]any{}
	if opts.Name != "" {
		updates["name"] = token.Name
	}
	if opts.Status != 0 {
		updates["status"] = token.Status
	}
	if opts.ExpireAt != 0 {
		updates["expired_time"] = token.ExpiredAt
	}
	if opts.RemainQuota >= 0 {
		updates["remain_quota"] = token.RemainQuota
	}
	if opts.UnlimitedQuota != nil {
		updates["unlimited_quota"] = boolInt(token.UnlimitedQuota)
	}
	if opts.Models != nil {
		updates["models"] = strings.Join(token.Models, ",")
	}
	if opts.Subnet != nil {
		updates["subnet"] = token.Subnet
	}
	return r.db.WithContext(ctx).Model(&tokenModel{}).
		Where("id = ? AND user_id = ?", token.ID, token.UserID).
		Updates(updates).Error
}

func (r *Repository) deleteTokenDB(ctx context.Context, userID, tokenID int64) error {
	result := r.db.WithContext(ctx).Where("id = ? AND user_id = ?", tokenID, userID).Delete(&tokenModel{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return biz.ErrTokenNotFound
	}
	return nil
}

// consumeTokenQuotaDB uses a single conditional update on all three dialects.
func (r *Repository) consumeTokenQuotaDB(ctx context.Context, userID, tokenID, amount int64) (int64, error) {
	// Keep used_quota first and remain_quota last. MySQL evaluates UPDATE
	// assignments left-to-right, while PostgreSQL and SQLite use the original
	// row for every expression; this order is correct on all three dialects.
	result := r.db.WithContext(ctx).Exec(
		"UPDATE tokens SET "+
			"used_quota = used_quota + CASE WHEN remain_quota < ? THEN remain_quota ELSE ? END, "+
			"status = CASE WHEN remain_quota <= ? THEN ? ELSE status END, "+
			"remain_quota = CASE WHEN remain_quota <= ? THEN 0 ELSE remain_quota - ? END "+
			"WHERE id = ? AND user_id = ? AND unlimited_quota = ? AND remain_quota > 0",
		amount, amount, amount, biz.TokenStatusExhausted, amount, amount,
		tokenID, userID, 0,
	)
	if result.Error != nil {
		return 0, result.Error
	}

	var model tokenModel
	if err := r.db.WithContext(ctx).
		Select("remain_quota", "unlimited_quota").
		Where("id = ? AND user_id = ?", tokenID, userID).
		First(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, biz.ErrTokenNotFound
		}
		return 0, err
	}
	if model.UnlimitedQuota != 0 {
		return -1, nil
	}
	return model.RemainQuota, nil
}

func tokenModelToBiz(model tokenModel) *biz.Token {
	var groupID int64
	if model.RoutingGroupID != nil {
		groupID = *model.RoutingGroupID
	}
	return &biz.Token{
		RoutingMode: model.RoutingMode, RoutingGroupID: groupID, RoutingRevision: model.RoutingRevision,
		ID:             model.ID,
		UserID:         model.UserID,
		Name:           model.Name,
		Key:            model.Key,
		KeyHash:        model.KeyHash,
		Status:         model.Status,
		ExpiredAt:      model.ExpiredTime,
		RemainQuota:    model.RemainQuota,
		UnlimitedQuota: model.UnlimitedQuota != 0,
		UsedQuota:      model.UsedQuota,
		AccessedAt:     firstNonZero(model.AccessedTime, model.CreatedAt, model.CreatedTime),
		Subnet:         stringPtrValue(model.Subnet),
		Models:         biz.SplitCSVPtr(model.Models),
		CreatedAt:      firstNonZero(model.CreatedTime, model.CreatedAt),
	}
}

func firstNonZero(values ...int64) int64 {
	for _, value := range values {
		if value != 0 {
			return value
		}
	}
	return 0
}

func stringPtrValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func userModelToBiz(model userModel) *biz.User {
	return &biz.User{
		DefaultRoutingGroupID: model.DefaultRoutingGroupID,
		RoutingAccessRevision: model.RoutingAccessRevision,
		PublicGroupAccess:     model.PublicGroupAccess,
		ID:                    model.ID,
		Username:              model.Username,
		DisplayName:           model.DisplayName,
		Email:                 model.Email,
		Group:                 model.Group,
		Status:                model.Status,
		Role:                  model.Role,
		PasswordHash:          model.PasswordHash,
		OAuthProvider:         model.OAuthProvider,
		OAuthID:               model.OAuthID,
		Balance:               model.Balance,
		AffCode:               model.AffCode,
		InviterID:             model.InviterID,
		PasswordChangedAt:     model.PasswordChangedAt,
	}
}

func oauthIdentityKey(provider, providerID string) string {
	return provider + ":" + providerID
}

func oauthIdentityModelToBiz(model oauthIdentityModel) *biz.OAuthIdentity {
	return &biz.OAuthIdentity{
		ID:         model.ID,
		UserID:     model.UserID,
		Provider:   model.Provider,
		ProviderID: model.ProviderID,
		CreatedAt:  model.CreatedAt,
		UpdatedAt:  model.UpdatedAt,
	}
}

func (r *Repository) listUsersDB(ctx context.Context, page, pageSize int32, keyword, group string, status int32) ([]*biz.User, int64, error) {
	var models []userModel
	query := r.db.WithContext(ctx).Model(&userModel{})
	var scopeErr error
	query, scopeErr = userScopeQuery(ctx, query)
	if scopeErr != nil {
		return nil, 0, scopeErr
	}

	if keyword != "" {
		query = query.Where("username LIKE ? ESCAPE '!'", "%"+escapeLike(keyword)+"%")
	}
	if group != "" {
		query = query.Where(clause.Eq{Column: "group", Value: group})
	}
	if status != 0 {
		query = query.Where("status = ?", status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset := (int64(page) - 1) * int64(pageSize)
	if offset >= total {
		return []*biz.User{}, total, nil
	}
	if err := query.Order("id DESC").Offset(int(offset)).Limit(int(pageSize)).Find(&models).Error; err != nil {
		return nil, 0, err
	}
	users := make([]*biz.User, len(models))
	for i, m := range models {
		users[i] = &biz.User{
			ID:          m.ID,
			Username:    m.Username,
			DisplayName: m.DisplayName,
			Email:       m.Email,
			Group:       m.Group,
			Status:      m.Status,
			Role:        m.Role,
			Balance:     m.Balance,
			AffCode:     m.AffCode,
			InviterID:   m.InviterID,
		}
	}
	return users, total, nil
}

func (r *Repository) CountUsers(ctx context.Context) (int64, error) {
	if r.db != nil {
		var total int64
		if err := r.db.WithContext(ctx).Model(&userModel{}).Count(&total).Error; err != nil {
			return 0, err
		}
		return total, nil
	}
	r.identityLock.RLock()
	defer r.identityLock.RUnlock()
	return int64(len(r.usersByID)), nil
}

//go:fix inline
func strPtr(s string) *string { return new(s) }

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, "!", "!!")
	s = strings.ReplaceAll(s, "%", "!%")
	s = strings.ReplaceAll(s, "_", "!_")
	return s
}

func cloneMemoryToken(token *biz.Token) *biz.Token {
	copy := *token
	copy.Models = slices.Clone(token.Models)
	copy.RoutingGroupIDs = slices.Clone(token.RoutingGroupIDs)
	return &copy
}

func (r *Repository) findTokenByKeyMemory(_ context.Context, key string) (*biz.Token, error) {
	r.identityLock.RLock()
	defer r.identityLock.RUnlock()
	token, ok := r.tokensByHash[biz.HashTokenKey(key)]
	if !ok {
		return nil, biz.ErrTokenNotFound
	}
	return cloneMemoryToken(token), nil
}

func (r *Repository) findUserByIDMemory(_ context.Context, userID int64) (*biz.User, error) {
	r.identityLock.RLock()
	defer r.identityLock.RUnlock()
	user, ok := r.usersByID[userID]
	if !ok {
		return nil, biz.ErrUserNotFound
	}
	cloned := *user
	return &cloned, nil
}

// BackfillTokenHashes migrates pre-L6 token rows: rows whose key_hash is empty
// still hold the full plaintext key (from before the hashing change). It hashes
// each such row's key into key_hash and truncates the key column to a short
// display prefix, so the plaintext is erased from disk. Idempotent — rows with
// a non-empty key_hash are left alone. Runs once at DB-backed Repository init.
// Errors are logged but non-fatal: the app still starts; un-hashed rows simply
// cannot authenticate (their key_hash is empty, so FindTokenByKey misses) until
// the next successful boot.
func (r *Repository) BackfillTokenHashes(ctx context.Context) {
	if r.db == nil {
		return
	}
	var pending []tokenModel
	if err := r.db.WithContext(ctx).Where("key_hash = ''").Find(&pending).Error; err != nil {
		applogger.Log.Warn("identity-L6 backfill: failed to scan rows with empty key_hash",
			zap.String("component", "identity.data"), zap.Error(err))
		return
	}
	if len(pending) == 0 {
		return
	}
	migrated := 0
	for _, m := range pending {
		hash := biz.HashTokenKey(m.Key)
		if err := r.db.WithContext(ctx).Model(&tokenModel{}).Where("id = ?", m.ID).
			Updates(map[string]any{
				"key_hash": hash,
				"key":      biz.TokenDisplayPrefix(m.Key),
			}).Error; err != nil {
			applogger.Log.Warn("identity-L6 backfill: failed to hash a row",
				zap.Int64("token_id", m.ID), zap.Error(err))
			continue
		}
		migrated++
	}
	applogger.Log.Info("identity-L6 backfill: hashed access-token keys",
		zap.String("component", "identity.data"),
		zap.Int("migrated", migrated), zap.Int("total", len(pending)))
}

// All supported schemas persist this flag as an integer, including PostgreSQL.
func boolInt(v bool) int32 {
	if v {
		return 1
	}
	return 0
}
