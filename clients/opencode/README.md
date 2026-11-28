# GrammarForge for OpenCode 2

GrammarForge underlines issues in the OpenCode composer. It changes text only when you use an apply key.

## Install

1. Start the [GrammarForge bridge](../../README.md).
2. In `clients/opencode`, run `pnpm install`.
3. Run `pnpm build` to make `clients/opencode/dist/`.
4. Add this entry to `plugins` in `~/.config/opencode/cli.json`.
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
The plugin has live tests on OpenCode 2.3.2 and 2.4.2. A host patch is not necessary. On a different version, the plugin shows one warning and continues. If the composer API changed, the plugin stops and shows the cause.

## Options

Set these fields in `options`:

| Field | Default | Function |
| --- | --- | --- |
| `bridgeUrl` | `http://127.0.0.1:8000` | Sets the bridge URL. |
| `allowRemoteBridge` | `false` | Set to `true` to use a URL that is not loopback. |
| `realtimeDelayMs` | `500` | Sets the interval after a text change, in milliseconds. |
| `applyAllHotkey` | `alt+;` | Applies all current suggestions. |
| `applyPinnedHotkey` | `alt+.` | Applies the suggestion at the cursor. |
| `ignorePinnedHotkey` | `alt+x` | Ignores the suggestion at the cursor. |
| `nextIssueHotkey` | `alt+j` | Moves the cursor to the next issue. |
| `prevIssueHotkey` | `alt+k` | Moves the cursor to the previous issue. |
| `cycleNextHotkey` | `alt+n` | Selects the next issue when the cursor has a suggestion. |
| `cyclePrevHotkey` | `alt+p` | Selects the previous issue when the cursor has a suggestion. |

Each hotkey must include `Ctrl`, `Alt`, `Meta`, or `Super`.
If a hotkey uses an OpenCode default key, GrammarForge uses its own default key.

## Use

- Move the cursor to an underline to see its suggestion in the footer. Use `Alt+.` to apply it or `Alt+X` to ignore it.
- Move the cursor away from the suggestion to close the hint. `Return`, `Escape`, and `x` keep their OpenCode functions.
- The footer shows the issue count and bridge state. If the bridge is unavailable, type again to retry.
- The plugin masks the text of each compact paste mark and text that agrees with a known secret pattern. The bridge gets the masked text. OpenCode uses plain text for a small paste. The plugin can check that text.
- Rephrase, ghost text, and mouse shortcuts are not available.

## Development

Run `pnpm lint`, `pnpm typecheck`, `pnpm test`, and `pnpm build` from `clients/opencode`.
