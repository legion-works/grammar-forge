import { afterEach, describe, expect, it, vi } from "vitest";

type Callback = () => void;
const appendFile = vi.fn<(p: string, data: string, enc: string, cb: Callback) => void>();
const appendFileSync = vi.fn();

vi.mock("node:fs", () => ({ appendFile, appendFileSync }));

async function loadDebug(): Promise<typeof import("./debug")> {
    vi.resetModules();
    vi.stubEnv("GF_TUI_DEBUG", "1");
    vi.stubEnv("GF_TUI_DEBUG_PATH", "/tmp/gf-debug-test.log");
    return import("./debug");
}

afterEach(() => {
    vi.unstubAllEnvs();
    appendFile.mockReset();
    appendFileSync.mockReset();
});

describe("debug log", () => {
    it("never writes synchronously on the caller's thread", async () => {
        const { logDebug } = await loadDebug();
        logDebug("first");
        expect(appendFileSync).not.toHaveBeenCalled();
        expect(appendFile).toHaveBeenCalledTimes(1);
        expect(appendFile.mock.calls[0]?.[0]).toBe("/tmp/gf-debug-test.log");
    });

    it("keeps one write in flight and writes queued lines in order", async () => {
        const { logDebug } = await loadDebug();
        logDebug("first");
        logDebug("second");
        logDebug("third");
        expect(appendFile).toHaveBeenCalledTimes(1);
        const firstWrite = appendFile.mock.calls[0];
        expect(firstWrite?.[1]).toContain("|first|");
        firstWrite?.[3]();
        expect(appendFile).toHaveBeenCalledTimes(2);
        const secondWrite = appendFile.mock.calls[1]?.[1] ?? "";
        expect(secondWrite.indexOf("|second|")).toBeGreaterThanOrEqual(0);
        expect(secondWrite.indexOf("|second|")).toBeLessThan(secondWrite.indexOf("|third|"));
    });

    it("writes nothing when debug is off", async () => {
        vi.resetModules();
        vi.stubEnv("GF_TUI_DEBUG", "");
        const { logDebug } = await import("./debug");
        logDebug("hidden");
        expect(appendFile).not.toHaveBeenCalled();
        expect(appendFileSync).not.toHaveBeenCalled();
    });
});
