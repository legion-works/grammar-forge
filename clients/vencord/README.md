# GrammarForge — Vencord plugin

Self-hosted grammar checking in Discord's message composer, backed by a
[GrammarForge](../../README.md) bridge.

## Install

1. Have a Vencord source checkout that injects into your Discord
   ([docs](https://docs.vencord.dev/installing/)).
2. From this directory:

   ```bash
   pnpm install
   VENCORD_REPO=/path/to/Vencord pnpm sync
   ```

3. In the Vencord checkout: `pnpm build`, then fully restart Discord.
4. Enable **GrammarForge** in Settings → Plugins.

For a release ZIP, unzip it into `Vencord/src/userplugins/` as an alternative to step 2. The ZIP contains the `grammarForge` directory. Then do steps 3 and 4.

## Settings

| Setting             | Default                 | Notes                                                                                                                                                                   |
| ------------------- | ----------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Bridge URL          | `http://localhost:8000` | localhost/127.0.0.1 work out of the box (Vencord CSP allow-list). LAN/HTTPS hosts additionally need "Allow remote bridge" AND a Vencord CSP override + Discord restart. |
| Allow remote bridge | off                     | Privacy guard — your message drafts are sent to the bridge URL.                                                                                                         |
| Idle delay          | 500 ms                  | Debounce before checking.                                                                                                                                               |
| Accept hotkey       | `ctrl+.`                | Applies the suggestion at the caret. If there is none, applies the nearest one before the caret, then the first one after it. Skips advisories. With a text selection, applies the first suggestion if it is not an advisory. |
| Rephrase hotkey     | `Ctrl+Shift+Slash`      | Rephrases the selection or, if there is no selection, the full composer text. |
| `Check pasted text` | off                     | When off, a paste does not start a check. The next edit or manual check can check the current composer text. |
| Advisory suggestions | off | Shows warnings without a default edit. |

To correct an advisory, select a candidate in its popover after the check finishes. If there is no candidate, the warning has no edit to apply.

## Chat-bar button

A GrammarForge icon sits in the message-composer toolbar (same slot as
Vencord's Translate button). It shows a live count badge whenever the
active composer has suggestions. Hover over the button to surface the
status pill anchored to the chat-bar (300 ms leave-grace, so dragging
into the pill keeps it open). Click the button to toggle the
corrections panel:

- **Apply all** accepts all corrections in the active composer and skips advisories.
- **Apply one** accepts one correction from the list. To correct an advisory, use its popover.
- **Recheck** — re-run the bridge on the current text.
- **Undo** — reverts the last apply (per-field; single slot).
- **Rephrase** — rephrase the current text selection; if there is no
  selection, rephrase the whole field.
- **Power button (on the pill)** — pause / resume checking. While
  paused, the chat-bar icon is dimmed and the tooltip reads
  "GrammarForge — paused".

The underline popover gains **Add to dictionary** for spelling
suggestions; adding a word suppresses future suggestions for it and
shows an Undo toast that re-enables them.

## Smoke checklist (manual, bridge running on localhost:8000)

1. Type `I has a apple` → wait ~1 s → underlines appear.
2. Click an underline → popover with word-diff; **Apply** fixes in place.
3. Type `teh cat foxx` and press `ctrl+.` → only `foxx` changes, and the caret stays at the end. Press the key again → `teh` changes. The mark that the key takes has a background tint.
4. **Ignore once** → underline disappears, text unchanged.
5. With `Check pasted text` off, paste a paragraph with errors. Make sure the paste does not start a check.
6. Discord search box stays underline-free (composer gate).
7. Inline message edit (`e` on your own message) → checking works there.
8. Disable plugin in settings → overlays vanish; re-enable → works without restart.
9. Run `curl localhost:8000/stats` after each step. **Apply** increases `edits_accepted`. **Ignore once** increases `edits_rejected`. A sent message increases `edits_ignored` by one for each underline that is on the text when you send it. Advisories do not count.
10. Stop the bridge → typing logs no console errors (silent idle); restart bridge → next edit checks.
11. Hover the chat-bar button → status pill appears anchored to it.
12. Click the chat-bar button → corrections panel opens with the active composer's items.
13. Select **Apply all** on a message with two or more corrections. Make sure the client applies the corrections and skips advisories.
14. After applying, **Undo** on the panel → text restored to the pre-apply state; Undo button disables.
15. Select a sentence and click **Rephrase** on the panel → pending card → result card → Apply rewrites the selection; with no selection, the Rephrase card covers the whole field.
16. On a spelling suggestion, popover's **Add to dictionary** adds the word, suppresses future suggestions, and the toast's **Undo** re-enables them.
17. Click the pill's power button → icon dims, tooltip says "paused", no new checks fire; click again → re-checks the active composer immediately.

## Development

Edit the source in this directory, not the bundle in `src/userplugins/grammarForge/`.
Install the dependencies in `clients/browser` before you run the development checks.
Run `pnpm fmt && pnpm lint && pnpm typecheck && pnpm test && pnpm build`.

### Check against Vencord

Set `GF_VENCORD_DIR` to a Vencord Git checkout. Run `pnpm typecheck:vencord`.

The check shows the checkout's HEAD commit and makes a temporary copy of that
commit. It uses the dependencies in the `node_modules` of the checkout and checks
the plugin source with Vencord's types. It does not use the local type stubs or the
built plugin. It removes the temporary copy when it exits. It does not change
the checkout.

The check does not download packages. Run `pnpm install` in the checkout first.
If `node_modules` does not agree with the lockfile of HEAD, the check stops
with exit code 2. The check runs Vencord's type check with no network and with
the checkout read-only. Thus the `unshare` command and unprivileged user
namespaces are necessary.
