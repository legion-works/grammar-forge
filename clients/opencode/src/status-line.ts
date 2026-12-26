import { formatIssueCounts, hasFewerFixes } from "@/lib/issue-counts";
import { composerHotkeyDefaults } from "./hotkey-defaults";

export interface StatusLineInput {
    state:
        | "flagged"
        | "pinned"
        | "rephrase-loading"
        | "rephrase-result"
        | "completion"
        | "clear"
        | "checking";
    issueCount?: number;
    fixCount?: number;
    categories?: string[];
    /** The text that the apply key puts in without a pin. */
    target?: string;
    applyKey?: string;
    pinnedIndex?: number;
    nextIssueKey?: string;
    prevIssueKey?: string;
    applyAllKey?: string;
    rephraseKey?: string;
    cycleNextKey?: string;
    cyclePrevKey?: string;
}

/** Category → single-block tick. Order/heights mirror the Forge Caret's
 *  four-tick baseline (LOGO.md: spelling · grammar · punctuation · style),
 *  extended with typography/unknown. Every member of `Category`
 *  (clients/browser/src/api/types.ts) must have its own glyph — a category
 *  silently falling through to the `unknown` fallback would make two
 *  different issue types visually indistinguishable in the status line. */
const CATEGORY_TICK: Record<string, string> = {
    spelling: "▁",
    grammar: "▂",
    punctuation: "▃",
    style: "▄",
    typography: "▅",
    unknown: "▆",
};

/**
 * Build the status-line text from state + bound keys. Pure function —
 * no I/O. Returns a single-line string with dim formatting.
 */
export function buildStatusLine(input: StatusLineInput): string {
    switch (input.state) {
        case "flagged": {
            // Terse: this status shares the prompt's footer row with the model
            // line, so a long string wraps and mangles the model line. Keep the
            // glanceable signal (count + category ticks) plus the ONE action you
            // can take without pinning (apply-all). The full key hints live on
            // the suggestion card, which appears on pin/cursor-rest.
            const ticks = (input.categories ?? [])
                .map((c) => CATEGORY_TICK[c] ?? CATEGORY_TICK.unknown)
                .join("");
            const n = input.issueCount ?? 0;
            if (input.target) {
                // The number of fixes is in "fix all", so show the issue count only if it is different.
                const issues = hasFewerFixes(n, input.fixCount) ? `${formatIssueCounts(n)} · ` : "";
                const applyKey = input.applyKey ?? composerHotkeyDefaults.applyPinnedHotkey;
                const applyAllKey = input.applyAllKey ?? composerHotkeyDefaults.applyAllHotkey;
                return `▍ ${issues}${applyKey} ${input.target} · ${applyAllKey} fix all ${input.fixCount ?? n}  ${ticks}`;
            }
            const applyAll = input.fixCount === 0 ? "" : ` · ${input.applyAllKey ?? composerHotkeyDefaults.applyAllHotkey} fix all`;
            return `▍ ${formatIssueCounts(n, input.fixCount, { short: true })}${applyAll}  ${ticks}`;
        }
        case "pinned": {
            // Terse for the same reason — the pinned card directly above shows
            // the apply and ignore hints, so the status
            // only needs the position + cycle keys.
            const idx = input.pinnedIndex ?? 0;
            const total = input.issueCount ?? 0;
            const cn = input.cycleNextKey ?? composerHotkeyDefaults.cycleNextHotkey;
            const cp = input.cyclePrevKey ?? composerHotkeyDefaults.cyclePrevHotkey;
            const counts = hasFewerFixes(total, input.fixCount)
                ? `${formatIssueCounts(total, input.fixCount, { short: true })} · `
                : "";
            return `${counts}‹ ${idx}/${total} › · ${cn} ${cp} cycle`;
        }
        case "rephrase-loading": {
            return "✎ rephrasing…";
        }
        case "rephrase-result": {
            return "⏎ apply · esc reject · ctrl+/ regenerate · ↑↓ cycle";
        }
        case "completion": {
            return "✎ completion ready · ⇧Tab accept · esc dismiss";
        }
        case "clear": {
            return "✓ no issues";
        }
        case "checking": {
            // Issue navigation does not move the cursor when the
            // text has drifted since the last check — a re-check is scheduled,
            // but silently doing nothing reads as an unresponsive keypress.
            // This transient line covers the gap until the debounced check
            // resolves and pushStatusLine() overwrites it with the real state.
            return "⏳ checking…";
        }
    }
}
