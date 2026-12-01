import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterAll, beforeAll, expect, test } from "vitest";

const script = fileURLToPath(new URL("./check-host-version.mjs", import.meta.url));
let directory;

beforeAll(() => {
    directory = mkdtempSync(join(tmpdir(), "gf-host-version-test-"));
});

afterAll(() => {
    rmSync(directory, { recursive: true, force: true });
});

function fakeBinary(output, status = 0) {
    const binary = join(directory, `fake ${output} ${status}`);
    writeFileSync(binary, `#!/bin/sh\n[ "$#" -eq 1 ] && [ "$1" = --version ] || exit 64\nprintf '%s\\n' '${output}'\nexit ${status}\n`, {
        mode: 0o700,
    });
    return binary;
}

function checkHost(binary, cwd) {
    const env = { ...process.env };
    if (binary === undefined) delete env.GF_LIVE_OPENCODE_BIN;
    else env.GF_LIVE_OPENCODE_BIN = binary;
    return spawnSync(process.execPath, [script], { encoding: "utf8", env, cwd });
}

test("passes when the host and SDK versions match", () => {
    const result = checkHost(fakeBinary("opencode v2.4.2"));
    expect(result.stdout).toBe("OpenCode 2.4.2 matches @opencode/plugin 2.4.2.\n");
    expect(result.status).toBe(0);
});

test("reports both versions and fails when the host and SDK differ", () => {
    const result = checkHost(fakeBinary("opencode v2.4.3"));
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

test("rejects a readable binary specified by a relative path", () => {
    const binary = fakeBinary("opencode v2.4.2");
    const result = checkHost(`./${basename(binary)}`, directory);
    expect(result.status).toBe(2);
    expect(result.stderr).toBe("GF_LIVE_OPENCODE_BIN must be an absolute path.\n");
});

test.each([
    ["unparsable version output", "version unknown"],
    ["extra text after a version", "opencode v2.4.2 development build"],
])("rejects %s", (_description, output) => {
    const result = checkHost(fakeBinary(output));
    expect(result.status).toBe(2);
    expect(result.stderr).toBe("OpenCode --version did not report a version.\n");
});

test("rejects a non-zero exit even when the version matches", () => {
    const result = checkHost(fakeBinary("opencode v2.4.2", 7));
    expect(result.status).toBe(2);
    expect(result.stderr).toBe("OpenCode --version did not exit successfully.\n");
});

test("treats a beta suffix as a version mismatch", () => {
    const result = checkHost(fakeBinary("opencode v2.4.2-beta"));
    expect(result.status).toBe(1);
    expect(result.stderr).toBe("OpenCode 2.4.2-beta does not match @opencode/plugin 2.4.2.\n");
});
