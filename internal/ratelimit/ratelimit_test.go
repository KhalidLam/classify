package ratelimit

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestLimiter(t *testing.T, rpm int) (*Limiter, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis start: %v", err)
	}
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	return New(client, rpm), mr
}

func TestLimiterAllowsThenBlocks(t *testing.T) {
	const rpm = 5
	limiter, mr := newTestLimiter(t, rpm)
	defer mr.Close()

	ctx := context.Background()
	const apiKey = "test-key-abc"

	for i := 0; i < rpm; i++ {
		allowed, _, err := limiter.Allow(ctx, apiKey)
		if err != nil {
			t.Fatalf("Allow error on request %d: %v", i+1, err)
		}
		if !allowed {
			t.Fatalf("request %d should be allowed (within limit %d)", i+1, rpm)
		}
	}

	// Next request must be blocked
	allowed, _, err := limiter.Allow(ctx, apiKey)
	if err != nil {
		t.Fatalf("Allow error on blocking request: %v", err)
	}
	if allowed {
		t.Errorf("request %d should be blocked (over limit %d)", rpm+1, rpm)
	}
}

func TestLimiterPerKeyIsolation(t *testing.T) {
	const rpm = 3
	limiter, mr := newTestLimiter(t, rpm)
	defer mr.Close()

	ctx := context.Background()

	// Exhaust key-A
	for i := 0; i < rpm; i++ {
		limiter.Allow(ctx, "key-A") //nolint:errcheck
	}
	if allowed, _, _ := limiter.Allow(ctx, "key-A"); allowed {
		t.Error("key-A should be blocked")
	}

	// key-B should still be allowed
	if allowed, _, _ := limiter.Allow(ctx, "key-B"); !allowed {
		t.Error("key-B should be allowed (independent window)")
	}
}

func TestLimiterRemainingDecreases(t *testing.T) {
	limiter, mr := newTestLimiter(t, 10)
	defer mr.Close()

	ctx := context.Background()
	_, rem1, _ := limiter.Allow(ctx, "key")
	_, rem2, _ := limiter.Allow(ctx, "key")

	if rem2 >= rem1 {
		t.Errorf("remaining should decrease: first=%d second=%d", rem1, rem2)
	}
}
