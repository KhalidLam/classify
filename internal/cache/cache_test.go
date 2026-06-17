package cache

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestCache(t *testing.T) (*Cache, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis start: %v", err)
	}
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	return NewFromClient(client, time.Hour), mr
}

func TestCacheKeyDeterminism(t *testing.T) {
	text := "Great camera, barely used"
	labels1 := []string{"electronics", "vehicles", "real_estate"}
	labels2 := []string{"real_estate", "electronics", "vehicles"}
	labels3 := []string{"vehicles", "real_estate", "electronics"}

	k1 := Key(text, labels1)
	k2 := Key(text, labels2)
	k3 := Key(text, labels3)

	if k1 != k2 || k1 != k3 {
		t.Errorf("keys differ for same labels in different orders: %q %q %q", k1, k2, k3)
	}
}

func TestCacheKeyDistinct(t *testing.T) {
	k1 := Key("text A", []string{"a", "b"})
	k2 := Key("text B", []string{"a", "b"})
	k3 := Key("text A", []string{"a", "c"})

	if k1 == k2 {
		t.Error("different texts should produce different keys")
	}
	if k1 == k3 {
		t.Error("different label sets should produce different keys")
	}
}

func TestCacheGetSetRoundtrip(t *testing.T) {
	c, mr := newTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	text := "hello world"
	labels := []string{"a", "b"}
	entry := &Entry{Label: "a", Confidence: 0.9, Provider: "openai"}

	got, err := c.Get(ctx, text, labels)
	if err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if got != nil {
		t.Fatal("expected nil on cache miss")
	}

	if err := c.Set(ctx, text, labels, entry); err != nil {
		t.Fatalf("Set error: %v", err)
	}

	got, err = c.Get(ctx, text, labels)
	if err != nil {
		t.Fatalf("Get after Set error: %v", err)
	}
	if got == nil {
		t.Fatal("expected cache hit after Set")
	}
	if got.Label != entry.Label || got.Confidence != entry.Confidence || got.Provider != entry.Provider {
		t.Errorf("got %+v, want %+v", got, entry)
	}
}

func TestCacheLabelOrderIndependentRoundtrip(t *testing.T) {
	c, mr := newTestCache(t)
	defer mr.Close()

	ctx := context.Background()
	text := "some text"
	entry := &Entry{Label: "b", Confidence: 0.8, Provider: "gemini"}

	if err := c.Set(ctx, text, []string{"a", "b", "c"}, entry); err != nil {
		t.Fatalf("Set error: %v", err)
	}

	// Get with a different label order
	got, err := c.Get(ctx, text, []string{"c", "a", "b"})
	if err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if got == nil {
		t.Fatal("expected cache hit for reordered labels")
	}
	if got.Label != entry.Label {
		t.Errorf("got label %q, want %q", got.Label, entry.Label)
	}
}
