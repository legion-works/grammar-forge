import { createElement, effect, insert, setProp } from "@opentui/solid";
import { createSignal, onCleanup } from "solid-js";
import type { PanelController } from "./details-panel-view";

export type BridgeState = "idle" | "checking" | "ready" | "unavailable";

export function renderStatusSlot(
    controller: PanelController,
    bridge: () => BridgeState,
    foreground: () => unknown,
    applyKey: () => string = () => "return",
) {
    const [status, setStatus] = createSignal(controller.currentStatus());
    const [view, setView] = createSignal(controller.currentView());
    onCleanup(controller.subscribeStatus(setStatus));
    onCleanup(controller.subscribe(setView));

    const node = createElement("text");
    setProp(node, "wrapMode", "none");
    setProp(node, "truncate", true);
    setProp(node, "flexShrink", 0);
    effect(() => {
        const color = foreground();
        if (color !== undefined) setProp(node, "fg", color);
    });
    insert(node, () => {
        const state = bridge();
        const text = status();
        const pinned = view();
        const suggestion = pinned?.kind === "suggestion" ? pinned : undefined;
        const hint = suggestion
            ? `${suggestion.item.isDeletion ? `delete ${suggestion.item.original}` : suggestion.item.replacement} · ${applyKey()} apply`
            : "";
        if (!text && !hint) {
            if (state === "checking") return "GrammarForge: checking…";
            if (state === "unavailable") return "GrammarForge: bridge unavailable";
            return "";
        }
        const count = suggestion ? `${suggestion.total} ${suggestion.total === 1 ? "issue" : "issues"}` : text;
        const bridgeText = state === "checking" ? "checking…" : state === "idle" ? "" : `bridge ${state}`;
        return [count, hint, bridgeText].filter(Boolean).join(" · ");
    });
    return node;
}
