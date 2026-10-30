package backend

import (
	"context"
	"log/slog"
	"net"
	"sort"
	"strconv"
	"time"
)

// Resolver is the subset of net.Resolver used for discovery.
type Resolver interface {
	LookupHost(ctx context.Context, host string) ([]string, error)
}

// Discoverer keeps a pool's membership in sync with static targets plus the
// addresses behind a DNS name. Pointed at a Kubernetes headless Service, DNS
// returns one A record per *ready* pod, so pod readiness (gated by the warm-up
// sidecar) directly controls which replicas the gateway can see.
type Discoverer struct {
	Pool     *Pool
	Static   []string
	DNSHost  string // e.g. vllm-stable.llm.svc.cluster.local
	DNSPort  int
	Scheme   string // default http
	Interval time.Duration
	Resolver Resolver
	Log      *slog.Logger

	last []string
}

// Run resolves immediately and then every Interval until ctx is done.
func (d *Discoverer) Run(ctx context.Context) {
	if d.Resolver == nil {
		d.Resolver = net.DefaultResolver
	}
	if d.Scheme == "" {
		d.Scheme = "http"
	}
	if d.Interval <= 0 {
		d.Interval = 5 * time.Second
	}
	d.refresh(ctx)
	if d.DNSHost == "" {
		return
	}
	t := time.NewTicker(d.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			d.refresh(ctx)
		}
	}
}

func (d *Discoverer) refresh(ctx context.Context) {
	targets := append([]string(nil), d.Static...)
	if d.DNSHost != "" {
		lctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		addrs, err := d.Resolver.LookupHost(lctx, d.DNSHost)
		cancel()
		if err != nil {
			// Keep the previous membership: a transient DNS failure must not
			// drain the whole fleet. NXDOMAIN with zero ready pods also lands
			// here, and health checks will mark stale targets unhealthy.
			if d.Log != nil {
				d.Log.Warn("dns discovery failed; keeping previous targets", "host", d.DNSHost, "err", err)
			}
			if d.last != nil {
				return
			}
		}
		for _, a := range addrs {
			targets = append(targets, d.Scheme+"://"+net.JoinHostPort(a, strconv.Itoa(d.DNSPort)))
		}
	}
	sort.Strings(targets)
	d.last = targets
	d.Pool.SetTargets(ctx, targets)
}
