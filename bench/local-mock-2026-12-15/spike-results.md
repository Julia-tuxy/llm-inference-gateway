### 3x spike (15 -> 45 -> 15 QPS, least-load), admission off vs on
admission: max_inflight_per_backend=8 max_queue=32 max_queue_wait=500ms

| run | sent | ok | 429 | err | TTFT p50 | TTFT p90 | TTFT p99 | TTFT max | E2E p99 | out tok/s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| admission-false/all | 2291 | 2291 | 0 | 0 | 5.871s | 13.235s | 16.355s | 16.940s | 18.44s | 2405 |
| admission-false/base | 429 | 429 | 0 | 0 | 0.039s | 0.332s | 0.699s | 1.071s | 3.33s | 1390 |
| admission-false/spike | 1392 | 1392 | 0 | 0 | 7.688s | 13.626s | 16.393s | 16.940s | 18.45s | 2724 |
| admission-false/recover | 470 | 470 | 0 | 0 | 6.824s | 13.979s | 16.437s | 16.935s | 19.01s | 1335 |
| admission-false/short | 1620 | 1620 | 0 | 0 | 5.973s | 13.114s | 16.198s | 16.608s | 16.54s | 570 |
| admission-false/long | 671 | 671 | 0 | 0 | 5.590s | 13.559s | 16.636s | 16.940s | 19.47s | 1847 |
| admission-true/all | 2291 | 1695 | 596 | 0 | 0.374s | 0.782s | 1.089s | 1.812s | 3.79s | 1798 |
| admission-true/base | 429 | 429 | 0 | 0 | 0.020s | 0.439s | 0.712s | 0.779s | 3.23s | 1400 |
| admission-true/spike | 1392 | 796 | 596 | 0 | 0.570s | 0.959s | 1.293s | 1.812s | 4.00s | 2332 |
| admission-true/recover | 470 | 470 | 0 | 0 | 0.014s | 0.350s | 0.611s | 1.034s | 3.15s | 1347 |
| admission-true/short | 1620 | 1193 | 427 | 0 | 0.282s | 0.706s | 1.013s | 1.423s | 1.34s | 423 |
| admission-true/long | 671 | 502 | 169 | 0 | 0.537s | 0.979s | 1.303s | 1.812s | 4.03s | 1386 |

