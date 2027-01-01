<p align="center">
  <img src="handoff/assets/grammarforge-mark.svg" alt="GrammarForge" width="120">
</p>

<p align="center">
  <strong>Self-hosted grammar checking. Local by default.</strong>
</p>

<p align="center">
  <a href="https://github.com/legion-works/grammar-forge/actions/workflows/ci.yml?branch=dev"><img src="https://github.com/legion-works/grammar-forge/actions/workflows/ci.yml/badge.svg?branch=dev" alt="CI"></a>
  <img src="https://img.shields.io/badge/go-1.26%2B-00ADD8" alt="Go 1.26+">
  <img src="https://img.shields.io/badge/license-AGPL--3.0-blue" alt="License: AGPL-3.0">
  <img src="https://img.shields.io/badge/platform-self--hosted%20%C2%B7%20Docker-informational" alt="Self-hosted">
</p>

---

GrammarForge runs Harper and GECToR in the Go bridge. For some text, the bridge also sends requests to a language model (LLM). The bridge uses the LanguageTool protocol. GrammarForge has clients for browsers, Discord, and OpenCode.

## How it works

- **Local by default.** GrammarForge does not send telemetry or analytics. The default Compose stack uses a local llama.cpp service. If you configure a remote LLM endpoint, the bridge sends text there.
- **Fast path before escalation.** On a cache miss, the bridge runs the configured fast-path engines. By default, the LLM reviews fast-path edits. It can also review longer text with no fast-path edits.
- **Backend options.** The bridge uses an OpenAI-compatible API. To use vLLM, Ollama, or LM Studio, change the backend settings.
- **Local feedback.** The model prompt can include examples of accepted and rejected edits. To suppress edits that agree with prior rejections, set `GF_REJECT_SUPPRESSION=true`.

### Pipeline

| Stage | Engine | Examples |
|---|---|---|
| Fast path | Harper 3.5.0 (Rust, in-process) | grammar, spelling, punctuation |
| Fast path | GECToR-2024 (ONNX INT8, in-process) | agreement, articles, tense, plurals |
| Escalation | OpenAI-compatible LLM | review of the input text and fast-path edits |

The bridge caches sentence results. The repair rules correct some unwanted LLM changes before the bridge makes suggestions.

### Clients

| Client | |
|---|---|
| Browser extension (WXT MV3, Chrome + Firefox) — overlay, rephrase, synonyms, stats | Ready |
| Vencord plugin — Discord composer underlines, popover, dictionary, rephrase | Ready |
| OpenCode 2 TUI plugin: composer underlines and a suggestion footer | Beta |
| Any LanguageTool client — the bridge serves `POST /v2/check` natively | Ready |

### Other bridge operations

The bridge also has rephrase alternatives, offline synonyms (Moby Thesaurus), a user dictionary, and correction statistics. The `/tone` and `/complete` routes are off by default. The optional British spelling guard repairs some US spelling changes.

## Quickstart

Docker, an NVIDIA GPU, and the NVIDIA Container Toolkit are necessary for the default stack.
Run `./scripts/preflight-gpu.sh` before you download the models.
The script checks if Docker lists the NVIDIA runtime. It does not test GPU access.
If the result is inconclusive, the script shows a command to test GPU access with a local image.
See [CPU-only](#cpu-only) to run with or without an LLM on a system without a GPU.

Install `python3` or `jq` so the fetch script can prepare the GECToR configuration.
Before you start the bridge, [prepare the data directory](#bridge-data-ownership).

```bash
# 0. Download the model assets and native libraries.
./scripts/fetch-models.sh

# 1. Start the bridge and llama.cpp
docker compose up -d

# 2. Check the bridge
curl http://localhost:8000/health
curl -s -X POST http://localhost:8000/v2/check -d "text=I has three cats" -d "language=en-US"
```

To use a different backend, set `GF_LLM_BASE_URL`, `GF_LLM_MODEL`, and `GF_LLM_FORMAT` in `services.bridge.environment` in a Compose override. A shell export alone does not change the values in the Compose file.

### Bridge data ownership

Run these commands from the repository directory as your usual user, not as root. Use the same user each time you start the bridge.

```sh
mkdir -p ./data
export GF_UID="$(id -u)" GF_GID="$(id -g)"
```

Compose uses `1000:1000` if you do not set `GF_UID` and `GF_GID`.
If your IDs are different, export them each time or set them in the Compose `.env` file.

On Linux, the `id` commands above apply to rootful Docker without user namespace remapping.
With rootless Docker, run `export GF_UID=0 GF_GID=0` if the Docker daemon user owns `./data`.
Container UID and GID `0` map to the Docker daemon user's IDs on the host.
If you use `userns-remap`, give the mapped host IDs write access to `./data`.

If an earlier installation left `./data` or its files owned by root, stop the stack before you start the new version. Run this command to change the owner without replacing the database or dictionary:

```sh
sudo chown -R "$(id -u):$(id -g)" ./data
```

Set the IDs as shown above, then start the stack again.
The current bridge stops and logs an error if it cannot write to the database or dictionary.
Earlier bridge images can start with read-only data.
Run `docker compose logs bridge` to see which path to check.

The image runs as root unless you set a user.
In a custom Compose file, give the non-root user write access to the host directory at `/data`.
For a custom dictionary, use a `bind mount` for its parent directory, not the file.
Give the bridge write access to that directory. Dictionary updates replace the file.

### macOS (Apple Silicon / Metal)

The release workflow builds bridge images for `linux/amd64` and `linux/arm64`.
To run the bridge without Docker, see [Native macOS bridge](#native-macos-bridge-apple-silicon).
On macOS, run llama.cpp on the host to use Metal:

Keep host port `8080` off untrusted networks. The example lets the container connect to the backend at the host address.

```bash
# 1. Install llama.cpp via Homebrew
brew install llama.cpp

# 2. Provision the model (or point at an existing GGUF)
./scripts/fetch-models.sh

# 3. Start llama.cpp with Metal
llama-server \
  -m ./models/llm/gemma-4-E4B-it-qat-UD-Q4_K_XL.gguf \
  --alias gemma-4-E4B-it-qat-Q4_K_XL \
  --host 0.0.0.0 \
  --port 8080 \
  -ngl 99
```

Save this override as `docker-compose.override.yml`:

```yaml
services:
  llamacpp:
    profiles: ["disabled"]
  bridge:
    environment:
      GF_LLM_BASE_URL: "http://host.docker.internal:8080/v1"
      GF_LLM_MODEL: "gemma-4-E4B-it-qat-Q4_K_XL"
      GF_LLM_FORMAT: "chat_instruct"
```

If the default stack is active, stop it before you switch backends.
[Prepare the data directory](#bridge-data-ownership), then start the stack with the override.
Do not set `COMPOSE_PROFILES=disabled` or `--profile disabled`.

```bash
docker compose -f docker-compose.yml -f docker-compose.override.yml up -d
```

### Native macOS bridge (Apple Silicon)

This package runs the fast path (Harper and GECToR) as a usual program. Docker, Homebrew, and administrator rights are not necessary. macOS 15 or newer and approximately 1 GB of disk space are necessary.

Each release has the archive `grammarforge-bridge-VERSION-macos-arm64.tar.gz`. Replace `VERSION` with the release version:

```bash
curl -fLO https://github.com/legion-works/grammar-forge/releases/download/grammar-forge-vVERSION/grammarforge-bridge-VERSION-macos-arm64.tar.gz
tar -xzf grammarforge-bridge-VERSION-macos-arm64.tar.gz
./grammarforge-bridge-VERSION-macos-arm64/install.sh
curl http://127.0.0.1:8000/health
```

The installer downloads the GECToR model (361 MB) and checks its digests. If you have the model files, use `install.sh --model-dir DIR`.
The bridge starts at each login and starts again after a crash. It listens only on `127.0.0.1`.
If no person is logged in at the screen, the installer tests the bridge and tells you that it starts at the next login.

**Update.** Run `install.sh` from the new archive. It keeps your data and settings. If the new version does not become healthy, the installer starts the earlier version again.

**Files.** The installer uses these paths in your home directory:

| Path | Contents |
|---|---|
| `~/Library/Application Support/GrammarForge/settings.env` | Settings. An update does not change this file. |
| `~/Library/Application Support/GrammarForge/data/` | Correction database, user dictionary, and optional thesaurus. |
| `~/Library/Application Support/GrammarForge/models/` | GECToR model, and a copy of it for the low-memory mode. |
| `~/Library/Application Support/GrammarForge/versions/` | Installed version and the version before it. `current` shows the active version. |
| `~/Library/LaunchAgents/com.grammarforge.bridge.plist` | Start at login. |
| `~/Library/Logs/GrammarForge/` | Logs, approximately 10 MB at most. |

The settings file selects British English and no LLM. See [Bridge configuration](#bridge-configuration) for the settings. After a change, restart the bridge:

```bash
launchctl kickstart -k "gui/$(id -u)/com.grammarforge.bridge"
```

**Move your data.** Stop the bridge on the first computer, and copy its full `data/` directory to the Mac. If you do not stop it, the copy can miss the last corrections. Set `OLD_DATA` to the copy. The first step checks the database and changes nothing on the Mac:

```bash
OLD_DATA="$HOME/Downloads/data"
DATA="$HOME/Library/Application Support/GrammarForge/data"
cp "$OLD_DATA/corrections.db" "$DATA/new.db"
if [ -f "$OLD_DATA/corrections.db-wal" ]; then cp "$OLD_DATA/corrections.db-wal" "$DATA/new.db-wal"; fi
sqlite3 "$DATA/new.db" "PRAGMA wal_checkpoint(TRUNCATE); PRAGMA quick_check;"
```

If the last line of the output is not `ok`, stop and copy the directory again. If it is `ok`, stop the bridge on the Mac and replace the database. The old database and dictionary stay in the directory with the date in their names:

```bash
launchctl bootout "gui/$(id -u)/com.grammarforge.bridge"
DAY="$(date +%Y%m%d-%H%M%S)"
sqlite3 "$DATA/corrections.db" "PRAGMA wal_checkpoint(TRUNCATE);"
mv "$DATA/corrections.db" "$DATA/corrections-$DAY.db"
rm -f "$DATA"/corrections.db-* "$DATA"/new.db-*
mv "$DATA/new.db" "$DATA/corrections.db"
mv "$DATA/user-dict.txt" "$DATA/user-dict-$DAY.txt"
cp "$OLD_DATA/user-dict.txt" "$DATA/user-dict.txt"
launchctl bootstrap "gui/$(id -u)" "$HOME/Library/LaunchAgents/com.grammarforge.bridge.plist"
```

For offline synonyms, also copy `mthesaur.txt` if the first computer has it.

**Remove.** The first command keeps your data and settings. The second command also deletes them:

```bash
"$HOME/Library/Application Support/GrammarForge/current/install.sh" uninstall
./grammarforge-bridge-VERSION-macos-arm64/install.sh uninstall --purge
```

To build the package on a Mac, install Go, Rust, and the Xcode command line tools. Then run `scripts/build-macos-bridge.sh`.

### CPU-only

[Prepare the data directory](#bridge-data-ownership) before you run Compose.
Then select one of these options:

**Option A: fast path only.** Harper and GECToR run on the CPU. No LLM or GPU is necessary.

Install `python3` or `jq`, then download the GECToR bundle:

```bash
./scripts/fetch-models.sh --gector-only
```

Save this as `docker-compose.override.yml`:

```yaml
services:
  llamacpp:
    profiles: ["disabled"]
  bridge:
    environment:
      GF_LLM_BASE_URL: "http://127.0.0.1:9/v1"
      GF_LLM_RETRY_ENABLED: "false"
      GF_ESCALATE_ON_FAST_EDIT: "false"
      GF_ESCALATE_MIN_CONFIDENCE: "0"
      GF_ESCALATE_MAX_SENTENCE_LEN: "1000000"
      GF_ESCALATE_MIN_WORDS: "1000000"
```

This address must not answer: make sure no service listens on port 9 in the bridge container.
Do not set `GF_REPHRASE_*`, `GF_TONE_*`, or `GF_COMPLETE_ENABLED`. Do not use a rephrase backend override or enable picky mode in a client.
The bridge gives a connection error for `/rephrase` without a retry. The `/tone` and `/complete` routes stay off.

If the default stack is active, stop it first. Do not use `--profile disabled` or set `COMPOSE_PROFILES=disabled`.

```bash
docker compose -f docker-compose.yml -f docker-compose.override.yml up -d bridge
```

The fast-path-only results use bridge image 0.2.2. The full pipeline results are from the July baseline with an LLM.

| Metric | Fast path only | Full pipeline (July) |
|---|---:|---:|
| CoNLL-14 F0.5 | 58.98 | 60.53 |
| BEA-2019 dev F0.5 | 45.21 | 42.29 |
| JFLEG dev GLEU | 0.4091 | 0.4109 |
| Clean-text false-positive rate | 20.0% (31/155) | 11.6% (18/155) |

Correction quality on these tests is almost the same. The fast path suggests more edits to correct text. Its median latency was about 36 to 51 ms across the tests. On the clean-text and JFLEG tests, this was roughly one third of the July median latency. No GPU is necessary.

For Discord and other casual chat, set `GF_FASTPATH_CHAT_FILTERS` and `GF_FASTPATH_PAIRED_CAPITALIZATION` to `"true"` in `services.bridge.environment`. See [Bridge configuration](#bridge-configuration). The default configuration keeps the two settings off.

The table shows fast-path-only results for Harper 2.4.0. [Architecture](ARCHITECTURE.md#harper-fast-path) compares these results with Harper 3.3.0.

| Configuration | CoNLL-14 F0.5 | BEA-2019 dev F0.5 | Clean sentences with false positives | Casual subset |
|---|---:|---:|---:|---:|
| Two settings off | 58.98 | 45.21 | 31/155 | 11/12 |
| Chat filters only | 58.98 | 45.57 | 16/155 | 1/12 |
| Chat filters and paired capitalization | 59.41 | 45.98 | 16/155 | 1/12 |

With the chat filters on, paired capitalization added 94 correct edits on a held-out sample of 6,000 W&I sentences.

**Option B: CPU llama.cpp.** Save this as `docker-compose.override.yml`. Use Docker Compose 2.24.4 or newer. The `!reset` tag removes the GPU reservation from the base file.

```yaml
# docker-compose.override.yml
services:
  llamacpp:
    image: ghcr.io/ggml-org/llama.cpp:server
    deploy: !reset null
```

Start the stack with `docker compose -f docker-compose.yml -f docker-compose.override.yml up -d`.

**Option C: a different OpenAI-compatible endpoint.** Use the host-backend override above. Set the URL, model name, and request format for your server.

### Bridge configuration

| Setting | Default | Effect |
|---|---|---|
| `GF_HARPER_ENABLED` | `true` | Runs Harper in the native build. |
| `GF_HARPER_MARKDOWN` | `true` | Parses the input as Markdown. |
| `GF_HARPER_IGNORE_LINK_TITLE` | `false` | Skips Markdown `link titles`. |
| `GF_HARPER_DIALECT` | `american` | Selects `american`, `british`, `canadian`, `australian`, or `indian`. Harper uses American English for unknown values. |
| `GF_HARPER_MAX_INPUT_LEN` | `0` | Sets the maximum number of input bytes for a Harper check. A value of `0` gives no limit. |
| `GF_HARPER_USER_DICT` | `/data/user-dict.txt` | Sets the path to the user dictionary. |
| `GF_HARPER_DISABLED_RULES` | Empty | Disables more Harper rules by key. Use a comma-separated list. |
| `GF_HARPER_CHAT_DISABLED_RULES` | Empty | Hides more Harper rules by key, only for requests with the source `opencode` or `vencord`. Use a comma-separated list. `GF_FASTPATH_CHAT_FILTERS` must be on. An example is `SentenceCapitalization,OrthographicConsistency,Spaces`. With `OrthographicConsistency`, `SpellCheck` suggestions that only change letter case are also hidden, but `THis` to `This` stays. |
| `GF_FASTPATH_CHAT_SKIP_CAPITALS` | `false` | Hides each suggestion that only changes the letter case, such as `claude` to `Claude`. Applies only to requests with the source `opencode` or `vencord`. `GF_FASTPATH_CHAT_FILTERS` must be on. With this setting, it is not necessary to add the rules for capital letters to `GF_HARPER_CHAT_DISABLED_RULES`. `THis` to `This` stays. |
| `GF_HARPER_ENABLED_RULES` | Empty | Enables Harper rules by key. Use a comma-separated list. The bridge applies this setting last. |
| `GF_AFRIKAANS_SENTENCES` | `skip` | With `skip`, a sentence in Afrikaans gets no suggestions. The English sentences in the same message keep their suggestions. With `check`, the bridge checks Afrikaans as if it is English. For other values, the bridge uses `skip` and logs a warning. |
| `GF_FASTPATH_CHAT_FILTERS` | `false` | Removes selected chat and code edits before overlap resolution in responses and streaming previews. Keeps Discord markup and ignores edits that only change Unicode format characters. |
| `GF_FASTPATH_TERSE_CHAT_FILTER` | `false` | Applies only to messages that do not end with a sentence terminator. Hides GECToR edits that add an article or a function word. Also hides GECToR edits that change a comma to a period. |
| `GF_FASTPATH_PAIRED_CAPITALIZATION` | `false` | Pairs a GECToR capitalization that the repair removed with punctuation that adds a sentence boundary. The bridge offers the pair as one edit in the response, not in previews. `GF_CAPITALIZATION_FIX` must be `true`. |
| `GF_FASTPATH_PAIRED_CAPITALIZATION_MIN_CONFIDENCE` | `0.85` | Minimum confidence of the GECToR capitalization, not of the punctuation. If the value is not in `[0,1]`, the bridge uses the default. |
| `GF_FASTPATH_SPELL_RANKING` | `false` | Drops some ambiguous Harper spelling suggestions after GECToR completes. |
| `GF_GECTOR_LOW_MEMORY` | `false` | Uses approximately 350 MB less private memory and more time for each check. To prepare the model, run `go run ./cmd/map-weights MODEL_DIR/model.onnx MODEL_DIR` in `bridge/`. Without the prepared files, the bridge uses the usual model file and logs a warning. The native macOS package sets this to `true`. |
| `GF_GECTOR_SPLIT_CONTRACTIONS` | `true` | Gives GECToR `did n't` for `didn't`, as in its training text. Also applies to `'s`, `'m`, `'re`, `'ve`, `'ll`, and `'d`. With `false`, GECToR frequently removes the negation. It can also add a second pronoun. The suggestions keep the positions and the apostrophes of the input text. |
| `GF_GECTOR_MIN_CONFIDENCE` | `0` (off) | Hides GECToR suggestions with a confidence below this value. If the value is not in `[0,1]`, the bridge uses the default. In the fast-path test, `0.7` gave a higher F0.5 and a lower recall. |
| `GF_GECTOR_CHAT_MIN_CONFIDENCE` | empty (off) | Higher limits for each type of GECToR edit, only for requests with the source `opencode` or `vencord`. Example: `replace=off,typo=0.90,agreement=0.80,append=off,be=0.85,delete=off,form=0.85,tense=off,case=0.90,punctuation=off`. The types are `punctuation`, `case`, `append`, `delete`, `form`, and `replace`. `typo` and `agreement` are parts of `replace`, `be` is a part of `append`, and `tense` is a part of `form`. `tense` is a different form of a verb, such as `sent` for `send`. A change of only the ending of the present tense, such as `goes` for `go` or `walk` for `walks`, stays in `form`. An edit also stays in `form` if the sentence decides the form of the verb: `he is work`, `can you checked`, `I seen it`, `yesterday I go`. A part without a limit uses the limit of its type. `off` hides all edits of the type. The higher of this limit and `GF_GECTOR_MIN_CONFIDENCE` applies. If one part is incorrect, the bridge uses none of these limits and logs a warning. |
| `GF_AUTO_VOCABULARY_MIN_FLAGS` | `0` (off) | Hides Harper `SpellCheck` suggestions for words with at least this many recorded flags and no accepted edits. The bridge rejects negative values. |
| `GF_AUTO_VOCABULARY_TYPO_GUARD` | `true` | Keeps suggestions for typing errors. An edit is an insertion, deletion, substitution, or swap of adjacent letters. For `GF_AUTO_VOCABULARY_MIN_FLAGS`, a typing error is one edit from a recorded first candidate of Harper, or a maximum of a quarter of the word. For `GF_AUTO_VOCABULARY_MIN_IGNORED`, it is one edit from the candidate. A substitution counts only for two adjacent keys, in a word of four or more letters. The check ignores case. |
| `GF_AUTO_VOCABULARY_MIN_IGNORED` | `0` (off) | Hides Harper `SpellCheck` suggestions for words with an `ignored` signal in a minimum of this many recorded corrections and no accepted edits. A word stays hidden until the bridge records an accepted edit for an earlier suggestion. The bridge rejects negative values. |
| `GF_FASTPATH_SKIP_UNFINISHED_WORD` | `false` | Hides Harper `SpellCheck` suggestions and GECToR suggestions that end at the last word. Applies only if no character follows the word and it is the start of a longer dictionary word. The check ignores case and includes the user dictionary. |
| `GF_FASTPATH_SKIP_NON_PROSE_SPELLING` | `false` | Hides Harper `SpellCheck` suggestions for words in file names, paths, flags, user names, and code. Also hides them for a word directly after a full stop, such as `end.Next`. A single hyphen between two words does not hide a suggestion. |
| `GF_FASTPATH_SKIP_NAME_SPELLING` | `true` | Hides Harper `SpellCheck` suggestions for a word that starts with a capital letter, if no suggested word is near it. Names such as `Knysna` get no mark. Set `false` to see these suggestions. |
| `GF_FASTPATH_CHAT_SKIP_DISTANT_SPELLING` | `false` | Hides Harper `SpellCheck` suggestions for a word if no suggested word is near it, only for requests with the source `opencode` or `vencord`. Examples: `sonoff` with the suggestion `snuff`, and `usb` with `use`. Suggestions for small typing errors such as `untill` and `caht` stay. |

Use `true` or `1` to turn a setting on, and `false` or `0` to turn it off. If the bridge cannot read a value, it logs a warning at startup. The warning gives the setting, its value, and the value that the bridge uses. For a number or a time, the bridge uses the default. For a `true` or `false` setting, the bridge uses `false`, also if the default is `true`.

`QuestionVerbAgreement` is on by default. It corrected 8 more of 30 Harper examples. It did not add flags on negative examples or British clean sentences. To turn it off, set `GF_HARPER_DISABLED_RULES=QuestionVerbAgreement`.

In British English, `PreferIse` suggests `organise` for `organize`. If you use Oxford spelling, set `GF_HARPER_DISABLED_RULES=PreferIse`.

See [Harper fast path](ARCHITECTURE.md#harper-fast-path) for the rules that the bridge disables by default.
Rule keys are case-sensitive. At startup, the bridge logs the setting and each unknown key. An unknown key does not change the rule set.

### Ports

| Service | Host | Endpoint |
|---|---|---|
| Bridge REST | `localhost:8000` | `/correct`, `/correct/stream`, `/rephrase`, `/tone`, `/complete`, `/synonyms`, `/dictionary`, `/dictionary/{word}`, `/signal`, `/health`, `/stats`, `/v2/check`, `/v2/languages` |
| Bridge gRPC | `localhost:8082` | LT `RemoteRule` (only used by the optional LanguageTool profile) |
| LanguageTool | `localhost:8081` | optional compose profile, for LT's native Java rules on top |
| llama.cpp | internal only | clients hit the bridge, never the LLM |

### API rule IDs

The optional `ruleId` field in `/correct` and `/correct/stream` identifies the rule for a suggestion:

- Harper: the case-sensitive rule key, such as `SpellCheck`. Use this same key in `GF_HARPER_DISABLED_RULES`. `HARPER_UNKNOWN` means the rule key was not available.
- GECToR: `GECTOR_REPLACE`, `GECTOR_APPEND`, and `GECTOR_DELETE` identify edits without a token in the ID. Transform IDs use the full transform tag after `GECTOR_`, without the initial `$`, for example `GECTOR_TRANSFORM_VERB_VB_VBZ`. The model's vocabulary of tags limits the set of IDs.
- Bridge: `MissingApostrophe` for the phrases `for fuck sake` and `lets go` (`GF_HARPER_DISABLED_RULES` also applies to it), `GF_PAIRED_CAPITALIZATION` for a paired edit, or `GF_IRREGULAR_PLURAL_POSSESSIVE` for a plural repair.
- LLM: no rule ID.

LanguageTool-compatible `/v2/check` puts this value in `rule.subId` when available. The `rule.id` field stays model-level, for example `GF_HARPER`.

### API advisory suggestions

To request advisory suggestions, include `"advisory": true` in the JSON body of `POST /correct` or `POST /correct/stream`. If the field is missing or set to `false`, you get the usual response. Other endpoints do not use this option.

Without advisory mode, the bridge skips Harper lints that have no candidate. With advisory mode, it can show these lints and some ambiguous spelling suggestions.

Show a suggestion with `"applyable": false` as a warning. This field tells the client not to use `replacement` as the default edit. The `replacements` list uses Harper's order. Apply a candidate only when the user selects it. If there is no candidate, the response contains `"replacement": ""` and `"replacements": []`. This is not a deletion.

In advisory mode, suggestions are in order of span start. The bridge stores advisories as edit rows and includes their IDs in the full response for signals. The logged corrected text does not include advisory edits.

If `applyable` is missing, use the default behavior. In this case, an empty `replacement` can be a deletion.

### API signals

Use `POST /signal` with the suggestion `id` and a `signal`: `accepted`, `rejected`, or `ignored`.
When the user selects and applies a candidate, send its text in the optional `replacement` string.

```json
{"id":42,"signal":"accepted","replacement":"book"}
```

The limit for `replacement` is 256 bytes. A longer string or a value other than a string or `null` gives HTTP 400. A `null` value has the same effect as a missing field. An empty string is a replacement value.
Do not send `replacement` if the user did not select a candidate. On success, the response has status 204.

### End-to-end smoke (GPU host)

```bash
./scripts/e2e.sh
```

Builds the stack, waits for health, and asserts corrections surface through both `/v2/check` and `/correct`. Not run in CI (no GPU there).

## Install the clients

Each release supplies browser and Vencord packages. Start the bridge before you use a client (see [Quickstart](#quickstart)).
The browser, Vencord, and OpenCode clients request advisory suggestions only if you enable the option in that client.

### Browser (Chrome / Firefox)

Download the latest release from [GitHub Releases](https://github.com/legion-works/grammar-forge/releases).

| Browser | Asset | Install |
|---|---|---|
| Chrome | `grammarforge-browser-<version>-chrome.zip` | Unzip the file. In `chrome://extensions`, enable Developer mode. Select `Load unpacked` and select the extension directory. |
| Firefox | `grammarforge-browser-<version>-firefox.zip` | In `about:debugging#/runtime/this-firefox`, select **Load Temporary Add-on**. Select the ZIP. |

### Vencord (Discord / Vesktop)

Requires a from-source Vencord install ([docs](https://docs.vencord.dev/installing/custom-plugins/)).

```bash
# Replace VERSION with the downloaded release version.
unzip grammarforge-vencord-VERSION.zip -d Vencord/src/userplugins/
cd Vencord && pnpm build
# Restart Discord/Vesktop, enable in Settings → Plugins → GrammarForge
```

The ZIP contains the `grammarForge` directory.

### OpenCode

Install the dependencies in `clients/browser` and `clients/opencode`. In `clients/opencode`, run `pnpm build`. Use `clients/opencode/dist` as the plugin directory. See the [OpenCode installation instructions](clients/opencode/README.md).

See the [runtime requirements](clients/opencode/README.md#install). No host patch is necessary.

## Documentation

For correction pipeline changes, report the full cold golden and clean-text false-positive results. Include a control run from the base branch on the same backend at the same time. These results are for review, not merge checks. See the [eval instructions](eval/README.md) for the procedure and other benchmarks.

## Status

GrammarForge is a self-hosted tool for one user. It checks English text. It has no authentication or cloud sync.

## License

AGPL-3.0.

---

<p align="center">
  <img src="handoff/reference/assets/legion-mark.svg" alt="Legion Works" width="16" style="vertical-align: middle">
  &nbsp;A <strong>Legion Works</strong> product. Many programs. One consensus.
</p>
