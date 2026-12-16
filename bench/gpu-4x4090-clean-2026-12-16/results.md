### Routing policy at 20 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 42)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-20qps-round-robin-s42/all | 2455 | 2455 | 0 | 0 | 0.180s | 0.944s | 2.147s | 2.674s | 8.40s | 1891 |
| routing-20qps-round-robin-s42/short | 1740 | 1740 | 0 | 0 | 0.056s | 0.903s | 2.124s | 2.529s | 2.93s | 456 |
| routing-20qps-round-robin-s42/long | 715 | 715 | 0 | 0 | 0.229s | 0.997s | 2.186s | 2.674s | 9.06s | 1450 |
| routing-20qps-least-load-s42/all | 2455 | 2455 | 0 | 0 | 0.076s | 0.351s | 0.731s | 1.247s | 7.47s | 1912 |
| routing-20qps-least-load-s42/short | 1740 | 1740 | 0 | 0 | 0.052s | 0.260s | 0.697s | 1.247s | 1.57s | 461 |
| routing-20qps-least-load-s42/long | 715 | 715 | 0 | 0 | 0.230s | 0.413s | 0.784s | 1.001s | 7.61s | 1466 |

### Routing policy at 20 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 7)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-20qps-round-robin-s7/all | 2421 | 2421 | 0 | 0 | 0.221s | 1.555s | 3.124s | 3.812s | 9.44s | 1965 |
| routing-20qps-round-robin-s7/short | 1669 | 1669 | 0 | 0 | 0.071s | 1.502s | 3.124s | 3.812s | 3.90s | 441 |
| routing-20qps-round-robin-s7/long | 752 | 752 | 0 | 0 | 0.239s | 1.630s | 3.253s | 3.798s | 10.18s | 1539 |
| routing-20qps-least-load-s7/all | 2421 | 2421 | 0 | 0 | 0.196s | 0.521s | 1.021s | 2.358s | 7.81s | 1972 |
| routing-20qps-least-load-s7/short | 1669 | 1669 | 0 | 0 | 0.056s | 0.454s | 1.021s | 2.358s | 1.89s | 442 |
| routing-20qps-least-load-s7/long | 752 | 752 | 0 | 0 | 0.234s | 0.592s | 1.036s | 2.145s | 7.98s | 1545 |

### Routing policy at 20 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 1234)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-20qps-round-robin-s1234/all | 2476 | 2476 | 0 | 0 | 0.493s | 2.964s | 4.359s | 5.008s | 10.85s | 1987 |
| routing-20qps-round-robin-s1234/short | 1718 | 1718 | 0 | 0 | 0.449s | 2.911s | 4.383s | 5.008s | 5.20s | 447 |
| routing-20qps-round-robin-s1234/long | 758 | 758 | 0 | 0 | 0.574s | 3.025s | 4.318s | 4.863s | 11.59s | 1552 |
| routing-20qps-least-load-s1234/all | 2476 | 2476 | 0 | 0 | 0.227s | 1.086s | 1.879s | 2.465s | 8.71s | 2004 |
| routing-20qps-least-load-s1234/short | 1718 | 1718 | 0 | 0 | 0.106s | 1.043s | 1.841s | 2.433s | 2.56s | 456 |
| routing-20qps-least-load-s1234/long | 758 | 758 | 0 | 0 | 0.299s | 1.136s | 1.893s | 2.465s | 9.16s | 1565 |

### Routing policy at 24 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 42)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-24qps-round-robin-s42/all | 2936 | 2936 | 0 | 0 | 3.489s | 7.704s | 10.971s | 11.398s | 16.45s | 2140 |
| routing-24qps-round-robin-s42/short | 2073 | 2073 | 0 | 0 | 3.523s | 7.676s | 10.969s | 11.335s | 11.82s | 506 |
| routing-24qps-round-robin-s42/long | 863 | 863 | 0 | 0 | 3.424s | 7.805s | 10.982s | 11.398s | 17.90s | 1646 |
| routing-24qps-least-load-s42/all | 2936 | 2936 | 0 | 0 | 2.306s | 6.189s | 9.139s | 10.032s | 14.69s | 2165 |
| routing-24qps-least-load-s42/short | 2073 | 2073 | 0 | 0 | 2.285s | 6.062s | 9.104s | 10.032s | 9.77s | 515 |
| routing-24qps-least-load-s42/long | 863 | 863 | 0 | 0 | 2.345s | 6.467s | 9.485s | 9.937s | 16.25s | 1665 |

### Routing policy at 24 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 7)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-24qps-round-robin-s7/all | 2886 | 2886 | 0 | 0 | 6.073s | 11.284s | 15.066s | 15.679s | 20.30s | 2137 |
| routing-24qps-round-robin-s7/short | 2003 | 2003 | 0 | 0 | 6.113s | 11.392s | 15.119s | 15.679s | 15.81s | 483 |
| routing-24qps-round-robin-s7/long | 883 | 883 | 0 | 0 | 5.967s | 11.068s | 14.775s | 15.468s | 21.40s | 1666 |
| routing-24qps-least-load-s7/all | 2886 | 2886 | 0 | 0 | 5.548s | 10.807s | 12.240s | 13.568s | 18.61s | 2118 |
| routing-24qps-least-load-s7/short | 2003 | 2003 | 0 | 0 | 5.550s | 10.815s | 12.220s | 13.568s | 13.04s | 479 |
| routing-24qps-least-load-s7/long | 883 | 883 | 0 | 0 | 5.512s | 10.749s | 12.259s | 13.333s | 19.20s | 1651 |

### Routing policy at 24 QPS (4x Qwen2.5-7B on RTX 4090, 0.3 long, admission off, seed 1234)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| routing-24qps-round-robin-s1234/all | 2912 | 2912 | 0 | 0 | 8.639s | 11.877s | 15.568s | 16.282s | 21.75s | 2099 |
| routing-24qps-round-robin-s1234/short | 2017 | 2017 | 0 | 0 | 8.683s | 11.724s | 15.603s | 16.282s | 16.37s | 472 |
| routing-24qps-round-robin-s1234/long | 895 | 895 | 0 | 0 | 8.544s | 12.060s | 15.458s | 16.229s | 22.57s | 1641 |
| routing-24qps-least-load-s1234/all | 2912 | 2912 | 0 | 0 | 8.542s | 11.722s | 13.898s | 14.406s | 19.70s | 2158 |
| routing-24qps-least-load-s1234/short | 2017 | 2017 | 0 | 0 | 8.573s | 11.687s | 13.928s | 14.406s | 14.73s | 484 |
| routing-24qps-least-load-s1234/long | 895 | 895 | 0 | 0 | 8.524s | 11.779s | 13.749s | 14.296s | 20.63s | 1687 |

