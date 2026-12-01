. /root/bench-env.sh
cd /root/llm-inference-gateway
CANARY_QPS=14 bash scripts/gpu/bench_gpu.sh canary
bash scripts/bench.sh canary
touch /dev/shm/logs/canary.done
