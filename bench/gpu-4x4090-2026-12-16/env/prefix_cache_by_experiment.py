import re, glob, json
from datetime import datetime, timedelta
pat = re.compile(r"INFO (\d\d-\d\d \d\d:\d\d:\d\d).*Avg prompt throughput: ([\d.]+) tokens/s.*Prefix cache hit rate: ([\d.]+)%")
series = {}
for g in range(4):
    for line in open(f"vllm/gpu{g}.log", errors="ignore"):
        m = pat.search(line)
        if m:
            t = datetime.strptime("2026-" + m.group(1), "%Y-%m-%d %H:%M:%S")
            series.setdefault(g, []).append((t, float(m.group(2)), float(m.group(3))))
def dur(f):
    return 470 if "sweep" in f else 185 if "spike" in f else 155 if "canary" in f else 125 if "routing" in f else 40
print("# vLLM prefix-cache hit rate during each experiment\n")
print("Source: vLLM periodic stats log lines (about every 10 s; vLLM's rolling hit rate over recent requests), "
      "inside [gateway start, start + run duration], weighted by prompt throughput. GPU N = replica on GPU N. "
      "GPU 3 was restarted several times; its log only covers its latest start.\n")
print("| start (UTC) | experiment | GPU0 | GPU1 | GPU2 | GPU3 |")
print("|---|---|---:|---:|---:|---:|")
def first_ts(f):
    try:
        return datetime.fromisoformat(json.loads(open(f).readline())["time"][:19])
    except Exception:
        return None
files = [(first_ts(f), f) for f in glob.glob("gateway-*.log")]
for a, f in sorted(x for x in files if x[0]):
    b = a + timedelta(seconds=dur(f))
    cells = []
    for g in range(4):
        pts = [(p, r) for (t, p, r) in series.get(g, []) if a <= t <= b and p > 0]
        cells.append(f"{sum(p*r for p, r in pts) / sum(p for p, _ in pts):.0f}%" if pts else "-")
    print(f"| {a:%H:%M:%S} | {f[8:-4]} | " + " | ".join(cells) + " |")
