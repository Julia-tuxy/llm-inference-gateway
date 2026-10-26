#!/usr/bin/env bash
# Local benchmark: N mock vLLM replicas behind the gateway, driven by loadgen.
#
#   scripts/bench.sh routing   # round-robin vs least-load at fixed QPS
#   scripts/bench.sh spike     # 3x traffic spike, admission control off vs on
#   scripts/bench.sh all
#
# Tunables (env): REPLICAS, SLOTS, QPS, BASE_QPS, DURATION, SEED, LONG_FRAC
set -euo pipefail
cd "$(dirname "$0")/.."

REPLICAS=${REPLICAS:-4}
SLOTS=${SLOTS:-16}
QPS=${QPS:-30}
BASE_QPS=${BASE_QPS:-15}
DURATION=${DURATION:-60s}
PHASE_DURATION=${PHASE_DURATION:-30s}
SEED=${SEED:-42}
LONG_FRAC=${LONG_FRAC:-0.3}
PER_BACKEND=${PER_BACKEND:-8}
MAX_QUEUE=${MAX_QUEUE:-32}
MAX_QUEUE_WAIT=${MAX_QUEUE_WAIT:-500ms}

MOCK_BASE_PORT=18000
GW_PORT=18080
ADMIN_PORT=19090
RAW=bench/raw
mkdir -p "$RAW" bin
PIDS=()

cleanup() { for p in "${PIDS[@]:-}"; do kill "$p" 2>/dev/null || true; done; wait 2>/dev/null || true; }
trap cleanup EXIT

echo ">> building"
go build -o bin/gateway ./cmd/gateway
go build -o bin/mockvllm ./cmd/mockvllm
go build -o bin/loadgen ./cmd/loadgen

wait_http() {
  for _ in $(seq 1 200); do curl -sf "$1" >/dev/null 2>&1 && return 0; sleep 0.05; done
  echo "timeout waiting for $1" >&2; return 1
}

start_mocks() {
  for i in $(seq 1 "$REPLICAS"); do
    ./bin/mockvllm -addr ":$((MOCK_BASE_PORT + i))" -slots "$SLOTS" "$@" >"$RAW/mock$i.log" 2>&1 &
    PIDS+=($!)
  done
  for i in $(seq 1 "$REPLICAS"); do wait_http "http://localhost:$((MOCK_BASE_PORT + i))/health"; done
}

# start_gateway <policy> <admission:true|false>
start_gateway() {
  local cfg="$RAW/gateway-$1-$2.yaml"
  {
    echo "listen: \":$GW_PORT\""
    echo "admin_listen: \":$ADMIN_PORT\""
    echo "pools:"
    echo "  - name: stable"
    echo "    static:"
    for i in $(seq 1 "$REPLICAS"); do echo "      - \"http://localhost:$((MOCK_BASE_PORT + i))\""; done
    echo "health: {interval: 1s, timeout: 1s, scrape_interval: 100ms}"
    echo "routing: {policy: $1, max_attempts: 2, queue_weight: 1.0, metrics_staleness: 1s}"
    echo "admission: {enabled: $2, max_inflight_per_backend: $PER_BACKEND, max_queue: $MAX_QUEUE, max_queue_wait: $MAX_QUEUE_WAIT}"
    echo "timeouts: {default: 120s, max: 600s}"
  } >"$cfg"
  ./bin/gateway -config "$cfg" >"$RAW/gateway-$1-$2.log" 2>&1 &
  GW_PID=$!
  PIDS+=($GW_PID)
  wait_http "http://localhost:$GW_PORT/readyz"
}

stop_gateway() { kill "$GW_PID" 2>/dev/null || true; wait "$GW_PID" 2>/dev/null || true; }

loadgen() { # <label> <phases>
  ./bin/loadgen -url "http://localhost:$GW_PORT/v1/completions" -label "$1" -phases "$2" \
    -seed "$SEED" -long-frac "$LONG_FRAC" -out "$RAW/$1.json" | tail -n +3
}

header() {
  echo "| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |"
  echo "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|"
}

bench_routing() {
  echo ">> routing: $REPLICAS replicas, $QPS QPS for $DURATION, long_frac=$LONG_FRAC, seed=$SEED"
  start_mocks
  {
    echo "### Routing policy at $QPS QPS ($REPLICAS replicas x $SLOTS slots, ${LONG_FRAC} long requests, admission off)"
    echo
    header
    for policy in round-robin least-load; do
      start_gateway "$policy" false
      loadgen "$policy" "run:$DURATION@$QPS"
      stop_gateway
    done
    echo
  } | tee -a "$RAW/results.md"
  cleanup; PIDS=()
}

bench_spike() {
  local spike
  spike=$(awk "BEGIN{print $BASE_QPS*3}")
  echo ">> spike: $BASE_QPS -> $spike -> $BASE_QPS QPS"
  start_mocks
  {
    echo "### 3x spike ($BASE_QPS -> $spike -> $BASE_QPS QPS, least-load), admission off vs on"
    echo "admission: max_inflight_per_backend=$PER_BACKEND max_queue=$MAX_QUEUE max_queue_wait=$MAX_QUEUE_WAIT"
    echo
    header
    for adm in false true; do
      start_gateway least-load "$adm"
      loadgen "admission-$adm" "base:$PHASE_DURATION@$BASE_QPS,spike:$PHASE_DURATION@$spike,recover:$PHASE_DURATION@$BASE_QPS"
      stop_gateway
    done
    echo
  } | tee -a "$RAW/results.md"
  cleanup; PIDS=()
}

: >"$RAW/results.md"
case "${1:-all}" in
  routing) bench_routing ;;
  spike) bench_spike ;;
  all) bench_routing; bench_spike ;;
  *) echo "usage: $0 [routing|spike|all]"; exit 2 ;;
esac
echo ">> results in $RAW/results.md"
