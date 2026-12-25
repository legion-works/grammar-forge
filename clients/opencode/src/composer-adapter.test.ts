import { describe, expect, it, vi } from "vitest";
import * as adapterModule from "./composer-adapter";
import { fakeEditor, FakeRenderer } from "./composer-adapter.test-helper";
import { maskPastePlaceholders } from "./paste-mask";

function mount(renderer: FakeRenderer) {
    expect(adapterModule).toHaveProperty("createComposerAdapter");
    return adapterModule.createComposerAdapter(renderer, vi.fn());
}

describe("OC2 composer adapter", () => {
    it("inserts at the issue without replacing an unrelated host selection", () => {
        const editor = fakeEditor("abc def ghi");
        editor.setSelection(0, 3);
        const adapter = mount(new FakeRenderer(editor));
        try {
            expect(adapter.prompt.ref()?.replaceRange(7, 7, "!", "")).toBe(true);
            expect(editor.plainText).toBe("abc def! ghi");
        } finally {
            adapter.dispose();
        }
    });

    it.each([
        "getClipboardText", "plainText", "cursorOffset", "read-only cursorOffset", "getTextRange", "setSelection", "clearSelection",
        "insertText", "deleteSelection", "focus", "extmarks", "extmarks.getTypeId", "extmarks.registerType",
        "extmarks.create", "extmarks.delete", "extmarks.getAllForTypeId", "editBuffer", "editBuffer.on",
        "editBuffer.off", "editBuffer.cellOffsetToStringIndex", "editBuffer.stringIndexToCellOffset", "syntaxStyle.registerStyle", "isDestroyed",
    ])("refuses an editor with an invalid %s before registering marks or listening", async (member) => {
        vi.spyOn(console, "error").mockImplementation(() => undefined);
        try {
            for (const initiallyFocused of [true, false]) {
                const editor = fakeEditor();
                const { registerType } = editor.extmarks;
                const { editBuffer } = editor;
                const [owner, key] = member.split(".");
                if (member === "read-only cursorOffset") Object.defineProperty(editor, "cursorOffset", { writable: false });
                else Reflect.set(key ? Reflect.get(editor, owner!) : editor, key ?? owner!,
                    member === "editBuffer.cellOffsetToStringIndex" || member === "editBuffer.stringIndexToCellOffset" ||
                    member === "isDestroyed" ? "invalid" : undefined);
                const renderer = new FakeRenderer(initiallyFocused ? editor : null);
                const failure = vi.fn();
                const adapter = adapterModule.createComposerAdapter(renderer, failure);
                try {
                    if (!initiallyFocused) {
                        renderer.focus(editor);
                        await Promise.resolve();
                    }
                    expect(failure).toHaveBeenCalledExactlyOnceWith(expect.stringContaining(member.replace("read-only ", "")));
                    expect(adapter.prompt.ref()).toBeUndefined();
                    expect(registerType).not.toHaveBeenCalled();
                    expect(editBuffer.eventNames()).toEqual([]);
                } finally {
                    adapter.dispose();
                }
            }
        } finally {
            vi.restoreAllMocks();
        }
    });

    it("emits cursor changes from the current composer only, including after remount", async () => {
        const first = fakeEditor();
        const renderer = new FakeRenderer(first);
        const adapter = mount(renderer);
        const cursor = vi.fn(() => adapter.prompt.ref()?.cursorOffset);
        const unsubscribe = adapter.prompt.onCursorChange!(cursor);
        try {
            await Promise.resolve();
            cursor.mockClear();
            first.cursorOffset = 3;
            first.editBuffer.emit("cursor-changed");
            await Promise.resolve();
            expect(cursor).toHaveBeenCalledTimes(1);
            expect(cursor).toHaveReturnedWith(3);

            first.isDestroyed = true;
            await renderer.frame();
            expect(first.editBuffer.eventNames()).toEqual([]);
            const second = fakeEditor();
            renderer.focus(second);
            await Promise.resolve();
            await Promise.resolve();
            cursor.mockClear();
            second.cursorOffset = 5;
            first.editBuffer.emit("cursor-changed");
            second.editBuffer.emit("cursor-changed");
            await Promise.resolve();
            expect(cursor).toHaveBeenCalledTimes(1);
            expect(cursor).toHaveReturnedWith(5);
        } finally {
            unsubscribe();
            adapter.dispose();
        }
    });

    it("reports the settled cursor on a composer click without a buffer event", async () => {
        const editor = fakeEditor("He go to school every day.");
        const renderer = new FakeRenderer(editor);
        const adapter = mount(renderer);
        const cursor = vi.fn(() => adapter.prompt.ref()?.cursorOffset);
        adapter.prompt.onCursorChange!(cursor);
        const click = { isStart: true, behavior: "cell", touchedRenderables: [editor] };
        try {
            await Promise.resolve();
            cursor.mockClear();
            renderer.emit("selection", click);
            editor.cursorOffset = 4;
            expect(cursor).not.toHaveBeenCalled();
            await Promise.resolve();
            expect(cursor).toHaveBeenCalledExactlyOnceWith();
            expect(cursor).toHaveReturnedWith(4);
        } finally {
            adapter.dispose();
        }
    });

    it.each(["drag", "word selection", "outside click", "unexpected payload"] as const)("ignores a renderer %s", async (scenario) => {
        const editor = fakeEditor();
        const renderer = new FakeRenderer(editor);
        const adapter = mount(renderer);
        const cursor = vi.fn();
        adapter.prompt.onCursorChange!(cursor);
        const click = { isStart: true, behavior: "cell", touchedRenderables: [editor] };
        const payloads = {
            drag: { ...click, isStart: false, selectedRenderables: [editor] },
            "word selection": { ...click, behavior: "word", selectedRenderables: [editor] },
            "outside click": { ...click, touchedRenderables: [fakeEditor()] },
            "unexpected payload": { ...click, touchedRenderables: undefined },
        } as const;
        try {
            await Promise.resolve();
            cursor.mockClear();
            editor.cursorOffset = 4;
            renderer.emit("selection", payloads[scenario]);
            await Promise.resolve();
            expect(cursor).not.toHaveBeenCalled();
            expect(adapter.prompt.ref()?.cursorOffset).toBe(4);
        } finally {
            adapter.dispose();
        }
    });

    it("does not attach a widget with a clipboard method inherited from its prototype", () => {
        class Palette {
            getClipboardText() { return "search"; }
        }
        const editor = Object.assign(new Palette(), fakeEditor());
        Reflect.deleteProperty(editor, "getClipboardText");
        Reflect.set(editor.extmarks, "getTypeId", () => null);
        const adapter = mount(new FakeRenderer(editor));
        try {
            expect(adapter.prompt.ref()).toBeUndefined();
            expect(editor.extmarks.registerType).not.toHaveBeenCalled();
        } finally {
            adapter.dispose();
        }
    });

    it("keeps the composer attached through a palette, then attaches to a different widget", async () => {
        const first = fakeEditor();
        const renderer = new FakeRenderer(first);
        const adapter = mount(renderer);
        expect(adapter.prompt.ref()?.text).toBe("He go");
        expect(adapter.prompt.ref()?.offsetToScreen).toBeUndefined();
        const palette = fakeEditor("search", false);
        renderer.focus(palette);
        await Promise.resolve();
        expect(adapter.prompt.ref()).toBeUndefined();
        expect(palette.extmarks.registerType).not.toHaveBeenCalled();
        expect(first.editBuffer.listenerCount("content-changed")).toBe(1);
        const second = fakeEditor("New composer");
        renderer.focus(second);
        await Promise.resolve();
        expect(adapter.prompt.ref()?.text).toBe("New composer");
        expect(first.editBuffer.listenerCount("content-changed")).toBe(0);
        expect(renderer.listenerCount("selection")).toBe(1);
        adapter.dispose();
        expect(second.editBuffer.eventNames()).toEqual([]);
        expect(renderer.eventNames()).toEqual([]);
        expect(renderer.frames.size).toBe(0);
    });

    it("repaints after a mark-only wipe and style swap; cleans up only its own marks", async () => {
        const editor = fakeEditor();
        const renderer = new FakeRenderer(editor);
        const adapter = mount(renderer);
        const ref = adapter.prompt.ref()!;
        const type = ref.extmarks.registerType("grammarforge");
        const styleId = adapter.syntax().registerStyle("issue", { underline: true });
        ref.extmarks.create({ start: 3, end: 5, typeId: type, styleId });
        expect(editor.extmarks.getAllForTypeId(type)).toEqual([
            { id: 1, start: 3, end: 5, typeId: type, styleId: 10, virtual: false },
        ]);
        editor.marks.clear();
        await renderer.frame();
        expect(editor.extmarks.getAllForTypeId(type)).toHaveLength(1);
        const hostMark = editor.extmarks.create({ start: 0, end: 2, typeId: 1, virtual: true });
        editor.syntaxStyle = { registerStyle: vi.fn(() => 55), getStyleId: () => null };
        await renderer.frame();
        expect(editor.syntaxStyle.registerStyle).toHaveBeenCalledWith("issue", { underline: true });
        expect(editor.extmarks.getAllForTypeId(type)[0]?.styleId).toBe(55);
        adapter.dispose();
        expect([...editor.marks.keys()]).toEqual([hostMark]);
    });

    it("uses replace, delete and insert paths and emits once for two replacement events", async () => {
        const editor = fakeEditor();
        const adapter = mount(new FakeRenderer(editor));
        await Promise.resolve();
        const observe = vi.fn(() => adapter.prompt.ref()?.text);
        adapter.prompt.onChange(observe);
        const ref = adapter.prompt.ref()!;
        expect(ref.replaceRange(3, 5, "goes", "go")).toBe(true);
        expect(editor.setSelection).toHaveBeenCalledWith(3, 5);
        expect(observe).not.toHaveBeenCalled();
        await Promise.resolve();
        expect(observe).toHaveBeenCalledTimes(1);
        expect(observe).toHaveReturnedWith("He goes");
        expect(ref.replaceRange(5, 7, "", "es")).toBe(true);
        expect(editor.deleteSelection).toHaveBeenCalledTimes(1);
        expect(ref.replaceRange(5, 5, "es", "")).toBe(true);
        expect(editor.setSelection).toHaveBeenCalledTimes(2);
        expect(editor.plainText).toBe("He goes");
        adapter.dispose();
    });

    it("changes only the different part, or the full range if the host rounds an offset", () => {
        const partial = fakeEditor();
        Object.assign(partial.editBuffer, { stringIndexToCellOffset: (index: number) => index });
        const adapter = mount(new FakeRenderer(partial));
        expect(adapter.prompt.ref()!.replaceRange(3, 5, "goes", "go")).toBe(true);
        expect(partial.plainText).toBe("He goes");
        expect(partial.setSelection).not.toHaveBeenCalled();
        expect(adapter.prompt.ref()!.replaceRange(3, 7, "go", "goes")).toBe(true);
        expect(partial.plainText).toBe("He go");
        expect(partial.setSelection).toHaveBeenCalledExactlyOnceWith(5, 7);
        adapter.dispose();

        const rounded = fakeEditor();
        Object.assign(rounded.editBuffer, { stringIndexToCellOffset: () => 4 });
        const second = mount(new FakeRenderer(rounded));
        expect(second.prompt.ref()!.replaceRange(3, 5, "goes", "go")).toBe(true);
        expect(rounded.plainText).toBe("He goes");
        expect(rounded.setSelection).toHaveBeenCalledExactlyOnceWith(3, 5);
        second.dispose();
    });

    it("refuses edits on stale text, chip overlap, and a former composer", async () => {
        const editor = fakeEditor();
        const renderer = new FakeRenderer(editor);
        const adapter = mount(renderer);
        const ref = adapter.prompt.ref()!;
        expect(ref.replaceRange(3, 5, "went", "do")).toBe(false);
        editor.extmarks.create({ start: 3, end: 5, typeId: 1, virtual: true });
        expect(ref.replaceRange(3, 5, "goes", "go")).toBe(false);
        expect(ref.replaceRange(4, 4, "t", "")).toBe(false);
        renderer.focus(fakeEditor("He go"));
        await Promise.resolve();
        expect(ref.replaceRange(0, 2, "She", "He")).toBe(false);
        expect(editor.setSelection).not.toHaveBeenCalled();
        adapter.dispose();
    });

    it("synthesizes a UTF-16 paste mask from a display-cell mark after CJK text", () => {
        const editor = fakeEditor("去 [Pasted ~1 lines] he go");
        editor.getTextRange = (start, end) => editor.plainText.slice(Math.max(0, start - 1), Math.max(0, end - 1));
        editor.extmarks.create({ start: 3, end: 20, typeId: 1, virtual: true });
        const adapter = mount(new FakeRenderer(editor));
        const { input, parts } = adapter.prompt.ref()!.current;
        expect(maskPastePlaceholders(input, parts)).toBe(`去 ${" ".repeat(17)} he go`);
        adapter.dispose();
    });

    it.each([[0, 2, "He", "We"], [4, 6, "go", "do"]] as const)(
        "edits [%i, %i) next to a prompt part without clearing host marks or replacing the buffer",
        (start, end, expected, replacement) => {
            const editor = Object.assign(fakeEditor("He◆ go"), { setText: vi.fn(), replaceText: vi.fn() });
            const clear = vi.fn();
            Object.assign(editor.extmarks, { clear });
            const chip = editor.extmarks.create({ start: 2, end: 4, typeId: 1, virtual: true });
            const adapter = mount(new FakeRenderer(editor));
            try {
                expect(adapter.prompt.ref()?.replaceRange(start, end, replacement, expected)).toBe(true);
                expect(editor.plainText.slice(start, end)).toBe(replacement);
                expect(editor.marks.get(chip)).toMatchObject({ start: 2, end: 4, typeId: 1 });
                expect(editor.setText).not.toHaveBeenCalled();
                expect(editor.replaceText).not.toHaveBeenCalled();
                expect(clear).not.toHaveBeenCalled();
            } finally {
                adapter.dispose();
            }
        },
    );

    it("knows if the terminal has the focus and reports a change when it comes back", async () => {
        const renderer = new FakeRenderer(fakeEditor());
        const adapter = adapterModule.createComposerAdapter(renderer, vi.fn());
        const changed = vi.fn();
        adapter.prompt.onChange(changed);
        await Promise.resolve();
        changed.mockClear();
        expect(adapter.prompt.hasTerminalFocus?.()).toBe(true);
        renderer.emit("blur");
        expect(adapter.prompt.hasTerminalFocus?.()).toBe(false);
        // Typing proves the focus, also if the terminal did not report it.
        (renderer.currentFocusedEditor as ReturnType<typeof fakeEditor>).insertText("x");
        expect(adapter.prompt.hasTerminalFocus?.()).toBe(true);
        renderer.emit("blur");
        renderer.emit("focus");
        await vi.waitFor(() => expect(changed).toHaveBeenCalled());
        expect(adapter.prompt.hasTerminalFocus?.()).toBe(true);
        adapter.dispose();
        expect(renderer.eventNames()).toEqual([]);
    });

    it("isolates a listener error, then detaches without observing later edits", async () => {
        const editor = fakeEditor();
        const renderer = new FakeRenderer(editor);
        const failed = vi.fn();
        const log = vi.spyOn(console, "error").mockImplementation(() => undefined);
        try {
            const adapter = adapterModule.createComposerAdapter(renderer, failed);
            adapter.prompt.onChange(() => { throw new Error("test failure"); });
            editor.editBuffer.emit("content-changed");
            await Promise.resolve();
            expect(failed).toHaveBeenCalledTimes(1);
            expect(log).toHaveBeenCalledTimes(1);
            expect(editor.editBuffer.eventNames()).toEqual([]);
            expect(renderer.eventNames()).toEqual([]);
            expect(adapter.prompt.ref()).toBeUndefined();
        } finally {
            log.mockRestore();
        }
    });
});
