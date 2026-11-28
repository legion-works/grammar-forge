import { expect, it, vi } from 'vitest'
import { assertNoNetworkAttempts } from '../vitest.setup'

it('blocks un-injected fetch and fails the after-test check when the error is swallowed', () => {
    const mockFetch = vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', mockFetch)
    void window.fetch('guard-proof:')
    expect(mockFetch).toHaveBeenCalledOnce()
    expect(assertNoNetworkAttempts).not.toThrow()

    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    expect(() => window.fetch('guard-proof:')).toThrow('Unexpected network request via fetch')
    expect(assertNoNetworkAttempts).toThrow(/fetch/)

    expect(() => new window.XMLHttpRequest()).toThrow(
        'Unexpected network request via XMLHttpRequest',
    )
    expect(assertNoNetworkAttempts).toThrow(/XMLHttpRequest/)
    expect(() => new window.WebSocket('guard-proof:')).toThrow(
        'Unexpected network request via WebSocket',
    )
    expect(assertNoNetworkAttempts).toThrow(/WebSocket/)
})
