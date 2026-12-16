# Benchmark result sets

Each result set below has a different execution environment. Don't mix their numbers.

| set | where | backend | orchestration | write-up | raw data |
|---|---|---|---|---|---|
| **A. Real GPU** (2026-12-16) | Vast.ai host, 4× RTX 4090 48 GB | real vLLM 0.11.0, Qwen2.5-7B-Instruct | plain processes, **no Kubernetes** | [GPU_RESULTS.md](GPU_RESULTS.md) | [gpu-4x4090-2026-12-16/](gpu-4x4090-2026-12-16/) |
| **A2. Real GPU, clean routing rerun** (2026-12-16) | same host as A | real vLLM 0.11.0, **prefix caching disabled** | plain processes, **no Kubernetes** | [GPU_RESULTS.md](GPU_RESULTS.md) §4c | [gpu-4x4090-clean-2026-12-16/](gpu-4x4090-clean-2026-12-16/) |
| **B. Local simulator** (2026-12-15) | local machine | `cmd/mockvllm` (time-scaled simulator) | plain processes, **no Kubernetes** | [RESULTS.md](RESULTS.md) | [local-mock-2026-12-15/](local-mock-2026-12-15/) |
| **C. Simulator canary on the GPU host** (2026-12-16) | the Vast.ai host from A, CPU only | `cmd/mockvllm` | plain processes | this file, below | [mock-on-gpu-host-2026-12-16/](mock-on-gpu-host-2026-12-16/) |
| **D. Gateway overhead vs mock backend** | local Linux container, 6 CPUs (as reported) | mock backend | unknown | this file, below | **not located** |
| **E. Kubernetes** | none | none | none | none | **no measurements exist** |

## A. Real GPU

See [GPU_RESULTS.md](GPU_RESULTS.md) for the environment, methodology, all tables and caveats.

Two caveats to know before quoting numbers:

- Before the loadgen fix, repeated runs reused prompts, so vLLM's prefix cache answered part of the prefill. Per-experiment hit rates are in `gpu-4x4090-2026-12-16/prefix-cache-by-experiment.md`.
- The `--enforce-eager` TPOT investigation (section 7b) found a reproducible ~5% decode regression that the TPOT SLO did not detect.

The routing numbers in A were confounded by prefix caching. **A2 holds the clean routing result (−66.0% median paired p99 TTFT at 20 QPS) and supersedes A's −77%/−79%.** A's routing data is kept unchanged for comparison.

`gpu-raw/` (gitignored) is an earlier, partial copy of the same data. It is superseded by `gpu-4x4090-2026-12-16/`.

## B. Local simulator (2026-12-15)

The raw files were copied unchanged from
`~/Documents/LLM Infra/llm-inference-gateway/bench/raw/`, which was written on 2026-12-15. This is the data behind [RESULTS.md](RESULTS.md).

Absolute latencies are time-scaled simulator numbers, not GPU numbers.

## C. Simulator canary on the GPU host (2026-12-16)

The run was `scripts/bench.sh canary` with 3 stable mock replicas and 1 canary, 24 QPS, steps 10/25%, 6 s analysis windows, at least 30 canary requests per verdict, and an SLO of p99 TTFT ≤ 1.5 s and errors ≤ 2%.

Timing runs from the gateway log line `canary rollout started` to the rollback or promote line.

| canary | outcome | start → decision | canary requests judged (lower bound of exposure) | client errors |
|---|---|---:|---:|---:|
| healthy | promoted | 23.0 s | 67 | 0 / 1,073 |
| erroring (5% HTTP 500) | rolled back: error rate above SLO | **11.0 s** | 37 | 1 / 1,073 |
| slow (4× prefill cost) | rolled back: p99 TTFT above SLO | **23.0 s** | 48 | 0 / 1,073 |

These are simulator numbers. Detection time depends on the window length and `min_requests`, not on the hardware.

## D. Gateway overhead vs a mock backend (reported, raw data not located)

These numbers were reported by the project author from a run on 2026-12-15 in a local Linux container with 6 CPUs:

| offered QPS | median gateway overhead | errors |
|---:|---:|---:|
| 1,000 | 0.11 ms | 0 |
| 2,000 | 0.07 ms | 0 |
| 4,000 | 0.09 ms | 0 |

**Provenance:** no raw files, scripts or configs for this run were found on this Mac. The search covered `~/Downloads`, `~/Documents`, `~/Desktop` and the rest of the home folder, excluding `~/Library`. The data may still be inside the container. It was **not** recreated or re-measured.

## E. Kubernetes

No Kubernetes benchmark has been run. The manifests in `deploy/k8s/` (GPU and kind variants), the headless-Service DNS discovery and the `warmer` readiness sidecar have **not** been measured in any result set above. All canary results (A and C) are process-level runs of the gateway's canary controller.
