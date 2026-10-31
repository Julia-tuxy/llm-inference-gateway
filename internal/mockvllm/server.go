// Package mockvllm implements a small simulator of a vLLM OpenAI-compatible
// server. It is used for tests and for benchmarking routing policies without
// GPUs.
//
// The model is deliberately simple but captures the dynamics that matter to a
// router:
//
//   - A replica runs at most Slots sequences at once (vLLM's max_num_seqs),
//     and only as many as fit in its KV cache (KVCacheTokens). Extra requests
//     wait in a FCFS queue (vllm:num_requests_waiting).
//   - Prefill is compute bound and is serialized per replica; its cost scales
//     with prompt length. A long prompt therefore delays the first token of
//     every request that arrives behind it on the same replica.
//   - Decode emits one token per step; the step gets slower as the batch fills.
//   - When the client disconnects, the sequence is aborted and its slot freed.
package mockvllm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Config tunes the simulated replica.
type Config struct {
	Model string
	// Slots is the maximum number of concurrently running sequences.
	Slots int
	// KVCacheTokens is the KV-cache capacity in tokens; 0 means unlimited.
	KVCacheTokens int
	// PrefillPerToken is the prefill cost of one prompt token.
	PrefillPerToken time.Duration
	// DecodeStep is the time per output token with an empty batch.
	DecodeStep time.Duration
	// DecodeSlowdown scales the decode step by (1 + DecodeSlowdown*running/Slots).
	DecodeSlowdown float64
	// StartupDelay is how long /health returns 503 after start.
	StartupDelay time.Duration
	// ColdStartRequests is how many initial requests pay ColdStartPenalty on
	// top of prefill. It models CUDA-graph capture, torch.compile and memory
	// pool growth on a fresh vLLM process: /health is already 200, but the
	// first generations are dramatically slower and, because the GPU is busy,
	// everything queued behind them waits too.
	ColdStartRequests int
	ColdStartPenalty  time.Duration
	// ErrorRate is the fraction of generation requests answered with 500,
	// for exercising canary rollback.
	ErrorRate float64
}

// DefaultConfig returns a configuration roughly shaped like a 7-8B model on a
// single GPU, sped up so benchmarks finish quickly.
func DefaultConfig() Config {
	return Config{
		Model:           "mock-llm",
		Slots:           16,
		KVCacheTokens:   16384,
		PrefillPerToken: 150 * time.Microsecond,
		DecodeStep:      8 * time.Millisecond,
		DecodeSlowdown:  0.5,
	}
}

// Server is a simulated vLLM replica.
type Server struct {
	cfg      Config
	started  time.Time
	sched    *scheduler
	prefill  sync.Mutex
	coldLeft int // guarded by prefill

	success   atomic.Int64
	aborted   atomic.Int64
	genTokens atomic.Int64
	promptTok atomic.Int64
}

// New creates a simulated replica.
func New(cfg Config) *Server {
	if cfg.Slots <= 0 {
		cfg.Slots = 16
	}
	if cfg.Model == "" {
		cfg.Model = "mock-llm"
	}
	return &Server{
		cfg:      cfg,
		started:  time.Now(),
		sched:    &scheduler{maxSeqs: cfg.Slots, kvCap: cfg.KVCacheTokens},
		coldLeft: cfg.ColdStartRequests,
	}
}

// Handler returns the HTTP handler exposing the vLLM-compatible API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/metrics", s.handleMetrics)
	mux.HandleFunc("/v1/models", s.handleModels)
	mux.HandleFunc("/v1/completions", func(w http.ResponseWriter, r *http.Request) { s.handleGenerate(w, r, false) })
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) { s.handleGenerate(w, r, true) })
	return mux
}

// Stats is a snapshot of the replica's counters.
type Stats struct {
	Running, Waiting, KVUsed, Success, Aborted, GeneratedTokens int64
}

// Stats returns current counters.
func (s *Server) Stats() Stats {
	run, wait, kv := s.sched.stats()
	return Stats{
		Running: int64(run), Waiting: int64(wait), KVUsed: int64(kv), Success: s.success.Load(),
		Aborted: s.aborted.Load(), GeneratedTokens: s.genTokens.Load(),
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	if time.Since(s.started) < s.cfg.StartupDelay {
		http.Error(w, "starting", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleModels(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"object":"list","data":[{"id":%q,"object":"model"}]}`, s.cfg.Model)
}

func (s *Server) handleMetrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	m := s.cfg.Model
	run, wait, kv := s.sched.stats()
	usage := 0.0
	if s.cfg.KVCacheTokens > 0 {
		usage = float64(kv) / float64(s.cfg.KVCacheTokens)
	}
	fmt.Fprintf(w, "# HELP vllm:num_requests_running Number of requests currently running on GPU.\n# TYPE vllm:num_requests_running gauge\n")
	fmt.Fprintf(w, "vllm:num_requests_running{model_name=%q} %d\n", m, run)
	fmt.Fprintf(w, "# HELP vllm:num_requests_waiting Number of requests waiting to be processed.\n# TYPE vllm:num_requests_waiting gauge\n")
	fmt.Fprintf(w, "vllm:num_requests_waiting{model_name=%q} %d\n", m, wait)
	fmt.Fprintf(w, "# TYPE vllm:gpu_cache_usage_perc gauge\nvllm:gpu_cache_usage_perc{model_name=%q} %.4f\n", m, usage)
	fmt.Fprintf(w, "# TYPE vllm:request_success_total counter\nvllm:request_success_total{model_name=%q} %d\n", m, s.success.Load())
	fmt.Fprintf(w, "# TYPE vllm:generation_tokens_total counter\nvllm:generation_tokens_total{model_name=%q} %d\n", m, s.genTokens.Load())
	fmt.Fprintf(w, "# TYPE vllm:prompt_tokens_total counter\nvllm:prompt_tokens_total{model_name=%q} %d\n", m, s.promptTok.Load())
	fmt.Fprintf(w, "# TYPE mock:aborted_requests_total counter\nmock:aborted_requests_total{model_name=%q} %d\n", m, s.aborted.Load())
}

type genRequest struct {
	Model    string          `json:"model"`
	Prompt   json.RawMessage `json:"prompt"`
	Messages []struct {
		Content string `json:"content"`
	} `json:"messages"`
	MaxTokens int  `json:"max_tokens"`
	Stream    bool `json:"stream"`
}

// promptChars returns the prompt length in characters.
func (g *genRequest) promptChars() int {
	n := 0
	for _, m := range g.Messages {
		n += len(m.Content)
	}
	if len(g.Prompt) > 0 {
		var one string
		var many []string
		if json.Unmarshal(g.Prompt, &one) == nil {
			n += len(one)
		} else if json.Unmarshal(g.Prompt, &many) == nil {
			for _, p := range many {
				n += len(p)
			}
		}
	}
	return n
}

// EstimateTokens approximates the token count of a text length (~4 chars/token).
func EstimateTokens(chars int) int {
	t := (chars + 3) / 4
	if t < 1 {
		t = 1
	}
	return t
}

func (s *Server) handleGenerate(w http.ResponseWriter, r *http.Request, chat bool) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var req genRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
		return
	}
	if req.MaxTokens <= 0 {
		req.MaxTokens = 16
	}
	promptTokens := EstimateTokens(req.promptChars())
	ctx := r.Context()
	if s.cfg.ErrorRate > 0 && rand.Float64() < s.cfg.ErrorRate {
		http.Error(w, `{"error":"injected failure"}`, http.StatusInternalServerError)
		return
	}

	// Admission into the running batch (FCFS, slot + KV-cache bound).
	release, err := s.sched.admit(ctx, promptTokens+req.MaxTokens)
	if err != nil {
		s.aborted.Add(1)
		return
	}
	defer release()

	// Prefill: serialized compute on the "GPU".
	s.prefill.Lock()
	cost := time.Duration(promptTokens) * s.cfg.PrefillPerToken
	cold := s.coldLeft > 0
	if cold {
		cost += s.cfg.ColdStartPenalty
	}
	err = sleepCtx(ctx, cost)
	if cold && err == nil {
		s.coldLeft--
	}
	s.prefill.Unlock()
	if err != nil {
		s.aborted.Add(1)
		return
	}
	s.promptTok.Add(int64(promptTokens))

	id := fmt.Sprintf("cmpl-%d", time.Now().UnixNano())
	if req.Stream {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
	}
	rc := http.NewResponseController(w)
	var text strings.Builder
	for i := 0; i < req.MaxTokens; i++ {
		if i > 0 {
			step := float64(s.cfg.DecodeStep) * (1 + s.cfg.DecodeSlowdown*float64(s.runningNow())/float64(s.cfg.Slots))
			if err := sleepCtx(ctx, time.Duration(step)); err != nil {
				s.aborted.Add(1)
				return
			}
		}
		s.genTokens.Add(1)
		tok := fmt.Sprintf(" tok%d", i)
		if !req.Stream {
			text.WriteString(tok)
			continue
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", chunkJSON(id, s.cfg.Model, tok, chat)); err != nil {
			s.aborted.Add(1)
			return
		}
		_ = rc.Flush()
	}
	s.success.Add(1)
	if req.Stream {
		fmt.Fprint(w, "data: [DONE]\n\n")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	resp := map[string]any{
		"id": id, "model": s.cfg.Model,
		"usage": map[string]int{"prompt_tokens": promptTokens, "completion_tokens": req.MaxTokens},
	}
	if chat {
		resp["object"] = "chat.completion"
		resp["choices"] = []any{map[string]any{"index": 0, "message": map[string]string{"role": "assistant", "content": text.String()}, "finish_reason": "length"}}
	} else {
		resp["object"] = "text_completion"
		resp["choices"] = []any{map[string]any{"index": 0, "text": text.String(), "finish_reason": "length"}}
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func chunkJSON(id, model, tok string, chat bool) string {
	var v map[string]any
	if chat {
		v = map[string]any{"id": id, "object": "chat.completion.chunk", "model": model,
			"choices": []any{map[string]any{"index": 0, "delta": map[string]string{"content": tok}}}}
	} else {
		v = map[string]any{"id": id, "object": "text_completion", "model": model,
			"choices": []any{map[string]any{"index": 0, "text": tok}}}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) runningNow() int {
	run, _, _ := s.sched.stats()
	return run
}
