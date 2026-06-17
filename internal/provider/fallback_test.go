package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func makeOpenAIServer(t *testing.T, statusCode int, label string, confidence float64) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if statusCode != http.StatusOK {
			w.WriteHeader(statusCode)
			return
		}
		content, _ := json.Marshal(map[string]any{"label": label, "confidence": confidence})
		resp := map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": string(content)}},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
}

func makeGeminiServer(t *testing.T, statusCode int, label string, confidence float64) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if statusCode != http.StatusOK {
			w.WriteHeader(statusCode)
			return
		}
		content, _ := json.Marshal(map[string]any{"label": label, "confidence": confidence})
		resp := map[string]any{
			"candidates": []map[string]any{
				{
					"content": map[string]any{
						"parts": []map[string]string{{"text": string(content)}},
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
}

func TestFallbackOpenAISucceeds(t *testing.T) {
	oaiSrv := makeOpenAIServer(t, 200, "electronics", 0.97)
	defer oaiSrv.Close()
	gemSrv := makeGeminiServer(t, 200, "other", 0.5)
	defer gemSrv.Close()

	fb := &Fallback{
		Primary:   NewOpenAI("test-key", oaiSrv.URL),
		Secondary: NewGemini("test-key", gemSrv.URL),
	}

	result, err := fb.Classify(context.Background(), "great camera", []string{"electronics", "other"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Provider != "openai" {
		t.Errorf("expected provider=openai, got %q", result.Provider)
	}
	if result.Label != "electronics" {
		t.Errorf("expected label=electronics, got %q", result.Label)
	}
}

func TestFallbackOpenAI500FallsBackToGemini(t *testing.T) {
	oaiSrv := makeOpenAIServer(t, 500, "", 0)
	defer oaiSrv.Close()
	gemSrv := makeGeminiServer(t, 200, "vehicles", 0.88)
	defer gemSrv.Close()

	fb := &Fallback{
		Primary:   NewOpenAI("test-key", oaiSrv.URL),
		Secondary: NewGemini("test-key", gemSrv.URL),
	}

	result, err := fb.Classify(context.Background(), "fast car", []string{"electronics", "vehicles"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Provider != "gemini" {
		t.Errorf("expected provider=gemini, got %q", result.Provider)
	}
	if result.Label != "vehicles" {
		t.Errorf("expected label=vehicles, got %q", result.Label)
	}
}

func TestFallbackOpenAI429FallsBackToGemini(t *testing.T) {
	oaiSrv := makeOpenAIServer(t, 429, "", 0)
	defer oaiSrv.Close()
	gemSrv := makeGeminiServer(t, 200, "real_estate", 0.91)
	defer gemSrv.Close()

	fb := &Fallback{
		Primary:   NewOpenAI("test-key", oaiSrv.URL),
		Secondary: NewGemini("test-key", gemSrv.URL),
	}

	result, err := fb.Classify(context.Background(), "house for sale", []string{"electronics", "real_estate"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Provider != "gemini" {
		t.Errorf("expected provider=gemini, got %q", result.Provider)
	}
}

func TestFallbackBothFail(t *testing.T) {
	oaiSrv := makeOpenAIServer(t, 500, "", 0)
	defer oaiSrv.Close()
	gemSrv := makeGeminiServer(t, 503, "", 0)
	defer gemSrv.Close()

	fb := &Fallback{
		Primary:   NewOpenAI("test-key", oaiSrv.URL),
		Secondary: NewGemini("test-key", gemSrv.URL),
	}

	_, err := fb.Classify(context.Background(), "text", []string{"a", "b"})
	if err == nil {
		t.Fatal("expected error when both providers fail")
	}
}

func TestParseResponseStripsCodeFence(t *testing.T) {
	inputs := []struct {
		input string
		label string
	}{
		{`{"label":"a","confidence":0.9}`, "a"},
		{"```json\n{\"label\":\"b\",\"confidence\":0.8}\n```", "b"},
		{"```\n{\"label\":\"c\",\"confidence\":0.7}\n```", "c"},
	}
	for _, tc := range inputs {
		result, err := parseClassifyResponse(tc.input)
		if err != nil {
			t.Errorf("parseClassifyResponse(%q) error: %v", tc.input, err)
			continue
		}
		if result.Label != tc.label {
			t.Errorf("got label=%q, want %q", result.Label, tc.label)
		}
	}
}
