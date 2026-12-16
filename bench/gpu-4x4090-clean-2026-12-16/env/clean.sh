. /root/bench-env.sh
cd /root/llm-inference-gateway
export RAW=bench/gpu-raw-clean PAIRED_TRACE=1
for s in 42 7 1234; do SEED=$s QPS=20 DURATION=120s bash scripts/gpu/bench_gpu.sh routing; done
touch /dev/shm/logs/clean20.done
for s in 42 7 1234; do SEED=$s QPS=24 DURATION=120s bash scripts/gpu/bench_gpu.sh routing; done
touch /dev/shm/logs/clean.done
