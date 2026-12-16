# vLLM prefix-cache hit rate during each experiment

Source: vLLM periodic stats log lines (about every 10 s; vLLM's rolling hit rate over recent requests), inside [gateway start, start + run duration], weighted by prompt throughput. GPU N = replica on GPU N. GPU 3 was restarted several times; its log only covers its latest start.

| start (UTC) | experiment | GPU0 | GPU1 | GPU2 | GPU3 |
|---|---|---:|---:|---:|---:|
| 19:44:20 | smoke | 20% | - | - | - |
| 19:46:27 | sweep | 26% | 26% | 28% | - |
| 20:16:37 | routing-round-robin | 0% | 0% | 0% | - |
| 20:19:00 | routing-least-load | 0% | 0% | 3% | - |
| 20:21:16 | spike-adm-false | 0% | 0% | 1% | - |
| 20:25:14 | spike-adm-true | 0% | 0% | 0% | - |
| 20:28:39 | cancel | 0% | 0% | 0% | - |
| 20:45:02 | canary-healthy | 0% | 0% | 0% | - |
| 20:48:13 | canary-eager | 8% | 8% | 9% | - |
| 20:51:33 | canary-seqs2 | 22% | 21% | 24% | - |
| 21:02:11 | routing-20qps-round-robin-s42 | 26% | 23% | 28% | - |
| 21:04:18 | routing-20qps-least-load-s42 | 28% | 24% | 26% | - |
| 21:06:24 | routing-20qps-round-robin-s7 | 23% | 19% | 18% | - |
| 21:08:29 | routing-20qps-least-load-s7 | 17% | 16% | 17% | - |
| 21:10:35 | routing-20qps-round-robin-s1234 | 19% | 16% | 18% | - |
| 21:12:40 | routing-20qps-least-load-s1234 | 17% | 14% | 15% | - |
| 21:14:45 | routing-24qps-round-robin-s42 | 15% | 17% | 18% | - |
| 21:17:00 | routing-24qps-least-load-s42 | 4% | 7% | 6% | - |
| 21:19:12 | routing-24qps-round-robin-s7 | 0% | 4% | 0% | - |
| 21:21:28 | routing-24qps-least-load-s7 | 0% | 0% | 0% | - |
| 21:23:43 | routing-24qps-round-robin-s1234 | 0% | 0% | 0% | - |
| 21:26:04 | routing-24qps-least-load-s1234 | 0% | 0% | 1% | - |
