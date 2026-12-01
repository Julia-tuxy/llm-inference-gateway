#!/usr/bin/env bash
# Validates cancellation propagation against real vLLM replicas: when a client
# disconnects, or its X-Request-Timeout deadline passes, the gateway must close
# the upstream connection so vLLM aborts the sequence and stops generating.
#
# For each case it sends N long streaming requests (max_tokens=MAX_TOKENS with
# ignore_eos, i.e. tens of seconds of decode each), ends them early, and then
# reads from the vLLM replicas' own /metrics:
#   - vllm:num_requests_running (summed over replicas) after the cut
#   - vllm:generation_tokens_total growth in the window after the cut
# A control case lets the same requests run past the same point uncut.
#
# Start the replicas first: bash scripts/gpu/start_vllm.sh
set -euo pipefail
cd "$(dirname "$0")/../.."

SERVED_NAME=${SERVED_NAME:-qwen2.5-7b}
BASE_PORT=${BASE_PORT:-8000}
N=${N:-16}
MAX_TOKENS=${MAX_TOKENS:-3000}
CUT_AFTER=${CUT_AFTER:-3}        # seconds before the client disconnects / deadline
SETTLE=${SETTLE:-1}              # seconds after the cut before the first sample
WINDOW=${WINDOW:-5}              # seconds over which token growth is measured
GW_PORT=18080 ADMIN_PORT=19090
RAW=bench/gpu-raw
OUT=$RAW/cancellation.md
mkdir -p "$RAW"
[ -x bin/gateway ] || make build

cfg=$RAW/gateway-cancel.yaml
{
  echo "listen: \":$GW_PORT\""
  echo "admin_listen: \":$ADMIN_PORT\""
  echo "pools:"
  echo "  - name: stable"
  echo "    static:"
  for i in 1 2 3 4; do echo "      - \"http://localhost:$((BASE_PORT + i))\""; done
  echo "health: {interval: 1s, timeout: 1s, scrape_interval: 100ms}"
  echo "routing: {policy: least-load, max_attempts: 1}"
  echo "admission: {enabled: false}"
  echo "warmup: {enabled: false}"
  echo "timeouts: {default: 120s, max: 600s}"
} >"$cfg"
./bin/gateway -config "$cfg" >"$RAW/gateway-cancel.log" 2>&1 &
GW=$!
trap 'kill $GW 2>/dev/null || true; pkill -f "curl -sN localhost:$GW_PORT" 2>/dev/null || true' EXIT
for _ in $(seq 1 100); do curl -sf "localhost:$GW_PORT/readyz" >/dev/null && break; sleep 0.1; done

vsum() { # <metric name> -> sum over the 4 replicas
  for i in 1 2 3 4; do curl -s "localhost:$((BASE_PORT + i))/metrics"; done |
    awk -v m="$1" '$1 == m || index($1, m "{") == 1 {s += $NF} END {printf "%.0f", s}'
}
gwmetric() { curl -s "localhost:$ADMIN_PORT/metrics" | awk -v m="$1" 'index($0, m) == 1 {s += $NF} END {printf "%.0f", s}'; }

wait_idle() { for _ in $(seq 1 120); do [ "$(vsum vllm:num_requests_running)" = 0 ] && return; sleep 1; done; echo "replicas not idle" >&2; exit 1; }

body="{\"model\":\"$SERVED_NAME\",\"prompt\":\"Write a very long story.\",\"max_tokens\":$MAX_TOKENS,\"ignore_eos\":true,\"stream\":true}"

run_case() { # <name> <curl extra args...>
  local name=$1; shift
  wait_idle
  local c0 d0; c0=$(gwmetric 'gateway_upstream_cancellations_total{pool="stable",reason="client_disconnect"}'); d0=$(gwmetric 'gateway_upstream_cancellations_total{pool="stable",reason="deadline"}')
  local pids=() t0; t0=$(date +%s.%N)
  for _ in $(seq 1 "$N"); do
    curl -sN "localhost:$GW_PORT/v1/completions" -H 'content-type: application/json' "$@" -d "$body" >/dev/null 2>&1 &
    pids+=($!)
  done
  sleep 1
  local running_before; running_before=$(vsum vllm:num_requests_running)
  sleep $((CUT_AFTER - 1))
  sleep "$SETTLE"
  local running_after tok1 tok2; running_after=$(vsum vllm:num_requests_running)
  tok1=$(vsum vllm:generation_tokens_total); sleep "$WINDOW"; tok2=$(vsum vllm:generation_tokens_total)
  local c1 d1; c1=$(gwmetric 'gateway_upstream_cancellations_total{pool="stable",reason="client_disconnect"}'); d1=$(gwmetric 'gateway_upstream_cancellations_total{pool="stable",reason="deadline"}')
  local alive=0; for p in "${pids[@]}"; do kill -0 "$p" 2>/dev/null && alive=$((alive + 1)); done
  for p in "${pids[@]}"; do kill "$p" 2>/dev/null || true; done; wait "${pids[@]}" 2>/dev/null || true
  printf "| %s | %d | %s | %s | %s | %.0f | %s | %s |\n" "$name" "$N" "$running_before" "$running_after" "$alive" \
    "$(awk "BEGIN{print ($tok2-$tok1)/$WINDOW}")" "$((c1 - c0))" "$((d1 - d0))"
}

{
  echo "### Cancellation propagation (4x Qwen2.5-7B, $N streams x max_tokens=$MAX_TOKENS, cut at ${CUT_AFTER}s, sampled ${SETTLE}s after the cut, tokens over ${WINDOW}s)"
  echo
  echo "| case | streams | vLLM running before cut | vLLM running after cut | clients still open | vLLM gen tok/s after cut | gw cancels (client_disconnect) | gw cancels (deadline) |"
  echo "|---|---:|---:|---:|---:|---:|---:|---:|"
  run_case control
  run_case client-disconnect --max-time "$CUT_AFTER"
  run_case deadline -H "X-Request-Timeout: ${CUT_AFTER}s"
  echo
} | tee -a "$OUT"
