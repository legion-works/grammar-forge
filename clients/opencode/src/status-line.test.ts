import { describe, expect, test } from "vitest";
import { buildStatusLine, type StatusLineInput } from "./status-line";

describe("buildStatusLine", () => {
    test.each([
        [1, 1, "▍ 1 issue · alt+; fix all  "],
        [3, 3, "▍ 3 issues · alt+; fix all  "],
        [3, 1, "▍ 3 issues · 1 fix · alt+; fix all  "],
        [3, 2, "▍ 3 issues · 2 fixes · alt+; fix all  "],
    ])("formats the flagged line (%i issues, %i fixes)", (issueCount, fixCount, expected) => {
        expect(buildStatusLine({ state: "flagged", issueCount, fixCount })).toBe(expected);
    });

    test.each([
        [1, 1, "▍ alt+. goes · alt+; fix all 1  "],
        [2, 2, "▍ alt+. goes · alt+; fix all 2  "],
        [3, 2, "▍ 3 issues · alt+. goes · alt+; fix all 2  "],
    ])("formats the flagged line with a target (%i issues, %i fixes)", (issueCount, fixCount, expected) => {
        expect(buildStatusLine({ state: "flagged", issueCount, fixCount, target: "goes" })).toBe(expected);
    });

    test.each([
        [1, 1, "‹ 1/1 › · alt+n alt+p cycle"],
        [3, 3, "‹ 1/3 › · alt+n alt+p cycle"],
        [3, 1, "3 issues · 1 fix · ‹ 1/3 › · alt+n alt+p cycle"],
        [3, 2, "3 issues · 2 fixes · ‹ 1/3 › · alt+n alt+p cycle"],
    ])("formats the pinned line (%i issues, %i fixes)", (issueCount, fixCount, expected) => {
        expect(buildStatusLine({ state: "pinned", issueCount, fixCount, pinnedIndex: 1 })).toBe(expected);
    });

    test("shows an advisory-only count without a fix-all hint", () => {
        const status = buildStatusLine({ state: "flagged", issueCount: 2, fixCount: 0 });
        expect(status).toContain("2 issues · 0 fixes");
        expect(status).not.toContain("fix all");
    });
    test("FLAGGED: terse — count + apply-all key + ticks (full hints live on the card)", () => {
        const input: StatusLineInput = {
            state: "flagged",
            issueCount: 8,
            categories: ["spelling", "grammar", "style"],
            nextIssueKey: "ctrl+g",
            applyAllKey: "ctrl+.",
            rephraseKey: "ctrl+/",
        };
        const result = buildStatusLine(input);
        expect(result).toContain("8 issues");
        expect(result).toContain("ctrl+. fix all");
        // Terse: the verbose review/rephrase hints are NOT in the footer status
        // (they'd wrap and mangle the model line); they live on the card.
        expect(result).not.toContain("review");
        expect(result).not.toContain("rephrase");
    });

    test("REGRESSION GUARD: every real Category gets its own tick glyph (punctuation must not fall through to the 'unknown' tick)", () => {
        // clients/browser/src/api/types.ts Category union. Bug: the tick map
        // previously omitted "punctuation" (and had a stray "misc" that isn't
        // a real category), so punctuation issues silently rendered the same
        // glyph as "unknown" — visually indistinguishable in the status line.
        const categories = ["spelling", "grammar", "punctuation", "style", "typography"] as const;
        const ticksByCategory = categories.map(
            (c) => buildStatusLine({ state: "flagged", issueCount: 1, categories: [c] }),
        );
        // Every category must produce a distinct tick glyph.
        expect(new Set(ticksByCategory).size).toBe(categories.length);
        // Specifically: punctuation's tick must differ from unknown's fallback tick.
        const punctuationLine = buildStatusLine({
            state: "flagged",
            issueCount: 1,
            categories: ["punctuation"],
        });
        const unknownLine = buildStatusLine({
            state: "flagged",
            issueCount: 1,
            categories: ["some-made-up-category"],
        });
        expect(punctuationLine).not.toBe(unknownLine);
    });

    test("FLAGGED: singular noun for a single issue", () => {
        const result = buildStatusLine({ state: "flagged", issueCount: 1, applyAllKey: "ctrl+." });
        expect(result).toContain("1 issue ");
        expect(result).not.toContain("1 issues");
    });

    test("PINNED: terse — index/total + cycle keys (card shows apply/ignore/close)", () => {
        const input: StatusLineInput = {
            state: "pinned",
            issueCount: 8,
            pinnedIndex: 3,
            categories: [],
            nextIssueKey: "ctrl+g",
            applyAllKey: "ctrl+.",
            rephraseKey: "ctrl+/",
            cycleNextKey: "ctrl+n",
            cyclePrevKey: "ctrl+p",
        };
        const result = buildStatusLine(input);
        expect(result).toContain("‹ 3/8 ›");
        expect(result).toContain("ctrl+n ctrl+p cycle");
        // Terse: the apply/ignore/close hints are on the card, not the footer.
        expect(result).not.toContain("return apply");
        expect(result).not.toContain("esc close");
    });

    test("PINNED: uses non-default bound keys", () => {
        const input: StatusLineInput = {
            state: "pinned",
            issueCount: 5,
            pinnedIndex: 2,
            cycleNextKey: "]",
            cyclePrevKey: "[",
        };
        const result = buildStatusLine(input);
        expect(result).toContain("] [ cycle");
    });

    test("REPHRASE-LOADING: shows spinner", () => {
        const input: StatusLineInput = { state: "rephrase-loading" };
        const result = buildStatusLine(input);
        expect(result).toContain("rephrasing…");
    });

    test("REPHRASE-RESULT: shows accept/reject", () => {
        const input: StatusLineInput = { state: "rephrase-result" };
        const result = buildStatusLine(input);
        expect(result).toContain("apply");
        expect(result).toContain("reject");
    });

    test("COMPLETION: shows ghost hint", () => {
        const input: StatusLineInput = { state: "completion" };
        const result = buildStatusLine(input);
        expect(result).toContain("completion ready");
        expect(result).toContain("⇧Tab accept");
        expect(result).toContain("esc dismiss");
    });

    test("clear: shows no issues", () => {
        const input: StatusLineInput = { state: "clear" };
        const result = buildStatusLine(input);
        expect(result).toContain("no issues");
    });

    test("P2-11 CHECKING: shows a transient checking indication (ctrl+g responsiveness while text has drifted)", () => {
        const input: StatusLineInput = { state: "checking" };
        const result = buildStatusLine(input);
        expect(result).toContain("checking");
    });
});
