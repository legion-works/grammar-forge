import { defineConfig } from "vitest/config";
import { resolve } from "node:path";

export default defineConfig({
    resolve: {
        alias: { "@": resolve(import.meta.dirname, "../browser/src") },
    },
    test: { environment: "node", setupFiles: ["./vitest.setup.ts"] },
});
