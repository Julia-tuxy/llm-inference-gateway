. /root/bench-env.sh
cd /root/llm-inference-gateway
for q in 20 24; do for s in 42 7 1234; do SEED=$s QPS=$q DURATION=120s bash scripts/gpu/bench_gpu.sh routing; done; done
BASE_QPS=14 PHASE_DURATION=60s bash scripts/gpu/bench_gpu.sh spike
bash scripts/gpu/cancel_test.sh
touch /dev/shm/logs/main.done
