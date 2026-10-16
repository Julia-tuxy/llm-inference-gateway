# llm-inference-gateway

A concurrent inference gateway, written in Go, that sits in front of a fleet of
[vLLM](https://github.com/vllm-project/vllm) replicas and routes
OpenAI-compatible streaming requests to them.

> Work in progress.

## Quick start

```bash
go run ./cmd/gateway -config configs/gateway.yaml
curl -N localhost:8080/v1/completions \
  -H 'content-type: application/json' \
  -d '{"model":"m","prompt":"hello","max_tokens":16,"stream":true}'
```
