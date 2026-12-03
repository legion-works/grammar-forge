import { spawnSync } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, dirname, join } from "node:path";
import { afterAll, beforeAll, expect, test } from "vitest";

const sdkVersion = "2.9.1";
let directory;
let script;

beforeAll(() => {
    directory = mkdtempSync(join(tmpdir(), "gf-host-version-test-"));
    const scripts = join(directory, "scripts");
    mkdirSync(scripts);
    for (const name of ["check-host-version.mjs", "host-pins.mjs"]) {
        copyFileSync(new URL(name, import.meta.url), join(scripts, name));
    }
    script = join(scripts, "check-host-version.mjs");
    const sdk = join(directory, "node_modules/@opencode/plugin");
    mkdirSync(sdk, { recursive: true });
    writeFileSync(join(sdk, "package.json"), JSON.stringify({ version: sdkVersion }));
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

test("probes with a private HOME and XDG directories and removes them afterwards", () => {
    const binary = join(directory, "inspect probe environment");
    const callerHome = join(directory, "caller-home");
    mkdirSync(callerHome);
    writeFileSync(binary, `#!/bin/sh
[ "$#" -eq 1 ] && [ "$1" = --version ] || exit 64
printf '%s\\n' "$HOME" "$XDG_CONFIG_HOME" "$XDG_DATA_HOME" "$XDG_STATE_HOME" "$XDG_CACHE_HOME" "$PATH" "\${GF_PROBE_SENTINEL-unset}" > "$0.env"
[ -d "$HOME" ] && [ -d "$XDG_CONFIG_HOME" ] && [ -d "$XDG_DATA_HOME" ] && [ -d "$XDG_STATE_HOME" ] && [ -d "$XDG_CACHE_HOME" ] || exit 65
printf '%s\\n' '${sdkVersion}'
`, { mode: 0o700 });
    const result = spawnSync(process.execPath, [script], {
        encoding: "utf8",
        env: {
            ...process.env,
            GF_LIVE_OPENCODE_BIN: binary,
            HOME: callerHome,
            XDG_CONFIG_HOME: callerHome,
            XDG_DATA_HOME: callerHome,
            XDG_STATE_HOME: callerHome,
            XDG_CACHE_HOME: callerHome,
            GF_PROBE_SENTINEL: "inherited",
        },
    });
    expect(result.status, result.stderr).toBe(0);
    const [home, config, data, state, cache, path, sentinel] = readFileSync(`${binary}.env`, "utf8").trim().split("\n");
    expect(home).not.toBe(callerHome);
    expect(realpathSync(dirname(home))).toBe(realpathSync(tmpdir()));
    expect([config, data, state, cache].map(dirname)).toEqual([home, home, home, home]);
    expect(new Set([config, data, state, cache]).size).toBe(4);
    expect(path).toBe("/usr/bin:/bin");
    expect(sentinel).toBe("unset");
    expect(existsSync(home)).toBe(false);
});

test("passes when the host and SDK versions match", () => {
    const result = checkHost(fakeBinary(`opencode v${sdkVersion}`));
    expect(result.stdout).toBe(`OpenCode ${sdkVersion} matches @opencode/plugin ${sdkVersion}.\n`);
    expect(result.status).toBe(0);
});

test("reports both versions and fails when the host and SDK differ", () => {
    const hostVersion = "3.0.0";
    const result = checkHost(fakeBinary(`opencode v${hostVersion}`));
    expect(result.stderr).toBe(`OpenCode ${hostVersion} does not match @opencode/plugin ${sdkVersion}.\n`);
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
    const binary = fakeBinary(`opencode v${sdkVersion}`);
    const result = checkHost(`./${basename(binary)}`, directory);
    expect(result.status).toBe(2);
    expect(result.stderr).toBe("GF_LIVE_OPENCODE_BIN must be an absolute path.\n");
});

test.each([
    ["unparsable version output", "version unknown"],
    ["extra text after a version", `opencode v${sdkVersion} development build`],
])("rejects %s", (_description, output) => {
    const result = checkHost(fakeBinary(output));
    expect(result.status).toBe(2);
    expect(result.stderr).toBe("OpenCode --version did not report a version.\n");
});

test("rejects a non-zero exit even when the version matches", () => {
    const result = checkHost(fakeBinary(`opencode v${sdkVersion}`, 7));
    expect(result.status).toBe(2);
    expect(result.stderr).toBe("OpenCode --version did not exit successfully.\n");
});

test("treats a beta suffix as a version mismatch", () => {
    const hostVersion = `${sdkVersion}-beta`;
    const result = checkHost(fakeBinary(`opencode v${hostVersion}`));
    expect(result.status).toBe(1);
    expect(result.stderr).toBe(`OpenCode ${hostVersion} does not match @opencode/plugin ${sdkVersion}.\n`);
});
