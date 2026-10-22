package router

import (
	"testing"
	"time"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/backend"
)

func TestLeastLoadPrefersFewerInflight(t *testing.T) {
	bs := mk(3)
	r0 := bs[0].Acquire()
	r1 := bs[1].Acquire()
	r1b := bs[1].Acquire()
	defer func() { r0(); r1(); r1b() }()

	ll := NewLeastLoad(LeastLoadOptions{QueueWeight: 1, Staleness: time.Second})
	for i := 0; i < 50; i++ {
		if got := ll.Pick(bs, nil); got != bs[2] {
			t.Fatalf("picked %s, want idle backend", got.Name)
		}
	}
}

func TestLeastLoadUsesQueueDepth(t *testing.T) {
	bs := mk(2)
	now := time.Now()
	bs[0].SetEngineStats(backend.EngineStats{Running: 16, Waiting: 5}, now)
	bs[1].SetEngineStats(backend.EngineStats{Running: 16, Waiting: 0}, now)
	// Backend 1 has one more gateway in-flight request but no vLLM queue.
	rel := bs[1].Acquire()
	defer rel()

	ll := NewLeastLoad(LeastLoadOptions{QueueWeight: 1, Staleness: time.Second})
	if got := ll.Pick(bs, nil); got != bs[1] {
		t.Fatalf("picked %s; queued replica should lose", got.Name)
	}
}

func TestLeastLoadIgnoresStaleStats(t *testing.T) {
	bs := mk(2)
	bs[0].SetEngineStats(backend.EngineStats{Waiting: 50}, time.Now().Add(-time.Minute))
	rel := bs[1].Acquire()
	defer rel()

	ll := NewLeastLoad(LeastLoadOptions{QueueWeight: 1, Staleness: time.Second})
	if got := ll.Pick(bs, nil); got != bs[0] {
		t.Fatalf("stale queue depth should be ignored")
	}
}

func TestLeastLoadSpreadsTies(t *testing.T) {
	bs := mk(4)
	ll := NewLeastLoad(LeastLoadOptions{})
	seen := map[*backend.Backend]int{}
	for i := 0; i < 400; i++ {
		seen[ll.Pick(bs, nil)]++
	}
	for _, b := range bs {
		if seen[b] < 50 {
			t.Fatalf("tie-breaking is skewed: %v", seen)
		}
	}
}
