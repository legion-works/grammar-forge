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
  docker rm -f "$container-readonly" >/dev/null 2>&1 || true
  if docker rm -f "$container" >/dev/null 2>&1; then
    wait "$run_pid" || true
  fi
  if [ "$status" -ne 0 ]; then
    printf 'Bridge container logs:\n' >&2
    if [ -f "$log" ]; then
      cat "$log" >&2
    fi
  fi
  rm -f "$log" "$work_dir/data/corrections.db" "$work_dir/data/corrections.db-wal" \
    "$work_dir/data/corrections.db-shm" "$work_dir/data/user-dict.txt"
  if [ -d "$work_dir/data" ]; then
    rmdir "$work_dir/data"
  fi
  rmdir "$work_dir"
  exit "$status"
}
trap cleanup 0
trap 'exit 1' HUP INT TERM

mkdir "$work_dir/data"
bridge_user="$(id -u):$(id -g)"
docker run --rm --pull=never --name "$container" --network bridge \
  --user "$bridge_user" --mount "type=bind,src=$work_dir/data,dst=/data" \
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

docker stop "$container" >/dev/null
wait "$run_pid" || true
test -s "$work_dir/data/corrections.db"
status=0
startup=$(timeout 30 docker run --rm --pull=never --name "$container-readonly" --network none \
  --user "$bridge_user" --mount "type=bind,src=$work_dir/data,dst=/data" \
  --mount "type=bind,src=$work_dir/data/corrections.db,dst=/data/corrections.db,readonly" \
  "$1" 2>&1) || status=$?
if [ "$status" != 1 ] || ! printf '%s\n' "$startup" | grep -Fq 'correction database unavailable'; then
  printf 'FAIL: expected the bridge to reject a read-only correction database (exit %s).\n%s\n' "$status" "$startup" >&2
  exit 1
fi
printf 'PASS: the bridge rejected a read-only correction database.\n'
