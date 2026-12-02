import { spawnSync } from "node:child_process";
import { accessSync, constants, mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { isAbsolute, join } from "node:path";
import { readInstalledVersion } from "./host-pins.mjs";

function fail(message) {
    console.error(message);
    process.exit(2);
}

function probeVersion(binary) {
    const home = mkdtempSync(join(tmpdir(), "gf-opencode-version-"));
    try {
        const env = {
            PATH: "/usr/bin:/bin",
            HOME: home,
            XDG_CONFIG_HOME: join(home, "config"),
            XDG_DATA_HOME: join(home, "data"),
            XDG_STATE_HOME: join(home, "state"),
            XDG_CACHE_HOME: join(home, "cache"),
            OPENCODE_DISABLE_AUTOUPDATE: "1",
        };
        for (const folder of [env.XDG_CONFIG_HOME, env.XDG_DATA_HOME, env.XDG_STATE_HOME, env.XDG_CACHE_HOME]) {
            mkdirSync(folder, { mode: 0o700 });
        }
        return spawnSync(binary, ["--version"], {
            cwd: home, env, encoding: "utf8", timeout: 5000, killSignal: "SIGKILL",
        });
    } finally {
        rmSync(home, { recursive: true, force: true });
    }
}

const binary = process.env.GF_LIVE_OPENCODE_BIN;
if (!binary) fail("Set GF_LIVE_OPENCODE_BIN to the OpenCode binary.");
if (!isAbsolute(binary)) fail("GF_LIVE_OPENCODE_BIN must be an absolute path.");

try {
    accessSync(binary, constants.R_OK | constants.X_OK);
} catch {
    fail("Cannot read or execute GF_LIVE_OPENCODE_BIN.");
}

let result;
try {
    result = probeVersion(binary);
} catch (error) {
    fail(`Cannot run the isolated OpenCode version probe: ${error.message}`);
}
if (result.error) fail("Cannot read or execute GF_LIVE_OPENCODE_BIN with --version.");
if (result.status !== 0) fail("OpenCode --version did not exit successfully.");
const hostVersion = result.stdout.trim().match(/^(?:opencode\s+)?v?(\d+\.\d+\.\d+(?:[-+][\w.+-]+)?)$/)?.[1];
if (!hostVersion) fail("OpenCode --version did not report a version.");

let sdkVersion;
try {
    sdkVersion = readInstalledVersion("@opencode/plugin");
} catch (error) {
    fail(error.message);
}

if (hostVersion !== sdkVersion) {
    console.error(`OpenCode ${hostVersion} does not match @opencode/plugin ${sdkVersion}.`);
    process.exitCode = 1;
} else {
    console.log(`OpenCode ${hostVersion} matches @opencode/plugin ${sdkVersion}.`);
}
