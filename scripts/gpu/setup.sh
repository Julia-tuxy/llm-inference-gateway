#!/usr/bin/env bash
# One-time setup on a rented Linux box with 4x RTX 4090 (Ubuntu, CUDA driver
# already installed by the provider). Installs Go, vLLM and downloads the model.
#
#   bash scripts/gpu/setup.sh
#
# Tunables (env): MODEL, VLLM_VERSION, GO_VERSION, VENV
set -euo pipefail
cd "$(dirname "$0")/../.."

MODEL=${MODEL:-Qwen/Qwen2.5-7B-Instruct}
VLLM_VERSION=${VLLM_VERSION:-0.11.0}
GO_VERSION=${GO_VERSION:-1.23.4}
VENV=${VENV:-$HOME/vllm-venv}

echo ">> GPUs"
nvidia-smi --query-gpu=index,name,memory.total,driver_version --format=csv
n=$(nvidia-smi -L | wc -l)
[ "$n" -ge 4 ] || { echo "expected 4 GPUs, found $n" >&2; exit 1; }

if ! command -v go >/dev/null 2>&1 && [ ! -x /usr/local/go/bin/go ]; then
  echo ">> installing Go $GO_VERSION"
  curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" -o /tmp/go.tgz
  SUDO=$(command -v sudo || true)
  $SUDO rm -rf /usr/local/go && $SUDO tar -C /usr/local -xzf /tmp/go.tgz
fi
export PATH=$PATH:/usr/local/go/bin
go version

echo ">> vet, test and build gateway binaries"
make all

if [ ! -x "$VENV/bin/vllm" ]; then
  echo ">> installing vLLM $VLLM_VERSION into $VENV"
  if command -v uv >/dev/null 2>&1; then
    uv venv "$VENV" --python 3.12
    # Some images preset UV_NO_CACHE=1, which unpacks ~9 GB of wheels into
    # TMPDIR; on a small root disk point UV_CACHE_DIR/TMPDIR at a large tmpfs
    # (e.g. /dev/shm) before running this script.
    (unset UV_NO_CACHE; VIRTUAL_ENV=$VENV uv pip install "vllm==$VLLM_VERSION" "transformers>=4.56,<5")
  else
    python3 -m venv "$VENV"
    "$VENV/bin/pip" install -U pip
    "$VENV/bin/pip" install "vllm==$VLLM_VERSION" "transformers>=4.56,<5"  # vLLM 0.11 breaks on transformers 5
  fi
fi

echo ">> downloading $MODEL (~15 GB)"
"$VENV/bin/python" -c "from huggingface_hub import snapshot_download; print(snapshot_download('$MODEL'))"

cat <<EOF

Setup done. Next:
  export PATH=\$PATH:/usr/local/go/bin
  bash scripts/gpu/start_vllm.sh      # 4 replicas, one per GPU
  bash scripts/gpu/bench_gpu.sh sweep # find capacity first
EOF
