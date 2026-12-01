### Routing policy at 24 QPS (4 replicas x 16 slots, 0.3 long requests, admission off)

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| round-robin/all | 1444 | 1444 | 0 | 0 | 0.233s | 0.782s | 1.426s | 1.881s | 4.20s | 2236 |
| round-robin/short | 1022 | 1022 | 0 | 0 | 0.062s | 0.635s | 1.246s | 1.671s | 1.60s | 542 |
| round-robin/long | 422 | 422 | 0 | 0 | 0.375s | 0.973s | 1.663s | 1.881s | 4.48s | 1716 |
| least-load/all | 1444 | 1444 | 0 | 0 | 0.218s | 0.579s | 1.066s | 1.767s | 3.86s | 2238 |
| least-load/short | 1022 | 1022 | 0 | 0 | 0.018s | 0.416s | 0.835s | 1.617s | 1.18s | 542 |
| least-load/long | 422 | 422 | 0 | 0 | 0.315s | 0.790s | 1.429s | 1.767s | 4.22s | 1718 |

