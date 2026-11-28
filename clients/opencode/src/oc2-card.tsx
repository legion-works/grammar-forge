import type { Color } from "@opentui/core";
import { createMemo, createSignal, onCleanup } from "solid-js";
import type { PanelController } from "./details-panel-view";
import { composerHotkeyDefaults } from "./hotkey-defaults";

export interface CardTheme {
    text: { base?: Color; muted: Color };
    border?: { base: Color };
}

export function renderCardSlot(controller: PanelController, visible: () => boolean, readTheme: () => CardTheme | undefined) {
    const [view, setView] = createSignal(controller.currentView());
    onCleanup(controller.subscribe(setView));

    return createMemo(() => {
        if (!visible()) return null;
        const pinned = view();
        if (pinned?.kind !== "suggestion") return null;
        const theme = readTheme();
        const { item, index, total } = pinned;
        const replacement = item.isDeletion ? "(delete)" : item.replacement;
        const alternatives = `${index + 1}/${total} ${total === 1 ? "alternative" : "alternatives"}`;
        const cycle = total > 1 ? ` · ${pinned.cycleNextKey} next · ${pinned.cyclePrevKey} previous` : "";
        const apply = pinned.applyKey ?? composerHotkeyDefaults.applyPinnedHotkey;
        const ignore = pinned.ignoreKey ?? composerHotkeyDefaults.ignorePinnedHotkey;

        return (
            <box border borderColor={theme?.border?.base} flexDirection="column" flexShrink={1} minWidth={0} maxWidth="50%">
                <text fg={theme?.text.base ?? theme?.text.muted}>{`${item.original} → ${replacement}`}</text>
                {item.message ? <text fg={theme?.text.muted}>{item.message}</text> : null}
                <text fg={theme?.text.muted}>{alternatives + cycle}</text>
                <text fg={theme?.text.muted}>{`${apply} apply · ${ignore} ignore`}</text>
            </box>
        );
    });
}
