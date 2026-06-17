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

type parseError struct{ err error }

func (e *parseError) Error() string { return e.err.Error() }
func (e *parseError) Unwrap() error { return e.err }

// OpenAI calls the OpenAI Chat Completions API.
type OpenAI struct {
	APIKey  string
	BaseURL string
	Client  *http.Client
}

func NewOpenAI(apiKey, baseURL string) *OpenAI {
	if baseURL == "" {
		baseURL = "https://api.openai.com"
	}
	return &OpenAI{
		APIKey:  apiKey,
		BaseURL: baseURL,
		Client:  &http.Client{Timeout: 5 * time.Second},
	}
}

func (o *OpenAI) Classify(ctx context.Context, text string, labels []string) (*Result, error) {
	result, err := o.doCall(ctx, text, labels)
	if err != nil {
		var pe *parseError
		if errors.As(err, &pe) {
			result, err = o.doCall(ctx, text, labels)
		}
	}
	if err != nil {
		metrics.ProviderFailures.WithLabelValues("openai").Inc()
	}
	return result, err
}

func (o *OpenAI) doCall(ctx context.Context, text string, labels []string) (*Result, error) {
	body, err := json.Marshal(map[string]any{
		"model": "gpt-4o-mini",
		"messages": []map[string]string{
			{"role": "system", "content": buildSystemPrompt(labels)},
			{"role": "user", "content": text},
		},
		"temperature": 0,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.BaseURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.APIKey)

	resp, err := o.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("openai: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, fmt.Errorf("openai: status %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("openai: unexpected status %d", resp.StatusCode)
	}

	var oaiResp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&oaiResp); err != nil {
		return nil, &parseError{err: fmt.Errorf("openai: decode failed: %w", err)}
	}
	if len(oaiResp.Choices) == 0 {
		return nil, &parseError{err: fmt.Errorf("openai: no choices in response")}
	}

	result, err := parseClassifyResponse(oaiResp.Choices[0].Message.Content)
	if err != nil {
		return nil, &parseError{err: fmt.Errorf("openai: %w", err)}
	}
	result.Provider = "openai"
	return result, nil
}
