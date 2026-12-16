# Real-GPU results: Qwen2.5-7B-Instruct on 4× RTX 4090 (2026-12-16)

This file covers only the **real-GPU** experiments. They are kept apart from the
simulator results in [RESULTS.md](RESULTS.md). See [README.md](README.md) in this
directory for an index of every result set and how they differ.

**Scope.** Every number here was measured on one rented Vast.ai host. All
processes ran directly in the container: 4 `vllm serve` processes, the gateway
and the load generator. **No Kubernetes was involved.** The k8s manifests,
headless-Service discovery and the `warmer` sidecar were not exercised. The
instance is an unprivileged container with no container engine.

Raw data: [gpu-4x4090-2026-12-16/](gpu-4x4090-2026-12-16/), with hardware and software
snapshots in its `env/` directory. The clean routing rerun with prefix caching disabled
(section 4c) is kept separately in [gpu-4x4090-clean-2026-12-16/](gpu-4x4090-clean-2026-12-16/).

> **Headline routing number:** use the clean rerun (section 4c): **−66.0%** median paired
> p99 TTFT at 20 QPS. The earlier −77%/−79% (rounds 1 and 2) were measured with vLLM
> prefix caching on and prompts reused across runs, which made the reduction look larger.

## 1. Environment

| | |
|---|---|
| Host | Vast.ai container, Ubuntu 24.04, Intel Xeon Gold 6330 (112 logical CPUs visible), 503 GB host RAM, cgroup memory limit 342 GiB |
| GPUs | 4× RTX 4090 with **48 GB** each (49,140 MiB; not the stock 24 GB), driver 595.104.02, PCIe Gen4 x16, no NVLink |
| Disk | 16 GB overlay root; 125 GB `/dev/shm` tmpfs (mounted `noexec`) |
| Software | vLLM 0.11.0, torch 2.8.0+cu128, transformers 4.57.6 (pinned `<5`; transformers 5.x breaks vLLM 0.11), Go 1.23.4, gateway at commit `76cb330` plus the script changes in section 9; section 7b ran with the TPOT and loadgen changes that came after `6adac0d` |
| Model | `Qwen/Qwen2.5-7B-Instruct`, bf16, snapshot `a09a35458c702b33eeacc393d103063234e8bc28`, stored in `/dev/shm/hf` |
| Replicas | 4 independent `vllm serve` processes, one per GPU (`CUDA_VISIBLE_DEVICES=i`), ports 8001–8004, `--max-num-seqs 16 --max-model-len 8192 --gpu-memory-utilization 0.90`. Per replica: 28 GiB KV cache, 524,288 tokens |
| Storage layout | vLLM venv on root (9.3 GB). Model, HF cache, uv download cache, `TMPDIR` and Go caches in `/dev/shm`. The venv can't live in `/dev/shm` because tmpfs is `noexec`. Peak root use: 9.9 GB of 16 GB |

## 2. Workload and measurement

- **Load generator.** `cmd/loadgen` is open-loop: Poisson arrivals, every request streams, and the same seed gives the same arrival schedule and request mix.
- **Request mix.** 70% short (64-token prompt, 32 output tokens) and 30% long (2,000-token prompt, 256 output tokens).
- **Real token counts.** Calibrated with vLLM `/tokenize`, the synthetic prompts are 68 and 2,004 Qwen tokens.
- **`-ignore-eos`.** Every request generates exactly `max_tokens`, so output lengths are fixed.
- **`-unique-prompts`.** Each prompt gets a per-request prefix so that vLLM's automatic prefix caching can't skip prefill **within** a run. **Caveat, found later:** the prefix restarted at `request 1` in every loadgen run, so runs repeated each other's prompts, and replicas that had served an earlier run answered part of the prefill from cache. Section 7b measures the hit rate during each experiment from vLLM's logs. Since the fix, loadgen adds a random per-run value to the prefix. Only section 7b's clean round and its canary validation used the fixed loadgen.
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
- **Superseded:** both rounds ran with vLLM prefix caching on and prompts that repeated across runs. Section 4c reruns the comparison cleanly, and its numbers replace these.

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
- **Prefix-cache effect.** vLLM's logs show a prefix-cache hit rate of 14–28% during the round-2 runs at 20 QPS, similar for both policies in each pair (within about 6 points), and 0–18% at 24 QPS. Round 1 at 20 QPS can't be checked because its gateway logs were overwritten. Rounds 1 and 2 agree to within a few percent, so the relative comparison looks sound. Absolute TTFT at 20 QPS may be somewhat lower than with no caching. See `prefix-cache-by-experiment.md`.
- At 24 QPS, every replica is queued about 80–90% of the time under both policies. Least-load still cuts the in-flight spread from about 24 to about 2.5, but it can't remove a backlog caused by overall overload. That is why the gain shrinks to −14% to −30%.

## 4c. Clean rerun: prefix caching disabled (final routing result)

**Why:** rounds 1 and 2 (section 4) ran with vLLM's automatic prefix caching on, and loadgen's prompt counter restarted in every run, so replicas partly answered prefill from cache (14–28% hit rate during round-2 runs at 20 QPS). This rerun removes that confound.

**Changes from section 4:**
- **vLLM:** all 4 replicas were restarted with `--no-enable-prefix-caching`. `enable_prefix_caching=False` is confirmed in each replica's startup config, and the vLLM counters show 0 prefix-cache queries and 0 hits in every run.
- **Identical traces:** within each seed, both policies got the same prompt nonce (`-prompt-nonce`), so their request traces are byte-identical: same arrival times, request kinds and prompt text. The analysis checks arrival times and kinds for every pair.
- **Unchanged:** model, 4 replicas, `--max-num-seqs 16`, mix (70% short 64→32 tokens, 30% long 2,000→256 tokens), `ignore_eos`, 8 warm-up requests, 120 s runs, admission off, routing algorithm and parameters.
- **Small differences from section 4:**
  - Prompts are about 17 tokens longer, from the `request <16-hex nonce>-<n>: ` prefix. Measured with vLLM `/tokenize` for one sample nonce: 70 → 87 tokens on a short prompt.
  - vLLM config differs only in prefix caching.
- **Timing:** about 28 minutes of GPU time, 22:33–23:00 UTC.

**Data and tools:**
- Raw data: `gpu-4x4090-clean-2026-12-16/`. Each run has `routing-<qps>qps-<policy>-s<seed>.json` (per request), `-backends.jsonl` (per-replica load every 0.5 s), `-gateway-metrics.txt`, `-vllm-before.txt` / `-vllm-after.txt` (vLLM counters) and `gateway-*.yaml`/`.log`.
- vLLM logs and command lines are in `vllm/` and `env/`.
- Tables come from `scripts/gpu/routing_summary.py` (`routing-summary.md`) and `scripts/gpu/analyze_routing.py` (`routing-per-replica.md`).

### Results

| QPS | seed | policy | sent | achieved req/s | success | 429 / errors | TTFT p50 | TTFT p99 | output tok/s | prefix-cache hits |
|---:|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|
| 20 | 42 | round-robin | 2,455 | 20.46 | 100% | 0 / 0 | 0.180 s | 2.147 s | 1,891 | 0 |
| 20 | 42 | least-load | 2,455 | 20.46 | 100% | 0 / 0 | 0.076 s | 0.731 s | 1,912 | 0 |
| 20 | 7 | round-robin | 2,421 | 20.18 | 100% | 0 / 0 | 0.221 s | 3.124 s | 1,965 | 0 |
| 20 | 7 | least-load | 2,421 | 20.18 | 100% | 0 / 0 | 0.196 s | 1.021 s | 1,972 | 0 |
| 20 | 1234 | round-robin | 2,476 | 20.63 | 100% | 0 / 0 | 0.493 s | 4.359 s | 1,987 | 0 |
| 20 | 1234 | least-load | 2,476 | 20.63 | 100% | 0 / 0 | 0.227 s | 1.879 s | 2,004 | 0 |
| 24 | 42 | round-robin | 2,936 | 24.47 | 100% | 0 / 0 | 3.489 s | 10.971 s | 2,140 | 0 |
| 24 | 42 | least-load | 2,936 | 24.47 | 100% | 0 / 0 | 2.306 s | 9.139 s | 2,165 | 0 |
| 24 | 7 | round-robin | 2,886 | 24.05 | 100% | 0 / 0 | 6.073 s | 15.066 s | 2,137 | 0 |
| 24 | 7 | least-load | 2,886 | 24.05 | 100% | 0 / 0 | 5.548 s | 12.240 s | 2,118 | 0 |
| 24 | 1234 | round-robin | 2,912 | 24.27 | 100% | 0 / 0 | 8.639 s | 15.568 s | 2,099 | 0 |
| 24 | 1234 | least-load | 2,912 | 24.27 | 100% | 0 / 0 | 8.542 s | 13.898 s | 2,158 | 0 |

### Paired p99 TTFT reduction vs earlier rounds

| QPS | seed | round 1 | round 2 | **clean** |
|---:|---:|---:|---:|---:|
| 20 | 42 | −79.0% | −80.2% | **−66.0%** |
| 20 | 7 | −77.0% | −78.9% | **−67.3%** |
| 20 | 1234 | −70.0% | −71.9% | **−56.9%** |
| 20 | median | −77.0% | −78.9% | **−66.0%** |
| 24 | 42 | −29.9% | −24.7% | **−16.7%** |
| 24 | 7 | −13.8% | −17.0% | **−18.8%** |
| 24 | 1234 | −29.6% | −16.2% | **−10.7%** |
| 24 | median | −29.6% | −17.0% | **−16.7%** |

Output throughput was within −0.9% to +2.8% between the policies in every clean pair, and least-load was lower only once (24 QPS, seed 7: 2,118 vs 2,137 tok/s). Every request succeeded, with no 429s.

### Per-replica load (clean, 20 QPS)

| run | in-flight spread across replicas, mean / p99 | replica-samples with vLLM queue > 0 | max vLLM queue | request share per replica |
|---|---:|---:|---:|---|
| RR s42 | 9.0 / 17 | 26.3% | 12 | 25.0% each |
| LL s42 | 1.6 / 7 | 9.6% | 7 | 23.4–26.7% |
| RR s7 | 9.8 / 20 | 35.1% | 19 | 25.0% each |
| LL s7 | 1.6 / 5 | 21.1% | 6 | 23.9–26.6% |
| RR s1234 | 14.6 / 29 | 53.8% | 24 | 25.0% each |
| LL s1234 | 1.6 / 4 | 38.8% | 11 | 24.6–25.8% |

At 24 QPS, the in-flight spread was 22.7–27.6 under round-robin and 2.8–3.6 under least-load. Replicas were queued in 83–91% of samples under both policies.

### Discrepancies vs the original rounds
- **The reduction is smaller.** At 20 QPS the median paired p99 reduction is −66.0% clean, against −77.0% (round 1) and −78.9% (round 2): about 11–13 points less. At 24 QPS the clean median (−16.7%) matches round 2 (−17.0%) but is below round 1 (−29.6%).
- **Absolute TTFT is higher under both policies, but least-load's tail grew more.**
  - Round-robin p99 at 20 QPS rose by 9–41% (1.97 / 2.22 / 3.30 s → 2.15 / 3.12 / 4.36 s).
  - Least-load p99 roughly doubled (0.39 / 0.47 / 0.93 s → 0.73 / 1.02 / 1.88 s).
  - With caching on, cached prefills made the fleet less loaded. Least-load's tail sits close to the "no queueing" floor, so its relative improvement shrinks once every prompt is fully prefilled. This is an interpretation, not separately tested.
- **The fleet is busier without caching.** Under least-load, the vLLM queue was non-empty in 10–39% of samples, against 2–10% in round 2. The mechanism is unchanged: round-robin's in-flight imbalance (mean spread 9–15) against least-load's (about 1.6).
- **Not the cause:** the prompts are about 17 tokens longer (about +0.8% on 2,004-token long prompts and about +24% on short prompts, from 70 to 87 tokens). Short prompts are cheap to prefill. This makes the clean workload slightly heavier, not lighter, and it affects both policies equally.

**Conclusion:** load-aware routing reduced p99 TTFT by **66% (median of 3 paired seeds, range 57–67%) at 20 QPS** with prefix caching disabled, identical traces, equal throughput and no errors. Use this number instead of the earlier 77–79%.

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
- **`--enforce-eager` was not caught.** It mainly slows decode, and the SLO only checks TTFT. Section 7b investigates this.
- **Prefix-cache hits on the stable replicas** during these runs were 0% (healthy), about 8% (eager) and about 22% (seqs2). The canary replica was freshly restarted each time.

## 7b. The `--enforce-eager` gap: TPOT investigation

**Question:** does `--enforce-eager` (no CUDA graphs) cause a reproducible generation-latency regression? And if so, can a TPOT SLO derived from healthy baselines catch it, without tuning the threshold to force a detection?

### Existing data
- loadgen records TTFT, E2E and token count per request, so a per-request TPOT is available: (e2e − TTFT) / (tokens − 1), the mean time per output token after the first.
- There are **no per-token timestamps**, so a true inter-token-latency distribution can't be computed from any run.
- The canary runs don't record which replica served each request. The canary carried only 10–25% of traffic, so the blended data can't isolate it. Long-request p99 TPOT was 27.7 ms (healthy run) vs 27.5 ms (eager run): no visible difference. A direct experiment was needed.

### Experiment design
- **Setup:** identical open-loop workloads sent directly to replicas, not through the gateway, at the same time, at 1.4, 3.5 and 5 QPS per replica (the canary's 10% and 25% shares of 14 QPS, and a full quarter of 20 QPS), with seeds 42, 7 and 1234, 60 s each.
- **Script:** `scripts/gpu/tpot_ab.sh`, analysed with `scripts/gpu/tpot_analyze.py`.
- **Threshold rule, fixed before any eager data was collected:** TPOT SLO = 1.10 × the largest p99 TPOT of any 50-request window (the controller's `min_requests`) across all healthy runs. See `tpot/threshold-preregistered.md`.

### First attempt, discarded
- Rounds `aa` (GPU 0 and GPU 3 both healthy) and `ab` (GPU 3 eager) were confounded by vLLM's prefix cache. The prompt counter restarted in every run, and GPU 0 had served the same prompts before: its hit rate was 83.5% during `ab`, while GPU 3 had just been restarted.
- Their raw data and analysis are kept in `tpot/aa`, `tpot/ab` and `tpot/aa-ab-analysis-CONFOUNDED.md`. Neither they nor the threshold derived from them (51.94 ms) are used.
- loadgen was fixed by adding a random per-run value to the prompt prefix.

### Clean round `ab2`
- GPUs 0, 1 and 2 healthy, GPU 3 `--enforce-eager`, all four run concurrently with identical workloads.
- vLLM's prefix-cache hit rate was about 2%. All 36 runs had 0 errors.
- Full tables are in `tpot/ab2-analysis.md`.

| metric (ratio to GPU 0, same seed, same time; 9 runs per GPU) | GPU 1 (healthy) | GPU 2 (healthy) | GPU 3 (eager) |
|---|---:|---:|---:|
| TPOT p50 | 1.005–1.028 | 1.002–1.014 | **1.043–1.063** (median 1.058) |
| long-request TPOT p50 | 1.007–1.039 | 1.002–1.018 | **1.040–1.073** |
| TPOT p99 | 0.926–1.166 | 0.892–1.111 | 1.033–1.138 |

| 50-request window p99 TPOT | windows | median | max |
|---|---:|---:|---:|
| healthy (GPUs 0–2) | 90 | 37.36 ms | 54.40 ms |
| eager (GPU 3) | 30 | 41.62 ms | 53.46 ms |

**Finding: the regression is real and reproducible, but small.**
- Eager median TPOT was higher than **every** healthy replica in **all 9** paired runs, by 2.2–5.4% over the slowest healthy replica and 4.3–6.3% over GPU 0.
- At p99, eager is inside the healthy spread.
- Absolute TPOT also depends on load (p50 from about 17 ms at 1.4 QPS to about 26 ms at 5 QPS) far more than on eager mode. Healthy replicas at 5 QPS had higher TPOT than eager at 3.5 QPS.

### TPOT SLO added to the canary controller
- **Proxy:** counts streamed SSE data events and their arrival times to compute each request's TPOT. The canary controller collects it alongside TTFT.
- **Rollback rule:** roll back when the window's p99 TPOT is above `canary.slo.tpot_p99` (0 disables the check, which is the default).
- **Tests:** unit tests cover rollback on slow decode, the disabled case, the no-samples case, and SSE events split across reads.
- **Threshold:** the pre-registered rule applied to the clean healthy windows gives 1.10 × 54.40 ms = **59.84 ms**, used unchanged.
- **Offline check on `ab2`:** 0 of the 30 eager windows exceed 59.84 ms, so detection was expected to fail. No healthy window exceeds it either, but that holds by construction because the threshold came from those windows.

### Canary validation with the TPOT SLO

The setup is the same as section 7 (14 QPS, steps 10/25%, 15 s windows, `min_requests` 50, TTFT ≤ 1 s, errors ≤ 2%), plus `tpot_p99: 59.84ms`, using the fixed loadgen. Files: `canary-tpot-*.json`, `canary-tpot-*-status.json` and `gateway-canary-tpot-*.log`.

| candidate on GPU 3 | outcome | verdicts (weight: decision, requests, canary p99 TTFT, canary p99 TPOT measured by the gateway) | start → decision | client errors |
|---|---|---|---:|---:|
| `--enforce-eager` | **promoted: not detected** | 10%: hold 13 (224 ms, 23.5 ms) / hold 36 (387 ms, 24.3 ms) / advance 55 (387 ms, 24.3 ms) → 25%: hold 43 (494 ms, 35.3 ms) / promote 94 (494 ms, 35.3 ms) | 74.0 s | 0 / 2,133 |
| healthy | promoted (no false positive) | 10%: hold 17 / hold 38 / advance 56 (384 ms, 23.3 ms) → 25%: promote 56 (429 ms, 39.3 ms) | 59.0 s | 0 / 2,133 |

**Results:**
- **Detection time:** none. The regression was not detected.
- **Rollback decision time:** none, because no rollback happened.
- **Exposure:** the eager canary was promoted after serving 149 judged requests (55 + 94).
- **False positives:** 0 in 1 healthy canary run.
- **Raw metrics:** in the table above and the files listed.

**Conclusion:**
- A fixed absolute p99 TPOT threshold derived from healthy baselines cannot detect a ~5% decode regression on this setup. Healthy p99 varies more than that with load and from window to window.
- The threshold was **not** lowered to force a detection. Any threshold below the eager windows' maximum (53.46 ms) would also have been exceeded by healthy windows (maximum 54.40 ms).
- A plausible fix, **not implemented or tested**: compare the canary's TPOT with the stable pool's TPOT over the same window, a relative check like the paired comparison above. That cancels out load changes.

## 8. What this does not cover

- **Kubernetes:** nothing here ran on Kubernetes. See [README.md](README.md).
- **Gateway overhead:** not measured on this host. The mock-backend overhead numbers are listed separately in [README.md](README.md). Their raw data was not located.
- **Error-rate canary on real vLLM:** not run, because there was no clean way to make real vLLM return 5xx on demand. The error-rate rollback was measured only against the simulator (see README.md, "mock canary on the GPU host").
- **Cold-start (warm-up gating) on GPU:** not run.

## 9. Deviations and incidents

- **Overwritten raw data.** Round-1 20 QPS routing JSON was overwritten by the 24 QPS run, because the labels lacked the QPS. Round-1 20 QPS numbers survive only as summary rows in `results.md`. The script now includes the QPS in labels, and round 2 has complete raw data for both loads.
- **Installer side effects.** The image presets `UV_NO_CACHE=1`, which made uv unpack about 6 GB of wheels into `/tmp` on the 16 GB root. The install was restarted with its cache and `TMPDIR` in `/dev/shm`. During that cleanup, `/tmp` itself was accidentally deleted. It was recreated with mode 1777 right away, provider services stayed up, and no experiment data was involved.
- **Version pins.** vLLM 0.11.0 failed to start with transformers 5.27.1, so it was pinned to 4.57.6 (`setup.sh` now pins `<5`).
- **Code versions.** Sections 3–7 ran on commit `76cb330` plus the script changes committed in `6adac0d`: `setup.sh` pins, `bench_gpu.sh` (QPS in labels, per-replica sampling, canary timing, `seqs2` variant), `cancel_test.sh` and `analyze_routing.py`. Section 7b also used the changes that followed: the gateway TPOT measurement and `tpot_p99` SLO (`internal/proxy`, `internal/canary`, `internal/config`, `cmd/gateway`), the loadgen per-run prompt nonce, `tpot_ab.sh`, `tpot_analyze.py` and the `canary-tpot` scenario.

- **Prefix-cache reuse across runs:** see section 2 and section 7b. Per-experiment hit rates are in `prefix-cache-by-experiment.md`, made by `env/prefix_cache_by_experiment.py`. It approximates using vLLM's rolling hit rate from its 10 s stats lines. Experiments affected the most: round-2 routing at 20 QPS (14–28%, similar for both policies) and the seqs2 canary (about 22% on stable replicas). Spike, cancellation and the healthy canary were at 0–3%.
- **First TPOT rounds discarded:** `aa` and `ab` were confounded by the prefix cache. See section 7b.
- **Go tests on the box:** `TMPDIR` in `/dev/shm` is `noexec`, so `go test` needs `GOTMPDIR` on the root disk.
- **vLLM logs for GPU 3:** `start_vllm.sh` overwrites a replica's log on restart, and GPU 3 was restarted for every canary and TPOT variant. `vllm/gpu3.log` covers the last instance (healthy, started 22:22). `vllm/gpu3-instance-started-2026-12-16T20-54.log` covers the instance that served routing round 2 and the `aa` round. Logs of earlier GPU 3 instances (sweep, routing round 1, spike, cancellation, first canary runs) were lost. GPUs 0–2 were never restarted, so their logs are complete.
- **One failed launch:** the first `canary-tpot` launch exited immediately because of a quoting bug in the variant list. It produced no data. Fixed and rerun.

- **Clean rerun restart:** restarting all replicas for section 4c overwrote the vLLM logs of GPUs 0–2 on the box. Their full logs up to 22:26 UTC were already backed up in `gpu-4x4090-2026-12-16/vllm/`, and the replicas were idle between 22:26 and the restart. The logs of the clean instances are in `gpu-4x4090-clean-2026-12-16/vllm/`.
- **Sections 5–7 were not rerun** with prefix caching disabled. Their measured hit rates are in `prefix-cache-by-experiment.md`: spike, cancellation and the healthy canary were at 0–3%.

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
# TPOT investigation (section 7b): GPU 3 restarted with --enforce-eager first
EXTRA_ARGS=--enforce-eager bash scripts/gpu/start_vllm.sh one 3
GPUS="0 1 2 3" bash scripts/gpu/tpot_ab.sh ab2
python3 scripts/gpu/tpot_analyze.py bench/gpu-raw/tpot ab2
CANARY_QPS=14 CANARY_TPOT_SLO=59.84ms bash scripts/gpu/bench_gpu.sh canary-tpot
# Clean routing rerun (section 4c): prefix caching off, identical traces per pair
bash scripts/gpu/start_vllm.sh stop
EXTRA_ARGS=--no-enable-prefix-caching bash scripts/gpu/start_vllm.sh start
export RAW=bench/gpu-raw-clean PAIRED_TRACE=1
for q in 20 24; do for s in 42 7 1234; do SEED=$s QPS=$q DURATION=120s bash scripts/gpu/bench_gpu.sh routing; done; done
python3 scripts/gpu/routing_summary.py bench/gpu-raw-clean
python3 scripts/gpu/analyze_routing.py bench/gpu-raw-clean
```

The exact run sequences are saved in `env/` (`main.sh`, `canary.sh`, `routing2.sh`, `canary-tpot` launch in `ctpot.log`).
