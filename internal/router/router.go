// Package router chooses which vLLM replica serves a request.
package router

import (
	"fmt"
	"sync/atomic"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/backend"
)

// Balancer picks one backend out of a candidate set.
type Balancer interface {
	Name() string
	// Pick returns nil if every candidate is excluded.
	Pick(cands []*backend.Backend, exclude map[*backend.Backend]bool) *backend.Backend
}

// NewBalancer returns the balancer for a policy name.
func NewBalancer(policy string, ll LeastLoadOptions) (Balancer, error) {
	switch policy {
	case "round-robin":
		return &RoundRobin{}, nil
	case "", "least-load":
		return NewLeastLoad(ll), nil
	}
	return nil, fmt.Errorf("unknown routing policy %q", policy)
}

// RoundRobin cycles through candidates ignoring load.
type RoundRobin struct{ next atomic.Uint64 }

// Name implements Balancer.
func (*RoundRobin) Name() string { return "round-robin" }

// Pick implements Balancer.
func (rr *RoundRobin) Pick(cands []*backend.Backend, exclude map[*backend.Backend]bool) *backend.Backend {
	n := len(cands)
	if n == 0 {
		return nil
	}
	start := rr.next.Add(1) - 1
	for i := 0; i < n; i++ {
		b := cands[(start+uint64(i))%uint64(n)]
		if !exclude[b] {
			return b
		}
	}
	return nil
}

// Router combines pools with a balancing policy.
type Router struct {
	Pools    []*backend.Pool
	Balancer Balancer
}

// Pick chooses a backend for a request.
func (r *Router) Pick(exclude map[*backend.Backend]bool) *backend.Backend {
	var cands []*backend.Backend
	for _, p := range r.Pools {
		cands = append(cands, p.Routable()...)
	}
	return r.Balancer.Pick(cands, exclude)
}

// RoutableCount is the number of backends currently eligible for traffic.
func (r *Router) RoutableCount() int {
	n := 0
	for _, p := range r.Pools {
		n += len(p.Routable())
	}
	return n
}
