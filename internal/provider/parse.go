package provider

import (
	"encoding/json"
	"fmt"
	"strings"
)

func buildSystemPrompt(labels []string) string {
	labelsJSON, _ := json.Marshal(labels)
	return fmt.Sprintf(`You are a precise text classifier. Classify the given text into exactly one of these labels: %s.

Respond with ONLY a valid JSON object — no markdown, no explanation:
{"label": "chosen_label", "confidence": 0.95}

Rules:
- "label" MUST be one of the provided labels (exact string match)
- "confidence" MUST be a float between 0.0 and 1.0`, string(labelsJSON))
}

// parseClassifyResponse strips optional code fences and decodes the JSON result.
func parseClassifyResponse(content string) (*Result, error) {
	content = strings.TrimSpace(content)

	// Strip ``` or ```json fences
	if strings.HasPrefix(content, "```") {
		if nl := strings.Index(content, "\n"); nl != -1 {
			content = content[nl+1:]
		}
		content = strings.TrimSuffix(strings.TrimSpace(content), "```")
		content = strings.TrimSpace(content)
	}

	var parsed struct {
		Label      string  `json:"label"`
		Confidence float64 `json:"confidence"`
	}
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		return nil, fmt.Errorf("unparseable response: %w", err)
	}
	if parsed.Label == "" {
		return nil, fmt.Errorf("response missing label field")
	}

	return &Result{Label: parsed.Label, Confidence: parsed.Confidence}, nil
}
