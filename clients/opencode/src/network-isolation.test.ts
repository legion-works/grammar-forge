import { expect, test, vi } from "vitest";
import { assertNoNetworkAttempts } from "../vitest.setup";

test("rejects global fetch without a transport fixture", () => {
    expect(() => fetch("guard-proof:")).toThrow(
        "Unexpected network request via fetch. Inject a transport.",
    );
    expect(assertNoNetworkAttempts).toThrow("fetch");
});

test("allows an injected fetch fake without recording a network attempt", async () => {
    const fakeFetch = vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fakeFetch);
    try {
        expect((await fetch("guard-proof:")).status).toBe(204);
        expect(fakeFetch).toHaveBeenCalledExactlyOnceWith("guard-proof:");
        expect(assertNoNetworkAttempts).not.toThrow();
    } finally {
        vi.unstubAllGlobals();
    }
});
