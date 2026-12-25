/** The bridge, or a proxy in front of it, answered with an error status. */
export class BridgeStatusError extends Error {
    constructor(
        path: string,
        readonly status: number,
    ) {
        super(`bridge ${path} ${status}`)
    }
}

/** The bridge answers but refuses this text. Other 4xx codes can come from a
 *  different server on the port or from a proxy. */
export function isTextRefused(error: unknown): boolean {
    return error instanceof BridgeStatusError && [400, 413, 422].includes(error.status)
}
