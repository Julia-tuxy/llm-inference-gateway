// Command loadgen drives open-loop streaming load against a gateway or a
// vLLM server and reports client-observed TTFT percentiles.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"time"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/loadgen"
)

func main() {
	var (
		url     = flag.String("url", "http://localhost:8080/v1/completions", "endpoint URL")
		phases  = flag.String("phases", "run:60s@20", "load phases: name:duration@qps,...")
		label   = flag.String("label", "run", "label for the summary rows")
		out     = flag.String("out", "", "write raw results + summaries as JSON to this file")
		timeout = flag.Duration("timeout", 60*time.Second, "per-request timeout")
		seed    = flag.Uint64("seed", 42, "random seed (same seed => same arrival schedule and mix)")
		warmup  = flag.Int("warmup", 8, "warm-up requests before measuring")
		w       = loadgen.Workload{}
	)
	flag.StringVar(&w.Model, "model", "mock-llm", "model name")
	flag.Float64Var(&w.LongFraction, "long-frac", 0.3, "fraction of long requests")
	flag.IntVar(&w.ShortPromptTokens, "short-prompt", 64, "short prompt tokens")
	flag.IntVar(&w.LongPromptTokens, "long-prompt", 2000, "long prompt tokens")
	flag.IntVar(&w.ShortMaxTokens, "short-max", 32, "short max_tokens")
	flag.IntVar(&w.LongMaxTokens, "long-max", 256, "long max_tokens")
	flag.BoolVar(&w.IgnoreEOS, "ignore-eos", false, "send ignore_eos=true (fixed output length on real vLLM)")
	flag.BoolVar(&w.UniquePrompts, "unique-prompts", false, "make every prompt unique to defeat vLLM prefix caching")
	flag.Uint64Var(&w.PromptNonce, "prompt-nonce", 0, "fixed nonce for -unique-prompts (0 = random per run); same nonce + seed = identical prompt trace")
	flag.Parse()

	ps, err := loadgen.ParsePhases(*phases)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	rs := loadgen.Run(ctx, loadgen.Config{URL: *url, Phases: ps, Workload: w, Timeout: *timeout, Seed: *seed, Warmup: *warmup})

	sums := []loadgen.Summary{loadgen.Summarize(*label+"/all", rs, nil)}
	if len(ps) > 1 {
		for _, p := range ps {
			name := p.Name
			sums = append(sums, loadgen.Summarize(*label+"/"+name, rs, func(r loadgen.Result) bool { return r.Phase == name }))
		}
	}
	for _, k := range []string{"short", "long"} {
		kind := k
		sums = append(sums, loadgen.Summarize(*label+"/"+kind, rs, func(r loadgen.Result) bool { return r.Kind == kind }))
	}
	fmt.Print(loadgen.FormatTable(sums))

	if *out != "" {
		f, err := os.Create(*out)
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{"phases": ps, "summaries": sums, "results": rs})
	}
}
