import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { createComposerAdapter } from "./composer-adapter";
import { describeNative, mountNativeComposer, type NativeComposer } from "./native-editor.test-helper";

describeNative("undo of an applied fix in the OpenTUI editor", () => {
    let core: NativeComposer["core"];
    let setup: NativeComposer["setup"];
    let editor: NativeComposer["editor"];
    let adapter: NativeComposer["adapter"];
    let partType: number;
    let failure: NativeComposer["failure"];

    beforeEach(async () => {
        ({ core, setup, editor, adapter, partType, failure } = await mountNativeComposer());
    });

    afterEach(async () => {
        adapter.dispose();
        await setup.dispose();
        expect(failure).not.toHaveBeenCalled();
    });

    const was = "They was late.";
    const between = "They  late.";
    const were = "They were late.";
    // Editor events and the adapter use microtasks. A timer starts after them.
    const settle = () => new Promise((resolve) => setTimeout(resolve));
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
    // `undone` is the cursor that two presses of the host give: the end of the text, where the user typed.
    it.each([
        ["word", "They was late.", 5, 8, "was", "were", "They were late.", 14, 9],
        ["case", "i am", 0, 1, "i", "I", "I am", 4, 1],
        ["combining accent", "a cafe", 2, 6, "cafe", "cafe\u0301", "a cafe\u0301", 6, 6],
        ["wide characters", "去 was 去", 3, 6, "was", "were", "去 were 去", 9, 7],
        ["more than one line", "a\nb c", 0, 3, "a\nb", "x\ny\nz", "x\ny\nz c", 5, 5],
    ] as const)("restores the text with one undo: %s substitution", async (_, text, start, end, expected, replacement, fixed, undone, cursor) => {
        editor.insertText(text);
        await settle();
        const texts: string[] = [];
        adapter.prompt.onChange(() => texts.push(adapter.prompt.ref()!.text));
        expect(apply(start, end, replacement, expected)).toBe(true);
        expect([editor.plainText, editor.cursorOffset]).toEqual([fixed, cursor]);
        await settle();
        for (let round = 0; round < 2; round++) {
            editor.undo();
            expect([editor.plainText, editor.cursorOffset]).toEqual([text, undone]);
            await settle();
            editor.redo();
            expect([editor.plainText, editor.cursorOffset]).toEqual([fixed, cursor]);
            await settle();
        }
        expect(texts).toEqual([fixed, text, fixed, text, fixed]);
    });

    it("renders no text between the two steps of a substitution", async () => {
        editor.insertText(was);
        const frames: string[] = [];
        const capture = async () => {
            await setup.renderOnce();
            frames.push(setup.captureCharFrame().split("\n")[0]!.trimEnd());
        };
        expect(apply(5, 8, "were", "was")).toBe(true);
        await capture();
        editor.undo();
        await capture();
        editor.redo();
        await capture();
        expect(frames).toEqual([were, was, were]);
    });

    it("takes back one fix or one user step with each undo", () => {
        editor.insertText("i go. They was late.");
        expect(apply(11, 14, "were", "was")).toBe(true);
        expect(apply(2, 4, "goes", "go")).toBe(true);
        editor.cursorOffset = 23;
        editor.insertText("!");
        expect(apply(0, 1, "I", "i")).toBe(true);
        const texts = [
            "i go. They was late.",
            "i go. They were late.",
            "i goes. They were late.",
            "i goes. They were late.!",
            "I goes. They were late.!",
        ];
        expect(editor.plainText).toBe(texts[4]);
        for (const text of texts.slice(0, 4).reverse()) {
            editor.undo();
            expect(editor.plainText).toBe(text);
        }
        for (const text of texts.slice(1)) {
            editor.redo();
            expect(editor.plainText).toBe(text);
        }
    });

    it("does nothing when the user deletes the same letters", async () => {
        editor.insertText(was);
        expect(apply(5, 8, "were", "was")).toBe(true);
        editor.undo();
        const select = () => {
            editor.setSelection(5, 8);
            editor.deleteSelection();
        };
        select();
        await settle();
        expect(editor.plainText).toBe(between);
        editor.insertText("x");
        editor.undo();
        await settle();
        expect(editor.plainText).toBe(between);
        editor.undo();
        expect(editor.plainText).toBe(was);
        editor.redo();
        await settle();
        expect(editor.plainText).toBe(between);
    });

    it("does nothing when the user deletes and types the letters of the fix again", () => {
        editor.insertText(was);
        expect(apply(5, 8, "were", "was")).toBe(true);
        editor.setSelection(5, 9);
        editor.deleteSelection();
        editor.insertText("were");
        expect(editor.plainText).toBe(were);
        for (const text of [between, were, was]) {
            editor.undo();
            expect(editor.plainText).toBe(text);
        }
    });

    it("does not complete a step of a fix after the host clears the prompt", () => {
        editor.insertText(was);
        expect(apply(5, 8, "were", "was")).toBe(true);
        editor.clear();
        // The host records no step for a clear, so its undo goes to the step before the last edit.
        editor.undo();
        expect(editor.plainText).toBe(between);
        editor.undo();
        expect(editor.plainText).toBe(was);
        editor.redo();
        expect(editor.plainText).toBe(between);
    });

    it("pairs the steps of a new fix after the host clears the prompt", () => {
        editor.insertText(was);
        expect(apply(5, 8, "were", "was")).toBe(true);
        editor.clear();
        editor.insertText("i am");
        expect(apply(0, 1, "I", "i")).toBe(true);
        editor.undo();
        expect(editor.plainText).toBe("i am");
        editor.redo();
        expect(editor.plainText).toBe("I am");
    });

    it("does nothing in the history of a text that the host loads", () => {
        editor.insertText(was);
        expect(apply(5, 8, "were", "was")).toBe(true);
        editor.setText(were);
        editor.setSelection(5, 9);
        editor.deleteSelection();
        editor.insertText("were");
        editor.undo();
        expect(editor.plainText).toBe(between);
    });

    it("continues at the cursor of the user after undo and redo", () => {
        editor.insertText(was);
        expect(apply(5, 8, "were", "was")).toBe(true);
        editor.gotoBufferEnd();
        editor.undo();
        editor.redo();
        expect(editor.cursorOffset).toBe(15);
        editor.insertText("!");
        expect(editor.plainText).toBe("They were late.!");
    });

    it.each(["undo", "redo"] as const)("does not complete a later user step after the second %s step fails", (direction) => {
        for (const fault of [() => null, () => { throw new Error("test failure"); }]) {
            adapter.dispose();
            editor.setText(was);
            const move = editor.editBuffer[direction].bind(editor.editBuffer);
            let broken = false;
            editor.editBuffer[direction] = () => broken && editor.plainText === between ? fault() : move();
            adapter = createComposerAdapter(setup.renderer, failure);
            expect(apply(5, 8, "were", "was")).toBe(true);
            if (direction === "redo") editor.undo();
            broken = true;
            const log = vi.spyOn(console, "error").mockImplementation(() => undefined);
            editor[direction]();
            log.mockRestore();
            expect(editor.plainText).toBe(between);
            broken = false;
            // These edits start on the text with the mark, so the mark is in all of their steps.
            editor.insertText("a");
            editor.deleteCharBackward();
            editor.insertText("b");
            editor.undo();
            expect(editor.plainText).toBe(between);
        }
    });

    it.each(["before", "after"] as const)("restores the text and reports no edit when the insertion fails %s the write", (moment) => {
        editor.insertText(was);
        const insertText = editor.insertText.bind(editor);
        const insert = vi.spyOn(editor, "insertText").mockImplementation((text) => {
            if (moment === "after") insertText(text);
            throw new Error("test failure");
        });
        const log = vi.spyOn(console, "error").mockImplementation(() => undefined);
        expect(apply(5, 8, "were", "was")).toBe(false);
        log.mockRestore();
        insert.mockRestore();
        expect(editor.plainText).toBe(was);
        expect(failure).toHaveBeenCalledExactlyOnceWith("edit composer range");
        failure.mockClear();
    });

    // `presses` is 2 if two separate steps would put the replacement at a different place than the host does.
    it.each([
        ["words", "They was late.", "They ", "was", "were", 1],
        ["the text start", "was late.", "", "was", "were", 1],
        ["the text end", "They was", "They ", "was", "were", 1],
        ["line breaks", "a\nwas\nb", "a\n", "was", "x\ny", 1],
        ["zero-width text after", "a was\u200b b", "a ", "was", "were", 2],
        ["zero-width text after a line start", "was\u200b b", "", "was", "were", 2],
        ["characters that join", "🇿was🇦 b", "🇿", "was", "were", 2],
        ["characters that join and are also in the replacement", "🇿was🇦 b", "🇿", "was", "were🇦", 2],
        ["characters that join and are the replacement", "🇿was🇦 b", "🇿", "was", "🇦", 2],
    ] as const)("gives the same text, cursor and host marks as one host replacement: %s", async (_, text, before, expected, replacement, presses) => {
        const host = await mountNativeComposer();
        host.adapter.dispose();
        try {
            const results = [editor, host.editor].map((target) => {
                target.insertText(text);
                const cell = (index: number) => target.editBuffer.stringIndexToCellOffset(index);
                const start = cell(before.length);
                const end = cell(before.length + expected.length);
                const last = cell(text.length);
                const typeId = target.extmarks.registerType("host-test");
                for (const [from, to] of [[0, start], [end, last], [0, last], [start, end], [start, start], [end, end], [start + 1, end - 1]] as const) {
                    target.extmarks.create({ start: from, end: to, typeId });
                }
                for (const [from, to] of [[0, start], [end, last]] as const) {
                    if (from < to) target.extmarks.create({ start: from, end: to, typeId, virtual: true });
                }
                const read = () => ({
                    text: target.plainText,
                    cursor: target.cursorOffset,
                    marks: target.extmarks.getAllForTypeId(typeId).map(({ start, end, virtual }) => [start, end, virtual]),
                });
                const states = [read()];
                if (target === editor) {
                    expect(apply(start, end, replacement, expected)).toBe(true);
                } else {
                    target.setSelection(start, end);
                    target.insertText(replacement);
                }
                states.push(read());
                const count = target === editor ? presses : 2;
                for (const move of ["undo", "redo"] as const) {
                    for (let press = 0; press < count; press++) target[move]();
                    states.push(read());
                }
                return states;
            });
            expect(results[0]).toEqual(results[1]);
            expect(results[1]![2]!.text).toBe(text);
        } finally {
            await host.setup.dispose();
        }
    });

    it.each(["undo", "redo", "clear"] as const)("keeps the two steps of a host without editBuffer.%s", (member) => {
        adapter.dispose();
        const { undo, redo } = editor.editBuffer;
        Object.assign(editor.editBuffer, { [member]: undefined });
        adapter = createComposerAdapter(setup.renderer, failure);
        editor.insertText(was);
        expect(apply(5, 8, "were", "was")).toBe(true);
        expect(editor.plainText).toBe(were);
        undo.call(editor.editBuffer);
        expect(editor.plainText).toBe(between);
        undo.call(editor.editBuffer);
        expect(editor.plainText).toBe(was);
        redo.call(editor.editBuffer);
        expect(editor.plainText).toBe(between);
    });

    it("gives the host its own undo and redo after disposal", () => {
        editor.insertText(was);
        expect(apply(5, 8, "were", "was")).toBe(true);
        adapter.dispose();
        editor.undo();
        expect(editor.plainText).toBe(between);
        editor.undo();
        expect(editor.plainText).toBe(was);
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
            editor.undo();
            expect(editor.plainText).toBe(text);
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
