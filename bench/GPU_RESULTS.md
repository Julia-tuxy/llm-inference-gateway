# Real-GPU results: Qwen2.5-7B-Instruct on 4× RTX 4090 (2026-12-16)

This file covers only the **real-GPU** experiments. They are kept apart from the
simulator results in [RESULTS.md](RESULTS.md). See [README.md](README.md) in this
directory for an index of every result set and how they differ.

**Scope.** Every number here was measured on one rented Vast.ai host. All
processes ran directly in the container: 4 `vllm serve` processes, the gateway
and the load generator. **No Kubernetes was involved.** The k8s manifests,
headless-Service discovery and the `warmer` sidecar were not exercised. The
instance is an unprivileged container with no container engine.

Raw data: [gpu-4x4090-2026-12-16/](gpu-4x4090-2026-12-16/). Hardware and software
snapshots are in its `env/` directory.

## 1. Environment

| | |
|---|---|
| Host | Vast.ai container, Ubuntu 24.04, Intel Xeon Gold 6330 (112 logical CPUs visible), 503 GB host RAM, cgroup memory limit 342 GiB |
| GPUs | 4× RTX 4090 with **48 GB** each (49,140 MiB; not the stock 24 GB), driver 595.104.02, PCIe Gen4 x16, no NVLink |
| Disk | 16 GB overlay root; 125 GB `/dev/shm` tmpfs (mounted `noexec`) |
| Software | vLLM 0.11.0, torch 2.8.0+cu128, transformers 4.57.6 (pinned `<5`; transformers 5.x breaks vLLM 0.11), Go 1.23.4, gateway at commit `76cb330` plus the uncommitted script changes listed in section 9 |
| Model | `Qwen/Qwen2.5-7B-Instruct`, bf16, snapshot `a09a35458c702b33eeacc393d103063234e8bc28`, stored in `/dev/shm/hf` |
| Replicas | 4 independent `vllm serve` processes, one per GPU (`CUDA_VISIBLE_DEVICES=i`), ports 8001–8004, `--max-num-seqs 16 --max-model-len 8192 --gpu-memory-utilization 0.90`. Per replica: 28 GiB KV cache, 524,288 tokens |
| Storage layout | vLLM venv on root (9.3 GB). Model, HF cache, uv download cache, `TMPDIR` and Go caches in `/dev/shm`. The venv can't live in `/dev/shm` because tmpfs is `noexec`. Peak root use: 9.9 GB of 16 GB |

## 2. Workload and measurement

- **Load generator.** `cmd/loadgen` is open-loop: Poisson arrivals, every request streams, and the same seed gives the same arrival schedule and request mix.
- **Request mix.** 70% short (64-token prompt, 32 output tokens) and 30% long (2,000-token prompt, 256 output tokens).
- **Real token counts.** Calibrated with vLLM `/tokenize`, the synthetic prompts are 68 and 2,004 Qwen tokens.
- **`-ignore-eos`.** Every request generates exactly `max_tokens`, so output lengths are fixed.
- **`-unique-prompts`.** Each prompt gets a per-request prefix, so vLLM's automatic prefix caching can't skip prefill.
- **TTFT.** Measured by the client, from request sent to first token chunk received.
- **Phase windows.** Requests are assigned to a phase by **arrival time**. Rates use the phase duration as the denominator.
- **Unloaded baseline.** One replica at a time, 2,004-token prompt: TTFT 0.20–0.22 s, about 51 tok/s per stream. All 4 replicas are within 4% of each other.

## 3. Capacity sweep

Least-load routing, admission off, 60 s per step (`sweep-*.json`).

| offered QPS | TTFT p50 | TTFT p99 | output tok/s | errors |
|---:|---:|---:|---:|---:|
| 8 | 0.046 s | 0.359 s | 743 | 0 |
| 12 | 0.049 s | 0.340 s | 1,128 | 0 |
| 16 | 0.049 s | 0.358 s | 1,460 | 0 |
| 20 | 0.051 s | 0.365 s | 1,838 | 0 |
| 24 | 0.060 s | 0.753 s | 2,167 | 0 |
| 28 | 2.069 s | 7.298 s | 2,319 | 0 |
| 32 | 8.025 s | 17.083 s | 2,262 | 0 |

The knee is between 20 and 24 QPS. In 120 s runs, 24 QPS is **not sustainable**: the backlog grows and median TTFT reaches 1.6–8.8 s (section 4).

## 4. Load-aware (least-load) vs round-robin routing

- **Setup.** Admission off, 120 s per run, 3 seeds × 2 loads, 0 HTTP errors in every run.
- **What "least-load" means.** The gateway's own in-flight count for each replica, plus `1.0 ×` that replica's `vllm:num_requests_waiting`, scraped every 100 ms.
- **Two rounds.** Round 1 ran first. Round 2 repeated the same runs with per-replica load sampling added.

### p99 TTFT, absolute values

| QPS | seed | round 1: RR → LL | change | round 2: RR → LL | change |
|---:|---:|---:|---:|---:|---:|
| 20 | 42 | 1.932 → 0.406 s | −79.0% | 1.966 → 0.389 s | −80.2% |
| 20 | 7 | 2.265 → 0.522 s | −77.0% | 2.222 → 0.469 s | −78.9% |
| 20 | 1234 | 3.482 → 1.045 s | −70.0% | 3.301 → 0.926 s | −71.9% |
| 24* | 42 | 10.560 → 7.402 s | −29.9% | 10.532 → 7.934 s | −24.7% |
| 24* | 7 | 13.778 → 11.881 s | −13.8% | 14.505 → 12.041 s | −17.0% |
| 24* | 1234 | 17.224 → 12.132 s | −29.6% | 15.305 → 12.827 s | −16.2% |

\* 24 QPS is overload. Neither policy keeps latency acceptable there.

**Median p99 reduction at 20 QPS:** −77.0% in round 1 and −78.9% in round 2. The range across all six runs is −70% to −80%.

### Comparable throughput and errors

Each pair of runs used the identical arrival schedule, so the request counts match exactly.

| QPS | seed | requests (both policies) | output tok/s round 1: RR → LL | output tok/s round 2: RR → LL | errors / 429 |
|---:|---:|---:|---:|---:|---:|
| 20 | 42 | 2,455 | 1,890 → 1,916 | 1,891 → 1,911 | 0 / 0 |
| 20 | 7 | 2,421 | 1,970 → 1,972 | 1,972 → 1,974 | 0 / 0 |
| 20 | 1234 | 2,476 | 1,991 → 2,004 | 1,995 → 2,005 | 0 / 0 |
| 24 | 42 | 2,936 | 2,147 → 2,183 | 2,147 → 2,195 | 0 / 0 |
| 24 | 7 | 2,886 | 2,147 → 2,162 | 2,134 → 2,162 | 0 / 0 |
| 24 | 1234 | 2,912 | 2,072 → 2,163 | 2,101 → 2,153 | 0 / 0 |

Least-load throughput was never lower than round-robin's: between +0.1% and +4.4%.
The TTFT improvement did not come at the expense of throughput or errors.

### Why: per-replica queue depth and load (round 2)

**Sampling.** The gateway's `/admin/backends` was sampled every 0.5 s. Each sample has the gateway's in-flight count and the scraped vLLM queue for every replica. Full per-replica tables are in `routing-per-replica.md` (produced by `scripts/gpu/analyze_routing.py`).

| run (20 QPS) | in-flight spread across replicas, mean / p99 | share of replica-samples with vLLM queue > 0 | max vLLM queue | request share per replica |
|---|---:|---:|---:|---|
| RR s42 | 8.0 / 18 | 14.4% | 12 | 25.0% each |
| LL s42 | 1.6 / 5 | 1.9% | 3 | 24.7–25.5% |
| RR s7 | 8.0 / 17 | 27.9% | 12 | 25.0% each |
| LL s7 | 1.4 / 4 | 3.6% | 3 | 23.7–26.6% |
| RR s1234 | 11.8 / 23 | 45.9% | 17 | 25.0% each |
| LL s1234 | 1.5 / 4 | 9.8% | 7 | 23.6–26.0% |

**Interpretation:**
- Round-robin splits request **counts** exactly evenly. It doesn't split **work** evenly, because long (2,000-token, 256-output) requests land on replicas in random clusters.
- At any moment, the busiest replica had on average 8–12 more requests in flight than the least busy one. Once a replica passes `max_num_seqs` (16), new requests wait in vLLM's FCFS queue, and that queueing produces the p99 TTFT tail.
- Least-load spreads request counts slightly unevenly (±1.4 points), but keeps in-flight work nearly equal (mean spread about 1.5). The vLLM queue was non-empty 2–10% of the time instead of 14–46%.
- Which replica ran hot under round-robin changed from seed to seed: GPU 3 for seed 42, GPU 0 for seed 7, GPU 2 for seed 1234. All four replicas measured the same unloaded speed, so the imbalance comes from the arrival pattern, not from a slower GPU.
- At 24 QPS, every replica is queued about 80–90% of the time under both policies. Least-load still cuts the in-flight spread from about 24 to about 2.5, but it can't remove a backlog caused by overall overload. That is why the gain shrinks to −14% to −30%.

## 5. Admission control under a 3× spike

`spike-admission-{false,true}.json`. Phases are 60 s each at offered 14 → 42 → 14 QPS. Routing is least-load. Admission settings: `max_inflight_per_backend=12` (so a gateway limit of 48), `max_queue=32`, `max_queue_wait=1s`.

| phase | measured offered rate | admission | sent | accepted (HTTP 200) | rejected (429) | errors | TTFT p50 / p99 (accepted) | TTFT ≤ 2 s | goodput (TTFT ≤ 2 s) |
|---|---:|---|---:|---:|---:|---:|---|---:|---:|
| base | 13.73/s | off | 824 | 824 | 0 | 0 | 0.051 / 0.394 s | 824 | 13.73/s |
| base | 13.73/s | on | 824 | 824 | 0 | 0 | 0.053 / 0.396 s | 824 | 13.73/s |
| **spike** | **42.72/s** | off | 2,563 | 2,563 | 0 | 0 | 23.1 / 52.4 s | 164 | **2.73/s** |
| **spike** | **42.72/s** | on | 2,563 | 1,182 | 1,381 | 0 | 1.03 / 1.39 s | 1,182 | **19.70/s** |
| recover | 14.73/s | off | 884 | 884 | 0 | 0 | 41.6 / 55.5 s | 0 | 0.00/s |
| recover | 14.73/s | on | 884 | 884 | 0 | 0 | 0.057 / 0.848 s | 884 | 14.73/s |

**Definitions:**
- **Successful:** HTTP 200, stream finished, no transport error.
- **Goodput:** successful requests with TTFT ≤ 2 s that *arrived* in the phase, divided by the phase duration (60 s).
- The SLO threshold has to be stated alongside the result. With TTFT ≤ 1 s, spike goodput is 2.20/s with admission off and 7.23/s with it on. With TTFT ≤ 5 s, it is 5.18/s and 19.70/s.
- Requests that arrived during the spike kept completing until t = 183.9 s with admission off, and t = 127.4 s with it on.

**Why 54% rejected and 19.70/s goodput are consistent:**
- During the spike, 42.7 requests/s arrived. That is roughly twice what 4 replicas can serve within the SLO (capacity about 20–24/s, section 3).
- The gateway admitted about what the fleet could absorb: 1,182 requests, or 19.7/s, which is 46%. All of them met the 2 s TTFT SLO.
- The other 1,381 (54%) got an immediate 429.
- Admitted requests had a median TTFT of about 1 s because they waited in the gateway queue (bounded at 1 s).
- Without admission, all 2,563 requests "succeeded", but only 164 met the SLO.
- The backlog without admission also ruined the recover phase: 0 of 884 requests met the SLO.
- The cost of admission: 54% of spike traffic was refused, and spike output throughput was 1,717 tok/s vs 2,040 tok/s without admission. Over the whole 180 s run, SLO-compliant requests were 2,890 with admission vs 988 without.

## 6. Cancellation propagation

`cancellation.md`, from `scripts/gpu/cancel_test.sh`.
- **Load:** 16 concurrent streams, each set to generate 3,000 tokens with `ignore_eos`, about 60 s of decode each.
- **Cut:** each stream was cut at 3 s.
- **Measurement:** vLLM's own `/metrics`, summed over the 4 replicas, sampled 1 s after the cut, with token growth measured over the following 5 s.

| case | vLLM running before cut | vLLM running after cut | clients still open | vLLM generation tok/s after cut | gateway cancellations |
|---|---:|---:|---:|---:|---|
| control (not cut) | 16 | 16 | 16 | 971 | 0 |
| client disconnect (curl `--max-time 3`) | 16 | 0 | 0 | 0 | 16 `client_disconnect` |
| deadline (`X-Request-Timeout: 3s`) | 16 | 0 | 0 | 0 | 16 `deadline` |

## 7. Canary rollout with automated rollback (GPU, process-level)

`canary-*.json`, `canary-*-status.json` and `gateway-canary-*.log`.

**Setup:**
- 3 stable replicas (GPUs 0–2) and a canary pool of 1 replica (GPU 3), restarted with the candidate flags.
- 14 QPS offered in total, for 150 s.
- Steps 10% → 25%, a 15 s analysis interval, and at least 50 canary requests per verdict.
- SLO: p99 TTFT ≤ 1 s and error rate ≤ 2%.

**How the timing is measured.** "Start → decision" runs from the gateway log line `canary rollout started` (canary weight goes from 0 to 10%) to `canary rolled back` or `canary promoted`. The candidate's regression is present from the start, so this is the time from first exposure to the decision.

| candidate on GPU 3 | outcome | verdicts (weight: decision, requests, canary p99 TTFT) | start → decision | canary requests judged | client errors |
|---|---|---|---:|---:|---:|
| same build (control) | promoted | 10%: hold 14 / hold 40 / advance 62 → 25%: hold 47 / promote 100 | 74.0 s | 162 | 0 / 2,133 |
| `--enforce-eager` (no CUDA graphs) | **promoted (regression not detected)** | 10%: hold, hold, advance (p99 0.30 s) → 25%: promote (p99 0.86 s) | 59.0 s | 110 | 0 / 2,133 |
| `--max-num-seqs 2` (misconfigured) | **rolled back**, p99 TTFT above SLO | 10%: hold 10 (7.9 s) / hold 23 (14.1 s) / hold 39 (18.4 s) / rollback 60 (23.0 s) | **59.0 s** | **60** | 0 / 2,133 |

**Notes:**
- **Detection time is set by the evidence threshold, not the controller.** The first window already showed p99 = 7.9 s, but held with 10 < 50 requests. At 10% of 14 QPS, the canary needs about 40 s to collect 50 requests, and verdicts only happen every 15 s.
- **The exposure count is a lower bound.** It counts canary requests that *completed* before the decision. Requests still queued on the canary at rollback were not logged per backend and are not included. About 826 requests arrived fleet-wide during those 59 s, so 60 completed canary requests is about 7% of traffic.
- **`--enforce-eager` was not caught.** It mainly slows decode, and the SLO only checks TTFT. This is a real gap: an inter-token-latency or E2E SLO would be needed to catch it.

## 8. What this does not cover

- **Kubernetes:** nothing here ran on Kubernetes. See [README.md](README.md).
- **Gateway overhead:** not measured on this host. The mock-backend overhead numbers are listed separately in [README.md](README.md). Their raw data was not located.
- **Error-rate canary on real vLLM:** not run, because there was no clean way to make real vLLM return 5xx on demand. The error-rate rollback was measured only against the simulator (see README.md, "mock canary on the GPU host").
- **Cold-start (warm-up gating) on GPU:** not run.

## 9. Deviations and incidents

- **Overwritten raw data.** Round-1 20 QPS routing JSON was overwritten by the 24 QPS run, because the labels lacked the QPS. Round-1 20 QPS numbers survive only as summary rows in `results.md`. The script now includes the QPS in labels, and round 2 has complete raw data for both loads.
- **Installer side effects.** The image presets `UV_NO_CACHE=1`, which made uv unpack about 6 GB of wheels into `/tmp` on the 16 GB root. The install was restarted with its cache and `TMPDIR` in `/dev/shm`. During that cleanup, `/tmp` itself was accidentally deleted. It was recreated with mode 1777 right away, provider services stayed up, and no experiment data was involved.
- **Version pins.** vLLM 0.11.0 failed to start with transformers 5.27.1, so it was pinned to 4.57.6 (`setup.sh` now pins `<5`).
- **Script changes not yet committed.** These were made after commit `76cb330`: `setup.sh` (pins and cache notes), `bench_gpu.sh` (QPS in labels, per-replica sampling, canary timing, `seqs2` variant), and the new `cancel_test.sh` and `analyze_routing.py`.

## 10. Reproducing

```bash
bash scripts/gpu/setup.sh                    # see env/bench-env.sh for the /dev/shm cache layout used
bash scripts/gpu/start_vllm.sh
bash scripts/gpu/bench_gpu.sh calibrate
DURATION=60s SWEEP_QPS="8 12 16 20 24 28 32" bash scripts/gpu/bench_gpu.sh sweep
for q in 20 24; do for s in 42 7 1234; do SEED=$s QPS=$q DURATION=120s bash scripts/gpu/bench_gpu.sh routing; done; done
python3 scripts/gpu/analyze_routing.py bench/gpu-raw
BASE_QPS=14 PHASE_DURATION=60s bash scripts/gpu/bench_gpu.sh spike
bash scripts/gpu/cancel_test.sh
CANARY_QPS=14 bash scripts/gpu/bench_gpu.sh canary
```

The exact run sequences are saved as `env/main.sh`, `env/canary.sh` and `env/routing2.sh`.
