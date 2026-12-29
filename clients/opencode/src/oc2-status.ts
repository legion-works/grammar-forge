import { formatIssueCounts } from "@/lib/issue-counts";
import { createElement, effect, insert, setProp } from "@opentui/solid";
import { createSignal, onCleanup } from "solid-js";
import type { PanelController } from "./details-panel-view";

export type BridgeState = "idle" | "checking" | "ready" | "unavailable" | "unchecked";

export function renderStatusSlot(
    controller: PanelController,
    bridge: () => BridgeState,
    foreground: () => unknown,
    applyKey: string,
    isActive = () => true,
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
        if (!isActive()) return "";
        const state = bridge();
        const text = status();
        const pinned = view();
        const suggestion = pinned?.kind === "suggestion" ? pinned : undefined;
        const advisory = suggestion?.advisory;
        const candidate = advisory?.selectedIndex === undefined ? undefined : advisory.candidates[advisory.selectedIndex];
        const hint = advisory
            ? candidate === undefined ? "" : `${candidate} · ${applyKey} apply`
            : suggestion
            ? `${suggestion.item.isDeletion ? `delete ${suggestion.item.original}` : suggestion.item.replacement} · ${applyKey} apply`
            : "";
        if (!text && !hint) {
            if (state === "checking") return "GrammarForge: checking…";
            if (state === "unavailable") return "GrammarForge: bridge unavailable";
            if (state === "unchecked") return "GrammarForge: text not checked";
            return "";
        }
        const count = suggestion ? formatIssueCounts(suggestion.total, suggestion.fixCount, { short: true }) : text;
        const bridgeText = state === "checking" ? "checking…" : state === "unchecked" ? "text not checked" : state === "idle" ? "" : `bridge ${state}`;
        return [count, hint, bridgeText].filter(Boolean).join(" · ");
    });
    return node;
}
