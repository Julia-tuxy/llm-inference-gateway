package proxy

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/admission"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/backend"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/metrics"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/router"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// upstream wraps h with a /health endpoint.
func upstream(h http.HandlerFunc) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Like vLLM, consume the body first. Go's server only watches for
		// client disconnects once the request body has been read.
		_, _ = io.Copy(io.Discard, r.Body)
		h(w, r)
	})
	return httptest.NewServer(mux)
}

type harness struct {
	gw   *httptest.Server
	pool *backend.Pool
	met  *metrics.Metrics
}

func newHarness(t *testing.T, opts Options, ups ...*httptest.Server) *harness {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	client := &http.Client{Transport: NewTransport()}
	// A long interval means each backend is probed exactly once at start-up.
	pool := backend.NewPool("stable", backend.HealthConfig{Interval: time.Hour, Timeout: time.Second}, client, quiet)
	var urls []string
	for _, u := range ups {
		urls = append(urls, u.URL)
	}
	pool.SetTargets(ctx, urls)
	deadline := time.Now().Add(2 * time.Second)
	for len(pool.Routable()) != len(ups) {
		if time.Now().After(deadline) {
			t.Fatal("backends never became routable")
		}
		time.Sleep(5 * time.Millisecond)
	}
	rt := &router.Router{Pools: []*backend.Pool{pool}, Balancer: &router.RoundRobin{}}
	if opts.MaxBodySize == 0 {
		opts.MaxBodySize = 1 << 20
	}
	opts.Metrics = metrics.New(func() []*backend.Pool { return rt.Pools })
	gw := httptest.NewServer(New(rt, client, opts, quiet))
	t.Cleanup(gw.Close)
	return &harness{gw: gw, pool: pool, met: opts.Metrics}
}

func post(ctx context.Context, url string, hdr map[string]string) (*http.Response, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url+"/v1/completions", strings.NewReader(`{"prompt":"hi","stream":true}`))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	return http.DefaultClient.Do(req)
}

func TestStreamsChunksImmediately(t *testing.T) {
	up := upstream(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: first\n\n")
		w.(http.Flusher).Flush()
		time.Sleep(500 * time.Millisecond)
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	defer up.Close()
	h := newHarness(t, Options{}, up)

	start := time.Now()
	resp, err := post(context.Background(), h.gw.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if line != "data: first\n" {
		t.Fatalf("got %q", line)
	}
	if el := time.Since(start); el > 300*time.Millisecond {
		t.Fatalf("first chunk took %v; proxy is buffering", el)
	}
}

func TestClientCancelPropagatesUpstream(t *testing.T) {
	cancelled := make(chan time.Time, 1)
	up := upstream(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-r.Context().Done():
				cancelled <- time.Now()
				return
			case <-tick.C:
				fmt.Fprint(w, "data: tok\n\n")
				w.(http.Flusher).Flush()
			}
		}
	})
	defer up.Close()
	h := newHarness(t, Options{}, up)

	ctx, cancel := context.WithCancel(context.Background())
	resp, err := post(ctx, h.gw.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bufio.NewReader(resp.Body).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	cancelAt := time.Now()
	cancel()
	resp.Body.Close()

	select {
	case at := <-cancelled:
		if d := at.Sub(cancelAt); d > 500*time.Millisecond {
			t.Fatalf("upstream noticed cancellation after %v", d)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("upstream request was never cancelled")
	}
	waitInflightZero(t, h.pool)
	waitMetric(t, func() float64 {
		return testutil.ToFloat64(h.met.Cancellations.WithLabelValues("stable", "client_disconnect"))
	}, 1)
}

func TestDeadlinePropagatesUpstream(t *testing.T) {
	gotBudget := make(chan string, 1)
	cancelled := make(chan struct{}, 1)
	up := upstream(func(w http.ResponseWriter, r *http.Request) {
		gotBudget <- r.Header.Get(TimeoutHeader)
		select {
		case <-r.Context().Done():
			cancelled <- struct{}{}
		case <-time.After(5 * time.Second):
			w.WriteHeader(200)
		}
	})
	defer up.Close()
	h := newHarness(t, Options{DefaultTimeout: time.Minute, MaxTimeout: time.Minute}, up)

	start := time.Now()
	resp, err := post(context.Background(), h.gw.URL, map[string]string{TimeoutHeader: "200ms"})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("status %d, want 504", resp.StatusCode)
	}
	if el := time.Since(start); el > time.Second {
		t.Fatalf("deadline not enforced, took %v", el)
	}
	budget, _ := time.ParseDuration(<-gotBudget)
	if budget <= 0 || budget > 200*time.Millisecond {
		t.Fatalf("upstream saw budget %v, want (0, 200ms]", budget)
	}
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("upstream not cancelled at deadline")
	}
	waitInflightZero(t, h.pool)
	waitMetric(t, func() float64 {
		return testutil.ToFloat64(h.met.Cancellations.WithLabelValues("stable", "deadline"))
	}, 1)
}

func TestRetriesOnDialFailure(t *testing.T) {
	ok := upstream(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") })
	defer ok.Close()
	dead := upstream(func(w http.ResponseWriter, r *http.Request) {})
	h := newHarness(t, Options{MaxAttempts: 2}, ok, dead)
	dead.Close() // still marked healthy: the prober won't run again

	for i := 0; i < 10; i++ {
		resp, err := post(context.Background(), h.gw.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || string(b) != "ok" {
			t.Fatalf("request %d: status %d body %q", i, resp.StatusCode, b)
		}
	}
}

func TestRequestTimeoutParsing(t *testing.T) {
	cases := map[string]time.Duration{
		"":      10 * time.Second,
		"2s":    2 * time.Second,
		"1.5":   1500 * time.Millisecond,
		"999s":  time.Minute, // capped
		"bogus": 10 * time.Second,
		"-1s":   10 * time.Second,
	}
	for in, want := range cases {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		if in != "" {
			r.Header.Set(TimeoutHeader, in)
		}
		if got := requestTimeout(r, 10*time.Second, time.Minute); got != want {
			t.Errorf("%q: got %v want %v", in, got, want)
		}
	}
}

func waitInflightZero(t *testing.T, p *backend.Pool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		var n int64
		for _, b := range p.All() {
			n += b.Inflight()
		}
		if n == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("in-flight count stuck at %d", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func waitMetric(t *testing.T, get func() float64, want float64) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for get() != want {
		if time.Now().After(deadline) {
			t.Fatalf("metric = %v, want %v", get(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestShedsWith429WhenSaturated(t *testing.T) {
	release := make(chan struct{})
	up := upstream(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
		fmt.Fprint(w, "ok")
	})
	defer up.Close()
	defer close(release)
	adm := admission.New(1, 1, 100*time.Millisecond)
	h := newHarness(t, Options{Admission: adm}, up)

	// Occupy the only slot.
	go func() {
		if resp, err := post(context.Background(), h.gw.URL, nil); err == nil {
			resp.Body.Close()
		}
	}()
	for adm.Stats().Inflight != 1 {
		time.Sleep(time.Millisecond)
	}

	// Next request queues, then is shed after max_queue_wait.
	start := time.Now()
	resp, err := post(context.Background(), h.gw.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") == "" {
		t.Fatalf("status %d, Retry-After %q", resp.StatusCode, resp.Header.Get("Retry-After"))
	}
	if el := time.Since(start); el < 100*time.Millisecond {
		t.Fatalf("shed too early (%v); should have queued first", el)
	}
	if got := testutil.ToFloat64(h.met.Shed.WithLabelValues("queue_timeout")); got != 1 {
		t.Fatalf("shed metric %v", got)
	}

	// Fill the queue too: an extra request is rejected immediately.
	go func() {
		if resp, err := post(context.Background(), h.gw.URL, nil); err == nil {
			resp.Body.Close()
		}
	}()
	for adm.Stats().Queued != 1 {
		time.Sleep(time.Millisecond)
	}
	start = time.Now()
	resp, err = post(context.Background(), h.gw.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests || time.Since(start) > 50*time.Millisecond {
		t.Fatalf("queue_full: status %d after %v", resp.StatusCode, time.Since(start))
	}
}
