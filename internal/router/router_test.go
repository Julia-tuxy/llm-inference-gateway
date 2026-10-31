package router

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/backend"
)

func mk(n int) []*backend.Backend {
	var out []*backend.Backend
	for i := 0; i < n; i++ {
		u, _ := url.Parse("http://10.0.0." + string(rune('1'+i)) + ":8000")
		out = append(out, backend.NewBackend("stable", u))
	}
	return out
}

func TestRoundRobinCycles(t *testing.T) {
	bs := mk(3)
	rr := &RoundRobin{}
	counts := map[*backend.Backend]int{}
	for i := 0; i < 300; i++ {
		counts[rr.Pick(bs, nil)]++
	}
	for _, b := range bs {
		if counts[b] != 100 {
			t.Fatalf("backend %s got %d picks, want 100", b.Name, counts[b])
		}
	}
}

func TestRoundRobinExclude(t *testing.T) {
	bs := mk(2)
	rr := &RoundRobin{}
	ex := map[*backend.Backend]bool{bs[0]: true}
	for i := 0; i < 10; i++ {
		if got := rr.Pick(bs, ex); got != bs[1] {
			t.Fatalf("picked excluded backend")
		}
	}
	ex[bs[1]] = true
	if rr.Pick(bs, ex) != nil {
		t.Fatal("expected nil when all excluded")
	}
}

type fixedWeight float64

func (f fixedWeight) Weight() float64 { return float64(f) }

func readyPool(t *testing.T, name string, n int) *backend.Pool {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	t.Cleanup(ts.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	p := backend.NewPool(name, backend.HealthConfig{Interval: time.Hour, Timeout: time.Second}, http.DefaultClient, slog.New(slog.NewTextHandler(io.Discard, nil)))
	var targets []string
	for i := 0; i < n; i++ {
		targets = append(targets, ts.URL+"/"+name+string(rune('a'+i)))
	}
	p.SetTargets(ctx, targets)
	for len(p.Routable()) != n {
		time.Sleep(time.Millisecond)
	}
	return p
}

func TestCanarySplit(t *testing.T) {
	stable, canary := readyPool(t, StablePool, 3), readyPool(t, CanaryPool, 1)
	for _, tc := range []struct {
		w        float64
		min, max int
	}{{0, 0, 0}, {0.25, 2000, 3000}, {1, 10000, 10000}} {
		r := &Router{Pools: []*backend.Pool{stable, canary}, Balancer: &RoundRobin{}, Canary: fixedWeight(tc.w)}
		n := 0
		for i := 0; i < 10000; i++ {
			if r.Pick(nil).Pool == CanaryPool {
				n++
			}
		}
		if n < tc.min || n > tc.max {
			t.Fatalf("weight %v: %d/10000 to canary", tc.w, n)
		}
		wantCount := 3
		if tc.w > 0 {
			wantCount = 4
		}
		if got := r.RoutableCount(); got != wantCount {
			t.Fatalf("weight %v: RoutableCount %d want %d", tc.w, got, wantCount)
		}
	}
}

func TestRolledBackCanaryGetsNoSpill(t *testing.T) {
	stable, canary := readyPool(t, StablePool, 1), readyPool(t, CanaryPool, 1)
	r := &Router{Pools: []*backend.Pool{stable, canary}, Balancer: &RoundRobin{}, Canary: fixedWeight(0)}
	ex := map[*backend.Backend]bool{stable.Routable()[0]: true}
	if b := r.Pick(ex); b != nil {
		t.Fatalf("spilled to rolled-back canary %s", b.Name)
	}
}
