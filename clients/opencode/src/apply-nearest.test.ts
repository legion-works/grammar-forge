import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { createDetailsPanelController, type PanelController } from "./details-panel-view";
import { describeNative, mountNativeComposer, type NativeComposer } from "./native-editor.test-helper";
import type { KeymapLayer, TuiApi } from "./opencode-types";
import { startOrchestrator, type OrchestratorDeps } from "./orchestrator";

const bunHost = globalThis as { Bun?: unknown };
type Fix = [original: string | RegExp, replacement: string, extra?: { applyable: false; replacements: string[] }];

// The cursor, the marks and the undo history are in the native editor, so a fake prompt cannot prove these results.
describeNative("apply key without a pin", () => {
    let editor: NativeComposer["editor"];
    let composer: NativeComposer;
    let controller: PanelController;
    let layers: KeymapLayer[];
    let signals: Array<[id: number, signal: string]>;
    let bridgeState: string;
    let bridgeAway: boolean;
    let stop: () => void;

    beforeEach(async () => {
        composer = await mountNativeComposer();
        editor = composer.editor;
        bunHost.Bun = { stringWidth: (text: string) => text.length };
        controller = createDetailsPanelController();
        layers = [];
        signals = [];
        bridgeState = "";
        bridgeAway = false;
        stop = () => undefined;
    });

    afterEach(async () => {
        stop();
        delete bunHost.Bun;
        composer.adapter.dispose();
        await composer.setup.dispose();
        expect(composer.failure).not.toHaveBeenCalled();
    });

    const settle = () => new Promise((resolve) => setTimeout(resolve));
    const ready = () => vi.waitFor(() => expect(bridgeState).toBe("ready"));
    const slow = 150;
    const underlines = () => editor.extmarks.getAllForTypeId(editor.extmarks.getTypeId("grammarforge-issue")!)
        .map(({ start, end }) => [start, end] as const).sort(([a], [b]) => a - b);
    const status = () => controller.currentStatus();
    const sentSignals = async () => {
        stop();
        // The queue sends one signal at a time.
        for (let turn = 0; turn < 20; turn++) await settle();
        return signals;
    };
    const moveTo = async (cursor: number) => {
        editor.cursorOffset = cursor;
        await settle();
    };

    /** Gives false if the key goes to the host. */
    function press(key = "alt+."): boolean {
        const byPriority = [...layers].sort((a, b) => (b.priority ?? 0) - (a.priority ?? 0));
        for (const { enabled, bindings, commands } of byPriority) {
            const name = bindings?.find((binding) => binding.key === key)?.cmd;
            const command = commands?.find((entry) => entry.name === name);
            if (command && (enabled?.() ?? true) && command.run() !== false) return true;
        }
        return false;
    }

    /** The fake bridge finds the first occurrence of each `original` that is in the text. */
    async function start(text: string, fixes: Fix[], cursor?: number, parts: Array<[number, number]> = [], delay = 1) {
        editor.insertText(text);
        for (const [from, to] of parts) {
            editor.extmarks.create({ start: from, end: to, typeId: composer.partType, virtual: true });
        }
        const api: TuiApi = {
            prompt: composer.adapter.prompt,
            keymap: { registerLayer: (layer) => { layers.push(layer); return () => undefined; } },
            ui: { toast: () => undefined },
            theme: { syntax: composer.adapter.syntax },
            lifecycle: { onDispose: () => () => undefined },
        };
        stop = startOrchestrator(api, { realtimeDelayMs: delay }, {
            panelRenderer: () => controller,
            onBridgeState: (state: string) => { bridgeState = state; },
            correct: async (request: { text: string }) => {
                if (bridgeAway) throw new TypeError("Unable to connect");
                return {
                    original: request.text,
                    score: 50,
                    suggestions: fixes.flatMap(([original, replacement, extra], index) => {
                        const match = (typeof original === "string"
                            ? new RegExp(`(?<!\\p{L})${original}(?!\\p{L})`, "u") : original).exec(request.text);
                        if (!match) return [];
                        const from = Buffer.byteLength(request.text.slice(0, match.index));
                        return [{
                            id: index + 1, span: { start: from, end: from + Buffer.byteLength(match[0]) },
                            replacement, model: "harper", ...extra,
                        }];
                    }),
                };
            },
            fetch: async (url: string, init?: RequestInit) => {
                if (url.endsWith("/signal")) {
                    const { id, signal } = JSON.parse(String(init?.body)) as { id: number; signal: string };
                    signals.push([id, signal]);
                }
                return new Response(null, { status: 204 });
            },
        } as unknown as OrchestratorDeps);
        await ready();
        if (cursor !== undefined) await moveTo(cursor);
    }

    // The cursors are display cells, counted by hand. `fixedCursor` is at the same characters as `cursor`.
    it.each([
        ["longer word", "He go home", ["go", "goes"], 10, "He goes home", 12],
        ["shorter word", "I goes there now", ["goes", "go"], 12, "I go there now", 10],
        ["other letters", "They was late.", ["was", "were"], 14, "They were late.", 15],
        ["repeated word", "Read the the book now", ["the the", "the"], 17, "Read the book now", 13],
        ["removed word", "It is very late", ["very", ""], 15, "It is  late", 11],
        ["inserted letters", "He go home", [/(?<=go)(?= )/u, "es"], 10, "He goes home", 12],
        ["inserted comma at the cursor", "However I go", [/(?<=However)(?= )/u, ","], 7, "However, I go", 8],
        ["cursor at the end of the mark", "He go", ["go", "goes"], 5, "He goes", 7],
        ["emoji", "👩‍💻 He go 👩‍💻 home", ["go", "goes"], 11, "👩‍💻 He goes 👩‍💻 home", 13],
        ["wide characters", "去 was 去去 b", ["was", "were"], 9, "去 were 去去 b", 10],
        ["wide replacement", "a teh b c", ["teh", "去去去"], 8, "a 去去去 b c", 11],
        ["tab", "\tHe go\thome", ["go", "goes"], 11, "\tHe goes\thome", 13],
        ["more lines", "Hi.\nHe go home.\nBye now", ["go", "goes"], 19, "Hi.\nHe goes home.\nBye now", 21],
        ["paste mark before", "[Pasted ~3 lines] He go home", ["go", "goes"], 28, "[Pasted ~3 lines] He goes home", 30, [0, 17]],
        ["paste mark between", "He go [Pasted ~3 lines] now", ["go", "goes"], 27, "He goes [Pasted ~3 lines] now", 29, [6, 23]],
        ["mark after the cursor", "Yes. He go home", ["go", "goes"], 3, "Yes. He goes home", 3],
    ] as Array<[string, string, Fix, number, string, number, [number, number]?]>)(
        "keeps the cursor at its words, also after undo and redo: %s",
        async (_, text, fix, cursor, fixed, fixedCursor, part) => {
            await start(text, [fix], cursor, part ? [part] : []);
            expect(press()).toBe(true);
            expect([editor.plainText, editor.cursorOffset]).toEqual([fixed, fixedCursor]);
            await settle();
            for (let round = 0; round < 2; round++) {
                editor.undo();
                expect([editor.plainText, editor.cursorOffset]).toEqual([text, cursor]);
                await settle();
                editor.redo();
                expect([editor.plainText, editor.cursorOffset]).toEqual([fixed, fixedCursor]);
                await settle();
            }
        },
    );

    it("keeps the position for the next typed text", async () => {
        await start("They was late and he go", [["was", "were"]], 23);
        press();
        editor.insertText("es");
        expect(editor.plainText).toBe("They were late and he goes");
    });

    it.each([
        ["at the end", 38, 40, "He don't know where the config files are now"],
        ["between the marks", 12, 13, "He don't know now where the config files are"],
        ["before the marks", 2, 2, "He now don't know where the config files are"],
    ])("keeps the cursor at its words when one key applies all fixes, also after undo: %s", async (_, cursor, fixedCursor, typed) => {
        const text = "He dont know where the config file are";
        const fixed = "He don't know where the config files are";
        await start(text, [["dont", "don't"], ["file", "files"]], cursor);
        expect(press("alt+;")).toBe(true);
        expect([editor.plainText, editor.cursorOffset]).toEqual([fixed, fixedCursor]);
        await settle();
        editor.undo();
        editor.undo();
        expect([editor.plainText, editor.cursorOffset]).toEqual([text, cursor]);
        editor.redo();
        editor.redo();
        editor.cursorOffset = fixedCursor;
        editor.insertText(" now");
        expect(editor.plainText).toBe(typed);
    });

    it("goes backwards with each press, then takes the marks after the cursor, with one signal for each", async () => {
        const text = "i am. He go. They was late. We has it.";
        await start(text, [["i", "I"], ["go", "goes"], ["was", "were"], ["has", "have"]], 27);
        const texts = [
            "i am. He go. They were late. We has it.",
            "i am. He goes. They were late. We has it.",
            "I am. He goes. They were late. We has it.",
            "I am. He goes. They were late. We have it.",
        ];
        for (const expected of texts) {
            await ready();
            bridgeState = "";
            expect(press()).toBe(true);
            expect(editor.plainText).toBe(expected);
            await ready();
        }
        expect(press()).toBe(false);
        expect(await sentSignals()).toEqual([3, 2, 1, 4].map((id) => [id, "accepted"]));
    });

    it("shows the target of the key, and follows the cursor and the text", async () => {
        await start("He go. They was late.", [["go", "goes"], ["was", "were"]], 21, [], slow);
        expect(status()).toBe("▍ alt+. were · alt+; fix all 2  ▂");
        await moveTo(8);
        expect(status()).toBe("▍ alt+. goes. · alt+; fix all 2  ▂");
        await moveTo(4);
        expect(status()).toBe("‹ 1/2 › · alt+n alt+p cycle");
        await moveTo(21);
        editor.insertText(" So");
        await settle();
        expect(status()).toBe("▍ alt+. were · alt+; fix all 2  ▂");
        await moveTo(8);
        expect(status()).toBe("▍ alt+. goes. · alt+; fix all 2  ▂");
    });

    it.each([
        ["long word", "a teh b", "internationalization", "▍ alt+. internationaliza… · alt+; fix all 1  ▂"],
        ["many words", "a teh b", "one two three four five", "▍ alt+. one two three… · alt+; fix all 1  ▂"],
        ["deletion", "a teh b", "", "▍ alt+. delete teh · alt+; fix all 1  ▂"],
    ])("keeps the footer short: %s", async (_, text, replacement, expected) => {
        await start(text, [["teh", replacement]], text.length);
        expect(status()).toBe(expected);
    });

    it("skips an advisory and shows only the correction", async () => {
        await start("He go teh end", [["go", "goes"], ["teh", "the", { applyable: false, replacements: ["the"] }]], 13);
        expect(status()).toBe("▍ 2 issues · alt+. goes · alt+; fix all 1  ▂");
        expect(press()).toBe(true);
        expect(editor.plainText).toBe("He goes teh end");
    });

    it("gives the key to the host if there is only an advisory", async () => {
        await start("teh end", [["teh", "the", { applyable: false, replacements: ["the"] }]], 7);
        expect(status()).not.toContain("alt+.");
        expect(press()).toBe(false);
        expect(editor.plainText).toBe("teh end");
    });

    it("gives the key to the host if a paste mark hides the underline", async () => {
        await start("[Pasted ~3 lines]go now", [["go", "goes"]], 23, [[0, 17]]);
        expect(status()).not.toContain("alt+.");
        expect(press()).toBe(false);
        expect(editor.plainText).toBe("[Pasted ~3 lines]go now");
    });

    // The new check starts after `slow`, so these presses use the marks of the check before it.
    it("applies a mark directly after more typed text", async () => {
        await start("He go", [["go", "goes"]], 5, [], slow);
        editor.insertText(" now");
        await settle();
        expect(status()).toBe("▍ alt+. goes · alt+; fix all 1  ▂");
        expect(press()).toBe(true);
        expect([editor.plainText, editor.cursorOffset]).toEqual(["He goes now", 11]);
        expect(await sentSignals()).toEqual([[1, "accepted"]]);
    });

    it("applies two marks with two presses, keeps the other underlines, and needs one undo for each", async () => {
        const text = "He go. They was late. We has it";
        await start(text, [["go", "goes"], ["was", "were"], ["has", "have"]], 21, [], slow);
        expect(underlines()).toEqual([[3, 6], [12, 15], [25, 28]]);
        expect(press()).toBe(true);
        await settle();
        expect([editor.plainText, editor.cursorOffset]).toEqual(["He go. They were late. We has it", 22]);
        expect(underlines()).toEqual([[3, 6], [26, 29]]);
        expect(status()).toBe("▍ alt+. goes. · alt+; fix all 2  ▂");
        expect(press()).toBe(true);
        await settle();
        const fixed = ["He goes. They were late. We has it", 24];
        expect([editor.plainText, editor.cursorOffset]).toEqual(fixed);
        expect(underlines()).toEqual([[28, 31]]);
        expect(status()).not.toContain("alt+.");
        expect(press()).toBe(false);
        bridgeState = "";
        editor.undo();
        expect([editor.plainText, editor.cursorOffset]).toEqual(["He go. They were late. We has it", 22]);
        editor.undo();
        expect([editor.plainText, editor.cursorOffset]).toEqual([text, 21]);
        // The text is the same as in the last check, but all marks must come back.
        await ready();
        await settle();
        expect(underlines()).toEqual([[3, 6], [12, 15], [25, 28]]);
        expect(await sentSignals()).toEqual([[2, "accepted"], [1, "accepted"]]);
    });

    it.each([
        ["letters that make the word longer", "ing", undefined, "He going"],
        ["an apostrophe", "'s", undefined, "He go's"],
        ["an edit before the mark", "Now ", 0, "Now He go"],
    ])("gives the key to the host after %s", async (_, typed, at, expected) => {
        await start("He go", [["go", "goes"]], undefined, [], slow);
        if (at !== undefined) await moveTo(at);
        editor.insertText(typed);
        await settle();
        expect(status()).not.toContain("alt+.");
        expect(press()).toBe(false);
        expect(editor.plainText).toBe(expected);
    });

    it("gives the key to the host after a different word of the same length before the mark", async () => {
        await start("He go", [["go", "goes"]], undefined, [], slow);
        editor.setSelection(0, 2);
        editor.insertText("We");
        await settle();
        expect(press()).toBe(false);
        expect(editor.plainText).toBe("We go");
    });

    it("gives the key to the host after a letter in the text behind the word", async () => {
        await start("He go home", [["go", "goes"]], 5, [], slow);
        editor.insertText("t");
        await settle();
        expect(press()).toBe(false);
        expect(editor.plainText).toBe("He got home");
    });

    it("gives the key to the host while the bridge is away", async () => {
        await start("He go", [["go", "goes"]], 5);
        bridgeAway = true;
        editor.insertText(" now");
        await vi.waitFor(() => expect(bridgeState).toBe("unavailable"));
        expect(press()).toBe(false);
        expect(editor.plainText).toBe("He go now");
    });

    it("applies the pinned mark, not the nearest mark before the cursor", async () => {
        await start("He go. They was late.", [["go", "goes"], ["was", "were"]], 13);
        expect(press()).toBe(true);
        expect(editor.plainText).toBe("He go. They were late.");
        expect(await sentSignals()).toEqual([[2, "accepted"]]);
    });
});
