package loadgen

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/mockvllm"
)

func TestParsePhases(t *testing.T) {
	ps, err := ParsePhases("base:10s@5, spike:5s@15,2s@1")
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 3 || ps[0].Name != "base" || ps[1].QPS != 15 || ps[2].Duration != 2*time.Second || ps[2].Name != "p2" {
		t.Fatalf("got %+v", ps)
	}
	if _, err := ParsePhases("10s"); err == nil {
		t.Fatal("expected error")
	}
}

func TestPercentile(t *testing.T) {
	xs := []float64{5, 1, 4, 2, 3, 6, 7, 8, 9, 10}
	if Percentile(xs, 50) != 5 || Percentile(xs, 99) != 10 || Percentile(xs, 10) != 1 {
		t.Fatal("percentile wrong")
	}
	if Percentile(nil, 99) != 0 {
		t.Fatal("empty")
	}
}

func TestRunAgainstMock(t *testing.T) {
	cfg := mockvllm.DefaultConfig()
	cfg.DecodeStep = time.Millisecond
	ts := httptest.NewServer(mockvllm.New(cfg).Handler())
	defer ts.Close()

	rs := Run(context.Background(), Config{
		URL:     ts.URL + "/v1/completions",
		Phases:  []Phase{{Name: "a", Duration: 500 * time.Millisecond, QPS: 40}},
		Timeout: 5 * time.Second,
		Seed:    1,
		Workload: Workload{
			LongFraction: 0.5, ShortPromptTokens: 8, LongPromptTokens: 64,
			ShortMaxTokens: 4, LongMaxTokens: 8,
		},
	})
	s := Summarize("x", rs, nil)
	if s.Sent < 5 || s.OK != s.Sent {
		t.Fatalf("summary %+v", s)
	}
	for _, r := range rs {
		if r.TTFT <= 0 || r.TTFT > r.E2E {
			t.Fatalf("bad timing %+v", r)
		}
		if (r.Kind == "short" && r.Tokens != 4) || (r.Kind == "long" && r.Tokens != 8) {
			t.Fatalf("token count %+v", r)
		}
	}
}
