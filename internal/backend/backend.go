// Package backend tracks the set of vLLM replicas and their live state.
package backend

import (
	"math"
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

	// Warm-up gating: when requireWarm is set the replica only becomes
	// routable after a warm-up probe has succeeded since it last became
	// healthy.
	requireWarm bool
	warm        atomic.Bool
	warming     atomic.Bool

	// Engine stats scraped from vLLM /metrics, stored as float bits.
	running   atomic.Uint64
	waiting   atomic.Uint64
	scrapedAt atomic.Int64 // unix nanos; 0 = never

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

// Warm reports whether the replica has passed its warm-up probe.
func (b *Backend) Warm() bool { return b.warm.Load() }

// Routable reports whether traffic may be sent to this replica.
func (b *Backend) Routable() bool {
	return b.Healthy() && (!b.requireWarm || b.Warm())
}

// SetEngineStats records a fresh scrape of the replica's vLLM metrics.
func (b *Backend) SetEngineStats(st EngineStats, at time.Time) {
	b.running.Store(math.Float64bits(st.Running))
	b.waiting.Store(math.Float64bits(st.Waiting))
	b.scrapedAt.Store(at.UnixNano())
}

// EngineStats returns the last scraped stats and whether they are newer than
// maxAge.
func (b *Backend) EngineStats(maxAge time.Duration) (EngineStats, bool) {
	at := b.scrapedAt.Load()
	st := EngineStats{
		Running: math.Float64frombits(b.running.Load()),
		Waiting: math.Float64frombits(b.waiting.Load()),
	}
	return st, at != 0 && time.Since(time.Unix(0, at)) <= maxAge
}
