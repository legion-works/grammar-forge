# GECToR model bundle (bridge fast path)

This directory holds the GECToR ONNX model, tokenizer, and configuration files for `internal/gector`. Git ignores the assets. The INT8 model is approximately 345 MB.

## Source

- **Model:** [`Meyssa/gector-large-2024`](https://huggingface.co/Meyssa/gector-large-2024/tree/93faea4b7a13a0384a37b10779a567dacea5ba41) supplies the GECToR-2024 INT8 ONNX model. The license is Apache-2.0.
  The upstream `id2label.json` file contains all 5002 tags.
  The fetch script adds `id2label` and `label2id` to `config.json` for Hugot.
- **Native libraries (`libonnxruntime.so`, `libtokenizers.a`):** the
  `hugot v0.7.5` release for linux-x64:
  <https://github.com/knights-analytics/hugot/releases/tag/v0.7.5>.
  Place them in `bridge/native/` (also gitignored).
- **Verb-form vocabulary:** The fetch script gets `verb-form-vocab.txt` from
  [grammarly/gector](https://github.com/grammarly/gector/blob/4ad259f25c6bb408a99788d468cd8958845e647e/data/verb-form-vocab.txt).
  The decoder uses this file for `$TRANSFORM_VERB_*` tags.
  Without this file, the decoder ignores these tags.

## Files (what to fetch)

| File | Source | Notes |
|---|---|---|
| `model.onnx` | `Meyssa/gector-large-2024` → `onnx/model_quantized.onnx` | INT8, ~345 MB; plain download |
| `config.json` | `Meyssa/gector-large-2024` | RoBERTa-large config. The script adds `id2label` and `label2id`. |
| `id2label.json` | `Meyssa/gector-large-2024` | The script uses this file to prepare `config.json`. |
| `tokenizer.json` | `Meyssa/gector-large-2024` | RoBERTa BPE tokenizer |
| `tokenizer_config.json` | `Meyssa/gector-large-2024` | Tokenizer settings |
| `vocab.json` | `Meyssa/gector-large-2024` | RoBERTa BPE vocabulary |
| `merges.txt` | `Meyssa/gector-large-2024` | RoBERTa BPE merge rules |
| `special_tokens_map.json` | `Meyssa/gector-large-2024` | Special-token ids |
| `verb-form-vocab.txt` | `grammarly/gector` | ~4.4 MB. The decoder uses this file for verb-form transforms. |

## CI / Docker fetch

Install `python3` or `jq` before you run the fetch script.
To get the GECToR bundle for the Docker smoke test, run this command from the repository root:

```bash
./scripts/fetch-models.sh --gector-only
```

In CI, `harper-cgo` uses `--gector-ci` to fetch and check the model with `scripts/gector-ci.sha256`. It uses `--ort-native-only` for the native libraries.

## Test in development

The model tests use `GF_GECTOR_MODEL_DIR`, with `../../models/gector` as the default. If `model.onnx` is missing, `CI=true` makes this a test failure. Local runs can skip the tests. Run this command from `bridge/`:

```bash
CGO_ENABLED=1 CGO_LDFLAGS="-L$PWD/native" \
  GF_ORT_LIB_DIR="$PWD/native" LD_LIBRARY_PATH="$PWD/native" \
  go test -tags ORT -v ./internal/gector/
```

## Gitignore + native libs note

Only `README.md` is in Git.
On Linux x64, run `scripts/fetch-models.sh --ort-native-only` from the repository root to get the ONNX Runtime and tokenizer libraries. Docker builds get their own native libraries.
