# Benchmark results

All numbers were produced with `scripts/bench.sh` on a single laptop (Apple
M-series, 4 simulated vLLM replicas + gateway + load generator on the same
host). The replicas are `cmd/mockvllm`, **not real GPUs**: the simulator is
time-scaled so a run finishes in about a minute. Absolute latencies are
therefore not representative of any particular model or GPU. The comparisons
between policies are the point: every pair of runs sees the identical arrival
schedule and request mix (same seed).

## Setup

| | |
|---|---|
| Replicas | 4 × mock vLLM, `max_num_seqs`=16, KV cache 16,384 tokens, FCFS scheduler |
| Prefill | 150 µs/prompt token, serialized per replica |
| Decode | 8 ms/token at empty batch, up to 1.5× slower at full batch |
| Workload | Poisson arrivals, 70% short (64-token prompt, 32 output tokens), 30% long (2,000-token prompt, 256 output tokens), all streaming |
| TTFT | measured by the client: request sent → first token chunk received |
| Gateway | least-load: score = in-flight + 1.0 × `vllm:num_requests_waiting`, stats scraped every 100 ms |

## 1. Load-aware routing vs round-robin

`QPS=24 DURATION=60s SEED=<s> scripts/bench.sh routing` (admission off),
three seeds:

| seed | round-robin p99 TTFT | least-load p99 TTFT | change | round-robin p50 | least-load p50 |
|---:|---:|---:|---:|---:|---:|
| 42 | 1.426 s | 1.066 s | **−25%** | 0.233 s | 0.218 s |
| 7 | 1.922 s | 1.204 s | **−37%** | 0.301 s | 0.265 s |
| 1234 | 3.266 s | 1.610 s | **−51%** | 0.596 s | 0.301 s |

**Median reduction in p99 TTFT: 37%** (range 25–51%). Output throughput was
unchanged (±1%).

Why: round-robin keeps sending work to a replica whose KV cache is full of
long prompts, where it waits behind vLLM's FCFS queue; least-load sees that
replica's in-flight count and non-zero waiting queue and steers around it.

At 30 QPS the fleet is at or past capacity (p50 TTFT grows during the run).
Least-load still helps (−52%, −33%, −6% for the three seeds) but no routing
policy can fix sustained overload. That is the job of admission control.

## 2. Admission control under a 3× traffic spike

`BASE_QPS=15 PHASE_DURATION=30s scripts/bench.sh spike`: 15 → 45 → 15 QPS,
least-load routing, admission `max_inflight_per_backend=8`, `max_queue=32`,
`max_queue_wait=500ms`.

| admission | phase | sent | admitted | 429 | p99 TTFT (admitted) | max TTFT |
|---|---|---:|---:|---:|---:|---:|
| off | base (15 QPS) | 429 | 429 | 0 | 0.699 s | 1.071 s |
| off | **spike (45 QPS)** | 1392 | 1392 | 0 | **16.393 s** | 16.940 s |
| off | recover (15 QPS) | 470 | 470 | 0 | 16.437 s | 16.935 s |
| on | base (15 QPS) | 429 | 429 | 0 | 0.712 s | 0.779 s |
| on | **spike (45 QPS)** | 1392 | 796 | 596 | **1.293 s** | 1.812 s |
| on | recover (15 QPS) | 470 | 470 | 0 | 0.611 s | 1.034 s |

With shedding, **p99 TTFT for admitted requests stayed at 1.3 s during the
3× spike** (vs 16.4 s without), 43% of spike traffic received a fast 429 with
`Retry-After`, and there were no errors. Without admission control the backlog
built during the spike also poisoned the recovery phase (p99 16.4 s at
baseline load); with it, latency returned to normal immediately.

## 3. Cold-start protection (warm-up gating)

`DURATION=60s scripts/bench.sh coldstart`: 3 warm replicas serve 15 QPS; after
15 s a 4th replica starts. Its `/health` is 200 immediately, but its first 3
generations each take +3 s (simulated CUDA-graph capture/compilation).

| readiness | p99 TTFT | max TTFT | E2E p99 |
|---|---:|---:|---:|
| `/health` only | 3.303 s | 9.168 s | 5.93 s |
| warm-up gated | **0.770 s** | **1.304 s** | 3.31 s |

With gating, the gateway sends 3 warm-up generations (16/512/2048-token
prompts) to the new replica and makes it routable only after they succeed, so
no user request lands on the cold replica.

## 4. Canary with automated rollback

`scripts/bench.sh canary`: 3 stable replicas + 1 canary replica at 24 QPS for
45 s; steps 10% → 25%, 6 s analysis windows, at least 30 canary requests per
verdict, SLO p99 TTFT ≤ 1.5 s and error rate ≤ 2%.

| canary | outcome | analysis windows | client-visible errors |
|---|---|---|---:|
| healthy (same build) | **promoted** | 10%: hold, hold, advance → 25%: hold, promote | 0 / 1073 |
| erroring (5% HTTP 500) | **rolled back**: error rate above SLO | 10%: hold, hold, rollback | 2 / 1073 |
| slow (4× prefill cost) | **rolled back**: p99 TTFT above SLO | 10%: hold, hold, hold, rollback | 0 / 1073 |

Lessons from building this: (1) a hold must keep accumulating samples, or a
low-weight step never collects enough evidence to decide; (2) canary weight
must not exceed the canary's share of capacity. An early version shifted
100% of traffic to the single canary replica on promotion and "detected" the
resulting overload as a TTFT regression of a perfectly healthy build.

## Reproducing

```bash
make bench                                   # all scenarios, ~10 minutes
for s in 42 7 1234; do SEED=$s QPS=24 scripts/bench.sh routing; done
```

Raw per-request results (JSON) and gateway logs are written to `bench/raw/`.
