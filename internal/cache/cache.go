package cache

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

type Cache struct {
	client *redis.Client
	ttl    time.Duration
}

type Entry struct {
	Label      string  `json:"label"`
	Confidence float64 `json:"confidence"`
	Provider   string  `json:"provider"`
}

func New(redisURL string, ttl time.Duration) (*Cache, error) {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("invalid redis URL: %w", err)
	}
	return &Cache{client: redis.NewClient(opts), ttl: ttl}, nil
}

func NewFromClient(client *redis.Client, ttl time.Duration) *Cache {
	return &Cache{client: client, ttl: ttl}
}

func (c *Cache) Get(ctx context.Context, text string, labels []string) (*Entry, error) {
	key := Key(text, labels)
	val, err := c.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entry Entry
	if err := json.Unmarshal([]byte(val), &entry); err != nil {
		return nil, err
	}
	return &entry, nil
}

func (c *Cache) Set(ctx context.Context, text string, labels []string, entry *Entry) error {
	key := Key(text, labels)
	val, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, key, string(val), c.ttl).Err()
}

func (c *Cache) Ping(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}

// Key builds a deterministic cache key: sha256(text + sorted labels).
// Label order does not affect the key.
func Key(text string, labels []string) string {
	sorted := make([]string, len(labels))
	copy(sorted, labels)
	sort.Strings(sorted)
	raw := fmt.Sprintf("%s\x00%s", text, strings.Join(sorted, "\x00"))
	sum := sha256.Sum256([]byte(raw))
	return fmt.Sprintf("classify:v1:%x", sum)
}
