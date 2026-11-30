# Contributing

## Development setup

### Bridge (Go)

- Use the **Go 1.26.11** toolchain from `bridge/go.mod`.
- Install the native libraries before you run `task bridge:build`. See `bridge/Dockerfile` for the Harper build.
- Run `scripts/fetch-models.sh` for model and ONNX runtime assets. It does not build Harper.
- If the bridge image has the native libraries, run `scripts/fetch-models.sh --gector-only` to get the GECToR assets.
- `go` builds without CGo. `harper-cgo` tests the native code.

### Clients (TypeScript)

- Run `pnpm install` in the client directory.
- For Vencord and OpenCode development checks, also install dependencies in `clients/browser`.
- In `clients/browser`, run `pnpm exec wxt prepare` before the type check. This makes the `#imports` declarations.

### Eval harness (Python)

Follow the [eval setup instructions](../eval/README.md). Run `.venv/bin/python -m pytest` from `eval` for the unit tests.

## Gates

CI runs `changes` and `secrets` on each pull request. It uses path filters for Go, proto, Docker, client, and gate regression checks. See [the CI workflow](workflows/ci.yml) for the commands.

`harper-cgo` tests Rust, the Harper FFI, REST integration, and startup code. It also runs race tests and vet with `-tags ORT` for GECToR and bridge startup.
`gate-regressions` runs Python tests for eval and `ci-complete`. It also runs the shell tests for the script checks.
For `ci-complete` to succeed, `changes` and `secrets` must give `success`. Other checks must give `success`, or `skipped` with a `false` path filter.

Run `task bridge:test` locally for the full Go race and coverage checks. Run Python lint locally for eval changes.

### Golden eval

If a change touches the correction pipeline (fast path, escalation policy,
LLM prompt, repair chains, reject suppression, semantic verifier), run the
golden eval and the clean-FP eval, and put the results in the PR:

```bash
cd eval
.venv/bin/python run_eval.py http://127.0.0.1:8000
.venv/bin/python clean_eval.py http://127.0.0.1:8000 clean_corpus.jsonl
```

These results are a measurement, not a merge gate. LLM backends are not
deterministic, so one score is not proof of a regression. Compare the result
with a control run of the base branch on the same backend at the same time.

See `eval/README.md` for the complete protocol (CoNLL-14, BEA-19, JFLEG, clean-FP).

## Commits

**Conventional Commits are required.** The release automation (`release-please`)
parses the commit history for version bumps and changelog generation. Use one of:

```
feat: …       (minor bump)
fix: …        (patch bump)
docs: …       (no bump)
chore: …      (no bump)
refactor: …   (no bump)
test: …       (no bump)
ci: …         (no bump)
```

Breaking changes: append `!` after the type (`feat!: …`) or include
`BREAKING CHANGE:` in the body footer.

## Branch model

- Open pull requests against `dev`.
- The release workflow sets `master` to the release commit.
- Feature branches fork from and rebase onto `dev`.

## Hooks

Install lefthook (one-liner):

```bash
lefthook install
```

The pre-commit hook runs only `gitleaks protect --staged`. CI runs the lint, type, and test checks.
