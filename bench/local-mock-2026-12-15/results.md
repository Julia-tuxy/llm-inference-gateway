### Cold replica joins mid-run (15 QPS, least-load; 4th replica: 3 cold requests x 3s penalty)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| warmup-gating-false/all | 892 | 892 | 0 | 0 | 0.084s | 0.417s | 3.303s | 9.168s | 5.93s | 1416 |
| warmup-gating-false/short | 622 | 622 | 0 | 0 | 0.011s | 0.286s | 0.669s | 9.168s | 0.99s | 329 |
| warmup-gating-false/long | 270 | 270 | 0 | 0 | 0.302s | 0.559s | 3.303s | 6.290s | 6.04s | 1100 |
| warmup-gating-true/all | 892 | 892 | 0 | 0 | 0.103s | 0.446s | 0.770s | 1.304s | 3.31s | 1419 |
| warmup-gating-true/short | 622 | 622 | 0 | 0 | 0.011s | 0.286s | 0.562s | 0.916s | 0.89s | 330 |
| warmup-gating-true/long | 270 | 270 | 0 | 0 | 0.302s | 0.583s | 0.900s | 1.304s | 3.55s | 1101 |

