#!/bin/bash
# Test the launcher of the macOS package with small programs in place of the bridge.
# It also runs on Linux, where PACKAGE_DIR needs only bin/ and share/.
set -euo pipefail

if [ "$#" -ne 1 ]; then
  echo "Usage: $0 PACKAGE_DIR" >&2
  exit 2
fi

work_dir=$(mktemp -d "${TMPDIR:-/tmp}/gf launch test.XXXXXXXX")
trap 'chmod -R u+w "$work_dir"; rm -rf "$work_dir"' EXIT
export HOME="$work_dir/home"
support="$HOME/Library/Application Support/GrammarForge"
logs="$HOME/Library/Logs/GrammarForge"
mkdir -p "$support" "$logs" "$work_dir/package"
cp -R "$1/bin" "$1/share" "$work_dir/package/"
program="$work_dir/package/bin/grammarforge"
launch="$work_dir/package/bin/grammarforge-launch"

fail() {
  printf 'FAIL: %s\n' "$*" >&2
  exit 1
}

# The log process ends some time after the program.
wait_for_log_process() {
  while pgrep -f "$launch" >/dev/null; do
    sleep 0.2
  done
}

write_20_mb() {
  cat > "$program" <<'EOF'
#!/bin/sh
exec awk 'BEGIN { for (i = 0; i < 100000; i++) printf "%0200d\n", i }'
EOF
}

rm -f "$program"
printf '#!/bin/sh\nenv > "%s"\n' "$work_dir/environment" > "$program"
chmod 755 "$program"
# The text in single quotes must stay literal.
# shellcheck disable=SC2016
printf '%s\n' '# comment' 'GF_REST_ADDR=' 'GF_GRPC_ADDR=' 'GF_LLM_BASE_URL=http://a/?b=1&c=$HOME `id`' \
  'PATH=/none' > "$support/settings.env"
"$launch" 2> "$work_dir/errors"
# shellcheck disable=SC2016
for line in GF_REST_ADDR=127.0.0.1:8000 GF_GRPC_ADDR=127.0.0.1:8082 'GF_LLM_BASE_URL=http://a/?b=1&c=$HOME `id`' \
  GF_GECTOR_LOW_MEMORY=true; do
  grep -Fqx "$line" "$work_dir/environment" || fail "the program did not get $line"
done
if grep -Fqx 'PATH=/none' "$work_dir/environment"; then
  fail "the settings changed a variable that is not a setting"
fi
echo "PASS: empty settings keep the default, and values stay literal"

write_20_mb
"$launch"
wait_for_log_process
size=$(cat "$logs"/* | wc -c)
[ "$size" -gt 1000000 ] && [ "$size" -lt 11000000 ] || fail "the logs contain $size bytes"
echo "PASS: 20 MB of log lines use $((size / 1000000)) MB on the disk"

chmod 500 "$logs"
"$launch" || fail "the program stopped because the log could not rotate"
wait_for_log_process
size=$(cat "$logs"/* | wc -c)
[ "$size" -lt 11000000 ] || fail "the logs contain $size bytes when they cannot rotate"
chmod 400 "$logs/bridge.log"
"$launch" 2>/dev/null || fail "the program stopped because the log is read-only"
wait_for_log_process
echo "PASS: the program continues when the log cannot rotate or is read-only"
