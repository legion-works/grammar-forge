import { expect, test, vi } from "vitest";
import { hostKeybinds } from "./host-keybinds.generated";
import { composerHotkeyDefaults } from "./hotkey-defaults";
import { resolveOc2Options } from "./oc2-setup";
import testedHostVersions from "./tested-host-versions.json";

test("the last tested host version is the newest fallback", () => {
    const compareVersions = new Intl.Collator("en", { numeric: true }).compare;
    const newest = [...testedHostVersions].sort(compareVersions).at(-1);
    expect(newest).toBeDefined();
    expect(testedHostVersions.at(-1)).toBe(newest);
});

test.each([
    ["2.3.2", 172], ["2.4.2", 172], ["2.4.3", 174], ["2.4.4", 174], ["2.4.5", 174],
    ["2.4.6", 176], ["2.5.0", 176], ["2.5.1", 176],
    ["2.6.0", 176], ["2.6.1", 176], ["2.6.3", 180],
    ["2.6.4", 180], ["2.6.5", 180], ["2.6.6", 180], ["2.6.7", 180], ["2.7.0", 180],
])("no GrammarForge default collides with OpenCode %s", (version, count) => {
    const host = hostKeybinds[version];
    expect(host).toHaveLength(count);
    // ctrl+v uses the object binding form and ctrl+x is the leader constant.
    expect(host).toEqual(
        expect.arrayContaining(["ctrl+p", "ctrl+n", "ctrl+g", "ctrl+.", "alt+return", "ctrl+v", "ctrl+x"]),
    );
    const settings = resolveOc2Options({}, version);
    for (const key of Object.keys(composerHotkeyDefaults) as (keyof typeof composerHotkeyDefaults)[]) {
        expect(settings[key]).toBe(composerHotkeyDefaults[key]);
        expect(host).not.toContain(settings[key]);
    }
});

test.each(["2.4.3", "2.4.4", "2.4.5", "2.4.6", "2.5.0", "2.5.1", "2.6.0", "2.6.1", "2.6.3", "2.6.4", "2.6.5", "2.6.6", "2.6.7", "2.7.0"])("OpenCode %s allows all candidate Alt chords", (version) => {
    for (const chord of [...Object.values(composerHotkeyDefaults), "alt+m"]) {
        const field = chord === composerHotkeyDefaults.applyPinnedHotkey ? "applyAllHotkey" : "applyPinnedHotkey";
        expect(resolveOc2Options({ [field]: chord }, version)[field]).toBe(chord);
    }
});

test.each(["2.3.2", "2.4.2", "2.4.3", "2.4.4", "2.4.5", "2.4.6", "2.5.0", "2.5.1", "2.6.0", "2.6.1", "2.6.3", "2.6.4", "2.6.5", "2.6.6", "2.6.7", "2.7.0"])("OpenCode %s conflicts warn and fall back; valid overrides still work", (version) => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    try {
        const settings = resolveOc2Options({
            applyPinnedHotkey: " Meta+Enter ",
            cyclePrevHotkey: "ctrl+p",
            applyAllHotkey: "ctrl+.",
            nextIssueHotkey: "alt+q",
            ignorePinnedHotkey: "ctrl+v",
            prevIssueHotkey: "ctrl+x",
        }, version);
        expect(settings).toMatchObject({
            applyPinnedHotkey: "alt+.",
            cyclePrevHotkey: "alt+p",
            applyAllHotkey: "alt+;",
            nextIssueHotkey: "alt+q",
            ignorePinnedHotkey: "alt+x",
            prevIssueHotkey: "alt+k",
        });
        expect(warn).toHaveBeenCalledTimes(5);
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

test.each(["2.6.4", "2.6.5", "2.6.6", "2.6.7", "2.7.0"])("OpenCode %s has the same host keys as 2.6.3", (version) => {
    expect(hostKeybinds[version]).toEqual(hostKeybinds["2.6.3"]);
});

test("the OpenCode 2.6.3 fixture has the new palette and message-navigation chords", () => {
    expect(hostKeybinds["2.6.3"]).toEqual(
        expect.arrayContaining(["ctrl+shift+p", "super+k", "super+alt+[", "super+alt+]"]),
    );
});

test("the OpenCode 2.6.3 key-conflict check treats the new host chords as taken", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    try {
        const settings = resolveOc2Options({
            applyPinnedHotkey: "ctrl+shift+p",
            cyclePrevHotkey: "super+k",
            nextIssueHotkey: "super+alt+]",
            prevIssueHotkey: "super+alt+[",
        }, "2.6.3");
        expect(settings).toMatchObject({
            applyPinnedHotkey: "alt+.", cyclePrevHotkey: "alt+p",
            nextIssueHotkey: "alt+j", prevIssueHotkey: "alt+k",
        });
        expect(warn).toHaveBeenCalledTimes(4);
        expect(warn).toHaveBeenCalledWith(expect.stringContaining("conflicts with an OpenCode 2.6.3 key"));
    } finally {
        warn.mockRestore();
    }
});
