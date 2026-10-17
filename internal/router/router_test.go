package router

import (
	"net/url"
	"testing"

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
