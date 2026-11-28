#!/bin/sh
set -eu

if [ "$#" -ne 1 ]; then
  printf 'Usage: %s IMAGE\n' "$0" >&2
  exit 2
fi

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
model_dir="$root/bridge/models/gector"
expected=${GF_SMOKE_EXPECTED_REPLACEMENT:-goes}
address=127.0.0.1:18200
base_url="http://$address"
work_dir=$(mktemp -d "${TMPDIR:-/tmp}/gf-bridge-smoke.XXXXXXXX")
container=${work_dir##*/}
log="$work_dir/bridge.log"

cleanup() {
  status=$?
  trap - 0
  if docker rm -f "$container" >/dev/null 2>&1; then
    wait "$run_pid" || true
  fi
  if [ "$status" -ne 0 ]; then
    printf 'Bridge container logs:\n' >&2
    if [ -f "$log" ]; then
      cat "$log" >&2
    fi
  fi
  rm -f "$log"
  rmdir "$work_dir"
  exit "$status"
}
trap cleanup 0
trap 'exit 1' HUP INT TERM

docker run --rm --pull=never --name "$container" --network bridge \
  --publish "$address:8000" \
  --mount "type=bind,src=$model_dir,dst=/models/gector,readonly" \
  -e GF_LLM_BASE_URL=http://127.0.0.1:9/v1 \
  -e GF_LLM_RETRY_ENABLED=false \
  -e GF_ESCALATE_ON_FAST_EDIT=false \
  -e GF_ESCALATE_MIN_CONFIDENCE=0 \
  -e GF_ESCALATE_MAX_SENTENCE_LEN=1000000 \
  -e GF_ESCALATE_MIN_WORDS=1000000 \
  "$1" >"$log" 2>&1 &
run_pid=$!

attempt=0
until published=$(docker port "$container" 8000/tcp 2>/dev/null) &&
    [ "$published" = "$address" ] &&
    health=$(curl -q --noproxy '*' -fsS --max-time 1 "$base_url/health" 2>/dev/null) &&
    printf '%s\n' "$health" | jq -e '.status == "ok"' >/dev/null 2>&1; do
  attempt=$((attempt + 1))
  if [ "$attempt" -ge 60 ] || ! kill -0 "$run_pid" 2>/dev/null; then
    printf 'FAIL: /health did not report ok.\n' >&2
    exit 1
  fi
  sleep 1
done

response=$(curl -q --noproxy '*' -fsS --max-time 30 "$base_url/correct" \
  -H 'Content-Type: application/json' --data '{"text":"He go to school."}')
if ! printf '%s\n' "$response" | jq -e --arg expected "$expected" \
    'any(.suggestions[]; .model == "gector" and .replacement == $expected)' >/dev/null; then
  printf 'FAIL: /correct has no GECToR suggestion with replacement "%s".\n%s\n' "$expected" "$response" >&2
  exit 1
fi

printf 'PASS: /health reports ok. /correct shows GECToR replacement "%s".\n' "$expected"
