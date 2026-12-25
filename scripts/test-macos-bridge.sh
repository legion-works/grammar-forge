#!/bin/bash
# Test a macOS bridge archive through its installer: start, crash, second run, rollback, and removal.
# The test replaces the bridge of the current user. Thus it runs only on a CI runner.
set -euo pipefail

if [ "$#" -ne 2 ]; then
  echo "Usage: $0 ARCHIVE MODEL_DIR" >&2
  exit 2
fi
[ "${CI:-}" = true ] || { echo "$0: run this test only on a CI runner" >&2; exit 2; }

scripts=$(cd "$(dirname "$0")" && pwd)
archive=$1
model_dir=$2
label=com.grammarforge.bridge
domain="gui/$(id -u)"
support="$HOME/Library/Application Support/GrammarForge"
logs="$HOME/Library/Logs/GrammarForge"
base_url=http://127.0.0.1:8000
# The space is a part of the test: the package must run from any directory.
work_dir=$(mktemp -d "${TMPDIR:-/tmp}/gf macos test.XXXXXXXX")
background=

cleanup() {
  status=$?
  trap - EXIT
  if [ "$status" -ne 0 ]; then
    tail -n 50 "$logs"/*.log >&2 || true
    launchctl print "$domain/$label" >&2 || true
  fi
  if [ -n "$background" ]; then
    kill "$background" 2>/dev/null || true
  fi
  launchctl bootout "$domain/$label" 2>/dev/null || true
  rm -rf "$work_dir"
  exit "$status"
}
trap cleanup EXIT

pass() { printf 'PASS: %s\n' "$*"; }
fail() {
  printf 'FAIL: %s\n' "$*" >&2
  exit 1
}

request() { curl -q --noproxy '*' -fsS --max-time 30 "$@"; }

correct() { # TEXT
  jq -cn --arg text "$1" '{text: $text, source: "ci"}' |
    request "$base_url/correct" -H 'Content-Type: application/json' --data @-
}

agent_pid() { launchctl print "$domain/$label" | awk '$1 == "pid" { print $3; exit }'; }

wait_for_health() {
  local attempt=0
  until request "$base_url/health" 2>/dev/null | jq -e '.status == "ok"' >/dev/null; do
    attempt=$((attempt + 1))
    [ "$attempt" -lt 600 ] || fail "/health did not report ok"
    sleep 0.1
  done
}

check_answers() {
  local answer
  answer=$(correct 'He go to school every day.')
  printf '%s\n' "$answer" | jq -e 'any(.suggestions[]; .model == "gector" and .replacement == "goes")' >/dev/null ||
    fail "no suggestion \"goes\": $answer"
  answer=$(correct 'We met Xqzwvkyjf at the station.')
  printf '%s\n' "$answer" | jq -e '(.suggestions // []) == []' >/dev/null ||
    fail "suggestion for an unknown word: $answer"
}

tar -xzf "$archive" -C "$work_dir"
package=$(echo "$work_dir"/grammarforge-bridge-*)
version=$(cat "$package/VERSION")

"$package/install.sh" --model-dir "$model_dir"
if launchctl print "$domain" >/dev/null 2>&1; then
  session=1
else
  session=0
  echo "NOTE: this runner has no login session. The test starts the program without launchd."
  "$support/current/bin/grammarforge-launch" &
  background=$!
fi
wait_for_health
check_answers
pass "version $version answers after the installation"

check_listeners() {
  local listeners
  listeners=$(/usr/sbin/lsof -nP -iTCP -sTCP:LISTEN | awk '$1 ~ /^grammarfo/ { print $9 }' | sort -u | tr '\n' ' ')
  [ "$listeners" = "127.0.0.1:8000 127.0.0.1:8082 " ] || fail "unexpected listeners: $listeners"
}
check_listeners
pass "the bridge listens only on 127.0.0.1"

request "$base_url/dictionary" -H 'Content-Type: application/json' --data '{"word":"grammarforgeci"}' >/dev/null
printf 'GF_LOG_LEVEL=debug\nGF_REST_ADDR=\nGF_GRPC_ADDR=\n' >> "$support/settings.env"

if [ "$session" = 1 ]; then
  old_pid=$(agent_pid)
  kill -9 "$old_pid"
  attempt=0
  until new_pid=$(agent_pid) && [ -n "$new_pid" ] && [ "$new_pid" != "$old_pid" ]; do
    attempt=$((attempt + 1))
    [ "$attempt" -lt 60 ] || fail "no new start after a crash"
    sleep 1
  done
  wait_for_health
  check_answers
  pass "launchd started the bridge again $attempt s after kill -9"
else
  kill "$background"
  wait "$background" || true
  background=
fi

check_data() {
  grep -qx grammarforgeci "$support/data/user-dict.txt" || fail "$1 removed the dictionary word"
  [ -s "$support/data/corrections.db" ] || fail "$1 removed the correction database"
  grep -qx GF_LOG_LEVEL=debug "$support/settings.env" || fail "$1 replaced the settings"
}

grep -q '"low_memory":true' "$logs/bridge.log" || fail "the bridge does not use the low-memory mode"
if grep -q 'no mapped weights' "$logs/bridge.log"; then
  fail "the bridge does not use the mapped model"
fi
mapped=$(echo "$support"/models/gector-*/model.mapped.onnx.data)
printf 'damage' >> "$mapped"
echo 99999999 > "$support/.install-lock"
"$package/install.sh"
(cd "$(dirname "$mapped")" && shasum -a 256 -c mapped.sha256) || fail "the damaged mapped model stays installed"
check_data "the second installation"
if [ "$session" = 1 ]; then
  check_listeners
fi
pass "a second installation keeps the data and the settings, and repairs the mapped model"
pass "empty addresses keep the bridge on 127.0.0.1"

(exec -a install.sh sleep 120) &
owner=$!
sleep 1
echo "$owner" > "$support/.install-lock"
if "$package/install.sh" || "$package/install.sh" uninstall; then
  fail "the installer ignored the lock of an active installer"
fi
kill "$owner"
[ -e "$support/current" ] || fail "a locked installer changed the installation"
pass "the lock of an active installer stops the installation and the removal, and an old lock does not"

cp -R "$package" "$work_dir/broken"
echo 99.0.0 > "$work_dir/broken/VERSION"
printf '#!/bin/sh\necho "planted fault" >&2\nexit 1\n' > "$work_dir/broken/bin/grammarforge"
if "$work_dir/broken/install.sh"; then
  fail "the installer accepted a program that does not start"
fi
[ "$(readlink "$support/current")" = "versions/$version" ] || fail "no return to version $version"
[ ! -e "$support/versions/99.0.0" ] || fail "the defective version stays installed"
if [ "$session" = 1 ]; then
  wait_for_health
  check_answers
fi
check_data "the rollback"
pass "after a defective update, version $version is active again"

"$support/current/install.sh" uninstall
check_data "uninstall"
[ ! -e "$support/current" ] && [ ! -e "$HOME/Library/LaunchAgents/$label.plist" ] || fail "uninstall left the program"
if request --max-time 2 "$base_url/health" >/dev/null 2>&1; then
  fail "the bridge runs after uninstall"
fi
"$package/install.sh" uninstall --purge
[ ! -e "$support" ] && [ ! -e "$logs" ] || fail "uninstall --purge left files"
pass "uninstall keeps the data, and uninstall --purge removes it"

"$scripts/test-macos-launch.sh" "$package"
