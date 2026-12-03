import { readFileSync, realpathSync } from "node:fs";

const hostPackages = ["@opencode/plugin", "@opentui/core", "@opentui/solid", "solid-js"];

export class HostPinsError extends Error {
    name = "HostPinsError";
}

export function readInstalledVersion(name) {
    let version;
    try {
        const manifest = new URL(`../node_modules/${name}/package.json`, import.meta.url);
        version = JSON.parse(readFileSync(manifest, "utf8")).version;
    } catch {
        throw new HostPinsError(`Cannot read the installed ${name} version. Run pnpm install.`);
    }
    if (typeof version !== "string" || !version) {
        throw new HostPinsError(`The installed ${name} has no version.`);
    }
    return version;
}

export function readHostPins() {
    return Object.fromEntries(hostPackages.map((name) => [name, readInstalledVersion(name)]));
}

export function printHostPins(pins) {
    console.log(`Host pins: ${Object.entries(pins).map(([name, version]) => `${name} ${version}`).join(", ")}`);
}

if (process.argv[1] && realpathSync(process.argv[1]) === realpathSync(import.meta.filename)) {
    try {
        printHostPins(readHostPins());
    } catch (error) {
        if (!(error instanceof HostPinsError)) throw error;
        console.error(error.message);
        process.exitCode = 2;
    }
}
