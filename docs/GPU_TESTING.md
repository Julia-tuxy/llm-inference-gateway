# Testing on real GPUs: Qwen2.5-7B on 4× RTX 4090

This runs the same scenarios as `bench/RESULTS.md`, but against real vLLM
replicas instead of `cmd/mockvllm`.

## Topology

One machine, 4 GPUs, **data parallel**: one vLLM replica per GPU, with the gateway
in front. No tensor parallelism. Qwen2.5-7B-Instruct in bf16 is about 15 GB, so it fits on
a 24 GB 4090 with about 5 GB left for KV cache. That is roughly 90k tokens at 57 KB per token
(28 layers, 4 KV heads, head dim 128). 4090s also have no NVLink, so TP=4 would
be slow. Data parallel is the setup the gateway is built to route across.

```
loadgen ─▶ gateway :18080 ─┬─▶ vllm :8001 (GPU 0)
                           ├─▶ vllm :8002 (GPU 1)
                           ├─▶ vllm :8003 (GPU 2)
                           └─▶ vllm :8004 (GPU 3)
```

## 1. Rent the machine

Rent **one machine with 4× RTX 4090**, not four separate machines. The scripts assume
everything runs on localhost.

| Provider | Notes |
|---|---|
| [Vast.ai](https://vast.ai) | Usually the cheapest 4090s. Filter: `4x RTX 4090`, reliability > 98%, disk ≥ 100 GB, good download speed. Pick a PyTorch/CUDA template. |
| [RunPod](https://runpod.io) | Pods with 4× 4090 in "Community" or "Secure" cloud; choose a PyTorch template, set container + volume disk ≥ 100 GB. |
| Others | TensorDock, Lambda, Hyperbolic, etc. Anything with SSH, Ubuntu and NVIDIA driver ≥ 550. |

Recommended specs:
- 4× RTX 4090 (24 GB), **CUDA driver ≥ 12.4** (`nvidia-smi` shows it)
- ≥ 32 vCPU and ≥ 128 GB RAM. vLLM uses a CPU process per replica, and the load generator and gateway need CPU too.
- ≥ 100 GB disk (model ~15 GB, vLLM + torch ~10 GB)
- SSH access with a public key (add yours in the provider's settings)

Cost: 4090s usually rent for a few tenths of a dollar per GPU-hour. Check the
current price. Budget **3–4 hours** for the first session: setup about 20 min,
sweep about 20 min, full `all` run about 1 hour, plus slack. **Stop or destroy the
instance when you're done**, because most providers keep billing a stopped instance for its disk.

## 2. Set up the box

```bash
ssh -p <port> root@<host>
git clone https://github.com/Julia-tuxy/llm-inference-gateway.git
cd llm-inference-gateway
tmux new -s bench            # so runs survive an SSH drop
bash scripts/gpu/setup.sh    # Go, vet+tests+build, vLLM, model download
```

If you push the changes from this branch first, clone that branch instead. The GPU
scripts and the loadgen `-ignore-eos` / `-unique-prompts` flags live there.

If you get a `HF_TOKEN` error, Qwen2.5 is not gated, so this is normally not needed. Otherwise run
`export HF_TOKEN=...`.

## 3. Start the replicas

```bash
bash scripts/gpu/start_vllm.sh        # waits until all 4 /health are OK
nvidia-smi                            # each GPU should show ~21–22 GB used
```

Logs are in `bench/gpu-raw/vllm/gpu*.log`. Each replica takes about 1–3 minutes,
mostly weight loading and CUDA graph capture.

Smoke test through the gateway:

```bash
./bin/gateway -config configs/gateway-4x4090.yaml &
curl -N localhost:8080/v1/completions -H 'content-type: application/json' \
  -d '{"model":"qwen2.5-7b","prompt":"The capital of France is","max_tokens":16,"stream":true}'
curl -s localhost:9090/admin/backends | python3 -m json.tool
kill %1
```

## 4. Run the benchmarks (in this order)

```bash
bash scripts/gpu/bench_gpu.sh calibrate   # real token counts of the synthetic prompts, unloaded TTFT
bash scripts/gpu/bench_gpu.sh sweep       # find fleet capacity
```

From the sweep, pick **capacity** = the highest QPS where TTFT p50 is still flat
and output tok/s still grows. Then:

```bash
QPS=<0.8*capacity> bash scripts/gpu/bench_gpu.sh routing
for s in 7 1234; do SEED=$s QPS=<same> bash scripts/gpu/bench_gpu.sh routing; done
BASE_QPS=<0.6*capacity> bash scripts/gpu/bench_gpu.sh spike
BASE_QPS=<0.6*capacity> bash scripts/gpu/bench_gpu.sh coldstart
BASE_QPS=<0.6*capacity> bash scripts/gpu/bench_gpu.sh canary
```

All tables are appended to `bench/gpu-raw/results.md`, with raw per-request
JSON next to them. Copy them back to your laptop before you destroy the instance:

```bash
scp -P <port> -r root@<host>:llm-inference-gateway/bench/gpu-raw ./bench/
```

### What each scenario does on real hardware

| scenario | real-GPU version |
|---|---|
| calibrate | Uses vLLM `/tokenize` to report how many Qwen tokens the synthetic 64/2000 "token" prompts really are, then measures unloaded TTFT per replica. If the long prompt is far from 2000 tokens, adjust `-long-prompt` in `bench_gpu.sh`. |
| sweep | least-load, admission off, QPS 4→28, to locate the knee |
| routing | round-robin vs least-load at the same arrival schedule (seed) |
| spike | `BASE_QPS` → 3× → `BASE_QPS`, admission off vs on |
| coldstart | the GPU 3 replica is killed and restarted mid-run; `/health`-only vs warm-up-gated routing |
| canary | GPU 3 becomes a canary pool: first an identical build (should promote), then `--enforce-eager` (no CUDA graphs, slower decode; should roll back if it breaches the TTFT SLO, `CANARY_TTFT_SLO`, default 1s) |

### Why loadgen sends `ignore_eos` and unique prompts

- **`-ignore-eos`**: a real model may stop early. Forcing `max_tokens` output
  keeps the workload identical across policies.
- **`-unique-prompts`**: vLLM enables automatic prefix caching by default. All
  synthetic prompts are identical, so without a unique prefix every 2000-token
  prompt after the first would skip prefill, and TTFT would be unrealistically low.

## 5. Things that may need tuning

- **Out of memory at startup**: lower `GPU_UTIL=0.85` or `MAX_MODEL_LEN=4096`.
  Display-attached GPUs lose a few hundred MB.
- **TTFT mostly from prefill contention**: try
  `EXTRA_ARGS="--enable-chunked-prefill --max-num-batched-tokens 2048"`. Recent
  vLLM versions turn it on by default.
- **Throughput too low or high for the defaults**: everything is env-tunable.
  See the header of each script.
- **CPU-bound loadgen**: if `out tok/s` stops growing while GPU utilization
  (`nvidia-smi dmon`) is low, the machine is too small. Run loadgen from a second box.

## 6. After the run

Update `bench/RESULTS.md` and the README results table with a "real GPU" section.
That closes the "validate on real GPUs" item under *Limitations*.
