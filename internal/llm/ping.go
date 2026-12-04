package llm

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// Ping checks that the llama.cpp server answers its /health endpoint, so a
// stopped or still-loading server is reported before any other work.
func (l *LlamaCpp) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.BaseURL+"/health", nil)
	if err != nil {
		return fmt.Errorf("llamacpp: build health request: %w", err)
	}
	client := l.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("llamacpp: server not reachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("llamacpp: server not ready (/health returned status %d)", resp.StatusCode)
	}
	return nil
}
