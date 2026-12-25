#!/usr/bin/env bash
# Provision GrammarForge model assets that are plain downloads:
#   - slow-path GGUF (Gemma-4-E4B QAT)         -> models/llm/
#   - hugot native libs (libonnxruntime, etc.) -> bridge/native/
#   - GECToR model + support files + verb-form vocab -> bridge/models/gector/
#   - MiniLM semantic-verifier model + tokenizer     -> bridge/models/minilm/
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LLM_DIR="$ROOT/models/llm"
NATIVE_DIR="$ROOT/bridge/native"
GECTOR_DIR="$ROOT/bridge/models/gector"
MINILM_DIR="$ROOT/bridge/models/minilm"
HUGOT_VER="v0.7.5"
ORT_LINUX_AMD64_SHA256="5bd5bedf736fc501692435d0ec4f6e8b2bdf48cd30af8e6d00d61b3ddc9a7ab8"
TOKENIZERS_LINUX_AMD64_SHA256="e6862b31745bb7d07980fcee70e49cd3b4318097609180f5d2d3fb394f305d50"
GGUF_REPO="unsloth/gemma-4-E4B-it-qat-GGUF"
GGUF_FILE="gemma-4-E4B-it-qat-UD-Q4_K_XL.gguf"
# Meyssa/gector-large-2024 = Grammarly GECToR-2024, RoBERTa-large, Apache-2.0.
# Pre-exported INT8 ONNX — plain download, no Optimum/custom-export step.
GECTOR_REVISION="93faea4b7a13a0384a37b10779a567dacea5ba41"
GECTOR_REPO="https://huggingface.co/Meyssa/gector-large-2024/resolve/$GECTOR_REVISION"
GECTOR_SUPPORT_FILES=(config.json id2label.json tokenizer.json tokenizer_config.json vocab.json merges.txt special_tokens_map.json)
GECTOR_VERB_VOCAB_URL="https://raw.githubusercontent.com/grammarly/gector/4ad259f25c6bb408a99788d468cd8958845e647e/data/verb-form-vocab.txt"
# sentence-transformers/all-MiniLM-L6-v2 = 6-layer 22M-param MiniLM, Apache-2.0.
# HF ships a plain FP32 ONNX export at onnx/model.onnx — ~90 MB. hugot's
# feature-extraction pipeline mean-pools and L2-normalizes the output, so the
# exported graph is enough; no quantize step is performed here.
MINILM_REPO="https://huggingface.co/sentence-transformers/all-MiniLM-L6-v2/resolve/main"

# Hugot reads the maps from config.json. The upstream model stores them in id2label.json.
merge_gector_config() {
  local config="$GECTOR_DIR/config.json" labels="$GECTOR_DIR/id2label.json"
  if command -v python3 >/dev/null 2>&1; then
    python3 - "$config" "$labels" <<'PY'
import json
import sys
from pathlib import Path

config_path, labels_path = map(Path, sys.argv[1:])
config = json.loads(config_path.read_text(encoding="utf-8"))
if "id2label" not in config:
    labels = json.loads(labels_path.read_text(encoding="utf-8"))
    config["id2label"] = labels
    config["label2id"] = {label: int(index) for index, label in labels.items()}
    partial_path = config_path.with_suffix(".json.partial")
    partial_path.write_text(json.dumps(config, indent=2) + "\n", encoding="utf-8")
    partial_path.replace(config_path)
PY
  elif command -v jq >/dev/null 2>&1; then
    if jq -e 'has("id2label")' "$config" >/dev/null; then
      return
    fi
    jq --slurpfile labels "$labels" '
      .id2label = $labels[0] |
      .label2id = (.id2label | to_entries | map({key: .value, value: (.key | tonumber)}) | from_entries)
    ' "$config" > "$config.partial"
    mv "$config.partial" "$config"
  else
    echo "GECToR config needs python3 or jq. Install one and run this script again." >&2
    return 1
  fi
}

# The macOS installer has no copy of this repository. The archive gives it this list.
list_gector_sources() {
  local f
  printf 'model.onnx %s\n' "$GECTOR_REPO/onnx/model_quantized.onnx"
  for f in "${GECTOR_SUPPORT_FILES[@]}"; do
    printf '%s %s\n' "$f" "$GECTOR_REPO/$f"
  done
  printf 'verb-form-vocab.txt %s\n' "$GECTOR_VERB_VOCAB_URL"
}

fetch_gector_support_files() {
  local f
  mkdir -p "$GECTOR_DIR"
  for f in "$@"; do
    if [ ! -f "$GECTOR_DIR/$f" ]; then
      curl -fL --retry 5 -o "$GECTOR_DIR/$f.partial" "$GECTOR_REPO/$f"
      mv "$GECTOR_DIR/$f.partial" "$GECTOR_DIR/$f"
    fi
  done
  merge_gector_config
}

fetch_gector() {
  mkdir -p "$GECTOR_DIR"

  echo "==> GECToR model.onnx (~345 MB, INT8)"
  if [ ! -f "$GECTOR_DIR/model.onnx" ]; then
    curl -fL --retry 5 -C - -o "$GECTOR_DIR/model.onnx.partial" \
      "$GECTOR_REPO/onnx/model_quantized.onnx"
    mv "$GECTOR_DIR/model.onnx.partial" "$GECTOR_DIR/model.onnx"
  fi

  echo "==> GECToR support files"
  fetch_gector_support_files "${GECTOR_SUPPORT_FILES[@]}"

  echo "==> GECToR verb-form vocabulary"
  if [ ! -f "$GECTOR_DIR/verb-form-vocab.txt" ]; then
    curl -fL --retry 5 -o "$GECTOR_DIR/verb-form-vocab.txt.partial" "$GECTOR_VERB_VOCAB_URL"
    mv "$GECTOR_DIR/verb-form-vocab.txt.partial" "$GECTOR_DIR/verb-form-vocab.txt"
  fi
}

verify_gector_ci() (
  local check=(sha256sum --strict)
  # The sha256sum command of macOS does not have the --strict option.
  if [[ $(uname -s) == Darwin ]]; then
    check=(shasum -a 256 --strict)
  fi
  cd "$GECTOR_DIR" && "${check[@]}" -c "$ROOT/scripts/gector-ci.sha256"
)

fetch_gector_ci() {
  local GECTOR_DIR="$ROOT/.cache/grammarforge/gector"
  if [[ -e $GECTOR_DIR || -L $GECTOR_DIR ]]; then
    if verify_gector_ci; then
      return
    fi
    echo "GECToR cache did not pass verification; fetching fresh files" >&2
    rm -rf -- "$GECTOR_DIR"
  fi
  fetch_gector
  verify_gector_ci
}

fetch_ort_native() {
  local release="https://github.com/knights-analytics/hugot/releases/download/$HUGOT_VER"
  local ort="$NATIVE_DIR/libonnxruntime.so" tokenizers="$NATIVE_DIR/libtokenizers.a"
  mkdir -p "$NATIVE_DIR"

  if [[ ${1:-} == fresh || ! -f $ort || ! -f $tokenizers ]]; then
    curl -fsSL --retry 5 -o "$ort.partial" "$release/libonnxruntime-linux-x64.so"
    curl -fsSL --retry 5 -o "$tokenizers.partial" "$release/libtokenizers.a"
    printf '%s  %s\n' "$ORT_LINUX_AMD64_SHA256" "$ort.partial" \
      "$TOKENIZERS_LINUX_AMD64_SHA256" "$tokenizers.partial" | sha256sum -c -
    mv "$ort.partial" "$ort"
    mv "$tokenizers.partial" "$tokenizers"
  fi

  # Go rejects LLVM bitcode in CGo archives. The native object code is sufficient.
  local archive_sections llvm_section='[[:space:]]\.llvm(bc|cmd)([[:space:]]|$)'
  if ! archive_sections=$(objdump -h "$tokenizers"); then
    echo "Cannot inspect $tokenizers" >&2
    return 1
  fi
  if [[ $archive_sections =~ $llvm_section ]]; then
    objcopy --remove-section=.llvmbc --remove-section=.llvmcmd \
      "$tokenizers" "$tokenizers.partial"
    mv "$tokenizers.partial" "$tokenizers"
  fi
}

case "${1:-}" in
  --gector-only) fetch_gector; exit ;;
  --gector-ci) fetch_gector_ci; exit ;;
  --gector-config) fetch_gector_support_files config.json id2label.json; exit ;;
  --gector-sources) list_gector_sources; exit ;;
  --gector-revision) printf '%s\n' "$GECTOR_REVISION"; exit ;;
  --ort-native-only) fetch_ort_native fresh; exit ;;
  '') ;;
  *) echo "Usage: $0 [--gector-only|--gector-ci|--gector-config|--gector-sources|--gector-revision|--ort-native-only]" >&2; exit 2 ;;
esac

mkdir -p "$LLM_DIR" "$NATIVE_DIR" "$GECTOR_DIR" "$MINILM_DIR"

echo "==> [1/7] Slow-path GGUF ($GGUF_FILE, ~4.2 GB)"
if [ -f "$LLM_DIR/$GGUF_FILE" ]; then
  echo "    present, skipping (delete to re-fetch)"
else
  # Download to a .partial file (resumable) and move into place only on success,
  # so an interrupted download never leaves a corrupt file that the next run skips.
  curl -fL --retry 5 -C - -o "$LLM_DIR/$GGUF_FILE.partial" \
    "https://huggingface.co/$GGUF_REPO/resolve/main/$GGUF_FILE"
  mv "$LLM_DIR/$GGUF_FILE.partial" "$LLM_DIR/$GGUF_FILE"
fi

echo "==> [2/7] hugot native libs ($HUGOT_VER)"
fetch_ort_native

echo "==> [3–5/7] GECToR assets"
fetch_gector

echo "==> [6/7] MiniLM model.onnx (~90 MB, FP32, resumable)"
if [ -f "$MINILM_DIR/model.onnx" ]; then
  echo "    present, skipping (delete to re-fetch)"
else
  # HF source is onnx/model.onnx; save as model.onnx so hugot's auto-detect
  # finds it as the sole .onnx file in the directory (multiple .onnx files
  # without an explicit OnnxFilename error in hugot.LoadModel).
  curl -fL --retry 5 -C - -o "$MINILM_DIR/model.onnx.partial" \
    "$MINILM_REPO/onnx/model.onnx"
  mv "$MINILM_DIR/model.onnx.partial" "$MINILM_DIR/model.onnx"
fi

echo "==> [7/7] MiniLM tokenizer + config"
for f in tokenizer.json config.json vocab.txt special_tokens_map.json; do
  if [ -f "$MINILM_DIR/$f" ]; then
    echo "    $f — present, skipping"
    continue
  fi
  echo "    $f"
  curl -fL --retry 5 -o "$MINILM_DIR/$f" "$MINILM_REPO/$f"
done

echo "==> fetch-models.sh done."
