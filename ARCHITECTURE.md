# Architecture

## Pattern Overview

The correction core runs Harper and GECToR in process and caches sentence results. It can add sentence context before inference and use N-best sampling during escalation. Semantic verification runs before the single-output diff or after the N-best merge. Finalization can suppress rejected edits and calibrate display confidence.

**Key Characteristics:**
- HTTP, gRPC, and storage adapters import core contracts from `internal/correction`. The core does not import the adapters.
- GECToR can use iterative decoding (`GF_GECTOR_PASSES`, default 1, range 1–3). The LLM reviews the input text and can override fast-path edits. `/rephrase`, `/tone`, and `/complete` have no fast path.
- The [fast-path-only configuration](README.md#cpu-only) uses Harper and GECToR on the CPU. It sets the escalation limits above the request size limit and sets the minimum confidence to 0. The loopback port has no listener.
- The bridge checks each sentence and maps suggestion spans back to whole-text offsets. For multi-sentence text, `GF_LLM_SENTENCE_CONTEXT` adds the adjacent sentences as context.
- The bridge repairs LLM text before it makes a diff. Without these repairs, the diff can put wanted and unwanted edits in the same suggestion. `/stats` reports counts by `NamedOverEditRule.ID`.
- For N-best sampling, set `GF_LLM_NBEST` to 2 or more. Use a client that implements `NBestLLMClient`. The bridge repairs each candidate before a strict majority vote on its edits. `GF_LLM_NBEST_TEMPERATURE` sets the sampling temperature. `GF_LLM_NBEST_WIRE` selects the request strategy.
- The optional MiniLM verifier (`GF_SEMANTIC_VERIFIER`) rejects rewrites below the similarity threshold. If the verifier is unavailable or gives an error, the service keeps the rewrite.
- One calibrator has two uses. For groups with sufficient signals, `GF_CONFIDENCE_CALIBRATION` changes display confidence. After the length check, `GF_ESCALATION_CALIBRATED` can skip escalation for eligible non-grammar edits.
- Optional reject suppression (`GF_REJECT_SUPPRESSION`, OFF by default) drops at finalize the suggestions whose (word-original, word-suggestion) pair matches the user's rejected personalization list, hardening the prompt-level "Do NOT change" lines against LLM non-compliance.
- Bridge suggests, never mutates: clients apply suggestions locally via overlay/popover with a configurable accept hotkey.

Auto vocabulary is off by default. When it is on, the bridge reads the spelling edit history at startup and every `GF_REJECT_SUPPRESSION_TTL_SECONDS` (default: 300 seconds). The bridge filters only `SpellCheck` suggestions after the sentence cache, including preview and advisory suggestions. When the bridge records an accept for a `SpellCheck` edit, it immediately removes that word from the set. By default, the typo guard keeps typing errors out of the set. It compares the word with the first candidate of each recorded suggestion, regardless of case. The bridge keeps the set in memory and logs only word counts.

`GF_AUTO_VOCABULARY_MIN_FLAGS` counts all recorded flags. `GF_AUTO_VOCABULARY_MIN_IGNORED` counts the corrections in which a `SpellCheck` edit of the word has the signal `ignored`. A correction counts one time, also if it has the word more than one time. For the first rule, the guard finds a typing error if a candidate has a Damerau–Levenshtein distance of one, or a maximum of a quarter of the word. A user can frequently keep the same typing error in more than one message. Thus the guard also applies to the second rule. There it finds only one letter too many, one letter too few, two adjacent letters in the incorrect order, or an adjacent key. An example of an adjacent key is `evert` for `every`. It counts only in a word of four or more letters. A different letter is not sufficient, because it can make a different word, such as `wifi` and `wife`. The bridge hides a word if one of the two rules selects it, but not if the user accepted an edit of the word. A hidden word gives no new suggestions, thus the user has no new suggestion to accept. `GF_RETENTION_DAYS` does not remove corrections that have a signal. Thus, the second rule hides the word until the bridge records an accept for an earlier `SpellCheck` edit of the word.

Four more settings hide suggestions at the same point. They do not change other Harper rules. Only `GF_FASTPATH_SKIP_NAME_SPELLING` is on by default. The bridge also hides a `SpellCheck` suggestion if the word without `'s` is in the user dictionary.

Before these filters, the bridge repairs the suggested words. The nearest word of the user dictionary becomes the first one if it is nearer than the other suggested words. For example, `uinifi` gives `unifi` and not `unify`. The bridge compares only words with a maximum of 32 ASCII letters. The word in the dictionary must have five or more letters. Its distance is one edit, or a maximum of a quarter of the word.

If no word of the user dictionary becomes the first one, the bridge can put a nearer word of Harper first. A contraction without its apostrophe comes first: `dont` gives `don't` and not `done`. Then a word that is only an exchange of two adjacent letters comes first: `cahce` gives `cache` and not `chance`. If the first word has two or more edits, a word with one edit comes before it: `subaget` gives `subagent` and not `subset`. A first word that is in the user dictionary stays first. In `edits.listed_replacement`, the store keeps the first word of Harper if a different word came first. The typo guard of the auto vocabulary reads that word, thus the new order does not change which words the bridge learns.

If only an added `s` is different, the first suggested word is the possessive. For example, `traefiks` gives `traefik's`. The auto vocabulary does not hide the suggestions with a word of the user dictionary. For a word in capital letters, the suggested words also have capital letters.

The settings:

- `GF_FASTPATH_SKIP_UNFINISHED_WORD` hides a `SpellCheck` suggestion for the last word of the request text if no character follows it. The word must be the start of a longer dictionary word. The bridge makes a sorted word list at startup and after each change to the user dictionary. Harper's own prefix search reads all words for each call and does not ignore case.
- The same setting hides a GECToR suggestion that ends at this unfinished word, also if the suggestion covers more words. GECToR suggestions for earlier words stay. If the unfinished word has a saved capitalization, the bridge does not make a pair. The punctuation edit stays without the capital letter. The setting also hides a correct grammar suggestion if the message ends there without punctuation. The bridge removes these suggestions before it resolves overlaps, so that a Harper suggestion can stay. A last word in closed quotation marks is a finished word.
- `GF_FASTPATH_SKIP_NON_PROSE_SPELLING` hides a `SpellCheck` suggestion if the word has a digit, an underscore, or a lowercase letter before an uppercase letter. Characters adjacent to the word can also show that it is part of a path, a flag, a name, or code. The rules are in `spelling_noise_filter.go`.
- `GF_FASTPATH_SKIP_NAME_SPELLING` hides a `SpellCheck` suggestion for an unknown name. The word must have one capital letter, at its start. Each suggested word must be two or more edits away, and more than a quarter of the length of the word. For example, the nearest dictionary word to `Knysna` is `Known`. The filter ignores a possessive `'s`. It also hides an advisory suggestion without a candidate for such a word. A name with a near dictionary word keeps its mark, for example `Skoda` and `Soda`. The filter also hides some typos with a capital letter that are far from the correct word.
- `GF_FASTPATH_CHAT_SKIP_DISTANT_SPELLING` hides a `SpellCheck` suggestion in a chat message if no suggested word is near the word. The source of the request is `opencode` or `vencord`. A suggested word is near if its Damerau–Levenshtein distance is one, or a maximum of a quarter of the word. Letter case, spaces, and apostrophes make no difference. In a word of three letters or fewer, one changed letter usually makes a different word. Thus only two adjacent letters in the incorrect order, or a missing letter in a word of three letters, are near. A word with characters other than ASCII letters keeps its suggestion.

The name filter had these results in a fast-path test with `GF_GECTOR_MIN_CONFIDENCE=0.7`. The sentences with names had no errors:

| Measurement | Off | On |
|---|---:|---:|
| `SpellCheck` suggestions on 238 correct sentences with names | 128 | 59 |
| BEA dev F0.5 | 48.47 | 49.60 |
| CoNLL-14 F0.5 | 60.70 | 60.80 |
| Synthetic typos corrected | 143/155 | 143/155 |

In BEA dev and CoNLL-14, `SpellCheck` gave the correct word as its first candidate for 289 errors. The filter hid none of them. But only 37 errors with a suggestion start with a capital letter. This number is too small to show how many such typos the filter hides.

The bridge does not log hidden suggestions, thus they do not add flags for auto vocabulary. A GECToR edit that loses to a Harper suggestion in the merge does not come back when the bridge hides that suggestion. Auto vocabulary has the same effect.

## Harper fast path

`bridge/native/harper-c/Cargo.toml` pins the Git revision of `harper-core` 3.5.0. The bridge keeps `SpellCheck` on and disables fourteen rules by default:

- `NotTo`, `PassedPast`, `PreferenceAsVerb`, and `USUniversities`. These rules used CPU time, and disabling them did not change the CoNLL-14, BEA-2019 or clean-text results.
- `Gonna`, `Gotta`, and `Wanna`. These rules flag casual contractions.
- `AvoidAndAlso`, `CondenseAllThe`, `EllipsisLength`, `HaveTakeALook`, `NumericRangeEnDash`, `Regionalisms`, and `UseEllipsisCharacter`. These rules flag the style or a regional word in correct text. For example, they change `3-5` to `3–5`, `...` to `…`, `take a look` to `have a look`, and `soccer` to `football`.

The bridge also removes four types of incorrect suggestions from rules that stay on. The conditions are in `false_lint_filter.go`:

- `DisjointPrefixes`: the text has a hyphen, as in `co-worker`. The rule continues to correct `fore front`.
- `PronounVerbAgreement`: the word is `guys`, as in `are you guys ready`.
- `Spaces`: the rule removes the space before a last dash, slash, ellipsis, or opening quotation mark. The rule continues to correct `Is it ready ?`.
- `ThereToTheir`: the word before `there` is `be`, `is`, `was`, or a related verb, as in `is there water`.

These four conditions have no setting, and `GF_HARPER_ENABLED_RULES` does not stop them. To see capital-letter edits on chat messages again, set `GF_FASTPATH_CHAT_FILTERS=false`. This stops all chat filters.

`QuestionVerbAgreement` is on by default. In the rule study, the bridge corrected 22 of 30 Harper examples with the rule on and 14 with it off. It added no flags on 32 negative examples or 155 British clean sentences. To turn it off, set `GF_HARPER_DISABLED_RULES=QuestionVerbAgreement`.

In that study, the rule used 17.58 µs of Harper CPU time for each CoNLL-14 sentence. This value is for Harper alone, not for a bridge request.

With the current defaults, the fast path gave these results:

- CoNLL-14 F0.5: 59.72
- BEA-2019 dev F0.5: 46.73
- Clean British English inputs with suggestions: 13/155
- Casual inputs with suggestions: 1/12
- Synthetic typos corrected: 142/155

The rule `QuestionVerbAgreement` did not change these results. In one counterbalanced run on a shared build host, it increased the bridge p50 by 0.53 ms for CoNLL-14 and by 0.84 ms for British clean text.

`GF_HARPER_DISABLED_RULES` disables more rules. `GF_HARPER_ENABLED_RULES` applies last. For example, `GF_HARPER_ENABLED_RULES=Gonna` enables `Gonna` again. The bridge logs unknown keys at startup and ignores them.

The 2026-11-30 benchmark used the fast path only. It set `GF_FASTPATH_CHAT_FILTERS` and `GF_FASTPATH_PAIRED_CAPITALIZATION` to `true`. It kept `SpellCheck` on for the two versions.
The rule set of the Harper 3.3.0 benchmark is different from the current defaults for three rules. The benchmark disabled `QuestionVerbAgreement`. It did not disable `Gotta` or `Wanna`.

| Metric | Harper 2.4.0 | Harper 3.3.0 with the benchmark rules |
|---|---:|---:|
| CoNLL-14 F0.5 | 59.41 | 59.64 |
| BEA-2019 dev F0.5 | 45.98 | 46.42 |
| Clean British English inputs with suggestions | 16/155 | 13/155 |
| Casual inputs with suggestions (subset of clean inputs) | 1/12 | 1/12 |
| Synthetic typos corrected | 124/155 | 142/155 |
| Bridge latency, CoNLL-14 p50 (ms) | 23.72 | 24.74 |

The counterbalanced latency runs used a build host, not a live bridge host. The bridge p50 increased by 1.0 ms.
Harper alone used 2.195 ms of CPU time for each CoNLL-14 sentence, compared with 1.682 ms for Harper 2.4.0.

## Layers

**Correction core (transport-agnostic):**
- Purpose: Domain types and the orchestration pipeline (fast path → escalation → finalize), plus LLM-only endpoints (rephrase, tone, completion). NEVER imports a transport, DB, or model backend directly.
- Location: `bridge/internal/correction/`
- Pipeline: `service.go` runs engines in parallel. It shares work for concurrent requests and contains `tryNBestEscalation` and `tryNBestLLMOnly`. `routing.go` controls escalation and fast-edit merging. `interfaces.go` contains `NBestLLMClient`.
- Edits: `segment.go` finds sentence boundaries. `diff.go` makes suggestions from LLM text. `overedit.go` contains the named repair registry. `nbest.go` contains `MajorityEdits`.
- State: `sentence_cache.go`, `tone_cache.go`, and `complete_cache.go` contain the LRU caches.
- Metrics: `cache_metrics.go` reports cache counters, shared work, breaker state, and repair counts.
- Feedback: `suppression.go` caches rejected pairs. `calibration.go` caches acceptance rates from `Store.SignalRates`.
- Users: `bridge/internal/restserver`, `bridge/internal/ltcompat`, and `bridge/internal/ltgrpc` use narrow interfaces to call `correction.Service`.

**LLM transport:**
- Purpose: Render prebuilt `Prompt` values to OpenAI-compatible or Anthropic wire endpoints.
- Location: `bridge/internal/llm/`
- Contains: `client.go` (OpenAI-compatible `chat` and `completions`), `anthropic.go` (Anthropic Messages API), `resilience.go` (bounded transient retry + consecutive-failure circuit breaker, shared by `Client` and `AnthropicClient` via `executeWithResilience` — retry on 429 + 5xx only; 4xx other than 429 is permanent and not retried; truncation is handled by the caller AFTER a 200 and is never retried). Co-located `client_test.go` / `anthropic_test.go` cover retry recovery, non-transient 4xx passthrough, breaker open/half-open state transitions, and the breaker-open fast-fail error.
- Depends on: `correction` (for `LLMClient`/`Prompt` interface).
- Used by: `bridge/cmd/grammarforge/main.go` (wires the default `llm.Client` plus the rephrase factory).

**Prompt builder:**
- Purpose: Translate a `Request`/`RephraseRequest`/`ToneRequest`/completion text into the model-family-specific prompt. Branches on `LLMFormat` (`chat_instruct` vs `grmr_native`); injects the personalisation few-shot block, the user-dictionary protected-vocabulary sentence when set, the dialect spelling instruction when `GF_HARPER_DIALECT` is non-American, and the source-scoped completion system prompt (OpenCode gets a coding-agent-instruction variant; every other client gets standard prose).
- Location: `bridge/internal/prompt/`
- Contains: `builder.go` (Build / BuildRephrase / BuildStyle / BuildWithSpellingHints / BuildTone / BuildComplete; `SetVocabularySource`, `SetDialect`), `builder_test.go`, `personalization_test.go`.
- Depends on: `correction`, `personalization`.
- Used by: `bridge/cmd/grammarforge/main.go` (constructed once, wired with personaliser + dictionary vocabulary + `cfg.HarperDialect`, injected into the service).

**Personalisation:**
- Purpose: TTL-cached snapshot of the accept/reject signal log rendered as the few-shot block appended to the chat system prompt. Read-only consumer; never blocks a correction on a slow store.
- Location: `bridge/internal/personalization/`
- Contains: `cache.go`.
- Depends on: `correction.Store`.
- Used by: `prompt.Builder`.

**Store (SQLite signal log):**
- Purpose: Persist correction events, per-edit rows, and user signals. Pure-Go driver (`modernc.org/sqlite`) — no third CGo dep.
- Location: `bridge/internal/store/`
- Contains: `sqlite.go` (schema, `LogCorrection`, `LogSignal`, `CountSignals`, `CountStatsExtended`, `PersonalizationExamples`, `LogTone`).
- Depends on: `correction` (implements `correction.Store`).
- Used by: `bridge/cmd/grammarforge/main.go`, `personalization`.

New databases have `edits.advisory`, `edits.applied_replacement`, and `edits.listed_replacement`. The store adds missing columns when it opens a database from a previous version.
The migration does not change values in other columns. Rows from the previous schema have `advisory = 0`, `applied_replacement = NULL`, and `listed_replacement = NULL`.
New advisory rows have `advisory = 1`.

The latest signal replaces the previous signal. Only an `accepted` signal with a replacement stores that text. All other signals clear it.
An advisory has no default replacement. `PersonalizationExamples` uses an accepted advisory only if it has a non-empty applied replacement. It uses that replacement in the example.
A `rejected` or `ignored` advisory signal counts against the first candidate, or against an empty replacement if there is no candidate. The negative list uses a minimum of three such signals for each pair. If suppression is on, it removes the full advisory for a pair in this list.

A rollback to a bridge version from before this migration keeps the two columns. The earlier bridge does not read them and does not apply the advisory filter to personalization examples.

**Fast-path correctors:**
- Harper checks grammar, spelling, and punctuation. The bridge skips Harper style lints. GECToR checks structural grammar. Each GECToR iteration uses the previous output and stops the loop if it finds no edits. GECToR maps spans to the input text before `mergePasses` resolves conflicts.
- Location: `bridge/internal/harperffi/` and `bridge/internal/gector/`
- `harperffi/harper.go` uses CGo and `libharper_c.so`. `gector/gector.go` uses ONNX Runtime, CGo, and `-tags ORT`. The bridge uses `fastpath_stub.go` if CGo or `-tags ORT` are off.
- Depends on: `correction` (implements `correction.Corrector`).
- Used by: `bridge/cmd/grammarforge/main.go` via `buildFastPath(cfg)`.

Harper's `LintGroup::organized_lints` groups lints by the same keys that the rule settings use. The C interface keeps the rule key with each lint. A 6,006-request parity run showed that suggestion order did not change. The rule-key getter does not use the lint type.

GECToR's training text has a contraction as two words, for example `did n't`. The code in `contractions.go` divides the contractions for the model and maps the spans back to the input text. The edits of the two parts become one edit of the full word (`don't` → `doesn't`). That edit has the lower confidence of the two.

The bridge drops an edit that removes `n't` or makes an incorrect word. It also drops a change from a different ending to `'d`. A word with more than one apostrophe does not change. `GF_GECTOR_SPLIT_CONTRACTIONS=false` stops this step.

GECToR uses the winning tag of the first subword. The decoder uses `GECTOR_REPLACE`, `GECTOR_APPEND`, and `GECTOR_DELETE` without a token in the ID. For transforms, it removes the initial `$` and adds `GECTOR_` to the full tag, for example `GECTOR_TRANSFORM_VERB_VB_VBZ`. The model's vocabulary of tags limits the set of IDs.

Paired capitalization and irregular plural repair set their own IDs because the bridge changes the edit. The dialect spelling revert has the internal ID `dialect_spelling_revert`. It puts back input text before the LLM diff and does not make a suggestion. LLM diff suggestions have no rule ID.

The correction service writes the rule ID of each suggestion to `edits.rule_id`. The REST adapter uses `ruleId`. The LanguageTool HTTP adapter uses `rule.subId`, and the gRPC adapter uses `Match.SubId`. The LanguageTool rule ID stays at the model level.

**Semantic verifier (optional, ORT-gated):**
- Purpose: Optional post-LLM `correction.SemanticVerifier` gate. After the LLM output is repaired by `repairOverEdits` (and the a/an article fix), the verifier embeds both texts with all-MiniLM-L6-v2 (mean-pooled, L2-normalized) and rejects the rewrite when cosine similarity to the original falls below the threshold. OFF by default (`GF_SEMANTIC_VERIFIER`); enabling is an eval-gated operator action. The service fails OPEN on every error condition (nil verifier, non-positive threshold, verifier error, identical text); the gate only ever blocks on a confident low-similarity score.
- Location: `bridge/internal/semverify/` and `bridge/cmd/semverify-probe/`
- Contains: `semverify/cosine.go` (tag-free pure math + `cosine_test.go`), `semverify/semverify.go` (`//go:build cgo && ORT`, owns one `hugot` session + the `FeatureExtractionPipeline`, satisfies `correction.SemanticVerifier`), `semverify/semverify_ort_test.go`. `bridge/cmd/semverify-probe/` is a separate binary (`//go:build cgo && ORT`) that runs the same pairs the Python calibration script scored and emits `id<TAB>cosine` TSV for downstream diff — used to verify Python↔Go equivalence within ~0.02 per pair.
- Depends on: `correction` (implements `correction.SemanticVerifier`), `hugot` (ONNX backend, same one GECToR uses).
- Used by: `bridge/cmd/grammarforge/main.go` via `buildSemanticVerifier(cfg)` (mirrors the `buildFastPath` shape — load failure logs Warn and returns `(nil, no-op)`, cleanup is always non-nil so `defer closeVerifier()` is unconditional). The Dockerfile builds `semverify-probe` alongside `grammarforge`; `scripts/fetch-models.sh` downloads the MiniLM model + tokenizer into `bridge/models/minilm/`.

**REST adapter:**
- Purpose: Thin HTTP transport. Maps JSON ↔ `correction.Service`. No business logic. Owns CORS, body limits, and request timeouts.
- Location: `bridge/internal/restserver/`
- Contains: `server.go` (mux + middleware), `handlers.go` (decode/serve per route), `server_test.go`, `handlers_test.go`.
- Depends on: `correction` (via the `CorrectionService` interface), `ltcompat`.
- Used by: `bridge/cmd/grammarforge/main.go` (`restserver.New`).

**LanguageTool compatibility adapter:**
- Purpose: Serve LT-compatible `POST /v2/check` + `GET /v2/languages` so existing LT-protocol clients (the legacy browser add-on, the LT Java backend on the optional compose profile) keep working.
- Location: `bridge/internal/ltcompat/`
- Contains: `handler.go` (mux + `handleCheck`/`handleLanguages`), `offsets.go` (byte-span → UTF-16 code-unit conversion).
- Depends on: `correction`.
- Used by: `bridge/internal/restserver/server.go` (mounted under `/v2/`).

**LanguageTool gRPC adapter:**
- Purpose: Implement LT's `MLServerProto` `RemoteRule` so an optional real-LT container (compose profile `languagetool`) can federate the bridge's matches.
- Location: `bridge/internal/ltgrpc/`
- Contains: `server.go` (registers `MLServerServer`, one `Match` call per request sentence), `mapping.go` (bridge `Suggestion` → LT `Rule`/`Match`), `pb/` (generated `ml_server_grpc.pb.go`, `ml_server.pb.go`).
- Depends on: `correction`, `pb`.
- Used by: `bridge/cmd/grammarforge/main.go` (`ltgrpc.NewServer(svc)`).

**Dictionary (user word list):**
- Purpose: One on-disk file (`/data/user-dict.txt`), two consumers — Harper's merged-dict (via hot-reload watcher) and the correction service's `WordAllowlist` (suppresses LLM re-flags).
- Location: `bridge/internal/dictionary/`
- Contains: `dictionary.go`, plus the `harperffi` watcher (`userdict_watch.go`).
- Depends on: nothing.
- Used by: `bridge/cmd/grammarforge/main.go`, `bridge/internal/restserver/`.

**Thesaurus (offline synonyms):**
- Purpose: Moby Thesaurus II lookup backing `GET /synonyms`. Loaded once at startup; missing file is a no-op.
- Location: `bridge/internal/thesaurus/`
- Contains: `thesaurus.go` (in-memory frozen lookup map), `testdata/`.
- Used by: `bridge/cmd/grammarforge/main.go` (`thesaurus.Load`).

**Config:**
- Purpose: All bridge runtime settings from env (`GF_*`). Secrets only from env, never logged.
- Location: `bridge/internal/config/`
- Contains: `config.go` (`FromOS`, `Config` struct).
- Used by: `bridge/cmd/grammarforge/main.go` (`config.FromOS`).

**Browser client (WXT MV3 extension):**
- The content script connects input, bridge requests, overlays, and signals in supported editors. See `src/overlay`, `src/input`, `src/lib`, `src/hotkeys`, `src/storage`, `src/signal`, and `src/background`.
- Location: `clients/browser/`
- Entry points: `src/entrypoints/background.ts` and the content, options, popup, and settings entry points. The relay and router are in `src/background`.
- The content script gives `BridgeClient` the background transport. The background relay makes the HTTP request.
- The browser, Vencord, and OpenCode clients do not request advisories by default. The browser and Vencord can show advisory previews. The user cannot apply a candidate from a preview.
- Used by: end users (MV3 install on Chrome/Firefox).

**Vencord client:**
- Purpose: Vencord userplugin targeting Discord composer. Reuses browser-client layers via shared concepts (paste-skip, slate-apply, dictionary, rephrase, settings). Built and synced to a local Vencord checkout via `scripts/build.mjs` + `scripts/sync-to-vencord.mjs`.
- Location: `clients/vencord/`
- Contains: `src/index.ts` (plugin entry + settings), `src/orchestrator.ts`, `src/chatbar.ts` + `src/chatbar-tooltip.ts` (chat-bar button with hover pill), `src/composer.ts`, `src/dictionary.ts`, `src/rephrase.ts`, `src/settings.ts`, `src/debug-log.ts`, `types/vencord/shims.d.ts`, `scripts/build.mjs`, `scripts/sync-to-vencord.mjs`.
- Depends on: Vencord APIs (`@utils/types`, `@api/Settings`, `@api/ChatButtons`); bridge REST via `fetch`.
- Used by: Discord users running Vesktop/Vencord with the local plugin sync.

**OpenCode client:**
- The OpenCode 2 plugin shows composer underlines and a suggestion footer. No host patch is necessary. Rephrase and ghost text are not available.
- Location: `clients/opencode/`
- Current entry: `src/oc2-entry.ts`. `src/oc2-setup.ts` connects the composer adapter, the host keymap, and `prompt.footer.status` to the orchestrator.
- The host supplies OpenTUI and Solid. The build writes `dist/tui.ts` for the OpenCode 2 plugin loader. The plugin sends bridge requests without a proxy.

**Eval harness:**
- The harness measures cold golden and clean-text results. It also runs CoNLL-14 (M²), BEA-19 (ERRANT), and JFLEG (GLEU). It includes MiniLM calibration, a Python and Go comparison, and the per-rule over-edit study.
- Location: `eval/`
- `run_eval.py` accepts `--require-exact`. `clean_eval.py` and `jfleg_eval.py` accept `--runs`. `clean_eval.py` also accepts `--max-fp-rate`. `run_all.sh` supplies the thresholds. Set `GF_GATE=1` to apply them locally.
- `calibration_eval.py` reports confidence calibration. `dialect_matrix.py` compares dialect settings. `verifier_calibration.py` and `verifier_equivalence_check.py` compare the MiniLM Python and Go scores.
- `overedit_rule_study.py` uses `overedit_fired.tsv` as its negative set. Eligible positive scores must exceed the maximum negative by at least 0.05 after rounding the difference to six decimals. If at least 70% of positives qualify, the threshold is the smallest eligible positive. The script writes `overedit_rule_thresholds.json`.
- Depends on: ERRANT (`pip`/`uv`), `sentence-transformers` (for the Python calibration reference; caches under `eval/.huggingface_cache/`).
- For correction pipeline changes, report full cold golden and clean-text results with a same-time base-branch control on the same backend. The results are for review, not merge checks. See [the eval instructions](eval/README.md).

**Tests:**
- Purpose: Browser-side performance harness (NOT unit tests — vitest runs unit tests co-located with source).
- Location: `tests/perf/`
- Contains: `harness-wired.test.ts`, `profile-harness.ts`, `profile-harness.html`, `capture.mjs`, `README.md`, `last-run.json`.

## Data Flow

**Grammar correction (`POST /correct`):**

1. REST handler decodes JSON, enforces `maxRequestBodyBytes` (256 KiB) — `bridge/internal/restserver/handlers.go` (`handleCorrect`).
2. `Service.Correct` uses `SegmentSentences`. When `GF_LLM_SENTENCE_CONTEXT` is on, `neighborContext` supplies adjacent sentences. The whole-text fallback does not add neighbor context.
3. For each sentence, look up in `sentenceCache`; on miss, run `correctOnce`. Concurrent identical-key correctOnce calls collapse onto ONE execution via a `singleflight.Group` (`s.sf`); on a piggybacked hit the caller's `sfDedupCount` is incremented atomically — the dedup is invisible to the caller because the per-correction logging must still run, but it spares the LLM/credit cost when racing debounces fire on the same sentence — `bridge/internal/correction/service.go` (`sf` field doc, `correctOnce`). On the caller side, concurrent whole-text `Correct` calls with the same `(request-shape, text)` key dedupe at the WHOLE-text level too via the same `s.sf` group, applied just below the per-sentence boundary (`service.go` line ~485, `sf.Do`).
   1. `runFast` calls engines in parallel and collects results in engine order. It applies fast-path repairs, then calls `mergeSuggestions`. GECToR first uses `mergePasses` for its own edits. With `GF_FASTPATH_CHAT_FILTERS`, the bridge filters fast-path candidates before overlap resolution for the response and for streaming previews. The sentence cache can keep the candidates so the filter can use the current message as context.
   2. `ShouldEscalate` checks sentence length first. With `EscalateOnFastEdit` on, trusted sets also use the confidence floor. A non-trusted set can skip if calibration is active and each edit is non-grammar with sufficient calibrated confidence.
   3. `tryNBestEscalation` repairs candidates and calls `MajorityEdits`. Then the verifier checks the merged rewrite. If there are not sufficient usable candidates, the service uses the single-output path. That path repairs and checks the result before it makes the diff. The LLM-only path has no article repair. If the verifier rejects the result, the service keeps the fast edits. If there is no fast path, it gives no edits.
   4. Optional `appendStyleSuggestions` runs when `req.Picky == true`; style suggestions overlap-filtered against grammar edits.
4. `finalize` applies the dictionary and optional reject filters. Then it sorts and deduplicates edits. It scores the result and logs raw confidences through `store.LogCorrection`. It adds IDs when the write succeeds. Display calibration then changes eligible response scores. The signal-rate query counts outcomes, not stored confidence.
5. JSON response: `{original, suggestions[], score}` (correction `Correction` shape).
6. Clients apply suggestions locally. They send feedback to `POST /signal`. `Service.Signal` calls `store.LogSignal`.

`Store.SignalRates` counts accepted and rejected edits but not ignored edits.

**Sentences in Afrikaans:**

The engines know only English. In a sentence in Afrikaans, they put a mark on almost each word. With `GF_AFRIKAANS_SENTENCES=skip` (default), `Service.Correct` does not send a sentence in Afrikaans to an engine or to the LLM. It also does not send it as context for an adjacent sentence. The streaming preview uses the full text, thus it removes the suggestions in these sentences. If all sentences are in Afrikaans, no engine runs and the preview is one empty frame.

`isAfrikaansSentence` in `afrikaans.go` counts words from `afrikaans_words.txt`. A sentence is in Afrikaans if it has more Afrikaans words than English grammar words. It must also have a maximum of three unknown words for each Afrikaans word, or one if the sentence has three words or less. These rules keep English sentences safe:

- Weak words are Afrikaans words that are also English words, names, or typing errors of English words, such as `die`, `te`, and `beter`. One weak word alone is not sufficient. Two weak words are sufficient only if the sentence has no English grammar word.
- South African English uses loan words such as `braai`, `lekker`, and `ja`. They count only if the sentence has no English grammar word and no unknown word.
- A word with a capital letter that is not the first word can be a name. It counts only if it is an English grammar word.

A second step starts if the first step does not find Afrikaans and the sentence has no English grammar word. `usesAfrikaansLexicon` in `afrikaans_lexicon.go` looks for each word in a large word list. This step is for short texts, such as `Gestoorde lisensies`. A minimum of two of three words must be only Afrikaans. The words of the two languages, the names, and the words of the small list do not change this limit.

The marks in the list prevent an error with typing errors in English. A word is near to English if it has less than five letters, or if one edit changes it to an English word in lower case. For example, `plase` can be `please`. Contractions without the apostrophe, such as `doesnt`, are also English words here. One word that is not near to English is sufficient. Words that are near to English are sufficient only in a sentence of three or more words. There must be two of them, or one that is not a name together with a usual word of the small list.

For a compound with a hyphen that is not in the list, the bridge looks for the parts. One part can be unknown, as in `WhatsApp-nommer`, if a different part is not near to English. A compound with more than four parts is an unknown word.

`bridge/scripts/build-afrikaans-lexicon.sh` makes `afrikaans_lexicon.txt` from the LibreOffice dictionary and the words of the pinned Harper library. Thus, make the file again after a Harper update. The bridge does a binary search in the embedded text, thus the 149,000 words use no memory for a map. To limit the time, the second step does not read sentences of more than 1,000 words.

A sentence with parts in the two languages gets one decision. The list has many words that Dutch also uses, thus the bridge also skips most Dutch sentences. It checks German sentences as English.

In a test with 1,700 texts in Afrikaans, the two steps found 1,678. The first step alone found 1,608. The two steps did not select one of 17,635 English texts. They selected 4 of 167,999 different parts of English sentences with one to four words, such as `biodiesel`.

**Optional fast-path filters and repairs:**

- `GF_FASTPATH_CHAT_FILTERS` drops a Harper edit if its full span is `lol`, `brb`, `tbh`, `omg`, `ok`, or `raincheck`. It ignores letter case for these terms.
- `GF_FASTPATH_CHAT_FILTERS` also drops a spelling edit on a word in capital letters, because this word is usually an abbreviation. The edit stays if the adjacent words on the same line are also in capital letters and the word has four or more letters. Then the text is prose in capital letters. The bridge drops the edit if a suggested word is the same word with other capital letters, such as `LEDs` for `LEDS`. At the start or the end of a line, the two nearest words are applicable. Words of one letter are not applicable.
- It drops edits in emoji codes such as `:sweat_smile:`. While the user types the code, there is no last colon. Thus a colon directly before a word is sufficient. If a letter or a digit is before the colon, the text is not an emoji code.
- It drops edits in backtick code and on command flags such as `--flags`. It drops all GECToR edits that include a backtick. It also drops edits that change Discord markup markers or change only Unicode format characters. It drops edits on lines that start like code and have three or more code markers. It also drops Harper spelling edits on code identifiers. Examples include `snake_case`, `UPPER_SNAKE`, `camelCase`, `obj.field`, `UTF`, and `UTF-16`.
- It drops capitalization-only edits from the two engines if the message has no uppercase letters and does not end with a sentence terminator. This includes edits to `i` and proper nouns.
- It also drops the edit at the start of a sentence if no sentence in the message starts with a capital letter. An example is `is the API up?`. If the message ends with a full stop or an exclamation mark, the edit stays.
- It drops the edits of the Harper rules in `GF_HARPER_CHAT_DISABLED_RULES` if the source is `opencode` or `vencord`. These rules are usually about style, such as names in lowercase letters. It also drops a GECToR edit that makes the same change of letter case.

- With `GF_FASTPATH_CHAT_SKIP_CAPITALS`, it drops each edit of the two engines that only changes the letter case if the source is `opencode` or `vencord`. It reads the edit, not the name of the rule. Thus a change of the settings is not necessary for a new Harper rule.

  If a hidden Harper edit only gives a name its capital letters, the `SpellCheck` edit on the same name is also dropped. For example, Harper gives `York` and `you` for `york`. This does not apply to `SentenceCapitalization` and `UseTitleCase`, because these rules also change words that are not names. But many short typing errors are also names, for example `aws` for `was`. Thus the `SpellCheck` edit stays if its first word only adds one letter, removes one letter, or puts two adjacent letters in the correct order. In a word of four or more letters, it also stays if one adjacent key is the only error. An example is `evert` for `every`. This applies only to words with a maximum of 32 ASCII letters. If `OrthographicConsistency` is in the list, a `SpellCheck` edit that only changes letter case is also dropped, for example `zigbee` to `Zigbee`. An edit such as `THis` to `This` stays, because two capital letters at the start are a typing error.
- It drops a GECToR suggestion to add a comma after an initial `nah`, `yeah`, `yep`, or `nope` only if all these conditions apply:
  - The message does not end with a sentence terminator.
  - The first word after the opener does not end with a comma.
  - The text after the opener has no uppercase letters. This test ignores `I` as a word or in a contraction.
- The two rules count Unicode sentence terminators and ignore closing quotation marks after them.
- If the message has no terminal punctuation, `GF_FASTPATH_TERSE_CHAT_FILTER` removes selected GECToR edits before overlap resolution. It keeps the edits of the type `be` if `GF_GECTOR_CHAT_MIN_CONFIDENCE` has a limit for this type.
- The mid-sentence capitalization repair removes some GECToR capitalizations. With `GF_FASTPATH_PAIRED_CAPITALIZATION`, the bridge saves those at or above the confidence threshold. In `finalize`, the bridge pairs one with a selected punctuation edit that makes a sentence boundary. For example, it suggests `, they` → `. They` as one edit. It does not offer the saved capitalization alone or in a streaming preview. The standard reject suppression rules apply to the pair.

`GF_FASTPATH_SPELL_RANKING` is off by default. It drops some ambiguous Harper spelling suggestions before the merge, but only after GECToR completes successfully. The first two different candidates must have the same case-folded edit distance. All candidates must be two or more edits away. The source and each candidate must have 1 to 32 ASCII letters. After the fast-path repairs, the filter keeps the Harper suggestion if the list contains a conflicting GECToR candidate.

With the flag on, the Harper-only `/correct/stream` preview can show a suggestion that the GECToR frame drops. The filter can also change the LLM escalation decision because `ShouldEscalate` uses the filtered set.

In the fast-path test, CoNLL-14 F0.5 increased from 59.64 to 59.80. BEA dev F0.5 increased from 46.42 to 47.37. The bridge corrected the same 142 of 155 typos. The flag counts did not change: 13 of 155 clean inputs and 1 of 12 casual inputs.

With the flag off, suggestions touched 432 gold spelling spans in the two corpora. With the flag on, 14 of those spans had no suggestion. For 7 of the 14, the Harper candidate list included the correct word with the flag off.

`GF_GECTOR_MIN_CONFIDENCE` is off by default (`0`). The bridge hides each GECToR suggestion with a confidence below this value. An edit with a confidence equal to the value stays. The confidence is the model score of the first subword of the word.

The filter runs directly after each engine, before the capitalization repair and the merge. Thus a hidden GECToR edit cannot remove a Harper edit on the same span. The bridge does not keep a hidden capitalization for a pair. The response and the streaming preview use the same filter.

The fast-path test used `GF_FASTPATH_CHAT_FILTERS` and `GF_FASTPATH_PAIRED_CAPITALIZATION`. It gave these results:

| Metric | `0` | `0.7` |
|---|---:|---:|
| CoNLL-14 F0.5 | 59.72 | 60.77 |
| CoNLL-14 recall | 49.68 | 41.81 |
| BEA-2019 dev F0.5 | 46.76 | 47.85 |
| BEA-2019 dev recall | 42.44 | 34.47 |
| Clean British English inputs with suggestions | 13/155 | 7/155 |
| Casual inputs with suggestions | 1/12 | 0/12 |
| Synthetic typos corrected | 142/155 | 142/155 |

A value of `0.8` or more decreased F0.5 on the two corpora. The test did not use LLM escalation. With escalation on, a hidden edit can change the escalation decision. `GF_FASTPATH_SPELL_RANKING` ignores hidden edits when it looks for a conflicting GECToR candidate.

`GF_GECTOR_CHAT_MIN_CONFIDENCE` gives this filter a higher limit for each type of edit in chat messages. The source of these requests is `opencode` or `vencord`. Each edit has the first type that applies:

1. `punctuation`: the letters and digits stay the same, for example a comma or `dont` → `don't`.
2. `case`: a `GECTOR_TRANSFORM_CASE_*` rule, or only capital letters change.
3. `append`: the rule `GECTOR_APPEND`.
4. `delete`: the rule `GECTOR_DELETE`, or an empty replacement.
5. `form`: the other `GECTOR_TRANSFORM_*` rules.
6. `replace`: all other edits.

Four more types are parts of `append`, `replace`, and `form`. In a test with chat messages, most edits of `be`, `agreement`, and `typo` were correct. Most other edits of `append` and `replace` were incorrect, and most edits of `tense` too. A part without a limit of its own uses the limit of its type:

- `be`, a part of `append`: `am`, `is`, or `are` after a personal pronoun, for example `they` → `they are`.
- `agreement`, a part of `replace`: a change between `is` and `are`, `was` and `were`, `has` and `have`, `do` and `does`, `a` and `an`, `this` and `these`, or `that` and `those`.
- `typo`, a part of `replace`: the two words are one edit apart, or two edits in a word of five or more letters. It does not include a change between two prepositions. With two edits, it does not include a word that contains the other word, such as `cause` → `because`.
- `tense`, a part of `form`: a different form of a verb, but not a change between `go` and `goes`. In chat messages, GECToR frequently reads an order as the past: `take over again` → `took over again`.

An edit is not a `tense` edit if the sentence decides the form of the verb (`required_verb_form.go`). Then the limit of `form` applies:

- after a modal verb, a form of `do`, or the infinitive `to`: `can you checked` → `check`
- after a form of `be`: `he is work` → `working`
- after a form of `have`: `I haven't ran` → `run`
- without an auxiliary: `I seen it` → `saw`, `he send it` → `sent`
- with a word for a past time in the same clause: `yesterday I go` → `went`

If GECToR changes the two parts of a contraction, the edit has the lower confidence of the two. If GECToR adds a full stop and gives the next word a capital letter, the bridge shows the two edits or none of them. With this setting, chat messages and other requests do not share entries in the sentence cache.

**Advisory suggestions (`POST /correct`, `POST /correct/stream`):**

- Without advisory mode, the bridge skips Harper lints that have no candidate. With `advisory: true`, it keeps these lints and some ambiguous Harper spelling suggestions. Advisory mode does not use `GF_FASTPATH_SPELL_RANKING` to select them.
- A conflicting GECToR candidate prevents the bridge from making the spelling suggestion advisory.
- The bridge keeps advisory candidates out of usual edit selection and LLM routing. The sentence cache and singleflight key include advisory mode. The bridge checks advisory spans and applies the chat and dictionary filters. It also removes pairs that the user rejected.
- After it selects the usual edits and pairs capitalization, `finalize` drops each advisory candidate that overlaps a usual edit. A zero-width insertion also conflicts at the start or the end of an advisory span. The bridge marks the remaining advisories with `applyable: false`. A streaming preview uses the same selection rule without capitalization pairing or logging.
- The response sorts suggestions by span start in advisory mode. Candidate lists keep Harper's order. `applyable: false` tells clients not to use the first candidate as the default edit.
- The bridge marks advisory edit rows and includes their IDs in the full response for signals. Advisory edits do not change the logged corrected text or the quality score.

**LLM wire format selection:**
- `GF_LLM_FORMAT=grmr_native` → `prompt.Builder` renders the GRMR-V3 native completion format; `llm.Client` posts to `/v1/completions`.
- `GF_LLM_FORMAT=chat_instruct` (default) → `prompt.Builder` renders a chat-templated `system + user` block; `llm.Client` posts to `/v1/chat/completions`. `chat_template_kwargs:{enable_thinking:false}` is sent for reasoning-capable models.
- Both branches share `LLMClient.Complete(ctx, Prompt)` — the choice is captured in `Prompt.Template`.
- `Prompt.Temperature` is the sampling temperature the LLM client forwards to the wire. Correction / rephrase / tone leave it at the zero value (greedy — golden-eval stable, byte-identical wire payload). Completion sets a non-zero value (`GF_COMPLETE_TEMPERATURE`, default 0.4) so distinct inputs vary their continuations; the fixed `LLMSeed` keeps a given input's continuation stable across runs.

**Rephrase (`POST /rephrase`):**
1. `restserver.handleRephrase` decodes `rephraseRequest` — `bridge/internal/restserver/handlers.go`.
2. `Service.Rephrase` resolves the backend: `req.Override` → `s.rephraseDefaultBackend` → `s.llm` — `bridge/internal/correction/service.go` (`Rephrase`).
3. Up to 5 variants requested; non-empty unique responses returned as primary + alternatives. Surfaces LLM errors (no best-effort fallback). Does NOT log.

**Tone (`POST /tone`, off by default):**
1. `restserver.handleTone` decodes `toneRequest` — `bridge/internal/restserver/handlers.go`.
2. `Service.AnalyzeTone` resolves the backend (tone default → rephrase default → main LLM), checks the LRU `toneCache`, calls the LLM, parses the strict-JSON tag list, aggregates per-sentence tags for `granularity="sentence"`, and best-effort logs the event via `store.LogTone`. Backend/parse errors yield empty tags, never a 5xx.
3. The route returns 404 when `GF_TONE_ENABLED` is false.

**Completion (`POST /complete`, off by default):**
1. `restserver.handleComplete` decodes `completeRequest` (text required; optional `source`, `max_tokens`, `temperature`) — `bridge/internal/restserver/handlers.go`. Returns 404 when `GF_COMPLETE_ENABLED` is false.
2. `Service.Complete` looks up the per-(source+text) `completeCache` (`bridge/internal/correction/complete_cache.go`, content-addressed by `sha256(source|0|text)`). On a hit the memoized continuation is returned without an LLM round-trip. Temperature is NOT part of the cache key: the fixed `LLMSeed` makes one input map to one stable continuation, and caching keeps the ghost overlay from flickering on repeated pauses for the same text.
3. On a miss, `prompt.Builder.BuildComplete(text, source)` renders the chat prompt. The system prompt is source-scoped: `correction.SourceOpenCode` gets a coding-agent-instruction variant (`completeSystemPromptOpenCode`); every other source gets standard prose (`completeSystemPrompt`). The configured `GF_HARPER_DIALECT` seeds a spelling instruction (American/empty appends nothing — byte-identical to the pre-dialect baseline).
4. `Prompt.Temperature` resolves to the per-request `temperature` (when > 0) or `cfg.CompleteTemperature` (default 0.4). `llm.Client` forwards it on the wire.
5. Empty continuations are NOT cached (transient empty results stay retryable). Non-empty continuations are cached and returned.

**Synonyms (`GET /synonyms`):**
1. `restserver.handleSynonyms` → `Service.Synonyms` → `thesaurus.Lookup(word)`. Returns `[]` (always non-nil JSON) for unknown words, disabled feature, or nil thesaurus.

**Signal logging (`POST /signal`):**
1. `restserver.handleSignal` reads the edit `id`, the `signal`, and the optional `replacement` string. The string limit is 256 bytes. A `null` value is the same as a missing field.
2. `Service.Signal` checks the signal. `store.LogSignal` uses the replacement only for `accepted`.

**Stats (`GET /stats`):**
1. `restserver.handleStats` returns correction and signal counts, `top_issues`, `streak`, and `words_this_week`. It includes `cache_metrics` and optional `signal_rates`. The breaker can report `closed` before any request. `overedit_firings` omits rules with zero firings.

**Health (`GET /health`):**
1. `restserver.handleHealth` returns `{status:"ok", premium:true}` — used by bridge-native clients (Vencord, OpenCode, textchecker fork) to gate premium features.

**LT compatibility (`POST /v2/check`):**
1. `ltcompat.handler.handleCheck` parses the LT form-encoded request — `bridge/internal/ltcompat/handler.go`.
2. Calls `Service.Correct` per sentence.
3. Converts the bridge's byte-offset spans to UTF-16 code units (Java `String` semantics — the load-bearing detail of this adapter) and renders the LT `Matches` JSON shape including `software.premium` + per-rule `isPremium`. Zero-length insertions are widened onto an adjacent rune.

**gRPC RemoteRule (optional real-LT compose profile):**
1. `ltgrpc.Server.Match` iterates `req.GetSentences()`, calls `Service.Correct` per sentence, maps the result via `suggestionsToMatchList` — `bridge/internal/ltgrpc/server.go`, `mapping.go`.
2. Returns a `MatchResponse` with `SentenceMatches` aligned 1:1 with the request sentences (LT requires alignment; errors yield an empty `MatchList` to preserve alignment).

## Key Abstractions

**`correction.Service`:**
- Purpose: Single orchestrator owned by `main` and consumed by every transport. Exposes the LLM-only endpoints (`Rephrase`, `AnalyzeTone`, `Complete`) alongside the correction pipeline.
- Location: `bridge/internal/correction/service.go` (pipeline), `complete.go` (`Complete`), `tone.go` (`AnalyzeTone`), `rephrase.go` (`Rephrase`).
- The constructor uses the prompt builder, correctors, LLM client, store, base model, and escalation policy. Setters apply optional settings at startup. Each transport declares its own narrow service interface.

**`correction.Corrector`:**
- Purpose: Fast-path engine interface (`Name()`, `Correct(ctx, req) ([]Suggestion, error)`).
- Location: `bridge/internal/correction/interfaces.go`
- `buildFastPath` makes the engines in their own packages. GECToR uses `SetPasses` to set the inference limit. It remaps edits, then calls `mergePasses`.

**`correction.LLMClient`:**
- Purpose: Slow-path transport interface (`Complete(ctx, Prompt) (string, error)`).
- Location: `bridge/internal/correction/interfaces.go`
- Pattern: Pure transport — renders the prebuilt `Prompt` to wire, returns text. No prompt construction, no domain knowledge.

**`correction.NBestLLMClient` (optional capability):**
- `CompleteN` gives a maximum of `n` candidates for one prompt. The default `sequential` strategy sends one request for each candidate. Use `n_param` if the backend can supply multiple candidates in one request. A client without `NBestLLMClient` uses the single-output path.
- Location: `bridge/internal/correction/interfaces.go` and `bridge/internal/llm/client.go`.

**`correction.PromptBuilder`:**
- The builder makes prompts for correction, rephrase, tone, and completion. An empty GRMR-native `User` prompt is a skip signal for style and tone. The correction chat prompt includes optional dialect instructions, dictionary vocabulary, feedback examples, and adjacent sentences for reference. The completion prompt depends on the client source.
- Location: `bridge/internal/correction/interfaces.go` (interface), `bridge/internal/prompt/builder.go` (impl).

**`correction.Store`:**
- The store records corrections, edit rows, signals, and tone events. `SignalRates` queries `edits` for accepted and rejected totals by model and category.
- Location: `bridge/internal/correction/interfaces.go` (interface), `bridge/internal/store/sqlite.go` (impl, `modernc.org/sqlite`).

**`correction.Suggestion`:**
- Purpose: One proposed edit. Spans are byte offsets into the UTF-8 text (load-bearing for `applyAll`'s constant-time slice); clients convert to UTF-16 / character offsets as needed.
- Location: `bridge/internal/correction/types.go`
- Pattern: `Apply` is total and clamps on invalid spans; suggestions are always returned sorted by `Span.Start` ASC so `applyAll` can iterate last-to-first and keep earlier offsets valid.

**`EscalationPolicy`:**
- `ShouldEscalate` decides when to call the LLM. `SkipLLMForSpellingOnly` adds spelling to the trusted set. Trusted categories still use the normal confidence floor. The optional calibrated lookup applies only to the non-trusted `EscalateOnFastEdit` branch. Neither exception treats grammar as trusted.
- Location: `bridge/internal/correction/routing.go`

**`ConfidenceCalibrator`:**
- `ConfidenceCalibrator` returns a Laplace-smoothed acceptance rate by model and category. It measures observed feedback, not objective correctness. On a cold cache or with too few signals, display keeps the raw score. The cache can serve its previous snapshot during one background refresh.
- Location: `bridge/internal/correction/calibration.go` (types + `ConfidenceCalibrator.Calibrated`), `bridge/internal/correction/service.go` (`SetConfidenceCalibrator` / `SetEscalationCalibrator`).

**`MajorityEdits` (N-best merge):**
- `MajorityEdits` compares each candidate with the original and counts votes by `(Span.Start, Span.End, Replacement)`. Quorum is `n/2 + 1`, with integer division. Kept edits have `Confidence = votes/n` and `Model = ModelLLM`. The function sorts edits by the vote key.
- Location: `bridge/internal/correction/nbest.go`.

**`SemanticVerifier`:**
- Purpose: Post-LLM meaning-similarity gate. `Similarity(ctx, original, corrected) (float64, error)` returns a score in `[0,1]`; the service compares against a configured threshold and discards the rewrite on low similarity. Fails OPEN on every error condition (nil verifier, non-positive threshold, verifier error, identical text); the gate only ever blocks on a confident low-similarity score.
- Location: `bridge/internal/correction/interfaces.go` (interface), `bridge/internal/semverify/semverify.go` (impl, `//go:build cgo && ORT`).

**`RejectSuppressor`:**
- Purpose: Personalization-driven drop filter applied at finalize time. Reports whether a (word-level original, word-level suggestion) pair is on the user's rejected list (built from `Store.PersonalizationExamples.Rejected`, `Count>=3`). TTL-cached with stale-while-revalidate: an expired snapshot is served immediately while ONE background goroutine refreshes it (single-flight, capped at 5s) — the request path never blocks on SQLite. Context-blind at the word-pair level (a rejected pair suppresses that edit in every sentence); off by default.
- Location: `bridge/internal/correction/suppression.go`; consumed via `Service.SetRejectSuppressor`.

**`NamedOverEditRule` chain (extensible):**
- `DefaultNamedOverEditRules` contains six repair rules with stable IDs. The study and `/stats` use the same IDs.
- `SetOverEditRules` allocates the counter slice. When a rule changes text, `repairOverEdits` increases its counter. Startup can append the optional British spelling guard.
- Location: `bridge/internal/correction/overedit.go` (types + defaults), `bridge/internal/correction/dialect_repair.go` (VarCon-backed dialect rule).

**`CacheMetrics`:**
- `Service.CacheMetrics` reports sentence, tone, and completion cache hits and misses, shared work, breaker state, and repair counts. An absent cache reports zero. `omitempty` removes the repair-count map when no rule has fired. Breaker state uses the optional `BreakerState` method.
- Location: `bridge/internal/correction/cache_metrics.go` (types + `Service.CacheMetrics`), `bridge/internal/llm/resilience.go` (`circuitBreaker.State` + `*Client.BreakerState` / `*AnthropicClient.BreakerState`).

**LLM retry + circuit breaker (`llm.RetryConfig` / `llm.BreakerConfig`):**
- Purpose: Bounded transient retry (`RetryConfig{Enabled, MaxRetries, BaseDelay, MaxDelay}`) + consecutive-failure circuit breaker (`BreakerConfig{Enabled, FailureThreshold, Cooldown}`) wrapped around every LLM HTTP round-trip via `executeWithResilience`. Retry only triggers on `isTransientStatus` (HTTP 429 + 5xx; 4xx other than 429 is a permanent client-side problem and is never retried). Defaults are conservative: retry on (1 retry, 200-500ms jittered backoff) + breaker on (5 consecutive failures, 30s cooldown). The OPEN state fast-fails with a distinct `breakerOpenError` — a deliberate trade of latency for availability when a backend is genuinely down (a 30s HTTP timeout per request stacks unmanageably under load).
- Location: `bridge/internal/llm/resilience.go` (`RetryConfig`, `BreakerConfig`, `circuitBreaker`, `executeWithResilience`, `DefaultRetryConfig`, `DefaultBreakerConfig`, `breakerOpenError`, `*requestError`, `*statusError`, `isTransientStatus`, `jitterSleep`), `bridge/internal/llm/client.go` (`Client.retry`/`breaker` fields + `SetRetryConfig` / `SetBreakerConfig`), `bridge/internal/llm/anthropic.go` (mirrors `Client`). Wired in `bridge/cmd/grammarforge/main.go` (`llmRetryConfigFrom` / `llmBreakerConfigFrom` translators over `config.Config`'s `GF_LLM_RETRY_*` / `GF_LLM_BREAKER_*`).

## Entry Points

**Bridge binary:**
- Location: `bridge/cmd/grammarforge/main.go`
- Run `task bridge:build` for a local binary, or start the Compose stack. The release workflow builds bridge images for `linux/amd64` and `linux/arm64`.
- `main.go` loads config and opens the store and dictionary. It makes the service and starts the REST and gRPC listeners. `fastpath_ort.go` sets the GECToR pass limit.
- Startup calls `SetSentenceContext` with the config boolean. The display and routing settings can use one calibrator independently. Startup calls `SetNBest` only with an `NBestLLMClient`. The LLM factories apply the same retry and breaker settings to the default and override clients.

**`semverify-probe` binary:**
- Location: `bridge/cmd/semverify-probe/main.go` (`//go:build cgo && ORT`)
- Triggers: `docker run --rm grammarforge-bridge:dev /usr/local/bin/semverify-probe <modelPath> <fixtures.jsonl> <golden.jsonl>` (per the recipe in `eval/README.md`).
- Responsibilities: Run the in-process MiniLM verifier against the same pairs the Python calibration script scored and emit `id<TAB>cosine` TSV to stdout for downstream diff. Used to validate that `sentence-transformers/all-MiniLM-L6-v2` (Python) and `hugot`'s ONNX backend (Go) agree within ~0.02 per pair — otherwise the Python study is not a valid substitute for the real bridge path. Fixture pairs tagged `f<index>`, golden pairs `g<id>`.

**Browser extension:**
- Location: `clients/browser/src/entrypoints/content/index.ts`
- Triggers: `wxt dev` / `wxt build`; loaded on `<all_urls>` at `document_idle`.
- Responsibilities: Sole wirer of `input → api → overlay → signal`. Every timer and listener registered with the WXT `ctx` for clean teardown. Plain TS + native DOM in an open shadow root — no React (MV3 startup budget).

**Vencord plugin:**
- Location: `clients/vencord/src/index.ts`
- Triggers: `pnpm sync` (runs `scripts/build.mjs` + `scripts/sync-to-vencord.mjs`); loaded by Vencord's plugin manager when enabled.
- Responsibilities: Lifecycle (start/stop), settings (`bridgeUrl`, `allowRemoteBridge`, `realtimeDelayMs`, `acceptHotkey`, `rephraseHotkey`, `checkPastedText`), chat-bar button insertion order. All behaviour lives in `orchestrator.ts`.

**OpenCode TUI plugin:**
- Location: `clients/opencode/src/oc2-entry.ts`.
- Run `pnpm build` from `clients/opencode`. OpenCode loads the plugin from `clients/opencode/dist`. See the [plugin requirements](clients/opencode/README.md#install).
- The setup probes the composer before it starts the orchestrator. It registers the suggestion footer and composer key bindings with the host.

## Error Handling

**Strategy:** Fail-soft on every internal step; surface errors only at the request boundary when there is no fallback.

- **Fast corrector error:** logged at `Warn`, skipped; the next corrector still runs. The fast-path pipeline degrades gracefully to whatever subset of correctors loaded successfully.
- **LLM escalation error:** logged at `Warn`; fast-path suggestions are served unchanged. The `suspiciouslyTruncated` defense-in-depth (input ≥200 bytes AND output < ½ input length) catches backends that fail to report `finish_reason`/`stop_reason` and prevents a truncated completion from being diffed into mass-deletion suggestions; the truncation check runs once AFTER the 200 (never retried — retrying at the same sampling settings would just regenerate the same-shape truncated output).
- **LLM transient retry budget exhausted:** the retry layer (`executeWithResilience` in `bridge/internal/llm/resilience.go`) makes at most `1 + MaxRetries` HTTP attempts on 429/5xx/network-level errors with jittered backoff inside `[BaseDelay, MaxDelay]`; once exhausted the final error is wrapped (`*requestError` / `*statusError`) and surfaced like any other LLM error above. The breaker has already recorded the failure by the time the function returns, so a flapping backend can fast-fail subsequent requests instead of stacking timeouts.
- **LLM breaker open:** `executeWithResilience` short-circuits via `breakerOpenError` (a distinct error type — `"<label>: circuit breaker open (backend failing repeatedly); fast-failing instead of stacking timeouts"`) WITHOUT a network round-trip; the caller maps it like any LLM error. Operationally this trades latency for availability: when the configured LLM is genuinely down, requests fall back to the fast path in <1ms instead of paying one full 30s HTTP timeout each.
- **Semantic-verifier error:** logged at `Warn`; the LLM output is passed through unchanged (the service fails OPEN). The gate only ever blocks on a confident low-similarity score; a broken verifier can never produce a false-positive on its own.
- **Reject-suppressor refresh error:** logged at `Warn`; the last-good pair set is kept and `builtAt` is reset so the next call retries. A persistent store failure must not silently turn suppression off forever, but also must not hot-loop the store on every keystroke the way a synchronous cache would.
- **Store error during logging:** logged at `Error`; the suggestions are returned without edit IDs (so `/signal` cannot reference them this request). Logging is best-effort — never fails the request.
- **Sentence-level error:** logged at `Warn`, sentence is skipped. Only when EVERY sentence failed does the aggregate surface an error so the LLM-only mode keeps its error contract.
- **Rephrase error:** surfaced to the caller (no fast path to fall back to; rephrase is a chat-model feature).
- **Tone error:** swallowed; tone is advisory — returns empty tags rather than failing the request.
- **Completion error:** surfaced to the caller (no fast path; completion is a chat-model feature). The handler maps it to `502 Bad Gateway`. Completion is never logged to the store (no signal lifecycle).
- **User dictionary path error:** The bridge stops at startup if it cannot open or write the configured dictionary.
- **Thesaurus missing:** logged at `Warn`, `/synonyms` returns empty arrays until the operator runs `bridge/scripts/fetch-thesaurus.sh`. Never crashes startup.
- **Request body >256 KiB:** rejected by `MaxBytesReader`; handlers' `decodeStrict` maps the read error to `400 Bad Request`.
- **Truncated style output:** logged at `Warn`; the grammar result is returned unchanged.
- **Sentence cache write error:** none — the cache is in-memory.
- **Completion cache write error:** none — the cache is in-memory; empty continuations are not cached (transient failures stay retryable on the next request).

## Cross-Cutting Concerns

**Logging:** `slog.Default()` with a JSON handler on stdout (`bridge/cmd/grammarforge/main.go`). Level controlled by `GF_LOG_LEVEL` (`debug`/`info`/`warn`/`error`). Secrets (`api_key`, `LLMAPIKey`, `RephraseAPIKey`, `ToneAPIKey`) are NEVER logged — the `correction.Service.Signal` / `Rephrase` / `AnalyzeTone` paths take them as struct fields and never put them in a log record. LLM line output is suppressed (the `*slog.LevelWarn` minimum prevents accidental content leakage from default-info level).

**Caching:**
- Sentence cache (`bridge/internal/correction/sentence_cache.go`): per-sentence LRU. `GF_SENTENCE_CACHE_SIZE` defaults to 2048 entries. A value of 0 disables it. On a miss, the service runs `correctOnce`.
- Tone cache (`bridge/internal/correction/tone_cache.go`): per-text-unit LRU keyed on `(modelKey, text)`. Capacity via `GF_TONE_CACHE_SIZE` (default 512).
- Completion cache (`bridge/internal/correction/complete_cache.go`): per-(source+text) LRU keyed on `sha256(source|0|text)`. Capacity via `GF_COMPLETE_CACHE_SIZE` (default 512, 0 disables). Completion has no fast path, so this cache is the only LLM-call elision on `/complete`. Temperature is NOT part of the key (the fixed `LLMSeed` makes a given input map to one stable continuation). Source is part of the key because the completion prompt is source-scoped (OpenCode coding-agent vs prose). Empty continuations are not cached (transient empty results stay retryable).
- Personalisation cache (`bridge/internal/personalization/cache.go`): TTL-cached snapshot of the signal log read by the prompt builder; the prompt builder never blocks on a slow store.
- Reject-suppressor cache (`bridge/internal/correction/suppression.go`): TTL-cached, stale-while-revalidate snapshot of the user's rejected `EditPair`s (Count>=3), keyed with `Count` zeroed so map equality treats `Count>=3` and `Count>=7` as the same key. Capacity is unbounded; freshness is TTL-bounded (`GF_REJECT_SUPPRESSION_TTL_SECONDS`, default 300s). On expiry the prior set is served while ONE background goroutine refreshes (single-flight — N concurrent cold-window calls collapse to one store query). Refresh is detached from any caller context and capped at 5s.
- Confidence calibration uses one shared snapshot of `Store.SignalRates`. Display and routing can use it independently. `Service.finalize` logs raw confidences before any display change. The routing lookup does not set response confidence.
- Semantic-verifier session (`bridge/internal/semverify/semverify.go`): one `hugot.Session` + one `FeatureExtractionPipeline` held for the process lifetime (released on shutdown via the `Close()` returned by `buildSemanticVerifier`). The verifier itself is not a cache — every LLM response incurs one ONNX forward pass — but the underlying embeddings are deterministic, so a verification-then-diffusion pipeline is idempotent under the request cache.
- User dictionary hot-reload (`bridge/internal/harperffi/userdict_watch.go`): mtime-checked on every read so external edits are picked up without a restart.
- Dialect lexicon (`bridge/internal/correction/dialect_lexicon.go`): the embedded VarCon-derived `dialect_lexicon_british.txt` is parsed lazily into a map on the first `BritishLexicon()` call and cached via `sync.Once`. Construction is on-demand: deploys that never call this (when `GF_DIALECT_SPELLING_GUARD` is off, or when the deploy is American) never pay the parse cost — the embed bytes are not parsed at startup.
- Singleflight dedup (`bridge/internal/correction/service.go`): `Service.sf` is a `golang.org/x/sync/singleflight.Group` wrapping both the per-sentence `correctOnce` AND the whole-text `Correct` path. Concurrent identical-key requests race onto ONE real execution; piggybacked callers atomically increment `sfDedupCount` (recovered by `Service.CacheMetrics()` as `singleflight_dedup`). The downstream logging (`finalize` → `store.LogCorrection`) still runs once per request — the goal is to avoid double-paying the LLM/CPU cost, not to silently merge audit rows.
- LLM retry + circuit breaker (`bridge/internal/llm/resilience.go`): one `circuitBreaker` per `*Client` / `*AnthropicClient` instance (the default backend and each rephrase/tone override each get their own — a dead override backend must not trip the default's breaker). The breaker's metrics-friendly state string is exposed via `BreakerState()` and consumed opportunistically by `Service.CacheMetrics()` through the local `breakerStater` interface — so `/stats` shows `"closed"` / `"open"` / `"half_open"` whenever an `llm.Client` (or Anthropic client) is wired, and silently omits the field for the fakes used in `correction` package tests. Retries (bounded, default 1 retry) and the breaker (default 5-consecutive-failure threshold, 30s cooldown) are off by default at the package layer but on by default at the binary — `main.go` wires `GF_LLM_RETRY_*` / `GF_LLM_BREAKER_*` knobs into every `New` / `NewAnthropic` call.
- The default Compose service sets llama.cpp to release the model from memory after 300 seconds without requests. The bridge does not control that timer.

**Storage:**
- SQLite uses the pure-Go `modernc.org/sqlite` v1.63.0 driver. `GF_DB_PATH` defaults to `/data/corrections.db`. The `edits` table stores one row for each edit with `signal` and `signal_ts`. The store calculates signal rates from that table on request.
- User dictionary: one word per line at `GF_HARPER_USER_DICT` (default `/data/user-dict.txt`).
- Moby thesaurus: one-time load from `GF_THESAURUS_PATH`; in-memory frozen lookup map.
- All persistence paths under `data/`, `models/`, `adapters/`, `ngrams/` are gitignored. `models/` + `ngrams/` never committed.

**Privacy invariants:**
- NO telemetry, analytics, or cloud calls of our own on any correction path.
- The ONLY outbound traffic is to the user-configured LLM endpoint (`GF_LLM_BASE_URL`), defaulting to local llama.cpp in the compose stack.
- No auth, no multi-user machinery, no cloud sync.

**Build-tag split:**
- Real binary: `-tags ORT` with `CGO_ENABLED=1`, native libs in `bridge/native/`. `bridge/cmd/grammarforge/fastpath_ort.go` (build tag `cgo && ORT`) constructs Harper + GECToR AND the MiniLM semantic verifier (mirrors the corrector build pattern: load failure logs Warn and returns `(nil, no-op)`).
- CI / lite build: `bridge/cmd/grammarforge/fastpath_stub.go` (build tag `!cgo || !ORT`) returns no fast-path correctors and no verifier — service runs LLM-only. When `GF_SEMANTIC_VERIFIER=true` is set on a stub binary, the stub logs Warn so the misconfiguration surfaces in the boot log. Keeps `go build` green in environments without `libharper_c.so` or `libonnxruntime.so`.
- `semverify/cosine.go` is tag-free pure math so the package always compiles; the ONNX-backed `Verifier` lives in `semverify/semverify.go` behind `cgo && ORT` (same as GECToR).
- `cmd/semverify-probe/main.go` requires CGo and `-tags ORT`. `cmd/overedit-fired/main.go` needs neither. For each golden case, `overedit-fired` tests rules in registry order and writes `caseID<TAB>ruleID` for each firing. The per-rule study reads this as its negative set.

**Format conventions:**
- Bridge spans are BYTE offsets into UTF-8 text (load-bearing for `applyAll`).
- LT-compat adapter converts to UTF-16 code units (Java `String` semantics) — the single most important detail of `ltcompat`.
- A suggestion with `applyable: false` can have an empty `replacements` list. If this list has candidates, the user must select one before the client applies it.
- `correction.Suggestion` does not include `category` in JSON when the value is `CategoryGrammar` (the empty string).
