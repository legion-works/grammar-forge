import type { Color } from "@opentui/core";
import { createMemo, createSignal, For, onCleanup } from "solid-js";
import { advisoryCardLines, type PanelController } from "./details-panel-view";
import { composerHotkeyDefaults } from "./hotkey-defaults";

export interface CardTheme {
    text: { base?: Color; muted: Color; feedback?: { error?: { base: Color }; success?: { base: Color } } };
    border?: { base: Color };
    hue?: { accent?: { 500?: Color } };
}

export function renderCardSlot(controller: PanelController, readTheme: () => CardTheme | undefined, isFocused = () => true) {
    const [view, setView] = createSignal(controller.currentView());
    onCleanup(controller.subscribe(setView));

    return createMemo(() => {
        const pinned = view();
        if (pinned?.kind !== "suggestion" || !isFocused()) return null;
        const theme = readTheme();
        const { item, total } = pinned;
        if (pinned.advisory) {
            const lines = advisoryCardLines(pinned);
            return (
                <box width="100%" height={lines.length + 2} flexShrink={0} flexDirection="column"
                    border={["top", "left", "right"]} borderColor={theme?.border?.base}>
                    <text fg={theme?.text.base} wrapMode="none" truncate height={1} flexShrink={0}>{item.original}</text>
                    <For each={lines}>{(line) =>
                        <text fg={theme?.text.muted} wrapMode="none" truncate height={1} flexShrink={0}>{line}</text>
                    }</For>
                </box>
            );
        }
        const replacement = item.isDeletion ? "(delete)" : item.replacement;
        const cycle = total > 1 ? `${pinned.cycleNextKey}/${pinned.cyclePrevKey} ` : "";
        const apply = pinned.applyKey ?? composerHotkeyDefaults.applyPinnedHotkey;
        const ignore = pinned.ignoreKey ?? composerHotkeyDefaults.ignorePinnedHotkey;
        const originalColor = theme?.text.feedback?.error?.base ?? theme?.text.base;
        const replacementColor = theme?.text.feedback?.success?.base ?? theme?.hue?.accent?.[500] ?? theme?.text.base;

        return (
            <box width="100%" height={item.message ? 4 : 3} flexShrink={0} flexDirection="column"
                border={["top", "left", "right"]} borderColor={theme?.border?.base}>
                <text fg={theme?.text.base} wrapMode="none" truncate height={1} flexShrink={0}>
                    <span style={{ fg: originalColor }}>{item.original}</span>
                    {" → "}
                    <span style={{ fg: replacementColor }}>{replacement}</span>
                </text>
                {item.message ? <text fg={theme?.text.muted} wrapMode="none" truncate height={1} flexShrink={0}>{item.message}</text> : null}
                <text fg={theme?.text.muted} wrapMode="none" truncate height={1} flexShrink={0}>
                    {`${apply} apply · ${ignore} ignore · ${cycle}alternatives (${total})`}
                </text>
            </box>
        );
    });
}
