package sessionquota

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestRedisWritebackCanRetryAfterFailedCounterWrite(t *testing.T) {
	server := miniredis.RunT(t)
	a := redis.NewClient(&redis.Options{Addr: server.Addr()})
	b := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
	ctx := context.Background()
	k, dedupe := Key("group", "session", 3), DedupeKey("group", "session", 3, "hold")
	require.NoError(t, a.Set(ctx, k, "invalid", time.Minute).Err())
	require.Error(t, Record(ctx, a, k, dedupe, 0.25, time.Minute))
	require.False(t, server.Exists(dedupe))
	require.NoError(t, a.Del(ctx, k).Err())
	require.NoError(t, Record(ctx, b, k, dedupe, 0.25, time.Minute))
	require.NoError(t, Record(ctx, a, k, dedupe, 0.25, time.Minute))
	value, err := b.Get(ctx, k).Float64()
	require.NoError(t, err)
	require.Equal(t, 0.25, value)
	require.Positive(t, server.TTL(k))
}
