// Package loadgen is an open-loop load generator for OpenAI-compatible
// streaming endpoints. Arrivals follow a Poisson process so that, unlike a
// closed-loop generator, a slow server does not slow down the offered load
// (avoiding coordinated omission).
package loadgen

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Phase is a period of constant offered load.
type Phase struct {
	Name     string        `json:"name"`
	Duration time.Duration `json:"duration"`
	QPS      float64       `json:"qps"`
}

// ParsePhases parses "name:dur@qps,..." e.g. "base:20s@15,spike:20s@45".
// The name is optional.
func ParsePhases(s string) ([]Phase, error) {
	var out []Phase
	for i, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		name := fmt.Sprintf("p%d", i)
		if j := strings.IndexByte(part, ':'); j >= 0 {
			name, part = part[:j], part[j+1:]
		}
		at := strings.IndexByte(part, '@')
		if at < 0 {
			return nil, fmt.Errorf("phase %q: want dur@qps", part)
		}
		d, err := time.ParseDuration(part[:at])
		if err != nil {
			return nil, err
		}
		q, err := strconv.ParseFloat(part[at+1:], 64)
		if err != nil {
			return nil, err
		}
		out = append(out, Phase{Name: name, Duration: d, QPS: q})
	}
	return out, nil
}

// Workload describes the request mix.
type Workload struct {
	Model string
	// LongFraction of requests use the long prompt / output lengths.
	LongFraction      float64
	ShortPromptTokens int
	LongPromptTokens  int
	ShortMaxTokens    int
	LongMaxTokens     int
	// IgnoreEOS asks vLLM to always generate max_tokens, so output lengths
	// are fixed and runs are comparable on a real model.
	IgnoreEOS bool
	// UniquePrompts prefixes every prompt with a per-request id so that
	// vLLM's automatic prefix caching cannot skip prefill.
	UniquePrompts bool
	// PromptNonce, if non-zero, replaces the random per-run nonce so two runs
	// (e.g. two routing policies) can send byte-identical prompt traces.
	PromptNonce uint64
}

// Config configures a run.
type Config struct {
	URL      string // full endpoint URL, e.g. http://localhost:8080/v1/completions
	Phases   []Phase
	Workload Workload
	Timeout  time.Duration
	Seed     uint64
	// Warmup requests are sent (and discarded) before measuring.
	Warmup int
}

// Result is one request's outcome.
type Result struct {
	Phase  string        `json:"phase"`
	Kind   string        `json:"kind"` // short | long
	Start  time.Duration `json:"start"`
	Status int           `json:"status"` // 0 = transport error
	TTFT   time.Duration `json:"ttft"`   // to first token chunk; 0 if none
	E2E    time.Duration `json:"e2e"`
	Tokens int           `json:"tokens"`
	Err    string        `json:"err,omitempty"`
}

// Run executes the load test and returns every request's result.
func Run(ctx context.Context, cfg Config) []Result {
	client := &http.Client{Transport: &http.Transport{
		MaxIdleConns:        4096,
		MaxIdleConnsPerHost: 4096,
		IdleConnTimeout:     90 * time.Second,
		DisableCompression:  true,
	}}
	rng := rand.New(rand.NewPCG(cfg.Seed, cfg.Seed^0x9e3779b97f4a7c15))

	var warm sync.WaitGroup
	for i := 0; i < cfg.Warmup; i++ {
		warm.Add(1)
		go func() {
			defer warm.Done()
			one(ctx, client, cfg, "warmup", "short", 0, time.Now())
		}()
	}
	warm.Wait()

	var (
		mu      sync.Mutex
		results []Result
		wg      sync.WaitGroup
	)
	t0 := time.Now()
	offset := time.Duration(0)
	for _, ph := range cfg.Phases {
		end := offset + ph.Duration
		next := offset
		for {
			if ph.QPS <= 0 {
				break
			}
			next += time.Duration(rng.ExpFloat64() / ph.QPS * float64(time.Second))
			if next >= end {
				break
			}
			if d := time.Until(t0.Add(next)); d > 0 {
				select {
				case <-time.After(d):
				case <-ctx.Done():
					wg.Wait()
					return results
				}
			}
			kind := "short"
			if rng.Float64() < cfg.Workload.LongFraction {
				kind = "long"
			}
			wg.Add(1)
			go func(phase, kind string, at time.Duration) {
				defer wg.Done()
				r := one(ctx, client, cfg, phase, kind, at, time.Now())
				mu.Lock()
				results = append(results, r)
				mu.Unlock()
			}(ph.Name, kind, next)
		}
		offset = end
		if d := time.Until(t0.Add(offset)); d > 0 {
			time.Sleep(d)
		}
	}
	wg.Wait()
	sort.Slice(results, func(i, j int) bool { return results[i].Start < results[j].Start })
	return results
}

// promptOf builds a prompt of roughly n tokens (~4 characters per token).
func promptOf(n int) string {
	return strings.Repeat("lore", n)
}

var reqSeq atomic.Uint64

// runNonce makes unique prompts unique across runs too: without it every
// run sends "request 1", "request 2", ... again and replicas that served an
// earlier run answer prefill from their prefix cache. It is independent of
// the seed, so arrival schedule and request mix stay reproducible.
var runNonce = rand.Uint64()

func one(ctx context.Context, client *http.Client, cfg Config, phase, kind string, at time.Duration, start time.Time) Result {
	w := cfg.Workload
	pt, mt := w.ShortPromptTokens, w.ShortMaxTokens
	if kind == "long" {
		pt, mt = w.LongPromptTokens, w.LongMaxTokens
	}
	prompt := promptOf(pt)
	if w.UniquePrompts {
		nonce := runNonce
		if w.PromptNonce != 0 {
			nonce = w.PromptNonce
		}
		prompt = fmt.Sprintf("request %016x-%d: %s", nonce, reqSeq.Add(1), prompt)
	}
	payload := map[string]any{
		"model": w.Model, "prompt": prompt, "max_tokens": mt, "stream": true,
	}
	if w.IgnoreEOS {
		payload["ignore_eos"] = true
	}
	body, _ := json.Marshal(payload)
	res := Result{Phase: phase, Kind: kind, Start: at}

	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.URL, bytes.NewReader(body))
	if err != nil {
		res.Err = err.Error()
		return res
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		res.Err = err.Error()
		res.E2E = time.Since(start)
		return res
	}
	defer resp.Body.Close()
	res.Status = resp.StatusCode
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		res.E2E = time.Since(start)
		return res
	}
	br := bufio.NewReader(resp.Body)
	for {
		line, err := br.ReadString('\n')
		if strings.HasPrefix(line, "data: {") {
			if res.Tokens == 0 {
				res.TTFT = time.Since(start)
			}
			res.Tokens++
		}
		if err != nil {
			if err != io.EOF {
				res.Err = err.Error()
			}
			break
		}
	}
	res.E2E = time.Since(start)
	return res
}

// Summary aggregates results for a subset of requests.
type Summary struct {
	Label     string  `json:"label"`
	Sent      int     `json:"sent"`
	OK        int     `json:"ok"`
	Shed      int     `json:"shed_429"`
	Errors    int     `json:"errors"`
	TTFTp50   float64 `json:"ttft_p50_s"`
	TTFTp90   float64 `json:"ttft_p90_s"`
	TTFTp99   float64 `json:"ttft_p99_s"`
	TTFTMax   float64 `json:"ttft_max_s"`
	E2Ep99    float64 `json:"e2e_p99_s"`
	TokPerSec float64 `json:"output_tok_per_s"`
}

// Summarize computes a Summary over results that satisfy keep.
func Summarize(label string, rs []Result, keep func(Result) bool) Summary {
	s := Summary{Label: label}
	var ttft, e2e []float64
	var tokens int
	var first, last time.Duration = -1, 0
	for _, r := range rs {
		if keep != nil && !keep(r) {
			continue
		}
		s.Sent++
		switch {
		case r.Status == http.StatusOK && r.Err == "" && r.Tokens > 0:
			s.OK++
			ttft = append(ttft, r.TTFT.Seconds())
			e2e = append(e2e, r.E2E.Seconds())
			tokens += r.Tokens
			if first < 0 || r.Start < first {
				first = r.Start
			}
			if end := r.Start + r.E2E; end > last {
				last = end
			}
		case r.Status == http.StatusTooManyRequests:
			s.Shed++
		default:
			s.Errors++
		}
	}
	s.TTFTp50 = Percentile(ttft, 50)
	s.TTFTp90 = Percentile(ttft, 90)
	s.TTFTp99 = Percentile(ttft, 99)
	s.TTFTMax = Percentile(ttft, 100)
	s.E2Ep99 = Percentile(e2e, 99)
	if span := (last - first).Seconds(); span > 0 {
		s.TokPerSec = float64(tokens) / span
	}
	return s
}

// Percentile returns the p-th percentile (nearest-rank) of xs.
func Percentile(xs []float64, p float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	c := append([]float64(nil), xs...)
	sort.Float64s(c)
	rank := int(p/100*float64(len(c)) + 0.999999)
	if rank < 1 {
		rank = 1
	}
	if rank > len(c) {
		rank = len(c)
	}
	return c[rank-1]
}

// FormatTable renders summaries as a Markdown table.
func FormatTable(ss []Summary) string {
	var b strings.Builder
	b.WriteString("| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |\n")
	b.WriteString("|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|\n")
	for _, s := range ss {
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %.3fs | %.3fs | %.3fs | %.3fs | %.2fs | %.0f |\n",
			s.Label, s.Sent, s.OK, s.Shed, s.Errors, s.TTFTp50, s.TTFTp90, s.TTFTp99, s.TTFTMax, s.E2Ep99, s.TokPerSec)
	}
	return b.String()
}
