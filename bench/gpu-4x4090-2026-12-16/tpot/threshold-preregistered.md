# TPOT SLO threshold (fixed before any enforce-eager data was collected)

Written: 2026-12-16T21:55:51Z
Rule (decided before the A/A round): threshold = 1.10 x the maximum 50-request-window
p99 TPOT over all healthy A/A runs (GPU 0 and GPU 3; 1.4, 3.5 and 5 QPS; seeds 42, 7, 1234).
Healthy windows: 60, median 22.45 ms, max 47.22 ms.
Threshold: 1.10 x 47.22 ms = 51.94 ms -> canary.slo.tpot_p99: 52ms

## Superseded (prefix-cache confound)

The A/A and A/B rounds above ("aa", "ab") were contaminated by vLLM prefix-cache hits
(prompts repeated across runs; GPU 0 hit rate 83.5% in "ab"). They are kept but not used.
The same pre-registered rule was re-applied to the healthy GPUs (0, 1, 2) of the clean
round "ab2" (per-run random prompt nonce, prefix-cache hit rate ~2%):

Written: 2026-12-16T22:18:39Z
Healthy windows: 90, median 37.36 ms, max 54.40 ms.
Threshold: 1.10 x 54.40 ms = 59.84 ms -> canary.slo.tpot_p99: 59.84ms
(In "ab2" the subject GPU 3 ran concurrently; the threshold uses healthy GPUs only.)
