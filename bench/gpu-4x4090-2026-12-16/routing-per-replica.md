| run | replica | requests served | share | gateway in-flight mean / p99 | vLLM waiting mean / max | samples with vLLM queue > 0 |
|---|---|---:|---:|---:|---:|---:|
| routing-20qps-least-load-s1234 | localhost:8001 | 618 | 24.9% | 12.6 / 20 | 0.24 / 7 | 10.5% |
| routing-20qps-least-load-s1234 | localhost:8002 | 645 | 26.0% | 12.6 / 21 | 0.23 / 6 | 8.4% |
| routing-20qps-least-load-s1234 | localhost:8003 | 586 | 23.6% | 12.7 / 21 | 0.24 / 6 | 10.5% |
| routing-20qps-least-load-s1234 | localhost:8004 | 635 | 25.6% | 12.6 / 21 | 0.26 / 6 | 9.7% |
| routing-20qps-least-load-s42 | localhost:8001 | 615 | 25.0% | 11.5 / 17 | 0.01 / 1 | 0.8% |
| routing-20qps-least-load-s42 | localhost:8002 | 627 | 25.5% | 11.6 / 17 | 0.03 / 1 | 2.5% |
| routing-20qps-least-load-s42 | localhost:8003 | 609 | 24.7% | 11.4 / 17 | 0.02 / 1 | 2.1% |
| routing-20qps-least-load-s42 | localhost:8004 | 612 | 24.8% | 11.6 / 17 | 0.03 / 3 | 2.1% |
| routing-20qps-least-load-s7 | localhost:8001 | 596 | 24.5% | 12.2 / 17 | 0.04 / 2 | 2.9% |
| routing-20qps-least-load-s7 | localhost:8002 | 646 | 26.6% | 12.2 / 18 | 0.05 / 3 | 3.8% |
| routing-20qps-least-load-s7 | localhost:8003 | 612 | 25.2% | 12.2 / 18 | 0.04 / 2 | 2.9% |
| routing-20qps-least-load-s7 | localhost:8004 | 575 | 23.7% | 12.3 / 17 | 0.06 / 2 | 4.6% |
| routing-20qps-round-robin-s1234 | localhost:8001 | 621 | 25.0% | 16.2 / 32 | 3.16 / 16 | 44.8% |
| routing-20qps-round-robin-s1234 | localhost:8002 | 621 | 25.0% | 16.4 / 31 | 2.71 / 16 | 43.9% |
| routing-20qps-round-robin-s1234 | localhost:8003 | 621 | 25.0% | 17.6 / 32 | 4.41 / 17 | 55.2% |
| routing-20qps-round-robin-s1234 | localhost:8004 | 621 | 25.0% | 15.4 / 31 | 2.66 / 17 | 39.7% |
| routing-20qps-round-robin-s42 | localhost:8001 | 616 | 25.0% | 11.6 / 26 | 0.74 / 10 | 11.6% |
| routing-20qps-round-robin-s42 | localhost:8002 | 616 | 25.0% | 11.2 / 21 | 0.25 / 6 | 9.9% |
| routing-20qps-round-robin-s42 | localhost:8003 | 616 | 25.0% | 12.4 / 27 | 0.68 / 12 | 12.8% |
| routing-20qps-round-robin-s42 | localhost:8004 | 615 | 25.0% | 13.2 / 26 | 0.77 / 12 | 23.1% |
| routing-20qps-round-robin-s7 | localhost:8001 | 608 | 25.0% | 15.2 / 27 | 1.87 / 12 | 40.6% |
| routing-20qps-round-robin-s7 | localhost:8002 | 607 | 25.0% | 13.3 / 24 | 0.77 / 8 | 25.5% |
| routing-20qps-round-robin-s7 | localhost:8003 | 607 | 25.0% | 13.9 / 27 | 1.19 / 12 | 23.0% |
| routing-20qps-round-robin-s7 | localhost:8004 | 607 | 25.0% | 13.7 / 24 | 0.67 / 8 | 22.6% |
| routing-24qps-least-load-s1234 | localhost:8001 | 761 | 26.1% | 53.9 / 76 | 38.59 / 61 | 90.8% |
| routing-24qps-least-load-s1234 | localhost:8002 | 714 | 24.5% | 53.3 / 77 | 38.35 / 62 | 90.0% |
| routing-24qps-least-load-s1234 | localhost:8003 | 722 | 24.7% | 54.5 / 77 | 39.17 / 61 | 92.0% |
| routing-24qps-least-load-s1234 | localhost:8004 | 723 | 24.8% | 53.4 / 76 | 38.43 / 63 | 89.7% |
| routing-24qps-least-load-s42 | localhost:8001 | 684 | 23.2% | 26.7 / 51 | 11.39 / 37 | 91.2% |
| routing-24qps-least-load-s42 | localhost:8002 | 735 | 25.0% | 26.6 / 52 | 11.31 / 36 | 88.0% |
| routing-24qps-least-load-s42 | localhost:8003 | 773 | 26.3% | 26.8 / 51 | 11.27 / 37 | 88.8% |
| routing-24qps-least-load-s42 | localhost:8004 | 752 | 25.5% | 26.4 / 51 | 11.11 / 36 | 87.6% |
| routing-24qps-least-load-s7 | localhost:8001 | 717 | 24.8% | 44.9 / 79 | 29.62 / 64 | 89.5% |
| routing-24qps-least-load-s7 | localhost:8002 | 735 | 25.4% | 45.2 / 78 | 29.95 / 63 | 90.3% |
| routing-24qps-least-load-s7 | localhost:8003 | 697 | 24.1% | 44.3 / 79 | 29.19 / 64 | 88.7% |
| routing-24qps-least-load-s7 | localhost:8004 | 745 | 25.7% | 45.0 / 78 | 29.61 / 64 | 89.9% |
| routing-24qps-round-robin-s1234 | localhost:8001 | 730 | 25.0% | 55.9 / 90 | 40.67 / 74 | 90.7% |
| routing-24qps-round-robin-s1234 | localhost:8002 | 730 | 25.0% | 56.7 / 96 | 41.35 / 84 | 91.4% |
| routing-24qps-round-robin-s1234 | localhost:8003 | 730 | 25.0% | 59.0 / 98 | 44.50 / 83 | 87.3% |
| routing-24qps-round-robin-s1234 | localhost:8004 | 730 | 25.0% | 47.8 / 81 | 33.61 / 66 | 82.1% |
| routing-24qps-round-robin-s42 | localhost:8001 | 736 | 25.0% | 26.9 / 57 | 12.33 / 42 | 66.8% |
| routing-24qps-round-robin-s42 | localhost:8002 | 736 | 25.0% | 26.3 / 50 | 11.87 / 35 | 69.5% |
| routing-24qps-round-robin-s42 | localhost:8003 | 736 | 25.0% | 33.8 / 76 | 18.60 / 62 | 85.5% |
| routing-24qps-round-robin-s42 | localhost:8004 | 736 | 25.0% | 30.0 / 46 | 15.51 / 32 | 86.3% |
| routing-24qps-round-robin-s7 | localhost:8001 | 724 | 25.0% | 55.6 / 107 | 40.56 / 91 | 87.0% |
| routing-24qps-round-robin-s7 | localhost:8002 | 724 | 25.0% | 35.8 / 72 | 21.29 / 57 | 85.1% |
| routing-24qps-round-robin-s7 | localhost:8003 | 723 | 25.0% | 47.6 / 77 | 32.42 / 65 | 91.2% |
| routing-24qps-round-robin-s7 | localhost:8004 | 723 | 25.0% | 45.4 / 84 | 30.30 / 72 | 89.7% |

| run | samples | in-flight spread (max-min across replicas) mean / p99 | replica-samples with vLLM queue > 0 | max vLLM queue |
|---|---:|---:|---:|---:|
| routing-20qps-least-load-s1234 | 238 | 1.5 / 4 | 9.8% | 7 |
| routing-20qps-least-load-s42 | 239 | 1.6 / 5 | 1.9% | 3 |
| routing-20qps-least-load-s7 | 239 | 1.4 / 4 | 3.6% | 3 |
| routing-20qps-round-robin-s1234 | 239 | 11.8 / 23 | 45.9% | 17 |
| routing-20qps-round-robin-s42 | 242 | 8.0 / 18 | 14.4% | 12 |
| routing-20qps-round-robin-s7 | 239 | 8.0 / 17 | 27.9% | 12 |
| routing-24qps-least-load-s1234 | 261 | 2.9 / 17 | 90.6% | 63 |
| routing-24qps-least-load-s42 | 251 | 2.1 / 8 | 88.9% | 37 |
| routing-24qps-least-load-s7 | 257 | 2.5 / 18 | 89.6% | 64 |
| routing-24qps-round-robin-s1234 | 268 | 23.7 / 47 | 87.9% | 84 |
| routing-24qps-round-robin-s42 | 256 | 24.3 / 56 | 77.1% | 62 |
| routing-24qps-round-robin-s7 | 261 | 23.6 / 45 | 88.2% | 91 |
