// Package router chooses which vLLM replica serves a request.
package router

import (
	"fmt"
	"math/rand/v2"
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

// Splitter decides what fraction of traffic goes to the canary pool.
type Splitter interface {
	Weight() float64
}

// Router combines pools with a balancing policy.
//
// Without a Splitter, every pool's replicas form one candidate set. With a
// Splitter, pools named StablePool and CanaryPool are treated as the two
// sides of a canary rollout: each request first picks a side with
// probability Weight() for the canary, then the balancer picks a replica
// within that side.
type Router struct {
	Pools    []*backend.Pool
	Balancer Balancer
	Canary   Splitter
}

// Pool names used for canary routing.
const (
	StablePool = "stable"
	CanaryPool = "canary"
)

func (r *Router) pool(name string) *backend.Pool {
	for _, p := range r.Pools {
		if p.Name == name {
			return p
		}
	}
	return nil
}

func routable(p *backend.Pool) []*backend.Backend {
	if p == nil {
		return nil
	}
	return p.Routable()
}

// Pick chooses a backend for a request.
func (r *Router) Pick(exclude map[*backend.Backend]bool) *backend.Backend {
	if r.Canary == nil {
		var cands []*backend.Backend
		for _, p := range r.Pools {
			cands = append(cands, p.Routable()...)
		}
		return r.Balancer.Pick(cands, exclude)
	}
	stable, canary := routable(r.pool(StablePool)), routable(r.pool(CanaryPool))
	w := r.Canary.Weight()
	if w > 0 && rand.Float64() < w {
		if b := r.Balancer.Pick(canary, exclude); b != nil {
			return b
		}
		return r.Balancer.Pick(stable, exclude)
	}
	if b := r.Balancer.Pick(stable, exclude); b != nil {
		return b
	}
	if w > 0 {
		// Stable side exhausted; spill to an active canary rather than fail.
		return r.Balancer.Pick(canary, exclude)
	}
	return nil
}

// RoutableCount is the number of backends currently eligible for traffic.
// Canary replicas only count while the canary receives traffic, so that the
// admission limit does not include capacity that is switched off.
func (r *Router) RoutableCount() int {
	n := 0
	for _, p := range r.Pools {
		if r.Canary != nil && p.Name == CanaryPool && r.Canary.Weight() == 0 {
			continue
		}
		n += len(p.Routable())
	}
	return n
}
