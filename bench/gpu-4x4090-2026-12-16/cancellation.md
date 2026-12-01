### Cancellation propagation (4x Qwen2.5-7B, 16 streams x max_tokens=3000, cut at 3s, sampled 1s after the cut, tokens over 5s)

| case | streams | vLLM running before cut | vLLM running after cut | clients still open | vLLM gen tok/s after cut | gw cancels (client_disconnect) | gw cancels (deadline) |
|---|---:|---:|---:|---:|---:|---:|---:|
| control | 16 | 16 | 16 | 16 | 971 | 0 | 0 |
| client-disconnect | 16 | 16 | 0 | 0 | 0 | 16 | 0 |
| deadline | 16 | 16 | 0 | 0 | 0 | 0 | 16 |

