package provider

import "context"

// Result is the outcome of a classification call.
type Result struct {
	Label      string
	Confidence float64
	Provider   string
}

// Provider classifies text into one of the supplied labels.
type Provider interface {
	Classify(ctx context.Context, text string, labels []string) (*Result, error)
}
