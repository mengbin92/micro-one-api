package data

import (
	"context"
	"errors"
	"github.com/redis/go-redis/v9"
	"micro-one-api/domain/requesttrace"
	"micro-one-api/internal/biz"
	"micro-one-api/platform/metrics"
	"strconv"
	"sync/atomic"
	"time"
)

const accountRPMKeyPrefix = "subscription_account:rpm:"
const userRPMKeyPrefix = "user:rpm:"

const (
	accountRPMRedisTimeout = 3 * time.Second
	accountRPMWindow       = time.Minute
)

const redisAcquireRPMScript = `
redis.call("ZREMRANGEBYSCORE", KEYS[1], "-inf", ARGV[1])
local current = redis.call("ZCARD", KEYS[1])
if current >= tonumber(ARGV[2]) then
	return 0
end
redis.call("ZADD", KEYS[1], ARGV[3], ARGV[4])
redis.call("PEXPIRE", KEYS[1], ARGV[5])
return 1
`

type accountRPMRedis interface {
	Eval(ctx context.Context, script string, keys []string, args ...any) *redis.Cmd
}

type RedisAccountRPMLimiter struct {
	rdb       accountRPMRedis
	fallback  *biz.MemoryAccountRPMLimiter
	keyPrefix string
	timeout   time.Duration
	window    time.Duration
	instance  string
	nextID    atomic.Uint64
}

// Fail-open trade-off (code-review H11/M8): like the concurrency limiter, a
// Redis failure degrades to the per-replica memory budget, so the global RPM
// cap becomes N × limit during an outage. Pinned by
// TestRedisAccountRPMLimiter_MultiReplicaFailOpenExceedsCap.

func NewRedisAccountRPMLimiter(rdb *redis.Client) *RedisAccountRPMLimiter {
	if rdb == nil {
		return nil
	}
	return newRedisRPMLimiter(rdb, accountRPMKeyPrefix, "")
}

func newRedisAccountRPMLimiter(rdb accountRPMRedis, instance string) *RedisAccountRPMLimiter {
	return newRedisRPMLimiter(rdb, accountRPMKeyPrefix, instance)
}

func NewRedisUserRPMLimiter(rdb *redis.Client) *RedisAccountRPMLimiter {
	if rdb == nil {
		return nil
	}
	return newRedisRPMLimiter(rdb, userRPMKeyPrefix, "")
}

func newRedisRPMLimiter(rdb accountRPMRedis, keyPrefix, instance string) *RedisAccountRPMLimiter {
	if instance == "" {
		instance = strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	if keyPrefix == "" {
		keyPrefix = accountRPMKeyPrefix
	}
	return &RedisAccountRPMLimiter{
		rdb:       rdb,
		fallback:  biz.NewAccountRPMLimiter(),
		keyPrefix: keyPrefix,
		timeout:   accountRPMRedisTimeout,
		window:    accountRPMWindow,
		instance:  instance,
	}
}

func (l *RedisAccountRPMLimiter) TryAcquire(ctx context.Context, accountID int64, limit int32) (admitted bool) {
	ctx, endTiming := requesttrace.Phase(ctx, "admission.check")
	defer func() {
		if admitted {
			endTiming(nil)
		} else {
			endTiming(errors.New("rejected"))
		}
	}()
	if l == nil || l.rdb == nil {
		return true
	}
	if limit <= 0 || accountID <= 0 {
		return true
	}
	now := time.Now()
	cutoff := now.Add(-l.window).UnixMilli()
	member := l.instance + ":" + strconv.FormatInt(accountID, 10) + ":" + strconv.FormatUint(l.nextID.Add(1), 10)
	rCtx, cancel := context.WithTimeout(ctx, l.timeout)
	defer cancel()
	granted, err := l.rdb.Eval(
		rCtx,
		redisAcquireRPMScript,
		[]string{l.key(accountID)},
		cutoff,
		limit,
		now.UnixMilli(),
		member,
		int64(l.window/time.Millisecond),
	).Int64()
	if err != nil {
		metrics.RelayAccountRPMFallbackTotal.WithLabelValues("acquire_error").Inc()
		return l.fallback.TryAcquire(ctx, accountID, limit)
	}
	return granted != 0
}

func (l *RedisAccountRPMLimiter) key(accountID int64) string {
	return l.keyPrefix + strconv.FormatInt(accountID, 10)
}

var _ biz.AccountRPMLimiter = (*RedisAccountRPMLimiter)(nil)
