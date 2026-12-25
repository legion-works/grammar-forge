// @vitest-environment jsdom
// The content script without a bridge. The service worker is the fake here, so
// the real client, its time limits and the gate run.
import { fakeBrowser } from 'wxt/testing/fake-browser'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ContentScriptContext } from 'wxt/utils/content-script-context'
import type { BridgeRelayMessageResponse, GfMessage } from '@/messaging/schema'
import { setSettings, settingsItem } from '@/storage/settings'
import contentScript from './index'

const reply = (status: number, bodyText: string): BridgeRelayMessageResponse => ({
    success: true,
    response: { status, ok: status < 400, contentType: '', bodyText },
})
const TEH = { id: 5, span: { start: 0, end: 3 }, replacement: 'the', model: 'harper' }
const answer = (path: string): BridgeRelayMessageResponse =>
    path === '/correct'
        ? reply(200, JSON.stringify({ suggestions: [TEH], score: 90 }))
        : reply(path === '/signal' ? 204 : 200, path === '/signal' ? '' : '{"status":"ok"}')

const OUTAGES: Array<[string, () => Promise<BridgeRelayMessageResponse>]> = [
    ['refused', async () => ({ success: false, error: 'Failed to fetch' })],
    ['black hole', () => new Promise(() => {})],
    ['HTTP 502', async () => reply(502, 'bad gateway')],
    ['hotel page', async () => reply(200, '<html>log in</html>')],
]

describe('browser content script without a bridge', () => {
    let context: ContentScriptContext
    let field: HTMLTextAreaElement
    let respond: (path: string) => Promise<BridgeRelayMessageResponse>
    let paths: string[]
    let warn: ReturnType<typeof vi.spyOn>

    beforeEach(async () => {
        vi.useFakeTimers()
        vi.stubGlobal(
            'ResizeObserver',
            class {
                observe() {}
                disconnect() {}
            },
        )
        // jsdom has its own DOMException. In a browser, the reason of an abort
        // is an instance of the global one.
        const aborted = new AbortController()
        aborted.abort()
        vi.stubGlobal('DOMException', (aborted.signal.reason as DOMException).constructor)
        vi.stubGlobal('__GF_BUILD_SHA__', 'test')
        vi.stubGlobal('__GF_BUILD_TIME__', 'test')
        vi.spyOn(document, 'hasFocus').mockReturnValue(true)
        warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
        paths = []
        respond = async (path) => answer(path)
        vi.spyOn(fakeBrowser.runtime, 'sendMessage').mockImplementation((async (raw: unknown) => {
            const message = raw as GfMessage
            if (message.type !== 'BRIDGE_REQUEST') return undefined
            paths.push(message.path)
            return respond(message.path)
        }) as never)
        context = new ContentScriptContext('outage-test')
        field = document.createElement('textarea')
        document.body.append(field)
        field.focus()
        contentScript.main(context)
        await vi.advanceTimersByTimeAsync(100)
    })

    afterEach(async () => {
        context.notifyInvalidated()
        field.remove()
        vi.clearAllTimers()
        vi.useRealTimers()
        vi.unstubAllGlobals()
        vi.restoreAllMocks()
        await settingsItem.removeValue()
    })

    const type = (text: string, inputType = 'insertText'): void => {
        field.value = text
        field.selectionStart = field.selectionEnd = text.length
        field.dispatchEvent(new InputEvent('input', { inputType, bubbles: true }))
    }
    const orb = () =>
        document
            .querySelector('[data-grammarforge-overlay]')
            ?.shadowRoot?.querySelector('.gf-orb__body')
            ?.getAttribute('aria-label')

    it.each(OUTAGES)(
        '%s: few requests, one log line, no old result, and recovery without a key',
        async (_name, outage) => {
            type('teh cat ')
            await vi.advanceTimersByTimeAsync(600)
            expect(orb()).toBe('1 grammar issue')

            respond = outage
            paths = []
            for (let i = 0; i < 30; i++) {
                type(`the cat ${i} `)
                await vi.advanceTimersByTimeAsync(2000)
            }
            expect(paths.length).toBeLessThanOrEqual(8)
            expect(orb()).toBe('Bridge unavailable')
            expect(warn.mock.calls.length).toBeLessThanOrEqual(1)

            paths = []
            await vi.advanceTimersByTimeAsync(60_000)
            expect(paths.length).toBeGreaterThan(0)
            expect(paths.every((path) => path === '/health')).toBe(true)

            respond = async (path) => answer(path)
            type('teh dog ')
            await vi.advanceTimersByTimeAsync(30_000)
            expect(orb()).toBe('1 grammar issue')
            paths = []
            await vi.advanceTimersByTimeAsync(60_000)
            expect(paths).toEqual([])
        },
    )

    it.each(OUTAGES)(
        '%s: shows the state after one change, without more typing',
        async (_name, outage) => {
            type('teh cat ')
            await vi.advanceTimersByTimeAsync(600)
            respond = outage
            type('teh cat 2 ')
            await vi.advanceTimersByTimeAsync(9000)
            expect(orb()).toBe('Bridge unavailable')
        },
    )

    const openPanel = (): string | null | undefined => {
        const root = document.querySelector('[data-grammarforge-overlay]')?.shadowRoot
        root?.querySelector<HTMLButtonElement>('.gf-orb__body')?.click()
        return root?.querySelector('.gf-panel__body')?.textContent
    }

    it('shows no "ready to send" in the review panel for a text without a result', async () => {
        respond = OUTAGES[0]![1]
        type('teh cat ')
        await vi.advanceTimersByTimeAsync(600)
        expect(openPanel()).toBe('Bridge unavailableThere is no result for this text.')
        respond = async (path) => answer(path)
        await vi.advanceTimersByTimeAsync(20_000)
        const root = document.querySelector('[data-grammarforge-overlay]')?.shadowRoot
        expect(root?.querySelector('.gf-panel__body')?.textContent).toContain('1 suggestion')
    })

    it('does not send a paste that checking excludes, also when an old check fails late', async () => {
        await setSettings({ checkPastedText: false })
        type('hi ')
        await vi.advanceTimersByTimeAsync(600)
        let fail = (): void => {}
        respond = () =>
            new Promise((resolve) => (fail = () => resolve({ success: false, error: 'late' })))
        type('teh ')
        await vi.advanceTimersByTimeAsync(600)
        type('teh pasted ', 'insertFromPaste')
        fail()
        await vi.advanceTimersByTimeAsync(0)
        respond = async (path) => answer(path)
        paths = []
        await vi.advanceTimersByTimeAsync(120_000)
        expect(paths).not.toContain('/correct')
        expect(orb()).toBe('Text not checked')
        expect(openPanel()).toContain('Text not checked')
    })

    it.each(['with', 'without'])(
        'does not send an excluded paste that comes before the check of typed text (%s a bridge)',
        async (bridge) => {
            await setSettings({ checkPastedText: false })
            type('hi ')
            await vi.advanceTimersByTimeAsync(600)
            if (bridge === 'without') {
                respond = OUTAGES[0]![1]
                type('hi t')
                await vi.advanceTimersByTimeAsync(600)
            }
            paths = []
            type('hi te')
            await vi.advanceTimersByTimeAsync(50)
            type('hi teh pasted ', 'insertFromPaste')
            await vi.advanceTimersByTimeAsync(600)
            respond = async (path) => answer(path)
            await vi.advanceTimersByTimeAsync(120_000)
            expect(paths).not.toContain('/correct')
            expect(orb()).toBe('Text not checked')
        },
    )

    it('does not send a failed text after a change to "on demand only"', async () => {
        respond = OUTAGES[0]![1]
        type('teh cat ')
        await vi.advanceTimersByTimeAsync(600)
        await setSettings({ checkMode: 'ondemand' })
        respond = async (path) => answer(path)
        paths = []
        await vi.advanceTimersByTimeAsync(120_000)
        expect(paths).toEqual(['/health'])
        expect(orb()).toBe('Text not checked')
    })

    it('shows changed text as not checked in "on demand only"', async () => {
        respond = async (path) =>
            path === '/correct' ? reply(200, '{"suggestions":[],"score":100}') : answer(path)
        type('fine ')
        await vi.advanceTimersByTimeAsync(600)
        expect(orb()).toBe('No grammar issues')
        await setSettings({ checkMode: 'ondemand' })
        type('fine teh ')
        await vi.advanceTimersByTimeAsync(600)
        expect(orb()).toBe('Text not checked')
    })

    it('does not send an old paste after paste checking goes off', async () => {
        respond = OUTAGES[0]![1]
        type('teh paste ', 'insertFromPaste')
        await vi.advanceTimersByTimeAsync(4100)
        expect(orb()).toBe('Bridge unavailable')
        await setSettings({ checkPastedText: false })
        respond = async (path) => answer(path)
        paths = []
        await vi.advanceTimersByTimeAsync(60_000)
        expect(paths).toEqual(['/health'])
        expect(orb()).toBe('Text not checked')
    })

    it('sends a failed signal after the next check with an answer', async () => {
        type('teh cat ')
        await vi.advanceTimersByTimeAsync(600)
        respond = async (path) =>
            path === '/signal' ? { success: false, error: 'Failed to fetch' } : answer(path)
        field.dispatchEvent(
            new KeyboardEvent('keydown', { key: '≥', code: 'Period', altKey: true, bubbles: true }),
        )
        await vi.advanceTimersByTimeAsync(2000)
        respond = async (path) => answer(path)
        paths = []
        type('teh dog ')
        await vi.advanceTimersByTimeAsync(600)
        expect(paths).toEqual(['/correct', '/signal'])
    })

    it('writes one log line when /health answers but each check fails', async () => {
        respond = async (path) => (path === '/correct' ? reply(502, '') : answer(path))
        for (let i = 0; i < 30; i++) {
            type(`the cat ${i} `)
            await vi.advanceTimersByTimeAsync(2000)
        }
        expect(paths.filter((path) => path === '/correct').length).toBeGreaterThan(1)
        expect(paths.length).toBeLessThanOrEqual(12)
        expect(warn).toHaveBeenCalledOnce()
    })

    it('asks for no health while the field or the window has no focus', async () => {
        respond = OUTAGES[0]![1]
        type('teh cat ')
        await vi.advanceTimersByTimeAsync(600)
        field.blur()
        paths = []
        await vi.advanceTimersByTimeAsync(60_000)
        expect(paths).toEqual([])

        respond = async (path) => answer(path)
        field.focus()
        await vi.advanceTimersByTimeAsync(100)
        expect(paths).toEqual(['/health', '/correct'])
        expect(orb()).toBe('1 grammar issue')
    })

    it('does not report a refused text as a missing bridge', async () => {
        respond = async (path) => (path === '/correct' ? reply(400, '{}') : answer(path))
        type('teh cat ')
        await vi.advanceTimersByTimeAsync(600)
        expect(orb()).toBe('Text not checked')
        respond = async (path) => answer(path)
        type('teh cat 2 ')
        await vi.advanceTimersByTimeAsync(600)
        expect(orb()).toBe('1 grammar issue')
    })

    it('keeps the signals when the tab is hidden and sends them after the recovery', async () => {
        type('teh cat ')
        await vi.advanceTimersByTimeAsync(600)
        field.dispatchEvent(
            new KeyboardEvent('keydown', { key: '≥', code: 'Period', altKey: true, bubbles: true }),
        )
        respond = OUTAGES[0]![1]
        await vi.advanceTimersByTimeAsync(2000)
        const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
        paths = []
        document.dispatchEvent(new Event('visibilitychange'))
        await vi.advanceTimersByTimeAsync(60_000)
        expect(paths).toEqual([])
        visibility.mockReturnValue('visible')
        respond = async (path) => answer(path)
        document.dispatchEvent(new Event('visibilitychange'))
        await vi.advanceTimersByTimeAsync(20_000)
        expect(paths.filter((path) => path === '/signal')).toHaveLength(1)
    })
})
