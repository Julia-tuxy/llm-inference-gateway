// Command mockvllm runs a simulated vLLM replica for local testing and
// benchmarking.
package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/mockvllm"
)

func main() {
	cfg := mockvllm.DefaultConfig()
	addr := flag.String("addr", ":8000", "listen address")
	flag.StringVar(&cfg.Model, "model", cfg.Model, "served model name")
	flag.IntVar(&cfg.Slots, "slots", cfg.Slots, "max concurrently running sequences (max_num_seqs)")
	flag.IntVar(&cfg.KVCacheTokens, "kv-cache-tokens", cfg.KVCacheTokens, "KV-cache capacity in tokens (0 = unlimited)")
	flag.DurationVar(&cfg.PrefillPerToken, "prefill-per-token", cfg.PrefillPerToken, "prefill cost per prompt token")
	flag.DurationVar(&cfg.DecodeStep, "decode-step", cfg.DecodeStep, "decode time per output token at empty batch")
	flag.Float64Var(&cfg.DecodeSlowdown, "decode-slowdown", cfg.DecodeSlowdown, "decode step slowdown at full batch")
	flag.DurationVar(&cfg.StartupDelay, "startup-delay", cfg.StartupDelay, "time /health reports 503 after start")
	flag.IntVar(&cfg.ColdStartRequests, "cold-start-requests", cfg.ColdStartRequests, "initial requests that pay the cold-start penalty")
	flag.DurationVar(&cfg.ColdStartPenalty, "cold-start-penalty", cfg.ColdStartPenalty, "extra latency per cold-start request")
	flag.Float64Var(&cfg.ErrorRate, "error-rate", cfg.ErrorRate, "fraction of requests failed with HTTP 500")
	flag.Parse()

	s := mockvllm.New(cfg)
	log.Printf("mock vLLM %q listening on %s (slots=%d)", cfg.Model, *addr, cfg.Slots)
	log.Fatal(http.ListenAndServe(*addr, s.Handler()))
}
