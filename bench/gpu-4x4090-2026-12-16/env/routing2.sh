. /root/bench-env.sh
cd /root/llm-inference-gateway
for q in 20 24; do for s in 42 7 1234; do SEED=$s QPS=$q DURATION=120s bash scripts/gpu/bench_gpu.sh routing; done; done
touch /dev/shm/logs/routing2.done
