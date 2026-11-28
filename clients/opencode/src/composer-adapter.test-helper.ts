import { EventEmitter } from "node:events";
import { vi } from "vitest";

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
        clearSelection: vi.fn(() => { selection = undefined; }),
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
