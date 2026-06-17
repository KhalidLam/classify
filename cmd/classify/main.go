package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"classify/internal/api"
	"classify/internal/cache"
	"classify/internal/classifier"
	"classify/internal/config"
	"classify/internal/provider"
	"classify/internal/ratelimit"

	"github.com/redis/go-redis/v9"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	cfg, err := config.Load()
	if err != nil {
		slog.Error("startup: config error", "error", err)
		os.Exit(1)
	}

	redisOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		slog.Error("startup: invalid REDIS_URL", "error", err)
		os.Exit(1)
	}
	redisClient := redis.NewClient(redisOpts)

	cacheStore, err := cache.New(cfg.RedisURL, cfg.CacheTTL)
	if err != nil {
		slog.Error("startup: cache init failed", "error", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := cacheStore.Ping(ctx); err != nil {
		slog.Error("startup: Redis not reachable", "url", cfg.RedisURL, "error", err)
		os.Exit(1)
	}
	slog.Info("startup: Redis connected", "url", cfg.RedisURL)

	limiter := ratelimit.New(redisClient, cfg.RateLimitRPM)

	openaiProvider := provider.NewOpenAI(cfg.OpenAIAPIKey, "")
	geminiProvider := provider.NewGemini(cfg.GeminiAPIKey, "")
	fallback := &provider.Fallback{Primary: openaiProvider, Secondary: geminiProvider}

	svc := classifier.New(cacheStore, fallback)

	srv := api.NewServer(svc, cacheStore, limiter, cfg.APIKeys)

	httpServer := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      srv.Handler(),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		slog.Info("startup: listening", "port", cfg.Port)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutdown: draining connections (10s max)")
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()

	if err := httpServer.Shutdown(shutCtx); err != nil {
		slog.Error("shutdown error", "error", err)
		os.Exit(1)
	}
	slog.Info("shutdown: complete")
}
