## What / why

<!-- Brief description of the change and the problem it solves. -->

## Gates

- [ ] Bridge: golangci-lint + `go test -race -cover ./...`
- [ ] Browser: oxlint + tsc + vitest
- [ ] Vencord: oxlint + tsc + vitest
- [ ] OpenCode: oxlint + tsc + vitest
- [ ] Eval: ruff + pytest

## Breaking changes

- [ ] No
- [ ] Yes (describe below)

## Eval results

If this PR touches the correction pipeline (fast path, escalation, LLM prompt,
repair chains, reject suppression, semantic verifier), give the results. They
are a measurement, not a merge gate:

- Golden eval (`python eval/run_eval.py`): __/125, base-branch control at the same time: __/125
- Clean-FP rate (`python eval/clean_eval.py`): __%, base-branch control: __%
