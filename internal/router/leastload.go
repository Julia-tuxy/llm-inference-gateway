package router

import (
	"math/rand/v2"
	"time"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/backend"
)

// LeastLoadOptions tunes the least-load balancer.
type LeastLoadOptions struct {
	// QueueWeight is the score of one request waiting in vLLM's scheduler
	// queue, relative to one request the gateway has in flight.
	QueueWeight float64
	// Staleness is the age after which scraped vLLM stats are ignored and
	// only the gateway's own in-flight count is used.
	Staleness time.Duration
}

// LeastLoad routes each request to the replica with the lowest load score:
//
//	score = gateway in-flight requests + QueueWeight * vLLM waiting requests
//
// The in-flight count is exact and updated in real time by this gateway, so
// it reacts instantly to bursts. vLLM's waiting-queue depth is scraped every
// few hundred milliseconds; it captures pressure the gateway cannot see
// itself (traffic from other gateway replicas, a replica that is slow because
// it is chewing through long prefills), and a non-empty queue means the
// replica is out of batch slots so new work there will not start promptly.
// Ties are broken uniformly at random to avoid herding.
type LeastLoad struct {
	opts LeastLoadOptions
}

// NewLeastLoad constructs a LeastLoad balancer.
func NewLeastLoad(o LeastLoadOptions) *LeastLoad {
	if o.QueueWeight < 0 {
		o.QueueWeight = 0
	}
	if o.Staleness <= 0 {
		o.Staleness = 2 * time.Second
	}
	return &LeastLoad{opts: o}
}

// Name implements Balancer.
func (*LeastLoad) Name() string { return "least-load" }

// Score returns the load score of b.
func (l *LeastLoad) Score(b *backend.Backend) float64 {
	s := float64(b.Inflight())
	if st, fresh := b.EngineStats(l.opts.Staleness); fresh {
		s += l.opts.QueueWeight * st.Waiting
	}
	return s
}

// Pick implements Balancer.
func (l *LeastLoad) Pick(cands []*backend.Backend, exclude map[*backend.Backend]bool) *backend.Backend {
	var best *backend.Backend
	bestScore := 0.0
	ties := 0
	for _, b := range cands {
		if exclude[b] {
			continue
		}
		s := l.Score(b)
		switch {
		case best == nil || s < bestScore:
			best, bestScore, ties = b, s, 1
		case s == bestScore:
			// Reservoir sampling over equally loaded replicas.
			ties++
			if rand.IntN(ties) == 0 {
				best = b
			}
		}
	}
	return best
}
