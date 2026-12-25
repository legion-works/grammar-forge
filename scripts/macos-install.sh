#!/bin/bash
# Install, update, or remove the native macOS bridge for the current user.
# Keep it compatible with bash 3.2, which macOS supplies.
set -euo pipefail

LABEL=com.grammarforge.bridge
SUPPORT="$HOME/Library/Application Support/GrammarForge"
LOG_DIR="$HOME/Library/Logs/GrammarForge"
AGENT="$HOME/Library/LaunchAgents/$LABEL.plist"
DOMAIN="gui/$(id -u)"
# The first start on a Mac includes a security check of each library.
HEALTH_TIMEOUT=120 # seconds

LOCK="$SUPPORT/.install-lock"

SOURCE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)
previous=
installed=
switched=0
direct_pid=

usage() {
  cat <<'EOF'
Usage: install.sh [--model-dir DIR]   install or update, and start the bridge
       install.sh uninstall [--purge] remove the bridge; --purge also removes data/ and settings.env

--model-dir DIR  copy the GECToR model from DIR and do not download it
EOF
}

say() { printf '==> %s\n' "$*"; }

fail() {
  printf 'install.sh: %s\n' "$*" >&2
  exit 1
}

contains() { # TEXT PART
  case "$1" in
    *"$2"*) return 0 ;;
    *) return 1 ;;
  esac
}

has_login_session() { launchctl print "$DOMAIN" >/dev/null 2>&1; }

agent_is_loaded() { launchctl print "$DOMAIN/$LABEL" >/dev/null 2>&1; }

stop_agent() {
  local attempt=0
  agent_is_loaded || return 0
  launchctl bootout "$DOMAIN/$LABEL" 2>/dev/null || true
  # launchctl can return before the bridge stops. A start in this period gives an error.
  while agent_is_loaded; do
    attempt=$((attempt + 1))
    if [ "$attempt" -ge 60 ]; then
      echo "launchd did not stop $LABEL" >&2
      return 1
    fi
    sleep 0.5
  done
}

start_agent() {
  launchctl enable "$DOMAIN/$LABEL"
  launchctl bootstrap "$DOMAIN" "$AGENT"
}

setting() { # NAME DEFAULT
  local value
  value=$(tr -d '\r' < "$SUPPORT/settings.env" | sed -n "s/^$1=\(..*\)/\1/p" | tail -n 1)
  printf '%s\n' "${value:-$2}"
}

bridge_pid() {
  if [ -n "$direct_pid" ]; then
    kill -0 "$direct_pid" 2>/dev/null && printf '%s\n' "$direct_pid"
  else
    launchctl print "$DOMAIN/$LABEL" 2>/dev/null | awk '$1 == "pid" && $2 == "=" { print $3; exit }'
  fi
}

bridge_has_stopped() {
  local job
  if [ -n "$direct_pid" ]; then
    if kill -0 "$direct_pid" 2>/dev/null; then
      return 1
    fi
    return 0
  fi
  # The job can stop between two checks. launchd shows "(never exited)" until the first stop.
  job=$(launchctl print "$DOMAIN/$LABEL" 2>/dev/null) || return 1
  if contains "$job" 'last terminating signal = '; then
    return 0
  fi
  contains "$job" 'last exit code = ' && ! contains "$job" 'last exit code = (never exited)'
}

# /health is also correct without the model, and a different program can use the port.
# Thus the check includes a grammar error and the owner of the port.
is_healthy() {
  local address port pid reply
  address=$(setting GF_REST_ADDR 127.0.0.1:8000)
  port=${address##*:}
  pid=$(bridge_pid) || return 1
  [ -n "$pid" ] || return 1
  /usr/sbin/lsof -nP -a -p "$pid" -iTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1 || return 1
  reply=$(curl -q --noproxy '*' -fsS --max-time 2 "http://127.0.0.1:$port/health" 2>/dev/null) || return 1
  contains "$reply" '"status":"ok"' || return 1
  reply=$(curl -q --noproxy '*' -fsS --max-time 30 "http://127.0.0.1:$port/correct" \
    -H 'Content-Type: application/json' \
    --data '{"text":"He go to school every day.","source":"installer"}' 2>/dev/null) || return 1
  contains "$reply" '"replacement":"goes"'
}

wait_until_healthy() {
  local deadline=$((SECONDS + HEALTH_TIMEOUT))
  while [ "$SECONDS" -lt "$deadline" ]; do
    if is_healthy; then
      return 0
    fi
    if bridge_has_stopped; then
      echo "The bridge stopped immediately after the start." >&2
      return 1
    fi
    sleep 0.5
  done
  echo "The bridge was not ready after $HEALTH_TIMEOUT seconds." >&2
  return 1
}

# shellcheck disable=SC2329 # finish, which the EXIT trap starts, uses this function.
show_logs() {
  local file
  for file in "$LOG_DIR/bridge.log" "$LOG_DIR/launchd.log"; do
    if [ -s "$file" ]; then
      printf -- '--- last lines of %s\n' "$file" >&2
      tail -n 15 "$file" >&2
    fi
  done
}

# Without a login session, launchd cannot start the agent. This start is only a check.
check_without_launchd() {
  local status=0
  "$SUPPORT/current/bin/grammarforge-launch" >> "$LOG_DIR/launchd.log" 2>&1 &
  direct_pid=$!
  wait_until_healthy || status=1
  kill "$direct_pid" 2>/dev/null || true
  wait "$direct_pid" 2>/dev/null || true
  direct_pid=
  return "$status"
}

start_and_check() {
  if has_login_session; then
    start_agent && wait_until_healthy
  else
    check_without_launchd
  fi
}

write_agent() {
  local home
  home=$(printf '%s' "$HOME" | sed -e 's/&/\&amp;/g' -e 's/</\&lt;/g')
  mkdir -p "$(dirname "$AGENT")"
  # Interactive: macOS limits the CPU use of the other process types, and the user waits for each check.
  cat > "$AGENT.partial" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>$LABEL</string>
  <key>ProgramArguments</key>
  <array>
    <string>$home/Library/Application Support/GrammarForge/current/bin/grammarforge-launch</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>ThrottleInterval</key>
  <integer>30</integer>
  <key>ProcessType</key>
  <string>Interactive</string>
  <key>StandardOutPath</key>
  <string>$home/Library/Logs/GrammarForge/launchd.log</string>
  <key>StandardErrorPath</key>
  <string>$home/Library/Logs/GrammarForge/launchd.log</string>
</dict>
</plist>
EOF
  plutil -lint -s "$AGENT.partial"
  chmod 644 "$AGENT.partial"
  mv -f "$AGENT.partial" "$AGENT"
}

use_version() { ln -sfn "versions/$1" "$SUPPORT/current"; }

has_digest() { # FILE SHA256
  [ -f "$1" ] && [ "$(shasum -a 256 "$1" | awk '{ print $1 }')" = "$2" ]
}

install_model() { # MODEL_DIR or empty
  local revision target digest name url
  revision=$(cat "$SOURCE/share/gector/REVISION")
  target="$SUPPORT/models/gector-$revision"
  mkdir -p "$target"
  while read -r digest name; do
    if has_digest "$target/$name" "$digest"; then
      continue
    fi
    if [ "$name" = config.json ]; then
      cp "$SOURCE/share/gector/config.json" "$target/$name.partial"
    elif has_digest "$target/$name.partial" "$digest"; then
      : # The earlier run stopped immediately after the download.
    elif [ -n "$1" ]; then
      [ -f "$1/$name" ] || fail "$1 has no file $name"
      cp "$1/$name" "$target/$name.partial"
    else
      url=$(awk -v name="$name" '$1 == name { print $2 }' "$SOURCE/share/gector/SOURCES")
      say "Download $name"
      curl -fL --retry 5 -C - --progress-bar -o "$target/$name.partial" "$url" ||
        fail "download of $name failed; run the script again to continue"
    fi
    if ! has_digest "$target/$name.partial" "$digest"; then
      rm -f "$target/$name.partial"
      fail "$name does not have the expected digest"
    fi
    mv -f "$target/$name.partial" "$target/$name"
  done < "$SOURCE/share/gector/SHA256SUMS"
}

# The bridge maps the weights in these files and thus needs much less memory.
make_mapped_model() {
  local target work name
  target="$SUPPORT/models/gector-$(cat "$SOURCE/share/gector/REVISION")"
  work="$SUPPORT/models/.mapped"
  if (cd "$target" && shasum -a 256 -c mapped.sha256) >/dev/null 2>&1; then
    return
  fi
  say "Prepare the mapped model"
  rm -rf "$work"
  mkdir "$work"
  # The copy in versions/ has no quarantine mark, but the extracted archive can have one.
  "$SUPPORT/versions/$installed/bin/map-weights" "$target/model.onnx" "$work"
  (cd "$work" && shasum -a 256 model.mapped.onnx model.mapped.onnx.data > mapped.sha256)
  for name in model.mapped.onnx.data model.mapped.onnx mapped.sha256; do
    mv -f "$work/$name" "$target/$name"
  done
  rmdir "$work"
}

# Set "installed" to the name of the directory in versions/ that holds this package.
install_package() {
  local version number=2 staging
  version=$(cat "$SOURCE/VERSION")
  installed=$version
  # A different package with the same version must not replace files that are in use.
  while [ -d "$SUPPORT/versions/$installed" ]; do
    if diff -rq "$SOURCE" "$SUPPORT/versions/$installed" >/dev/null 2>&1; then
      return
    fi
    installed="$version-$number"
    number=$((number + 1))
  done
  staging="$SUPPORT/versions/.staging"
  rm -rf "$staging"
  cp -R "$SOURCE" "$staging"
  # A browser marks a downloaded archive. macOS then refuses programs without a paid signature.
  xattr -dr com.apple.quarantine "$staging" 2>/dev/null || true
  mv "$staging" "$SUPPORT/versions/$installed"
}

remove_old_versions() {
  local directory name keep
  for directory in "$SUPPORT"/versions/*/; do
    name=$(basename "$directory")
    if [ "$name" != "$installed" ] && [ "$name" != "$previous" ]; then
      rm -rf "$SUPPORT/versions/$name"
    fi
  done
  for directory in "$SUPPORT"/models/gector-*/; do
    keep=0
    for name in "$SUPPORT"/versions/*/share/gector/REVISION; do
      if [ "$(basename "$directory")" = "gector-$(cat "$name")" ]; then
        keep=1
      fi
    done
    [ "$keep" = 1 ] || rm -rf "$directory"
  done
}

# shellcheck disable=SC2329 # See show_logs.
roll_back() {
  switched=0
  show_logs
  if has_login_session; then
    stop_agent
  fi
  if [ -z "$previous" ]; then
    rm -f "$AGENT" "$SUPPORT/current"
    echo "install.sh: version $installed did not start. No earlier version is installed." >&2
    return
  fi
  echo "install.sh: version $installed did not start. Return to version $previous." >&2
  use_version "$previous"
  if [ -f "$SUPPORT/agent.previous.plist" ]; then
    mv -f "$SUPPORT/agent.previous.plist" "$AGENT"
  fi
  if start_and_check; then
    if [ "$installed" != "$previous" ]; then
      rm -rf "$SUPPORT/versions/$installed"
    fi
    echo "install.sh: version $previous is healthy again." >&2
  else
    show_logs
    echo "install.sh: version $previous did not become healthy. See $LOG_DIR." >&2
  fi
}

# shellcheck disable=SC2329 # See show_logs.
finish() {
  local status=$?
  trap - EXIT
  # The rollback must continue after an error in one of its steps.
  set +e
  if [ -n "$direct_pid" ]; then
    kill "$direct_pid" 2>/dev/null
    direct_pid=
  fi
  if [ "$switched" = 1 ]; then
    [ "$status" != 0 ] || status=1
    roll_back
  fi
  release_lock
  exit "$status"
}

# The lock contains the process ID of its owner. The name of the process shows
# that the system did not give the ID to a different program.
take_lock() {
  local owner
  if ! write_lock; then
    owner=$(cat "$LOCK" 2>/dev/null || true)
    if [ -n "$owner" ] && contains "$(ps -p "$owner" -o command= 2>/dev/null || true)" install.sh; then
      fail "a different install.sh is active (process $owner)"
    fi
    say "Remove the lock of an install.sh that did not complete"
    rm -rf "$LOCK"
    write_lock || fail "cannot write $LOCK"
  fi
  trap finish EXIT
  trap 'exit 1' HUP INT TERM
}

# With noclobber, only one process can make the file.
write_lock() { (set -o noclobber && echo "$$" > "$LOCK") 2>/dev/null; }

release_lock() { rm -f "$LOCK"; }

install_bridge() { # MODEL_DIR or empty
  local file
  for file in bin/grammarforge bin/grammarforge-launch bin/map-weights lib/libharper_c.dylib lib/libonnxruntime.dylib \
    share/settings.env share/gector/SHA256SUMS VERSION; do
    [ -f "$SOURCE/$file" ] || fail "$SOURCE has no $file; run install.sh from the extracted archive"
  done

  mkdir -p "$SUPPORT/versions" "$SUPPORT/models" "$SUPPORT/data" "$LOG_DIR"
  chmod 700 "$SUPPORT" "$LOG_DIR"
  take_lock
  if [ ! -f "$SUPPORT/settings.env" ]; then
    cp "$SOURCE/share/settings.env" "$SUPPORT/settings.env.partial"
    chmod 600 "$SUPPORT/settings.env.partial"
    mv "$SUPPORT/settings.env.partial" "$SUPPORT/settings.env"
  fi
  if [ -L "$SUPPORT/current" ]; then
    previous=$(basename "$(readlink "$SUPPORT/current")")
    [ -d "$SUPPORT/versions/$previous" ] || previous=
  fi

  install_model "$1"
  install_package
  make_mapped_model
  say "Start version $installed"
  if [ -f "$AGENT" ]; then
    cp "$AGENT" "$SUPPORT/agent.previous.plist"
  fi
  switched=1
  if has_login_session; then
    stop_agent
  fi
  : > "$LOG_DIR/launchd.log"
  use_version "$installed"
  write_agent
  start_and_check || exit 1
  switched=0
  rm -f "$SUPPORT/agent.previous.plist"
  remove_old_versions

  if has_login_session; then
    say "Version $installed is healthy at http://$(setting GF_REST_ADDR 127.0.0.1:8000)"
  else
    say "Version $installed is installed, and a short test was satisfactory."
    say "NOT ACTIVE NOW: no person is logged in at the screen. The bridge starts at the next login."
  fi
  say "Settings: $SUPPORT/settings.env"
  say "Data:     $SUPPORT/data"
  say "Logs:     $LOG_DIR"
}

uninstall_bridge() { # PURGE
  if [ ! -d "$SUPPORT" ]; then
    say "The bridge is not installed."
    return
  fi
  take_lock
  if has_login_session; then
    stop_agent
  fi
  rm -f "$AGENT"
  if [ "$1" = 1 ]; then
    rm -rf "$LOG_DIR"
    find "$SUPPORT" -mindepth 1 -maxdepth 1 ! -path "$LOCK" -exec rm -rf {} +
    release_lock
    rmdir "$SUPPORT"
    say "The bridge and its data are removed."
    return
  fi
  rm -rf "$SUPPORT/versions" "$SUPPORT/models" "$SUPPORT/current" "$SUPPORT/agent.previous.plist" "$LOG_DIR"
  say "The bridge is removed. These items stay: $SUPPORT/data and $SUPPORT/settings.env"
}

# Bash reads a script in parts. With one function, uninstall can delete this file while it runs.
main() {
  local model_dir='' purge=0 command=install
  if [ "${1:-}" = uninstall ]; then
    command=uninstall
    shift
  fi
  while [ "$#" -gt 0 ]; do
    case "$command $1" in
      'install --model-dir')
        [ "$#" -ge 2 ] || fail "--model-dir needs a directory"
        model_dir=$(cd "$2" && pwd -P) || fail "no directory $2"
        shift 2
        ;;
      'uninstall --purge')
        purge=1
        shift
        ;;
      *' -h' | *' --help')
        usage
        exit
        ;;
      *)
        usage >&2
        exit 2
        ;;
    esac
  done
  [ "$(uname -s)-$(uname -m)" = Darwin-arm64 ] || fail "a Mac with Apple Silicon is necessary"
  [ "$(sw_vers -productVersion | cut -d. -f1)" -ge 15 ] || fail "macOS 15 or newer is necessary"
  [ "$(id -u)" != 0 ] || fail "run this script as your usual user, without sudo"
  umask 077
  if [ "$command" = uninstall ]; then
    uninstall_bridge "$purge"
  else
    install_bridge "$model_dir"
  fi
  exit
}

main "$@"
