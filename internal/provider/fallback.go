package provider

import (
	"context"
	"fmt"
)

// Fallback tries Primary first; on any error it tries Secondary.
type Fallback struct {
	Primary   Provider
	Secondary Provider
}

func (f *Fallback) Classify(ctx context.Context, text string, labels []string) (*Result, error) {
	result, err := f.Primary.Classify(ctx, text, labels)
	if err == nil {
		return result, nil
	}
	result, err2 := f.Secondary.Classify(ctx, text, labels)
	if err2 != nil {
		return nil, fmt.Errorf("all providers failed: primary=%w; secondary=%v", err, err2)
	}
	return result, nil
}
