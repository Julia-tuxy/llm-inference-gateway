### Routing policy at 30 QPS (4 replicas x 16 slots, 0.3 long requests, admission off)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| round-robin/all | 1821 | 1821 | 0 | 0 | 1.531s | 3.747s | 4.310s | 4.734s | 7.12s | 2680 |
| round-robin/short | 1286 | 1286 | 0 | 0 | 1.427s | 3.674s | 4.166s | 4.711s | 4.53s | 640 |
| round-robin/long | 535 | 535 | 0 | 0 | 1.782s | 3.885s | 4.460s | 4.734s | 7.41s | 2061 |
| least-load/all | 1821 | 1821 | 0 | 0 | 0.737s | 1.501s | 2.048s | 2.895s | 4.77s | 2786 |
| least-load/short | 1286 | 1286 | 0 | 0 | 0.631s | 1.391s | 1.878s | 2.702s | 2.23s | 665 |
| least-load/long | 535 | 535 | 0 | 0 | 0.972s | 1.687s | 2.236s | 2.895s | 4.96s | 2142 |

