import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterAll, beforeAll, expect, test } from "vitest";

const script = fileURLToPath(new URL("./check-host-version.mjs", import.meta.url));
let directory;

beforeAll(() => {
    directory = mkdtempSync(fileURLToPath(new URL("../.host-version-test-", import.meta.url)));
});

afterAll(() => {
    rmSync(directory, { recursive: true, force: true });
});

function fakeBinary(version) {
    const binary = join(directory, `fake ${version}`);
    writeFileSync(binary, `#!/bin/sh\n[ "$#" -eq 1 ] && [ "$1" = --version ] || exit 64\necho opencode v${version}\n`, {
        mode: 0o700,
    });
    return binary;
}

function checkHost(binary) {
    const env = { ...process.env };
    if (binary === undefined) delete env.GF_LIVE_OPENCODE_BIN;
    else env.GF_LIVE_OPENCODE_BIN = binary;
    return spawnSync(process.execPath, [script], { encoding: "utf8", env });
}

test("passes when the host and SDK versions match", () => {
    const result = checkHost(fakeBinary("2.4.2"));
    expect(result.stdout).toBe("OpenCode 2.4.2 matches @opencode/plugin 2.4.2.\n");
    expect(result.status).toBe(0);
});

test("reports both versions and fails when the host and SDK differ", () => {
    const result = checkHost(fakeBinary("2.4.3"));
    expect(result.stderr).toBe("OpenCode 2.4.3 does not match @opencode/plugin 2.4.2.\n");
    expect(result.status).toBe(1);
});

test("requires GF_LIVE_OPENCODE_BIN", () => {
    const result = checkHost();
    expect(result.stderr).toContain("Set GF_LIVE_OPENCODE_BIN");
    expect(result.status).toBe(2);
});

test("reports an unreadable host binary path", () => {
    const result = checkHost(join(directory, "missing"));
    expect(result.stderr).toContain("Cannot read or execute GF_LIVE_OPENCODE_BIN");
    expect(result.status).toBe(2);
});
