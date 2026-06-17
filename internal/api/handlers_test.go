package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"classify/internal/classifier"
)

// mockClassifier implements ClassifierService for testing.
type mockClassifier struct {
	result *classifier.Result
	err    error
}

func (m *mockClassifier) Classify(_ context.Context, _ string, labels []string) (*classifier.Result, error) {
	if m.err != nil {
		return nil, m.err
	}
	if m.result != nil {
		return m.result, nil
	}
	return &classifier.Result{Label: labels[0], Confidence: 0.9, Provider: "test", Cached: false, LatencyMS: 1}, nil
}

// mockCache implements CacheService for testing.
type mockCache struct{ pingErr error }

func (m *mockCache) Ping(_ context.Context) error { return m.pingErr }

// mockLimiter implements RateLimiterService for testing.
type mockLimiter struct{ allowed bool }

func (m *mockLimiter) Allow(_ context.Context, _ string) (bool, int, error) {
	return m.allowed, 10, nil
}

func newTestServer(t *testing.T, clf ClassifierService) *httptest.Server {
	t.Helper()
	srv := NewServer(clf, &mockCache{}, &mockLimiter{allowed: true}, []string{"valid-key"})
	return httptest.NewServer(srv.Handler())
}

func doRequest(t *testing.T, srv *httptest.Server, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/classify", bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", "valid-key")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	return resp
}

func TestHandlerValidation(t *testing.T) {
	tooManyLabels := make([]string, 21)
	for i := range tooManyLabels {
		tooManyLabels[i] = "label"
	}
	tooManyLabelsJSON, _ := json.Marshal(tooManyLabels)

	tests := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{
			name:       "valid request",
			body:       `{"text":"Great camera","labels":["electronics","vehicles"]}`,
			wantStatus: http.StatusOK,
		},
		{
			name:       "empty text",
			body:       `{"text":"","labels":["a","b"]}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "text too long",
			body:       `{"text":"` + strings.Repeat("x", 4001) + `","labels":["a","b"]}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "too few labels",
			body:       `{"text":"hello","labels":["a"]}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "too many labels",
			body:       `{"text":"hello","labels":` + string(tooManyLabelsJSON) + `}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid JSON",
			body:       `not json`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "zero labels",
			body:       `{"text":"hello","labels":[]}`,
			wantStatus: http.StatusBadRequest,
		},
	}

	srv := newTestServer(t, &mockClassifier{})
	defer srv.Close()

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp := doRequest(t, srv, tc.body)
			resp.Body.Close()
			if resp.StatusCode != tc.wantStatus {
				t.Errorf("status=%d, want %d", resp.StatusCode, tc.wantStatus)
			}
		})
	}
}

func TestHandlerAuthRequired(t *testing.T) {
	srv := newTestServer(t, &mockClassifier{})
	defer srv.Close()

	// No API key
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/classify",
		bytes.NewBufferString(`{"text":"hi","labels":["a","b"]}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status=%d, want 401", resp.StatusCode)
	}
}

func TestHandlerInvalidAPIKey(t *testing.T) {
	srv := newTestServer(t, &mockClassifier{})
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/classify",
		bytes.NewBufferString(`{"text":"hi","labels":["a","b"]}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", "wrong-key")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status=%d, want 401", resp.StatusCode)
	}
}

func TestHandlerRateLimitedReturns429(t *testing.T) {
	clf := &mockClassifier{}
	srvInst := NewServer(clf, &mockCache{}, &mockLimiter{allowed: false}, []string{"key"})
	srv := httptest.NewServer(srvInst.Handler())
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/classify",
		bytes.NewBufferString(`{"text":"hi","labels":["a","b"]}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", "key")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("status=%d, want 429", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Error("expected Retry-After header")
	}
}

func TestHandlerHealthz(t *testing.T) {
	srv := newTestServer(t, &mockClassifier{})
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status=%d, want 200", resp.StatusCode)
	}
}

func TestHandlerHealthzRedisDown(t *testing.T) {
	clf := &mockClassifier{}
	srvInst := NewServer(clf, &mockCache{pingErr: context.DeadlineExceeded}, &mockLimiter{allowed: true}, []string{"key"})
	srv := httptest.NewServer(srvInst.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status=%d, want 503", resp.StatusCode)
	}
}

func TestHandlerResponseShape(t *testing.T) {
	want := &classifier.Result{Label: "electronics", Confidence: 0.97, Provider: "openai", Cached: false}
	srv := newTestServer(t, &mockClassifier{result: want})
	defer srv.Close()

	resp := doRequest(t, srv, `{"text":"great camera","labels":["electronics","spam"]}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d, want 200", resp.StatusCode)
	}

	var got classifyResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Label != "electronics" {
		t.Errorf("label=%q, want electronics", got.Label)
	}
	if got.Provider != "openai" {
		t.Errorf("provider=%q, want openai", got.Provider)
	}
	if got.Cached {
		t.Error("expected cached=false")
	}
}
