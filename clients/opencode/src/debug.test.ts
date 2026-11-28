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

    it("recovers when the first append throws synchronously", async () => {
        appendFile.mockImplementationOnce(() => { throw new Error("write failed"); });
        const { logDebug } = await loadDebug();
        expect(() => logDebug("discarded")).not.toThrow();
        logDebug("recovered");
        expect(appendFile).toHaveBeenCalledTimes(2);
        expect(appendFile.mock.calls[1]?.[1]).toContain("|recovered|");
        expect(appendFile.mock.calls[1]?.[1]).not.toContain("|discarded|");
    });

    it("contains a synchronous append failure while draining the queue", async () => {
        const { logDebug } = await loadDebug();
        logDebug("first");
        logDebug("discarded");
        appendFile.mockImplementationOnce(() => { throw new Error("write failed"); });
        expect(appendFile.mock.calls[0]![3]).not.toThrow();
        logDebug("recovered");
        expect(appendFile).toHaveBeenCalledTimes(3);
        expect(appendFile.mock.calls[2]?.[1]).toContain("|recovered|");
        expect(appendFile.mock.calls[2]?.[1]).not.toContain("|discarded|");
    });

    it("limits waiting lines by UTF-8 bytes and resets the byte count on drain", async () => {
        const { logDebug } = await loadDebug();
        const payload = "é".repeat(300_000);
        logDebug("first");
        logDebug("kept", payload);
        logDebug("overflow", payload);
        logDebug("small");
        expect(appendFile).toHaveBeenCalledTimes(1);
        appendFile.mock.calls[0]![3]();
        expect(appendFile).toHaveBeenCalledTimes(2);
        const batch = appendFile.mock.calls[1]![1];
        expect(batch).toContain("|kept|");
        expect(batch).toContain("|small|");
        expect(batch).not.toContain("|overflow|");
        logDebug("next batch", payload);
        appendFile.mock.calls[1]![3]();
        expect(appendFile).toHaveBeenCalledTimes(3);
        expect(appendFile.mock.calls[2]?.[1]).toContain("|next batch|");
    });

    it("drops an oversized line even when the queue is idle", async () => {
        const { logDebug } = await loadDebug();
        logDebug("oversized", "é".repeat(600_000));
        expect(appendFile).not.toHaveBeenCalled();
        logDebug("small");
        expect(appendFile).toHaveBeenCalledOnce();
        expect(appendFile.mock.calls[0]?.[1]).toContain("|small|");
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
