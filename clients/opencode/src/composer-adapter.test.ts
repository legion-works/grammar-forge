import { EventEmitter } from "node:events";
import { describe, expect, it, vi } from "vitest";
import * as adapterModule from "./composer-adapter";
import { maskPastePlaceholders } from "./paste-mask";

interface Mark {
    id: number;
    start: number;
    end: number;
    typeId?: number;
    styleId?: number;
    virtual?: boolean;
}

export function fakeEditor(plainText = "He go", composer = true) {
    const editBuffer = new EventEmitter();
    const marks = new Map<number, Mark>();
    const types = new Map<string, number>(composer ? [["prompt-part", 1]] : []);
    let nextId = 0;
    let selection: [number, number] | undefined;
    return {
        ...(composer ? { getClipboardText: () => plainText } : {}),
        plainText,
        cursorOffset: 0,
        isDestroyed: false,
        editBuffer,
        syntaxStyle: { registerStyle: vi.fn(() => 10), getStyleId: () => null },
        marks,
        extmarks: {
            getTypeId: (name: string) => types.get(name) ?? null,
            registerType: vi.fn((name: string) => {
                const id = types.get(name) ?? types.size + 1;
                types.set(name, id);
                return id;
            }),
            create: (mark: Omit<Mark, "id">) => {
                const id = ++nextId;
                marks.set(id, { ...mark, id });
                return id;
            },
            delete: (id: number) => marks.delete(id),
            getAllForTypeId: (typeId: number) => [...marks.values()].filter((mark) => mark.typeId === typeId),
        },
        getTextRange(start: number, end: number) {
            return this.plainText.slice(start, end);
        },
        setSelection: vi.fn((start: number, end: number) => { selection = [start, end]; }),
        insertText(text: string) {
            const [start, end] = selection ?? [this.cursorOffset, this.cursorOffset];
            this.plainText = this.plainText.slice(0, start) + text + this.plainText.slice(end);
            selection = undefined;
            editBuffer.emit("content-changed");
            editBuffer.emit("content-changed");
        },
        deleteSelection: vi.fn(function (this: { insertText(text: string): void }) {
            this.insertText("");
        }),
        focus: vi.fn(),
    };
}

export class FakeRenderer extends EventEmitter {
    frames = new Set<() => Promise<void>>();
    constructor(public currentFocusedEditor: unknown = null) { super(); }
    setFrameCallback(callback: () => Promise<void>) { this.frames.add(callback); }
    removeFrameCallback(callback: () => Promise<void>) { this.frames.delete(callback); }
    async frame() { await Promise.all([...this.frames].map((callback) => callback())); }
    focus(editor: unknown) {
        const previous = this.currentFocusedEditor;
        this.currentFocusedEditor = editor;
        this.emit("focused_editor", editor, previous);
    }
}

function mount(renderer: FakeRenderer) {
    expect(adapterModule).toHaveProperty("createComposerAdapter");
    return adapterModule.createComposerAdapter(renderer, vi.fn());
}

describe("OC2 composer adapter", () => {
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
        editor.getTextRange = (start, end) => editor.plainText.slice(Math.max(0, start - 1), end - 1);
        editor.extmarks.create({ start: 3, end: 20, typeId: 1, virtual: true });
        const adapter = mount(new FakeRenderer(editor));
        const { input, parts } = adapter.prompt.ref()!.current;
        expect(maskPastePlaceholders(input, parts)).toBe(`去 ${" ".repeat(17)} he go`);
        adapter.dispose();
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
