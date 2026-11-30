# GrammarForge eval

These tests measure the bridge `/correct` pipeline.

## Advisory suggestions

Add `--advisory` to `run_eval.py`, `conll14_eval.py`, `bea19_eval.py`,
`clean_eval.py`, or `typo_eval.py` to request advisory suggestions.
The scorers do not apply suggestions with `applyable: false`.
The clean-text report counts advisory underlines as flags, also in the casual subset.
Give the typo scorer a bridge URL and a JSONL file with `typo_text`,
`changed_word`, and a character span in `offset`.

CoNLL and BEA report `spelling spans underlined N/total` with `--advisory`.
Use `--spelling-detection` to get the same metric without an advisory request.
CoNLL and BEA use ERRANT `R:SPELL` spans from the reconstructed gold text for annotator 0.
Count each gold span one time if a suggestion overlaps it. Insertions at the span boundaries also count.
The detection count does not change the F0.5 score.

For correction pipeline changes, report the full cold golden and clean-text false-positive results in the pull request. Include a control run from the base branch on the same backend at the same time. Change only the settings that the test measures. Record each revision, backend, model, flag set, and dialect. These results are for review, not merge checks.

## 1. Golden set (`golden.jsonl`)

125 hand-built, reviewed cases (`{id, cat, input, golden}`), one minimal correction
each, across 16 categories (sva, tense, article, plural, homophone, spelling, caps,
punct, prep, pronoun, negation, confusable, wordorder, multi, unicode, **clean**). The
20 `clean` cases are over-correction bait (code snippets, accented text, uncountable
"less water", `data suggest`) — the tool must leave them **unchanged**.

> A high score on these cases does not prove accuracy on other text. Use JFLEG to measure a different corpus.

```bash
# 1. bring up the stack (or a local bridge) on a URL, then:
python3 eval/run_eval.py http://127.0.0.1:8000          # -> eval/results.json + report
eval/.venv/bin/python eval/errant_score.py              # ERRANT span-level P/R/F0.5

# custom cases file (writes <stem>.results.json next to it):
python3 eval/run_eval.py http://127.0.0.1:8000 path/to/cases.jsonl
```

`run_eval.py` reports exact-match per category + false-positive / under- / over-correction
/ invalid-span breakdowns. `errant_score.py` is the canonical span-level metric (F0.5,
precision-weighted) over `results.json`.

### Cold-run procedure

Use an isolated bridge with no feedback and an empty user dictionary. Do not clear live data. Start a new backend for each run to remove prompt-cache effects. A cold start does not make the model deterministic.

For an isolated GPU run, download the model assets as in the [quickstart](../README.md#quickstart). Save this example as `compose.eval.yml` in the repository root. Use Docker Compose 2.24.4 or newer for `!override`.

```yaml
services:
  bridge:
    image: grammarforge-bridge:${COMPOSE_PROJECT_NAME}
    ports: !override
      - "127.0.0.1:8001:8000"
    volumes:
      - type: bind
        source: ./data/eval-${COMPOSE_PROJECT_NAME}
        target: /data
        bind:
          create_host_path: false
```

Use a new project name and an empty data directory for each run. Set `GF_UID` and `GF_GID` as in [Bridge data ownership](../README.md#bridge-data-ownership). Stop the first stack before you start the second.

```bash
mkdir -p ./data/eval-gf-eval-candidate
docker compose -p gf-eval-candidate -f docker-compose.yml -f compose.eval.yml up -d --build --wait
python3 eval/run_eval.py http://127.0.0.1:8001
python3 eval/clean_eval.py http://127.0.0.1:8001 eval/clean_corpus.jsonl --out eval/clean_corpus.runs.json
docker compose -p gf-eval-candidate -f docker-compose.yml -f compose.eval.yml down
```

Save the candidate results before you run the control. The scripts can overwrite their output files. From the base checkout, run the commands again with the same override. Replace `gf-eval-candidate` in the directory and project names.

A prior prompt change gave good results on a 20-case probe. The full golden result decreased from 119 to 117. Use the full 125 cases in the report.

**Committed baseline (`results.json`): 125/125** (ERRANT span-level F0.5 1.000)
with the default `gemma-4-E4B-it-qat-Q4_K_XL` chat path. The two former
deterministic model-side failures are now closed by the **LLM over-edit repair
chain** (`internal/correction/overedit.go`, `GF_OVEREDIT_FILTER`, default on),
which deterministically reverts the offending output classes BEFORE the diff:
- `91` (caps) — the model rewrote "Paris in France" → "Paris, France," (an
  idiom-level over-edit beyond the minimal capitalization fix); the
  proper-noun comma-restore rule reverts the restructure, keeping the caps.
- `118` (clean) — the model "fixed" correct proximity agreement
  ("Neither the manager nor the employees were" → "was"); the
  proximity-agreement rule reverts the flip.

Compare missed cases with the same-time control before you attribute a difference to the patch.

The historical baseline was 119/125. Harper's merged dictionary changed fast-path edits and routing. The next baseline was 123/125. The repair chain increased the recorded score to 125/125.

## 2. JFLEG held-out (`jfleg_eval.py`) — generalization signal

[JFLEG](https://github.com/keisks/jfleg) (Napoles et al. 2017) is an independent fluency
GEC benchmark: 754 dev sentences, 4 human references each, scored with **GLEU** (its native
multi-reference metric). It measures performance on a different corpus. This is a **directional measurement, not a merge check** (human inter-annotator
GLEU on JFLEG is ~0.62).

The data is **gitignored** (CC BY-NC-SA corpus text — not committed to this public repo).
Regenerate it locally:

```bash
# fetch the dev split (src + 4 refs) and build eval/jfleg_dev.jsonl
mkdir -p /tmp/jfleg
for f in dev.src dev.ref0 dev.ref1 dev.ref2 dev.ref3; do
  curl -fL -o /tmp/jfleg/$f "https://raw.githubusercontent.com/keisks/jfleg/master/dev/$f"
done
python3 - <<'PY'
import json
from pathlib import Path
d = Path("/tmp/jfleg")
src = d.joinpath("dev.src").read_text().splitlines()
refs = [d.joinpath(f"dev.ref{i}").read_text().splitlines() for i in range(4)]
with open("eval/jfleg_dev.jsonl", "w") as f:
    for i, s in enumerate(src):
        f.write(json.dumps({"id": i, "input": s.strip(),
                            "refs": [r[i].strip() for r in refs]}) + "\n")
print("wrote eval/jfleg_dev.jsonl", len(src), "sentences")
PY

# then score (the GLEU impl is a faithful Py3 port of Napoles' canonical gleu.py):
eval/.venv/bin/python eval/jfleg_eval.py http://127.0.0.1:8000        # full 754
eval/.venv/bin/python eval/jfleg_eval.py http://127.0.0.1:8000 100    # quick: first 100
eval/.venv/bin/python eval/jfleg_eval.py http://127.0.0.1:8000 --runs 3  # mean+/-stdev across 3 full passes
```

**Every run now persists evidence to `eval/jfleg_results.json`** (this was previously
the one benchmark that never left a committed-friendly artifact — a live run's number
only ever existed in a terminal scrollback). Each run's entry carries corpus GLEU (mean
+/- reference-choice std, from the canonical multi-reference procedure), a 95%
**bootstrap CI** (sentence-resampling — the complementary "how much would this vary with
a different sample of 754 sentences" uncertainty), and latency percentiles (p50/p95/p99).
`--runs N` runs the full corpus N times. It reports the mean, standard deviation, minimum, and maximum GLEU across runs. The bootstrap interval for one run measures variation across sentences, not across runs.

## 3. Standard academic benchmarks — comparable F0.5 (`conll14_eval.py`, `bea19_eval.py`)

CoNLL-2014 uses the benchmark's M² scorer. BEA-2019-dev uses ERRANT with regenerated references by default. Do not compare that BEA result directly with the published leaderboard.

The July 11, 2026 cold baseline measured CoNLL F0.5 of 60.78 and BEA-dev F0.5 of 42.51 (§9). These are historical measurements, not scores for the current checkout.

```bash
bash eval/get_benchmarks.sh                                   # one-time: download data + m2scorer (gitignored)
eval/.venv/bin/python eval/conll14_eval.py http://127.0.0.1:8000        # CoNLL-2014-test (m2scorer)
eval/.venv/bin/python eval/bea19_eval.py  http://127.0.0.1:8000        # BEA-2019-dev (ERRANT)
eval/.venv/bin/python eval/conll14_eval.py http://127.0.0.1:8000 50    # quick: first 50 sentences
```

Run them with **`eval/.venv/bin/python`** (they need `nltk` + `errant`). The corpora live under
`eval/benchmarks/` and are **gitignored** (NUS NUCLE / Cambridge W&I+LOCNESS are
non-redistributable) — regenerate with `get_benchmarks.sh`.

**Tokenization is the #1 foot-gun, and it is OPPOSITE per benchmark:**
- **CoNLL-2014** gold is PTB/NLTK-tokenized (`risk ?`, `disease .`). The bridge's `/correct`
  output de-tokenizes punctuation, so `conll14_eval.py` re-tokenizes the hypothesis with
  `nltk.word_tokenize` before m2scorer. **This is the headline, exact-comparable number.**
- **BEA-2019-dev** is scored by ERRANT (`errant_parallel` → `errant_compare`) on detokenized
  natural source.

### The BEA-19 instrument fix (2026-07-10)

The prior BEA-dev F0.5 (14.53) scored an errant-3.0.2-annotated hypothesis against the
OFFICIAL gold m2, which was built upstream with `errant==2.0.0` (Python ≤3.6, uninstallable
in this 3.13 venv). Comparing edits from two different errant versions isn't a like-for-like
diff — 2.0.0 and 3.0.2 tokenize/classify some spans differently, so semantically-identical
edits land in different `(start, end, c_str)` buckets and score as spurious FP/FN. That's
why 14.53 was flagged an **uncalibrated instrument**, not a real BEA standing.

Three options were evaluated:
- **(a) Re-annotate both sides with the installed errant.** The gold m2's own edit lines
  still carry the raw corrections, so the gold CORRECTED TEXT is recoverable by applying
  them to the tokenized source (`lib_m2.read_m2_annotated`). Re-running `errant_parallel` on
  `(source, reconstructed-gold-correction)` — the SAME binary/version used for the
  hypothesis — produces a reference m2 through an IDENTICAL annotation pipeline.
- **(b) Pin `errant==2.0.0` in a dedicated venv.** Rejected: needs Python ≤3.6, can't coexist
  with the nltk/spaCy 3.13 venv CoNLL-14 already depends on, and would cost the owner a
  second interpreter just for one script — not turnkey.
- **(c) Both behind a flag.** **Implemented.** Regeneration (a) is the default (it's the
  actual fix); `--legacy-gold` reproduces the OLD cross-version behavior for continuity with
  the historical 14.53 datapoint, clearly labeled non-comparable in its own output.

```bash
eval/.venv/bin/python eval/bea19_eval.py http://127.0.0.1:8000                 # regenerated-reference (default, FIXED)
eval/.venv/bin/python eval/bea19_eval.py http://127.0.0.1:8000 --legacy-gold   # old cross-version behavior (historical only)
```

Net effect: the default-mode number is now an apples-to-apples ERRANT diff (same annotator
version both sides) — a TRUSTWORTHY directional/diagnostic number instead of a discredited
one. It is still not bit-comparable to the published BEA leaderboard (which used errant
2.0.0 end to end) — CoNLL-2014 (m2scorer) remains the headline, exact-comparable number.

### ERRANT per-error-type breakdown (both benchmarks)

Both `conll14_eval.py` and `bea19_eval.py` now print AND persist a per-error-type P/R/F0.5
table (ERRANT's own operation+type codes — `M:DET`, `R:VERB:TENSE`, `U:PREP`, ...), sorted
by gold-edit count. Neither m2scorer nor `errant_compare` breaks this out on their own — this
shows which error types lower CoNLL recall.
Mirrors `errant_score.py`'s existing per-category (golden-set `cat` tag) structure, bucketing
by ERRANT type instead; see `lib_errant_types.py`. For CoNLL-14, the gold CORRECTED TEXT is
reconstructed from the M2's own edit lines the same way as the BEA fix, then re-annotated
with errant — a secondary diagnostic diff, independent of (and not replacing) the m2scorer
headline number.

### Latency + persisted results

Every bridge call in both scripts is timed (`time.perf_counter`); p50/p95/p99/mean are
printed and persisted. Both scripts now write a results file (previously they only printed to
stdout): `eval/benchmarks/conll14/conll14_results.json` and
`eval/benchmarks/bea19/bea19_results.json`, each carrying `{p, r, f05, latency,
by_error_type, ...}`.

The June 9, 2026 CoNLL run recorded F0.5 of 60.86 (precision 65.00, recall 48.50). The legacy BEA score of 14.53 used different ERRANT versions for hypotheses and references.

## ERRANT / benchmark venv setup (`.venv`, gitignored)

```bash
cd eval && uv venv && uv pip install errant "click<8.2" nltk pytest ruff && \
  .venv/bin/python -m spacy download en_core_web_sm && \
  .venv/bin/python -c "import nltk; nltk.download('punkt'); nltk.download('punkt_tab')"
```

The `click<8.2` pin is required (typer dropped the click shim spaCy's `download` CLI uses).
`nltk` (+ `punkt`/`punkt_tab`) is needed for CoNLL PTB tokenization; `pytest`/`ruff` run the
harness unit tests + lint. `jfleg_eval.py` needs no extra deps (pure stdlib).

## 4. Clean-text FP eval

Every sentence in `clean_corpus.jsonl` is known-clean; any suggestion is a false
positive (deliberately STRICTER than run_eval.py's applied-text-differs check —
a suggestion on clean text is a user-visible underline even when applying it is
a no-op; do not "align" the two definitions). Regenerate the corpus with
`build_clean_corpus.py` after golden changes.

    python3 clean_eval.py http://127.0.0.1:8001 clean_corpus.jsonl

The corpus has four registers: `golden`, `casual`, `technical`, and `british`. The report identifies the source of each false positive (`harper`, `gector`, or `llm`).
The historical baseline in `clean_baseline.json` uses `GF_HARPER_DIALECT=british`. Use the same dialect when you compare results. See §12 for a two-dialect report.

**Variance across runs (`--runs N`):** LLM sampling is stochastic, so a single run's
fp_rate has no error bars. `--runs N` repeats the full corpus N times and reports mean
+/- stdev and min/max. If you set `--max-fp-rate`, the script checks the mean against that local limit.
The script saves each run to `--out`. The default path is `<corpus_stem>.runs.json` in the current directory.

    python3 clean_eval.py http://127.0.0.1:8001 clean_corpus.jsonl --runs 5 --max-fp-rate 12

## 5. Semantic verifier calibration (Phase C, Task C4)

The post-LLM semantic verifier (`internal/semverify`, MiniLM
`sentence-transformers/all-MiniLM-L6-v2`) was a candidate Phase C gate — a
universal cosine threshold on the LLM rewrite vs. the original that would
discard catastrophic rewrites before diffing. A threshold study was run
before any operator enable.

**Verdict (commit `9a379ca` calibration): NO SAFE THRESHOLD.**

- 125 golden `(input, golden)` pairs + 34 LLM over-edit fixtures (extracted
  from `bridge/internal/correction/overedit_test.go`) were embedded with
  MiniLM and cosine-scored.
- Distribution summary (numbers from the Go reference; Python reference
  agrees to ≤1e-6 per pair, see `verifier_equivalence_diff.json`):

  |             | min  | p5  | p95  | max  |
  | ----------- | ---- | --- | ---- | ---- |
  | golden      | 0.5664 | 0.8083 | 1.0000 | 1.0000 |
  | over-edit   | 0.6264 | 0.6264 | 1.0000 | 1.0000 |

  **Separation (min_golden − max_overedit) = −0.4336** — inverted. Many
  over-edits (contraction expansions, casing single-letter flips, comma
  restores) are **semantically identical** to the original at the embedding
  level, so a universal threshold can never reject them without also
  discarding legitimate corrections that happen to score low (e.g. golden
  case 55's heavily-rewritten input scores 0.5664, below many over-edits).

- The verifier interface, wiring, and probe remain in the tree (gated to
  `cgo && ORT`, off by default); the operator action to enable any
  threshold remains blocked until either (a) a per-rule threshold (only
  fires on the rewrite-classes that *do* drop cosine — singular-they,
  modal-have) replaces the universal gate, or (b) a paired-feature classifier
  is added (out of scope).

### Reproducing the study

```bash
# Python reference (sentence-transformers). Caches under eval/.huggingface_cache/,
# Run from the repository root.
(cd eval && HF_HOME="$PWD/.huggingface_cache" HF_HUB_CACHE="$PWD/.huggingface_cache/hub" \
    .venv/bin/python3 verifier_calibration.py golden.jsonl overedit_fixtures.jsonl)

# Go probe (hugot) — runs the same pair set via the real bridge build.
docker build -t grammarforge-bridge:dev bridge/
docker run --rm \
  -v "$PWD/eval:/eval" -v "$PWD/bridge/models/minilm:/models/minilm" \
  --entrypoint /bin/sh grammarforge-bridge:dev \
  -c '/usr/local/bin/semverify-probe /models/minilm /eval/overedit_fixtures.jsonl \
      /eval/golden.jsonl > /eval/semverify_probe_scores.tsv'

# Cross-check the two and re-emit the ground-truth verdict (Go numbers).
(cd eval && .venv/bin/python3 verifier_equivalence_check.py)
```

Output artifacts (committed):
- `verifier_calibration_scores.json` — Python per-pair cosines + summary
- `semverify_probe_scores.tsv` — Go per-pair cosines (`id<TAB>cosine`)
- `verifier_equivalence_diff.json` — merged per-pair |python−go| + verdict + Go-only threshold re-study
- `overedit_fixtures.jsonl` — the 34 fixture pairs extracted from `overedit_test.go`

## 6. Trusted-category escalation routing (Phase B, Task B2)

`GF_ESCALATION_TRUSTED_CATEGORIES` extends `GF_SKIP_LLM_FOR_SPELLING_ONLY` to other categories. The trusted set must contain all fast-edit categories. Sentence length and the confidence floor apply. Grammar cannot be a trusted category. An empty token, `grammar`, or an unknown category makes `ParseTrustedCategories` reject the full setting.

The default trust set is empty. In the June 10, 2026 study, the cold golden result decreased from 123/125 to 116/125 with the spelling-only skip. Harper can give high confidence to incorrect edits such as `buyed` → `bayed`.

To measure a candidate set, use the isolated stack in §1. Set `GF_ESCALATION_TRUSTED_CATEGORIES` in `services.bridge.environment` for the candidate. Compare against the same revision with the flag off to measure the flag alone. For a pull request, also report the base-branch control.

## 7. Calibrated escalation

`GF_ESCALATION_CALIBRATED` controls routing. `GF_CONFIDENCE_CALIBRATION` controls display. The two settings can use one shared calibrator. `ShouldEscalate` uses calibration only for non-trusted sets in the `EscalateOnFastEdit` branch. To skip the LLM, all edits must be non-grammar with calibrated confidence at or above `MinConfidence`.

The default is `GF_ESCALATION_CALIBRATED=false`. Measure the effect in an isolated stack before you change a deployment.

### (a) Signal counts for routing

The calibrator reports `ok=false` when a model and category group has fewer accepted and rejected signals than `GF_CALIBRATION_MIN_SAMPLES` (default 10). Thus, its result cannot bypass escalation. To test calibrated routing, supply the same controlled feedback to the candidate and control. List groups with fewer than 10 signals:

```bash
curl -fsS http://127.0.0.1:8001/stats | jq '.signal_rates[]? | select(.accepted + .rejected < 10)'
```

An empty result does not prove that a group has sufficient signals. Groups missing from `signal_rates` have no accepted or rejected signals.

### (b) Candidate and control

Use the Compose example in §1. Add `GF_ESCALATION_CALIBRATED: "true"` in `services.bridge.environment` for the candidate. The study used American English for golden and British English with the spelling guard for clean text. Use the same dialect and guard settings for each candidate and its control.

### (c) Rollback

Rollback changes only the configuration.

1. Set `GF_ESCALATION_CALIBRATED=false` in the deployment configuration.
2. Recreate the bridge container to apply the change.
3. Run the eval again with the flag off. Compare the results with the flag-off control. An exact-match count alone does not prove the route changed.

## 8. Optional local thresholds (`GF_GATE=1`)

`run_all.sh` reports results and exits 0 by default. With `GF_GATE=1`, all
requested steps must give a `"pass"` result.

- The golden step runs with `--require-exact`. The clean step sets
  `--max-fp-rate` from `clean_baseline.json`. Multiply `fp_rate` by 100 and
  round to one digit after the decimal point. Then add two percentage points.
  The current limit is 13.6% (11.6% plus two percentage points).
- Each run has a different log directory in `eval/logs/run_all/`.
  `lib_summary.py` reads these logs and writes `eval/run_all_summary.json`.
  The file contains the scores and one of four gate states for each step:
  - `"pass"`: exit 0 with correct metrics and case counts.
  - `"fail"`: the golden or clean score was not in the permitted range.
  - `"skipped"`: the script did not start the step because of missing data or a flag.
  - `"error"`: no status, an error exit, a request error, or missing or
    invalid metrics or case counts.

The summary lists the requested steps and explicit opt-outs. `GF_SKIP_RESTART=1`
removes restart from the list. `GF_SKIP_BENCHMARKS=1` removes CoNLL and BEA.
Other skips cause a gate failure. This includes a missing corpus.
Report mode and gate mode count the steps that started and the requests that
the script tried.
The request count includes errors. An error does not supply a measurement.

Calibration uses golden results from the same run. To gate calibration on its
own, make a marker file before the golden run. Give the file to calibration
with `--fresh-after`. Missing measurements or empty input cause a gate failure.

```bash
GF_GATE=1 GF_SKIP_RESTART=1 eval/run_all.sh http://127.0.0.1:8001
```

`eval/lib_summary.py` applies the optional local thresholds. `eval/test_run_all_summary.py` tests them. These thresholds do not set pull request policy.
In CI, `gate-regressions` runs the eval tests without a live model. It does not run `eval/run_all.sh` against a live bridge.

**Dialect/threshold pairing caveat:** the in-suite clean step gates against
the 13.6% ceiling derived from `clean_baseline.json`, which was measured
under `GF_HARPER_DIALECT=british` (+ the dialect spelling guard) — but
`run_all.sh` runs clean against whatever dialect the target bridge is
configured with. On an american-configured bridge (the golden/benchmark
config) the clean step reads high (~16% observed 2026-07-11) and can fail
the gate spuriously; that is a threshold-pairing artifact, not a
regression. To compare with the historical clean-text threshold, run §4 against a bridge with the same British settings.

## 9. Recall measurement matrix

This Phase 3 study ran on July 11, 2026 at bridge commit `ead7995`. It used American English unless noted. Each run used a cold backend. Each candidate used one flag.

The study used these criteria, not pull request gates:

- Golden exact matches: 125/125.
- British clean-text false-positive rate: 13.6% maximum.
- CoNLL F0.5: 60.63 minimum, or JFLEG GLEU: 0.4180 minimum.
- Golden p50: 150 ms maximum for context and multiple passes. The study did not apply this limit to N-best.

| Metric | run0 (all off) | `GF_LLM_SENTENCE_CONTEXT` | `GF_GECTOR_PASSES=2` | `GF_LLM_NBEST=3` |
|---|---|---|---|---|
| Golden (american) | 125/125 | 125/125 | 125/125 | **123/125 ✗** |
| CoNLL-14 F0.5 (P/R) | 60.78 (64.84/48.59) | 60.78 (64.84/48.59) | 60.82 (64.88/48.65) | 60.56 (64.59/48.46) |
| BEA-19 F0.5 | 42.51 | 42.51 | 42.35 | (timeout) |
| JFLEG GLEU | — | 0.4107 | (timeout) | (timeout) |
| Clean-FP british | — | 11.6% ✓ | 11.6% ✓ | 11.0% ✓ |
| Golden p50 | 95.8ms | 108.4ms ✓ | **152.8ms ✗** | **250.0ms ✗** |

**Verdicts (code defaults did NOT flip — Global Constraints):**

- **`GF_LLM_SENTENCE_CONTEXT` — eligible for operator enable; benefit
  unmeasured-by-design on current instruments.** Passes every criterion
  (golden ✓, clean ✓, CoNLL 60.78 ≥ 60.63 ✓, p50 108.4ms ≤ 150ms ✓). CAVEAT:
  the measured quality delta is ZERO because every instrument (golden,
  CoNLL, JFLEG, clean corpus) is single-sentence — the ±1-context path never
  activates, so this matrix proves no-regression + the latency cost
  (+12.6ms p50), NOT a gain. Any real gain would only show on
  multi-sentence live text.
- **`GF_GECTOR_PASSES=2` — stays OFF: cost without measurable gain.** Fails
  the p50 ceiling (152.8ms > 150ms) with a noise-level quality delta
  (+0.04 CoNLL F0.5, −0.16 BEA-19).
- **`GF_LLM_NBEST=3` — refuted for enablement (negative result, recorded
  per the plan's abort path).** REAL majority-vote regression on golden:
  confusable `#106` (discrete→discreet) and `#107` (Whose→Who's,
  complement→compliment) are correctly fixed by the single-sample
  temperature-0 path but voted away in the merge — 2 of 3 temperature-0.3
  samples miss them and the majority kills the fix. Also p50 250ms. The
  code stays merged-but-dark.

Run notes: (1) run0's CoNLL 60.78 vs the plan's pinned 60.53 baseline is
llama.cpp cold-restart GPU nondeterminism (known noise band), not drift —
same build, flags off. (2) The `GF_GATE=1` exit-1s on the context/gector2
runs came from the in-suite AMERICAN clean run tripping the british-derived
13.6% threshold (see the dialect note in §8) — the canonical british
clean-FP re-runs all passed. The nbest3 run's gate failure was the real
golden regression.

## 10. Per-rule over-edit study

Follow-up to §5's REFUTED global verifier study: instead of one universal
cosine threshold over ALL golden/over-edit pairs, this studies a **per-rule**
gate ("revert only when `cos(original, corrected) >= t_R`"), conditioned on
the pairs each rule actually **fires** on — its own 34 tagged
`overedit_fixtures.jsonl` positives (the over-edit it exists to revert; high
cosine expected) versus the golden `(input, golden)` pairs it would ALSO
fire on per `bridge/cmd/overedit-fired` (cases where reverting would mangle
a legitimate correction; low cosine expected, this is the pattern's false
positive risk). The deterministic pick is `t_R = min(eligible)` over
positives at least 0.05 above the worst fired-golden cosine (never a
midpoint — see `overedit_rule_study.py`'s `decide_threshold` docstring for
why a midpoint silently breaks the margin invariant).

**Real-data verdict (2026-07-11, golden.jsonl x 6 rules):**

```
rule                             verdict     threshold   margin positives fired_golden
--------------------------------------------------------------------------------------
proximity_agreement_flip         not_needed          -        -         3            0
proper_noun_comma_restructure    not_needed          -        -         2            0
mid_word_case_flip               not_needed          -        -         3            0
contraction_expansion            not_needed          -        -        12            0
singular_they                    not_needed          -        -         5            0
modal_perfect_addition           not_needed          -        -         9            0

unknown_fixtures (excluded from grouping): 0
```

`bridge/cmd/overedit-fired ../eval/golden.jsonl` found **zero** (rule, case)
pairs across all 125 golden cases and all six rules: none of the six
repair functions' existing string-level safety discriminators (the "Guard
A/B", clause-final, verbatim-in-original checks documented in
`overedit.go`) ever fire on a legitimate golden correction. Per the study's
decision rule, zero fired-golden pairs means the pattern alone is already
precise on every measured case — a cosine gate has nothing to add, so all
six rules verdict `not_needed` rather than `usable`/`refuted`.

This is the **un-refuted PER-RULE variant** of the §5 global study — §5's
refutation (no single universal threshold separates over-edits from golden
corrections) still stands; per-rule conditioning doesn't overturn it, it
sidesteps it: the six rules' own text-level guards are precise enough
on the current 125-case golden set that no verifier-cosine gate is needed
on top of them.

**Artifacts (committed):**
- `overedit_fixtures.jsonl` — the same 34 fixture pairs from §5, now each
  tagged `"rule": "<id>"` (traced to source in `overedit_test.go`; 0 rows
  tagged `"unknown"`).
- `overedit_fired.tsv` — `bridge/cmd/overedit-fired`'s output: `caseID<TAB>ruleID`
  for every (rule, golden case) pair where the rule fires on the LEGITIMATE
  correction (currently empty — 0 bytes).
- `overedit_rule_thresholds.json` — the full per-rule verdict object
  (`overedit_rule_study.py`'s output): `{generated, probe, rules: {<id>:
  {verdict, threshold, margin, positives, fired_golden}}, unknown_fixtures}`.

**Verdict meanings:**
- `usable` — a safe per-rule cosine gate exists (`threshold`/`margin` set);
  could back `GF_OVEREDIT_LEARNED_GATE` (Task 11) if a rule ever needs one.
- `not_needed` — the rule's own text-level discriminator never fires on a
  legitimate correction in the measured set; a cosine gate would add
  complexity with no safety benefit. **All six rules currently verdict
  this.**
- `refuted` — the rule fires on legitimate corrections AND no cosine
  threshold separates them cleanly (too few eligible positives clear the
  0.05 margin above the worst fired-golden case) — the rule's text-level
  guards would need tightening; a cosine gate cannot safely paper over it.

Reproduce:

```bash
(cd bridge && CGO_ENABLED=0 go run ./cmd/overedit-fired ../eval/golden.jsonl > ../eval/overedit_fired.tsv)
(cd eval && .venv/bin/python overedit_rule_study.py)
```

## 11. Confidence calibration (`calibration_eval.py`)

`calibration_eval.py` reads `results.json` without a bridge. It groups per-edit confidence into 10-point buckets by default. It reports Expected Calibration Error (ECE), the weighted mean difference between confidence and the fraction of correct edits. If the result file has no edit records, use `--per-case`.

```bash
python3 eval/calibration_eval.py eval/results.json
```

The script writes `eval/calibration_results.json`. With `--per-case`, a 125/125 result has no misses. Its ECE does not tell you if confidence can distinguish correct edits from incorrect edits on other text.

## 12. Dialect matrix (`dialect_matrix.py`)

Replaces the "never compare FP numbers across dialect envs" footgun (§4) with a script
that runs golden + clean-text-FP against BOTH an american-configured and a
british-configured bridge deployment in ONE invocation, reporting them side by side:

```bash
python3 eval/dialect_matrix.py http://127.0.0.1:8000 http://127.0.0.1:8001 \
    eval/golden.jsonl eval/clean_corpus.jsonl
```

Start one isolated bridge for each dialect (see §1). Use a different project name and host port for each. The script prints one table
with a column per dialect (golden pass-rate, clean FP-rate, per-category golden pass-rate,
p50 latency) and persists the full detail to `eval/dialect_matrix_results.json`. This
script cannot be run live in an environment with no bridge — its test suite
(`test_dialect_matrix.py`) mocks the bridge call to verify the two-dialect wiring and
report formatting; the actual dialect comparison needs a live run against two bridge
deployments.

## 13. Turnkey re-run (`run_all.sh`)

The suite runs golden, clean text, CoNLL, BEA, JFLEG, and calibration in that order. Set up an isolated bridge first (§1). The script does not isolate the signal log or dictionary.

```bash
GF_SKIP_RESTART=1 eval/run_all.sh http://127.0.0.1:8001
```

- Cold-restarts the LLM backend (`docker compose restart llamacpp && sleep 25`) unless
  `GF_SKIP_RESTART=1` (e.g. the caller already restarted, or the bridge isn't a local
  docker-compose deployment).
- Records the time and checkout revision. It adds `-dirty` if `bridge/` has uncommitted changes. This does not identify the revision on a remote server.
- Uses `python3` if `eval/.venv/bin/python` is missing or not executable.
- Steps continue after a failure. The script marks missing corpora as skipped.
  Run `get_benchmarks.sh` for CoNLL and BEA. See §2 for the JFLEG corpus.
- Prints a status table for each step (`ok` / `fail(rc=N)` / `skipped`). The
  script writes the timestamp, bridge commit, bridge URL, scores, and gate states
  to `eval/run_all_summary.json`. See §8 for the gate states. The summary lists
  these output files:
  `results.json`, `results.latency.json`, `clean_corpus.runs.json`,
  `benchmarks/conll14/conll14_results.json`, `benchmarks/bea19/bea19_results.json`,
  `jfleg_results.json`, `calibration_results.json`.
- Set `GF_GATE=1` to use the gate (§8).

`test_run_all_summary.py` uses a fake bridge to test the summary and request counts.
Use an isolated deployment to test the bridge and Docker together.
