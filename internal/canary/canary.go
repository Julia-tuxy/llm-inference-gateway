// Package canary implements progressive canary rollout with automated
// rollback driven by TTFT and error-rate SLOs.
//
// Traffic is split between a "stable" and a "canary" pool. While a rollout is
// progressing, the canary weight climbs through Steps (e.g. 5% → 25% → 50%).
// Passing the last step promotes the canary. At the end of every analysis window the controller judges only the
// requests the canary served in that window:
//
//   - p99 TTFT above SLO.TTFTp99, or
//   - error rate (5xx, including gateway 502/504 against the canary) above
//     SLO.MaxErrorRate
//
// triggers an immediate rollback: the canary weight drops to zero and the
// controller stays RolledBack until the canary pool is emptied (the bad
// deployment is removed) or an operator resets it. A window with fewer than
// MinRequests canary requests holds the current step instead of advancing
// and keeps accumulating samples into the next window, so a rollout cannot
// be promoted on too little evidence but low-traffic steps still converge.
package canary

import (
	"log/slog"
	"math"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// State of a rollout.
type State string

// Rollout states.
const (
	Idle        State = "idle"
	Progressing State = "progressing"
	Promoted    State = "promoted"
	RolledBack  State = "rolled_back"
)

// SLO thresholds a canary must meet at every step.
type SLO struct {
	TTFTp99      time.Duration
	MaxErrorRate float64
	// TPOTp99 bounds the p99 of per-request time per output token (mean
	// inter-token time after the first token). Zero disables the check.
	// TTFT alone misses regressions that only slow decode.
	TPOTp99 time.Duration
}

// Config configures the controller.
type Config struct {
	Steps        []int // canary weights in percent, ascending
	StepInterval time.Duration
	MinRequests  int
	SLO          SLO
	// AutoStart begins a rollout as soon as the canary pool has routable
	// replicas.
	AutoStart bool
}

// Verdict is the result of one analysis window.
type Verdict struct {
	At        time.Time     `json:"at"`
	Step      int           `json:"step"`
	Weight    int           `json:"weight_percent"`
	Requests  int           `json:"requests"`
	Errors    int           `json:"errors"`
	ErrorRate float64       `json:"error_rate"`
	TTFTp99   time.Duration `json:"ttft_p99_ns"`
	TPOTp99   time.Duration `json:"tpot_p99_ns"`
	Decision  string        `json:"decision"` // advance | promote | hold | rollback
	Reason    string        `json:"reason,omitempty"`
}

// Status is a snapshot for the admin API.
type Status struct {
	State         State     `json:"state"`
	Step          int       `json:"step"`
	WeightPercent float64   `json:"weight_percent"`
	Reason        string    `json:"reason,omitempty"`
	History       []Verdict `json:"history"`
}

const maxSamples = 20000

// Controller drives a canary rollout.
type Controller struct {
	cfg Config
	log *slog.Logger

	// HasCanary reports whether the canary pool currently has routable
	// replicas. OnWeightChange is called after every weight change.
	HasCanary      func() bool
	OnWeightChange func()

	weight atomic.Uint64 // float64 bits, 0..1

	mu      sync.Mutex
	state   State
	step    int
	reason  string
	history []Verdict
	// current analysis window (canary pool only)
	reqs, errs int
	ttfts      []float64
	tpots      []float64
}

// New constructs a controller in the Idle state.
func New(cfg Config, log *slog.Logger) *Controller {
	if len(cfg.Steps) == 0 {
		cfg.Steps = []int{5, 25, 50}
	}
	if cfg.StepInterval <= 0 {
		cfg.StepInterval = time.Minute
	}
	return &Controller{cfg: cfg, log: log, state: Idle}
}

// Weight is the fraction of traffic (0..1) to send to the canary pool.
func (c *Controller) Weight() float64 { return math.Float64frombits(c.weight.Load()) }

func (c *Controller) setWeightLocked(pct int) {
	c.weight.Store(math.Float64bits(float64(pct) / 100))
	if c.OnWeightChange != nil {
		go c.OnWeightChange()
	}
}

// Observe records a finished request served by pool.
func (c *Controller) Observe(pool string, status int, ttft time.Duration) {
	c.ObserveStream(pool, status, ttft, 0)
}

// ObserveStream records a finished request with its time per output token
// (0 if unknown, e.g. a single-token or non-streaming response).
func (c *Controller) ObserveStream(pool string, status int, ttft, tpot time.Duration) {
	if pool != "canary" || status == 499 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != Progressing {
		return
	}
	c.reqs++
	if status >= 500 {
		c.errs++
		return
	}
	if ttft > 0 && len(c.ttfts) < maxSamples {
		c.ttfts = append(c.ttfts, ttft.Seconds())
	}
	if tpot > 0 && len(c.tpots) < maxSamples {
		c.tpots = append(c.tpots, tpot.Seconds())
	}
}

// Start begins (or restarts) a rollout at the first step.
func (c *Controller) Start() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state, c.step, c.reason = Progressing, 0, ""
	c.resetWindowLocked()
	c.setWeightLocked(c.cfg.Steps[0])
	c.log.Info("canary rollout started", "weight_percent", c.cfg.Steps[0])
}

// Abort rolls back immediately.
func (c *Controller) Abort(reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rollbackLocked(reason)
}

// Reset returns to Idle with zero canary weight.
func (c *Controller) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state, c.step, c.reason = Idle, 0, ""
	c.resetWindowLocked()
	c.setWeightLocked(0)
}

func (c *Controller) rollbackLocked(reason string) {
	c.state, c.reason = RolledBack, reason
	c.setWeightLocked(0)
	c.log.Warn("canary rolled back", "reason", reason)
}

func (c *Controller) resetWindowLocked() {
	c.reqs, c.errs, c.ttfts, c.tpots = 0, 0, c.ttfts[:0], c.tpots[:0]
}

// Status returns a snapshot.
func (c *Controller) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Status{
		State: c.state, Step: c.step, WeightPercent: c.Weight() * 100,
		Reason: c.reason, History: append([]Verdict(nil), c.history...),
	}
}

// Run evaluates the rollout every StepInterval until stop is closed.
func (c *Controller) Run(stop <-chan struct{}) {
	t := time.NewTicker(c.cfg.StepInterval)
	defer t.Stop()
	// Poll membership more often than the analysis interval so auto-start
	// and reset react quickly.
	poll := time.NewTicker(time.Second)
	defer poll.Stop()
	for {
		select {
		case <-stop:
			return
		case <-poll.C:
			c.reconcileMembership()
		case <-t.C:
			c.Evaluate(time.Now())
		}
	}
}

func (c *Controller) reconcileMembership() {
	if c.HasCanary == nil {
		return
	}
	has := c.HasCanary()
	c.mu.Lock()
	state := c.state
	c.mu.Unlock()
	switch {
	case !has && state != Idle:
		// Canary deployment removed (after promotion or rollback): reset.
		c.log.Info("canary pool empty; resetting rollout", "previous_state", state)
		c.Reset()
	case has && state == Idle && c.cfg.AutoStart:
		c.Start()
	}
}

// Evaluate judges the current analysis window. Exported for tests.
func (c *Controller) Evaluate(now time.Time) Verdict {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := Verdict{At: now, Step: c.step, Requests: c.reqs, Errors: c.errs}
	if c.state != Progressing {
		v.Decision = "none"
		return v
	}
	v.Weight = c.cfg.Steps[c.step]
	if c.reqs > 0 {
		v.ErrorRate = float64(c.errs) / float64(c.reqs)
	}
	v.TTFTp99 = time.Duration(p99(c.ttfts) * float64(time.Second))
	v.TPOTp99 = time.Duration(p99(c.tpots) * float64(time.Second))
	if v.Requests >= c.cfg.MinRequests {
		// Enough evidence: judge it and start a fresh window. On hold, the
		// window keeps accumulating so low-traffic steps still converge.
		c.resetWindowLocked()
	}

	switch {
	case v.Requests >= c.cfg.MinRequests && v.ErrorRate > c.cfg.SLO.MaxErrorRate:
		v.Decision, v.Reason = "rollback", "error rate above SLO"
		c.rollbackLocked(v.Reason)
	case v.Requests >= c.cfg.MinRequests && c.cfg.SLO.TTFTp99 > 0 && v.TTFTp99 > c.cfg.SLO.TTFTp99:
		v.Decision, v.Reason = "rollback", "p99 TTFT above SLO"
		c.rollbackLocked(v.Reason)
	case v.Requests >= c.cfg.MinRequests && c.cfg.SLO.TPOTp99 > 0 && v.TPOTp99 > c.cfg.SLO.TPOTp99:
		v.Decision, v.Reason = "rollback", "p99 TPOT above SLO"
		c.rollbackLocked(v.Reason)
	case v.Requests < c.cfg.MinRequests:
		v.Decision, v.Reason = "hold", "not enough canary traffic to judge"
	case c.step == len(c.cfg.Steps)-1:
		// Promotion approves the new version; it does not shift all traffic
		// onto the (usually small) canary pool, which would overload it.
		// The deploy pipeline rolls the stable Deployment to the new version
		// and removes the canary, at which point the controller resets.
		v.Decision = "promote"
		c.state = Promoted
		c.log.Info("canary promoted", "weight_percent", c.cfg.Steps[c.step])
	default:
		v.Decision = "advance"
		c.step++
		c.setWeightLocked(c.cfg.Steps[c.step])
		c.log.Info("canary advanced", "weight_percent", c.cfg.Steps[c.step])
	}
	c.history = append(c.history, v)
	if len(c.history) > 100 {
		c.history = c.history[len(c.history)-100:]
	}
	c.log.Info("canary analysis", "decision", v.Decision, "requests", v.Requests,
		"error_rate", v.ErrorRate, "ttft_p99", v.TTFTp99.String(), "tpot_p99", v.TPOTp99.String(), "weight_percent", v.Weight)
	return v
}

func p99(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	c := append([]float64(nil), xs...)
	sort.Float64s(c)
	i := int(math.Ceil(0.99*float64(len(c)))) - 1
	if i < 0 {
		i = 0
	}
	return c[i]
}
