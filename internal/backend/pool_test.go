package backend

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func healthServer(healthy *atomic.Bool) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if healthy.Load() {
			w.WriteHeader(200)
			return
		}
		w.WriteHeader(503)
	}))
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestHealthThresholds(t *testing.T) {
	var healthy atomic.Bool
	healthy.Store(true)
	ts := healthServer(&healthy)
	defer ts.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var changes atomic.Int32
	p := NewPool("stable", HealthConfig{Interval: 10 * time.Millisecond, Timeout: time.Second, UnhealthyThreshold: 3}, http.DefaultClient, quiet)
	p.OnChange = func() { changes.Add(1) }
	p.SetTargets(ctx, []string{ts.URL})
	waitUntil(t, "routable", func() bool { return len(p.Routable()) == 1 })

	healthy.Store(false)
	waitUntil(t, "unroutable", func() bool { return len(p.Routable()) == 0 })
	if changes.Load() != 2 {
		t.Fatalf("OnChange called %d times, want 2", changes.Load())
	}

	p.SetTargets(ctx, nil)
	if len(p.All()) != 0 {
		t.Fatal("backend not removed")
	}
}

func TestWarmupGatesRouting(t *testing.T) {
	var healthy atomic.Bool
	healthy.Store(true)
	ts := healthServer(&healthy)
	defer ts.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	release := make(chan struct{})
	var attempts atomic.Int32
	p := NewPool("stable", HealthConfig{Interval: 10 * time.Millisecond, Timeout: time.Second}, http.DefaultClient, quiet)
	p.Warmup = func(ctx context.Context, b *Backend) error {
		if attempts.Add(1) == 1 {
			return errors.New("first warm-up fails")
		}
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	p.SetTargets(ctx, []string{ts.URL})

	b := p.All()[0]
	waitUntil(t, "healthy", b.Healthy)
	waitUntil(t, "warm-up retried", func() bool { return attempts.Load() >= 2 })
	if len(p.Routable()) != 0 {
		t.Fatal("healthy but cold backend must not be routable")
	}
	close(release)
	waitUntil(t, "routable after warm-up", func() bool { return len(p.Routable()) == 1 })

	// Going unhealthy clears warm state; recovery requires a new warm-up.
	healthy.Store(false)
	waitUntil(t, "cold after unhealthy", func() bool { return !b.Warm() })
	before := attempts.Load()
	healthy.Store(true)
	waitUntil(t, "re-warmed", func() bool { return attempts.Load() > before && len(p.Routable()) == 1 })
}
