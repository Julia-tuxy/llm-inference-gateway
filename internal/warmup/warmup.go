// Package warmup sends inference warm-up traffic to a vLLM replica.
//
// vLLM's /health endpoint turns 200 as soon as the HTTP server is up, but the
// first generations on a fresh process are far slower than steady state:
// CUDA graphs are captured, kernels are compiled and autotuned, and memory
// pools grow. A replica that is marked ready on /health alone therefore
// receives live traffic while it is still cold, and every request routed to
// it in that window sees a multi-second TTFT spike.
//
// A warm-up probe instead requires a handful of real, small generations of
// different prompt lengths to succeed before a replica is considered ready.
package warmup

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Config describes the warm-up traffic.
type Config struct {
	// Model to request; if empty it is discovered from /v1/models.
	Model string
	// PromptTokens lists prompt lengths to exercise, one request each, so
	// that the different prefill shapes get compiled/captured.
	PromptTokens []int
	// MaxTokens per warm-up request; >1 exercises the decode path too.
	MaxTokens int
	// Timeout bounds the whole warm-up.
	Timeout time.Duration
}

// WithDefaults fills unset fields.
func (c Config) WithDefaults() Config {
	if len(c.PromptTokens) == 0 {
		c.PromptTokens = []int{16, 512, 2048}
	}
	if c.MaxTokens <= 0 {
		c.MaxTokens = 8
	}
	if c.Timeout <= 0 {
		c.Timeout = 120 * time.Second
	}
	return c
}

// Run warms the replica at base. It returns nil only if every warm-up
// request completed successfully.
func Run(ctx context.Context, client *http.Client, base *url.URL, cfg Config) error {
	cfg = cfg.WithDefaults()
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()

	model := cfg.Model
	if model == "" {
		m, err := discoverModel(ctx, client, base)
		if err != nil {
			return fmt.Errorf("discover model: %w", err)
		}
		model = m
	}
	for i, n := range cfg.PromptTokens {
		if err := generate(ctx, client, base, model, n, cfg.MaxTokens); err != nil {
			return fmt.Errorf("warm-up request %d (%d prompt tokens): %w", i+1, n, err)
		}
	}
	return nil
}

func discoverModel(ctx context.Context, client *http.Client, base *url.URL) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.JoinPath("/v1/models").String(), nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	var body struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return "", err
	}
	if len(body.Data) == 0 {
		return "", fmt.Errorf("no models served")
	}
	return body.Data[0].ID, nil
}

func generate(ctx context.Context, client *http.Client, base *url.URL, model string, promptTokens, maxTokens int) error {
	payload, _ := json.Marshal(map[string]any{
		"model":       model,
		"prompt":      strings.Repeat("warm ", promptTokens), // ~1 token per word
		"max_tokens":  maxTokens,
		"temperature": 0,
		"stream":      false,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.JoinPath("/v1/completions").String(), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}
