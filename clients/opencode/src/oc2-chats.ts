import { createSignal, onCleanup } from "solid-js";

type HostNode = { readonly id?: unknown; readonly parent?: HostNode | null };
type Route = { readonly type: string; readonly sessionID?: string };
type ReadSession = () => string | undefined;

// The host box that holds the chat of the route. A docked side chat is not in this box.
const routedChatBox = "session-pane";

function isInRoutedChat(editor: unknown): boolean {
    for (let node = editor as HostNode | null | undefined; node; node = node.parent) {
        if (node.id === routedChatBox) return true;
    }
    return false;
}

/**
 * OpenCode 2.7.0 can show two chats at the same time. Each chat has its own input line and its own slots, but the
 * plugin follows only one input line. The other chat must not show its suggestions.
 */
export function createChatSelector(route: () => Route | undefined) {
    const [chats, setChats] = createSignal<readonly ReadSession[]>([]);
    const [routed, setRouted] = createSignal(true);
    return {
        follow(editor: unknown): void {
            setRouted(route()?.type !== "session" || isInRoutedChat(editor));
        },
        /** Call this function while a slot renders. The result is true if the plugin follows the input line of its chat. */
        claim(readSession: ReadSession): () => boolean {
            setChats((all) => [...all, readSession]);
            onCleanup(() => { setChats((all) => all.filter((read) => read !== readSession)); });
            return () => {
                const open = new Set(chats().map((read) => read()));
                const session = route()?.sessionID;
                // Two cards are better than no card: without a chat of the route, select all chats.
                return open.size < 2 || !open.has(session) || routed() === (readSession() === session);
            };
        },
    };
}
