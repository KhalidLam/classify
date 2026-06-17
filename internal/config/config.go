package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port         string
	RedisURL     string
	OpenAIAPIKey string
	GeminiAPIKey string
	CacheTTL     time.Duration
	RateLimitRPM int
	APIKeys      []string
}

func Load() (*Config, error) {
	cfg := &Config{
		Port:         getEnv("PORT", "8080"),
		RedisURL:     getEnv("REDIS_URL", "redis://localhost:6379"),
		OpenAIAPIKey: os.Getenv("OPENAI_API_KEY"),
		GeminiAPIKey: os.Getenv("GEMINI_API_KEY"),
	}

	ttlStr := getEnv("CACHE_TTL", "1h")
	ttl, err := time.ParseDuration(ttlStr)
	if err != nil {
		return nil, fmt.Errorf("invalid CACHE_TTL %q: %w", ttlStr, err)
	}
	cfg.CacheTTL = ttl

	rpmStr := getEnv("RATE_LIMIT_RPM", "60")
	rpm, err := strconv.Atoi(rpmStr)
	if err != nil {
		return nil, fmt.Errorf("invalid RATE_LIMIT_RPM %q: %w", rpmStr, err)
	}
	cfg.RateLimitRPM = rpm

	apiKeysRaw := os.Getenv("API_KEYS")
	if apiKeysRaw == "" {
		return nil, fmt.Errorf("API_KEYS is required (comma-separated list)")
	}
	for _, k := range strings.Split(apiKeysRaw, ",") {
		if k := strings.TrimSpace(k); k != "" {
			cfg.APIKeys = append(cfg.APIKeys, k)
		}
	}
	if len(cfg.APIKeys) == 0 {
		return nil, fmt.Errorf("API_KEYS contains no valid keys")
	}

	if cfg.OpenAIAPIKey == "" {
		return nil, fmt.Errorf("OPENAI_API_KEY is required")
	}
	if cfg.GeminiAPIKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY is required")
	}

	return cfg, nil
}

func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}
