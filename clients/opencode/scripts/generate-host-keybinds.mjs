import { execFileSync } from "node:child_process";
import { writeFileSync } from "node:fs";

const upstream = process.argv[2];
if (!upstream) throw new Error("Usage: node scripts/generate-host-keybinds.mjs <upstream-repository>");

const entries = ["2.3.2", "2.4.2"].map((version) => {
    const source = execFileSync("git", ["-C", upstream, "show", `v${version}:packages/tui/src/config/keybind.ts`], { encoding: "utf8" });
    const keys = new Set();
    for (const [, encoded] of source.matchAll(/^\s*"[^"]+":\s*keybind\(("(?:[^"\\]|\\.)*")/gm)) {
        for (const value of JSON.parse(encoded).split(",")) {
            const key = value.trim().toLowerCase();
            if (key && key !== "none") keys.add(key);
        }
    }
    if (keys.size === 0) throw new Error(`No key bindings found for v${version}`);
    return `    ${JSON.stringify(version)}: [\n${[...keys].sort().map((key) => `        ${JSON.stringify(key)},`).join("\n")}\n    ],`;
});

writeFileSync(new URL("../src/host-keybinds.generated.ts", import.meta.url), [
    "// Generated from the public OpenCode v2.3.2 and v2.4.2 keybind.ts files.",
    "// Regenerate: node scripts/generate-host-keybinds.mjs <upstream-repository>",
    "export const hostKeybinds: Readonly<Record<string, readonly string[]>> = {",
    ...entries,
    "};",
    "",
].join("\n"));
