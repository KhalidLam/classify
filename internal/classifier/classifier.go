package classifier

import (
	"context"
	"time"

	"classify/internal/cache"
	"classify/internal/metrics"
	"classify/internal/provider"
)

type Result struct {
	Label      string
	Confidence float64
	Provider   string
	Cached     bool
	LatencyMS  int64
}

type Classifier struct {
	cache    *cache.Cache
	provider provider.Provider
}

func New(c *cache.Cache, p provider.Provider) *Classifier {
	return &Classifier{cache: c, provider: p}
}

func (c *Classifier) Classify(ctx context.Context, text string, labels []string) (*Result, error) {
	start := time.Now()

	entry, err := c.cache.Get(ctx, text, labels)
	if err == nil && entry != nil {
		metrics.CacheHits.Inc()
		return &Result{
			Label:      entry.Label,
			Confidence: entry.Confidence,
			Provider:   entry.Provider,
			Cached:     true,
			LatencyMS:  time.Since(start).Milliseconds(),
		}, nil
	}
	metrics.CacheMisses.Inc()

	result, err := c.provider.Classify(ctx, text, labels)
	if err != nil {
		return nil, err
	}

	_ = c.cache.Set(ctx, text, labels, &cache.Entry{
		Label:      result.Label,
		Confidence: result.Confidence,
		Provider:   result.Provider,
	})

	return &Result{
		Label:      result.Label,
		Confidence: result.Confidence,
		Provider:   result.Provider,
		Cached:     false,
		LatencyMS:  time.Since(start).Milliseconds(),
	}, nil
}
