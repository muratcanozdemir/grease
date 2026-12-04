#!/bin/sh
# Serve Qwen2.5-7B-Instruct on http://localhost:8080, reachable only locally.
mkdir -p "$HOME/.cache/llama.cpp"
exec docker run --rm -p 127.0.0.1:8080:8080 \
  --user "$(id -u):$(id -g)" -e HOME=/models -e LLAMA_CACHE=/models \
  -v "$HOME/.cache/llama.cpp:/models" \
  ghcr.io/ggml-org/llama.cpp:server \
  -hf Qwen/Qwen2.5-7B-Instruct-GGUF:Q4_K_M --host 0.0.0.0 --port 8080
