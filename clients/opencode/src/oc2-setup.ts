import type { Plugin } from "@opencode/plugin/tui";
import type { BaseRenderable } from "@opentui/core";
import type { JSX } from "@opentui/solid";
import { catchError, createSignal, type Accessor } from "solid-js";
import { isLocalBridgeUrl } from "@/api/url";
import { createComposerAdapter } from "./composer-adapter";
import { logDebug } from "./debug";
import { composerHotkeyDefaults } from "./hotkey-defaults";
import { hostKeybinds } from "./host-keybinds.generated";
import { createDetailsPanelController } from "./details-panel-view";
import { renderCardSlot, type CardTheme } from "./oc2-card";
import { createChatSelector } from "./oc2-chats";
import { renderStatusSlot, type BridgeState } from "./oc2-status";
import type { TuiApi } from "./opencode-types";
import { resolveSettings, startOrchestrator } from "./orchestrator";
import testedHostVersions from "./tested-host-versions.json";

type ToastVariant = "info" | "success" | "warning" | "error";
type SdkSlotClaim = Parameters<Plugin.Context["ui"]["slot"]>[0];
type SlotOutput = {
    "prompt.footer.status": BaseRenderable | null;
    "session.composer.top": Accessor<JSX.Element> | null;
    "home.footer": Accessor<JSX.Element> | null;
};
type SdkAppendSlotClaim<Path extends keyof SlotOutput> = Extract<SdkSlotClaim, { readonly append: Path }>;
type SlotClaim = {
    [Path in keyof SlotOutput]: Omit<SdkAppendSlotClaim<Path>, "render"> & {
        render: (...input: Parameters<SdkAppendSlotClaim<Path>["render"]>) => SlotOutput[Path];
    };
}[keyof SlotOutput];
type HostLayer = {
    priority?: number;
    enabled?: () => boolean;
    commands: Array<{ title?: string; bind: string; run: () => void | false }>;
};

export interface Oc2Context {
    app: { version: string };
    options: unknown;
    renderer: unknown;
    theme?: CardTheme;
    keymap: { layer(factory: () => HostLayer): void };
    ui: {
        toast: { show(options: { message: string; variant: ToastVariant }): void };
        slot(claim: SlotClaim): () => void;
        router?: { current(): { type: string; sessionID?: string } };
    };
}

// Versions with a live test of the composer route. Other versions attach with a
// warning: the capability probe in composer-adapter.ts refuses a changed API.
const testedVersions = new Set(testedHostVersions);
const newestTestedVersion = testedHostVersions.at(-1) ?? "";
const defaultBridge = "http://127.0.0.1:8000";
const hotkeyFields = Object.keys(composerHotkeyDefaults);

function supportsDirectFetch(): boolean {
    const version = process.versions.bun?.match(/^(\d+)\.(\d+)\.(\d+)$/);
    if (!version) return false;
    const [, major = 0, minor = 0, patch = 0] = version.map(Number);
    return major > 1 || major === 1 && (minor > 4 || minor === 4 && patch >= 3);
}

function normalizeKeybind(binding: string): string {
    const parts = binding.split("+");
    const key = parts.pop();
    return [...new Set(parts.map((modifier) => modifier === "meta" ? "alt" : modifier))]
        .sort().concat(key === "enter" ? "return" : key === "esc" ? "escape" : key ?? "").join("+");
}

function bridgeUrl(value: unknown): string {
    if (typeof value === "string") {
        try {
            const url = new URL(value);
            if ((url.protocol === "https:" || url.protocol === "http:") &&
                !url.username && !url.password && !url.search && !url.hash) {
                return url.href.replace(/\/+$/, "");
            }
        } catch { /* Use the default for an invalid URL. */ }
    }
    return defaultBridge;
}

function proxyBypassesBridge(url: URL): boolean {
    const env = process.env;
    if (!Object.keys(env).some((key) => /^(https?|all)_proxy$/i.test(key) && Boolean(env[key]))) return true;
    // Bun uses lowercase no_proxy in preference to uppercase NO_PROXY.
    const bypass = (env.no_proxy ?? env.NO_PROXY ?? "").trim().toLowerCase();
    const host = url.hostname.toLowerCase();
    const address = `${host}:${url.port || (url.protocol === "https:" ? "443" : "80")}`;
    return bypass === "*" || bypass.split(",").some((entry) => {
        const rule = entry.trim();
        return rule === host || rule === address;
    });
}

export function resolveOc2Options(options: unknown, version?: string) {
    const raw = options && typeof options === "object" && !Array.isArray(options)
        ? options as Record<string, unknown> : {};
    const delay = raw.realtimeDelayMs;
    const valid: Record<string, unknown> = {
        bridgeUrl: bridgeUrl(raw.bridgeUrl),
        allowRemoteBridge: raw.allowRemoteBridge === true,
        advisorySuggestions: raw.advisorySuggestions === true,
        realtimeDelayMs: typeof delay === "number" && Number.isSafeInteger(delay) && delay >= 0 && delay <= 2_147_483_647
            ? delay : undefined,
    };
    // An untested host has no keymap fixture, so check against the newest one.
    const keymapVersion = version && Object.hasOwn(hostKeybinds, version) ? version : newestTestedVersion;
    const reserved = new Set(hostKeybinds[keymapVersion]?.map(normalizeKeybind));
    for (const key of hotkeyFields) {
        const value = raw[key];
        if (typeof value !== "string") continue;
        const binding = value.trim().toLowerCase();
        if (/^(?:shift\+)*(?:ctrl|alt|meta|super)\+(?:(?:ctrl|alt|shift|meta|super)\+)*[^\p{Cc}\s+,]+$/u.test(binding)) {
            if (reserved.has(normalizeKeybind(binding))) {
                console.warn(`GrammarForge: ${key} conflicts with an OpenCode ${version} key. Using the default.`);
            } else {
                valid[key] = binding;
            }
        }
    }
    return resolveSettings(valid);
}

export function setupOc2(context: Oc2Context): (() => void) | undefined {
    const disposers = new Set<() => void>();
    let stopped = false;
    const cleanup = () => {
        if (stopped) return;
        stopped = true;
        for (const dispose of [...disposers].reverse()) {
            try { dispose(); } catch { logDebug("OC2 cleanup failed"); }
        }
        disposers.clear();
    };
    const stopWithToast = (reason: string) => {
        if (stopped) return;
        cleanup();
        try { context.ui.toast.show({ message: `GrammarForge disabled: ${reason}`, variant: "warning" }); }
        catch { logDebug("OC2 warning toast failed"); }
    };
    try {
        const settings = resolveOc2Options(context.options, context.app.version);
        const tested = testedVersions.has(context.app.version);
        logDebug("OC2 host version", { version: context.app.version, tested });
        if (!tested) {
            try { context.ui.toast.show({ message: `GrammarForge: untested OpenCode ${context.app.version}`, variant: "warning" }); }
            catch { logDebug("OC2 version toast failed"); }
        }
        if (!settings.allowRemoteBridge && !isLocalBridgeUrl(settings.bridgeUrl, "loopback")) {
            stopWithToast("the bridge URL must be loopback unless allowRemoteBridge is true");
            return;
        }
        if (!supportsDirectFetch()) {
            stopWithToast("direct bridge requests require Bun 1.4.3 or later");
            return;
        }
        const endpoint = new URL(settings.bridgeUrl);
        const proxyWarning = `add ${endpoint.hostname} to NO_PROXY (or no_proxy if set) to bypass the proxy`;
        if (!proxyBypassesBridge(endpoint)) {
            stopWithToast(proxyWarning);
            return;
        }

        const chats = createChatSelector(() => context.ui.router?.current());
        const adapter = createComposerAdapter(context.renderer, stopWithToast, chats.follow);
        if (stopped) return;
        disposers.add(adapter.dispose);
        const controller = createDetailsPanelController();
        disposers.add(controller.dispose);
        const [bridge, setBridge] = createSignal<BridgeState>("idle");

        const api: TuiApi = {
            prompt: adapter.prompt,
            theme: { syntax: adapter.syntax },
            lifecycle: { onDispose: (dispose) => {
                disposers.add(dispose);
                return () => { disposers.delete(dispose); };
            } },
            ui: { toast: ({ message, variant }) => {
                context.ui.toast.show({
                    message, variant: variant === "success" || variant === "warning" || variant === "error" ? variant : "info",
                });
            } },
            keymap: { registerLayer(layer) {
                const enabled = () => !stopped && active && Boolean(adapter.prompt.ref()) && (layer.enabled?.() ?? true);
                const commands = (layer.commands ?? []).flatMap(({ name, title, run }) => {
                    if (name.startsWith("grammarforge.rephrase") || name.startsWith("grammarforge.completion")) return [];
                    const bind = layer.bindings?.find(({ cmd }) => cmd === name)?.key;
                    if (!bind) return [];
                    return [{
                        // Named commands can use host overrides that capture typing keys.
                        title, bind,
                        run(): void | false {
                            try {
                                if (!enabled()) return false;
                                logDebug("OC2 hotkey", { command: name, binding: bind });
                                if (run() === false) return false;
                            } catch {
                                stopWithToast("a key handler failed");
                                return false;
                            }
                        },
                    }];
                });
                if (commands.length === 0) return () => undefined;
                let active = true;
                // OpenCode owns removal. Disable immediately if this adapter stops first.
                context.keymap.layer(() => ({ priority: layer.priority, enabled, commands }));
                return () => { active = false; };
            } },
        };
        disposers.add(startOrchestrator(api, { ...settings, completionEnabled: false }, {
            panelRenderer: () => controller,
            onBridgeState: setBridge,
            // A loopback endpoint must not redirect a prompt to a different host.
            fetch: (url, init) => {
                if (!proxyBypassesBridge(endpoint)) {
                    stopWithToast(proxyWarning);
                    throw new Error("Bridge request blocked by proxy settings");
                }
                const direct: RequestInit & { proxy: false } = { ...init, redirect: "error", proxy: false };
                return fetch(url, direct);
            },
        }));
        const onStatusError = () => queueMicrotask(() => stopWithToast("the status slot failed"));
        disposers.add(context.ui.slot({
            append: "prompt.footer.status",
            render: (input) => {
                if (stopped || input.mode !== "normal") return null;
                return catchError(() => renderStatusSlot(
                    controller, bridge, () => context.theme?.text.muted, settings.applyPinnedHotkey,
                    chats.claim(() => input.sessionID),
                ), onStatusError) ?? null;
            },
        }));
        const renderCard = (readSession: () => string | undefined) => {
            if (stopped) return null;
            return catchError(
                () => {
                    const isActive = chats.claim(readSession);
                    return renderCardSlot(controller, () => context.theme, () => isActive() && Boolean(adapter.prompt.ref()));
                },
                () => queueMicrotask(() => stopWithToast("the suggestion card failed")),
            ) ?? null;
        };
        disposers.add(context.ui.slot({ append: "session.composer.top", render: (input) => renderCard(() => input.sessionID) }));
        disposers.add(context.ui.slot({ append: "home.footer", render: () => renderCard(() => undefined) }));
        logDebug("OC2 plugin ready", { version: context.app.version });
        return cleanup;
    } catch {
        stopWithToast("setup failed");
        return;
    }
}
