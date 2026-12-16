package canary

import (
	"io"
	"log/slog"
	"testing"
	"time"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func newCtl() *Controller {
	return New(Config{
		Steps:       []int{10, 25, 50},
		MinRequests: 20,
		SLO:         SLO{TTFTp99: 500 * time.Millisecond, MaxErrorRate: 0.05},
	}, quiet)
}

func feed(c *Controller, n, errs int, ttft time.Duration) {
	for i := 0; i < n; i++ {
		status := 200
		if i < errs {
			status = 500
		}
		c.Observe("canary", status, ttft)
		c.Observe("stable", 500, ttft) // stable traffic never counts
	}
}

func TestHealthyCanaryIsPromoted(t *testing.T) {
	c := newCtl()
	c.Start()
	for i, want := range []string{"advance", "advance", "promote"} {
		feed(c, 100, 1, 100*time.Millisecond)
		if v := c.Evaluate(time.Now()); v.Decision != want {
			t.Fatalf("step %d: decision %q want %q (%+v)", i, v.Decision, want, v)
		}
	}
	if s := c.Status(); s.State != Promoted || c.Weight() != 0.5 {
		t.Fatalf("status %+v weight %v", s, c.Weight())
	}
}

func TestErrorRateTriggersRollback(t *testing.T) {
	c := newCtl()
	c.Start()
	feed(c, 100, 10, 100*time.Millisecond)
	v := c.Evaluate(time.Now())
	if v.Decision != "rollback" || c.Weight() != 0 || c.Status().State != RolledBack {
		t.Fatalf("verdict %+v weight %v", v, c.Weight())
	}
	// Further evaluation is a no-op until reset.
	if c.Evaluate(time.Now()).Decision != "none" {
		t.Fatal("rolled back controller must stay put")
	}
}

func TestTTFTTriggersRollbackAtLaterStep(t *testing.T) {
	c := newCtl()
	c.Start()
	feed(c, 100, 0, 100*time.Millisecond)
	if c.Evaluate(time.Now()).Decision != "advance" {
		t.Fatal("expected advance")
	}
	// 2% of requests are slow: p99 breaches.
	feed(c, 98, 0, 100*time.Millisecond)
	feed(c, 2, 0, 2*time.Second)
	v := c.Evaluate(time.Now())
	if v.Decision != "rollback" || v.Reason != "p99 TTFT above SLO" {
		t.Fatalf("verdict %+v", v)
	}
}

func TestInsufficientTrafficHolds(t *testing.T) {
	c := newCtl()
	c.Start()
	feed(c, 5, 5, time.Second) // terrible, but too little evidence
	if v := c.Evaluate(time.Now()); v.Decision != "hold" {
		t.Fatalf("verdict %+v", v)
	}
	if c.Weight() != 0.1 {
		t.Fatalf("weight changed on hold: %v", c.Weight())
	}
	// Samples carry over: 15 more requests make 20, enough to judge.
	feed(c, 15, 0, 100*time.Millisecond)
	if v := c.Evaluate(time.Now()); v.Decision != "rollback" || v.Requests != 20 {
		t.Fatalf("held samples not accumulated: %+v", v)
	}
}

func TestClientDisconnectsIgnored(t *testing.T) {
	c := newCtl()
	c.Start()
	for i := 0; i < 100; i++ {
		c.Observe("canary", 499, 0)
	}
	if v := c.Evaluate(time.Now()); v.Requests != 0 {
		t.Fatalf("499s counted: %+v", v)
	}
}

func TestAutoStartAndResetOnEmptyPool(t *testing.T) {
	has := false
	c := New(Config{AutoStart: true, MinRequests: 1}, quiet)
	c.HasCanary = func() bool { return has }
	c.reconcileMembership()
	if c.Status().State != Idle {
		t.Fatal("started without canary backends")
	}
	has = true
	c.reconcileMembership()
	if c.Status().State != Progressing || c.Weight() != 0.05 {
		t.Fatalf("auto-start failed: %+v", c.Status())
	}
	c.Abort("manual")
	has = false
	c.reconcileMembership()
	if s := c.Status(); s.State != Idle || c.Weight() != 0 {
		t.Fatalf("not reset: %+v", s)
	}
}

func TestTPOTTriggersRollback(t *testing.T) {
	c := New(Config{
		Steps:       []int{10, 25},
		MinRequests: 20,
		SLO:         SLO{TTFTp99: 500 * time.Millisecond, MaxErrorRate: 0.05, TPOTp99: 30 * time.Millisecond},
	}, quiet)
	c.Start()
	// Fast first token, slow decode: TTFT is within SLO, TPOT is not.
	for i := 0; i < 50; i++ {
		c.ObserveStream("canary", 200, 100*time.Millisecond, 40*time.Millisecond)
	}
	v := c.Evaluate(time.Now())
	if v.Decision != "rollback" || v.Reason != "p99 TPOT above SLO" || c.Weight() != 0 {
		t.Fatalf("verdict %+v weight %v", v, c.Weight())
	}
}

func TestTPOTDisabledOrUnknownDoesNotRollBack(t *testing.T) {
	// TPOT SLO unset: slow decode is ignored (previous behaviour).
	c := newCtl()
	c.Start()
	for i := 0; i < 50; i++ {
		c.ObserveStream("canary", 200, 100*time.Millisecond, time.Second)
	}
	if v := c.Evaluate(time.Now()); v.Decision != "advance" {
		t.Fatalf("SLO unset: verdict %+v", v)
	}
	// TPOT SLO set but no TPOT samples (e.g. single-token responses): judged on TTFT/errors only.
	c2 := New(Config{Steps: []int{10, 25}, MinRequests: 20, SLO: SLO{TTFTp99: time.Second, TPOTp99: 30 * time.Millisecond}}, quiet)
	c2.Start()
	for i := 0; i < 50; i++ {
		c2.Observe("canary", 200, 100*time.Millisecond)
	}
	if v := c2.Evaluate(time.Now()); v.Decision != "advance" {
		t.Fatalf("no samples: verdict %+v", v)
	}
}
