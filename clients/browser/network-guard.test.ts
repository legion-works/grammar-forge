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
