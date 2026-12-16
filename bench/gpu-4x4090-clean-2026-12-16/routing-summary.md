| QPS | seed | policy | sent | achieved req/s | ok | 429 | errors | success rate | TTFT p50 | TTFT p99 | out tok/s | prefix-cache hit rate | trace identical to pair |
|---:|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|
| 20 | 42 | round-robin | 2455 | 20.46 | 2455 | 0 | 0 | 100.0% | 0.180 s | 2.147 s | 1891 | 0 queries (caching off), 0 hits | yes |
| 20 | 42 | least-load | 2455 | 20.46 | 2455 | 0 | 0 | 100.0% | 0.076 s | 0.731 s | 1912 | 0 queries (caching off), 0 hits | yes |
| 20 | 7 | round-robin | 2421 | 20.18 | 2421 | 0 | 0 | 100.0% | 0.221 s | 3.124 s | 1965 | 0 queries (caching off), 0 hits | yes |
| 20 | 7 | least-load | 2421 | 20.18 | 2421 | 0 | 0 | 100.0% | 0.196 s | 1.021 s | 1972 | 0 queries (caching off), 0 hits | yes |
| 20 | 1234 | round-robin | 2476 | 20.63 | 2476 | 0 | 0 | 100.0% | 0.493 s | 4.359 s | 1987 | 0 queries (caching off), 0 hits | yes |
| 20 | 1234 | least-load | 2476 | 20.63 | 2476 | 0 | 0 | 100.0% | 0.227 s | 1.879 s | 2004 | 0 queries (caching off), 0 hits | yes |
| 24 | 42 | round-robin | 2936 | 24.47 | 2936 | 0 | 0 | 100.0% | 3.489 s | 10.971 s | 2140 | 0 queries (caching off), 0 hits | yes |
| 24 | 42 | least-load | 2936 | 24.47 | 2936 | 0 | 0 | 100.0% | 2.306 s | 9.139 s | 2165 | 0 queries (caching off), 0 hits | yes |
| 24 | 7 | round-robin | 2886 | 24.05 | 2886 | 0 | 0 | 100.0% | 6.073 s | 15.066 s | 2137 | 0 queries (caching off), 0 hits | yes |
| 24 | 7 | least-load | 2886 | 24.05 | 2886 | 0 | 0 | 100.0% | 5.548 s | 12.240 s | 2118 | 0 queries (caching off), 0 hits | yes |
| 24 | 1234 | round-robin | 2912 | 24.27 | 2912 | 0 | 0 | 100.0% | 8.639 s | 15.568 s | 2099 | 0 queries (caching off), 0 hits | yes |
| 24 | 1234 | least-load | 2912 | 24.27 | 2912 | 0 | 0 | 100.0% | 8.542 s | 13.898 s | 2158 | 0 queries (caching off), 0 hits | yes |

| QPS | seed | RR p99 | LL p99 | paired p99 reduction |
|---:|---:|---:|---:|---:|
| 20 | 42 | 2.147 s | 0.731 s | -66.0% |
| 20 | 7 | 3.124 s | 1.021 s | -67.3% |
| 20 | 1234 | 4.359 s | 1.879 s | -56.9% |
| 20 | **median** | | | **-66.0%** |
| 24 | 42 | 10.971 s | 9.139 s | -16.7% |
| 24 | 7 | 15.066 s | 12.240 s | -18.8% |
| 24 | 1234 | 15.568 s | 13.898 s | -10.7% |
| 24 | **median** | | | **-16.7%** |
