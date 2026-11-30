# MiniLM semantic-verifier model bundle

This directory holds the MiniLM ONNX model and tokenizer for `internal/semverify`. Git ignores the assets. The FP32 ONNX model is approximately 90 MB.

## Source

- **Model:** [`sentence-transformers/all-MiniLM-L6-v2`](https://huggingface.co/sentence-transformers/all-MiniLM-L6-v2)
  — 6-layer 22M-param MiniLM, **Apache-2.0** license. HF ships a plain FP32
  ONNX export at `onnx/model.onnx`. hugot's feature-extraction pipeline
  mean-pools and L2-normalizes the output, so the exported graph is enough
  — no quantize step required here.
- **Native libraries** (`libonnxruntime.so`, `libtokenizers.a`): the
  `hugot v0.7.5` release for linux-x64:
  <https://github.com/knights-analytics/hugot/releases/tag/v0.7.5>.
  Place them in `bridge/native/` (also gitignored).

## Files (what to fetch)

| File | Source | Notes |
|---|---|---|
| `model.onnx` | `sentence-transformers/all-MiniLM-L6-v2` → `onnx/model.onnx` | FP32, ~90 MB; plain download |
| `tokenizer.json` | same | HuggingFace fast tokenizer |
| `config.json` | same | MiniLM config |
| `vocab.txt` | same | WordPiece vocabulary |
| `special_tokens_map.json` | same | Special-token ids |

## CI / Docker fetch

The Docker build gets the native libraries and copies the contents of `bridge/models/`. In CI, `harper-cgo` does not fetch MiniLM. To get MiniLM for a local verifier run, run this command from the repository root:

```bash
./scripts/fetch-models.sh
```

## Calibration study

The study in [Eval](../../../eval/README.md#5-semantic-verifier-calibration-phase-c-task-c4) found no safe threshold for all rewrites. The verifier is off by default. The Go probe `semverify-probe` and the Python script measure cosine similarity on the same input pairs.

## Gitignore + native libs note

All model weight files (`*.onnx`, `*.gguf`, `vocab.json`, `merges.txt`,
`tokenizer*.json`, `config.json`, `verb-form-vocab.txt`) are gitignored via
the root `.gitignore`. Only this `README.md` is tracked. Native libs
(`bridge/native/`) are similarly gitignored — fetch via `scripts/fetch-models.sh`.
