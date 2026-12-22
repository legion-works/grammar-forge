import { describe, vi } from "vitest";
import { createComposerAdapter } from "./composer-adapter";

// The undo history and the cell offsets are in the native OpenTUI library, so a fake editor cannot prove them.
// OpenTUI loads that library through node:ffi, which Node 22 and Node 24 do not have.
const hasNativeEditor = process.getBuiltinModule("node:ffi") !== undefined;

// A skip in CI hides that these tests do not run.
if (!hasNativeEditor && process.env.CI) {
    throw new Error("The native editor tests need node:ffi. Use Node 26 with --experimental-ffi.");
}

export const describeNative = describe.skipIf(!hasNativeEditor);

export async function mountNativeComposer() {
    const [core, testing] = await Promise.all([import("@opentui/core"), import("@opentui/core/testing")]);
    const setup = await testing.createTestRenderer({ width: 80, height: 10 });
    const syntaxStyle = core.SyntaxStyle.create(setup.renderer.nativeScene);
    const editor = Object.assign(new core.TextareaRenderable(setup.renderer, { width: 80, height: 5, syntaxStyle }), {
        getClipboardText: () => "",
    });
    const partType = editor.extmarks.registerType("prompt-part");
    setup.renderer.root.add(editor);
    editor.focus();
    const failure = vi.fn();
    const adapter = createComposerAdapter(setup.renderer, failure);
    return { core, setup, editor, partType, failure, adapter };
}

export type NativeComposer = Awaited<ReturnType<typeof mountNativeComposer>>;
