# Classify

A production-quality Go microservice that classifies short text into user-defined labels using LLM providers (OpenAI `gpt-4o-mini` with automatic Gemini `gemini-2.0-flash` fallback), Redis response caching to eliminate redundant API calls, and per-API-key fixed-window rate limiting — all exposed over a minimal `net/http` API with Prometheus metrics and structured JSON logging.

## Architecture

```mermaid
flowchart LR
    Client -->|POST /classify\nX-API-Key| Auth
    Auth -->|invalid| E401[401 Unauthorized]
    Auth -->|valid| RateLimit
    RateLimit -->|exceeded| E429[429 Too Many Requests\nRetry-After: 60]
    RateLimit -->|within limit| Cache
    Cache -->|hit| Response[200 Response\ncached: true]
    Cache -->|miss| OpenAI[OpenAI gpt-4o-mini\n5s timeout]
    OpenAI -->|success| CacheSet[Redis SET TTL]
    OpenAI -->|timeout / 429 / 5xx| Gemini[Gemini gemini-2.0-flash\n5s timeout]
    Gemini -->|success| CacheSet
    Gemini -->|failure| E502[502 Bad Gateway]
    CacheSet --> Response2[200 Response\ncached: false]
```

## Quickstart

```bash
cp .env.example .env
# Edit .env and add your OPENAI_API_KEY, GEMINI_API_KEY, and API_KEYS
make docker-up
```

## API

### `POST /classify`

**Request headers:** `X-API-Key: <key>` (or `Authorization: Bearer <key>`)

**Request body:**
```json
{
  "text": "Great camera, barely used, great price",
  "labels": ["electronics", "vehicles", "real_estate", "spam"]
}
```

**Fresh response (first call):**
```bash
curl -s -X POST http://localhost:8080/classify \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-secret-key-1" \
  -d '{"text":"Great camera, barely used, great price","labels":["electronics","vehicles","real_estate","spam"]}'
```
```json
{"label":"electronics","confidence":0.97,"provider":"openai","cached":false,"latency_ms":412}
```

**Cached response (identical second call):**
```bash
curl -s -X POST http://localhost:8080/classify \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-secret-key-1" \
  -d '{"text":"Great camera, barely used, great price","labels":["electronics","vehicles","real_estate","spam"]}'
```
```json
{"label":"electronics","confidence":0.97,"provider":"openai","cached":true,"latency_ms":2}
```

**Validation errors:** `text` must be 1–4000 chars; `labels` must have 2–20 items.

### `GET /healthz`

Returns `{"status":"ok"}` (200) when Redis is reachable; `503` otherwise.

### `GET /metrics`

Prometheus metrics endpoint. Key metrics:

| Metric | Type | Labels |
|--------|------|--------|
| `classify_requests_total` | Counter | `route`, `status` |
| `classify_request_duration_seconds` | Histogram | `route`, `status` |
| `classify_cache_hits_total` | Counter | — |
| `classify_cache_misses_total` | Counter | — |
| `classify_provider_failures_total` | Counter | `provider` |

## Configuration

| Variable | Default | Required | Description |
|----------|---------|----------|-------------|
| `OPENAI_API_KEY` | — | ✅ | OpenAI API key |
| `GEMINI_API_KEY` | — | ✅ | Google Gemini API key |
| `API_KEYS` | — | ✅ | Comma-separated valid API keys |
| `PORT` | `8080` | — | HTTP listen port |
| `REDIS_URL` | `redis://localhost:6379` | — | Redis connection URL |
| `CACHE_TTL` | `1h` | — | Cache entry TTL (Go duration, e.g. `30m`, `2h`) |
| `RATE_LIMIT_RPM` | `60` | — | Max requests per minute per API key |

## Development

```bash
go test ./...        # run all tests
make build           # compile binary to bin/classify
make vet             # go vet
make docker-down     # tear down docker compose
```

## Design Decisions

**Why fixed-window rate limiting?**
Fixed windows are O(1) in Redis — a single `INCR` + `EXPIRE` pipeline with no sorted-set overhead. The slight burst-at-boundary behaviour (up to 2× RPM across a window boundary) is acceptable for API key abuse prevention; sliding windows would cost 3–4× the Redis ops per request.

**Why no provider SDKs?**
Plain `net/http` calls keep the dependency surface minimal (two external packages total vs. a chain of transitive deps that SDK packages bring). The OpenAI and Gemini REST APIs are stable and simple; the overhead of an SDK wrapper is not justified. It also makes swapping providers or pointing at a proxy trivially easy by changing `BaseURL`.

**Cache key design**
The key is `sha256(text + NUL + sorted_labels_joined_by_NUL)`. Sorting labels before hashing makes the key invariant to label ordering — `["a","b"]` and `["b","a"]` always resolve to the same cached result. The NUL separator prevents collisions across field boundaries. The key is prefixed with `classify:v1:` so future breaking changes can be rolled out by bumping the version prefix without a Redis flush.
