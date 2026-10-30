package backend

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"
)

type fakeResolver struct {
	mu    sync.Mutex
	addrs []string
	err   error
}

func (f *fakeResolver) set(addrs []string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.addrs, f.err = addrs, err
}

func (f *fakeResolver) LookupHost(context.Context, string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.addrs, f.err
}

func names(p *Pool) []string {
	var out []string
	for _, b := range p.All() {
		out = append(out, b.URL.String())
	}
	return out
}

func TestDNSDiscovery(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := NewPool("stable", HealthConfig{Interval: time.Hour, Timeout: 10 * time.Millisecond}, http.DefaultClient, quiet)
	res := &fakeResolver{addrs: []string{"10.0.0.2", "10.0.0.1"}}
	d := &Discoverer{Pool: p, Static: []string{"http://static:8000"}, DNSHost: "vllm", DNSPort: 8000, Interval: 10 * time.Millisecond, Resolver: res}
	go d.Run(ctx)

	waitUntil(t, "initial targets", func() bool { return len(p.All()) == 3 })

	// Scale up, then a DNS failure keeps the last good set.
	res.set([]string{"10.0.0.1", "10.0.0.2", "10.0.0.3"}, nil)
	waitUntil(t, "scale up", func() bool { return len(p.All()) == 4 })
	res.set(nil, errors.New("SERVFAIL"))
	time.Sleep(50 * time.Millisecond)
	if n := len(p.All()); n != 4 {
		t.Fatalf("DNS failure changed membership to %d: %v", n, names(p))
	}

	// Scale down.
	res.set([]string{"10.0.0.3"}, nil)
	waitUntil(t, "scale down", func() bool { return len(p.All()) == 2 })
	got := names(p)
	if got[0] != "http://10.0.0.3:8000" || got[1] != "http://static:8000" {
		t.Fatalf("got %v", got)
	}
}
