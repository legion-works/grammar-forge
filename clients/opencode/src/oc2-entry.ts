import { Plugin } from "@opencode/plugin/tui";
import { setupOc2, type Oc2Context } from "./oc2-setup";

export default Plugin.define({
    id: "grammarforge",
    setup(context) {
        // The host renderer accepts native nodes and accessors. The SDK lists only JSX elements.
        return setupOc2(context as typeof context & { ui: { slot: Oc2Context["ui"]["slot"] } });
    },
});
