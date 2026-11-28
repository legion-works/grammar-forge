import http from 'node:http'
import https from 'node:https'
import { createRequire, syncBuiltinESMExports } from 'node:module'
import net from 'node:net'
import { afterAll, afterEach, beforeEach, expect } from 'vitest'
import { createNetworkGuard } from './network-guard.test-helper'

const setupRequire = createRequire(import.meta.url)
const jsdomRequire = createRequire(setupRequire.resolve('jsdom'))
const undici = jsdomRequire('undici') as object
const networkGuard = createNetworkGuard(
    [
        [http, 'request', 'node:http.request'],
        [http, 'get', 'node:http.get'],
        [https, 'request', 'node:https.request'],
        [https, 'get', 'node:https.get'],
        [net, 'connect', 'node:net.connect'],
        [net, 'createConnection', 'node:net.createConnection'],
        [net.Socket.prototype, 'connect', 'node:net.Socket.connect'],
        ...['fetch', 'request', 'stream', 'pipeline', 'connect', 'upgrade'].map(
            (name) => [undici, name, `undici.${name}`] as const,
        ),
    ],
    syncBuiltinESMExports,
)
networkGuard.install()

beforeEach(networkGuard.install)

export const takeNetworkAttempts = networkGuard.takeAttempts

export function assertNoNetworkAttempts() {
    expect(takeNetworkAttempts(), 'Inject a transport for each network request.').toEqual([])
}

afterEach(assertNoNetworkAttempts)

afterAll(assertNoNetworkAttempts)
