| run | replica | requests served | share | gateway in-flight mean / p99 | vLLM waiting mean / max | samples with vLLM queue > 0 |
|---|---|---:|---:|---:|---:|---:|
| routing-20qps-least-load-s1234 | localhost:8001 | 611 | 24.6% | 15.1 / 25 | 1.34 / 10 | 38.2% |
| routing-20qps-least-load-s1234 | localhost:8002 | 614 | 24.7% | 15.0 / 24 | 1.37 / 10 | 40.8% |
| routing-20qps-least-load-s1234 | localhost:8003 | 617 | 24.8% | 15.1 / 24 | 1.37 / 10 | 37.8% |
| routing-20qps-least-load-s1234 | localhost:8004 | 642 | 25.8% | 15.1 / 24 | 1.43 / 11 | 38.2% |
| routing-20qps-least-load-s42 | localhost:8001 | 646 | 26.2% | 12.8 / 19 | 0.18 / 5 | 10.0% |
| routing-20qps-least-load-s42 | localhost:8002 | 576 | 23.4% | 12.8 / 19 | 0.17 / 7 | 10.5% |
| routing-20qps-least-load-s42 | localhost:8003 | 657 | 26.7% | 12.6 / 19 | 0.17 / 5 | 9.6% |
| routing-20qps-least-load-s42 | localhost:8004 | 584 | 23.7% | 12.7 / 19 | 0.15 / 5 | 8.4% |
| routing-20qps-least-load-s7 | localhost:8001 | 600 | 24.7% | 13.8 / 20 | 0.41 / 6 | 21.4% |
| routing-20qps-least-load-s7 | localhost:8002 | 602 | 24.8% | 13.9 / 20 | 0.49 / 6 | 21.4% |
| routing-20qps-least-load-s7 | localhost:8003 | 646 | 26.6% | 13.8 / 20 | 0.42 / 5 | 22.3% |
| routing-20qps-least-load-s7 | localhost:8004 | 581 | 23.9% | 13.8 / 21 | 0.41 / 6 | 19.3% |
| routing-20qps-round-robin-s1234 | localhost:8001 | 621 | 25.0% | 19.5 / 37 | 5.93 / 22 | 57.9% |
| routing-20qps-round-robin-s1234 | localhost:8002 | 621 | 25.0% | 16.9 / 31 | 2.87 / 15 | 47.1% |
| routing-20qps-round-robin-s1234 | localhost:8003 | 621 | 25.0% | 19.6 / 39 | 6.25 / 24 | 60.0% |
| routing-20qps-round-robin-s1234 | localhost:8004 | 621 | 25.0% | 17.9 / 35 | 4.59 / 19 | 50.0% |
| routing-20qps-round-robin-s42 | localhost:8001 | 616 | 25.0% | 13.1 / 25 | 1.02 / 11 | 26.6% |
| routing-20qps-round-robin-s42 | localhost:8002 | 616 | 25.0% | 12.7 / 26 | 0.87 / 10 | 21.2% |
| routing-20qps-round-robin-s42 | localhost:8003 | 616 | 25.0% | 14.7 / 28 | 1.49 / 12 | 32.4% |
| routing-20qps-round-robin-s42 | localhost:8004 | 615 | 25.0% | 13.3 / 23 | 0.80 / 10 | 25.3% |
| routing-20qps-round-robin-s7 | localhost:8001 | 608 | 25.0% | 16.8 / 34 | 3.13 / 19 | 51.5% |
| routing-20qps-round-robin-s7 | localhost:8002 | 607 | 25.0% | 14.7 / 27 | 1.81 / 13 | 33.9% |
| routing-20qps-round-robin-s7 | localhost:8003 | 607 | 25.0% | 14.8 / 28 | 1.59 / 12 | 27.2% |
| routing-20qps-round-robin-s7 | localhost:8004 | 607 | 25.0% | 14.1 / 24 | 0.83 / 10 | 28.0% |
| routing-24qps-least-load-s1234 | localhost:8001 | 799 | 27.4% | 55.5 / 78 | 40.10 / 64 | 91.2% |
| routing-24qps-least-load-s1234 | localhost:8002 | 733 | 25.1% | 54.8 / 77 | 39.56 / 63 | 91.2% |
| routing-24qps-least-load-s1234 | localhost:8003 | 728 | 24.9% | 54.4 / 78 | 39.30 / 63 | 90.0% |
| routing-24qps-least-load-s1234 | localhost:8004 | 660 | 22.6% | 56.2 / 78 | 40.70 / 63 | 92.7% |
| routing-24qps-least-load-s42 | localhost:8001 | 783 | 26.6% | 30.6 / 57 | 15.15 / 44 | 90.2% |
| routing-24qps-least-load-s42 | localhost:8002 | 734 | 24.9% | 30.6 / 58 | 15.26 / 44 | 90.9% |
| routing-24qps-least-load-s42 | localhost:8003 | 657 | 22.3% | 29.6 / 58 | 14.67 / 43 | 87.8% |
| routing-24qps-least-load-s42 | localhost:8004 | 770 | 26.2% | 30.1 / 57 | 14.83 / 44 | 89.8% |
| routing-24qps-least-load-s7 | localhost:8001 | 720 | 24.9% | 43.3 / 79 | 28.58 / 66 | 86.6% |
| routing-24qps-least-load-s7 | localhost:8002 | 718 | 24.8% | 45.3 / 79 | 29.97 / 65 | 90.8% |
| routing-24qps-least-load-s7 | localhost:8003 | 760 | 26.3% | 43.6 / 80 | 28.80 / 66 | 87.4% |
| routing-24qps-least-load-s7 | localhost:8004 | 696 | 24.0% | 44.4 / 81 | 29.47 / 66 | 88.2% |
| routing-24qps-round-robin-s1234 | localhost:8001 | 730 | 25.0% | 53.8 / 88 | 38.60 / 72 | 91.0% |
| routing-24qps-round-robin-s1234 | localhost:8002 | 730 | 25.0% | 59.4 / 99 | 44.05 / 86 | 91.8% |
| routing-24qps-round-robin-s1234 | localhost:8003 | 730 | 25.0% | 55.5 / 93 | 41.20 / 78 | 86.9% |
| routing-24qps-round-robin-s1234 | localhost:8004 | 730 | 25.0% | 50.3 / 83 | 35.99 / 67 | 83.1% |
| routing-24qps-round-robin-s42 | localhost:8001 | 736 | 25.0% | 29.1 / 59 | 14.32 / 44 | 76.6% |
| routing-24qps-round-robin-s42 | localhost:8002 | 736 | 25.0% | 31.5 / 65 | 16.61 / 51 | 73.8% |
| routing-24qps-round-robin-s42 | localhost:8003 | 736 | 25.0% | 38.4 / 79 | 22.97 / 65 | 93.0% |
| routing-24qps-round-robin-s42 | localhost:8004 | 736 | 25.0% | 43.7 / 66 | 28.71 / 51 | 89.1% |
| routing-24qps-round-robin-s7 | localhost:8001 | 724 | 25.0% | 59.7 / 111 | 44.72 / 95 | 87.6% |
| routing-24qps-round-robin-s7 | localhost:8002 | 724 | 25.0% | 36.2 / 77 | 21.66 / 62 | 84.6% |
| routing-24qps-round-robin-s7 | localhost:8003 | 723 | 25.0% | 49.5 / 78 | 34.26 / 64 | 91.5% |
| routing-24qps-round-robin-s7 | localhost:8004 | 723 | 25.0% | 43.1 / 85 | 27.78 / 70 | 90.3% |

| run | samples | in-flight spread (max-min across replicas) mean / p99 | replica-samples with vLLM queue > 0 | max vLLM queue |
|---|---:|---:|---:|---:|
| routing-20qps-least-load-s1234 | 238 | 1.6 / 4 | 38.8% | 11 |
| routing-20qps-least-load-s42 | 239 | 1.6 / 7 | 9.6% | 7 |
| routing-20qps-least-load-s7 | 238 | 1.6 / 5 | 21.1% | 6 |
| routing-20qps-round-robin-s1234 | 240 | 14.6 / 29 | 53.8% | 24 |
| routing-20qps-round-robin-s42 | 241 | 9.0 / 17 | 26.3% | 12 |
| routing-20qps-round-robin-s7 | 239 | 9.8 / 20 | 35.1% | 19 |
| routing-24qps-least-load-s1234 | 260 | 3.4 / 24 | 91.2% | 64 |
| routing-24qps-least-load-s42 | 254 | 2.8 / 23 | 89.7% | 44 |
| routing-24qps-least-load-s7 | 262 | 3.6 / 26 | 88.3% | 66 |
| routing-24qps-round-robin-s1234 | 267 | 22.7 / 51 | 88.2% | 86 |
| routing-24qps-round-robin-s42 | 256 | 24.0 / 40 | 83.1% | 65 |
| routing-24qps-round-robin-s7 | 259 | 27.6 / 47 | 88.5% | 95 |
