#!/usr/bin/env python3
"""Per-replica load for routing runs (bench_gpu.sh routing).

Reads, for each label, <label>-backends.jsonl (gateway /admin/backends sampled
every 0.5 s: gateway in-flight and scraped vllm:num_requests_waiting/running)
and <label>-gateway-metrics.txt (gateway_requests_total per backend at the end).

    python3 scripts/gpu/analyze_routing.py bench/gpu-raw
"""
import glob
import json
import os
import re
import statistics
import sys

raw = sys.argv[1] if len(sys.argv) > 1 else "bench/gpu-raw"


def served(metrics_path):
    out = {}
    pat = re.compile(r'^gateway_requests_total\{backend="([^"]+)",code="(\d+)",pool="[^"]+"\} (\S+)')
    for line in open(metrics_path):
        m = pat.match(line)
        if m:
            out.setdefault(m.group(1), {}).setdefault(m.group(2), 0)
            out[m.group(1)][m.group(2)] += float(m.group(3))
    return out


def pct(xs, p):
    xs = sorted(xs)
    return xs[min(len(xs) - 1, int(p * len(xs)))] if xs else 0


print("| run | replica | requests served | share | gateway in-flight mean / p99 | vLLM waiting mean / max | samples with vLLM queue > 0 |")
print("|---|---|---:|---:|---:|---:|---:|")
summary = []
for path in sorted(glob.glob(os.path.join(raw, "routing-*-backends.jsonl"))):
    label = os.path.basename(path)[: -len("-backends.jsonl")]
    samples = []
    for line in open(path):
        try:
            samples.append(json.loads(line))
        except json.JSONDecodeError:
            continue
    # Ignore samples before load starts and after it ends (all idle).
    samples = [s for s in samples if any(b["inflight"] for b in s["backends"])]
    per = {}
    spread = []
    for s in samples:
        infl = [b["inflight"] for b in s["backends"]]
        spread.append(max(infl) - min(infl))
        for b in s["backends"]:
            d = per.setdefault(b["backend"], {"inflight": [], "waiting": []})
            d["inflight"].append(b["inflight"])
            d["waiting"].append(b["vllm_waiting"])
    mpath = os.path.join(raw, f"{label}-gateway-metrics.txt")
    srv = served(mpath) if os.path.exists(mpath) else {}
    total = sum(sum(v.values()) for v in srv.values()) or 1
    for be in sorted(per):
        d = per[be]
        n = sum(srv.get(be, {}).values())
        busy = sum(1 for w in d["waiting"] if w > 0) / max(1, len(d["waiting"]))
        print(f"| {label} | {be} | {n:.0f} | {n / total:.1%} | {statistics.mean(d['inflight']):.1f} / {pct(d['inflight'], 0.99):.0f} "
              f"| {statistics.mean(d['waiting']):.2f} / {max(d['waiting']):.0f} | {busy:.1%} |")
    allwait = [w for d in per.values() for w in d["waiting"]]
    summary.append((label, len(samples), statistics.mean(spread) if spread else 0, pct(spread, 0.99),
                    sum(1 for w in allwait if w > 0) / max(1, len(allwait)), max(allwait) if allwait else 0))

print()
print("| run | samples | in-flight spread (max-min across replicas) mean / p99 | replica-samples with vLLM queue > 0 | max vLLM queue |")
print("|---|---:|---:|---:|---:|")
for label, n, sm, sp, busy, mx in summary:
    print(f"| {label} | {n} | {sm:.1f} / {sp:.0f} | {busy:.1%} | {mx:.0f} |")
