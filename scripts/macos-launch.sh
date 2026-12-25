#!/bin/bash
# Start the bridge with the settings file of the user. launchd runs this script.
# Keep it compatible with bash 3.2, which macOS supplies.
set -euo pipefail

package=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)
support="$HOME/Library/Application Support/GrammarForge"
log_dir="$HOME/Library/Logs/GrammarForge"
log_limit=5000000 # bytes; one earlier file stays, thus the maximum is two times this value

# macOS rotates logs only with administrator rights, and launchd has no size limit.
# The bridge stops when nothing reads its output. Thus this function reads all
# lines, also when it cannot write them.
write_log() {
  local LC_ALL=C log="$log_dir/bridge.log" size=0 line
  set +e
  if [ -f "$log" ]; then
    size=$(wc -c < "$log")
  fi
  open_log
  while IFS= read -r line || [ -n "$line" ]; do
    if [ "$size" -ge "$log_limit" ]; then
      mv -f "$log" "$log.1" 2>/dev/null || : > "$log"
      open_log
      size=0
    fi
    printf '%s\n' "$line"
    size=$((size + ${#line} + 1))
  done 2>/dev/null
}

open_log() {
  if { : >> "$log"; } 2>/dev/null; then
    exec >> "$log"
  else
    echo "cannot write $log: the log lines are lost" >&2
    exec > /dev/null
  fi
}

umask 077
mkdir -p "$support/data"
mkdir -p "$log_dir" || true

export GF_ORT_LIB_DIR="$package/lib"
GF_GECTOR_MODEL_DIR="$support/models/gector-$(cat "$package/share/gector/REVISION")"
export GF_GECTOR_MODEL_DIR
export GF_GECTOR_LOW_MEMORY=true
export GF_DB_PATH="$support/data/corrections.db"
export GF_HARPER_USER_DICT="$support/data/user-dict.txt"
export GF_THESAURUS_PATH="$support/data/mthesaur.txt"
# The defaults of the program listen on all network interfaces.
export GF_REST_ADDR=127.0.0.1:8000
export GF_GRPC_ADDR=127.0.0.1:8082

# The file is data, not a script: a value can contain characters that a shell changes.
while IFS= read -r line || [ -n "$line" ]; do
  line=${line%$'\r'}
  case "$line" in
    # An empty value keeps the default. For an address, the program would listen
    # on all network interfaces.
    GF_*=*) [ -z "${line#*=}" ] || export "${line%%=*}=${line#*=}" ;;
    '' | '#'*) ;;
    *) echo "settings.env: line ignored, it is not GF_NAME=value" >&2 ;;
  esac
done < "$support/settings.env"

# With exec, launchd watches the bridge itself and sees a crash immediately.
exec "$package/bin/grammarforge" > >(write_log) 2>&1
