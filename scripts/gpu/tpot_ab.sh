#!/usr/bin/env bash
# Paired generation-latency experiment: identical open-loop workloads sent
# directly (no gateway) to the replica on GPU 0 (reference, always healthy)
# and the replica on GPU 3 (subject), at the same time.
#
#   bash scripts/gpu/tpot_ab.sh <round-name>
#
# Run once with GPU 3 healthy ("aa": noise floor) and once with GPU 3
# restarted with the candidate flags ("ab"), e.g.
#   EXTRA_ARGS="--enforce-eager" bash scripts/gpu/start_vllm.sh one 3
# Tunables (env): QPS_LIST, SEEDS, DURATION
set -euo pipefail
cd "$(dirname "$0")/../.."
ROUND=${1:?round name}
QPS_LIST=${QPS_LIST:-"1.4 3.5 5"}
GPUS=${GPUS:-"0 3"}
SEEDS=${SEEDS:-"42 7 1234"}
DURATION=${DURATION:-60s}
OUT=bench/gpu-raw/tpot/$ROUND
mkdir -p "$OUT"
for g in $GPUS; do tr '\0' ' ' < "/proc/$(cat bench/gpu-raw/vllm/gpu$g.pid)/cmdline" >"$OUT/gpu$g-cmdline.txt"; done
for q in $QPS_LIST; do
  for s in $SEEDS; do
    pids=()
    for g in $GPUS; do
      ./bin/loadgen -url "http://localhost:$((8001 + g))/v1/completions" -label "gpu$g-${q}qps-s$s" \
        -phases "run:$DURATION@$q" -model qwen2.5-7b -ignore-eos -unique-prompts -timeout 180s \
        -seed "$s" -long-frac 0.3 -out "$OUT/gpu$g-${q}qps-s$s.json" >"$OUT/gpu$g-${q}qps-s$s.txt" 2>&1 &
      pids+=($!)
    done
    wait "${pids[@]}"
    echo "done $ROUND q=$q seed=$s"
  done
done
