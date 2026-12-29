import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as setupModule from "./oc2-setup";
import { fakeEditor, FakeRenderer } from "./composer-adapter.test-helper";
import { createDetailsPanelController } from "./details-panel-view";
import * as statusModule from "./oc2-status";
import * as cardModule from "./oc2-card";

vi.mock("@opentui/solid", async () => {
    const { createRenderEffect } = await import("solid-js/dist/solid.js") as typeof import("solid-js");
    return {
        createElement: (tag: string) => ({ tag, text: "", props: new Map() }),
        effect: createRenderEffect,
        setProp: (node: { props: Map<string, unknown> }, key: string, value: unknown) => node.props.set(key, value),
        insert: (node: { text: string }, read: () => string) => createRenderEffect(() => { node.text = read(); }),
    };
});
vi.mock("@opentui/solid/jsx-dev-runtime", () => ({ jsxDEV: (tag: string, props: object) => ({ tag, ...props }) }));
vi.mock("@opentui/solid/jsx-runtime", () => {
    const jsx = (tag: string, props: object) => ({ tag, ...props });
    return { jsx, jsxs: jsx };
});
vi.mock("solid-js", () => import("solid-js/dist/solid.js"));

function host(version = "2.3.2", options: unknown = {}, renderer = new FakeRenderer()) {
    const show = vi.fn();
    const slot = vi.fn<(claim: Parameters<setupModule.Oc2Context["ui"]["slot"]>[0]) => () => void>(() => vi.fn());
    const layer = vi.fn<setupModule.Oc2Context["keymap"]["layer"]>();
    return { app: { version }, options, renderer, ui: { toast: { show }, slot }, keymap: { layer } };
}

const originalBunVersion = Object.getOwnPropertyDescriptor(process.versions, "bun");
beforeEach(() => {
    Object.defineProperty(process.versions, "bun", { value: "1.4.4", configurable: true });
});

afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllEnvs();
    if (originalBunVersion) Object.defineProperty(process.versions, "bun", originalBunVersion);
    else Reflect.deleteProperty(process.versions, "bun");
});

describe("OpenCode 2 setup", () => {
    it("refuses Bun releases without the direct fetch option", () => {
        Object.defineProperty(process.versions, "bun", { value: "1.3.14", configurable: true });
        const context = host();
        expect(setupModule.setupOc2(context)).toBeUndefined();
        expect(context.ui.toast.show).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({
            message: expect.stringContaining("require Bun 1.4.3"),
        }));
        expect(context.ui.slot).not.toHaveBeenCalled();
    });
    it.each([
        ["hTtP_pRoXy", "unrelated.test", undefined, false],
        ["HTTPS_PROXY", "127.0.0.1", "unrelated.test", false],
        ["ALL_PROXY", "127.0.0.10", undefined, false],
        ["HTTP_PROXY", "other.test, 127.0.0.1:8000", undefined, true],
        ["HTTP_PROXY", "other.test", "127.0.0.1", true],
        ["HTTP_PROXY", "*", undefined, true],
    ])("guards requests under %s with bypass entries %s and %s", (proxy, upper, lower, allowed) => {
        vi.stubEnv(proxy, "http://proxy.test");
        vi.stubEnv("NO_PROXY", upper);
        vi.stubEnv("no_proxy", lower);
        const context = host();
        const cleanup = setupModule.setupOc2(context);
        try {
            if (allowed) expect(cleanup).toBeTypeOf("function");
            else {
                expect(cleanup).toBeUndefined();
                expect(context.ui.toast.show).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({
                    message: expect.stringContaining("127.0.0.1 to NO_PROXY"),
                }));
                expect(context.ui.slot).not.toHaveBeenCalled();
            }
        } finally {
            cleanup?.();
        }
    });

    it("stops before fetch if an ambient proxy appears after setup", async () => {
        vi.stubEnv("HTTP_PROXY", undefined);
        vi.stubEnv("NO_PROXY", undefined);
        vi.stubEnv("no_proxy", undefined);
        const context = host("2.4.2", { realtimeDelayMs: 5 }, new FakeRenderer(fakeEditor()));
        const fetch = vi.spyOn(globalThis, "fetch");
        vi.useFakeTimers();
        const stop = setupModule.setupOc2(context);
        try {
            expect(stop).toBeTypeOf("function");
            vi.stubEnv("HTTP_PROXY", "http://proxy.test");
            await vi.advanceTimersByTimeAsync(5);
            expect(fetch).not.toHaveBeenCalled();
            expect(context.ui.toast.show).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({
                message: expect.stringContaining("127.0.0.1 to NO_PROXY"),
            }));
        } finally {
            stop?.();
            vi.useRealTimers();
        }
    });

    it.each(["2.3.2", "2.4.2", "2.4.3", "2.4.4", "2.4.5", "2.4.6", "2.5.0", "2.5.1", "2.6.0", "2.6.1", "2.6.3", "2.6.4", "2.6.5", "2.6.6", "2.6.7", "2.7.0"])("allows %s and claims full-width card slots instead of the prompt footer row", (version) => {
        const context = host(version);
        expect(setupModule).toHaveProperty("setupOc2");
        const cleanup = setupModule.setupOc2(context);
        expect(context.ui.toast.show).not.toHaveBeenCalled();
        expect(context.ui.slot.mock.calls.map(([claim]) => claim.append)).toEqual([
            "prompt.footer.status", "session.composer.top", "home.footer",
        ]);
        cleanup?.();
    });

    it("shows the status only in the chat with the input line in use", async () => {
        const { createRoot } = await import("solid-js");
        const mainEditor = Object.assign(fakeEditor(), { parent: { id: "prompt", parent: { id: "session-pane" } } });
        const sideEditor = Object.assign(fakeEditor("She go"), { parent: { id: "prompt", parent: { id: "right-pane" } } });
        const renderer = new FakeRenderer(mainEditor);
        const context = host("2.7.0", { realtimeDelayMs: 5 }, renderer);
        const current = vi.fn(() => ({ type: "session", sessionID: "main" }));
        Object.assign(context.ui, { router: { current } });
        vi.spyOn(globalThis, "fetch").mockRejectedValue(new Error("offline"));
        vi.useFakeTimers();
        const stop = setupModule.setupOc2(context);
        try {
            const claim = context.ui.slot.mock.calls.map(([call]) => call).find((call) => call.append === "prompt.footer.status");
            if (claim?.append !== "prompt.footer.status") throw new Error("no status slot");
            await vi.advanceTimersByTimeAsync(50);
            await createRoot(async (dispose) => {
                const status = (sessionID: string) =>
                    claim.render({ sessionID, mode: "normal", showDetails: true }) as unknown as { text: string };
                const main = status("main");
                expect(main.text).toBe("GrammarForge: bridge unavailable");
                await createRoot(async (closeSideChat) => {
                    const side = status("side");
                    expect([main.text, side.text]).toEqual(["GrammarForge: bridge unavailable", ""]);
                    renderer.focus(sideEditor);
                    await vi.advanceTimersByTimeAsync(50);
                    expect(main.text).toBe("");
                    expect(side.text).toContain("GrammarForge");
                    renderer.focus(mainEditor);
                    await vi.advanceTimersByTimeAsync(50);
                    expect(side.text).toBe("");
                    expect(main.text).toContain("GrammarForge");
                    renderer.focus(sideEditor);
                    await vi.advanceTimersByTimeAsync(50);
                    closeSideChat();
                });
                expect(main.text).toContain("GrammarForge");
                dispose();
            });
        } finally {
            stop?.();
            vi.useRealTimers();
        }
    });

    it("shows the card only in the chat with the input line in use", async () => {
        const { createRoot } = await import("solid-js");
        vi.stubEnv("no_proxy", "*");
        const mainEditor = Object.assign(fakeEditor(), { cursorOffset: 4, parent: { id: "session-pane" } });
        const sideEditor = Object.assign(fakeEditor(), { cursorOffset: 4, parent: { id: "right-pane" } });
        const renderer = new FakeRenderer(mainEditor);
        const context = host("2.7.0", { realtimeDelayMs: 5 }, renderer);
        Object.assign(context.ui, { router: { current: () => ({ type: "session", sessionID: "main" }) } });
        const blockedFetch = globalThis.fetch;
        const originalBun = Reflect.get(globalThis, "Bun");
        vi.stubGlobal("Bun", { stringWidth: (value: string) => value.length });
        vi.stubGlobal("fetch", vi.fn(async () => Response.json({ original: "He go", score: 80, suggestions: [
            { span: { start: 3, end: 5 }, replacement: "goes", model: "harper", category: "grammar" },
        ] })));
        vi.useFakeTimers();
        const stop = setupModule.setupOc2(context);
        try {
            const claim = context.ui.slot.mock.calls.map(([call]) => call).find((call) => call.append === "session.composer.top");
            if (claim?.append !== "session.composer.top") throw new Error("no card slot");
            await createRoot(async (dispose) => {
                const [main, side] = ["main", "side"].map((sessionID) => claim.render({ sessionID }) as unknown as () => unknown);
                const pin = async (editor: typeof mainEditor) => {
                    await vi.advanceTimersByTimeAsync(50);
                    editor.editBuffer.emit("cursor-changed");
                    await vi.advanceTimersByTimeAsync(0);
                };
                await pin(mainEditor);
                expect(main?.()).toMatchObject({ width: "100%", height: 3 });
                expect(side?.()).toBeNull();
                renderer.focus(sideEditor);
                await pin(sideEditor);
                expect(main?.()).toBeNull();
                expect(side?.()).toMatchObject({ width: "100%", height: 3 });
                dispose();
            });
        } finally {
            stop?.();
            vi.useRealTimers();
            vi.stubGlobal("fetch", blockedFetch);
            if (originalBun === undefined) Reflect.deleteProperty(globalThis, "Bun");
            else vi.stubGlobal("Bun", originalBun);
        }
    });

    it("warns once and continues on an untested version", () => {
        const context = host("999.0.0");
        const cleanup = setupModule.setupOc2(context);
        expect(cleanup).toBeTypeOf("function");
        expect(context.ui.toast.show).toHaveBeenCalledExactlyOnceWith(
            expect.objectContaining({ message: "GrammarForge: untested OpenCode 999.0.0", variant: "warning" }),
        );
        expect(context.ui.slot).toHaveBeenCalledTimes(3);
        cleanup?.();
    });

    it("checks overrides on an untested version against the newest known host keymap", () => {
        const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
        try {
            expect(setupModule.resolveOc2Options({ cyclePrevHotkey: "super+f" }, "2.4.2").cyclePrevHotkey).toBe("super+f");
            expect(setupModule.resolveOc2Options({ cyclePrevHotkey: "super+f" }, "999.0.0").cyclePrevHotkey).toBe("alt+p");
            expect(warn).toHaveBeenCalledTimes(1);
        } finally {
            warn.mockRestore();
        }
    });

    it.each([
        ["registerType", undefined],
        ["getTypeId", "1"],
    ] as const)("stops with one toast if extmarks.%s returns the wrong shape", (name, value) => {
        vi.spyOn(console, "error").mockImplementation(() => undefined);
        const candidate = fakeEditor("");
        Reflect.set(candidate.extmarks, name, () => value);
        const renderer = new FakeRenderer(candidate);
        const context = host("2.5.0", {}, renderer);
        expect(setupModule.setupOc2(context)).toBeUndefined();
        expect(context.ui.toast.show).toHaveBeenLastCalledWith(expect.objectContaining({ message: expect.stringContaining(`extmarks.${name} returned`) }));
        expect(context.ui.slot).not.toHaveBeenCalled();
        expect(renderer.eventNames()).toEqual([]);
    });

    it.each(["currentFocusedEditor", "editBuffer.on", "extmarks.registerType", "setSelection", "insertText"])(
        "shows one toast and stops if %s is missing", (name) => {
            vi.spyOn(console, "error").mockImplementation(() => undefined);
            const candidate = fakeEditor("");
            const renderer = new FakeRenderer(candidate);
            if (name === "currentFocusedEditor") Reflect.deleteProperty(renderer, name);
            else if (name === "editBuffer.on") Reflect.set(candidate.editBuffer, "on", undefined);
            else if (name === "extmarks.registerType") Reflect.deleteProperty(candidate.extmarks, "registerType");
            else Reflect.deleteProperty(candidate, name);
            const context = host("2.3.2", {}, renderer);
            expect(setupModule.setupOc2(context)).toBeUndefined();
            expect(context.ui.toast.show).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ message: expect.stringContaining(name) }));
            expect(context.ui.slot).not.toHaveBeenCalled();
            expect(context.keymap.layer).not.toHaveBeenCalled();
            expect(renderer.eventNames()).toEqual([]);
        },
    );

    it("unregisters the slot and listeners, permanently disables keys, and never registers rephrase or completion", () => {
        const renderer = new FakeRenderer();
        const context = host("2.3.2", { rephraseHotkey: "ctrl+r", completionEnabled: true }, renderer);
        const cleanup = setupModule.setupOc2(context);
        const layers = context.keymap.layer.mock.calls.map(([read]) => read());
        const commands = layers.flatMap(({ commands }) => commands);
        expect(commands.map(({ bind }) => bind).sort()).toEqual([
            "alt+.", "alt+.", "alt+;", "alt+j", "alt+k", "alt+n", "alt+p", "alt+shift+d", "alt+x",
        ]);
        expect(commands.every((command) => !("id" in command))).toBe(true);
        expect(renderer.listenerCount("focused_editor")).toBe(1);
        cleanup?.();
        cleanup?.();
        expect(renderer.eventNames()).toEqual([]);
        expect(context.ui.slot.mock.results[0]?.value).toHaveBeenCalledTimes(1);
        for (const layer of layers) expect(typeof layer.enabled === "function" && layer.enabled()).toBe(false);
    });

    it("validates fields and refuses non-loopback URLs including LAN addresses unless opted in", () => {
        expect(setupModule.resolveOc2Options({
            bridgeUrl: "http://", realtimeDelayMs: -1, allowRemoteBridge: 1, applyAllHotkey: " ",
            cycleNextHotkey: " Alt+N ", cyclePrevHotkey: ["a"], nextIssueHotkey: 5, prevIssueHotkey: "ALT+P",
            completionEnabled: true,
        })).toMatchObject({
            bridgeUrl: "http://127.0.0.1:8000", realtimeDelayMs: 500, allowRemoteBridge: false,
            applyAllHotkey: "alt+;", cycleNextHotkey: "alt+n", cyclePrevHotkey: "alt+p",
            nextIssueHotkey: "alt+j", prevIssueHotkey: "alt+p", completionEnabled: false,
        });
        const refused = host("2.3.2", { bridgeUrl: "http://192.168.1.5:8000" });
        expect(setupModule.setupOc2(refused)).toBeUndefined();
        expect(refused.ui.toast.show).toHaveBeenCalledTimes(1);
        expect(refused.ui.slot).not.toHaveBeenCalled();
        const remote = host("2.3.2", { bridgeUrl: "https://bridge.example", allowRemoteBridge: true });
        setupModule.setupOc2(remote)?.();
        expect(remote.ui.toast.show).not.toHaveBeenCalled();
        expect(remote.ui.slot).toHaveBeenCalledTimes(3);
    });

    it("renders a status update and a pinned replacement through a mounted slot", async () => {
        expect(statusModule).toHaveProperty("renderStatusSlot");
        const { createRoot, createSignal } = await import("solid-js");
        const controller = createDetailsPanelController();
        const { node, setBridge, dispose } = createRoot((dispose) => {
            const [bridge, setBridge] = createSignal<"checking" | "ready">("checking");
            const node = statusModule.renderStatusSlot(controller, bridge, () => undefined, "ctrl+k") as unknown as { text: string };
            return { node, setBridge, dispose };
        });
        try {
            expect(node.text).toBe("GrammarForge: checking…");
            controller.setStatusText("1 issue");
            setBridge("ready");
            expect(node.text).toBe("1 issue · bridge ready");
            controller.setView({
                kind: "suggestion", item: { category: "grammar", original: "go", replacement: "goes" },
                index: 0, total: 1, displayStart: 3, cycleNextKey: "ctrl+n", cyclePrevKey: "ctrl+p",
            });
            expect(node.text).toContain("goes · ctrl+k apply");
        } finally {
            dispose();
        }
    });

    it("consumes the apply key and explains how to choose an advisory candidate", async () => {
        vi.stubEnv("no_proxy", "*");
        const editor = fakeEditor("teh");
        const renderer = new FakeRenderer(editor);
        const context = host("2.4.2", { realtimeDelayMs: 5, advisorySuggestions: true }, renderer);
        const blockedFetch = globalThis.fetch;
        const originalBun = Reflect.get(globalThis, "Bun");
        vi.stubGlobal("Bun", { stringWidth: (value: string) => value.length });
        vi.stubGlobal("fetch", vi.fn<typeof fetch>().mockImplementation(async () => Response.json({
            original: "teh", score: 90, suggestions: [{
                span: { start: 0, end: 3 }, replacement: "the", replacements: ["the", "ten"],
                model: "harper", category: "spelling", applyable: false,
            }],
        })));
        vi.useFakeTimers();
        const stop = setupModule.setupOc2(context);
        try {
            await vi.advanceTimersByTimeAsync(5);
            expect(context.ui.toast.show).not.toHaveBeenCalled();
            expect(globalThis.fetch).toHaveBeenCalled();
            editor.cursorOffset = 1;
            editor.editBuffer.emit("cursor-changed");
            await vi.advanceTimersByTimeAsync(0);
            const layers = context.keymap.layer.mock.calls.map(([read]) => read());
            const apply = layers.filter((layer) => layer.enabled?.())
                .flatMap((layer) => layer.commands).find(({ bind }) => bind === "alt+.");
            expect(apply).toBeDefined();
            expect(apply?.run()).toBeUndefined();
            expect(editor.plainText).toBe("teh");
            expect(context.ui.toast.show).toHaveBeenCalledWith({
                message: "Pick a candidate first: Alt+N / Alt+P", variant: "info",
            });
        } finally {
            stop?.();
            vi.useRealTimers();
            vi.stubGlobal("fetch", blockedFetch);
            if (originalBun === undefined) Reflect.deleteProperty(globalThis, "Bun");
            else vi.stubGlobal("Bun", originalBun);
        }
    });

    it.each([
        ["home.footer", "lost"], ["session.composer.top", "palette"], ["home.footer", "destroyed"],
    ] as const)("renders a full-width card at %s and clears it when focus is %s", async (slot, loss) => {
        const { createRoot } = await import("solid-js");
        const text = "He go. We has it.";
        const candidate = fakeEditor(text);
        const { editBuffer } = candidate;
        const renderer = new FakeRenderer(candidate);
        const context = Object.assign(host("2.4.2", {
            realtimeDelayMs: 5, cycleNextHotkey: "alt+q", applyPinnedHotkey: "alt+i",
        }, renderer), {
            theme: { text: { base: "white", muted: "gray", feedback: {
                error: { base: "red" }, success: { base: "green" },
            } }, border: { base: "blue" } },
        });
        const blockedFetch = globalThis.fetch;
        const originalBun = Reflect.get(globalThis, "Bun");
        vi.stubGlobal("Bun", { stringWidth: (value: string) => value.length });
        vi.stubGlobal("fetch", vi.fn(async () => Response.json({ original: text, score: 80, suggestions: [
            { span: { start: 3, end: 5 }, replacement: "goes", model: "harper", message: "Match the subject." },
            { span: { start: 10, end: 13 }, replacement: "have", model: "harper" },
        ] })));
        vi.useFakeTimers();
        const stop = setupModule.setupOc2(context);
        try {
            const claim = context.ui.slot.mock.calls.find(([{ append }]) => append === slot)?.[0];
            const other = context.ui.slot.mock.calls.find(([{ append }]) => append === (
                slot === "home.footer" ? "session.composer.top" : "home.footer"
            ))?.[0];
            expect(claim).toBeDefined();
            expect(other).toBeDefined();
            const render = (target: typeof claim): (() => unknown) => {
                const result = target?.append === "home.footer" ? target.render({})
                    : target?.append === "session.composer.top" ? target.render({ sessionID: "example-session" }) : null;
                return typeof result === "function" ? result as () => unknown : () => result;
            };
            const checkRemount = () => createRoot((close) => {
                try { expect(render(other)()).toBeNull(); }
                finally { close(); }
            });
            const { read, dispose } = createRoot((dispose) => ({
                read: render(claim), dispose,
            }));
            try {
                expect(read()).toBeNull();
                await vi.advanceTimersByTimeAsync(5);
                expect(globalThis.fetch).toHaveBeenCalledWith(expect.stringContaining("/correct"), expect.objectContaining({
                    proxy: false, redirect: "error",
                }));
                candidate.cursorOffset = 4;
                editBuffer.emit("cursor-changed");
                await vi.advanceTimersByTimeAsync(0);
                expect(context.ui.toast.show).not.toHaveBeenCalled();
                expect(read()).toMatchObject({ tag: "box", width: "100%", height: 4, flexShrink: 0,
                    border: ["top", "left", "right"], borderColor: "blue", children: [
                    { tag: "text", wrapMode: "none", truncate: true, children: [
                        { tag: "span", style: { fg: "red" }, children: "go." },
                        " → ",
                        { tag: "span", style: { fg: "green" }, children: "goes." },
                    ] },
                    { tag: "text", fg: "gray", wrapMode: "none", truncate: true, children: "Match the subject." },
                    { tag: "text", fg: "gray", wrapMode: "none", truncate: true,
                        children: "alt+i apply · alt+x ignore · alt+q/alt+p alternatives (2)" },
                ] });
                candidate.cursorOffset = 11;
                editBuffer.emit("cursor-changed");
                await vi.advanceTimersByTimeAsync(0);
                expect(read()).toMatchObject({ width: "100%", height: 3, children: [
                    { children: [{ children: "has" }, " → ", { children: "have" }] }, null,
                    { children: "alt+i apply · alt+x ignore · alt+q/alt+p alternatives (2)" },
                ] });
                candidate.cursorOffset = 0;
                editBuffer.emit("cursor-changed");
                await vi.advanceTimersByTimeAsync(0);
                expect(read()).toBeNull();
                checkRemount();

                candidate.cursorOffset = 11;
                editBuffer.emit("cursor-changed");
                await vi.advanceTimersByTimeAsync(0);
                expect(read()).not.toBeNull();
                if (loss === "destroyed") {
                    candidate.isDestroyed = true;
                    await renderer.frame();
                } else {
                    renderer.focus(loss === "palette" ? fakeEditor("search", false) : null);
                }
                checkRemount();
                expect(read()).toBeNull();
                expect(context.keymap.layer.mock.calls.map(([readLayer]) => readLayer())
                    .flatMap((layer) => layer.enabled?.() ? layer.commands : [])).toEqual([]);
            } finally {
                dispose();
            }
        } finally {
            stop?.();
            vi.useRealTimers();
            vi.stubGlobal("fetch", blockedFetch);
            if (originalBun === undefined) Reflect.deleteProperty(globalThis, "Bun");
            else vi.stubGlobal("Bun", originalBun);
        }
    });

    it("labels a deletion and omits cycle keys if there is only one suggestion", async () => {
        const { createRoot } = await import("solid-js");
        const controller = createDetailsPanelController();
        controller.setView({
            kind: "suggestion", item: { category: "grammar", original: "extra", replacement: "", isDeletion: true },
            index: 0, total: 1, displayStart: 3, cycleNextKey: "alt+n", cyclePrevKey: "alt+p",
        });
        createRoot((dispose) => {
            try {
                const read = cardModule.renderCardSlot(controller, () => undefined);
                expect(read()).toMatchObject({ width: "100%", height: 3, children: [
                    { children: [{ children: "extra" }, " → ", { children: "(delete)" }] }, null,
                    { children: "alt+. apply · alt+x ignore · alternatives (1)" },
                ] });
            } finally {
                dispose();
            }
        });
    });

    it.each([
        [1, 1, "1 issue · the · alt+. apply"],
        [3, 3, "3 issues · the · alt+. apply"],
        [3, 1, "3 issues · 1 fix · the · alt+. apply"],
        [3, 2, "3 issues · 2 fixes · the · alt+. apply"],
    ])("formats the footer slot (%i issues, %i fixes)", async (total, fixCount, expected) => {
        const { createRoot } = await import("solid-js");
        const controller = createDetailsPanelController();
        controller.setView({
            kind: "suggestion", item: { category: "spelling", original: "teh", replacement: "the", isDeletion: false },
            index: 0, total, fixCount, displayStart: 0, cycleNextKey: "alt+n", cyclePrevKey: "alt+p",
        });
        createRoot((dispose) => {
            try {
                expect(statusModule.renderStatusSlot(controller, () => "idle", () => undefined, "alt+.")).toMatchObject({ text: expected });
            } finally {
                dispose();
            }
        });
    });

    it.each([
        ["unavailable", "GrammarForge: bridge unavailable"],
        ["unchecked", "GrammarForge: text not checked"],
        ["ready", ""],
    ] as const)("shows the bridge state %s one time without a result", async (state, expected) => {
        const { createRoot } = await import("solid-js");
        createRoot((dispose) => {
            try {
                expect(statusModule.renderStatusSlot(createDetailsPanelController(), () => state, () => undefined, "alt+."))
                    .toMatchObject({ text: expected });
            } finally {
                dispose();
            }
        });
    });

    it("isolates a slot render error and disables GrammarForge once", async () => {
        const context = host();
        setupModule.setupOc2(context);
        vi.spyOn(statusModule, "renderStatusSlot").mockImplementation(() => { throw new Error("render"); });
        const claim = context.ui.slot.mock.calls[0]![0];
        if (claim.append !== "prompt.footer.status") throw new Error("Missing status claim");
        expect(claim.render({ mode: "normal", showDetails: false })).toBeNull();
        await Promise.resolve();
        expect(context.ui.toast.show).toHaveBeenCalledTimes(1);
        expect(context.ui.slot.mock.results[0]?.value).toHaveBeenCalledTimes(1);
    });

    it("contains a reactive card error and removes all claims", async () => {
        const { createMemo, createRoot, createSignal } = await import("solid-js");
        const context = host();
        const stop = setupModule.setupOc2(context);
        try {
            const claim = context.ui.slot.mock.calls.find(([{ append }]) => append === "home.footer")?.[0];
            if (claim?.append !== "home.footer") throw new Error("Missing home card claim");
            const [broken, setBroken] = createSignal(false);
            vi.spyOn(cardModule, "renderCardSlot").mockImplementation(() => createMemo(() => {
                if (broken()) throw new Error("card render failed");
                return null;
            }));
            const dispose = createRoot((dispose) => {
                claim.render({});
                return dispose;
            });
            try {
                expect(() => setBroken(true)).not.toThrow();
                await Promise.resolve();
                expect(context.ui.toast.show).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({
                    message: "GrammarForge disabled: the suggestion card failed",
                }));
                for (const { value } of context.ui.slot.mock.results) expect(value).toHaveBeenCalledTimes(1);
            } finally {
                dispose();
            }
        } finally {
            stop?.();
        }
    });

    it("rejects unmodified options and accepts modified pinned keys", () => {
        expect(setupModule.resolveOc2Options({
            applyPinnedHotkey: "return", ignorePinnedHotkey: "x", applyAllHotkey: "escape",
            cycleNextHotkey: "n", cyclePrevHotkey: "alt+p, x", nextIssueHotkey: "x", prevIssueHotkey: "shift+x",
        })).toMatchObject({
            applyPinnedHotkey: "alt+.", ignorePinnedHotkey: "alt+x", applyAllHotkey: "alt+;",
            cycleNextHotkey: "alt+n", cyclePrevHotkey: "alt+p", nextIssueHotkey: "alt+j", prevIssueHotkey: "alt+k",
        });
        expect(setupModule.resolveOc2Options({ applyPinnedHotkey: " Alt+Q ", ignorePinnedHotkey: "alt+i" }))
            .toMatchObject({ applyPinnedHotkey: "alt+q", ignorePinnedHotkey: "alt+i" });
    });

    it("isolates errors from a status effect after the slot mounts", async () => {
        const { createRoot, createSignal } = await import("solid-js");
        const [changed, setChanged] = createSignal(false);
        const context = Object.assign(host(), { theme: { text: {
            get muted(): string {
                if (changed()) throw new Error("theme read");
                return "white";
            },
        } } });
        setupModule.setupOc2(context);
        const claim = context.ui.slot.mock.calls[0]![0];
        if (claim.append !== "prompt.footer.status") throw new Error("Missing status claim");
        const dispose = createRoot((dispose) => {
            expect(claim.render({ mode: "normal", showDetails: false })).not.toBeNull();
            return dispose;
        });
        try {
            expect(() => setChanged(true)).not.toThrow();
            await Promise.resolve();
            expect(context.ui.toast.show).toHaveBeenCalledTimes(1);
        } finally {
            dispose();
        }
    });
});
