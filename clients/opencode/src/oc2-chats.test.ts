import { createRoot } from "solid-js";
import { expect, it, vi } from "vitest";
import { createChatSelector } from "./oc2-chats";

vi.mock("solid-js", () => import("solid-js/dist/solid.js"));

const inRoutedChat = { parent: { id: "prompt", parent: { id: "session-pane", parent: null } } };
const inSideChat = { parent: { id: "prompt", parent: null } };

function mount(route: () => { type: string; sessionID?: string } | undefined, ...sessions: (string | undefined)[]) {
    const chats = createChatSelector(route);
    const slots = sessions.map((session) => createRoot((close) => ({ close, isActive: chats.claim(() => session) })));
    return { chats, slots, active: () => slots.map(({ isActive }) => isActive()) };
}

it("selects a single chat in each case", () => {
    for (const route of [undefined, { type: "home" }, { type: "session", sessionID: "main" }, { type: "session", sessionID: "other" }]) {
        // One chat has two slots: the card and the status.
        const { chats, active } = mount(() => route, "main", "main");
        for (const editor of [inRoutedChat, inSideChat, null]) {
            chats.follow(editor);
            expect(active()).toEqual([true, true]);
        }
    }
});

it("selects the chat of the input line and all its slots", () => {
    const { chats, active } = mount(() => ({ type: "session", sessionID: "main" }), "main", "side", "main", "side");
    chats.follow(inRoutedChat);
    expect(active()).toEqual([true, false, true, false]);
    chats.follow(inSideChat);
    expect(active()).toEqual([false, true, false, true]);
});

it("selects the first chat again when the side chat closes", () => {
    const { chats, slots } = mount(() => ({ type: "session", sessionID: "main" }), "main", "side");
    chats.follow(inSideChat);
    expect(slots[0]?.isActive()).toBe(false);
    slots[1]?.close();
    expect(slots[0]?.isActive()).toBe(true);
});

it("selects the start page while the slots of a chat are open", () => {
    const { chats, active } = mount(() => ({ type: "home" }), undefined, "main");
    chats.follow(inSideChat);
    expect(active()).toEqual([true, false]);
});

it("selects all chats if the route does not identify one of them", () => {
    for (const route of [undefined, { type: "session" }, { type: "session", sessionID: "other" }]) {
        const { chats, active } = mount(() => route, "main", "side");
        for (const editor of [inRoutedChat, inSideChat]) {
            chats.follow(editor);
            expect(active()).toEqual([true, true]);
        }
    }
});
