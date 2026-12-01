import { readFileSync } from "node:fs";
import { expect, test } from "vitest";
import { generateHostKeybinds } from "./generate-host-keybinds.mjs";

test("generates deterministic bindings from string, object, and leader forms", () => {
    const source = readFileSync(new URL("./fixtures/host-keybinds.ts.txt", import.meta.url), "utf8");
    expect(generateHostKeybinds([["2.4.2", source]])).toContain(`    "2.4.2": [
        "<leader>g",
        "ctrl+c",
        "ctrl+d",
        "ctrl+v",
        "ctrl+x",
    ],`);
});

test("refuses source with a leader but no parseable binding", () => {
    expect(() => generateHostKeybinds([["2.4.2", 'export const LeaderDefault = "ctrl+x"']]))
        .toThrow("No key bindings found for v2.4.2");
});

test("reports the versions used to generate the fixture", () => {
    const source = readFileSync(new URL("./fixtures/host-keybinds.ts.txt", import.meta.url), "utf8");
    const [provenance] = generateHostKeybinds([["2.4.2", source]]).split("\n");
    expect(provenance).toBe("// Generated from the public OpenCode v2.4.2 keybind.ts files.");
});
