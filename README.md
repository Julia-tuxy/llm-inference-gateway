# llm-inference-gateway

A concurrent inference gateway, written in Go, that sits in front of a fleet of
[vLLM](https://github.com/vllm-project/vllm) replicas and routes
OpenAI-compatible **streaming** requests to them. It is built around one goal:
keep time to first token (TTFT) low and predictable while never wasting GPU
time on work nobody is waiting for.

```
                 ┌───────────────────────────── gateway ──────────────────────────────┐
 clients ──SSE──▶│ deadline ─▶ admission ─▶ canary split ─▶ least-load ─▶ stream proxy │──▶ vLLM replicas
   ◀── 429 ──────│  context     (bounded     (stable/canary   (in-flight +    (flush per  │     (stable / canary)
                 │              FIFO queue)   weights)         vLLM queue)      chunk)     │
                 │                                                                         │
                 │  health probes · /metrics scraper · warm-up gating · DNS discovery      │
                 │  canary analysis (TTFT p99, error rate) · Prometheus /metrics · admin   │
                 └─────────────────────────────────────────────────────────────────────────┘
```

## Features

- **Streaming proxy with cancellation propagation.** Each request runs under a
  context bounded by the client connection and its deadline
  (`X-Request-Timeout`, capped by config). The context is attached to the
  upstream request, so when a client disconnects or the deadline passes the
  vLLM connection is closed and vLLM aborts the sequence instead of generating
  tokens nobody will read. The remaining budget is forwarded upstream.
- **Load-aware routing.** Replicas are scored by the gateway's own live
  in-flight count plus vLLM's `vllm:num_requests_waiting`, scraped every
  ~250 ms (stale stats are ignored). Round-robin is available for comparison.
- **Admission control.** A gateway-wide concurrency limit
  (`max_inflight_per_backend × routable replicas`) with a bounded FIFO wait
  queue. Excess traffic is shed with `429` + `Retry-After` instead of piling
  into vLLM scheduler queues where it would raise TTFT for everyone.
- **Warm-up gating.** A replica that becomes healthy is routable only after a
  few real generations succeed, because vLLM's `/health` turns 200 before
  CUDA graphs and kernels are ready. In Kubernetes, the `warmer` sidecar applies
  the same check to pod readiness.
- **Canary rollouts with automated rollback.** Traffic is split between
  `stable` and `canary` pools; the canary weight steps up while each analysis
  window meets the TTFT p99 and error-rate SLOs, and drops to zero on the
  first breach.
- **Operability.** Prometheus metrics (TTFT/latency histograms, shed and
  cancellation counters, per-replica load), alert rules, an admin API, DNS
  discovery from headless Services, and Kubernetes manifests for GPU and
  GPU-free (kind) clusters.

## Results

Measured against simulated vLLM replicas (`cmd/mockvllm`), so absolute numbers
are time-scaled. See [bench/RESULTS.md](bench/RESULTS.md) for setup, full
tables and caveats.

Real-GPU measurements (Qwen2.5-7B-Instruct on 4× RTX 4090, process-level, no
Kubernetes) are in [bench/GPU_RESULTS.md](bench/GPU_RESULTS.md); the table below
is simulator-only. [bench/README.md](bench/README.md) lists every result set and
how they differ.

| scenario | baseline | with gateway feature |
|---|---|---|
| Mixed short/long workload, 24 QPS, 4 replicas | round-robin p99 TTFT | **−37%** median over 3 seeds (range −25% to −51%) with least-load |
| 3× traffic spike (15 → 45 QPS) | p99 TTFT 16.4 s, no shedding | **p99 TTFT 1.3 s** for admitted requests; 43% shed with 429 |
| Cold replica joins under load | p99 3.3 s / max 9.2 s TTFT | **p99 0.77 s / max 1.3 s** with warm-up gating |
| Canary: 5% errors / 4× slower prefill | n/a | both **rolled back automatically** at the 10% step; healthy build promoted |

## Quick start (no GPU needed)

```bash
make build
# two simulated vLLM replicas
./bin/mockvllm -addr :8001 & ./bin/mockvllm -addr :8002 &
# gateway (configs/gateway.yaml points at :8001 and :8002)
./bin/gateway -config configs/gateway.yaml &

curl -N localhost:8080/v1/completions \
  -H 'content-type: application/json' -H 'X-Request-Timeout: 30s' \
  -d '{"model":"mock-llm","prompt":"hello","max_tokens":16,"stream":true}'

curl -s localhost:9090/admin/backends     # per-replica state
curl -s localhost:9090/metrics | grep gateway_ttft
```

Against real vLLM, point `pools[].static` (or `pools[].dns`) at your
`vllm serve` endpoints.

## Configuration

See [configs/gateway.yaml](configs/gateway.yaml) for an annotated example. Key sections:

| section | what it controls |
|---|---|
| `pools` | named replica groups (`stable`, `canary`); `static` URLs and/or `dns: host:port` of a headless Service |
| `health` | `/health` probing thresholds; `/metrics` scrape interval for queue depth |
| `routing` | `least-load` or `round-robin`, `queue_weight`, `metrics_staleness`, retry attempts on connection failure |
| `admission` | `max_inflight_per_backend` (≈ vLLM `max_num_seqs` or lower), `max_queue`, `max_queue_wait` |
| `warmup` | prompt lengths and `max_tokens` of warm-up generations; model auto-discovered |
| `canary` | `steps` (percent), `step_interval`, `min_requests`, `slo.ttft_p99`, `slo.max_error_rate` |
| `timeouts` | default and maximum request deadline |

Clients may send `X-Request-Timeout` as a Go duration (`1500ms`, `30s`) or in
seconds (`30`, `0.5`).

## Kubernetes

```bash
kubectl apply -k deploy/k8s/gpu     # vLLM on GPUs + warmer sidecar + gateway
kubectl apply -k deploy/k8s/kind    # same topology with mock replicas
kubectl apply -f deploy/monitoring  # ServiceMonitor + PrometheusRule (Prometheus Operator)
```

- vLLM pods expose readiness through the `warmer` sidecar (`/ready` after
  warm-up), so the headless Service only lists warm replicas.
- Rolling updates use `maxUnavailable: 0` so capacity never drops while new
  pods warm up.
- **Canary:** scale `vllm-canary` (candidate image) to 1. When its pod is
  ready, the gateway starts the rollout and logs every verdict
  (`GET /admin/canary`). On rollback the canary weight drops to 0 and
  `CanaryRolledBack` fires. On promotion, roll `vllm-stable` to the candidate
  and scale the canary back to 0. Keep canary steps at or below the canary's
  share of capacity.

## Metrics

| metric | type | labels |
|---|---|---|
| `gateway_ttft_seconds` | histogram | pool |
| `gateway_request_duration_seconds` | histogram | pool |
| `gateway_requests_total` | counter | pool, backend, code (499 = client went away) |
| `gateway_upstream_cancellations_total` | counter | pool, reason (`client_disconnect`, `deadline`) |
| `gateway_shed_total` | counter | reason (`queue_full`, `queue_timeout`, `no_capacity`) |
| `gateway_admission_{limit,inflight,queue_depth}` | gauge | |
| `gateway_admission_wait_seconds` | histogram | |
| `gateway_backend_{inflight_requests,routable,warm,vllm_waiting,vllm_running}` | gauge | pool, backend |
| `gateway_backend_warmups_total`, `gateway_backend_warmup_seconds` | counter, histogram | pool, result |
| `gateway_canary_weight`, `gateway_canary_state` | gauge | state |

## Layout

```
cmd/gateway      the gateway
cmd/warmer       readiness sidecar for vLLM pods
cmd/mockvllm     vLLM simulator (FCFS scheduler, KV-cache limit, cold start, fault injection)
cmd/loadgen      open-loop Poisson load generator reporting TTFT percentiles
internal/proxy       streaming proxy, deadlines, cancellation, retries
internal/router      round-robin, least-load, canary split
internal/admission   bounded-queue concurrency limiter
internal/backend     pools, health probing, vLLM metrics scraping, warm-up gating, DNS discovery
internal/canary      rollout controller and SLO analysis
internal/warmup      warm-up generation probe
internal/metrics     Prometheus instrumentation
deploy/              Kubernetes manifests and Prometheus rules
scripts/bench.sh     benchmark scenarios
```

## Development

```bash
make all         # vet, test, build
make race        # tests with the race detector
make bench       # all benchmark scenarios (~10 min)
make docker      # single image containing all four binaries
```

## Limitations and next steps

- Routing does not yet consider prefix-cache affinity; for chat workloads with
  shared system prompts, consistent hashing on a prefix with load-aware
  fallback would improve cache hit rates.
- The least-load score counts requests, not tokens; weighting in-flight work
  by estimated prompt length could help further with very skewed workloads.
- A replica that restarts between two health probes is not detected as
  restarted and skips gateway-side warm-up (pod readiness via the sidecar
  still covers it in Kubernetes).
- Benchmarks use a simulator; validating the numbers on real GPUs is the
  obvious next step.
