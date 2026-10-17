// Package backend tracks the set of vLLM replicas and their live state.
package backend

import (
	"net/url"
	"sync/atomic"
	"time"
)

// Backend is a single vLLM replica.
type Backend struct {
	Name string
	URL  *url.URL
	Pool string

	inflight atomic.Int64
	healthy  atomic.Bool

	// Health bookkeeping, owned by the prober goroutine.
	consecOK, consecFail int
	lastChange           time.Time
}

// NewBackend builds a Backend for the given base URL.
func NewBackend(pool string, u *url.URL) *Backend {
	return &Backend{Name: u.Host, URL: u, Pool: pool, lastChange: time.Now()}
}

// Inflight is the number of requests the gateway currently has open against
// this replica.
func (b *Backend) Inflight() int64 { return b.inflight.Load() }

// Acquire marks a request as in flight and returns the matching release func.
func (b *Backend) Acquire() (release func()) {
	b.inflight.Add(1)
	var done atomic.Bool
	return func() {
		if done.CompareAndSwap(false, true) {
			b.inflight.Add(-1)
		}
	}
}

// Healthy reports whether the replica passes health checks.
func (b *Backend) Healthy() bool { return b.healthy.Load() }

// Routable reports whether traffic may be sent to this replica.
func (b *Backend) Routable() bool { return b.Healthy() }
