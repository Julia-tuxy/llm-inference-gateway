### Canary rollout with automated rollback at 24 QPS (1 canary of 4 replicas, steps 10/25%, 6s windows, SLO: p99 TTFT <= 1.5s, errors <= 2%)

| canary | final state | analysis windows | reason | client requests | client errors |
|---|---|---|---|---:|---:|
| healthy | promoted | 10%:hold -> 10%:hold -> 10%:advance -> 25%:promote |  | 1073 | 0 |
| erroring | rolled_back | 10%:hold -> 10%:rollback | error rate above SLO | 1073 | 1 |
| slow | rolled_back | 10%:hold -> 10%:hold -> 10%:hold -> 10%:rollback | p99 TTFT above SLO | 1073 | 0 |

