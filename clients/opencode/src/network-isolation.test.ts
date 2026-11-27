import { expect, test, vi } from "vitest";

test("rejects global fetch without a transport fixture", () => {
    expect(() => fetch("http://127.0.0.1:9/correct")).toThrow(
        "Unexpected network request in OpenCode tests. Inject a bridge transport.",
    );
    vi.mocked(fetch).mockClear();
});
