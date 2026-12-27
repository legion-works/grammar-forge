# Codebase Structure

## Directory Layout

```
grammar-forge/
├── bridge/                 # Go bridge: REST + gRPC + native LT-compat /v2/check + fast-path models
├── clients/
│   ├── browser/            # WXT MV3 browser extension (Chrome + Firefox)
│   ├── opencode/           # OpenCode TUI plugin (solid-js + @opentui/solid)
│   └── vencord/            # Vencord userplugin targeting Discord composer
├── config/                 # server.properties + remote-rules.json
├── eval/                   # Python golden + CoNLL-14 + BEA-19 + JFLEG benchmark harness
├── tests/perf/             # Browser-side performance harness
├── scripts/                # e2e.sh + fetch-models.sh + smoke-bridge-image.sh
├── adapters/               # Phase-3 LoRA adapters (gitignored)
├── data/                   # corrections.db + user-dict.txt (gitignored, user text)
├── models/llm/             # LLM GGUF weights (gitignored)
├── ngrams/                 # Optional LT n-gram dataset (gitignored, ~16 GB)
├── .opencode/              # Maintainer design docs (specs/, plans/, skills/, agents/, notes/) — gitignored
├── .github/workflows/      # CI jobs, ci-complete, and release workflows
├── AGENTS.md               # Repo-wide agent instructions + per-service conventions
├── README.md
├── LICENSE
├── docker-compose.yml      # Bridge + llama.cpp (+ optional languagetool profile)
├── Taskfile.yml            # Root Taskfile; fans out to bridge/Taskfile.yml
├── .env.example            # Placeholder env (no secrets); real .env is gitignored
├── .editorconfig           # Tabs for Go, 2-sp YAML/JSON, 4-sp Python/TS
├── .yamllint               # YAML lint config
├── .dclintrc               # docker-compose lint config
└── lefthook.yml            # Pre-commit: gitleaks on staged changes only
```

## Directory Purposes

**`bridge/`:**
- The REST listener uses port 8000 for `/v2/check` and other routes. The LanguageTool `RemoteRule` uses gRPC on port 8082. Harper and GECToR run in the bridge. See [Architecture](ARCHITECTURE.md) for model settings and pipeline steps.
- Source: `cmd/` and `internal/`. Native libraries: `native/`. Model assets: `bridge/models/gector/` and `bridge/models/minilm/`. The release workflow builds images for `linux/amd64` and `linux/arm64`.
- Build and schema files: `Taskfile.yml`, `Dockerfile`, `go.mod`, `go.sum`, `proto/`, `buf.gen.yaml`, and `buf.yaml`.
- Key directories: `cmd/grammarforge`, `cmd/semverify-probe`, `cmd/overedit-fired`, `internal/correction`, `internal/restserver`, `internal/ltcompat`, `internal/ltgrpc`, and `proto`. See [Key File Locations](#key-file-locations) for individual files.

**`bridge/internal/correction/`:**
- Purpose: Transport-agnostic correction core (the single source of truth for the pipeline).
- `service.go` runs the fast-path engines in parallel. It shares work between concurrent requests and has two N-best paths. `routing.go` contains the trusted-category and calibrated routing logic. `interfaces.go` contains `NBestLLMClient`.
- `overedit.go` contains the named repair rules. `cache_metrics.go` reports rule counts and cache metrics. `calibration.go` contains the shared calibrator. `nbest.go` merges edits by strict majority.

**`bridge/cmd/grammarforge/`:**
- Purpose: Binary entry + fast-path build-tag split.
- `main.go` sets context, confidence calibration, N-best sampling, retries, and circuit breakers. `fastpath_ort.go` makes the native engines and calls `SetPasses`. It also makes the optional verifier. `fastpath_stub.go` has no native engines or verifier.

**`bridge/cmd/semverify-probe/`:**
- Purpose: Standalone probe binary (`//go:build cgo && ORT`) that runs the in-process MiniLM verifier against fixture + golden pairs and emits `id<TAB>cosine` TSV. Used by `eval/verifier_equivalence_check.py` to validate Python (`sentence-transformers`) ↔ Go (`hugot` ONNX backend) agreement within ~0.02 per pair.
- Contains: `main.go` (entry, pair loader, TSV emitter), `doc.go` (usage).

**`bridge/cmd/overedit-fired/`:**
- This pure-Go probe has no build tags. It tests each golden case against `DefaultNamedOverEditRules` in registry order. The threshold study uses its `caseID<TAB>ruleID` records as negatives.
- Contains: `main.go` (entry, golden loader, emitter).

**`bridge/proto/`:**
- Purpose: Source `.proto` for the gRPC `MLServer` (LanguageTool's `RemoteRule`).
- Contains: `ml_server.proto`. Generated Go bindings land in `bridge/internal/ltgrpc/pb/` via `buf generate`.

**`bridge/native/`:**
- Local CGo builds use native libraries in this directory. Git ignores the binaries. Docker builds get their own libraries.
- `harper-c/Cargo.toml` pins the Git revision of `harper-core` 3.3.0. `bridge/internal/harperffi/harper.go` sets the default rule list before it applies the environment overrides.

**`bridge/licenses/`:**
- Contains: `LGPL-2.1.txt`, the licence of the Afrikaans word list, and `afrikaans_lexicon-NOTICE.txt`, its copyright notice from `THIRD_PARTY_NOTICES.md`. The Docker image contains the two files. The macOS package contains the licence and `THIRD_PARTY_NOTICES.md`.

**`bridge/scripts/`:**
- Purpose: Bridge-side helper scripts.
- Contains: `fetch-thesaurus.sh` (downloads Moby Thesaurus II), `build-dialect-lexicon.sh` (build-time-only maintainer script — downloads `varcon-2020.12.07.tar.gz` with a pinned SHA-256, verifies-before-extracts, filters VarCon's A/B-tagged cluster lines into the sorted `american<TAB>british` TSV at `bridge/internal/correction/dialect_lexicon_british.txt`; the runtime path never fetches VarCon at runtime or inside the Docker build), `build-afrikaans-lexicon.sh` (maintainer script that makes `bridge/internal/correction/afrikaans_lexicon.txt` from pinned files of LibreOffice and Harper).

**`clients/browser/`:**
- Purpose: WXT MV3 browser extension. Single content-script orchestrator (`src/entrypoints/content/index.ts`) wires `input → api → overlay → signal`.
- `src/entrypoints/` contains the WXT entry points. `src/background/` receives messages and sends bridge requests. `src/messaging/schema.ts` contains message shapes.
- `src/lib/legion-tokens.ts` contains shared color constants. `src/storage/settings-core.ts` has shared settings without extension APIs. The synonym overlay accepts `clearRect` so Vencord can keep the composer toolbar clear.
- Key files: `src/entrypoints/content/index.ts`, `src/entrypoints/background.ts`, `src/background/bridge-relay.ts`, `src/background/bridge-transport.ts`, `src/background/message-listener.ts`, `src/api/client.ts`, `src/overlay/popover.ts`, `src/overlay/panel.ts`, `src/overlay/rephrase-card.ts`, `src/overlay/synonyms.ts`, `src/input/observer.ts`, `src/input/paste-guard.ts`, `src/lib/pipeline.ts`, `src/signal/queue.ts`, `src/storage/settings.ts`.

**`clients/opencode/`:**
- The OpenCode 2 plugin shows composer underlines and a suggestion footer. No host patch is necessary.
- Key files: `src/oc2-entry.ts`, `src/oc2-setup.ts`, `src/composer-adapter.ts`, `src/oc2-status.ts`, `src/orchestrator.ts`, and `src/paste-mask.ts`.
- `scripts/build.mjs` writes the installable plugin to `dist/`.

**`clients/vencord/`:**
- Purpose: Vencord userplugin targeting Discord composer. Built and synced to a local Vencord checkout.
- Contains: `src/index.ts` (plugin entry + settings), `src/orchestrator.ts` (selection-toolbar clearance — the synonyms popover must clear the floating B/I/U toolbar above the composer; the orchestrator extends the composer rect upward by `SELECTION_TOOLBAR_CLEARANCE_PX` (56px) and passes it as the optional `clearRect` so the popover clears both the word AND the host chrome; split rephrase/synonyms control + debounced selectionchange path mirror the browser client), `src/chatbar.ts` + `src/chatbar-tooltip.ts` + `src/chatbar-badge.ts` (chat-bar button with hover pill + corrections panel + pure badge-state derivation `count` / `pip` / `clean` / paused-hidden, exported so the unit test can exercise the fast-check pip without spinning up React/Vencord), `src/composer.ts`, `src/dictionary.ts`, `src/rephrase.ts`, `src/settings.ts`, `src/debug-log.ts`, `src/legion-palette.ts` (re-exports the dark-theme constants from `clients/browser/src/lib/legion-tokens.ts` under their historical names — single source of truth for category/band/confidence hex values), `types/vencord/shims.d.ts`, `scripts/build.mjs`, `scripts/sync-to-vencord.mjs`, `dist/` (built artefact, gitignored), `README.md`.
- Key files: `src/index.ts`, `src/orchestrator.ts`, `src/chatbar.ts`, `src/composer.ts`, `src/rephrase.ts`.

**`config/`:**
- Purpose: Bridge config files.
- Contains: `server.properties` (LT server config — only consumed by the optional real-LT compose profile), `remote-rules.json` (the `remoteRulesFile` JSON that points the optional LT container at the bridge's gRPC `RemoteRule`).

**`eval/`:**
- The Python harness measures correction results. Report full cold golden and clean-text results with a same-time base-branch control on the same backend. These results are for review, not merge checks.
- `run_eval.py` uses `golden.jsonl` and accepts `--require-exact`. `clean_eval.py` uses `clean_corpus.jsonl` and accepts `--max-fp-rate`. `clean_eval.py` and `jfleg_eval.py` accept `--runs`.
- `get_benchmarks.sh` downloads CoNLL and BEA data. `lib_summary.py` collects results from `run_all.sh`. Set `GF_GATE=1` to apply local thresholds.
- `calibration_eval.py` writes a source-relative path in `calibration_results.json`. `lib_edit_match.py` compares edit shapes.
- `verifier_calibration.py` and `verifier_equivalence_check.py` compare MiniLM scores. `overedit_rule_study.py` compares positive fixture scores with negatives from `overedit_fired.tsv`. See [Architecture](ARCHITECTURE.md#layers) for the threshold formula.
- See [the eval instructions](eval/README.md) for commands and result files.

**`tests/perf/`:**
- Purpose: Browser-side performance harness (NOT unit tests — vitest unit tests are co-located with source).
- Contains: `harness-wired.test.ts`, `profile-harness.ts`, `profile-harness.html`, `capture.mjs`, `README.md`, `last-run.json`.

**`scripts/`:**
- Purpose: Repo-root helper scripts.
- `e2e.sh` checks the stack on a GPU host. `fetch-models.sh` puts GECToR and MiniLM assets in `bridge/models/` and LLM weights in `models/llm/`.
- `fetch-models.sh --gector-only` downloads only the GECToR bundle. The full fetch removes LLVM bitcode sections from `libtokenizers.a` only if the archive contains them. Go 1.26.11 rejects these sections in CGo archives.
- `build-macos-bridge.sh` builds the native macOS archive. `macos-install.sh` is its `install.sh`, and `macos-launch.sh` is the program that launchd starts. `test-macos-bridge.sh` tests the archive on a CI runner.
- `smoke-bridge-image.sh` starts the bridge without an LLM. It checks `/health` and looks for a GECToR suggestion in the `/correct` response.

**`.opencode/`:**
- Purpose: Maintainer design docs, plans, skills, agents, notes. Gitignored — local to each maintainer checkout; never committed.
- Contains: `specs/` (authoritative spec drafts + spike writeups, e.g. `SPEC.md`, `2026-06-10-llm-bakeoff-4b-spike.md`, `2026-06-10-merge-not-replace-spike.md`, `2026-06-15-client-redesign/`, `2026-06-23-design-update/`), `plans/`, `skills/`, `agents/`, `notes/`, `magic-context/`, `node_modules/` (OpenCode's own plugin SDK — not project code), `package.json`, `package-lock.json`.

**`.github/workflows/`:**
- Purpose: CI configuration.
- `ci.yml` runs `changes` and `secrets` for all pull requests. `ci-complete` checks that each gives `success`. It accepts `skipped` only for a check with a `false` path filter.
- `macos-bridge` builds and tests the native macOS archive. `ci-complete` does not wait for it, because Mac runners are slow. Read its result before a release.
- For Go changes, `go` checks the non-CGo build. `harper-cgo` tests Harper, its REST integration, and startup code. It also runs the GECToR and startup tests with `-tags ORT`.
- `gate-regressions` tests the eval, script, and CI checks when their path filter is `true`. It does not run a live model eval.
- `release-artifacts.yml` runs the smoke test for each bridge image on its native runner. The workflow makes the multi-architecture manifest only after the two native runners report success.

## Key File Locations

**Entry Points:**
- `bridge/cmd/grammarforge/main.go`: Bridge binary — load config, wire dependencies, start gRPC + REST.
- `bridge/cmd/semverify-probe/main.go`: MiniLM probe binary — runs the in-process verifier against fixture + golden pairs and emits TSV for Python↔Go equivalence checking.
- `bridge/cmd/overedit-fired/main.go`: Tag-FREE per-rule firing binary — enumerates `DefaultNamedOverEditRules()` against `golden.jsonl` and emits `caseID<TAB>ruleID` TSV for `eval/overedit_rule_study.py`.
- `clients/browser/src/entrypoints/content/index.ts`: Browser content-script orchestrator (wiring only; logic lives in lower layers).
- `clients/browser/src/entrypoints/background.ts`: Browser background service worker (explicit message router and bridge request relay).
- `clients/vencord/src/index.ts`: Vencord plugin entry + settings.
- `clients/opencode/src/oc2-entry.ts`: OpenCode 2 plugin entry. `oc2-setup.ts` registers the footer slot.

**Configuration:**
- `bridge/internal/config/config.go`: Bridge env loader (`FromOS`).
- Use `services.bridge.environment` in a Compose override to change the bridge settings.
- `config/server.properties`: LT server config (optional real-LT compose profile only).
- `config/remote-rules.json`: `remoteRulesFile` JSON (optional real-LT compose profile only).
- `clients/browser/wxt.config.ts`: WXT config (build sha + iso time injected as `__GF_BUILD_SHA__` / `__GF_BUILD_TIME__`).
- `docker-compose.yml`: Bridge + llama.cpp (+ optional `languagetool` profile).

**Core Logic:**
- `bridge/internal/correction/service.go`: Runs the pipeline and shares work at sentence and whole-text levels. Contains `tryNBestEscalation`, `tryNBestLLMOnly`, and the settings methods.
- `bridge/internal/correction/routing.go`: Contains `EscalationPolicy`, trusted-category and calibrated routing, and `mergeSuggestions`.
- `bridge/internal/correction/types.go`: Contains domain types and `IsTrustableCategory`. Grammar is not a trusted category. `interfaces.go` contains `NBestLLMClient`.
- `bridge/internal/correction/segment.go`: Finds sentence boundaries. `neighborContext` supplies adjacent text when `GF_LLM_SENTENCE_CONTEXT` is on.
- `bridge/internal/correction/diff.go`: LLM output → `Suggestion`s.
- `bridge/internal/correction/overedit.go`: `DefaultNamedOverEditRules` lists six rules with stable IDs. `SetOverEditRules` creates a counter for each rule position.
- `bridge/internal/correction/article.go`: Deterministic a/an article fix (`GF_ARTICLE_FIX`).
- `bridge/internal/correction/irregular_plural.go`: Harper irregular-plural possessive misfire repair (`GF_IRREGULAR_PLURAL_FIX`).
- `bridge/internal/correction/capitalization.go`: Removes incorrect mid-sentence capitalizations (`GF_CAPITALIZATION_FIX`).
- `bridge/internal/correction/gector_confidence_filter.go`: Hides GECToR suggestions below `GF_GECTOR_MIN_CONFIDENCE` before the merge.
- `bridge/internal/correction/chat_filters.go`: Removes selected chat and code edits before overlap resolution (`GF_FASTPATH_CHAT_FILTERS`).
- `bridge/internal/correction/paired_capitalization.go`: Pairs an eligible GECToR capitalization with a punctuation edit in the response (`GF_FASTPATH_PAIRED_CAPITALIZATION`).
- `bridge/internal/correction/fast_path_spelling_filter.go`: Tests Harper spelling suggestions for ambiguity. `GF_FASTPATH_SPELL_RANKING` can remove them from the fast path.
- `bridge/internal/correction/spelling_noise_filter.go`: Hides Harper `SpellCheck` and GECToR suggestions for an unfinished last word (`GF_FASTPATH_SKIP_UNFINISHED_WORD`). Hides `SpellCheck` suggestions for non-prose words (`GF_FASTPATH_SKIP_NON_PROSE_SPELLING`). Hides `SpellCheck` suggestions for unknown names (`GF_FASTPATH_SKIP_NAME_SPELLING`).
- `bridge/internal/correction/afrikaans.go`: Finds sentences in Afrikaans, which the service does not check (`GF_AFRIKAANS_SENTENCES`). `afrikaans_words.txt` contains the word groups.
- `bridge/internal/correction/afrikaans_lexicon.go`: Looks for words in `afrikaans_lexicon.txt` (149,000 words), for sentences that the small list does not identify. The bridge searches the embedded text and does not make a map.
- `bridge/internal/correction/advisory.go`: Keeps advisories out of LLM routing. It adds the advisories that do not conflict with the selected edits.
- `bridge/internal/correction/dialect_lexicon.go`: Embedded VarCon-derived British lexicon (`dialect_lexicon_british.txt`, 12,888 pairs, lazily parsed via `sync.Once`); constructor is `BritishLexicon() map[string]string`.
- `bridge/internal/correction/dialect_repair.go`: `NewDialectSpellingRepair(lexicon)` — appendable `OverEditRule` reverting LLM Americanization of British input (`GF_DIALECT_SPELLING_GUARD`, British-only).
- `bridge/internal/correction/calibration.go`: `ConfidenceCalibrator` caches Laplace-smoothed acceptance rates. `SetConfidenceCalibrator` and `SetEscalationCalibrator` can use the same instance.
- `bridge/internal/correction/nbest.go`: `MajorityEdits` uses a strict majority and sets `Confidence = votes/n`. It sorts by `(Span.Start, Span.End, Replacement)`.
- `bridge/internal/correction/suppression.go`: `RejectSuppressor` — TTL-cached, stale-while-revalidate snapshot of the user's rejected `EditPair`s; `Service.dropRejected` widens suggestion spans to word boundaries before lookup.
- `bridge/internal/semverify/semverify.go`: MiniLM semantic verifier (`//go:build cgo && ORT`) — `Similarity(ctx, original, corrected) (float64, error)` over one `hugot` session.
- `bridge/internal/semverify/cosine.go`: Tag-free pure-math cosine similarity (always compiles).
- `bridge/internal/correction/sentence_cache.go`: Per-sentence LRU cache (`GF_SENTENCE_CACHE_SIZE`).
- `bridge/internal/correction/tone_cache.go`: Per-text-unit tone LRU cache (`GF_TONE_CACHE_SIZE`).
- `bridge/internal/correction/complete.go`: LLM-only `/complete` entry point — caches via `complete_cache.go`, threads per-request temperature, scoped by `Source`.
- `bridge/internal/correction/complete_cache.go`: Per-(source+text) LRU for completion (`GF_COMPLETE_CACHE_SIZE`); sha256(`source`+NUL+`text`) key; only LLM-call elision on `/complete` (no fast path).
- `bridge/internal/correction/rephrase.go`, `tone.go`, `tone_parse.go`: LLM-only endpoint types + parsers.
- `bridge/internal/gector/gector.go`: `SetPasses` sets the limit for iterative decoding. A pass without edits ends the loop. The engine remaps spans before `mergePasses` resolves conflicts in `remap.go`.

**Tests:**
- Bridge test examples: `nbest_test.go`, `nbest_service_test.go`, and `calibration_test.go`. Run `task bridge:test` for native tests with race and coverage checks. Run `task bridge:test-ci` for the non-CGo tests.
- Browser tests use `*.test.ts`. Run `pnpm run test:run` in `clients/browser`.
- Vencord + OpenCode: co-located `*.test.ts`. Run via `pnpm test` in each.
- Eval test examples: `test_lib_edit_match.py`, `test_overedit_rule_study.py`, `test_run_all_summary.py`, and `test_run_eval.py`. Run `pytest` in `eval/`.
- Perf: `tests/perf/harness-wired.test.ts` (browser-side performance capture).

## Naming Conventions

**Files:** Lowercase, full words, single concept per file. Same name across Go/TS/Python where the concept is shared (correction, suggestion, signal, span, edit, fast-path, slow-path, sentence-cache, over-edit, escalate, apply). No cryptic abbreviations. Test files are co-located and end in `_test.go` (Go), `.test.ts` (TS), or `test_*.py` (Python).

**Directories:** Lowercase, no separators. `internal/` is Go-private (only imported by code under the same parent). `bridge/internal/<feature>/` is the bridge's sub-package layout. `clients/<client>/src/<concern>/` is the client-side convention (e.g. `clients/browser/src/api/`, `clients/browser/src/overlay/`, `clients/opencode/src/`). Specs and spike writeups under `.opencode/specs/<YYYY-MM-DD>-<topic>/` (newest first; co-located `handoff/` carries reference assets).

**Identifiers (repo-wide, all languages):**
- Greppable, full-word, unique — `handleCorrectRequest`, not `hndlReq`.
- No dynamic identifier construction (no string-concatenated function/route names, no reflection dispatch hiding call sites).
- Shared vocabulary: correction, suggestion, signal, span, edit, fast-path, slow-path, escalate, finalize, rephrase, tone, thesaurus, dictionary, allowlist.

## Where to Add New Code

**New LLM backend (e.g. a new provider for the rephrase factory):** Add a constructor in `bridge/internal/llm/` returning a `correction.LLMClient`, then register it in the switch in `bridge/cmd/grammarforge/main.go` (`SetRephraseFactory`).

**New fast-path corrector:** Create `bridge/internal/<name>/` with a type implementing `correction.Corrector` (`Name() Model`, `Correct(ctx, req) ([]Suggestion, error)`). Add `Model` + any new `Category*` constants in `bridge/internal/correction/types.go`. Wire it in `bridge/cmd/grammarforge/main.go` (`buildFastPath` under the `cgo && ORT` build tag) and add a stub for `!cgo || !ORT` builds. Mirror the existing `harperffi`/`gector` build-tag split.

**New text-level repair chain:** Add the rule to `bridge/internal/correction`. See `NewDialectSpellingRepair` and its startup configuration in `main.go` for an example. Report the full cold golden and clean-text results with a same-time base-branch control on the same backend. These results are for review, not merge checks.

**New semantic-verifier gate rule:** The MiniLM cosine gate is universal (one threshold covers every LLM rewrite class). A calibration study (golden + over-edit fixtures → cosine distribution) is REQUIRED before any operator enable — the Phase-C study in `eval/README.md` §5 found **NO SAFE THRESHOLD** (separation inverted: many over-edits score higher than the lowest golden corrections). The `correction.SemanticVerifier` interface, wiring, probe binary, and Python↔Go equivalence harness remain in the tree (gated to `cgo && ORT`, off by default); operator enablement is blocked until either a per-rule threshold or a paired-feature classifier replaces the universal gate. Reproducing the study uses `eval/verifier_calibration.py` + the `bridge/cmd/semverify-probe` binary + `eval/verifier_equivalence_check.py`.

**New trusted-category escalation exemption:** Add an eligible category to `correction.IsTrustableCategory`. Grammar is not eligible. `ParseTrustedCategories` rejects the full setting if it finds an invalid token. Use [the eval instructions](eval/README.md) to measure candidate settings.

**New REST route:** Add a `mux.HandleFunc` line in `bridge/internal/restserver/server.go` (`Handler()`). Implement `handle*` in `bridge/internal/restserver/handlers.go` and decode via the existing strict-decode helper. Extend `CorrectionService` in `server.go` with the smallest interface slice the new handler needs.

**New LT-compat endpoint:** Add a `mux.HandleFunc` line in `bridge/internal/ltcompat/handler.go`. Convert byte spans to UTF-16 via `bridge/internal/ltcompat/offsets.go` — never forget this; LT clients crash on byte offsets.

**New gRPC method:** Edit `bridge/proto/ml_server.proto`, then `buf generate`. Never hand-edit `bridge/internal/ltgrpc/pb/`.

**New bridge config knob:** Add a field to `Config` in `bridge/internal/config/config.go` (`FromOS` parses `GF_*` env). Default it to the legacy value so existing deploys stay byte-identical. Wire the consumer in `bridge/cmd/grammarforge/main.go`.

**New browser overlay widget:** Add `clients/browser/src/overlay/<name>.ts` + co-located `<name>.test.ts`. Mount it from `clients/browser/src/entrypoints/content/index.ts`. All overlays must live under an open shadow root (`clients/browser/src/overlay/shadow-host.ts`).

**New browser input handler:** Add `clients/browser/src/input/<name>.ts` + `<name>.test.ts`. Wire from `clients/browser/src/entrypoints/content/index.ts`. All timers/listeners must register with the WXT `ctx` for clean teardown.

**New Vencord feature module:** Add `clients/vencord/src/<name>.ts` + `<name>.test.ts`. Import from `clients/vencord/src/orchestrator.ts` or `clients/vencord/src/index.ts`. Run `pnpm sync` after edits.

**OpenCode 2 footer:** See `clients/opencode/src/oc2-status.ts` for the footer and `clients/opencode/src/oc2-setup.ts` for slot registration.

**New eval benchmark:** Add `<benchmark>_eval.py` and `test_<benchmark>_eval.py` in `eval/`. Add the benchmark to `eval/run_all.sh` and `eval/README.md`.

**New model default or escalation change:** Add CoNLL-14, BEA-19, and JFLEG results when they help show the effect of the change. Report the full cold golden and clean-text results with a same-time base-branch control.

**Shared utilities:** Put transport-independent Go types in `bridge/internal/correction/`. Use a package in `bridge/internal/` for other shared bridge code.

Vencord and OpenCode import shared TypeScript modules from `clients/browser/src/` through `@/*`. Do not copy those modules. Use `storage/settings-core.ts` if the shared code does not run in the extension host. `storage/settings.ts` uses extension APIs.
