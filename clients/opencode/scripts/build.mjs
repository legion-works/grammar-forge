import { mkdir, writeFile } from "node:fs/promises";
import { resolve } from "node:path";
import { build } from "esbuild";
import { printHostPins } from "./host-pins.mjs";

const builtAgainst = printHostPins();
const root = resolve(import.meta.dirname, "..");
const dist = resolve(root, "dist");
await mkdir(dist, { recursive: true });
await build({
  absWorkingDir: root,
  entryPoints: ["src/oc2-entry.ts"],
  outfile: "dist/index.ts",
  bundle: true,
  format: "esm",
  platform: "node",
  target: "es2022",
  external: ["@opencode/plugin", "@opentui/*", "solid-js"],
});

// OpenCode looks for a root tui file in an unnamed local package.
await writeFile(resolve(dist, "tui.ts"), 'export { default } from "./index.ts";\n');
await writeFile(resolve(dist, "package.json"), JSON.stringify({
  type: "module",
  exports: { ".": "./index.ts" },
  builtAgainst,
}, null, 2) + "\n");
console.log("Built OpenCode 2 plugin in dist/ (entry: tui.ts)");
