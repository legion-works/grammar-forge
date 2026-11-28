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

Individual steps: `pnpm fmt` / `pnpm lint` / `pnpm typecheck` / `pnpm test` / `pnpm build`.

## Configuration

The default bridge URL is `http://localhost:8000`. For a remote bridge, enable the remote bridge option. The extension sends text to the bridge URL that you set.

## Hotkeys

- **Accept suggestion** (default `Alt + .`) — applies the first suggestion in the
  focused field.
- **Rephrase** (default `Ctrl + /`) — rephrases the focused field's selection, or
  the whole field if nothing is selected.

## Attribution

DOM techniques adapted (MIT) from [`codextde/textchecker`](https://github.com/codextde/textchecker);
see `THIRD_PARTY_NOTICES.md`.
