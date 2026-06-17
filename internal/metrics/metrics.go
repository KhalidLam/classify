package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	RequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "classify_requests_total",
		Help: "Total HTTP requests by route and status code.",
	}, []string{"route", "status"})

	RequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "classify_request_duration_seconds",
		Help:    "HTTP request duration in seconds by route and status code.",
		Buckets: prometheus.DefBuckets,
	}, []string{"route", "status"})

	CacheHits = promauto.NewCounter(prometheus.CounterOpts{
		Name: "classify_cache_hits_total",
		Help: "Total cache hits.",
	})

	CacheMisses = promauto.NewCounter(prometheus.CounterOpts{
		Name: "classify_cache_misses_total",
		Help: "Total cache misses.",
	})

	ProviderFailures = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "classify_provider_failures_total",
		Help: "Total provider call failures.",
	}, []string{"provider"})
)
