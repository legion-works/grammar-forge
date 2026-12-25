# GrammarForge Browser Extension

The extension shows grammar, spelling, and punctuation suggestions in web text fields. It uses a local [GrammarForge bridge](../../README.md) by default. Release builds are available for Chrome and Firefox.

## Develop

```bash
pnpm install
pnpm dev            # Chrome (loads an unpacked dev build)
pnpm dev:firefox    # Firefox
```

## Quality gate

```bash
pnpm check          # oxfmt --check && oxlint && wxt prepare && tsc --noEmit && vitest run && wxt build
```

For the format check, run `pnpm fmt:check`. Run `pnpm exec wxt prepare` before `pnpm typecheck`. Use `pnpm test:run` for one test run.

## Configuration

The default bridge URL is `http://localhost:8000`. For a remote bridge, enable the remote bridge option. The extension sends text to the bridge URL that you set.

**Advisory suggestions** is off by default. If you enable it, the extension can show warnings without a default edit. To correct one, select a candidate in its popover after the check finishes. If there is no candidate, the warning has no edit to apply.

## Hotkeys

- **Accept suggestion** (`Alt+.` by default) applies all corrections in the active field. This key and **Apply all** skip advisories.
- `Check the focused field now` (`Ctrl+Shift+.` by default) starts a check in the active field.
- **Rephrase** (default `Ctrl + /`) — rephrases the focused field's selection, or
  the whole field if nothing is selected.

On a Mac, `Alt` is the Option key. Accept and Rephrase use the Control key or the Command key for `Ctrl`. The browser uses the Command key for `Ctrl` in `Check the focused field now`.

## Attribution

DOM techniques adapted (MIT) from [`codextde/textchecker`](https://github.com/codextde/textchecker);
see `THIRD_PARTY_NOTICES.md`.
