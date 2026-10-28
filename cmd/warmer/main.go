// Command warmer is a sidecar that gates a vLLM pod's readiness on real
// inference rather than on /health.
//
// Run it next to vLLM in the same pod and point the pod's readinessProbe at
// the sidecar's /ready. The sidecar waits for vLLM's /health, sends a few
// warm-up generations, and only then reports ready, so the Service (and the
// gateway's DNS discovery) never sends user traffic to a cold replica. It
// keeps watching /health afterwards; if vLLM becomes unhealthy the pod goes
// unready and is warmed again once it recovers.
package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/warmup"
)

func main() {
	var (
		target   = flag.String("target", "http://localhost:8000", "vLLM base URL")
		listen   = flag.String("listen", ":8090", "address for /ready and /live")
		interval = flag.Duration("interval", 2*time.Second, "health poll interval")
		model    = flag.String("model", "", "model name (default: discover from /v1/models)")
		prompts  = flag.String("prompt-tokens", "16,512,2048", "comma-separated warm-up prompt lengths")
		maxTok   = flag.Int("max-tokens", 8, "max_tokens per warm-up request")
		timeout  = flag.Duration("timeout", 5*time.Minute, "warm-up timeout")
	)
	flag.Parse()
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	base, err := url.Parse(*target)
	if err != nil {
		log.Error("bad target", "err", err)
		os.Exit(1)
	}
	var lengths []int
	for _, p := range strings.Split(*prompts, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			log.Error("bad -prompt-tokens", "err", err)
			os.Exit(1)
		}
		lengths = append(lengths, n)
	}
	cfg := warmup.Config{Model: *model, PromptTokens: lengths, MaxTokens: *maxTok, Timeout: *timeout}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var ready atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("/live", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("/ready", func(w http.ResponseWriter, _ *http.Request) {
		if !ready.Load() {
			http.Error(w, "warming", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	srv := &http.Server{Addr: *listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("listen", "err", err)
			os.Exit(1)
		}
	}()

	client := &http.Client{}
	healthy := func() bool {
		hctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(hctx, http.MethodGet, base.JoinPath("/health").String(), nil)
		resp, err := client.Do(req)
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}

	t := time.NewTicker(*interval)
	defer t.Stop()
	for {
		switch ok := healthy(); {
		case ok && !ready.Load():
			start := time.Now()
			log.Info("vLLM healthy; warming up")
			if err := warmup.Run(ctx, client, base, cfg); err != nil {
				log.Warn("warm-up failed; retrying", "err", err)
				break
			}
			ready.Store(true)
			log.Info("warm-up complete; reporting ready", "took", time.Since(start).String())
		case !ok && ready.Load():
			ready.Store(false)
			log.Warn("vLLM unhealthy; reporting not ready")
		}
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = srv.Shutdown(shutdownCtx)
			return
		case <-t.C:
		}
	}
}
