// The plugin without a bridge. Only fetch is a fake, so the real client, its
// time limits and the gate run.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { badgeStateFor } from './chatbar-badge'
import { tooltipFor } from './chatbar-tooltip'
import { startOrchestrator, type OrchestratorApi } from './orchestrator'

const TEH = { id: 5, span: { start: 0, end: 3 }, replacement: 'the', model: 'harper' }
const result = JSON.stringify({ suggestions: [TEH], score: 90 })
const stream = (
    text: string,
    end: 'close' | 'error' | 'open' = 'close',
    signal?: AbortSignal | null,
) =>
    new Response(
        new ReadableStream<Uint8Array>({
            start(controller) {
                controller.enqueue(new TextEncoder().encode(text))
                if (end === 'close') controller.close()
                if (end === 'error')
                    setTimeout(() => controller.error(new TypeError('network error')), 10)
                signal?.addEventListener('abort', () => {
                    if (end === 'open') controller.error(new DOMException('aborted', 'AbortError'))
                })
            },
        }),
        { headers: { 'content-type': 'text/event-stream' } },
    )

type Bridge = (path: string, init?: RequestInit) => Promise<Response>
const online: Bridge = async (path) => {
    if (path === '/correct/stream') return stream(`event: final\ndata: ${result}\n\n`)
    if (path === '/correct') return new Response(result)
    if (path === '/signal') return new Response(null, { status: 204 })
    return Response.json({ status: 'ok' })
}
const refused: Bridge = async () => {
    throw new TypeError('Failed to fetch')
}
const hang: Bridge = (_path, init) =>
    new Promise((_resolve, reject) => {
        init?.signal?.addEventListener('abort', () =>
            reject(new DOMException('aborted', 'AbortError')),
        )
    })
const fast = `event: fast\ndata: ${result}\n\n`
const OUTAGES: Array<[string, Bridge]> = [
    ['refused', refused],
    ['black hole', hang],
    ['HTTP 502', async () => new Response('bad gateway', { status: 502 })],
    [
        'hotel page',
        async () =>
            new Response('<html>log in</html>', { headers: { 'content-type': 'text/html' } }),
    ],
    [
        'stop in a stream',
        async (path) => (path === '/correct/stream' ? stream(fast, 'error') : refused(path)),
    ],
    [
        'endless stream',
        async (path, init) =>
            path === '/correct/stream' ? stream(fast, 'open', init?.signal) : hang(path, init),
    ],
]

describe('vencord without a bridge', () => {
    let api: OrchestratorApi
    let bridge: Bridge
    let composer: HTMLElement
    let paths: string[]
    let checkPastedText: boolean
    let warn: ReturnType<typeof vi.spyOn>

    beforeEach(async () => {
        vi.useFakeTimers()
        bridge = online
        paths = []
        checkPastedText = false
        vi.stubGlobal('fetch', (url: string, init?: RequestInit) => {
            const path = new URL(url).pathname
            paths.push(path)
            return bridge(path, init)
        })
        vi.spyOn(document, 'hasFocus').mockReturnValue(true)
        warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
        api = startOrchestrator(
            () => ({
                bridgeUrl: 'http://localhost',
                realtimeDelayMs: 500,
                acceptHotkey: 'ctrl+.',
                rephraseHotkey: 'ctrl+shift+/',
                checkPastedText,
                allowRemoteBridge: false,
                debugLogging: false,
                goals: { audience: 'general', formality: 'neutral' },
            }),
            () => {},
        )
        composer = document.createElement('div')
        composer.setAttribute('role', 'textbox')
        composer.setAttribute('contenteditable', 'true')
        composer.tabIndex = 0
        const wrapper = document.createElement('div')
        wrapper.className = 'channelTextArea_inner'
        wrapper.appendChild(composer)
        document.body.appendChild(wrapper)
        await vi.advanceTimersByTimeAsync(100)
        composer.focus()
    })
    afterEach(() => {
        api.stop()
        vi.clearAllTimers()
        vi.useRealTimers()
        vi.unstubAllGlobals()
        vi.restoreAllMocks()
        document.body.innerHTML = ''
        document.querySelectorAll('[data-grammarforge-overlay]').forEach((el) => el.remove())
    })

    const type = (text: string, inputType = 'insertText'): void => {
        composer.textContent = text
        composer.dispatchEvent(new InputEvent('beforeinput', { inputType, bubbles: true }))
    }

    it.each(OUTAGES)(
        '%s: few requests, no result for the text, and recovery without a key',
        async (_name, outage) => {
            type('teh cat')
            await vi.advanceTimersByTimeAsync(600)
            expect(api.getSummary().count).toBe(1)

            bridge = outage
            paths = []
            for (let i = 0; i < 30; i++) {
                type(`the cat ${i}`)
                await vi.advanceTimersByTimeAsync(2000)
            }
            expect(paths.length).toBeLessThanOrEqual(9)
            expect(api.getSummary().count).toBe(0)
            expect(tooltipFor(api.getSummary())).toBe('GrammarForge: bridge unavailable')
            expect(badgeStateFor(api.getSummary())).toBeNull()
            expect(warn).not.toHaveBeenCalled()

            paths = []
            await vi.advanceTimersByTimeAsync(60_000)
            expect(paths.length).toBeGreaterThan(0)
            expect(paths.every((path) => path === '/health')).toBe(true)

            bridge = online
            type('teh dog')
            paths = []
            await vi.advanceTimersByTimeAsync(30_000)
            expect(api.getSummary().count).toBe(1)
            expect(paths).toContain('/correct/stream')
            paths = []
            await vi.advanceTimersByTimeAsync(60_000)
            expect(paths).toEqual([])
        },
    )

    it.each(OUTAGES)(
        '%s: shows the state after one change, without more typing',
        async (_name, outage) => {
            type('teh cat')
            await vi.advanceTimersByTimeAsync(600)
            bridge = outage
            type('teh cat 2')
            await vi.advanceTimersByTimeAsync(9000)
            expect(api.getSummary()).toMatchObject({
                count: 0,
                phase: 'done',
                notice: 'bridge unavailable',
            })
        },
    )

    it('asks for no health while the composer has no focus', async () => {
        bridge = refused
        type('teh cat')
        await vi.advanceTimersByTimeAsync(600)
        composer.blur()
        paths = []
        await vi.advanceTimersByTimeAsync(60_000)
        expect(paths).toEqual([])
        bridge = online
        composer.focus()
        await vi.advanceTimersByTimeAsync(100)
        expect(paths).toEqual(['/health', '/correct/stream'])
        expect(api.getSummary().count).toBe(1)
    })

    it('does not send pasted text after the recovery', async () => {
        bridge = refused
        type('teh cat')
        await vi.advanceTimersByTimeAsync(600)
        type('teh cat pasted', 'insertFromPaste')
        bridge = online
        paths = []
        await vi.advanceTimersByTimeAsync(30_000)
        expect(paths).toEqual(['/health'])
        expect(tooltipFor(api.getSummary())).toBe('GrammarForge: text not checked')
        expect(badgeStateFor(api.getSummary())).toBeNull()
    })

    const panelText = (): string | null | undefined =>
        document
            .querySelector('[data-grammarforge-overlay]')
            ?.shadowRoot?.querySelector('.gf-panel__body')?.textContent

    it('does not send pasted text when an old check fails late', async () => {
        let fail = (): void => {}
        bridge = () =>
            new Promise((_resolve, reject) => (fail = () => reject(new TypeError('late'))))
        type('teh cat')
        await vi.advanceTimersByTimeAsync(600)
        type('teh cat pasted', 'insertFromPaste')
        fail()
        await vi.advanceTimersByTimeAsync(0)
        bridge = online
        paths = []
        await vi.advanceTimersByTimeAsync(120_000)
        expect(paths).toEqual(['/health'])
        expect(tooltipFor(api.getSummary())).toBe('GrammarForge: text not checked')
    })

    it.each<[string, Bridge]>([
        ['fails', refused],
        ['has an answer', async () => stream('event: final\ndata: {"suggestions":[]}\n\n')],
    ])(
        'shows a paste without an input event as not checked when an old check %s',
        async (_name, late) => {
            let finish = (): void => {}
            bridge = async (path) => {
                await new Promise<void>((resolve) => (finish = resolve))
                return late(path)
            }
            type('teh cat')
            await vi.advanceTimersByTimeAsync(600)
            // Slate changes the text itself and sends only the "paste" event.
            composer.dispatchEvent(new Event('paste', { bubbles: true }))
            composer.textContent = 'teh cat pasted'
            finish()
            await vi.advanceTimersByTimeAsync(0)
            bridge = online
            paths = []
            await vi.advanceTimersByTimeAsync(120_000)
            expect(paths).not.toContain('/correct/stream')
            expect(tooltipFor(api.getSummary())).toBe('GrammarForge: text not checked')
        },
    )

    it('does not send an old paste after paste checking goes off', async () => {
        checkPastedText = true
        bridge = refused
        type('teh paste', 'insertFromPaste')
        await vi.advanceTimersByTimeAsync(5000)
        expect(tooltipFor(api.getSummary())).toBe('GrammarForge: bridge unavailable')
        checkPastedText = false
        bridge = online
        paths = []
        await vi.advanceTimersByTimeAsync(60_000)
        expect(paths).toEqual(['/health'])
        expect(tooltipFor(api.getSummary())).toBe('GrammarForge: text not checked')
    })

    it('shows no "ready to send" in the review panel for a text without a result', async () => {
        bridge = refused
        type('teh cat')
        await vi.advanceTimersByTimeAsync(600)
        api.togglePanel(new DOMRect(0, 0, 100, 40))
        expect(panelText()).toBe('Bridge unavailableThere is no result for this text.')
        bridge = online
        await vi.advanceTimersByTimeAsync(20_000)
        expect(panelText()).toContain('1 suggestion')
    })

    it('shows a new composer with a draft as not checked, and an empty one as clean', async () => {
        const mount = async (text: string): Promise<void> => {
            const wrapper = document.createElement('div')
            wrapper.className = 'channelTextArea_inner'
            const next = document.createElement('div')
            next.setAttribute('role', 'textbox')
            next.setAttribute('contenteditable', 'true')
            next.tabIndex = 0
            next.textContent = text
            wrapper.appendChild(next)
            document.body.appendChild(wrapper)
            await vi.advanceTimersByTimeAsync(100)
            next.focus()
        }
        await mount('teh draft')
        await vi.advanceTimersByTimeAsync(5000)
        // A draft alone starts no check, also with a healthy bridge.
        expect(paths).toEqual([])
        expect(tooltipFor(api.getSummary())).toBe('GrammarForge: text not checked')
        await mount('')
        expect(tooltipFor(api.getSummary())).toBe('GrammarForge: 0 issues')
    })

    it('sends a failed signal after the next check with an answer', async () => {
        type('teh cat')
        await vi.advanceTimersByTimeAsync(600)
        bridge = async (path) => (path === '/signal' ? refused(path) : online(path))
        api.messageSending()
        composer.textContent = ''
        await vi.advanceTimersByTimeAsync(2000)
        bridge = online
        paths = []
        type('fine')
        await vi.advanceTimersByTimeAsync(600)
        expect(paths).toEqual(['/correct/stream', '/signal'])
    })

    it('does not report a refused text as a missing bridge', async () => {
        bridge = async (path) =>
            path === '/correct/stream' ? new Response('{}', { status: 400 }) : online(path)
        type('teh cat')
        await vi.advanceTimersByTimeAsync(600)
        expect(tooltipFor(api.getSummary())).toBe('GrammarForge: text not checked')
        expect(badgeStateFor(api.getSummary())).toBeNull()
        bridge = online
        type('teh cat 2')
        await vi.advanceTimersByTimeAsync(600)
        expect(api.getSummary().count).toBe(1)
    })

    it('keeps the signals of a sent message and sends them after the recovery', async () => {
        type('teh cat')
        await vi.advanceTimersByTimeAsync(600)
        bridge = refused
        api.messageSending()
        composer.textContent = ''
        await vi.advanceTimersByTimeAsync(2000)
        type('teh dog')
        await vi.advanceTimersByTimeAsync(600)
        expect(tooltipFor(api.getSummary())).toBe('GrammarForge: bridge unavailable')
        paths = []
        composer.blur()
        composer.focus()
        await vi.advanceTimersByTimeAsync(2000)
        expect(paths).toEqual([])
        bridge = online
        await vi.advanceTimersByTimeAsync(30_000)
        expect(paths.filter((path) => path === '/signal')).toHaveLength(1)
        expect(warn).toHaveBeenCalledOnce()
    })

    it('keeps the default rephrase hotkey usable with Shift', async () => {
        type('teh cat')
        await vi.advanceTimersByTimeAsync(600)
        paths = []
        composer.dispatchEvent(
            new KeyboardEvent('keydown', {
                key: '?',
                code: 'Slash',
                ctrlKey: true,
                shiftKey: true,
                bubbles: true,
                cancelable: true,
            }),
        )
        await vi.advanceTimersByTimeAsync(0)
        expect(paths).toEqual(['/rephrase'])
    })
})
