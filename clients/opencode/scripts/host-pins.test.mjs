import { spawnSync } from "node:child_process";
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { afterEach, beforeEach, expect, test } from "vitest";

const root = resolve(import.meta.dirname, "..");
const installed = {
    "@opencode/plugin": "2.9.1",
    "@opentui/core": "0.8.1",
    "@opentui/solid": "0.8.2",
    "solid-js": "1.8.3",
};
const pinsLine = "Host pins: @opencode/plugin 2.9.1, @opentui/core 0.8.1, @opentui/solid 0.8.2, solid-js 1.8.3";
let fixture;

beforeEach(() => {
    fixture = mkdtempSync(join(root, "node_modules/gf-host-pins-test-"));
    cpSync(join(root, "scripts"), join(fixture, "scripts"), { recursive: true });
    cpSync(join(root, "package.json"), join(fixture, "package.json"));
    mkdirSync(join(fixture, "src"));
    writeFileSync(join(fixture, "src/oc2-entry.ts"), "export default {};\n");
    for (const [name, version] of Object.entries(installed)) {
        const directory = join(fixture, "node_modules", name);
        mkdirSync(directory, { recursive: true });
        writeFileSync(join(directory, "package.json"), JSON.stringify({ version }));
    }
    symlinkSync(join(root, "node_modules/esbuild"), join(fixture, "node_modules/esbuild"));
});

afterEach(() => {
    rmSync(fixture, { recursive: true, force: true });
});

function buildPlugin() {
    return spawnSync("pnpm", ["build"], { cwd: fixture, encoding: "utf8" });
}

function evaluateHostPins(source) {
    const moduleUrl = pathToFileURL(join(fixture, "scripts/host-pins.mjs"));
    return spawnSync(process.execPath, ["--input-type=module", "-e", `
        import assert from "node:assert/strict";
        const { HostPinsError, readHostPins } = await import(${JSON.stringify(moduleUrl.href)});
        assert.equal(typeof readHostPins, "function", "Expected a read-only host-pin API");
        ${source}
    `], { encoding: "utf8" });
}

test("reads installed host pins without printing", () => {
    const result = evaluateHostPins(`
        process.stdout.write(JSON.stringify(readHostPins()));
    `);
    expect(result.status, result.stderr).toBe(0);
    expect(result.stderr).toBe("");
    expect(result.stdout).toBe(JSON.stringify(installed));
});

test("throws a typed error without exiting or printing when a host package is missing", () => {
    rmSync(join(fixture, "node_modules/solid-js/package.json"));
    const result = evaluateHostPins(`
        assert.equal(typeof HostPinsError, "function", "Expected a host-pin error type");
        assert.throws(readHostPins, (error) => {
            assert.ok(error instanceof HostPinsError);
            process.stdout.write(error.message);
            return true;
        });
    `);
    expect(result.status, result.stderr).toBe(0);
    expect(result.stderr).toBe("");
    expect(result.stdout).toBe("Cannot read the installed solid-js version. Run pnpm install.");
});

test.each(["scripts/host-pins.mjs", "./host-pins-link.mjs"])("CLI prints pins when invoked as %s", (entry) => {
    symlinkSync("scripts/host-pins.mjs", join(fixture, "host-pins-link.mjs"));
    const result = spawnSync(process.execPath, [entry], { cwd: fixture, encoding: "utf8" });
    expect(result.status, result.stderr).toBe(0);
    expect(result.stdout).toBe(`${pinsLine}\n`);
});

test("CLI exits with code 2 when an installed host package is missing", () => {
    rmSync(join(fixture, "node_modules/solid-js/package.json"));
    const result = spawnSync(process.execPath, ["scripts/host-pins.mjs"], { cwd: fixture, encoding: "utf8" });
    expect(result.status, result.stderr).toBe(2);
    expect(result.stderr).toContain("Cannot read the installed solid-js version");
});

test("build prints the installed host pins rather than the declared pins", () => {
    const result = buildPlugin();
    expect(result.status, result.stderr).toBe(0);
    expect(result.stdout.split("\n")).toContain(pinsLine);
});

test("build exits with code 2 when an installed host package is missing", () => {
    rmSync(join(fixture, "node_modules/solid-js/package.json"));
    const result = buildPlugin();
    expect(result.status, result.stderr).toBe(2);
    expect(result.stderr).toContain("Cannot read the installed solid-js version");
});

test("build records the installed host pins without changing the distribution entry point", () => {
    const result = buildPlugin();
    expect(result.status, result.stderr).toBe(0);
    expect(JSON.parse(readFileSync(join(fixture, "dist/package.json"), "utf8"))).toEqual({
        type: "module",
        exports: { ".": "./index.ts" },
        builtAgainst: installed,
    });
});
