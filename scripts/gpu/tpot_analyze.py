#!/usr/bin/env python3
"""Per-request TPOT from loadgen JSON for scripts/gpu/tpot_ab.sh rounds.

TPOT of one request = (e2e - ttft) / (tokens - 1): mean time per output token
after the first. loadgen records no per-token timestamps, so this is a
per-request mean, not an inter-token-latency distribution.

Windowed p99: requests in arrival order, split into consecutive windows of
WINDOW requests (the canary controller's min_requests), p99 per window.

    python3 scripts/gpu/tpot_analyze.py bench/gpu-raw/tpot aa ab
"""
import glob
import json
import os
import re
import statistics
import sys

WINDOW = 50
root = sys.argv[1]
rounds = sys.argv[2:]


def pct(xs, p):
    xs = sorted(xs)
    return xs[min(len(xs) - 1, int(p * len(xs)))]


def load(path):
    d = json.load(open(path))
    rs = sorted((r for r in d["results"] if r["status"] == 200 and r["tokens"] > 1), key=lambda r: r["start"])
    tp = [(r["e2e"] - r["ttft"]) / 1e6 / (r["tokens"] - 1) for r in rs]
    ttft = [r["ttft"] / 1e6 for r in rs]
    win = [pct(tp[i:i + WINDOW], 0.99) for i in range(0, len(tp) - WINDOW + 1, WINDOW)]
    longs = [t for t, r in zip(tp, rs) if r["kind"] == "long"]
    errs = sum(1 for r in d["results"] if r["status"] != 200)
    return dict(n=len(tp), errs=errs, p50=pct(tp, 0.5), p90=pct(tp, 0.9), p99=pct(tp, 0.99),
                long_p50=pct(longs, 0.5) if longs else 0, ttft_p50=pct(ttft, 0.5), ttft_p99=pct(ttft, 0.99),
                win=win)


print("| round | QPS | seed | GPU | requests | errors | TPOT p50 | TPOT p90 | TPOT p99 | long-req TPOT p50 | 50-req window p99 min / max | TTFT p50 / p99 |")
print("|---|---:|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|")
rows = {}
for rnd in rounds:
    for path in sorted(glob.glob(os.path.join(root, rnd, "gpu*-*qps-s*.json"))):
        m = re.search(r"gpu(\d)-([\d.]+)qps-s(\d+)\.json$", path)
        g, q, s = m.group(1), m.group(2), m.group(3)
        x = load(path)
        rows[(rnd, q, s, g)] = x
        print(f"| {rnd} | {q} | {s} | {g} | {x['n']} | {x['errs']} | {x['p50']:.2f} ms | {x['p90']:.2f} ms | {x['p99']:.2f} ms "
              f"| {x['long_p50']:.2f} ms | {min(x['win']):.2f} / {max(x['win']):.2f} ms | {x['ttft_p50']:.0f} / {x['ttft_p99']:.0f} ms |")

print()
print("Paired ratio vs GPU 0 (same seed, same time, identical workload):")
print()
print("| round | QPS | seed | GPU | TPOT p50 ratio | TPOT p99 ratio | long-req TPOT p50 ratio |")
print("|---|---:|---:|---|---:|---:|---:|")
for (rnd, q, s, g), x in sorted(rows.items()):
    if g == "0" or (rnd, q, s, "0") not in rows:
        continue
    r0 = rows[(rnd, q, s, "0")]
    print(f"| {rnd} | {q} | {s} | {g} | {x['p50'] / r0['p50']:.3f} | {x['p99'] / r0['p99']:.3f} | {x['long_p50'] / r0['long_p50']:.3f} |")

# Healthy windows: GPUs listed in HEALTHY_GPUS (default 0 1 2) of the given rounds.
healthy_gpus = os.environ.get("HEALTHY_GPUS", "0 1 2").split()
healthy = [w for (rnd, q, s, g), x in rows.items() if g in healthy_gpus for w in x["win"]]
subject = [w for (rnd, q, s, g), x in rows.items() if g not in healthy_gpus for w in x["win"]]
if healthy:
    print()
    print(f"Healthy GPUs {healthy_gpus} 50-request window p99 TPOT: n={len(healthy)} windows, "
          f"median {statistics.median(healthy):.2f} ms, max {max(healthy):.2f} ms")
if subject:
    print(f"Other GPUs 50-request window p99 TPOT: n={len(subject)} windows, "
          f"median {statistics.median(subject):.2f} ms, max {max(subject):.2f} ms")
