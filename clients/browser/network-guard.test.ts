import http, { request as httpRequest } from 'node:http'
import https, { request as httpsRequest } from 'node:https'
import net, { connect as netConnect } from 'node:net'
import { createRequire } from 'node:module'
import { pathToFileURL } from 'node:url'
import { expect, it, vi } from 'vitest'
import { assertNoNetworkAttempts } from './vitest.setup'

it('blocks un-injected fetch and fails the after-test check when the error is swallowed', () => {
    expect('browser' in globalThis).toBe(true)
    const mockFetch = vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', mockFetch)
    void fetch('guard-proof:')
    expect(mockFetch).toHaveBeenCalledOnce()
    expect(assertNoNetworkAttempts).not.toThrow()

    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    expect(() => fetch('guard-proof:')).toThrow('Unexpected network request via fetch')
    expect(assertNoNetworkAttempts).toThrow(/fetch/)
})

it.each([
    ['node:http.request', () => httpRequest('guard-proof:')],
    ['node:http.get', () => http.get('guard-proof:')],
    ['node:https.request', () => httpsRequest('guard-proof:')],
    ['node:https.get', () => https.get('guard-proof:')],
    ['node:net.connect', () => netConnect({ port: -1 })],
    ['node:net.createConnection', () => net.createConnection({ port: -1 })],
    ['node:net.Socket.connect', () => new net.Socket().connect({ port: -1 })],
] as const)('blocks %s and records the attempt', (transport, attempt) => {
    expect(attempt).toThrow(`Unexpected network request via ${transport}. Inject a transport.`)
    expect(assertNoNetworkAttempts).toThrow(transport)
})

it('blocks an imported undici request and records the attempt', async () => {
    const localRequire = createRequire(import.meta.url)
    const jsdomRequire = createRequire(localRequire.resolve('jsdom'))
    const undiciUrl = pathToFileURL(jsdomRequire.resolve('undici')).href
    const { request } = (await import(undiciUrl)) as { request(url: string): unknown }
    expect(() => request('guard-proof:')).toThrow(
        'Unexpected network request via undici.request. Inject a transport.',
    )
    expect(assertNoNetworkAttempts).toThrow('undici.request')
})
