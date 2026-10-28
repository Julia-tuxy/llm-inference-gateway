package backend

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"sync"
	"time"
)

// HealthConfig controls active health checking.
type HealthConfig struct {
	Path               string
	Interval           time.Duration
	Timeout            time.Duration
	HealthyThreshold   int
	UnhealthyThreshold int

	// MetricsPath and ScrapeInterval control scraping of vLLM's Prometheus
	// endpoint for queue depth. ScrapeInterval <= 0 disables scraping.
	MetricsPath    string
	ScrapeInterval time.Duration
}

// Pool is a named group of replicas (e.g. "stable" or "canary") whose
// membership can change at runtime.
type Pool struct {
	Name string

	health HealthConfig
	client *http.Client
	log    *slog.Logger

	mu       sync.RWMutex
	backends map[string]*member
	routable []*Backend // cached, rebuilt on any state change

	// OnChange, if set, is called whenever the set of routable backends changes.
	OnChange func()

	// Warmup, if set, must succeed for a replica after it becomes healthy and
	// before it is routable. OnWarmup observes each attempt.
	Warmup   func(ctx context.Context, b *Backend) error
	OnWarmup func(b *Backend, d time.Duration, err error)
}

type member struct {
	b      *Backend
	cancel context.CancelFunc
}

// NewPool constructs an empty pool.
func NewPool(name string, hc HealthConfig, client *http.Client, log *slog.Logger) *Pool {
	if hc.Path == "" {
		hc.Path = "/health"
	}
	if hc.MetricsPath == "" {
		hc.MetricsPath = "/metrics"
	}
	if hc.HealthyThreshold <= 0 {
		hc.HealthyThreshold = 1
	}
	if hc.UnhealthyThreshold <= 0 {
		hc.UnhealthyThreshold = 3
	}
	return &Pool{
		Name:     name,
		health:   hc,
		client:   client,
		log:      log.With("pool", name),
		backends: map[string]*member{},
	}
}

// SetTargets reconciles pool membership with the given base URLs, starting
// probers for new replicas and stopping them for removed ones.
func (p *Pool) SetTargets(ctx context.Context, targets []string) {
	want := map[string]bool{}
	for _, t := range targets {
		want[t] = true
	}
	p.mu.Lock()
	for key, m := range p.backends {
		if !want[key] {
			m.cancel()
			delete(p.backends, key)
			p.log.Info("backend removed", "backend", key)
		}
	}
	for key := range want {
		if _, ok := p.backends[key]; ok {
			continue
		}
		u, err := url.Parse(key)
		if err != nil {
			p.log.Error("bad backend url", "url", key, "err", err)
			continue
		}
		b := NewBackend(p.Name, u)
		b.requireWarm = p.Warmup != nil
		mctx, cancel := context.WithCancel(ctx)
		p.backends[key] = &member{b: b, cancel: cancel}
		go p.probeLoop(mctx, b)
		if p.health.ScrapeInterval > 0 {
			go p.scrapeLoop(mctx, b)
		}
		p.log.Info("backend added", "backend", key)
	}
	p.mu.Unlock()
	p.rebuild()
}

// Routable returns the replicas that may currently receive traffic.
func (p *Pool) Routable() []*Backend {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.routable
}

// All returns every replica in the pool regardless of state.
func (p *Pool) All() []*Backend {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]*Backend, 0, len(p.backends))
	for _, m := range p.backends {
		out = append(out, m.b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (p *Pool) rebuild() {
	p.mu.Lock()
	r := make([]*Backend, 0, len(p.backends))
	for _, m := range p.backends {
		if m.b.Routable() {
			r = append(r, m.b)
		}
	}
	sort.Slice(r, func(i, j int) bool { return r[i].Name < r[j].Name })
	changed := len(r) != len(p.routable)
	if !changed {
		for i := range r {
			if r[i] != p.routable[i] {
				changed = true
				break
			}
		}
	}
	p.routable = r
	p.mu.Unlock()
	if changed && p.OnChange != nil {
		p.OnChange()
	}
}

func (p *Pool) probeLoop(ctx context.Context, b *Backend) {
	t := time.NewTicker(p.health.Interval)
	defer t.Stop()
	for {
		p.probeOnce(ctx, b)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (p *Pool) probeOnce(ctx context.Context, b *Backend) {
	ok := p.checkHealth(ctx, b)
	if ctx.Err() != nil {
		return
	}
	was := b.Healthy()
	if ok {
		b.consecOK++
		b.consecFail = 0
		if !was && b.consecOK >= p.health.HealthyThreshold {
			b.healthy.Store(true)
		}
	} else {
		b.consecFail++
		b.consecOK = 0
		if was && b.consecFail >= p.health.UnhealthyThreshold {
			b.healthy.Store(false)
		}
	}
	if now := b.Healthy(); now != was {
		b.lastChange = time.Now()
		if !now {
			// The process may restart while unhealthy; demand a fresh
			// warm-up before it serves traffic again.
			b.warm.Store(false)
		}
		p.log.Info("backend health changed", "backend", b.Name, "healthy", now)
		p.rebuild()
	}
	if b.Healthy() && b.requireWarm && !b.Warm() && b.warming.CompareAndSwap(false, true) {
		go p.warm(ctx, b)
	}
}

func (p *Pool) warm(ctx context.Context, b *Backend) {
	defer b.warming.Store(false)
	start := time.Now()
	p.log.Info("warming backend", "backend", b.Name)
	err := p.Warmup(ctx, b)
	d := time.Since(start)
	if p.OnWarmup != nil {
		p.OnWarmup(b, d, err)
	}
	if err != nil {
		if ctx.Err() == nil {
			p.log.Warn("backend warm-up failed; will retry", "backend", b.Name, "err", err, "took", d.String())
		}
		return
	}
	if !b.Healthy() {
		return // went unhealthy meanwhile; warm again once it recovers
	}
	b.warm.Store(true)
	p.log.Info("backend warm", "backend", b.Name, "took", d.String())
	p.rebuild()
}

func (p *Pool) checkHealth(ctx context.Context, b *Backend) bool {
	ctx, cancel := context.WithTimeout(ctx, p.health.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.URL.JoinPath(p.health.Path).String(), nil)
	if err != nil {
		return false
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (p *Pool) scrapeLoop(ctx context.Context, b *Backend) {
	t := time.NewTicker(p.health.ScrapeInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if !b.Healthy() {
			continue
		}
		p.scrapeOnce(ctx, b)
	}
}

func (p *Pool) scrapeOnce(ctx context.Context, b *Backend) {
	ctx, cancel := context.WithTimeout(ctx, p.health.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.URL.JoinPath(p.health.MetricsPath).String(), nil)
	if err != nil {
		return
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	if st, ok := ParseEngineStats(io.LimitReader(resp.Body, 4<<20)); ok {
		b.SetEngineStats(st, time.Now())
	}
}
