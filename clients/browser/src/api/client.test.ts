import { afterEach, describe, expect, it, vi } from 'vitest'
import { BridgeClient } from '@/api/client'
import { createSignalQueue } from '@/signal/queue'

afterEach(() => vi.restoreAllMocks())

describe('BridgeClient.correct', () => {
    it.each(['browser', 'vencord', 'opencode'])('keeps %s legacy and advisory requests separate in flight', async (source) => {
        const transport = vi.fn<typeof fetch>().mockImplementation(async () => Response.json({
            original: 'teh', suggestions: [], score: 100,
        }))
        const client = new BridgeClient('http://localhost', false, transport)
        await Promise.all([
            client.correct({ text: 'teh', source }),
            client.correct({ text: 'teh', source, advisory: true }),
        ])
        expect(transport.mock.calls.map(([, init]) => init?.body)).toEqual([
            `{"text":"teh","source":"${source}"}`,
            `{"text":"teh","source":"${source}","advisory":true}`,
        ])
    })

    it('uses an injected transport instead of global fetch', async () => {
        const globalFetch = vi.fn<typeof fetch>()
        vi.stubGlobal('fetch', globalFetch)
        const transport = vi.fn<typeof fetch>().mockResolvedValue(
            new Response(JSON.stringify({ original: 'teh', suggestions: [], score: 100 }), {
                status: 200,
                headers: { 'content-type': 'application/json' },
            }),
        )
        const client = new BridgeClient('http://localhost:8000', true, transport)

        await client.correct({ text: 'teh', source: 'browser' })

        expect(transport).toHaveBeenCalledOnce()
        expect(transport.mock.calls[0]![0]).toBe('http://localhost:8000/correct')
        expect(globalFetch).not.toHaveBeenCalled()
    })

    it('POSTs /correct and returns parsed suggestions', async () => {
        const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(
            new Response(
                JSON.stringify({
                    original: 'teh',
                    suggestions: [
                        {
                            span: { start: 0, end: 3 },
                            replacement: 'the',
                            model: 'harper',
                            category: 'spelling',
                        },
                    ],
                    score: 90,
                }),
                { status: 200, headers: { 'content-type': 'application/json' } },
            ),
        )
        vi.stubGlobal('fetch', fetchMock)
        const c = new BridgeClient('http://localhost:8000', true)
        const res = await c.correct({ text: 'teh', source: 'browser' })
        expect(res.suggestions[0]!.category).toBe('spelling')
        expect(fetchMock).toHaveBeenCalledOnce()
    })
    it('refuses a non-local URL when allowRemote is false', async () => {
        const c = new BridgeClient('http://evil.com', false)
        await expect(c.correct({ text: 'x', source: 'browser' })).rejects.toThrow(/local/i)
    })
    it('deduplicates identical concurrent /correct calls into one fetch', async () => {
        let resolveFetch: ((v: Response) => void) | undefined
        const fetchMock = vi.fn<typeof fetch>().mockImplementation(
            () =>
                new Promise<Response>((res) => {
                    resolveFetch = res
                }),
        )
        vi.stubGlobal('fetch', fetchMock)
        const c = new BridgeClient('http://localhost:8000', true)
        const a = c.correct({ text: 'teh', source: 'browser' })
        const b = c.correct({ text: 'teh', source: 'browser' })
        expect(fetchMock).toHaveBeenCalledOnce()
        const body = JSON.stringify({
            original: 'teh',
            suggestions: [],
            score: 100,
        })
        resolveFetch!(
            new Response(body, { status: 200, headers: { 'content-type': 'application/json' } }),
        )
        const [ra, rb] = await Promise.all([a, b])
        expect(ra).toEqual(rb)
        expect(fetchMock).toHaveBeenCalledOnce()
        // after resolution, a new identical call issues a fresh fetch
        vi.stubGlobal(
            'fetch',
            vi.fn<typeof fetch>().mockResolvedValue(
                new Response(body, {
                    status: 200,
                    headers: { 'content-type': 'application/json' },
                }),
            ),
        )
        await c.correct({ text: 'teh', source: 'browser' })
        expect((fetch as unknown as ReturnType<typeof vi.fn>).mock.calls.length).toBe(1)
    })

    it('keeps concurrent corrections from different sources separate', async () => {
        const transport = vi
            .fn<typeof fetch>()
            .mockImplementation(async () =>
                Response.json({ original: 'teh', suggestions: [], score: 100 }),
            )
        const client = new BridgeClient('http://localhost:8000', false, transport)
        const browser = { text: 'teh', source: 'browser' }
        const vencord = { text: 'teh', source: 'vencord' }

        await Promise.all([client.correct(browser), client.correct(vencord)])

        expect(transport.mock.calls.map(([, init]) => init?.body)).toEqual([
            JSON.stringify(browser),
            JSON.stringify(vencord),
        ])
    })
})

describe.each([
    {
        label: 'accepted choice includes the replacement',
        event: { id: 9, action: 'accepted', source: 'browser', replacement: 'spring' },
        body: '{"id":9,"signal":"accepted","replacement":"spring"}',
    },
    {
        label: 'rejected event omits the replacement',
        event: { id: 9, action: 'rejected', source: 'browser', replacement: 'spring' },
        body: '{"id":9,"signal":"rejected"}',
    },
    {
        label: 'ignored event omits the replacement',
        event: { id: 9, action: 'ignored', source: 'browser', replacement: 'spring' },
        body: '{"id":9,"signal":"ignored"}',
    },
    {
        label: 'legacy accepted edit without a replacement keeps the pre-advisory bytes',
        event: { id: 7, action: 'accepted', category: 'grammar', source: 'browser' },
        body: '{"id":7,"signal":"accepted"}',
    },
] as const)('Signal wire body: $label', ({ event, body }) => {
    it('posts the exact JSON through BridgeClient.signal', async () => {
        const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 204 }))
        const client = new BridgeClient('', true, fetchMock)

        await client.signal([event])

        expect(fetchMock).toHaveBeenCalledExactlyOnceWith(
            '/signal',
            expect.objectContaining({ method: 'POST', body }),
        )
    })

    it('posts the exact JSON through keepalive fetch on unload', () => {
        const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 204 }))
        const client = new BridgeClient('', true, fetchMock)

        client.signalOnUnload([event])

        expect(fetchMock).toHaveBeenCalledExactlyOnceWith(
            '/signal',
            expect.objectContaining({ method: 'POST', body, keepalive: true }),
        )
    })

    it('sends the exact JSON Blob through sendBeacon on unload', async () => {
        const beacon = vi.fn<(url: string, data: Blob) => boolean>().mockReturnValue(true)
        const fetchMock = vi.fn<typeof fetch>()
        vi.stubGlobal('navigator', { ...navigator, sendBeacon: beacon })
        vi.stubGlobal('fetch', fetchMock)
        const client = new BridgeClient('', true)

        try {
            client.signalOnUnload([event])

            expect(beacon).toHaveBeenCalledExactlyOnceWith('/signal', expect.any(Blob))
            const [, payload] = beacon.mock.calls[0]!
            expect(payload.type).toBe('application/json')
            expect(await payload.text()).toBe(body)
            expect(fetchMock).not.toHaveBeenCalled()
        } finally {
            vi.unstubAllGlobals()
        }
    })
})

describe('BridgeClient.signal', () => {
    it('keeps a signal queue flush pending until all signal posts finish', async () => {
        let resolveFirst!: (response: Response) => void
        let resolveLast!: (response: Response) => void
        const first = new Promise<Response>((resolve) => {
            resolveFirst = resolve
        })
        const last = new Promise<Response>((resolve) => {
            resolveLast = resolve
        })
        const transport = vi.fn<typeof fetch>().mockReturnValueOnce(first).mockReturnValueOnce(last)
        const client = new BridgeClient('http://localhost', false, transport)
        const queue = createSignalQueue({ send: (events) => client.signal(events) })
        queue.enqueue({ id: 1, action: 'accepted', source: 'browser' })
        queue.enqueue({ id: 2, action: 'ignored', source: 'browser' })

        const finished = vi.fn<() => void>()
        const flush = queue.flush().then(finished)
        try {
            expect(transport).toHaveBeenCalledTimes(1)
            resolveFirst(new Response(null, { status: 204 }))
            await new Promise<void>((resolve) => setTimeout(resolve, 0))
            expect(transport).toHaveBeenCalledTimes(2)
            expect(finished).not.toHaveBeenCalled()
        } finally {
            resolveFirst(new Response(null, { status: 204 }))
            resolveLast(new Response(null, { status: 204 }))
            await flush
        }
        expect(finished).toHaveBeenCalledOnce()
    })

    it('POSTs one {id, signal} per attributable event (action -> signal)', async () => {
        const bodies: unknown[] = []
        const fetchMock = vi.fn<typeof fetch>().mockImplementation((_url, init) => {
            bodies.push(JSON.parse(String(init?.body)))
            return Promise.resolve(new Response(null, { status: 204 }))
        })
        vi.stubGlobal('fetch', fetchMock)
        const c = new BridgeClient('http://localhost:8000', true)
        await c.signal([
            { id: 7, action: 'accepted', category: 'grammar', source: 'browser' },
            { id: 9, action: 'ignored', source: 'browser' },
        ])
        expect(fetchMock).toHaveBeenCalledTimes(2)
        expect(bodies).toContainEqual({ id: 7, signal: 'accepted' })
        expect(bodies).toContainEqual({ id: 9, signal: 'ignored' })
    })
    it('drops events without a correction id (unattributable -> no POST)', async () => {
        const fetchMock = vi
            .fn<typeof fetch>()
            .mockResolvedValue(new Response(null, { status: 204 }))
        vi.stubGlobal('fetch', fetchMock)
        const c = new BridgeClient('http://localhost:8000', true)
        await c.signal([{ action: 'accepted', source: 'browser' }])
        expect(fetchMock).not.toHaveBeenCalled()
    })
})

describe('BridgeClient.signal after an outage', () => {
    const events = [1, 2, 3].map((id) => ({ id, action: 'accepted' as const, source: 'browser' }))

    it('stops at the first failure of the connection', async () => {
        const transport = vi.fn<typeof fetch>().mockRejectedValue(new TypeError('Failed to fetch'))
        const client = new BridgeClient('http://localhost', false, transport)
        await expect(client.signal(events)).rejects.toThrow('Failed to fetch')
        expect(transport).toHaveBeenCalledOnce()
    })
    it('drops an event that the bridge refuses and sends the rest', async () => {
        const transport = vi
            .fn<typeof fetch>()
            .mockResolvedValueOnce(new Response('{}', { status: 400 }))
            .mockImplementation(async () => new Response(null, { status: 204 }))
        const client = new BridgeClient('http://localhost', false, transport)
        await expect(client.signal(events)).resolves.toBeUndefined()
        expect(transport).toHaveBeenCalledTimes(3)
    })
})

describe('BridgeClient.signalOnUnload (P0-2)', () => {
    it('uses the injected transport with keepalive instead of page-origin sendBeacon', () => {
        const beacon = vi.fn<(url: string, data?: BodyInit) => boolean>().mockReturnValue(true)
        vi.stubGlobal('navigator', { ...navigator, sendBeacon: beacon })
        const transport = vi
            .fn<typeof fetch>()
            .mockResolvedValue(new Response(null, { status: 204 }))
        const client = new BridgeClient('http://localhost:8000', true, transport)

        client.signalOnUnload([{ id: 7, action: 'accepted', source: 'browser' }])

        expect(beacon).not.toHaveBeenCalled()
        expect(transport).toHaveBeenCalledOnce()
        expect(transport.mock.calls[0]![1]?.keepalive).toBe(true)
    })

    it('prefers navigator.sendBeacon when available, one call per attributable event', () => {
        const beacon = vi.fn<(url: string, data?: BodyInit) => boolean>().mockReturnValue(true)
        vi.stubGlobal('navigator', { ...navigator, sendBeacon: beacon })
        const fetchMock = vi.fn<typeof fetch>()
        vi.stubGlobal('fetch', fetchMock)
        const c = new BridgeClient('http://localhost:8000', true)

        c.signalOnUnload([
            { id: 7, action: 'accepted', category: 'grammar', source: 'browser' },
            { id: 9, action: 'ignored', source: 'browser' },
            { id: 0, action: 'rejected', source: 'browser' },
            { action: 'accepted', source: 'browser' }, // no id -> unattributable, dropped
        ])

        expect(beacon).toHaveBeenCalledTimes(2)
        expect(beacon.mock.calls[0]![0]).toBe('http://localhost:8000/signal')
        expect(fetchMock).not.toHaveBeenCalled()
    })

    it('falls back to a keepalive fetch when sendBeacon is unavailable or fails', () => {
        vi.stubGlobal('navigator', { ...navigator, sendBeacon: undefined })
        const fetchMock = vi
            .fn<typeof fetch>()
            .mockResolvedValue(new Response(null, { status: 204 }))
        vi.stubGlobal('fetch', fetchMock)
        const c = new BridgeClient('http://localhost:8000', true)

        c.signalOnUnload([{ id: 7, action: 'accepted', source: 'browser' }])

        expect(fetchMock).toHaveBeenCalledTimes(1)
        const [url, init] = fetchMock.mock.calls[0]!
        expect(url).toBe('http://localhost:8000/signal')
        expect(init?.keepalive).toBe(true)
        expect(JSON.parse(String(init?.body))).toEqual({ id: 7, signal: 'accepted' })
    })

    it('is a no-op when the bridge URL is not local and remote is not allowed (guard)', () => {
        const beacon = vi.fn<(url: string, data?: BodyInit) => boolean>().mockReturnValue(true)
        vi.stubGlobal('navigator', { ...navigator, sendBeacon: beacon })
        const c = new BridgeClient('http://evil.com', false)
        expect(() =>
            c.signalOnUnload([{ id: 1, action: 'accepted', source: 'browser' }]),
        ).not.toThrow()
        expect(beacon).not.toHaveBeenCalled()
    })
})

describe('BridgeClient.health', () => {
    it('GETs /health and throws on non-ok', async () => {
        const ok = vi.fn<typeof fetch>().mockResolvedValue(
            new Response(JSON.stringify({ status: 'ok', premium: true }), {
                status: 200,
                headers: { 'content-type': 'application/json' },
            }),
        )
        vi.stubGlobal('fetch', ok)
        const c = new BridgeClient('http://localhost:8000', true)
        const h = await c.health()
        expect(h.status).toBe('ok')
        expect(h.premium).toBe(true)

        const bad = vi.fn<typeof fetch>().mockResolvedValue(new Response('nope', { status: 503 }))
        vi.stubGlobal('fetch', bad)
        await expect(c.health()).rejects.toThrow(/health.*503/)
    })
    it('refuses a non-local URL when allowRemote is false', async () => {
        const c = new BridgeClient('http://evil.com', false)
        await expect(c.health()).rejects.toThrow(/local/i)
    })
})

describe('BridgeClient timeouts', () => {
    it.each(['GET', 'stream'] as const)('aborts the %s transport at its timeout', async (kind) => {
        vi.useFakeTimers()
        const transport = vi.fn<typeof fetch>().mockReturnValue(new Promise(() => {}))
        try {
            const client = new BridgeClient('http://localhost', false, transport, 20)
            if (kind === 'GET') void client.health()
            else void client.correctStream({ text: 'hello', source: 'browser' }, () => {})
            const signal = transport.mock.calls[0]?.[1]?.signal
            await vi.advanceTimersByTimeAsync(19)
            expect(signal?.aborted).toBe(false)
            await vi.advanceTimersByTimeAsync(1)
            expect(signal?.aborted).toBe(true)
        } finally {
            vi.useRealTimers()
        }
    })
})

describe('BridgeClient.rephrase', () => {
    it('POSTs /rephrase with snake_cased override and returns the parsed response', async () => {
        const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(
            new Response(
                JSON.stringify({
                    original: 'i has went',
                    rephrased: 'I have gone',
                    alternatives: ['I went'],
                }),
                { status: 200, headers: { 'content-type': 'application/json' } },
            ),
        )
        vi.stubGlobal('fetch', fetchMock)
        const c = new BridgeClient('http://localhost:8000', true)
        const res = await c.rephrase({
            text: 'i has went',
            tone: 'formal',
            alternatives: 2,
            source: 'browser',
            override: {
                provider: 'anthropic',
                baseUrl: 'https://api.anthropic.com',
                model: 'claude-x',
                apiKey: 'secret',
            },
        })
        expect(res.rephrased).toBe('I have gone')
        expect(res.alternatives).toEqual(['I went'])
        expect(fetchMock).toHaveBeenCalledOnce()
        const call = fetchMock.mock.calls[0]!
        expect(String(call[0])).toBe('http://localhost:8000/rephrase')
        const body = JSON.parse((call[1] as RequestInit).body as string)
        expect(body.override.base_url).toBe('https://api.anthropic.com')
        expect(body.override.api_key).toBe('secret')
        expect(body.override.provider).toBe('anthropic')
        expect(body.alternatives).toBe(2)
        expect(body.tone).toBe('formal')
    })

    it('omits the override when none is configured', async () => {
        const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(
            new Response(JSON.stringify({ original: 'x', rephrased: 'y', alternatives: [] }), {
                status: 200,
                headers: { 'content-type': 'application/json' },
            }),
        )
        vi.stubGlobal('fetch', fetchMock)
        const c = new BridgeClient('http://localhost:8000', true)
        await c.rephrase({ text: 'x', source: 'browser' })
        const body = JSON.parse((fetchMock.mock.calls[0]![1] as RequestInit).body as string)
        expect(body.override).toBeUndefined()
    })

    it('rephrase aborts at 30s, not the default 8s', async () => {
        vi.useFakeTimers()
        const originalFetch = globalThis.fetch
        let abortedAt: number | null = null
        const start = Date.now()
        globalThis.fetch = vi.fn<typeof fetch>((_url, init) => {
            return new Promise((_resolve, reject) => {
                ;(init as RequestInit).signal?.addEventListener('abort', () => {
                    abortedAt = Date.now() - start
                    reject(new DOMException('aborted', 'AbortError'))
                })
            })
        })
        const client = new BridgeClient('http://localhost:8000', false)
        const p = client.rephrase({ text: 'x', source: 'browser' }).catch(() => 'aborted')
        await vi.advanceTimersByTimeAsync(8001)
        expect(abortedAt).toBeNull() // must NOT abort at the correct-path 8s
        await vi.advanceTimersByTimeAsync(22000)
        expect(await p).toBe('aborted')
        vi.useRealTimers()
        globalThis.fetch = originalFetch
    })
})

describe('BridgeClient.dictionary', () => {
    it('dictionaryList GETs /dictionary', async () => {
        const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(
            new Response(JSON.stringify({ words: ['alpha', 'beta'] }), {
                status: 200,
                headers: { 'content-type': 'application/json' },
            }),
        )
        vi.stubGlobal('fetch', fetchMock)
        const c = new BridgeClient('http://localhost:8000', false)
        const res = await c.dictionaryList()
        expect(res.words).toEqual(['alpha', 'beta'])
        expect(String(fetchMock.mock.calls[0]![0])).toBe('http://localhost:8000/dictionary')
    })

    it('dictionaryAdd POSTs the word', async () => {
        const fetchMock = vi
            .fn<typeof fetch>()
            .mockResolvedValue(new Response(null, { status: 204 }))
        vi.stubGlobal('fetch', fetchMock)
        const c = new BridgeClient('http://localhost:8000', false)
        await c.dictionaryAdd('gamma')
        const init = fetchMock.mock.calls[0]![1] as RequestInit
        expect(init.method).toBe('POST')
        expect(JSON.parse(init.body as string)).toEqual({ word: 'gamma' })
    })

    it('dictionaryRemove DELETEs the url-encoded word', async () => {
        const fetchMock = vi
            .fn<typeof fetch>()
            .mockResolvedValue(new Response(null, { status: 204 }))
        vi.stubGlobal('fetch', fetchMock)
        const c = new BridgeClient('http://localhost:8000', false)
        await c.dictionaryRemove('two words')
        expect(String(fetchMock.mock.calls[0]![0])).toBe(
            'http://localhost:8000/dictionary/two%20words',
        )
        expect((fetchMock.mock.calls[0]![1] as RequestInit).method).toBe('DELETE')
    })
})

describe('BridgeClient.stats', () => {
    it('GETs /stats and returns the typed StatsResponse with redesign fields', async () => {
        const payload = {
            corrections: 10,
            edits_total: 20,
            edits_accepted: 15,
            edits_rejected: 3,
            edits_ignored: 2,
            acceptance_rate: 0.75,
            top_issues: { spelling: 3, grammar: 2 },
            streak: 4,
            words_this_week: 120,
        }
        vi.stubGlobal(
            'fetch',
            vi.fn<typeof fetch>().mockResolvedValue(
                new Response(JSON.stringify(payload), {
                    status: 200,
                    headers: { 'content-type': 'application/json' },
                }),
            ),
        )
        const c = new BridgeClient('http://localhost:8000', true)
        const res = await c.stats()
        expect(res.corrections).toBe(10)
        expect(res.streak).toBe(4)
        expect(res.words_this_week).toBe(120)
        expect(res.top_issues['spelling']).toBe(3)
        expect(res.top_issues['grammar']).toBe(2)
        expect(res.acceptance_rate).toBe(0.75)
        expect(String((fetch as ReturnType<typeof vi.fn>).mock.calls[0]![0])).toBe(
            'http://localhost:8000/stats',
        )
    })
    it('throws on a non-200 from /stats', async () => {
        vi.stubGlobal(
            'fetch',
            vi.fn<typeof fetch>().mockResolvedValue(new Response('boom', { status: 500 })),
        )
        const c = new BridgeClient('http://localhost:8000', true)
        await expect(c.stats()).rejects.toThrow(/stats.*500/)
    })
    it('refuses a non-local URL when allowRemote is false', async () => {
        const c = new BridgeClient('http://evil.com', false)
        await expect(c.stats()).rejects.toThrow(/local/i)
    })
})

describe('BridgeClient.tone', () => {
    it('POSTs /tone with text and optional granularity and returns the typed ToneResponse', async () => {
        const payload = {
            tags: [
                { tag: 'formal', score: 0.9 },
                { tag: 'neutral', score: 0.1 },
            ],
        }
        const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(
            new Response(JSON.stringify(payload), {
                status: 200,
                headers: { 'content-type': 'application/json' },
            }),
        )
        vi.stubGlobal('fetch', fetchMock)
        const c = new BridgeClient('http://localhost:8000', true)
        const res = await c.tone('Hello world.', 'field')
        expect(res.tags[0]!.tag).toBe('formal')
        expect(res.tags[0]!.score).toBe(0.9)
        expect(res.sentences).toBeUndefined()
        const call = fetchMock.mock.calls[0]!
        expect(String(call[0])).toBe('http://localhost:8000/tone')
        expect((call[1] as RequestInit).method).toBe('POST')
        const body = JSON.parse((call[1] as RequestInit).body as string)
        expect(body.text).toBe('Hello world.')
        expect(body.granularity).toBe('field')
    })
    it('omits granularity when not provided', async () => {
        const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(
            new Response(JSON.stringify({ tags: [] }), {
                status: 200,
                headers: { 'content-type': 'application/json' },
            }),
        )
        vi.stubGlobal('fetch', fetchMock)
        const c = new BridgeClient('http://localhost:8000', true)
        await c.tone('Hi')
        const body = JSON.parse((fetchMock.mock.calls[0]![1] as RequestInit).body as string)
        expect(body.text).toBe('Hi')
        expect(body.granularity).toBeUndefined()
    })
    it('parses per-sentence tags when the bridge returns them', async () => {
        const payload = {
            tags: [{ tag: 'neutral', score: 1 }],
            sentences: [
                {
                    span: { start: 0, end: 5 },
                    tags: [{ tag: 'formal', score: 0.7 }],
                },
            ],
        }
        vi.stubGlobal(
            'fetch',
            vi.fn<typeof fetch>().mockResolvedValue(
                new Response(JSON.stringify(payload), {
                    status: 200,
                    headers: { 'content-type': 'application/json' },
                }),
            ),
        )
        const c = new BridgeClient('http://localhost:8000', true)
        const res = await c.tone('Hello world.', 'sentence')
        expect(res.sentences).toHaveLength(1)
        expect(res.sentences![0]!.span.start).toBe(0)
        expect(res.sentences![0]!.tags[0]!.tag).toBe('formal')
    })
    it('throws on a non-200 from /tone', async () => {
        vi.stubGlobal(
            'fetch',
            vi.fn<typeof fetch>().mockResolvedValue(new Response('boom', { status: 503 })),
        )
        const c = new BridgeClient('http://localhost:8000', true)
        await expect(c.tone('Hi')).rejects.toThrow(/tone.*503/)
    })
})

describe('BridgeClient.synonyms', () => {
    it('GETs /synonyms?word=X and returns the typed SynonymsResponse', async () => {
        const payload = { word: 'happy', synonyms: ['glad', 'joyful'] }
        vi.stubGlobal(
            'fetch',
            vi.fn<typeof fetch>().mockResolvedValue(
                new Response(JSON.stringify(payload), {
                    status: 200,
                    headers: { 'content-type': 'application/json' },
                }),
            ),
        )
        const c = new BridgeClient('http://localhost:8000', true)
        const res = await c.synonyms('happy')
        expect(res.word).toBe('happy')
        expect(res.synonyms).toEqual(['glad', 'joyful'])
        expect(String((fetch as ReturnType<typeof vi.fn>).mock.calls[0]![0])).toBe(
            'http://localhost:8000/synonyms?word=happy',
        )
    })
    it('URL-encodes multi-word queries', async () => {
        vi.stubGlobal(
            'fetch',
            vi.fn<typeof fetch>().mockResolvedValue(
                new Response(JSON.stringify({ word: 'pro bono', synonyms: [] }), {
                    status: 200,
                    headers: { 'content-type': 'application/json' },
                }),
            ),
        )
        const c = new BridgeClient('http://localhost:8000', true)
        const res = await c.synonyms('pro bono')
        expect(res.word).toBe('pro bono')
        expect(String((fetch as ReturnType<typeof vi.fn>).mock.calls[0]![0])).toBe(
            'http://localhost:8000/synonyms?word=pro%20bono',
        )
    })
    it('returns an empty array when the bridge returns no synonyms', async () => {
        vi.stubGlobal(
            'fetch',
            vi.fn<typeof fetch>().mockResolvedValue(
                new Response(JSON.stringify({ word: 'zzz', synonyms: [] }), {
                    status: 200,
                    headers: { 'content-type': 'application/json' },
                }),
            ),
        )
        const c = new BridgeClient('http://localhost:8000', true)
        const res = await c.synonyms('zzz')
        expect(res.synonyms).toEqual([])
    })
    it('throws on a non-200 from /synonyms', async () => {
        vi.stubGlobal(
            'fetch',
            vi.fn<typeof fetch>().mockResolvedValue(new Response('boom', { status: 404 })),
        )
        const c = new BridgeClient('http://localhost:8000', true)
        await expect(c.synonyms('happy')).rejects.toThrow(/synonyms.*404/)
    })
    it('refuses a non-local URL when allowRemote is false', async () => {
        const c = new BridgeClient('http://evil.com', false)
        await expect(c.synonyms('happy')).rejects.toThrow(/local/i)
    })
})

const FINAL = {
    original: 'I has a cat',
    suggestions: [
        { id: 7, span: { start: 2, end: 5 }, replacement: 'have', model: 'llm' as const },
    ],
    score: 95,
}
const FAST = {
    original: 'I has a cat',
    suggestions: [{ span: { start: 2, end: 5 }, replacement: 'have', model: 'gector' as const }],
    score: 90,
    stage: 'fast',
}

function sseResponse(body: string): Response {
    return new Response(body, {
        status: 200,
        headers: { 'content-type': 'text/event-stream' },
    })
}

describe('BridgeClient.complete', () => {
    it('POSTs /complete and returns continuation on success', async () => {
        const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(
            new Response(JSON.stringify({ continuation: 'fox jumps over' }), {
                status: 200,
                headers: { 'content-type': 'application/json' },
            }),
        )
        vi.stubGlobal('fetch', fetchMock)
        const c = new BridgeClient('http://localhost:8000', true)
        const res = await c.complete({ text: 'The quick brown', source: 'test' })
        expect(res.continuation).toBe('fox jumps over')
        expect(fetchMock).toHaveBeenCalledOnce()
        const call = fetchMock.mock.calls[0]!
        expect(String(call[0])).toBe('http://localhost:8000/complete')
    })

    it('rejects when bridge returns error status', async () => {
        vi.stubGlobal(
            'fetch',
            vi.fn<typeof fetch>().mockResolvedValue(new Response('boom', { status: 500 })),
        )
        const c = new BridgeClient('http://localhost:8000', true)
        await expect(c.complete({ text: 'x', source: 'test' })).rejects.toThrow(/complete.*500/)
    })

    it('rejects when remote bridge not allowed', async () => {
        const c = new BridgeClient('http://evil.com', false)
        await expect(c.complete({ text: 'x', source: 'test' })).rejects.toThrow(/local/i)
    })
})

describe('BridgeClient.correctStream', () => {
    it('falls back through the injected transport when streaming is unsupported', async () => {
        const transport = vi
            .fn<typeof fetch>()
            .mockResolvedValueOnce(new Response(null, { status: 501 }))
            .mockResolvedValueOnce(new Response(JSON.stringify(FINAL), { status: 200 }))
        const client = new BridgeClient('http://localhost:8000', false, transport)
        const onFast = vi.fn<() => void>()

        const final = await client.correctStream({ text: 'I has a cat', source: 'browser' }, onFast)

        expect(final).toEqual(FINAL)
        expect(onFast).not.toHaveBeenCalled()
        expect(transport.mock.calls.map(([url]) => url)).toEqual([
            'http://localhost:8000/correct/stream',
            'http://localhost:8000/correct',
        ])
    })

    it('delivers the fast frame then resolves with final', async () => {
        vi.stubGlobal(
            'fetch',
            vi
                .fn<typeof fetch>()
                .mockResolvedValue(
                    sseResponse(
                        `event: fast\ndata: ${JSON.stringify(FAST)}\n\nevent: final\ndata: ${JSON.stringify(FINAL)}\n\n`,
                    ),
                ),
        )
        const client = new BridgeClient('http://localhost:8000', false)
        const fastFrames: unknown[] = []
        const final = await client.correctStream({ text: 'I has a cat', source: 'browser' }, (f) =>
            fastFrames.push(f),
        )
        // T5b client side: bridge T5a now emits ≥1 fast frames
        // (one per fast corrector). The parser iterates every SSE
        // event; the assertion is "at least one" — the parser was
        // already correct for N frames.
        expect(fastFrames.length).toBeGreaterThanOrEqual(1)
        expect(final).toEqual(FINAL)
    })

    it('delivers N fast frames in order, then final (T5b multi-frame)', async () => {
        // Bridge T5a emits one fast event per fast corrector. The
        // client must render each incrementally (the user's preview
        // refines as later fast correctors complete). Build a stream
        // with 2 distinct fast frames + final and assert the order.
        const FAST_A = {
            ...FAST,
            suggestions: [
                { span: { start: 2, end: 5 }, replacement: 'have', model: 'gector' as const },
            ],
        }
        const FAST_B = {
            ...FAST,
            suggestions: [
                { span: { start: 2, end: 5 }, replacement: 'have', model: 'harper' as const },
                { span: { start: 6, end: 7 }, replacement: 'a', model: 'harper' as const },
            ],
        }
        const stream =
            `event: fast\ndata: ${JSON.stringify(FAST_A)}\n\n` +
            `event: fast\ndata: ${JSON.stringify(FAST_B)}\n\n` +
            `event: final\ndata: ${JSON.stringify(FINAL)}\n\n`
        vi.stubGlobal('fetch', vi.fn<typeof fetch>().mockResolvedValue(sseResponse(stream)))
        const client = new BridgeClient('http://localhost:8000', false)
        const fastFrames: unknown[] = []
        const final = await client.correctStream({ text: 'I has a cat', source: 'browser' }, (f) =>
            fastFrames.push(f),
        )
        expect(fastFrames).toHaveLength(2)
        // Order preserved: FAST_A first, FAST_B second.
        expect(fastFrames[0]).toEqual(FAST_A)
        expect(fastFrames[1]).toEqual(FAST_B)
        expect(final).toEqual(FINAL)
    })

    it('falls back to /correct on 404 and remembers', async () => {
        const fetchMock = vi
            .fn<typeof fetch>()
            // first stream attempt: 404
            .mockResolvedValueOnce(new Response('not found', { status: 404 }))
            // fallback /correct
            .mockResolvedValueOnce(new Response(JSON.stringify(FINAL), { status: 200 }))
            // second call goes straight to /correct (remembered)
            .mockResolvedValueOnce(new Response(JSON.stringify(FINAL), { status: 200 }))
        vi.stubGlobal('fetch', fetchMock)
        const client = new BridgeClient('http://localhost:8000', false)
        const onFast = vi.fn<() => void>()
        await client.correctStream({ text: 'a b c', source: 'browser' }, onFast)
        await client.correctStream({ text: 'd e f', source: 'browser' }, onFast)
        expect(onFast).not.toHaveBeenCalled()
        const urls = fetchMock.mock.calls.map((c) => String(c[0]))
        expect(urls[0]).toContain('/correct/stream')
        expect(urls[1]).toContain('/correct')
        expect(urls[1]).not.toContain('/stream')
        expect(urls[2]).toContain('/correct')
        expect(urls[2]).not.toContain('/stream')
    })

    it('falls back when the response is not an event stream', async () => {
        const fetchMock = vi
            .fn<typeof fetch>()
            .mockResolvedValueOnce(
                new Response(JSON.stringify(FINAL), {
                    status: 200,
                    headers: { 'content-type': 'application/json' },
                }),
            )
            .mockResolvedValueOnce(new Response(JSON.stringify(FINAL), { status: 200 }))
        vi.stubGlobal('fetch', fetchMock)
        const client = new BridgeClient('http://localhost:8000', false)
        const final = await client.correctStream({ text: 'a b c', source: 'browser' }, () => {})
        expect(final).toEqual(FINAL)
    })

    it.each<[string, () => Response]>([
        ['HTTP 502', () => new Response('bad gateway', { status: 502 })],
        [
            'an HTML page',
            () => new Response('<html>', { headers: { 'content-type': 'text/html' } }),
        ],
        ['a stream without a final frame', () => sseResponse(`event: fast\ndata: {}\n\n`)],
    ])('uses the stream again after %s', async (_name, broken) => {
        const transport = vi
            .fn<typeof fetch>()
            .mockImplementationOnce(async () => broken())
            .mockRejectedValueOnce(new TypeError('Failed to fetch'))
        const client = new BridgeClient('http://localhost', false, transport)
        const req = { text: 'I has a cat', source: 'browser' }
        await expect(client.correctStream(req, () => {})).rejects.toThrow(/502|fetch/)

        transport.mockReset()
        transport.mockImplementation(async () =>
            sseResponse(`event: final\ndata: ${JSON.stringify(FINAL)}\n\n`),
        )
        await expect(client.correctStream(req, () => {})).resolves.toEqual(FINAL)
        expect(transport.mock.calls.map(([url]) => url)).toEqual(['http://localhost/correct/stream'])
    })

    it('returns the final frame when the stream stays open, and releases the stream', async () => {
        const cancel = vi.fn<() => void>()
        const body = new ReadableStream<Uint8Array>({
            start(stream) {
                stream.enqueue(
                    new TextEncoder().encode(`event: final\ndata: ${JSON.stringify(FINAL)}\n\n`),
                )
            },
            cancel,
        })
        const transport = vi
            .fn<typeof fetch>()
            .mockResolvedValue(
                new Response(body, { headers: { 'content-type': 'text/event-stream' } }),
            )
        const client = new BridgeClient('http://localhost', false, transport)
        await expect(
            client.correctStream({ text: 'I has a cat', source: 'browser' }, () => {}),
        ).resolves.toEqual(FINAL)
        expect(cancel).toHaveBeenCalledOnce()
    })

    it('throws on an in-band bridge error event without falling back', async () => {
        vi.stubGlobal(
            'fetch',
            vi
                .fn<typeof fetch>()
                .mockResolvedValue(
                    sseResponse(
                        `event: fast\ndata: ${JSON.stringify(FAST)}\n\nevent: error\ndata: {"error":"correction backend unavailable"}\n\n`,
                    ),
                ),
        )
        const client = new BridgeClient('http://localhost:8000', false)
        await expect(
            client.correctStream({ text: 'a b c', source: 'browser' }, () => {}),
        ).rejects.toThrow(/unavailable/)
    })

    describe('P1-9: cancellation via an external AbortSignal', () => {
        it('aborts the underlying fetch when the caller aborts, rejecting with AbortError', async () => {
            let capturedSignal: AbortSignal | undefined
            const fetchMock = vi.fn<typeof fetch>().mockImplementation((_url, init) => {
                capturedSignal = init?.signal as AbortSignal
                return new Promise<Response>((_resolve, reject) => {
                    capturedSignal?.addEventListener('abort', () => {
                        reject(new DOMException('The operation was aborted', 'AbortError'))
                    })
                })
            })
            vi.stubGlobal('fetch', fetchMock)
            const client = new BridgeClient('http://localhost:8000', false)
            const ctrl = new AbortController()

            const promise = client.correctStream(
                { text: 'a b c', source: 'browser' },
                () => {},
                ctrl.signal,
            )
            ctrl.abort()

            await expect(promise).rejects.toMatchObject({ name: 'AbortError' })
            // capturedSignal is the INTERNAL AbortController's signal passed
            // to fetch() — the external abort must propagate to it.
            expect(capturedSignal?.aborted).toBe(true)
        })

        it('an abort does NOT mark the stream unsupported (a later call still tries /correct/stream)', async () => {
            const fetchMock = vi.fn<typeof fetch>().mockImplementation((_url, init) => {
                const signal = init?.signal as AbortSignal
                return new Promise<Response>((_resolve, reject) => {
                    signal?.addEventListener('abort', () => {
                        reject(new DOMException('aborted', 'AbortError'))
                    })
                })
            })
            vi.stubGlobal('fetch', fetchMock)
            const client = new BridgeClient('http://localhost:8000', false)
            const ctrl = new AbortController()
            const aborted = client.correctStream(
                { text: 'a b c', source: 'browser' },
                () => {},
                ctrl.signal,
            )
            ctrl.abort()
            await expect(aborted).rejects.toThrow('aborted')

            fetchMock.mockReset()
            fetchMock.mockResolvedValue(
                sseResponse(`event: final\ndata: ${JSON.stringify(FINAL)}\n\n`),
            )
            await client.correctStream({ text: 'd e f', source: 'browser' }, () => {})
            expect(String(fetchMock.mock.calls[0]![0])).toContain('/correct/stream')
        })

        it('keeps streaming enabled when cancellation interrupts the response body', async () => {
            const transport = vi.fn<typeof fetch>().mockImplementationOnce(async (_url, init) => {
                const body = new ReadableStream<Uint8Array>({
                    start(stream) {
                        init?.signal?.addEventListener('abort', () => {
                            stream.error(new DOMException('body interrupted', 'AbortError'))
                        })
                    },
                })
                return new Response(body, { headers: { 'content-type': 'text/event-stream' } })
            })
            const client = new BridgeClient('http://localhost', false, transport)
            const ctrl = new AbortController()
            const req = { text: 'a b c', source: 'browser' }
            const pending = client.correctStream(req, () => {}, ctrl.signal)
            ctrl.abort()
            await expect(pending).rejects.toMatchObject({ name: 'AbortError' })

            transport.mockResolvedValueOnce(
                sseResponse(`event: final\ndata: ${JSON.stringify(FINAL)}\n\n`),
            )
            await expect(client.correctStream(req, () => {})).resolves.toEqual(FINAL)
            expect(transport.mock.calls.map(([url]) => url)).toEqual([
                'http://localhost/correct/stream',
                'http://localhost/correct/stream',
            ])
        })

        it('rejects immediately with AbortError (no fetch call) when the signal is already aborted', async () => {
            const fetchMock = vi.fn<typeof fetch>()
            vi.stubGlobal('fetch', fetchMock)
            const client = new BridgeClient('http://localhost:8000', false)
            const ctrl = new AbortController()
            ctrl.abort()
            await expect(
                client.correctStream({ text: 'a b c', source: 'browser' }, () => {}, ctrl.signal),
            ).rejects.toMatchObject({ name: 'AbortError' })
            expect(fetchMock).not.toHaveBeenCalled()
        })

        it('propagates external cancellation after unsupported streaming falls back to /correct', async () => {
            const transport = vi
                .fn<typeof fetch>()
                .mockResolvedValueOnce(new Response(null, { status: 501 }))
                .mockImplementationOnce((_url, init) => {
                    const signal = init?.signal as AbortSignal
                    return new Promise<Response>((_resolve, reject) => {
                        signal.addEventListener('abort', () => {
                            reject(new DOMException('fallback aborted', 'AbortError'))
                        })
                    })
                })
            const client = new BridgeClient('http://localhost:8000', false, transport)
            const controller = new AbortController()
            const correction = client.correctStream(
                { text: 'a b c', source: 'browser' },
                () => {},
                controller.signal,
            )

            await vi.waitFor(() => expect(transport).toHaveBeenCalledTimes(2))
            controller.abort()

            await expect(correction).rejects.toMatchObject({ name: 'AbortError' })
        })

        it('checks an already-aborted signal after streaming has been marked unsupported', async () => {
            const transport = vi
                .fn<typeof fetch>()
                .mockResolvedValueOnce(new Response(null, { status: 501 }))
                .mockResolvedValueOnce(new Response(JSON.stringify(FINAL), { status: 200 }))
            const client = new BridgeClient('http://localhost:8000', false, transport)
            await client.correctStream({ text: 'first', source: 'browser' }, () => {})
            const controller = new AbortController()
            controller.abort()

            await expect(
                client.correctStream(
                    { text: 'second', source: 'browser' },
                    () => {},
                    controller.signal,
                ),
            ).rejects.toMatchObject({ name: 'AbortError' })
            expect(transport).toHaveBeenCalledTimes(2)
        })
    })
})
