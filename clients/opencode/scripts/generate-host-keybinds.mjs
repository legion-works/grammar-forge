import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

function sourceEntry([version, source]) {
    const keys = new Set();
    const addKeys = (encoded) => {
        for (const value of JSON.parse(encoded).split(",")) {
            const key = value.trim().toLowerCase();
            if (key && key !== "none") keys.add(key);
        }
    };
    // String form: "action": keybind("ctrl+c,ctrl+d", ...).
    for (const [, encoded] of source.matchAll(/^\s*"[^"]+":\s*keybind\(("(?:[^"\\]|\\.)*")/gm)) addKeys(encoded);
    // Object form: "prompt.paste": keybind({ key: "ctrl+v", ... }, ...).
    for (const [, encoded] of source.matchAll(/^\s*"[^"]+":\s*keybind\(\{\s*key:\s*("(?:[^"\\]|\\.)*")/gm)) addKeys(encoded);
    if (keys.size === 0) throw new Error(`No key bindings found for v${version}`);
    // The leader key is a constant, not a string literal in the binding.
    const leader = source.match(/^export const LeaderDefault = ("(?:[^"\\]|\\.)*")/m);
    if (!leader) throw new Error(`No LeaderDefault found for v${version}`);
    addKeys(leader[1]);
    return `    ${JSON.stringify(version)}: [\n${[...keys].sort().map((key) => `        ${JSON.stringify(key)},`).join("\n")}\n    ],`;
}

export function generateHostKeybinds(sources) {
    return [
        "// Generated from the public OpenCode v2.3.2, v2.4.2, and v2.4.3 keybind.ts files.",
        "// Regenerate: node scripts/generate-host-keybinds.mjs <upstream-repository>",
        "export const hostKeybinds: Readonly<Record<string, readonly string[]>> = {",
        ...sources.map(sourceEntry),
        "};",
        "",
    ].join("\n");
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
    const [upstream, mode] = process.argv.slice(2);
    if (!upstream || (mode !== undefined && mode !== "--check")) {
        throw new Error("Usage: node scripts/generate-host-keybinds.mjs <upstream-repository> [--check]");
    }
    const sources = ["2.3.2", "2.4.2", "2.4.3"].map((version) => [version, execFileSync(
        "git", ["-C", upstream, "show", `v${version}:packages/tui/src/config/keybind.ts`], { encoding: "utf8" },
    )]);
    const generated = generateHostKeybinds(sources);
    const output = new URL("../src/host-keybinds.generated.ts", import.meta.url);
    if (mode === "--check") {
        if (readFileSync(output, "utf8") !== generated) throw new Error("Host keybind fixture is out of date");
        console.log("Host keybind fixture matches OpenCode v2.3.2, v2.4.2, and v2.4.3");
    } else {
        writeFileSync(output, generated);
    }
}
