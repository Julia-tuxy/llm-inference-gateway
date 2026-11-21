#!/usr/bin/env bash
# Start one vLLM replica per GPU (data parallel, no tensor parallelism: RTX
# 4090s have no NVLink, and Qwen2.5-7B in bf16 (~15 GB) fits on one 24 GB card).
#
#   bash scripts/gpu/start_vllm.sh          # start replicas on GPUs 0..3, ports 8001..8004
#   bash scripts/gpu/start_vllm.sh stop     # stop them
#   bash scripts/gpu/start_vllm.sh one 3    # (re)start only the replica on GPU 3
#   bash scripts/gpu/start_vllm.sh stop-one 3
#
# Tunables (env): MODEL, SERVED_NAME, NUM_GPUS, BASE_PORT, MAX_NUM_SEQS,
#                 MAX_MODEL_LEN, GPU_UTIL, VENV, EXTRA_ARGS
set -euo pipefail
cd "$(dirname "$0")/../.."

MODEL=${MODEL:-Qwen/Qwen2.5-7B-Instruct}
SERVED_NAME=${SERVED_NAME:-qwen2.5-7b}
NUM_GPUS=${NUM_GPUS:-4}
BASE_PORT=${BASE_PORT:-8000}          # replica i listens on BASE_PORT+i (8001..8004)
MAX_NUM_SEQS=${MAX_NUM_SEQS:-16}      # keep in sync with gateway max_inflight_per_backend
MAX_MODEL_LEN=${MAX_MODEL_LEN:-8192}
GPU_UTIL=${GPU_UTIL:-0.90}
VENV=${VENV:-$HOME/vllm-venv}
EXTRA_ARGS=${EXTRA_ARGS:-}
LOGS=bench/gpu-raw/vllm
mkdir -p "$LOGS"

start_one() { # <gpu index 0-based>
  local g=$1 port=$((BASE_PORT + $1 + 1))
  echo ">> GPU $g -> http://localhost:$port"
  # shellcheck disable=SC2086
  CUDA_VISIBLE_DEVICES=$g nohup "$VENV/bin/vllm" serve "$MODEL" \
    --served-model-name "$SERVED_NAME" \
    --port "$port" \
    --max-num-seqs "$MAX_NUM_SEQS" \
    --max-model-len "$MAX_MODEL_LEN" \
    --gpu-memory-utilization "$GPU_UTIL" \
    $EXTRA_ARGS >"$LOGS/gpu$g.log" 2>&1 &
  echo $! >"$LOGS/gpu$g.pid"
}

stop_one() {
  local f="$LOGS/gpu$1.pid"
  [ -f "$f" ] || return 0
  kill "$(cat "$f")" 2>/dev/null || true
  for _ in $(seq 1 60); do kill -0 "$(cat "$f")" 2>/dev/null || break; sleep 1; done
  rm -f "$f"
}

wait_ready() {
  for g in $(seq 0 $((NUM_GPUS - 1))); do
    local port=$((BASE_PORT + g + 1))
    printf "   waiting for :%s " "$port"
    for _ in $(seq 1 600); do
      curl -sf "http://localhost:$port/health" >/dev/null 2>&1 && { echo ok; continue 2; }
      sleep 1; printf .
    done
    echo; echo "replica on GPU $g did not come up; see $LOGS/gpu$g.log" >&2; exit 1
  done
}

case "${1:-start}" in
  start)
    for g in $(seq 0 $((NUM_GPUS - 1))); do start_one "$g"; done
    wait_ready
    nvidia-smi --query-gpu=index,memory.used,memory.total --format=csv
    ;;
  stop) for g in $(seq 0 $((NUM_GPUS - 1))); do stop_one "$g"; done ;;
  one) stop_one "$2"; start_one "$2" ;;
  stop-one) stop_one "$2" ;;
  *) echo "usage: $0 [start|stop|one <gpu>|stop-one <gpu>]"; exit 2 ;;
esac
