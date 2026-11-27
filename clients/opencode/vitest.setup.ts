import { afterEach, expect, vi } from "vitest";

const blockedFetch = vi.fn<typeof fetch>(() => {
    throw new Error("Unexpected network request in OpenCode tests. Inject a bridge transport.");
});
vi.stubGlobal("fetch", blockedFetch);

afterEach(() => {
    const requests = blockedFetch.mock.calls.length;
    blockedFetch.mockClear();
    expect(requests, "Unexpected network request in OpenCode tests. Inject a bridge transport.").toBe(0);
});
