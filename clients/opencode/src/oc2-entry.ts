import { Plugin } from "@opencode/plugin/tui";
import { setupOc2 } from "./oc2-setup";

export default Plugin.define({
    id: "grammarforge",
    setup(context) {
        return setupOc2(context);
    },
});
