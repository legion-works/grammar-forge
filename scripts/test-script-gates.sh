#!/usr/bin/env bash
set -euo pipefail

scripts=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
work_dir=$(mktemp -d "${TMPDIR:-/tmp}/gf-script-gates.XXXXXXXX")
trap 'rm -rf -- "$work_dir"' EXIT
mkdir -p "$work_dir/bin" "$work_dir/scripts"
cp "$scripts/fetch-models.sh" "$work_dir/scripts/"
for tool in mkdir id grep python3 dirname mv timeout; do
  ln -s "$(command -v "$tool")" "$work_dir/bin/$tool"
done

cat >"$work_dir/bin/docker" <<'EOF'
#!/bin/sh
[ "$1" = compose ] || exit 70
case "$2" in
  logs) [ "$E2E_SCENARIO" != timeout ] && printf 'server is listening\n'; exit 0 ;;
  up|down) exit 0 ;;
  *) exit 70 ;;
esac
EOF
cat >"$work_dir/bin/curl" <<'EOF'
#!/bin/sh
case "$*" in
  */health*|*/stats*) printf '{}\n' ;;
  */v2/languages*)
    [ "$E2E_SCENARIO" != lt-timeout ] || exit 22
    printf '[]\n' ;;
  */correct*)
    if [ "$E2E_SCENARIO" = invalid ]; then
      printf '{"score":88,"suggestions":"not a list"}\n'
    else
      printf '{"original":"She go to the store yesterday and buyed some apple.","score":88,"suggestions":[{"span":{"start":4,"end":6},"replacement":"went","model":"gector"}]}\n'
    fi ;;
  */v2/check*) printf '{"matches":[{"rule":{"id":"GF_GECTOR"}}]}\n' ;;
  *) exit 70 ;;
esac
EOF
printf '#!/bin/sh\nprintf "1\\n2\\n"\n' >"$work_dir/bin/seq"
printf '#!/bin/sh\nexit 0\n' >"$work_dir/bin/sleep"
cat >"$work_dir/bin/objdump" <<'EOF'
#!/bin/sh
case "$ARCHIVE_SCENARIO" in
  error) printf 'corrupt archive\n' >&2; exit 1 ;;
  clean) printf '  1 .text\n' ;;
  bitcode) printf '  1 .llvmbc\n' ;;
  *) exit 70 ;;
esac
EOF
cat >"$work_dir/bin/objcopy" <<'EOF'
#!/bin/sh
[ "$1" = --remove-section=.llvmbc ] && [ "$2" = --remove-section=.llvmcmd ] || exit 70
printf 'normalized\n' > "$4"
EOF
chmod +x "$work_dir/bin/"{docker,curl,seq,sleep,objdump,objcopy}

cd "$work_dir"
mkdir -p models/llm bridge/{native,models/gector,models/minilm}
touch models/llm/gemma-4-E4B-it-qat-UD-Q4_K_XL.gguf bridge/native/libonnxruntime.so
archive=bridge/native/libtokenizers.a
printf 'original\n' > "$archive"
touch bridge/models/gector/{model.onnx,id2label.json,tokenizer.json,tokenizer_config.json,vocab.json,merges.txt,special_tokens_map.json,verb-form-vocab.txt}
printf '{"id2label":{}}\n' >bridge/models/gector/config.json
touch bridge/models/minilm/{model.onnx,tokenizer.json,config.json,vocab.txt,special_tokens_map.json}

failed=0
check() {
  local name=$1 expected_status=$2 expected_text=$3 output status=0
  shift 3
  output=$(PATH="$work_dir/bin" E2E_SCENARIO="$name" ARCHIVE_SCENARIO="$name" /bin/bash "$@" 2>&1) || status=$?
  if [[ $status != "$expected_status" || $output != *"$expected_text"* ]]; then
    printf 'FAIL: %s (exit %s, expected %s; need %s)\n%s\n' "$name" "$status" "$expected_status" "$expected_text" "$output" >&2
    failed=1
  else
    printf 'PASS: %s\n' "$name"
  fi
}

check timeout 1 'Timed out waiting for llama.cpp' "$scripts/e2e.sh"
check invalid 1 'Invalid /correct response' "$scripts/e2e.sh"
check ready 0 'E2E OK:' "$scripts/e2e.sh"
check lt-timeout 1 'Timed out waiting for LanguageTool' "$scripts/e2e.sh"
check error 1 'Cannot inspect' scripts/fetch-models.sh
check clean 0 'fetch-models.sh done' scripts/fetch-models.sh
[[ $(<"$archive") == original ]] || exit 1
check bitcode 0 'fetch-models.sh done' scripts/fetch-models.sh
[[ $(<"$archive") == normalized ]] || exit 1
exit "$failed"
