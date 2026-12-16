#!/usr/bin/env bash
# Real-GPU benchmark: the gateway in front of 4 vLLM replicas (Qwen2.5-7B, one
# per RTX 4090), driven by loadgen. GPU counterpart of scripts/bench.sh.
# Start the replicas first: bash scripts/gpu/start_vllm.sh
#
#   bash scripts/gpu/bench_gpu.sh calibrate  # prompt token counts, single-request TTFT per replica
#   bash scripts/gpu/bench_gpu.sh sweep      # least-load at increasing QPS -> find fleet capacity
#   bash scripts/gpu/bench_gpu.sh routing    # round-robin vs least-load at QPS
#   bash scripts/gpu/bench_gpu.sh spike      # BASE_QPS -> 3x -> BASE_QPS, admission off vs on
#   bash scripts/gpu/bench_gpu.sh coldstart  # replica on GPU 3 restarts mid-run, warm-up gating off vs on
#   bash scripts/gpu/bench_gpu.sh canary     # GPU 3 as canary: healthy vs --enforce-eager (slower) build
#   bash scripts/gpu/bench_gpu.sh all        # routing, spike, coldstart, canary
#
# Tunables (env): QPS, BASE_QPS, SWEEP_QPS, DURATION, PHASE_DURATION, SEED,
#   LONG_FRAC, PER_BACKEND, MAX_QUEUE, MAX_QUEUE_WAIT, SERVED_NAME, BASE_PORT
set -euo pipefail
cd "$(dirname "$0")/../.."
export PATH=$PATH:/usr/local/go/bin

SERVED_NAME=${SERVED_NAME:-qwen2.5-7b}
BASE_PORT=${BASE_PORT:-8000}
REPLICAS=4
QPS=${QPS:-16}                      # set to ~80% of the capacity found by `sweep`
BASE_QPS=${BASE_QPS:-10}            # spike: ~60% of capacity, so 3x is a real overload
SWEEP_QPS=${SWEEP_QPS:-"4 8 12 16 20 24 28"}
DURATION=${DURATION:-120s}
PHASE_DURATION=${PHASE_DURATION:-60s}
SEED=${SEED:-42}
LONG_FRAC=${LONG_FRAC:-0.3}
PER_BACKEND=${PER_BACKEND:-12}      # < vLLM --max-num-seqs (16)
MAX_QUEUE=${MAX_QUEUE:-32}
MAX_QUEUE_WAIT=${MAX_QUEUE_WAIT:-1s}

GW_PORT=18080
ADMIN_PORT=19090
RAW=${RAW:-bench/gpu-raw}   # output directory; override to keep result sets apart
mkdir -p "$RAW"
PIDS=()
cleanup() { for p in "${PIDS[@]:-}"; do kill "$p" 2>/dev/null || true; done; wait 2>/dev/null || true; PIDS=(); }
trap cleanup EXIT

[ -x bin/gateway ] && [ -x bin/loadgen ] || make build

backend() { echo "http://localhost:$((BASE_PORT + $1))"; }   # 1-based

wait_http() { # <url> [tries of 0.1s]
  for _ in $(seq 1 "${2:-300}"); do curl -sf "$1" >/dev/null 2>&1 && return 0; sleep 0.1; done
  echo "timeout waiting for $1" >&2; return 1
}

check_replicas() {
  for i in $(seq 1 $REPLICAS); do
    curl -sf "$(backend "$i")/health" >/dev/null || {
      echo "replica $(backend "$i") is not up; run scripts/gpu/start_vllm.sh" >&2; exit 1; }
  done
}

# write_config <file> <policy> <admission> <warmup> [canary]
write_config() {
  local f=$1 policy=$2 adm=$3 warm=$4 canary=${5:-false} n=$REPLICAS
  [ "$canary" = true ] && n=3
  {
    echo "listen: \":$GW_PORT\""
    echo "admin_listen: \":$ADMIN_PORT\""
    echo "pools:"
    echo "  - name: stable"
    echo "    static:"
    for i in $(seq 1 $n); do echo "      - \"$(backend "$i")\""; done
    if [ "$canary" = true ]; then
      echo "  - name: canary"
      echo "    static: [\"$(backend 4)\"]"
    fi
    echo "health: {interval: 1s, timeout: 1s, scrape_interval: 100ms}"
    echo "routing: {policy: $policy, max_attempts: 2, queue_weight: 1.0, metrics_staleness: 1s}"
    echo "admission: {enabled: $adm, max_inflight_per_backend: $PER_BACKEND, max_queue: $MAX_QUEUE, max_queue_wait: $MAX_QUEUE_WAIT}"
    echo "warmup: {enabled: $warm, model: \"$SERVED_NAME\", prompt_tokens: [16, 512, 2048], max_tokens: 8, timeout: 300s}"
    if [ "$canary" = true ]; then
      echo "canary: {enabled: true, auto_start: true, steps: [10, 25], step_interval: 15s, min_requests: 50, slo: {ttft_p99: ${CANARY_TTFT_SLO:-1s}, max_error_rate: 0.02${CANARY_TPOT_SLO:+, tpot_p99: $CANARY_TPOT_SLO}}}"
    fi
    echo "timeouts: {default: 120s, max: 600s}"
  } >"$f"
}

start_gateway() { # <name> <write_config args...>
  local name=$1; shift
  write_config "$RAW/gateway-$name.yaml" "$@"
  ./bin/gateway -config "$RAW/gateway-$name.yaml" >"$RAW/gateway-$name.log" 2>&1 &
  GW_PID=$!; PIDS+=("$GW_PID")
  wait_http "http://localhost:$GW_PORT/readyz" 3000   # warm-up can take a while
}
stop_gateway() { kill "$GW_PID" 2>/dev/null || true; wait "$GW_PID" 2>/dev/null || true; }

loadgen() { # <label> <phases>
  ./bin/loadgen -url "http://localhost:$GW_PORT/v1/completions" -label "$1" -phases "$2" \
    -model "$SERVED_NAME" -ignore-eos -unique-prompts -timeout 180s ${PROMPT_NONCE:+-prompt-nonce $PROMPT_NONCE} \
    -seed "$SEED" -long-frac "$LONG_FRAC" -out "$RAW/$1.json" | tail -n +3
}

snap_vllm() { # <file>: vLLM counters/gauges of every replica (prefix cache, requests, tokens)
  for i in $(seq 1 $REPLICAS); do
    curl -s "$(backend "$i")/metrics" | grep -E '^vllm:(prefix_cache_(hits|queries)_total|num_requests_(running|waiting)|prompt_tokens_total|generation_tokens_total|request_success_total)' |
      sed "s|^|replica$i |"
  done >"$1"
}

header() {
  echo "| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |"
  echo "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|"
}

bench_calibrate() {
  check_replicas
  echo "### Calibration"
  echo
  echo "loadgen prompts are synthetic; real token counts under the Qwen tokenizer:"
  for n in 64 2000; do
    local prompt; prompt="request 1: $(printf 'lore%.0s' $(seq 1 $n))"
    local count
    count=$(curl -s "$(backend 1)/tokenize" -H 'content-type: application/json' \
      -d "{\"model\":\"$SERVED_NAME\",\"prompt\":\"$prompt\"}" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("count","?"))')
    echo "- -short-prompt/-long-prompt $n -> $count tokens"
  done
  echo
  echo "Single request per replica (2000-token prompt, 256 output tokens), unloaded:"
  for i in $(seq 1 $REPLICAS); do
    ./bin/loadgen -url "$(backend "$i")/v1/completions" -label "replica$i" -phases "run:10s@0.5" \
      -model "$SERVED_NAME" -ignore-eos -unique-prompts -long-frac 1 -warmup 2 -seed "$SEED" | tail -n +3 | tail -1
  done
  echo
}

bench_sweep() {
  check_replicas
  echo ">> sweep: least-load, admission off, QPS in [$SWEEP_QPS], $DURATION each"
  {
    echo "### Capacity sweep (least-load, admission off, ${LONG_FRAC} long requests)"
    echo
    header
    start_gateway sweep least-load false false
    for q in $SWEEP_QPS; do loadgen "sweep-${q}qps" "run:$DURATION@$q"; done
    stop_gateway
    echo
    echo "Capacity = highest QPS where TTFT p50 stays flat and out tok/s still grows."
    echo
  } | tee -a "$RAW/results.md"
}

bench_routing() {
  check_replicas
  echo ">> routing: $QPS QPS for $DURATION, seed=$SEED"
  {
    echo "### Routing policy at $QPS QPS (4x Qwen2.5-7B on RTX 4090, ${LONG_FRAC} long, admission off, seed $SEED)"
    echo
    header
    # PAIRED_TRACE=1: both policies get the same prompt nonce, i.e. byte-identical traces.
    local PROMPT_NONCE=""
    [ "${PAIRED_TRACE:-0}" = 1 ] && PROMPT_NONCE=$(printf 'routing-%s-%s' "$SEED" "$QPS" | cksum | cut -d' ' -f1)
    for policy in round-robin least-load; do
      local label="routing-${QPS}qps-$policy-s$SEED"
      start_gateway "$label" "$policy" false false
      # Sample per-replica load (gateway in-flight + scraped vLLM queue) every 0.5s.
      ( while :; do printf '{"t":%s,"backends":%s}\n' "$(date +%s.%N)" \
          "$(curl -s "http://localhost:$ADMIN_PORT/admin/backends" | tr -d '\n')"; sleep 0.5; done ) >"$RAW/$label-backends.jsonl" &
      local sampler=$!
      snap_vllm "$RAW/$label-vllm-before.txt"
      loadgen "$label" "run:$DURATION@$QPS"
      snap_vllm "$RAW/$label-vllm-after.txt"
      kill "$sampler" 2>/dev/null || true
      curl -s "http://localhost:$ADMIN_PORT/metrics" >"$RAW/$label-gateway-metrics.txt"
      stop_gateway
    done
    echo
  } | tee -a "$RAW/results.md"
}

bench_spike() {
  check_replicas
  local spike; spike=$(awk "BEGIN{print $BASE_QPS*3}")
  echo ">> spike: $BASE_QPS -> $spike -> $BASE_QPS QPS"
  {
    echo "### 3x spike ($BASE_QPS -> $spike -> $BASE_QPS QPS, least-load), admission off vs on"
    echo "admission: max_inflight_per_backend=$PER_BACKEND max_queue=$MAX_QUEUE max_queue_wait=$MAX_QUEUE_WAIT"
    echo
    header
    for adm in false true; do
      start_gateway "spike-adm-$adm" least-load "$adm" false
      loadgen "spike-admission-$adm" "base:$PHASE_DURATION@$BASE_QPS,spike:$PHASE_DURATION@$spike,recover:$PHASE_DURATION@$BASE_QPS"
      stop_gateway
      sleep 20   # let vLLM drain the backlog before the next run
    done
    echo
  } | tee -a "$RAW/results.md"
}

bench_coldstart() {
  local qps=${COLD_QPS:-$BASE_QPS} join_after=${JOIN_AFTER:-20} dur=${COLD_DURATION:-240s}
  echo ">> coldstart: GPU 3 replica restarted ${join_after}s into a $dur run at $qps QPS"
  {
    echo "### Replica restart mid-run ($qps QPS, least-load; GPU 3 restarted after ${join_after}s)"
    echo
    header
    for warm in false true; do
      check_replicas
      start_gateway "coldstart-warm-$warm" least-load false "$warm"
      bash scripts/gpu/start_vllm.sh stop-one 3 >/dev/null 2>&1 || true
      ( sleep "$join_after"; bash scripts/gpu/start_vllm.sh one 3 ) >"$RAW/coldstart-restart-$warm.log" 2>&1 &
      PIDS+=($!)
      loadgen "coldstart-warmup-gating-$warm" "run:$dur@$qps"
      stop_gateway
      wait_http "$(backend 4)/health" 3000
    done
    echo
  } | tee -a "$RAW/results.md"
}

bench_canary_variant() { # <name> <extra vLLM args for the GPU 3 replica>
  local name=$1 extra=$2 qps=${CANARY_QPS:-$BASE_QPS} dur=${CANARY_DURATION:-150s}
  EXTRA_ARGS="$extra" bash scripts/gpu/start_vllm.sh one 3 >/dev/null
  wait_http "$(backend 4)/health" 3000
  check_replicas
  start_gateway "canary-$name" least-load false true true
  ./bin/loadgen -url "http://localhost:$GW_PORT/v1/completions" -label "canary-$name" -phases "run:$dur@$qps" \
    -model "$SERVED_NAME" -ignore-eos -unique-prompts -timeout 180s \
    -seed "$SEED" -long-frac "$LONG_FRAC" -out "$RAW/canary-$name.json" >/dev/null
  curl -s "http://localhost:$ADMIN_PORT/admin/canary" >"$RAW/canary-$name-status.json"
  stop_gateway
  python3 - "$name" "$RAW/canary-$name-status.json" "$RAW/canary-$name.json" "$RAW/gateway-canary-$name.log" <<'PY'
import json, sys
from datetime import datetime
name, status, run = sys.argv[1], json.load(open(sys.argv[2])), json.load(open(sys.argv[3]))
steps = " -> ".join(f"{v['weight_percent']}%:{v['decision']}" for v in status.get("history", []))
s = [s for s in run["summaries"] if s["label"].endswith("/all")][0]
# Time from the rollout starting (canary weight > 0, i.e. the candidate first
# receives traffic) to the final decision (weight -> 0 on rollback).
def ts(line):
    t = json.loads(line)["time"]
    return datetime.fromisoformat(t[:26].rstrip("Z") + "+00:00")
start = end = None
for line in open(sys.argv[4]):
    if '"canary rollout started"' in line and start is None:
        start = ts(line)
    elif ('"canary rolled back"' in line or '"canary promoted"' in line) and start and end is None:
        end = ts(line)
dt = f"{(end - start).total_seconds():.1f}s" if start and end else "n/a"
print(f"| {name} | {status.get('state')} | {steps} | {status.get('reason','')} | {dt} | {s['sent']} | {s['errors']} |")
PY
}

bench_canary() {
  echo ">> canary: GPU 3 as canary (healthy; --enforce-eager = no CUDA graphs; --max-num-seqs 2 = misconfigured batch size)"
  {
    echo "### Canary rollout (3 stable + 1 canary replica, steps 10/25%, 15s windows, SLO p99 TTFT <= ${CANARY_TTFT_SLO:-1s})"
    echo
    echo "min_requests per verdict: 50, SLO error rate <= 2%"
    echo
    echo "| canary | final state | analysis windows | reason | rollout start -> decision | client requests | client errors |"
    echo "|---|---|---|---|---:|---:|---:|"
    bench_canary_variant healthy ""
    bench_canary_variant eager "--enforce-eager"
    bench_canary_variant seqs2 "--max-num-seqs 2"
    echo
  } | tee -a "$RAW/results.md"
  echo ">> restoring GPU 3 replica"
  bash scripts/gpu/start_vllm.sh one 3 >/dev/null
  wait_http "$(backend 4)/health" 3000
}

# Canary with the TPOT SLO (CANARY_TPOT_SLO) on: healthy vs --enforce-eager.
bench_canary_tpot() {
  : "${CANARY_TPOT_SLO:?set CANARY_TPOT_SLO, e.g. 52ms}"
  echo ">> canary with TPOT SLO $CANARY_TPOT_SLO: healthy vs --enforce-eager"
  {
    echo "### Canary rollout with TPOT SLO (3 stable + 1 canary, steps 10/25%, 15s windows, SLO p99 TTFT <= ${CANARY_TTFT_SLO:-1s}, p99 TPOT <= $CANARY_TPOT_SLO, errors <= 2%)"
    echo
    echo "| canary | final state | analysis windows | reason | rollout start -> decision | client requests | client errors |"
    echo "|---|---|---|---|---:|---:|---:|"
    for v in ${CANARY_TPOT_VARIANTS:-eager healthy}; do
      case $v in
        eager) bench_canary_variant tpot-eager "--enforce-eager" ;;
        healthy) bench_canary_variant tpot-healthy "" ;;
      esac
    done
    echo
  } | tee -a "$RAW/results.md"
}

case "${1:-}" in
  calibrate) bench_calibrate | tee -a "$RAW/results.md" ;;
  sweep) bench_sweep ;;
  routing) bench_routing ;;
  spike) bench_spike ;;
  coldstart) bench_coldstart ;;
  canary) bench_canary ;;
  canary-tpot) bench_canary_tpot ;;
  all) bench_routing; bench_spike; bench_coldstart; bench_canary ;;
  *) sed -n '2,14p' "$0"; exit 2 ;;
esac
echo ">> results appended to $RAW/results.md"
