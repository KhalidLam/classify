package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"classify/internal/metrics"
)

// Gemini calls the Google Gemini generateContent API.
type Gemini struct {
	APIKey  string
	BaseURL string
	Client  *http.Client
}

func NewGemini(apiKey, baseURL string) *Gemini {
	if baseURL == "" {
		baseURL = "https://generativelanguage.googleapis.com"
	}
	return &Gemini{
		APIKey:  apiKey,
		BaseURL: baseURL,
		Client:  &http.Client{Timeout: 5 * time.Second},
	}
}

func (g *Gemini) Classify(ctx context.Context, text string, labels []string) (*Result, error) {
	result, err := g.doCall(ctx, text, labels)
	if err != nil {
		var pe *parseError
		if errors.As(err, &pe) {
			result, err = g.doCall(ctx, text, labels)
		}
	}
	if err != nil {
		metrics.ProviderFailures.WithLabelValues("gemini").Inc()
	}
	return result, err
}

func (g *Gemini) doCall(ctx context.Context, text string, labels []string) (*Result, error) {
	body, err := json.Marshal(map[string]any{
		"systemInstruction": map[string]any{
			"parts": []map[string]string{{"text": buildSystemPrompt(labels)}},
		},
		"contents": []map[string]any{
			{
				"role":  "user",
				"parts": []map[string]string{{"text": text}},
			},
		},
		"generationConfig": map[string]any{"temperature": 0},
	})
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s/v1beta/models/gemini-2.0-flash:generateContent?key=%s", g.BaseURL, g.APIKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gemini: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, fmt.Errorf("gemini: status %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gemini: unexpected status %d", resp.StatusCode)
	}

	var gemResp struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&gemResp); err != nil {
		return nil, &parseError{err: fmt.Errorf("gemini: decode failed: %w", err)}
	}
	if len(gemResp.Candidates) == 0 || len(gemResp.Candidates[0].Content.Parts) == 0 {
		return nil, &parseError{err: fmt.Errorf("gemini: empty response")}
	}

	result, err := parseClassifyResponse(gemResp.Candidates[0].Content.Parts[0].Text)
	if err != nil {
		return nil, &parseError{err: fmt.Errorf("gemini: %w", err)}
	}
	result.Provider = "gemini"
	return result, nil
}
