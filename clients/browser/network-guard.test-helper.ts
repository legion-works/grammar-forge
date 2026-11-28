type GuardedTransport = readonly [target: object, name: string, label: string]

export function createNetworkGuard(
    additionalTransports: readonly GuardedTransport[] = [],
    syncNamedExports?: () => void,
) {
    const attempts: string[] = []
    const installers: Array<() => void> = []
    const navigatorDescriptor = Object.getOwnPropertyDescriptor(globalThis, 'navigator')

    if (navigatorDescriptor) {
        installers.push(() => Object.defineProperty(globalThis, 'navigator', navigatorDescriptor))
    }

    function block(target: object, name: string, transport: string) {
        const original = Object.getOwnPropertyDescriptor(target, name)
        function blockedTransport() {
            attempts.push(transport)
            throw new Error(`Unexpected network request via ${transport}. Inject a transport.`)
        }
        installers.push(() => {
            Object.defineProperty(target, name, {
                configurable: true,
                writable: true,
                enumerable: original?.enumerable ?? false,
                value: blockedTransport,
            })
        })
    }

    block(globalThis, 'fetch', 'fetch')
    for (const name of ['XMLHttpRequest', 'WebSocket', 'EventSource'] as const) {
        if (typeof globalThis[name] === 'function') block(globalThis, name, name)
    }
    if (typeof globalThis.navigator?.sendBeacon === 'function') {
        block(navigator, 'sendBeacon', 'navigator.sendBeacon')
    }

    for (const transport of additionalTransports) block(...transport)
    if (syncNamedExports) installers.push(syncNamedExports)

    return {
        // Use the guard as the default so bulk mock cleanup cannot restore a live transport.
        install: () => installers.forEach((install) => install()),
        takeAttempts: () => attempts.splice(0),
    }
}
