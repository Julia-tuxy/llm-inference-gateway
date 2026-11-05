package mockvllm

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func fast() Config {
	return Config{Model: "m", Slots: 1, PrefillPerToken: time.Microsecond, DecodeStep: 5 * time.Millisecond}
}

func gen(ctx context.Context, url, body string) (*http.Response, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url+"/v1/completions", strings.NewReader(body))
	return http.DefaultClient.Do(req)
}

func TestStreamingCompletion(t *testing.T) {
	s := New(fast())
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	resp, err := gen(context.Background(), ts.URL, `{"prompt":"hello","max_tokens":3,"stream":true}`)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if n := strings.Count(string(b), "data: {"); n != 3 {
		t.Fatalf("got %d chunks, want 3:\n%s", n, b)
	}
	if !strings.HasSuffix(string(b), "data: [DONE]\n\n") {
		t.Fatal("missing [DONE]")
	}
	if st := s.Stats(); st.Success != 1 || st.GeneratedTokens != 3 {
		t.Fatalf("stats %+v", st)
	}
}

func TestQueueingAndAbort(t *testing.T) {
	s := New(fast())
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	// Occupy the only slot with a long generation.
	ctx1, cancel1 := context.WithCancel(context.Background())
	resp, err := gen(ctx1, ts.URL, `{"prompt":"a","max_tokens":10000,"stream":true}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bufio.NewReader(resp.Body).ReadString('\n'); err != nil {
		t.Fatal(err)
	}

	// A second request must queue.
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	go func() { _, _ = gen(ctx2, ts.URL, `{"prompt":"b","max_tokens":1}`) }()
	waitFor(t, func() bool { return s.Stats().Waiting == 1 })

	// Client disconnect aborts the running sequence and frees the slot.
	cancel1()
	resp.Body.Close()
	waitFor(t, func() bool { return s.Stats().Aborted == 1 })
	waitFor(t, func() bool { return s.Stats().Success == 1 && s.Stats().Waiting == 0 })
}

func TestMetricsExposition(t *testing.T) {
	ts := httptest.NewServer(New(fast()).Handler())
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	for _, want := range []string{`vllm:num_requests_running{model_name="m"} 0`, `vllm:num_requests_waiting{model_name="m"} 0`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("metrics missing %q", want)
		}
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestKVCacheLimitsAdmission(t *testing.T) {
	cfg := fast()
	cfg.Slots = 8
	cfg.KVCacheTokens = 100
	// Slow decode so each sequence runs ~2s: long enough to observe states.
	cfg.DecodeStep = 50 * time.Millisecond
	s := New(cfg)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	// 200 chars ~ 50 prompt tokens + 40 max_tokens = 90 tokens of KV cache.
	big := `{"prompt":"` + strings.Repeat("x", 200) + `","max_tokens":40,"stream":true}`
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	resp, err := gen(ctx, ts.URL, big)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bufio.NewReader(resp.Body).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	// A second big request does not fit even though slots are free.
	go func() {
		// Keep consuming the stream; closing early would abort the sequence.
		if r, err := gen(ctx, ts.URL, big); err == nil {
			_, _ = io.Copy(io.Discard, r.Body)
			r.Body.Close()
		}
	}()
	waitFor(t, func() bool { return s.Stats().Waiting == 1 && s.Stats().Running == 1 })
	resp.Body.Close() // first aborts -> its KV cache is freed -> second is admitted
	waitFor(t, func() bool { return s.Stats().Waiting == 0 && s.Stats().Running == 1 })
}

func TestColdStartPenalty(t *testing.T) {
	cfg := fast()
	cfg.ColdStartRequests = 2
	cfg.ColdStartPenalty = 100 * time.Millisecond
	ts := httptest.NewServer(New(cfg).Handler())
	defer ts.Close()

	if resp, _ := http.Get(ts.URL + "/health"); resp.StatusCode != 200 {
		t.Fatal("cold replica should already report healthy")
	}
	var lat []time.Duration
	for i := 0; i < 3; i++ {
		start := time.Now()
		resp, err := gen(context.Background(), ts.URL, `{"prompt":"x","max_tokens":1}`)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		lat = append(lat, time.Since(start))
	}
	if lat[0] < 100*time.Millisecond || lat[1] < 100*time.Millisecond || lat[2] > 50*time.Millisecond {
		t.Fatalf("latencies %v", lat)
	}
}
