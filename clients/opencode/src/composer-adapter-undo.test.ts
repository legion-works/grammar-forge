import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { TextareaRenderable } from "@opentui/core";
import type { TestRendererSetup } from "@opentui/core/testing";
import { createComposerAdapter } from "./composer-adapter";

// The undo history is in the native OpenTUI library, so a fake editor cannot prove these cases.
// OpenTUI loads that library through node:ffi, which Node 22 does not have.
const hasNativeEditor = process.getBuiltinModule("node:ffi") !== undefined;

describe.skipIf(!hasNativeEditor)("undo of an applied fix in the OpenTUI editor", () => {
    let core: typeof import("@opentui/core");
    let setup: TestRendererSetup;
    let editor: TextareaRenderable;
    let adapter: ReturnType<typeof createComposerAdapter>;
    let partType: number;
    const failure = vi.fn();

    beforeEach(async () => {
        core = await import("@opentui/core");
        const testing = await import("@opentui/core/testing");
        setup = await testing.createTestRenderer({ width: 80, height: 10 });
        const syntaxStyle = core.SyntaxStyle.create(setup.renderer.nativeScene);
        editor = Object.assign(new core.TextareaRenderable(setup.renderer, { width: 80, height: 5, syntaxStyle }), {
            getClipboardText: () => "",
        });
        partType = editor.extmarks.registerType("prompt-part");
        setup.renderer.root.add(editor);
        editor.focus();
        failure.mockClear();
        adapter = createComposerAdapter(setup.renderer, failure);
    });

    afterEach(async () => {
        adapter.dispose();
        await setup.dispose();
        expect(failure).not.toHaveBeenCalled();
    });

    const part = (start: number, end: number) =>
        editor.extmarks.create({ start, end, typeId: partType, virtual: true, data: { file: "a.ts" } });
    const apply = (start: number, end: number, replacement: string, expected: string) =>
        adapter.prompt.ref()!.replaceRange(start, end, replacement, expected);

    // Offsets are display cells, counted by hand. `cursor` is the end of the replacement.
    it.each([
        ["insertion at the end", "He go to school.", 3, 5, "go", "goes", "He goes to school.", 7],
        ["insertion at the start", "It is typical.", 6, 13, "typical", "atypical", "It is atypical.", 14],
        ["insertion in the middle", "I have alot of it.", 7, 11, "alot", "a lot", "I have a lot of it.", 12],
        ["insertion of a repeated letter", "It is to late.", 6, 8, "to", "too", "It is too late.", 9],
        ["deletion at the end", "I goes there.", 2, 6, "goes", "go", "I go there.", 4],
        ["deletion at the start", "It is atypical.", 6, 14, "atypical", "typical", "It is typical.", 13],
        ["deletion of a repeated word", "Read the the book.", 5, 12, "the the", "the", "Read the book.", 8],
        ["insertion after an emoji", "👩‍💻 He go home", 6, 8, "go", "goes", "👩‍💻 He goes home", 10],
        ["insertion after wide characters", "去去 he go", 8, 10, "go", "goes", "去去 he goes", 12],
        ["insertion after a wide character in the range", "a 去go b", 2, 6, "去go", "去goes", "a 去goes b", 8],
        ["insertion on the second line", "Hello.\nHe go home", 10, 12, "go", "goes", "Hello.\nHe goes home", 14],
    ] as const)("restores the text with one undo: %s", (_, text, start, end, expected, replacement, fixed, cursor) => {
        editor.insertText(text);
        expect(apply(start, end, replacement, expected)).toBe(true);
        expect(editor.plainText).toBe(fixed);
        expect(editor.cursorOffset).toBe(cursor);
        editor.undo();
        expect(editor.plainText).toBe(text);
        editor.redo();
        expect(editor.plainText).toBe(fixed);
    });

    it.each([
        ["joins the next character", "a💻", 0, 1, "a", "a👩\u200d", "a👩\u200d💻", 3],
        ["the host normalizes", "goX", 0, 2, "go", "go\r\n", "go\nX", 3],
    ] as const)("puts the cursor after a replacement that %s", (_, text, start, end, expected, replacement, fixed, cursor) => {
        editor.insertText(text);
        expect(apply(start, end, replacement, expected)).toBe(true);
        expect(editor.plainText).toBe(fixed);
        expect(editor.cursorOffset).toBe(cursor);
    });

    it("reports a finished edit when offset conversion fails after the write", () => {
        const text = "It is typical.";
        editor.insertText(text);
        const convert = editor.editBuffer.stringIndexToCellOffset.bind(editor.editBuffer);
        editor.editBuffer.stringIndexToCellOffset = (index) => {
            if (editor.plainText !== text) throw new Error("test failure");
            return convert(index);
        };
        expect(apply(6, 13, "atypical", "typical")).toBe(true);
        expect(editor.plainText).toBe("It is atypical.");
        expect(editor.cursorOffset).toBe(14);
    });

    it("reports a finished edit when the cursor cannot move after the write", () => {
        const text = "It is typical.";
        editor.insertText(text);
        const cursor = Object.getOwnPropertyDescriptor(core.EditBufferRenderable.prototype, "cursorOffset")!;
        const log = vi.spyOn(console, "error").mockImplementation(() => undefined);
        Object.defineProperty(editor, "cursorOffset", {
            configurable: true,
            get: () => cursor.get!.call(editor),
            set: (offset: number) => {
                if (editor.plainText !== text) throw new Error("test failure");
                cursor.set!.call(editor, offset);
            },
        });
        try {
            expect(apply(6, 13, "atypical", "typical")).toBe(true);
            expect(editor.plainText).toBe("It is atypical.");
            expect(log).toHaveBeenCalledExactlyOnceWith("GrammarForge: move composer cursor");
        } finally {
            log.mockRestore();
        }
    });

    // OpenTUI 0.9.18 records the deletion and the insertion of one replacement as two undo steps.
    it.each([
        ["word", "They was late.", 5, 8, "was", "were", "They were late."],
        ["case", "i am", 0, 1, "i", "I", "I am"],
        ["combining accent", "a cafe", 2, 6, "cafe", "cafe\u0301", "a cafe\u0301"],
    ] as const)("restores the text with two undos: %s substitution", (_, text, start, end, expected, replacement, fixed) => {
        editor.insertText(text);
        expect(apply(start, end, replacement, expected)).toBe(true);
        expect(editor.plainText).toBe(fixed);
        editor.undo();
        editor.undo();
        expect(editor.plainText).toBe(text);
        editor.redo();
        editor.redo();
        expect(editor.plainText).toBe(fixed);
    });

    it.each([
        ["go", "goes", "[a.ts]goes[b.ts] end", [0, 6], [10, 16]],
        ["go", "ago", "[a.ts]ago[b.ts] end", [0, 6], [9, 15]],
        ["go", "g", "[a.ts]g[b.ts] end", [0, 6], [7, 13]],
        ["go", "o", "[a.ts]o[b.ts] end", [0, 6], [7, 13]],
        ["go", "do", "[a.ts]do[b.ts] end", [0, 6], [8, 14]],
    ] as const)("keeps the host marks on both sides of %s → %s, also after undo", (expected, replacement, fixed, left, right) => {
        const text = "[a.ts]go[b.ts] end";
        editor.insertText(text);
        const ids = [part(0, 6), part(8, 14)];
        const marks = () => editor.extmarks.getAllForTypeId(partType)
            .map(({ id, start, end, data }) => ({ id, start, end, data }));
        const data = { file: "a.ts" };
        for (const cursor of [0, 18]) {
            editor.cursorOffset = cursor;
            expect(apply(6, 8, replacement, expected)).toBe(true);
            expect(editor.plainText).toBe(fixed);
            expect(marks()).toEqual([
                { id: ids[0], start: left[0], end: left[1], data },
                { id: ids[1], start: right[0], end: right[1], data },
            ]);
            while (editor.plainText !== text) expect(editor.undo() && editor.editBuffer.canUndo()).toBe(true);
            expect(marks()).toEqual([
                { id: ids[0], start: 0, end: 6, data },
                { id: ids[1], start: 8, end: 14, data },
            ]);
        }
    });

    it("clears a host selection before the edit and reports the restored text once", async () => {
        editor.insertText("He go to school.");
        await Promise.resolve();
        const texts: string[] = [];
        adapter.prompt.onChange(() => texts.push(adapter.prompt.ref()!.text));
        editor.setSelection(9, 15);
        expect(apply(3, 5, "goes", "go")).toBe(true);
        await Promise.resolve();
        editor.undo();
        await Promise.resolve();
        expect(texts).toEqual(["He goes to school.", "He go to school."]);
    });

    it("can underline the restored text and leaves no underline after redo", async () => {
        editor.insertText("He go to school.");
        const ref = adapter.prompt.ref()!;
        const typeId = ref.extmarks.registerType("issue");
        const own = () => editor.extmarks.getAllForTypeId(typeId).map(({ start, end }) => [start, end]);
        const styleId = adapter.syntax().registerStyle("issue", { underline: true });
        const first = ref.extmarks.create({ start: 3, end: 5, typeId, styleId });
        expect(own()).toEqual([[3, 5]]);
        expect(apply(3, 5, "goes", "go")).toBe(true);
        ref.extmarks.delete(first);
        editor.undo();
        await Promise.resolve();
        const second = ref.extmarks.create({ start: 3, end: 5, typeId, styleId });
        await setup.renderOnce();
        expect(own()).toEqual([[3, 5]]);
        ref.extmarks.delete(second);
        editor.redo();
        await setup.renderOnce();
        expect(editor.plainText).toBe("He goes to school.");
        expect(own()).toEqual([]);
    });
});
