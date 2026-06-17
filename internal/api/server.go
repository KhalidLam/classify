package api

import (
	"context"
	"net/http"

	"classify/internal/classifier"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// ClassifierService is satisfied by *classifier.Classifier.
type ClassifierService interface {
	Classify(ctx context.Context, text string, labels []string) (*classifier.Result, error)
}

// CacheService is satisfied by *cache.Cache.
type CacheService interface {
	Ping(ctx context.Context) error
}

// RateLimiterService is satisfied by *ratelimit.Limiter.
type RateLimiterService interface {
	Allow(ctx context.Context, key string) (bool, int, error)
}

type Server struct {
	classifier ClassifierService
	cache      CacheService
	limiter    RateLimiterService
	apiKeys    map[string]struct{}
}

func NewServer(c ClassifierService, ca CacheService, l RateLimiterService, apiKeys []string) *Server {
	keys := make(map[string]struct{}, len(apiKeys))
	for _, k := range apiKeys {
		keys[k] = struct{}{}
	}
	return &Server{classifier: c, cache: ca, limiter: l, apiKeys: keys}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /healthz", s.logging("GET /healthz", s.recover(http.HandlerFunc(s.handleHealthz))))
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.Handle("POST /classify", s.logging("POST /classify",
		s.recover(s.auth(s.rateLimit(http.HandlerFunc(s.handleClassify))))))

	return mux
}
