package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Limiter struct {
	client *redis.Client
	rpm    int
}

func New(client *redis.Client, rpm int) *Limiter {
	return &Limiter{client: client, rpm: rpm}
}

// Allow checks whether the given API key is within the rate limit.
// Returns (allowed, remaining, error). On Redis error the caller should fail open.
func (l *Limiter) Allow(ctx context.Context, apiKey string) (bool, int, error) {
	window := time.Now().Unix() / 60
	key := fmt.Sprintf("rl:%s:%d", apiKey, window)

	pipe := l.client.Pipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, 2*time.Minute)
	if _, err := pipe.Exec(ctx); err != nil {
		return false, 0, err
	}

	count := int(incr.Val())
	if count > l.rpm {
		return false, 0, nil
	}
	return true, l.rpm - count, nil
}
