#!/usr/bin/env bash
# Provision GrammarForge model assets that are plain downloads:
#   - slow-path GGUF (Gemma-4-E4B QAT)         -> models/llm/
#   - hugot native libs (libonnxruntime, etc.) -> bridge/native/
#   - GECToR model + support files + verb-form vocab -> bridge/models/gector/
#   - MiniLM semantic-verifier model + tokenizer     -> bridge/models/minilm/
# All assets are plain downloads — no custom export or quantize step required.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LLM_DIR="$ROOT/models/llm"
NATIVE_DIR="$ROOT/bridge/native"
GECTOR_DIR="$ROOT/bridge/models/gector"
MINILM_DIR="$ROOT/bridge/models/minilm"
HUGOT_VER="v0.7.5"
GGUF_REPO="unsloth/gemma-4-E4B-it-qat-GGUF"
GGUF_FILE="gemma-4-E4B-it-qat-UD-Q4_K_XL.gguf"
# Meyssa/gector-large-2024 = Grammarly GECToR-2024, RoBERTa-large, Apache-2.0.
# Pre-exported INT8 ONNX — plain download, no Optimum/custom-export step.
# Labels are in config.json id2label (5002 entries); no separate labels.json.
GECTOR_REPO="https://huggingface.co/Meyssa/gector-large-2024/resolve/main"
# sentence-transformers/all-MiniLM-L6-v2 = 6-layer 22M-param MiniLM, Apache-2.0.
# HF ships a plain FP32 ONNX export at onnx/model.onnx — ~90 MB. hugot's
# feature-extraction pipeline mean-pools and L2-normalizes the output, so the
# exported graph is enough; no quantize step is performed here.
MINILM_REPO="https://huggingface.co/sentence-transformers/all-MiniLM-L6-v2/resolve/main"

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
# Assets are plain files (not tarballs) — mirror the Dockerfile's install exactly.
# libonnxruntime-linux-x64.so is renamed to libonnxruntime.so.
if [ -f "$NATIVE_DIR/libonnxruntime.so" ] && [ -f "$NATIVE_DIR/libtokenizers.a" ]; then
  echo "    present, skipping (delete to re-fetch)"
else
  echo "    libonnxruntime-linux-x64.so → libonnxruntime.so"
  curl -fL --retry 5 -o "$NATIVE_DIR/libonnxruntime-linux-x64.so" \
    "https://github.com/knights-analytics/hugot/releases/download/$HUGOT_VER/libonnxruntime-linux-x64.so"
  mv "$NATIVE_DIR/libonnxruntime-linux-x64.so" "$NATIVE_DIR/libonnxruntime.so"

  echo "    libtokenizers.a"
  curl -fL --retry 5 -o "$NATIVE_DIR/libtokenizers.a" \
    "https://github.com/knights-analytics/hugot/releases/download/$HUGOT_VER/libtokenizers.a"
fi
# Go 1.26.11 and later refuse CGo archives that contain LLVM bitcode. The
# archive also contains native object code, which is sufficient for the link.
# This step also runs for an archive that is already present, but it changes
# the archive only when the archive contains these sections.
if objdump -h "$NATIVE_DIR/libtokenizers.a" | grep -E '\.llvm(bc|cmd)' >/dev/null; then
  objcopy --remove-section=.llvmbc --remove-section=.llvmcmd \
    "$NATIVE_DIR/libtokenizers.a" "$NATIVE_DIR/libtokenizers.a.partial"
  mv "$NATIVE_DIR/libtokenizers.a.partial" "$NATIVE_DIR/libtokenizers.a"
fi

echo "==> [3/7] GECToR model.onnx (~345 MB, INT8, resumable)"
if [ -f "$GECTOR_DIR/model.onnx" ]; then
  echo "    present, skipping (delete to re-fetch)"
else
  # Source path on HuggingFace is onnx/model_quantized.onnx; save as model.onnx.
  curl -fL --retry 5 -C - -o "$GECTOR_DIR/model.onnx.partial" \
    "$GECTOR_REPO/onnx/model_quantized.onnx"
  mv "$GECTOR_DIR/model.onnx.partial" "$GECTOR_DIR/model.onnx"
fi

echo "==> [4/7] GECToR support files (tokenizer/config JSONs)"
for f in config.json tokenizer.json tokenizer_config.json vocab.json merges.txt special_tokens_map.json; do
  if [ -f "$GECTOR_DIR/$f" ]; then
    echo "    $f — present, skipping"
    continue
  fi
  echo "    $f"
  curl -fL --retry 5 -o "$GECTOR_DIR/$f" "$GECTOR_REPO/$f"
done

echo "==> [5/7] verb-form vocabulary"
# verb-form-vocab.txt is fetched from grammarly/gector — identical $TRANSFORM_VERB_* tags.
if [ -f "$GECTOR_DIR/verb-form-vocab.txt" ]; then
  echo "    present, skipping"
else
  curl -fL --retry 5 -o "$GECTOR_DIR/verb-form-vocab.txt" \
    "https://raw.githubusercontent.com/grammarly/gector/master/data/verb-form-vocab.txt"
fi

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
