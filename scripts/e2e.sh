#!/usr/bin/env bash
# End-to-end smoke for the GrammarForge stack. Requires an NVIDIA GPU host and
# the bridge build context (bridge/native/*, bridge/models/) present.
# The llama.cpp backend loads a local GGUF (place it under models/llm/ first) —
# load takes a few seconds, no download.
set -euo pipefail

mkdir -p ./data
export GF_UID="${GF_UID:-$(id -u)}" GF_GID="${GF_GID:-$(id -g)}"

cleanup() { docker compose down -v >/dev/null 2>&1 || true; }
trap cleanup EXIT

echo "==> building + starting stack"
docker compose up -d --build

echo "==> waiting for bridge /health"
# shellcheck disable=SC2034  # i is the bounded-retry counter; the body breaks early.
for i in $(seq 1 60); do
  if curl -fsS http://127.0.0.1:8000/health >/dev/null 2>&1; then break; fi
  sleep 2
done
curl -fsS http://127.0.0.1:8000/health; echo

echo "==> waiting for llama.cpp backend (local GGUF load, ~seconds)"
llm_ready=false
for _ in $(seq 1 180); do
  if curl -fsS --max-time 5 http://127.0.0.1:8000/stats >/dev/null 2>&1 \
     && timeout 5s docker compose logs llamacpp 2>/dev/null | grep -F "server is listening" >/dev/null; then
    llm_ready=true
    break
  fi
  sleep 5
done
if [[ $llm_ready != true ]]; then
  echo "Timed out waiting for llama.cpp" >&2
  exit 1
fi

echo "==> bridge /correct (direct)"
sample='She go to the store yesterday and buyed some apple.'
response=$(curl -fsS -X POST http://127.0.0.1:8000/correct \
  -H 'Content-Type: application/json' -d "{\"text\":\"$sample\",\"source\":\"vencord\"}")
python3 - "$sample" "$response" <<'PY'
import json
import sys

original = sys.argv[1]
try:
    response = json.loads(sys.argv[2])
    score = response["score"]
    suggestions = response["suggestions"]
    if response["original"] != original or type(score) is not int or not 0 <= score <= 100:
        raise ValueError("wrong original or score")
    if not isinstance(suggestions, list) or not suggestions:
        raise ValueError("expected a list with at least one suggestion")
    for suggestion in suggestions:
        start, end = suggestion["span"]["start"], suggestion["span"]["end"]
        if type(start) is not int or type(end) is not int or not 0 <= start <= end <= len(original.encode()):
            raise ValueError("invalid suggestion span")
        if not isinstance(suggestion["replacement"], str) or not isinstance(suggestion["model"], str):
            raise ValueError("invalid suggestion replacement or model")
except (KeyError, TypeError, ValueError) as error:
    sys.exit(f"Invalid /correct response: {error}")
PY
printf '%s\n' "$response"

echo "==> waiting for LanguageTool"
lt_ready=false
for _ in $(seq 1 60); do
  if curl -fsS --max-time 5 "http://127.0.0.1:8081/v2/languages" >/dev/null 2>&1; then
    lt_ready=true
    break
  fi
  sleep 2
done
if [[ $lt_ready != true ]]; then
  echo "Timed out waiting for LanguageTool" >&2
  exit 1
fi

echo "==> LanguageTool /v2/check (should include a GF_ rule match)"
RESP=$(curl -fsS "http://127.0.0.1:8081/v2/check" --data-urlencode "language=en-US" --data-urlencode "text=I has three cats and teh dog.")
echo "$RESP" | python3 -c "import sys,json; d=json.load(sys.stdin); ids=[m['rule']['id'] for m in d['matches']]; print('rule ids:', ids); assert any(i.startswith('GF_') for i in ids), 'no GrammarForge match surfaced'; print('E2E OK: GrammarForge match present via LanguageTool')"
