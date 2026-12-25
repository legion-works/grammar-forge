import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { describeNative, mountNativeComposer, type NativeComposer } from "./native-editor.test-helper";
import type { KeymapLayer, TuiApi } from "./opencode-types";
import { startOrchestrator, type OrchestratorDeps } from "./orchestrator";

const bunHost = globalThis as { Bun?: unknown };

describeNative("suggestion offsets in the OpenTUI editor", () => {
    let setup: NativeComposer["setup"];
    let editor: NativeComposer["editor"];
    let adapter: NativeComposer["adapter"];
    let failure: NativeComposer["failure"];
    let stop: (() => void) | undefined;

    beforeEach(async () => {
        ({ setup, editor, adapter, failure } = await mountNativeComposer());
        // Bun.stringWidth gives a tab the width 0. OpenTUI gives it the width 2.
        bunHost.Bun = { stringWidth: (text: string) => text.replaceAll("\t", "").replaceAll("\u0301", "").length };
    });

    afterEach(async () => {
        stop?.();
        stop = undefined;
        delete bunHost.Bun;
        adapter.dispose();
        await setup.dispose();
        expect(failure).not.toHaveBeenCalled();
    });

    const underlines = () => editor.extmarks.getAllForTypeId(editor.extmarks.getTypeId("grammarforge-issue")!)
        .map(({ start, end }) => [start, end]);

    function start(
        text: string,
        spans: Array<[start: number, end: number, replacement: string]>,
        options: Record<string, unknown> = {},
        deps: OrchestratorDeps = {},
    ) {
        editor.insertText(text);
        const commands = new Map<string, () => unknown>();
        const api: TuiApi = {
            prompt: adapter.prompt,
            keymap: {
                registerLayer: (layer: KeymapLayer) => {
                    for (const { name, run } of layer.commands ?? []) commands.set(name, run);
                    return () => undefined;
                },
            },
            ui: { toast: () => undefined },
            theme: { syntax: adapter.syntax },
            lifecycle: { onDispose: () => () => undefined },
        };
        stop = startOrchestrator(api, { realtimeDelayMs: 1, ...options }, {
            correct: async (request: { text: string }) => ({
                original: text,
                score: 50,
                suggestions: request.text !== text ? [] : spans.map(([from, to, replacement], index) => ({
                    id: index + 1, span: { start: from, end: to }, replacement, model: "harper",
                })),
            }),
            fetch: async () => new Response(null, { status: 204 }),
            ...deps,
        } as OrchestratorDeps);
        return (name: string) => commands.get(`grammarforge.${name}`)!();
    }

    // The spans are UTF-8 byte offsets. The underlines are display cells. Both are counted by hand.
    it("underlines, selects and applies the second of two equal words after tabs", async () => {
        const run = start("\t\tgo. go", [[6, 8, "goes"]]);
        await vi.waitFor(() => expect(underlines()).toHaveLength(1));
        const marks = underlines();
        run("review.next");
        const cursor = editor.cursorOffset;
        run("details.apply");
        expect(editor.plainText).toBe("\t\tgo. goes");
        expect({ marks, cursor }).toEqual({ marks: [[8, 10]], cursor: 8 });
        editor.undo();
        expect(editor.plainText).toBe("\t\tgo. go");
    });

    it("applies all fixes at their own words when a fix adds a tab", async () => {
        const run = start("\tgo go\tgo", [[1, 3, "goes"], [4, 6, "go\tnow"], [7, 9, "went"]]);
        await vi.waitFor(() => expect(underlines()).toHaveLength(3));
        const marks = underlines();
        run("applyAll");
        expect(editor.plainText).toBe("\tgoes go\tnow\twent");
        expect(marks).toEqual([[2, 4], [5, 7], [9, 11]]);
    });

    it("takes back the fixes of one apply-all with one undo each, in reverse order", async () => {
        const text = "i am. He go. They was late.";
        const run = start(text, [[0, 1, "I"], [9, 11, "goes"], [18, 21, "were"]]);
        await vi.waitFor(() => expect(underlines()).toEqual([[0, 1], [9, 12], [18, 21]]));
        run("applyAll");
        expect(editor.plainText).toBe("I am. He goes. They were late.");
        const undone = ["i am. He goes. They were late.", "i am. He go. They were late.", text];
        for (const expected of undone) {
            editor.undo();
            expect(editor.plainText).toBe(expected);
        }
        for (const expected of [undone[1], undone[0], "I am. He goes. They were late."]) {
            editor.redo();
            expect(editor.plainText).toBe(expected);
        }
        for (const _ of undone) editor.undo();
        // The undo of the host also restores old underlines. The adapter removes them before a frame.
        await vi.waitFor(async () => {
            await setup.renderOnce();
            expect(underlines()).toEqual([[0, 1], [9, 12], [18, 21]]);
        });
    });

    it("skips a suggestion with an edge in a host grapheme", async () => {
        const run = start("cafe\u0301 go", [[3, 4, "a"], [7, 9, "goes"]]);
        await vi.waitFor(() => expect(underlines()).not.toEqual([]));
        expect(underlines()).toEqual([[5, 7]]);
        run("applyAll");
        expect(editor.plainText).toBe("cafe\u0301 goes");
    });

    it("skips an insertion that would go after zero-width text", async () => {
        const run = start("\tgo now\u200b", [[1, 3, "goes"], [7, 7, "!"]]);
        await vi.waitFor(() => expect(underlines()).not.toEqual([]));
        run("applyAll");
        expect(editor.plainText).toBe("\tgoes now\u200b");
    });

    it("gives the full cell range to a rephrase of text with tabs", async () => {
        const onBridgeState = vi.fn();
        const run = start("\t\tgo. go", [], {}, {
            onBridgeState,
            rephrase: async () => ({ original: "", rephrased: "Go twice.", alternatives: [] }),
        } as unknown as OrchestratorDeps);
        const replace = vi.spyOn(adapter.prompt.ref()!, "replaceRange");
        // A change event cancels a rephrase, so wait for the check that follows the first event.
        await vi.waitFor(() => expect(onBridgeState).toHaveBeenLastCalledWith("ready"));
        run("rephrase");
        await vi.waitFor(() => {
            run("rephrase.accept");
            expect(replace).toHaveBeenCalled();
        });
        expect(replace).toHaveBeenCalledExactlyOnceWith(0, 10, "Go twice.");
    });

    it("offers a completion at the end of text with a tab", async () => {
        const renderGhost = vi.fn();
        start("\tHe wants to go to th", [], { completionEnabled: true, completionDebounceMs: 1 }, {
            complete: async () => ({ continuation: "shop" }),
            ghostRenderer: { renderGhost, clearGhost: () => undefined },
        } as unknown as OrchestratorDeps);
        editor.insertText("e");
        await vi.waitFor(() => expect(renderGhost).toHaveBeenCalled());
        expect(renderGhost.mock.calls[0]?.[1]).toBe(23);
    });

    it("drops a completion if the text changed during the request", async () => {
        const renderGhost = vi.fn();
        let answer!: (result: { continuation: string }) => void;
        const complete = vi.fn(() => new Promise<{ continuation: string }>((resolve) => { answer = resolve; }));
        start("去 He wants to go to th", [], { completionEnabled: true, completionDebounceMs: 1 }, {
            complete,
            ghostRenderer: { renderGhost, clearGhost: () => undefined },
        } as unknown as OrchestratorDeps);
        editor.insertText("e");
        await vi.waitFor(() => expect(complete).toHaveBeenCalledOnce());
        editor.insertText(" new");
        answer({ continuation: "shop" });
        await new Promise((resolve) => setTimeout(resolve, 20));
        expect(renderGhost).not.toHaveBeenCalled();
    });
});
