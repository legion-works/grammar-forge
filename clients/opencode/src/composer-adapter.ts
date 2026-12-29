import { logDebug } from "./debug";
import type { PromptApi, PromptExtmarks, PromptInfo, PromptPart, PromptRef, SyntaxStyleApi } from "./opencode-types";

type Listener = () => void;
type Frame = () => Promise<void>;
type MarkOptions = Parameters<PromptExtmarks["create"]>[0];
type HostMark = MarkOptions & { id: number };
type Style = Parameters<SyntaxStyleApi["registerStyle"]>[1];

interface Editor {
    readonly plainText: string;
    readonly isDestroyed?: boolean;
    readonly editBuffer: {
        on(event: string, listener: Listener): void;
        off(event: string, listener: Listener): void;
        cellOffsetToStringIndex?(offset: number): number;
        stringIndexToCellOffset?(index: number): number;
        undo?(): unknown;
        redo?(): unknown;
        clear?(): void;
    };
    readonly extmarks: Omit<PromptExtmarks, "getAllForTypeId"> & {
        getTypeId(name: string): number | null;
        getAllForTypeId(typeId: number): HostMark[];
    };
    readonly syntaxStyle?: SyntaxStyleApi | null;
    cursorOffset: number;
    getTextRange(start: number, end: number): string;
    setSelection(start: number, end: number): void;
    clearSelection(): void;
    insertText(text: string): void;
    deleteSelection(): void;
    focus(): void;
}

interface RendererSelection {
    readonly isStart?: unknown;
    readonly behavior?: unknown;
    readonly touchedRenderables?: unknown;
}

interface Renderer {
    readonly currentFocusedEditor: unknown;
    on(event: "focused_editor", listener: (current: unknown, previous: unknown) => void): void;
    on(event: "focus" | "blur", listener: Listener): void;
    on(event: "selection", listener: (selection?: RendererSelection | null) => void): void;
    off(event: "focused_editor", listener: (current: unknown, previous: unknown) => void): void;
    off(event: "focus" | "blur", listener: Listener): void;
    off(event: "selection", listener: (selection?: RendererSelection | null) => void): void;
    setFrameCallback?(callback: Frame): void;
    removeFrameCallback?(callback: Frame): void;
}

interface Decoration {
    hostId?: number;
    options: MarkOptions;
}

const issueType = "grammarforge-issue";
const promptPartType = "prompt-part";
const betweenStepsType = "grammarforge-between-steps";
const graphemes = new Intl.Segmenter(undefined, { granularity: "grapheme" });

function composerCandidate(value: unknown): value is Editor {
    return typeof value === "object" && value !== null;
}

function missingEditorMember(editor: Editor): string | undefined {
    if (typeof editor.plainText !== "string") return "plainText";
    if (!Number.isSafeInteger(editor.cursorOffset) || editor.cursorOffset < 0) return "cursorOffset";
    let cursor: PropertyDescriptor | undefined;
    for (let owner: object | null = editor; owner && !cursor; owner = Object.getPrototypeOf(owner)) {
        cursor = Object.getOwnPropertyDescriptor(owner, "cursorOffset");
    }
    if (!cursor?.writable && typeof cursor?.set !== "function") return "writable cursorOffset";
    if (typeof editor.editBuffer?.on !== "function") return "editBuffer.on";
    if (typeof editor.extmarks?.registerType !== "function") return "extmarks.registerType";
    if (typeof editor.setSelection !== "function") return "setSelection";
    if (typeof editor.insertText !== "function") return "insertText";
    if (typeof editor.extmarks.getTypeId !== "function") return "extmarks.getTypeId";
    if (typeof editor.editBuffer.off !== "function") return "editBuffer.off";
    if (typeof editor.deleteSelection !== "function") return "deleteSelection";
    if (typeof editor.clearSelection !== "function") return "clearSelection";
    if (typeof editor.getTextRange !== "function") return "getTextRange";
    if (typeof editor.focus !== "function") return "focus";
    if (typeof editor.extmarks.create !== "function") return "extmarks.create";
    if (typeof editor.extmarks.delete !== "function") return "extmarks.delete";
    if (typeof editor.extmarks.getAllForTypeId !== "function") return "extmarks.getAllForTypeId";
    if (editor.editBuffer.cellOffsetToStringIndex !== undefined &&
        typeof editor.editBuffer.cellOffsetToStringIndex !== "function") return "editBuffer.cellOffsetToStringIndex";
    if (editor.editBuffer.stringIndexToCellOffset !== undefined &&
        typeof editor.editBuffer.stringIndexToCellOffset !== "function") return "editBuffer.stringIndexToCellOffset";
    if (editor.syntaxStyle != null && typeof editor.syntaxStyle.registerStyle !== "function") return "syntaxStyle.registerStyle";
    if (editor.isDestroyed !== undefined && typeof editor.isDestroyed !== "boolean") return "isDestroyed";
    return undefined;
}

/** Finds the one insertion or deletion that changes `text` to `replacement`. A substitution gives `undefined`. */
function singleEdit(text: string, replacement: string) {
    const before = Array.from(graphemes.segment(text), (part) => part.segment);
    const after = Array.from(graphemes.segment(replacement), (part) => part.segment);
    const shorter = Math.min(before.length, after.length);
    let prefix = 0;
    while (prefix < shorter && before[prefix] === after[prefix]) prefix++;
    let suffix = 0;
    while (suffix < shorter - prefix && before.at(-1 - suffix) === after.at(-1 - suffix)) suffix++;
    if (prefix + suffix !== shorter || before.length === after.length) return undefined;
    return {
        prefix: before.slice(0, prefix).join(""),
        removed: before.slice(prefix, before.length - suffix).join(""),
        inserted: after.slice(prefix, after.length - suffix).join(""),
    };
}

function readPrompt(editor: Editor, partTypeId: number): PromptInfo {
    const input = editor.plainText;
    const parts: PromptPart[] = [];
    for (const mark of editor.extmarks.getAllForTypeId(partTypeId)) {
        if (typeof mark.virtual !== "boolean" || !Number.isSafeInteger(mark.start) ||
            !Number.isSafeInteger(mark.end) || mark.start < 0 || mark.end < mark.start) {
            throw new Error("Invalid prompt-part mark");
        }
        if (!mark.virtual) continue;
        const value = editor.getTextRange(mark.start, mark.end);
        const prefix = editor.getTextRange(0, mark.start);
        if (typeof value !== "string" || typeof prefix !== "string") throw new Error("Invalid prompt-part text");
        const nativeStart = editor.editBuffer.cellOffsetToStringIndex?.(mark.start);
        const nativeEnd = editor.editBuffer.cellOffsetToStringIndex?.(mark.end);
        const start = nativeStart === prefix.length ? nativeStart : prefix.length;
        const end = nativeEnd === start + value.length ? nativeEnd : start + value.length;
        if (!value || !input.startsWith(prefix + value)) throw new Error("Invalid prompt-part range");
        parts.push({ type: "text", source: { text: { start, end, value } }, displayRange: mark });
    }
    return { input, parts };
}

/**
 * Makes one undo or redo move over both history steps of a replacement.
 *
 * The host keeps extmarks in its history, not only text. An invisible mark on the text between the two steps thus comes
 * back only when the host moves to that step. The same text from other edits does not have the mark.
 */
function pairReplacementSteps(editor: Editor, release: (operation: string, action: () => void) => void) {
    const buffer = editor.editBuffer;
    const { undo, redo, clear } = buffer;
    const steps = new Map<number, string>();
    const cursors = new Map<string, { text: string; cursor: number }>();
    if (typeof undo !== "function" || typeof redo !== "function" || typeof clear !== "function") {
        return { replace: () => false, saveCursor: () => undefined, dispose: () => undefined };
    }
    const typeId = editor.extmarks.registerType(betweenStepsType);
    const moveOverPair = (move: () => unknown) => (): unknown => {
        const result = move.call(buffer);
        release("complete history step", () => {
            if (steps.size === 0) return;
            const between = editor.plainText;
            const mark = editor.extmarks.getAllForTypeId(typeId).find(({ id }) => steps.get(id) === between);
            if (!mark) return;
            // If the second step fails, the next edits of the user keep the mark, so it is not proof any more.
            steps.delete(mark.id);
            move.call(buffer);
            if (editor.plainText !== between) steps.set(mark.id, between);
        });
        return result;
    };
    const undoPair = moveOverPair(undo);
    const patched = {
        undo(): unknown {
            const saved = cursors.get(editor.plainText);
            const result = undoPair();
            release("restore composer cursor", () => {
                if (saved?.text === editor.plainText) editor.cursorOffset = saved.cursor;
            });
            return result;
        },
        redo: moveOverPair(redo),
        // A clear removes the text but keeps the history, so the marks of the old prompt can come back.
        clear() {
            steps.clear();
            cursors.clear();
            clear.call(buffer);
        },
    };
    Object.assign(buffer, patched);
    return {
        /** Returns false, with the initial text, if the host must do the replacement. */
        replace(start: number, end: number, replacement: string, before: string, expected: string): boolean {
            const text = editor.plainText;
            const restore = (): void => {
                for (let step = 0; step < 2 && editor.plainText !== text; step++) undo.call(buffer);
                if (editor.plainText !== text) throw new Error("Cannot restore the composer text");
            };
            editor.setSelection(start, end);
            editor.deleteSelection();
            // If the deletion joins characters, the host moves the cursor after them.
            if (editor.cursorOffset !== start) {
                restore();
                return false;
            }
            const between = editor.plainText;
            let mark: number | undefined;
            release("mark history step", () => { mark = editor.extmarks.create({ start: 0, end: 0, typeId, virtual: false }); });
            try {
                // The host saves the mark with the text between the steps when this edit starts.
                editor.insertText(replacement);
            } catch (error) {
                restore();
                throw error;
            }
            // An insertion goes after zero-width text, but one replacement by the host goes before it.
            if (editor.plainText !== before + replacement + text.slice(before.length + expected.length)) {
                restore();
                return false;
            }
            release("remove history mark", () => {
                if (mark !== undefined && editor.extmarks.delete(mark)) steps.set(mark, between);
            });
            return true;
        },
        /** For an insertion, the host saves the position of the insertion, not the position of the user. */
        saveCursor(text: string, cursor: number): void {
            cursors.set(editor.plainText, { text, cursor });
        },
        dispose(): void {
            steps.clear();
            cursors.clear();
            if (buffer.undo === patched.undo) buffer.undo = undo;
            if (buffer.redo === patched.redo) buffer.redo = redo;
            if (buffer.clear === patched.clear) buffer.clear = clear;
        },
    };
}

export function createComposerAdapter(
    host: unknown, onFailure: (reason: string) => void, onAttach?: (editor: unknown) => void,
) {
    const renderer = host as Renderer;
    const changes = new Set<Listener>();
    const cursors = new Set<Listener>();
    const styleDefinitions = new Map<string, { id: number; style: Style }>();
    const hostStyleIds = new WeakMap<SyntaxStyleApi, Map<number, number>>();
    let nextStyleId = 0;
    let stopped = false;
    let frameRegistered = false;
    let focusRegistered = false;
    let attached: ReturnType<typeof attach> | undefined;
    let focusQueued = false;
    let terminalFocused = true;

    function report(operation: string): void {
        // Host errors can contain prompt text. Log only the operation name.
        console.error(`GrammarForge: ${operation}`);
        logDebug("OC2 adapter failure", { operation });
    }

    function release(operation: string, action: () => void): void {
        try { action(); } catch { report(operation); }
    }

    function detach(): void {
        const previous = attached;
        attached = undefined;
        previous?.dispose();
        if (previous && !stopped) for (const callback of cursors) callback();
    }

    function dispose(): void {
        if (stopped) return;
        stopped = true;
        if (focusRegistered) release("remove focus listener", () => {
            renderer.off("focused_editor", focusChanged);
            renderer.off("focus", terminalFocus);
            renderer.off("blur", terminalBlur);
        });
        if (frameRegistered) release("remove frame callback", () => renderer.removeFrameCallback?.(frame));
        detach();
        changes.clear();
        cursors.clear();
    }

    function fail(reason: string): void {
        if (stopped) return;
        report(reason);
        dispose();
        release("report adapter failure", () => onFailure(reason));
    }

    function guarded<T>(operation: string, fallback: T, action: () => T): T {
        try { return action(); } catch { fail(operation); return fallback; }
    }

    function attach(editor: Editor, partTypeId: number, typeId: number) {
        const marks = new Map<number, Decoration>();
        let nextMarkId = 0;
        let markedText = editor.plainText;
        let previousStyle = editor.syntaxStyle;
        let queued = false;
        let contentPending = false;
        let cursorPending = false;
        const alive = () => attached?.ref === ref && !editor.isDestroyed;
        const focused = () => alive() && renderer.currentFocusedEditor === editor;
        const ownMarks = () => editor.extmarks.getAllForTypeId(typeId);
        const history = pairReplacementSteps(editor, release);

        const paint = (decoration: Decoration): void => {
            const style = editor.syntaxStyle;
            if (!style) return;
            const id = decoration.options.styleId;
            let ids = hostStyleIds.get(style);
            if (!ids) hostStyleIds.set(style, ids = new Map());
            let styleId = id === undefined ? undefined : ids.get(id);
            if (id !== undefined && styleId === undefined) {
                const definition = [...styleDefinitions].find(([, entry]) => entry.id === id);
                if (!definition) return;
                styleId = style.registerStyle(definition[0], definition[1].style);
                ids.set(id, styleId);
            }
            decoration.hostId = editor.extmarks.create({ ...decoration.options, typeId, styleId, virtual: false });
        };

        const reconcile = (): void => {
            if (!alive() || marks.size === 0) return;
            const text = editor.plainText;
            const style = editor.syntaxStyle;
            const live = new Map(ownMarks().map((mark) => [mark.id, mark]));
            for (const [id, decoration] of marks) {
                const mark = decoration.hostId === undefined ? undefined : live.get(decoration.hostId);
                // Keep the offsets from the host. Use saved offsets only if the text is the same.
                if (mark) {
                    live.delete(mark.id);
                    decoration.options = { ...decoration.options, start: mark.start, end: mark.end };
                } else if (text !== markedText) {
                    marks.delete(id);
                    continue;
                }
                if (!mark || style !== previousStyle) {
                    if (mark) editor.extmarks.delete(mark.id);
                    decoration.hostId = undefined;
                    paint(decoration);
                }
            }
            for (const id of live.keys()) editor.extmarks.delete(id);
            markedText = text;
            previousStyle = style;
        };

        const observe = (content: boolean, cursor: boolean): void => {
            contentPending ||= content;
            cursorPending ||= cursor;
            if (queued) return;
            queued = true;
            // One replacement can cause two events before the host completes the edit.
            queueMicrotask(() => guarded("read composer changes", undefined, () => {
                queued = false;
                const content = contentPending;
                const cursor = cursorPending;
                contentPending = cursorPending = false;
                if (!focused()) return;
                reconcile();
                if (content) for (const callback of changes) callback();
                if (cursor) for (const callback of cursors) callback();
            }));
        };
        const content = () => {
            // An edit proves the focus. Without this, a lost focus report stops the health checks for good.
            terminalFocused = true;
            observe(true, false);
        };
        const cursor = () => observe(false, true);
        const cursorFromClick = (selection?: RendererSelection | null): void => {
            if (selection?.isStart === true && selection.behavior === "cell" &&
                Array.isArray(selection.touchedRenderables) && selection.touchedRenderables.includes(editor)) cursor();
        };

        // The host records the deletion and the insertion of one replacement as two undo steps.
        // An edit that only adds text or only deletes text is one step.
        const editInOneStep = (start: number, end: number, replacement: string, expected: string, before: string): boolean => {
            const edit = singleEdit(expected, replacement);
            const cellOffset = (index: number) => editor.editBuffer.stringIndexToCellOffset?.(index);
            const from = edit && cellOffset(before.length + edit.prefix.length);
            const to = edit && cellOffset(before.length + edit.prefix.length + edit.removed.length);
            // The host rounds an index in one of its own graphemes down. Do not edit at a rounded offset.
            if (!edit || from === undefined || to === undefined || from < start || to < from || to > end ||
                editor.getTextRange(start, from) !== edit.prefix ||
                editor.getTextRange(from, to) !== edit.removed) return false;
            if (edit.removed) {
                editor.setSelection(from, to);
                editor.deleteSelection();
            } else {
                editor.cursorOffset = from;
                // The host can move the cursor away from a mark.
                if (editor.cursorOffset !== from) return false;
                editor.insertText(edit.inserted);
            }
            // Put the cursor after the full replacement, as a full replacement does. Start from the position that the
            // host gave: the new text can join with the next character. A failure here must not report a finished edit as failed.
            if (end > to) release("move composer cursor", () => { editor.cursorOffset += end - to; });
            return true;
        };

        const cellOffsetAt = (index: number, insertion: boolean): number | undefined => {
            const offset = editor.editBuffer.stringIndexToCellOffset!(index);
            const mapped = editor.editBuffer.cellOffsetToStringIndex?.(offset) ?? editor.getTextRange(0, offset).length;
            // The host rounds an index in a grapheme down. A larger index is correct for the edge of a range: zero-width
            // text can follow. An insertion there goes after the zero-width text.
            return mapped < index || (insertion && mapped !== index) ? undefined : offset;
        };

        const ref: PromptRef = {
            get text() { return guarded("read composer text", "", () => alive() ? editor.plainText : ""); },
            get current() {
                return guarded<PromptInfo>("read composer parts", { input: "", parts: [] }, () =>
                    alive() ? readPrompt(editor, partTypeId) : { input: "", parts: [] });
            },
            get cursorOffset() { return guarded("read composer cursor", 0, () => alive() ? editor.cursorOffset : 0); },
            displaySpanFromCodeUnits: editor.editBuffer.stringIndexToCellOffset && ((span) =>
                guarded("convert composer offsets", undefined, () => {
                    if (!alive()) return undefined;
                    const start = cellOffsetAt(span.start, span.start === span.end);
                    const end = cellOffsetAt(span.end, span.start === span.end);
                    return start === undefined || end === undefined ? undefined : { start, end };
                })),
            getTextRange: (start, end) => guarded("read composer range", "", () =>
                alive() ? editor.getTextRange(start, end) : ""),
            replaceRange: (start, end, replacement, expected, keepCursor) => guarded("edit composer range", false, () => {
                if (!focused() || expected === undefined || !Number.isSafeInteger(start) ||
                    !Number.isSafeInteger(end) || start < 0 || end < start ||
                    editor.getTextRange(start, end) !== expected) return false;
                const before = editor.getTextRange(0, start);
                if (!editor.plainText.startsWith(before + expected)) return false;
                if (start === end && editor.editBuffer.cellOffsetToStringIndex &&
                    editor.editBuffer.cellOffsetToStringIndex(start) !== before.length) return false;
                const beforeMarks = editor.extmarks.getAllForTypeId(partTypeId);
                if (beforeMarks.some((mark) => mark.start < end && mark.end > start)) return false;
                const text = editor.plainText;
                const cursor = editor.cursorOffset;
                // Moving the cursor does not clear an active host selection.
                editor.clearSelection();
                logDebug("OC2 cleared host selection", { start, end });
                if (start === end || !replacement || (!editInOneStep(start, end, replacement, expected, before) &&
                    !history.replace(start, end, replacement, before, expected))) {
                    if (start === end) editor.cursorOffset = start;
                    else editor.setSelection(start, end);
                    if (replacement) editor.insertText(replacement);
                    else if (start !== end) editor.deleteSelection();
                }
                if (keepCursor) release("keep composer cursor", () => {
                    // The cursor is now at the end of the replacement.
                    if (cursor >= end) editor.cursorOffset += cursor - end;
                    else if (cursor <= start) editor.cursorOffset = cursor;
                    history.saveCursor(text, cursor);
                });
                release("log composer edit", () => logDebug("OC2 range edit", {
                    before: beforeMarks.map(({ id, start, end, styleId }) => ({ id, start, end, styleId })),
                    after: editor.extmarks.getAllForTypeId(partTypeId)
                        .map(({ id, start, end, styleId }) => ({ id, start, end, styleId })),
                }));
                return true;
            }),
            setCursorOffset: (offset) => guarded("move composer cursor", undefined, () => {
                if (focused()) editor.cursorOffset = offset;
            }),
            focus: () => guarded("focus composer", undefined, () => { if (alive()) editor.focus(); }),
            extmarks: {
                registerType: () => guarded("read issue mark type", -1, () => alive() ? typeId : -1),
                create: (options) => guarded("create issue mark", -1, () => {
                    if (!alive() || options.typeId !== typeId) return -1;
                    markedText = editor.plainText;
                    const id = ++nextMarkId;
                    const decoration = { options };
                    marks.set(id, decoration);
                    paint(decoration);
                    return id;
                }),
                getAllForTypeId: (id) => guarded("read issue marks", [], () =>
                    id === typeId && alive()
                        ? [...marks].map(([id, { options: { start, end } }]) => ({ id, start, end }))
                        : []),
                delete: (id) => guarded("delete issue mark", false, () => {
                    const decoration = marks.get(id);
                    if (!decoration) return false;
                    marks.delete(id);
                    if (alive() && ownMarks().some((mark) => mark.id === decoration.hostId)) {
                        editor.extmarks.delete(decoration.hostId!);
                    }
                    return true;
                }),
            },
        };
        return {
            editor, ref, focused, reconcile, observe,
            listen() {
                editor.editBuffer.on("content-changed", content);
                editor.editBuffer.on("cursor-changed", cursor);
                renderer.on("selection", cursorFromClick);
            },
            dispose() {
                release("restore history functions", history.dispose);
                release("remove content listener", () => editor.editBuffer.off("content-changed", content));
                release("remove cursor listener", () => editor.editBuffer.off("cursor-changed", cursor));
                release("remove selection listener", () => renderer.off("selection", cursorFromClick));
                release("remove issue marks", () => {
                    if (!editor.isDestroyed) for (const mark of ownMarks()) editor.extmarks.delete(mark.id);
                });
                marks.clear();
            },
        };
    }

    function activate(): void {
        if (stopped) return;
        if (attached?.editor.isDestroyed) detach();
        const candidate = renderer.currentFocusedEditor;
        if (!composerCandidate(candidate) || candidate.isDestroyed === true) return;
        const clipboard = Object.getOwnPropertyDescriptor(candidate, "getClipboardText");
        if (!clipboard) {
            if (typeof candidate.extmarks?.getTypeId === "function" && candidate.extmarks.getTypeId(promptPartType) != null) {
                fail("missing getClipboardText");
            }
            return;
        }
        if (typeof clipboard.value !== "function") return fail("missing getClipboardText");
        const missing = missingEditorMember(candidate);
        if (missing) return fail(`missing ${missing}`);
        const partTypeId = candidate.extmarks.getTypeId(promptPartType);
        if (partTypeId == null) return;
        // Probe the return shapes too: an untested host can keep a method name
        // and change what it returns.
        if (!Number.isSafeInteger(partTypeId) || partTypeId < 0) return fail("extmarks.getTypeId returned an invalid ID");
        if (candidate !== attached?.editor) {
            if (candidate.getTextRange(0, 0) !== "") return fail("getTextRange returned an invalid range");
            if (!Array.isArray(candidate.extmarks.getAllForTypeId(partTypeId))) return fail("extmarks.getAllForTypeId returned an invalid list");
            readPrompt(candidate, partTypeId);
            const issueTypeId = candidate.extmarks.getTypeId(issueType) ?? candidate.extmarks.registerType(issueType);
            if (!Number.isSafeInteger(issueTypeId) || issueTypeId < 0) {
                return fail("extmarks.registerType returned an invalid ID");
            }
            detach();
            attached = attach(candidate, partTypeId, issueTypeId);
            attached.listen();
            onAttach?.(candidate);
            logDebug("OC2 composer attached");
        }
        attached?.observe(true, true);
    }

    function focusChanged(): void {
        guarded("notify composer focus loss", undefined, () => {
            if (attached && !attached.focused()) for (const callback of cursors) callback();
        });
        if (focusQueued) return;
        focusQueued = true;
        queueMicrotask(() => guarded("follow composer focus", undefined, () => {
            focusQueued = false;
            activate();
        }));
    }

    const terminalFocus = (): void => {
        terminalFocused = true;
        focusChanged();
    };
    const terminalBlur = (): void => { terminalFocused = false; };

    async function frame(): Promise<void> {
        guarded("reconcile issue marks", undefined, () => {
            if (attached?.editor.isDestroyed) detach();
            else attached?.reconcile();
        });
    }

    const subscribe = (listeners: Set<Listener>, callback: Listener) => {
        if (!stopped) listeners.add(callback);
        return () => { listeners.delete(callback); };
    };
    const prompt: PromptApi = {
        ref: () => guarded("find focused composer", undefined as PromptRef | undefined, () =>
            attached?.focused() ? attached.ref : undefined),
        onChange: (callback) => subscribe(changes, callback),
        onCursorChange: (callback) => subscribe(cursors, callback),
        hasTerminalFocus: () => terminalFocused,
    };
    // Keep stable style IDs for the orchestrator when OpenCode replaces its syntaxStyle.
    const syntax: SyntaxStyleApi = {
        registerStyle(name, style) {
            const id = styleDefinitions.get(name)?.id ?? ++nextStyleId;
            styleDefinitions.set(name, { id, style });
            return id;
        },
        getStyleId: (name) => styleDefinitions.get(name)?.id ?? null,
    };

    guarded("set up composer adapter", undefined, () => {
        if (!renderer || !("currentFocusedEditor" in renderer)) return fail("missing currentFocusedEditor");
        if (typeof renderer.on !== "function" || typeof renderer.off !== "function") {
            return fail("missing renderer focus events");
        }
        focusRegistered = true;
        renderer.on("focused_editor", focusChanged);
        renderer.on("focus", terminalFocus);
        renderer.on("blur", terminalBlur);
        // A theme switch or mark-only clear can occur without a buffer event.
        if (renderer.setFrameCallback && renderer.removeFrameCallback) {
            frameRegistered = true;
            renderer.setFrameCallback(frame);
        }
        activate();
    });
    return { prompt, syntax: () => syntax, dispose };
}
