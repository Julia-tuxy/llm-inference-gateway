package warmup

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/mockvllm"
)

func TestRunWarmsColdReplica(t *testing.T) {
	cfg := mockvllm.DefaultConfig()
	cfg.ColdStartRequests = 3
	cfg.ColdStartPenalty = 30 * time.Millisecond
	cfg.DecodeStep = time.Millisecond
	s := mockvllm.New(cfg)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	u, _ := url.Parse(ts.URL)

	err := Run(context.Background(), http.DefaultClient, u, Config{PromptTokens: []int{4, 64, 256}, MaxTokens: 2})
	if err != nil {
		t.Fatal(err)
	}
	if st := s.Stats(); st.Success != 3 {
		t.Fatalf("expected 3 warm-up generations, got %+v", st)
	}
	// Now warm: a request is fast.
	start := time.Now()
	if err := generate(context.Background(), http.DefaultClient, u, "mock-llm", 4, 1); err != nil {
		t.Fatal(err)
	}
	if el := time.Since(start); el > 25*time.Millisecond {
		t.Fatalf("replica still cold after warm-up: %v", el)
	}
}

func TestRunFailsOnErrors(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			w.Write([]byte(`{"data":[{"id":"m"}]}`))
			return
		}
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer ts.Close()
	u, _ := url.Parse(ts.URL)
	if err := Run(context.Background(), http.DefaultClient, u, Config{}); err == nil {
		t.Fatal("expected failure")
	}
}

func TestRunTimesOut(t *testing.T) {
	cfg := mockvllm.DefaultConfig()
	cfg.ColdStartRequests = 1
	cfg.ColdStartPenalty = time.Second
	ts := httptest.NewServer(mockvllm.New(cfg).Handler())
	defer ts.Close()
	u, _ := url.Parse(ts.URL)
	start := time.Now()
	if err := Run(context.Background(), http.DefaultClient, u, Config{Timeout: 100 * time.Millisecond}); err == nil {
		t.Fatal("expected timeout")
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatal("timeout not enforced")
	}
}
