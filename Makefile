GO      ?= go
IMAGE   ?= llm-inference-gateway:dev
BINS    := gateway mockvllm loadgen warmer

.PHONY: all build test race vet fmt-check bench docker kind-load manifests clean

all: vet test build

build:
	@mkdir -p bin
	@for b in $(BINS); do $(GO) build -o bin/$$b ./cmd/$$b || exit 1; done

test:
	$(GO) test ./...

race:
	$(GO) test -race -count=1 ./...

vet:
	$(GO) vet ./...

fmt-check:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

# Local benchmarks against mock vLLM replicas (see bench/RESULTS.md).
bench:
	scripts/bench.sh all

docker:
	docker build -t $(IMAGE) .

kind-load: docker
	kind load docker-image $(IMAGE)

manifests:
	kubectl kustomize deploy/k8s/gpu >/dev/null
	kubectl kustomize deploy/k8s/kind >/dev/null

clean:
	rm -rf bin bench/raw
