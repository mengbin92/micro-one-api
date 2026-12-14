package sessionquota

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

func Key(group, session string, accountID int64) string {
	return "subscription_account:session_window:" + scope(group, session, accountID)
}

func scope(group, session string, accountID int64) string {
	return strings.TrimSpace(group) + ":" + strings.TrimSpace(session) + ":" + strconv.FormatInt(accountID, 10)
}

var recordUsage = redis.NewScript(`
local ttl = tonumber(ARGV[2])
if not ttl or ttl < 1 or ttl ~= math.floor(ttl) then
  return redis.error_reply('invalid session window TTL')
end
if #KEYS == 2 then
  local kind = redis.call('TYPE', KEYS[2]).ok
  if kind == 'string' then return 0 end
  if kind ~= 'none' then return redis.error_reply('invalid session window dedupe key') end
end
-- A malformed counter or increment fails before any write is performed.
redis.call('INCRBYFLOAT', KEYS[1], ARGV[1])
if redis.call('PTTL', KEYS[1]) < ttl then redis.call('PEXPIRE', KEYS[1], ttl) end
if #KEYS == 2 then redis.call('SET', KEYS[2], '1', 'PX', ttl) end
return 1
`)

// DedupeKey scopes a reservation to its account and session.
func DedupeKey(group, session string, accountID int64, reservationID string) string {
	if strings.TrimSpace(reservationID) == "" {
		return ""
	}
	return "subscription_account:session_window_dedupe:" + scope(group, session, accountID) + ":" + strings.TrimSpace(reservationID)
}

func Record(ctx context.Context, client *redis.Client, key, dedupeKey string, costUSD float64, ttl time.Duration) error {
	if client == nil {
		return fmt.Errorf("session quota redis client is unavailable")
	}
	keys := []string{key}
	if dedupeKey != "" {
		keys = append(keys, dedupeKey)
	}
	return recordUsage.Run(ctx, client, keys, costUSD, ttl.Milliseconds()).Err()
}

func Writer(client *redis.Client) func(context.Context, string, string, int64, string, float64, time.Duration) error {
	return func(ctx context.Context, group, session string, accountID int64, reservationID string, amount float64, ttl time.Duration) error {
		return Record(ctx, client, Key(group, session, accountID), DedupeKey(group, session, accountID, reservationID), amount, ttl)
	}
}
