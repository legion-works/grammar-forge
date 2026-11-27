declare module "@opencode/plugin/tui" {
    export namespace Plugin {
        export function define(definition: {
            id: string;
            setup(context: import("./oc2-setup").Oc2Context): (() => void) | undefined;
        }): typeof definition;
    }
}

declare module "solid-js/dist/solid.js" {
    export * from "solid-js";
}
