#!/usr/bin/env python3
"""Paired round-robin vs least-load summary for a routing result directory.

For every routing-<qps>qps-<policy>-s<seed>.json pair it reports achieved
request rate, success/rejection counts, TTFT p50/p99, output tokens/s,
vLLM prefix-cache hit rate during the run (from -vllm-before/-after.txt
snapshots, if present), checks that both policies saw the identical
arrival trace, and the paired p99 TTFT reduction with its median per QPS.

    python3 scripts/gpu/routing_summary.py bench/gpu-raw-clean
"""
import glob
import json
import os
import re
import statistics
import sys

raw = sys.argv[1]


def summary(run, label_suffix="/all"):
    return [s for s in run["summaries"] if s["label"].endswith(label_suffix)][0]


def pct(xs, p):
    xs = sorted(xs)
    return xs[min(len(xs) - 1, int(p * len(xs)))] if xs else float("nan")


def vllm_counters(path):
    tot = {}
    if not os.path.exists(path):
        return None
    for line in open(path):
        parts = line.split()
        if len(parts) < 3:
            continue
        name = parts[1].split("{")[0]
        tot[name] = tot.get(name, 0.0) + float(parts[-1])
    return tot


runs = {}
for path in glob.glob(os.path.join(raw, "routing-*qps-*-s*.json")):
    m = re.search(r"routing-([\d.]+)qps-(round-robin|least-load)-s(\d+)\.json$", path)
    if m:
        runs[(m.group(1), m.group(3), m.group(2))] = path

print("| QPS | seed | policy | sent | achieved req/s | ok | 429 | errors | success rate | TTFT p50 | TTFT p99 | out tok/s | prefix-cache hit rate | trace identical to pair |")
print("|---:|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|")
red = {}
for (q, s, pol) in sorted(runs, key=lambda k: (float(k[0]), int(k[1]) if k[1] != "42" else -1, k[2] != "round-robin")):
    path = runs[(q, s, pol)]
    run = json.load(open(path))
    res = run["results"]
    dur = sum(p["duration"] for p in run["phases"]) / 1e9
    sm = summary(run)
    ok = sum(1 for r in res if r["status"] == 200 and not r.get("err"))
    rej = sum(1 for r in res if r["status"] == 429)
    err = len(res) - ok - rej
    label = os.path.basename(path)[:-5]
    b, a = vllm_counters(os.path.join(raw, f"{label}-vllm-before.txt")), vllm_counters(os.path.join(raw, f"{label}-vllm-after.txt"))
    hit = "n/a"
    if a and b:
        dq = a.get("vllm:prefix_cache_queries_total", 0) - b.get("vllm:prefix_cache_queries_total", 0)
        dh = a.get("vllm:prefix_cache_hits_total", 0) - b.get("vllm:prefix_cache_hits_total", 0)
        hit = f"{dh / dq:.1%}" if dq > 0 else f"0 queries (caching off), {dh:.0f} hits"
    other = runs.get((q, s, "least-load" if pol == "round-robin" else "round-robin"))
    same = "n/a"
    if other:
        o = json.load(open(other))["results"]
        same = "yes" if [(r["start"], r["kind"]) for r in res] == [(r["start"], r["kind"]) for r in o] else "NO"
    # Same percentiles loadgen prints (and earlier tables used).
    p50, p99 = sm["ttft_p50_s"], sm["ttft_p99_s"]
    red.setdefault(q, {}).setdefault(s, {})[pol] = p99
    print(f"| {q} | {s} | {pol} | {len(res)} | {len(res) / dur:.2f} | {ok} | {rej} | {err} | {ok / len(res):.1%} | {p50:.3f} s | {p99:.3f} s "
          f"| {sm['output_tok_per_s']:.0f} | {hit} | {same} |")

print()
print("| QPS | seed | RR p99 | LL p99 | paired p99 reduction |")
print("|---:|---:|---:|---:|---:|")
for q in sorted(red, key=float):
    rs = []
    for s, d in red[q].items():
        if "round-robin" in d and "least-load" in d:
            r = 1 - d["least-load"] / d["round-robin"]
            rs.append(r)
            print(f"| {q} | {s} | {d['round-robin']:.3f} s | {d['least-load']:.3f} s | {-r:.1%} |")
    if rs:
        print(f"| {q} | **median** | | | **{-statistics.median(rs):.1%}** |")
