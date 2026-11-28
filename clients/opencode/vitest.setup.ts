import { afterAll, afterEach, beforeEach, expect } from "vitest";
import { createNetworkGuard } from "../browser/network-guard.test-helper";

const networkGuard = createNetworkGuard();
networkGuard.install();

beforeEach(networkGuard.install);

export function assertNoNetworkAttempts() {
    expect(networkGuard.takeAttempts(), "Inject a transport for each network request.").toEqual([]);
}

afterEach(assertNoNetworkAttempts);
afterAll(assertNoNetworkAttempts);
