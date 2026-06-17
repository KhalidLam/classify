package api

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"classify/internal/metrics"
)

type contextKey string

const apiKeyCtxKey contextKey = "api_key"

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func (s *Server) logging(route string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		dur := time.Since(start)
		status := strconv.Itoa(rec.status)
		metrics.RequestsTotal.WithLabelValues(route, status).Inc()
		metrics.RequestDuration.WithLabelValues(route, status).Observe(dur.Seconds())

		slog.Info("request",
			"method", r.Method,
			"route", route,
			"status", rec.status,
			"duration_ms", dur.Milliseconds(),
			"remote_addr", r.RemoteAddr,
		)
	})
}

func (s *Server) recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic recovered", "panic", rec, "route", r.URL.Path)
				writeJSON(w, http.StatusInternalServerError, errResponse{Error: "internal server error"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := extractAPIKey(r)
		if _, ok := s.apiKeys[key]; !ok {
			writeJSON(w, http.StatusUnauthorized, errResponse{Error: "missing or invalid API key"})
			return
		}
		ctx := context.WithValue(r.Context(), apiKeyCtxKey, key)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, _ := r.Context().Value(apiKeyCtxKey).(string)
		if key == "" {
			key = extractAPIKey(r)
		}

		allowed, remaining, err := s.limiter.Allow(r.Context(), key)
		if err != nil {
			slog.Error("rate limiter error", "error", err)
			// fail open
			next.ServeHTTP(w, r)
			return
		}

		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(60))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))

		if !allowed {
			w.Header().Set("Retry-After", "60")
			writeJSON(w, http.StatusTooManyRequests, errResponse{Error: "rate limit exceeded; retry after 60s"})
			return
		}

		next.ServeHTTP(w, r)
	})
}

func extractAPIKey(r *http.Request) string {
	if key := r.Header.Get("X-API-Key"); key != "" {
		return key
	}
	if auth := r.Header.Get("Authorization"); len(auth) > 7 && auth[:7] == "Bearer " {
		return auth[7:]
	}
	return ""
}
