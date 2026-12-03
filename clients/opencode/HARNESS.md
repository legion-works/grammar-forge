# Test the OpenCode 2 TUI plugin

## Local checks

Run these commands from `clients/opencode`:

```sh
pnpm test
pnpm typecheck
pnpm build
```

The build saves the installed host package versions in `dist/package.json`.

Set `GF_LIVE_OPENCODE_BIN` to the absolute path of the OpenCode binary. Run:

```sh
pnpm check:host
```

This check runs only `--version`. It shows the OpenCode version and the installed
`@opencode/plugin` version. It exits with code 1 if the versions are different.
It exits with code 2 if it cannot read a version.

## Live checks

Run live checks only in an isolated container. This repository does not supply the container harness.

1. Use a `read-only mount` for the stock OpenCode binary in the test container.
2. Run a disposable bridge container with a new data directory. Give the two
   containers a shared, loopback-only network namespace.
3. Keep all `HOME`, XDG, and runtime state on `tmpfs`.
4. Use a PTY driver to send keys in the kitty keyboard protocol. Check the
   screen captures for each scene.

Do not use a personal OpenCode instance or a bridge that holds user data.
Test signals change the personalization store and can suppress suggestions for the user.

- **`Card`:** Type text. Check for an underline. Check that the home and session
  routes show the pinned `suggestion card`. Move the cursor off the issue.
  Check that the `suggestion card` closes. Apply one correction. Check
  `Apply All` with an active selection. Check that `Apply All` refuses stale
  suggestions.
- **`Focus`:** Open the command palette and change routes. Check that the pinned
  `suggestion card` stays available. Check that the plugin does not apply stale
  suggestions. Check that palette text has no underlines.
- **`Advisory`:** Check for an underline with no default correction. Without a
  candidate selection, check that the accept keys do not change text and show
  `Pick a candidate first: Alt+N / Alt+P`. Select a candidate with `Alt+N` or
  `Alt+P`. Check that `Alt+.` applies only that candidate. With no candidates,
  check for `No replacement candidates` and no text change. In a mixed
  sentence, check that `Apply All` applies the correction and skips the
  advisory.

See [`src/oc2-setup.ts`](src/oc2-setup.ts) for the list of tested OpenCode versions.
