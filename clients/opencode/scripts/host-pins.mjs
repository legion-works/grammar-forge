import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const hostPackages = ["@opencode/plugin", "@opentui/core", "@opentui/solid", "solid-js"];

export function readInstalledVersion(name) {
    let version;
    try {
        const manifest = new URL(`../node_modules/${name}/package.json`, import.meta.url);
        version = JSON.parse(readFileSync(manifest, "utf8")).version;
    } catch {
        throw new Error(`Cannot read the installed ${name} version. Run pnpm install.`);
    }
    if (typeof version !== "string" || !version) {
        throw new Error(`The installed ${name} has no version.`);
    }
    return version;
}

export function printHostPins() {
    let pins;
    try {
        pins = hostPackages.map((name) => [name, readInstalledVersion(name)]);
    } catch (error) {
        console.error(error.message);
        process.exit(2);
    }
    console.log(`Host pins: ${pins.map(([name, version]) => `${name} ${version}`).join(", ")}`);
    return Object.fromEntries(pins);
}

if (process.argv[1] && resolve(process.argv[1]) === import.meta.filename) printHostPins();
