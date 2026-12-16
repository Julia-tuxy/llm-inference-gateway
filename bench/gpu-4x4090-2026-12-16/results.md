### Calibration

loadgen prompts are synthetic; real token counts under the Qwen tokenizer:
- -short-prompt/-long-prompt 64 -> 68 tokens
- -short-prompt/-long-prompt 2000 -> 2004 tokens

Single request per replica (2000-token prompt, 256 output tokens), unloaded:
| replica1/long | 7 | 7 | 0 | 0 | 0.200s | 0.211s | 0.211s | 0.211s | 5.05s | 131 |
| replica2/long | 7 | 7 | 0 | 0 | 0.211s | 0.217s | 0.217s | 0.217s | 5.13s | 131 |
| replica3/long | 7 | 7 | 0 | 0 | 0.213s | 0.216s | 0.216s | 0.216s | 5.09s | 131 |
| replica4/long | 7 | 7 | 0 | 0 | 0.216s | 0.219s | 0.219s | 0.219s | 5.08s | 131 |

### Capacity sweep (least-load, admission off, 0.3 long requests)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| sweep-8qps/all | 454 | 454 | 0 | 0 | 0.046s | 0.220s | 0.359s | 0.566s | 5.56s | 743 |
| sweep-8qps/short | 307 | 307 | 0 | 0 | 0.042s | 0.054s | 0.218s | 0.566s | 1.09s | 163 |
| sweep-8qps/long | 147 | 147 | 0 | 0 | 0.214s | 0.230s | 0.378s | 0.394s | 5.63s | 589 |
| sweep-12qps/all | 704 | 704 | 0 | 0 | 0.049s | 0.225s | 0.340s | 0.514s | 6.17s | 1128 |
| sweep-12qps/short | 479 | 479 | 0 | 0 | 0.045s | 0.076s | 0.246s | 0.372s | 1.07s | 253 |
| sweep-12qps/long | 225 | 225 | 0 | 0 | 0.219s | 0.236s | 0.403s | 0.514s | 6.45s | 891 |
| sweep-16qps/all | 947 | 947 | 0 | 0 | 0.049s | 0.228s | 0.358s | 0.588s | 6.40s | 1460 |
| sweep-16qps/short | 661 | 661 | 0 | 0 | 0.045s | 0.067s | 0.245s | 0.525s | 1.13s | 349 |
| sweep-16qps/long | 286 | 286 | 0 | 0 | 0.220s | 0.239s | 0.419s | 0.588s | 6.85s | 1133 |
| sweep-20qps/all | 1206 | 1206 | 0 | 0 | 0.051s | 0.227s | 0.365s | 0.595s | 6.94s | 1838 |
| sweep-20qps/short | 847 | 847 | 0 | 0 | 0.047s | 0.148s | 0.299s | 0.402s | 1.27s | 447 |
| sweep-20qps/long | 359 | 359 | 0 | 0 | 0.218s | 0.236s | 0.424s | 0.595s | 7.08s | 1419 |
| sweep-24qps/all | 1444 | 1444 | 0 | 0 | 0.060s | 0.326s | 0.753s | 1.402s | 7.21s | 2167 |
| sweep-24qps/short | 1022 | 1022 | 0 | 0 | 0.052s | 0.308s | 0.758s | 1.402s | 1.55s | 539 |
| sweep-24qps/long | 422 | 422 | 0 | 0 | 0.220s | 0.378s | 0.721s | 0.855s | 7.55s | 1663 |
| sweep-28qps/all | 1704 | 1704 | 0 | 0 | 2.069s | 4.462s | 7.298s | 7.778s | 12.34s | 2319 |
| sweep-28qps/short | 1205 | 1205 | 0 | 0 | 2.127s | 4.462s | 7.308s | 7.778s | 8.21s | 570 |
| sweep-28qps/long | 499 | 499 | 0 | 0 | 1.970s | 4.472s | 7.298s | 7.740s | 13.49s | 1782 |
| sweep-32qps/all | 1937 | 1937 | 0 | 0 | 8.025s | 15.447s | 17.083s | 19.866s | 23.00s | 2262 |
| sweep-32qps/short | 1367 | 1367 | 0 | 0 | 8.042s | 15.447s | 16.981s | 19.866s | 18.05s | 544 |
| sweep-32qps/long | 570 | 570 | 0 | 0 | 7.916s | 15.276s | 17.219s | 19.437s | 23.63s | 1741 |

Capacity = highest QPS where TTFT p50 stays flat and out tok/s still grows.

### Routing policy at 20 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 42)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-round-robin-s42/all | 2455 | 2455 | 0 | 0 | 0.060s | 0.490s | 1.932s | 2.460s | 7.86s | 1890 |
| routing-round-robin-s42/short | 1740 | 1740 | 0 | 0 | 0.050s | 0.443s | 1.896s | 2.437s | 2.74s | 456 |
| routing-round-robin-s42/long | 715 | 715 | 0 | 0 | 0.224s | 0.599s | 1.969s | 2.460s | 8.59s | 1449 |
| routing-least-load-s42/all | 2455 | 2455 | 0 | 0 | 0.055s | 0.236s | 0.406s | 0.629s | 6.88s | 1916 |
| routing-least-load-s42/short | 1740 | 1740 | 0 | 0 | 0.050s | 0.184s | 0.389s | 0.629s | 1.33s | 462 |
| routing-least-load-s42/long | 715 | 715 | 0 | 0 | 0.224s | 0.292s | 0.419s | 0.580s | 6.98s | 1469 |

### Routing policy at 20 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 7)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-round-robin-s7/all | 2421 | 2421 | 0 | 0 | 0.208s | 1.094s | 2.265s | 3.210s | 8.77s | 1970 |
| routing-round-robin-s7/short | 1669 | 1669 | 0 | 0 | 0.057s | 1.087s | 2.263s | 2.780s | 3.11s | 443 |
| routing-round-robin-s7/long | 752 | 752 | 0 | 0 | 0.235s | 1.106s | 2.335s | 3.210s | 9.08s | 1543 |
| routing-least-load-s7/all | 2421 | 2421 | 0 | 0 | 0.057s | 0.239s | 0.522s | 1.086s | 7.03s | 1972 |
| routing-least-load-s7/short | 1669 | 1669 | 0 | 0 | 0.049s | 0.195s | 0.543s | 1.086s | 1.46s | 443 |
| routing-least-load-s7/long | 752 | 752 | 0 | 0 | 0.225s | 0.319s | 0.522s | 0.765s | 7.12s | 1545 |

### Routing policy at 20 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 1234)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-round-robin-s1234/all | 2476 | 2476 | 0 | 0 | 0.237s | 2.360s | 3.482s | 4.285s | 10.04s | 1991 |
| routing-round-robin-s1234/short | 1718 | 1718 | 0 | 0 | 0.144s | 2.308s | 3.464s | 4.285s | 4.40s | 447 |
| routing-round-robin-s1234/long | 758 | 758 | 0 | 0 | 0.319s | 2.445s | 3.512s | 4.066s | 10.88s | 1555 |
| routing-least-load-s1234/all | 2476 | 2476 | 0 | 0 | 0.060s | 0.353s | 1.045s | 1.637s | 7.44s | 2004 |
| routing-least-load-s1234/short | 1718 | 1718 | 0 | 0 | 0.051s | 0.264s | 1.018s | 1.556s | 1.86s | 456 |
| routing-least-load-s1234/long | 758 | 758 | 0 | 0 | 0.226s | 0.403s | 1.126s | 1.637s | 7.88s | 1565 |

### Routing policy at 24 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 42)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-round-robin-s42/all | 2936 | 2936 | 0 | 0 | 2.514s | 5.515s | 10.560s | 10.918s | 16.12s | 2147 |
| routing-round-robin-s42/short | 2073 | 2073 | 0 | 0 | 2.502s | 5.438s | 10.577s | 10.918s | 11.39s | 507 |
| routing-round-robin-s42/long | 863 | 863 | 0 | 0 | 2.579s | 5.694s | 10.560s | 10.888s | 17.28s | 1651 |
| routing-least-load-s42/all | 2936 | 2936 | 0 | 0 | 1.738s | 5.024s | 7.402s | 8.323s | 13.54s | 2183 |
| routing-least-load-s42/short | 2073 | 2073 | 0 | 0 | 1.711s | 4.886s | 7.392s | 8.323s | 8.27s | 519 |
| routing-least-load-s42/long | 863 | 863 | 0 | 0 | 1.812s | 5.271s | 7.516s | 8.256s | 14.29s | 1679 |

### Routing policy at 24 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 7)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-round-robin-s7/all | 2886 | 2886 | 0 | 0 | 5.907s | 10.994s | 13.778s | 14.431s | 19.29s | 2147 |
| routing-round-robin-s7/short | 2003 | 2003 | 0 | 0 | 5.961s | 11.139s | 13.853s | 14.431s | 14.57s | 485 |
| routing-round-robin-s7/long | 883 | 883 | 0 | 0 | 5.639s | 10.681s | 13.489s | 14.237s | 20.10s | 1673 |
| routing-least-load-s7/all | 2886 | 2886 | 0 | 0 | 5.452s | 10.225s | 11.881s | 12.438s | 18.21s | 2162 |
| routing-least-load-s7/short | 2003 | 2003 | 0 | 0 | 5.502s | 10.275s | 11.881s | 12.438s | 12.77s | 491 |
| routing-least-load-s7/long | 883 | 883 | 0 | 0 | 5.274s | 10.079s | 11.881s | 12.412s | 18.79s | 1685 |

### Routing policy at 24 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 1234)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-round-robin-s1234/all | 2912 | 2912 | 0 | 0 | 8.682s | 11.531s | 17.224s | 18.211s | 23.64s | 2072 |
| routing-round-robin-s1234/short | 2017 | 2017 | 0 | 0 | 8.719s | 11.477s | 17.238s | 18.211s | 18.09s | 466 |
| routing-round-robin-s1234/long | 895 | 895 | 0 | 0 | 8.606s | 11.934s | 17.082s | 18.063s | 24.23s | 1619 |
| routing-least-load-s1234/all | 2912 | 2912 | 0 | 0 | 8.028s | 11.103s | 12.132s | 12.932s | 19.04s | 2163 |
| routing-least-load-s1234/short | 2017 | 2017 | 0 | 0 | 8.004s | 11.065s | 12.121s | 12.932s | 12.98s | 490 |
| routing-least-load-s1234/long | 895 | 895 | 0 | 0 | 8.114s | 11.169s | 12.220s | 12.903s | 19.49s | 1690 |

### 3x spike (14 -> 42 -> 14 QPS, least-load), admission off vs on
admission: max_inflight_per_backend=12 max_queue=32 max_queue_wait=1s

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| spike-admission-false/all | 4271 | 4271 | 0 | 0 | 23.646s | 46.449s | 53.631s | 56.637s | 58.30s | 1951 |
| spike-admission-false/base | 824 | 824 | 0 | 0 | 0.051s | 0.230s | 0.394s | 0.458s | 7.22s | 1238 |
| spike-admission-false/spike | 2563 | 2563 | 0 | 0 | 23.139s | 45.199s | 52.433s | 56.637s | 58.30s | 2040 |
| spike-admission-false/recover | 884 | 884 | 0 | 0 | 41.579s | 50.122s | 55.515s | 56.477s | 60.88s | 903 |
| spike-admission-false/short | 2992 | 2992 | 0 | 0 | 23.139s | 46.048s | 53.532s | 56.637s | 54.33s | 450 |
| spike-admission-false/long | 1279 | 1279 | 0 | 0 | 25.406s | 47.030s | 53.969s | 56.523s | 61.18s | 1510 |
| spike-admission-true/all | 4271 | 2890 | 1381 | 0 | 0.228s | 1.150s | 1.344s | 1.578s | 7.82s | 1551 |
| spike-admission-true/base | 824 | 824 | 0 | 0 | 0.053s | 0.233s | 0.396s | 0.450s | 6.78s | 1251 |
| spike-admission-true/spike | 2563 | 1182 | 1381 | 0 | 1.026s | 1.209s | 1.385s | 1.578s | 7.90s | 1717 |
| spike-admission-true/recover | 884 | 884 | 0 | 0 | 0.057s | 0.320s | 0.848s | 1.162s | 6.86s | 1356 |
| spike-admission-true/short | 2992 | 2025 | 967 | 0 | 0.150s | 1.035s | 1.215s | 1.382s | 2.23s | 359 |
| spike-admission-true/long | 1279 | 865 | 414 | 0 | 0.269s | 1.211s | 1.398s | 1.578s | 7.91s | 1200 |

### Canary rollout (3 stable + 1 canary replica, steps 10/25%, 15s windows, SLO p99 TTFT <= 1s)

min_requests per verdict: 50, SLO error rate <= 2%

| canary | final state | analysis windows | reason | rollout start -> decision | client requests | client errors |
|---|---|---|---|---:|---:|---:|
| healthy | promoted | 10%:hold -> 10%:hold -> 10%:advance -> 25%:hold -> 25%:promote |  | 74.0s | 2133 | 0 |
| eager | promoted | 10%:hold -> 10%:hold -> 10%:advance -> 25%:promote |  | 59.0s | 2133 | 0 |
| seqs2 | rolled_back | 10%:hold -> 10%:hold -> 10%:hold -> 10%:rollback | p99 TTFT above SLO | 59.0s | 2133 | 0 |

### Routing policy at 20 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 42)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-20qps-round-robin-s42/all | 2455 | 2455 | 0 | 0 | 0.057s | 0.454s | 1.966s | 2.391s | 7.79s | 1891 |
| routing-20qps-round-robin-s42/short | 1740 | 1740 | 0 | 0 | 0.049s | 0.388s | 1.960s | 2.386s | 2.85s | 457 |
| routing-20qps-round-robin-s42/long | 715 | 715 | 0 | 0 | 0.222s | 0.511s | 1.966s | 2.391s | 8.13s | 1450 |
| routing-20qps-least-load-s42/all | 2455 | 2455 | 0 | 0 | 0.054s | 0.231s | 0.389s | 0.605s | 6.94s | 1911 |
| routing-20qps-least-load-s42/short | 1740 | 1740 | 0 | 0 | 0.048s | 0.178s | 0.365s | 0.503s | 1.28s | 461 |
| routing-20qps-least-load-s42/long | 715 | 715 | 0 | 0 | 0.222s | 0.255s | 0.489s | 0.605s | 7.20s | 1466 |

### Routing policy at 20 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 7)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-20qps-round-robin-s7/all | 2421 | 2421 | 0 | 0 | 0.189s | 1.051s | 2.222s | 2.989s | 8.69s | 1972 |
| routing-20qps-round-robin-s7/short | 1669 | 1669 | 0 | 0 | 0.057s | 1.028s | 2.202s | 2.596s | 3.00s | 443 |
| routing-20qps-round-robin-s7/long | 752 | 752 | 0 | 0 | 0.231s | 1.114s | 2.273s | 2.989s | 9.08s | 1545 |
| routing-20qps-least-load-s7/all | 2421 | 2421 | 0 | 0 | 0.058s | 0.237s | 0.469s | 0.778s | 7.03s | 1974 |
| routing-20qps-least-load-s7/short | 1669 | 1669 | 0 | 0 | 0.051s | 0.199s | 0.421s | 0.778s | 1.37s | 443 |
| routing-20qps-least-load-s7/long | 752 | 752 | 0 | 0 | 0.225s | 0.333s | 0.537s | 0.777s | 7.16s | 1547 |

### Routing policy at 20 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 1234)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-20qps-round-robin-s1234/all | 2476 | 2476 | 0 | 0 | 0.244s | 2.275s | 3.301s | 3.827s | 9.84s | 1995 |
| routing-20qps-round-robin-s1234/short | 1718 | 1718 | 0 | 0 | 0.159s | 2.236s | 3.302s | 3.730s | 4.18s | 448 |
| routing-20qps-round-robin-s1234/long | 758 | 758 | 0 | 0 | 0.340s | 2.317s | 3.252s | 3.827s | 10.39s | 1558 |
| routing-20qps-least-load-s1234/all | 2476 | 2476 | 0 | 0 | 0.059s | 0.332s | 0.926s | 1.518s | 7.12s | 2005 |
| routing-20qps-least-load-s1234/short | 1718 | 1718 | 0 | 0 | 0.050s | 0.252s | 0.864s | 1.518s | 1.68s | 456 |
| routing-20qps-least-load-s1234/long | 758 | 758 | 0 | 0 | 0.226s | 0.387s | 0.940s | 1.274s | 7.34s | 1566 |

### Routing policy at 24 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 42)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-24qps-round-robin-s42/all | 2936 | 2936 | 0 | 0 | 2.416s | 5.781s | 10.532s | 10.886s | 15.82s | 2147 |
| routing-24qps-round-robin-s42/short | 2073 | 2073 | 0 | 0 | 2.414s | 5.669s | 10.539s | 10.837s | 11.40s | 507 |
| routing-24qps-round-robin-s42/long | 863 | 863 | 0 | 0 | 2.439s | 5.921s | 10.532s | 10.886s | 17.55s | 1651 |
| routing-24qps-least-load-s42/all | 2936 | 2936 | 0 | 0 | 1.593s | 5.193s | 7.934s | 8.767s | 12.97s | 2195 |
| routing-24qps-least-load-s42/short | 2073 | 2073 | 0 | 0 | 1.578s | 5.165s | 7.970s | 8.767s | 8.92s | 523 |
| routing-24qps-least-load-s42/long | 863 | 863 | 0 | 0 | 1.656s | 5.239s | 7.026s | 8.701s | 14.09s | 1688 |

### Routing policy at 24 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 7)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-24qps-round-robin-s7/all | 2886 | 2886 | 0 | 0 | 5.912s | 10.845s | 14.505s | 15.061s | 20.08s | 2134 |
| routing-24qps-round-robin-s7/short | 2003 | 2003 | 0 | 0 | 5.929s | 10.969s | 14.525s | 15.061s | 15.28s | 483 |
| routing-24qps-round-robin-s7/long | 883 | 883 | 0 | 0 | 5.788s | 10.490s | 14.274s | 14.909s | 20.93s | 1663 |
| routing-24qps-least-load-s7/all | 2886 | 2886 | 0 | 0 | 5.377s | 10.358s | 12.041s | 12.908s | 18.00s | 2162 |
| routing-24qps-least-load-s7/short | 2003 | 2003 | 0 | 0 | 5.394s | 10.385s | 12.041s | 12.784s | 12.87s | 491 |
| routing-24qps-least-load-s7/long | 883 | 883 | 0 | 0 | 5.326s | 10.188s | 11.912s | 12.908s | 18.70s | 1685 |

### Routing policy at 24 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 1234)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-24qps-round-robin-s1234/all | 2912 | 2912 | 0 | 0 | 8.764s | 12.281s | 15.305s | 16.206s | 21.66s | 2101 |
| routing-24qps-round-robin-s1234/short | 2017 | 2017 | 0 | 0 | 8.779s | 12.237s | 15.314s | 16.206s | 16.11s | 473 |
| routing-24qps-round-robin-s1234/long | 895 | 895 | 0 | 0 | 8.717s | 12.464s | 15.233s | 16.114s | 22.37s | 1642 |
| routing-24qps-least-load-s1234/all | 2912 | 2912 | 0 | 0 | 8.417s | 11.354s | 12.827s | 13.653s | 19.10s | 2153 |
| routing-24qps-least-load-s1234/short | 2017 | 2017 | 0 | 0 | 8.420s | 11.369s | 12.868s | 13.653s | 13.75s | 485 |
| routing-24qps-least-load-s1234/long | 895 | 895 | 0 | 0 | 8.410s | 11.320s | 12.469s | 13.396s | 19.81s | 1683 |

### Canary rollout with TPOT SLO (3 stable + 1 canary, steps 10/25%, 15s windows, SLO p99 TTFT <= 1s, p99 TPOT <= 59.84ms, errors <= 2%)

| canary | final state | analysis windows | reason | rollout start -> decision | client requests | client errors |
|---|---|---|---|---:|---:|---:|
| tpot-eager | promoted | 10%:hold -> 10%:hold -> 10%:advance -> 25%:hold -> 25%:promote |  | 74.0s | 2133 | 0 |
| tpot-healthy | promoted | 10%:hold -> 10%:hold -> 10%:advance -> 25%:promote |  | 59.0s | 2133 | 0 |

