# GrammarForge for OpenCode 2

GrammarForge underlines issues in the OpenCode composer. It changes text only when you use an apply key.

## Install

1. Start the [GrammarForge bridge](../../README.md).
2. Run `pnpm install` in `clients/browser` and in `clients/opencode`.
3. Run `pnpm build` to make `clients/opencode/dist/`.
4. Add this entry to `plugins` in the OpenCode user configuration file, `cli.json`.
5. Replace the example path with the absolute path to your `dist` directory.
6. Restart OpenCode.

```json
{
  "plugins": [
    {
      "package": "/path/to/grammar-forge/clients/opencode/dist",
      "options": {}
    }
  ]
}
```

Use the directory path, not a file path. OpenCode loads `tui.ts` and supplies OpenTUI and Solid.

Use Bun `1.4.3` or a subsequent version. OpenCode `2.6.7` ships with [Bun `1.4.4`](https://github.com/anomalyco/opencode/blob/v2.6.7/.github/workflows/release.yml#L242). A host patch is not necessary.

The plugin has live test results for OpenCode `2.3.2`, `2.4.2` through `2.4.6`, `2.5.1`, `2.6.3`, `2.6.7`, and `2.7.0`. You can also use `2.5.0`, which has the same TUI interfaces as `2.5.1`. Versions `2.6.0` and `2.6.1` have the same keybind table as `2.5.1`. Versions `2.6.4` through `2.6.6` have the same keybind table and TUI plugin interfaces as `2.6.3`. The plugin shows a warning on other versions. If the composer API changed, the plugin stops and shows the cause.

OpenCode can show a side chat adjacent to the main chat. The suggestion card and the status are only in the chat of the input line that you use.

## Options

Set these fields in `options`:

| Field | Default | Function |
| --- | --- | --- |
| `bridgeUrl` | `http://127.0.0.1:8000` | Sets the bridge URL. |
| `allowRemoteBridge` | `false` | Set to `true` to use a URL that is not loopback. |
| `realtimeDelayMs` | `500` | Sets the interval after a text change, in milliseconds. |
| `advisorySuggestions` | `false` | Requests advisory suggestions from the bridge. |
| `applyAllHotkey` | `alt+;` | Applies all corrections and skips advisories. |
| `applyPinnedHotkey` | `alt+.` | Applies the correction or the selected advisory candidate at the cursor. If the cursor is not on an underline, applies the nearest correction. |
| `ignorePinnedHotkey` | `alt+x` | Ignores the suggestion at the cursor. |
| `nextIssueHotkey` | `alt+j` | Moves the cursor to the next issue. |
| `prevIssueHotkey` | `alt+k` | Moves the cursor to the previous issue. |
| `cycleNextHotkey` | `alt+n` | Selects the next candidate if the advisory has candidates. With other open suggestions, moves to the next issue. |
| `cyclePrevHotkey` | `alt+p` | Selects the previous candidate if the advisory has candidates. With other open suggestions, moves to the previous issue. |
| `addToDictionaryHotkey` | `alt+shift+d` | Adds the word from a spelling advisory to the user dictionary. |

Each hotkey must include `Ctrl`, `Alt`, `Meta`, or `Super`.
On a Mac, `Alt` is the Option key. The terminal must send Option as Alt, for example `macos_option_as_alt yes` in kitty.
If a hotkey uses an OpenCode default key, GrammarForge uses its own default key.

## Use

- Move the cursor to an underline to open the `suggestion card`. It opens at the bottom of the home screen or above the session composer.
- The `suggestion card` shows the initial text and the rule message if available. It lists advisory candidates and puts brackets around the selected candidate.
- Use `Alt+.` to apply a correction or `Alt+X` to ignore a suggestion. Use `Alt+J` and `Alt+K` to move between issues.
- You can continue to type and use `Alt+.` without a cursor movement. It applies the nearest correction before the cursor. If there is none, it applies the first correction after the cursor. The cursor stays at its words.
- The footer shows the correction that `Alt+.` applies, for example `alt+. goes · alt+; fix all 2`. Use `Alt+.` again to apply the next correction.
- Use the OpenCode `undo` key (default `Ctrl+-`) one time to remove a correction. Use the `redo` key (default `Ctrl+.`) one time to apply it again.
- For an advisory, select a candidate with `Alt+N` or `Alt+P` before you use `Alt+.`. If you use `Alt+.` first, the plugin shows `Pick a candidate first: Alt+N / Alt+P`.
- If an advisory has no candidate, `Alt+.` shows `No replacement candidates` and does not change the text.
- Move the cursor away from the suggestion to close the `suggestion card`. `Return`, `Escape`, and `x` keep their OpenCode functions.
- The footer shows the issue count and bridge state. If the bridge is unavailable, type again to retry.
- Rephrase, ghost text, and mouse shortcuts are not available.

## Safety checks

- If the composer or its text changes after a check, GrammarForge does not apply the suggestions from that check. It starts a new check.
- The plugin sends bridge requests without a proxy. It stops if the proxy settings apply to the bridge.
- If the proxy settings apply to the bridge, add the bridge host to `NO_PROXY`. If the environment has `no_proxy`, add the host to `no_proxy`.
- The plugin sends no text if a private key has no end marker. When you add the end marker, the plugin masks the key before it sends the text.
- The plugin also masks compact paste marks and known secret patterns. It cannot find all secrets. OpenCode uses plain text for a small paste, and the plugin can check that text.

## Development

Run `pnpm lint`, `pnpm typecheck`, `pnpm test`, and `pnpm build` from `clients/opencode`.

Use Node 26 for `pnpm test`. `node:ffi` is necessary for the native editor tests. Without `node:ffi`, `pnpm test` skips these tests. If `CI` is set, it gives an error.

Set `GF_TUI_DEBUG=1` before you start OpenCode to enable the debug log. Set `GF_TUI_DEBUG_PATH` to change the log path. The default path is `/tmp/grammarforge-tui-debug.log`. The plugin writes the debug log asynchronously so disk writes do not stop the TUI.
