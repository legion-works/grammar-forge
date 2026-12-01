import { spawnSync } from "node:child_process";
import { accessSync, constants, readFileSync } from "node:fs";
import { isAbsolute } from "node:path";

function fail(message) {
    console.error(message);
    process.exit(2);
}

const binary = process.env.GF_LIVE_OPENCODE_BIN;
if (!binary) fail("Set GF_LIVE_OPENCODE_BIN to the OpenCode binary.");
if (!isAbsolute(binary)) fail("GF_LIVE_OPENCODE_BIN must be an absolute path.");

try {
    accessSync(binary, constants.R_OK | constants.X_OK);
} catch {
    fail("Cannot read or execute GF_LIVE_OPENCODE_BIN.");
}

const result = spawnSync(binary, ["--version"], { encoding: "utf8", timeout: 5000 });
if (result.error) fail("Cannot read or execute GF_LIVE_OPENCODE_BIN with --version.");
if (result.status !== 0) fail("OpenCode --version did not exit successfully.");
const hostVersion = result.stdout.trim().match(/^(?:opencode\s+)?v?(\d+\.\d+\.\d+(?:[-+][\w.+-]+)?)$/)?.[1];
if (!hostVersion) fail("OpenCode --version did not report a version.");

let sdkVersion;
try {
    const manifest = new URL("../node_modules/@opencode/plugin/package.json", import.meta.url);
    sdkVersion = JSON.parse(readFileSync(manifest, "utf8")).version;
} catch {
    fail("Cannot read the installed @opencode/plugin version. Run pnpm install.");
}
if (typeof sdkVersion !== "string" || !sdkVersion) fail("The installed @opencode/plugin has no version.");

if (hostVersion !== sdkVersion) {
    console.error(`OpenCode ${hostVersion} does not match @opencode/plugin ${sdkVersion}.`);
    process.exitCode = 1;
} else {
    console.log(`OpenCode ${hostVersion} matches @opencode/plugin ${sdkVersion}.`);
}
