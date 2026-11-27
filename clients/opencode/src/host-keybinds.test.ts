import { expect, test, vi } from "vitest";
import { hostKeybinds } from "./host-keybinds.generated";
import { composerHotkeyDefaults } from "./hotkey-defaults";
import { resolveOc2Options } from "./oc2-setup";

test.each(["2.3.2", "2.4.2"])("no GrammarForge default collides with OpenCode %s", (version) => {
    const host = hostKeybinds[version];
    expect(host).toHaveLength(170);
    expect(host).toEqual(expect.arrayContaining(["ctrl+p", "ctrl+n", "ctrl+g", "ctrl+.", "alt+return"]));
    const settings = resolveOc2Options({}, version);
    for (const key of Object.keys(composerHotkeyDefaults) as (keyof typeof composerHotkeyDefaults)[]) {
        expect(settings[key]).toBe(composerHotkeyDefaults[key]);
        expect(host).not.toContain(settings[key]);
    }
});

test.each(["2.3.2", "2.4.2"])("OpenCode %s conflicts warn and fall back; valid overrides still work", (version) => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    try {
        const settings = resolveOc2Options({
            applyPinnedHotkey: " Meta+Enter ",
            cyclePrevHotkey: "ctrl+p",
            applyAllHotkey: "ctrl+.",
            nextIssueHotkey: "alt+q",
        }, version);
        expect(settings).toMatchObject({ applyPinnedHotkey: "alt+.", cyclePrevHotkey: "alt+p", applyAllHotkey: "alt+;", nextIssueHotkey: "alt+q" });
        expect(warn).toHaveBeenCalledTimes(3);
        expect(warn).toHaveBeenCalledWith(expect.stringContaining(`conflicts with an OpenCode ${version} key`));
    } finally {
        warn.mockRestore();
    }
});

test.each([
    ["applyPinnedHotkey", "."], ["applyAllHotkey", ";"], ["ignorePinnedHotkey", "x"],
    ["cycleNextHotkey", "n"], ["cyclePrevHotkey", "p"], ["nextIssueHotkey", "j"], ["prevIssueHotkey", "k"],
] as const)("%s parses as one literal Alt stroke", (field, letter) => {
    // The host splits comma-delimited bindings before parsing each stroke.
    const bindings = composerHotkeyDefaults[field].split(",").map((part) => part.trim().split("+"));
    expect(bindings).toEqual([["alt", letter]]);
});
