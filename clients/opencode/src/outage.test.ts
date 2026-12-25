// The plugin without a bridge. Only fetch and the prompt are fakes, so the
// real client, its time limits and the gate run.
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { createDetailsPanelController } from "./details-panel-view";
import type { PromptRef, TuiApi } from "./opencode-types";
import { startOrchestrator, type OrchestratorDeps } from "./orchestrator";

type Bridge = (path: string, init?: RequestInit) => Promise<Response>;
const TEH = { id: 5, span: { start: 0, end: 3 }, replacement: "the", model: "harper" };
const online: Bridge = async (path) => {
    if (path === "/signal") return new Response(null, { status: 204 });
    if (path === "/correct") return Response.json({ suggestions: [TEH], score: 90 });
    return Response.json({ status: "ok" });
};
const refused: Bridge = async () => { throw new TypeError("Unable to connect"); };
const OUTAGES: Array<[string, Bridge]> = [
    ["refused", refused],
    ["black hole", (_path, init) => new Promise((_resolve, reject) => {
        init?.signal?.addEventListener("abort", () => reject(new DOMException("aborted", "AbortError")));
    })],
    ["HTTP 502", async () => new Response("bad gateway", { status: 502 })],
    ["hotel page", async () => new Response("<html>log in</html>")],
];

describe("OpenCode plugin without a bridge", () => {
    let bridge: Bridge;
    let paths: string[];
    let marks: Set<number>;
    let text: string;
    let focused: boolean;
    let change: () => void;
    let run: (name: string) => void;
    let stop: () => void;
    let states: string[];
    const toast = vi.fn();
    const warn = vi.spyOn(console, "warn");
    let status: () => string;

    beforeEach(() => {
        vi.useFakeTimers();
        toast.mockReset();
        warn.mockReset().mockImplementation(() => undefined);
        vi.stubGlobal("Bun", { stringWidth: (value: string) => value.length });
        bridge = online;
        paths = [];
        marks = new Set();
        text = "";
        focused = true;
        states = [];
        let nextMark = 0;
        const ref = {
            get text() { return text; },
            get current() { return { input: text, parts: [] }; },
            cursorOffset: 0,
            extmarks: {
                registerType: () => 1,
                create: () => { marks.add(++nextMark); return nextMark; },
                getAllForTypeId: () => [],
                delete: (id: number) => marks.delete(id),
            },
            getTextRange: () => "",
            replaceRange: (start: number, end: number, value: string) => {
                text = text.slice(0, start) + value + text.slice(end);
            },
            focus: () => undefined,
        } as unknown as PromptRef;
        const commands = new Map<string, () => unknown>();
        const api = {
            prompt: {
                ref: () => ref,
                onChange: (callback: () => void) => { change = callback; return () => undefined; },
                onCursorChange: () => () => undefined,
                hasTerminalFocus: () => focused,
            },
            keymap: { registerLayer: (layer: { commands?: Array<{ name: string; run: () => unknown }> }) => {
                for (const command of layer.commands ?? []) commands.set(command.name, command.run);
                return () => undefined;
            } },
            ui: { toast },
            theme: { syntax: () => ({ registerStyle: () => 1, getStyleId: () => 1 }) },
            lifecycle: { onDispose: () => () => undefined },
        } as unknown as TuiApi;
        run = (name) => { commands.get(name)?.(); };
        const controller = createDetailsPanelController();
        status = () => controller.currentStatus();
        stop = startOrchestrator(api, { bridgeUrl: "http://127.0.0.1:8000" }, {
            panelRenderer: () => controller,
            onBridgeState: (state: string) => states.push(state),
            fetch: (url: string, init?: RequestInit) => {
                const path = new URL(url).pathname;
                paths.push(path);
                return bridge(path, init);
            },
        } as unknown as OrchestratorDeps);
    });
    afterEach(() => {
        stop();
        vi.clearAllTimers();
        vi.useRealTimers();
        vi.unstubAllGlobals();
    });

    const type = (value: string) => { text = value; change(); };

    test.each(OUTAGES)("%s: few requests, no old marks, one state, and recovery without a key", async (_name, outage) => {
        type("teh cat");
        await vi.advanceTimersByTimeAsync(600);
        expect(marks.size).toBe(1);

        bridge = outage;
        paths = [];
        for (let i = 0; i < 30; i++) {
            type(`the cat ${i}`);
            await vi.advanceTimersByTimeAsync(2000);
        }
        expect(paths.length).toBeLessThanOrEqual(8);
        expect(marks.size).toBe(0);
        expect(status()).toBe("");
        expect(states.at(-1)).toBe("unavailable");
        expect(toast).not.toHaveBeenCalled();
        expect(warn).not.toHaveBeenCalled();

        paths = [];
        await vi.advanceTimersByTimeAsync(60_000);
        expect(paths.length).toBeGreaterThan(0);
        expect(paths.every((path) => path === "/health")).toBe(true);

        bridge = online;
        type("teh dog");
        await vi.advanceTimersByTimeAsync(30_000);
        expect(marks.size).toBe(1);
        expect(states.at(-1)).toBe("ready");
        paths = [];
        await vi.advanceTimersByTimeAsync(60_000);
        expect(paths).toEqual([]);
    });

    test.each(OUTAGES)("%s: removes the marks after one change, without more typing", async (_name, outage) => {
        type("teh cat");
        await vi.advanceTimersByTimeAsync(600);
        bridge = outage;
        type("the cat");
        await vi.advanceTimersByTimeAsync(9000);
        expect(marks.size).toBe(0);
        expect(status()).toBe("");
        expect(states.at(-1)).toBe("unavailable");
    });

    test("asks for no health while the terminal has no focus", async () => {
        bridge = refused;
        type("teh cat");
        await vi.advanceTimersByTimeAsync(600);
        focused = false;
        paths = [];
        await vi.advanceTimersByTimeAsync(60_000);
        expect(paths).toEqual([]);
        focused = true;
        bridge = online;
        // The adapter reports a change when the terminal gets the focus.
        change();
        await vi.advanceTimersByTimeAsync(600);
        expect(paths).toEqual(["/health", "/correct"]);
        expect(marks.size).toBe(1);
    });

    test("keeps the normal checks on a slow line", async () => {
        bridge = async (path, init) => {
            await new Promise((resolve) => setTimeout(resolve, path === "/correct" ? 1900 : 150));
            return online(path, init);
        };
        for (let i = 0; i < 10; i++) {
            type(`teh cat ${i}`);
            await vi.advanceTimersByTimeAsync(3000);
            expect(marks.size).toBe(1);
        }
        expect(paths).toEqual(Array(10).fill("/correct"));
        expect(states).not.toContain("unavailable");
    });

    test("does not report a refused text as a missing bridge", async () => {
        bridge = async (path) => path === "/correct" ? new Response("{}", { status: 400 }) : online(path);
        type("teh cat");
        await vi.advanceTimersByTimeAsync(600);
        expect(states.at(-1)).toBe("unchecked");
        bridge = online;
        type("teh cat 2");
        await vi.advanceTimersByTimeAsync(600);
        expect(marks.size).toBe(1);
    });

    test("sends a failed signal after the next check with an answer", async () => {
        type("teh cat");
        await vi.advanceTimersByTimeAsync(600);
        bridge = async (path) => path === "/signal" ? refused(path) : online(path);
        run("grammarforge.applyAll");
        await vi.advanceTimersByTimeAsync(2000);
        bridge = online;
        paths = [];
        type("teh dog");
        await vi.advanceTimersByTimeAsync(600);
        expect(paths).toEqual(["/correct", "/signal"]);
    });

    test("gets the marks again some seconds after an update of the bridge", async () => {
        bridge = refused;
        type("teh cat");
        await vi.advanceTimersByTimeAsync(600);
        bridge = online;
        await vi.advanceTimersByTimeAsync(3000);
        expect(marks.size).toBe(1);
    });

    test("keeps a signal during the outage and sends it after the recovery", async () => {
        type("teh cat");
        await vi.advanceTimersByTimeAsync(600);
        bridge = refused;
        run("grammarforge.applyAll");
        await vi.advanceTimersByTimeAsync(5000);
        expect(states.at(-1)).toBe("unavailable");
        bridge = online;
        paths = [];
        await vi.advanceTimersByTimeAsync(30_000);
        expect(paths.filter((path) => path === "/signal")).toHaveLength(1);
        expect(warn.mock.calls.length).toBeLessThanOrEqual(1);
    });
});
