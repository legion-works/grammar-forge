// @vitest-environment jsdom
import { fakeBrowser } from 'wxt/testing/fake-browser'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ContentScriptContext } from 'wxt/utils/content-script-context'
import { BridgeClient } from '@/api/client'
import type { BridgeSuggestion } from '@/api/types'
import { setSettings, settingsItem } from '@/storage/settings'
import contentScript from './index'

const original = 'I cant gooo today.'
const replacements: BridgeSuggestion[] = [
    {
        span: { start: 2, end: 6 },
        replacement: 'cannot',
        model: 'harper',
        category: 'spelling',
        confidence: 0.98,
    },
    {
        span: { start: 7, end: 11 },
        replacement: 'go',
        model: 'harper',
        category: 'spelling',
        confidence: 0.97,
    },
    {
        span: { start: 12, end: 17 },
        replacement: 'tonight',
        model: 'harper',
        category: 'style',
        confidence: 0.6,
    },
]

describe('browser content script bulk accept', () => {
    let context: ContentScriptContext
    let field: HTMLTextAreaElement

    beforeEach(async () => {
        await setSettings({ checkMode: 'ondemand' })
        vi.useFakeTimers({
            toFake: ['setTimeout', 'clearTimeout', 'requestAnimationFrame', 'cancelAnimationFrame'],
        })
        vi.stubGlobal(
            'ResizeObserver',
            class {
                observe() {}
                disconnect() {}
            },
        )
        vi.stubGlobal('__GF_BUILD_SHA__', 'test')
        vi.stubGlobal('__GF_BUILD_TIME__', 'test')
        context = new ContentScriptContext('apply-all-test')
        field = document.createElement('textarea')
        document.body.append(field)
        field.focus()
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

    function click(root: ShadowRoot, selector: string): void {
        const button = root.querySelector<HTMLButtonElement>(selector)
        expect(button).not.toBeNull()
        button?.click()
    }

    async function accept(
        text: string,
        suggestions: BridgeSuggestion[],
        action: string,
        streaming = false,
    ): Promise<string> {
        const check = vi
            .spyOn(BridgeClient.prototype, 'correctStream')
            .mockImplementation(async ({ text: checkedText }, onFast) => {
                const result = { original: checkedText, suggestions: checkedText === text ? suggestions : [], score: 100 }
                if (streaming && checkedText === text) {
                    onFast(result)
                    return new Promise(() => {})
                }
                return result
            })
        contentScript.main(context)
        await vi.waitFor(() => expect(field.getAttribute('spellcheck')).toBe('false'))
        field.value = text
        await fakeBrowser.runtime.onMessage.trigger(
            { type: 'TRIGGER_CHECK' },
            { id: fakeBrowser.runtime.id, url: fakeBrowser.runtime.getURL('/') },
            vi.fn(),
        )

        const root = document.querySelector('[data-grammarforge-overlay]')!.shadowRoot!
        const orb = `.gf-orb__body[aria-label="${suggestions.length} grammar issues"]`
        await vi.waitFor(() => expect(root.querySelector(orb)).not.toBeNull())
        if (action === 'hotkey') {
            field.dispatchEvent(
                new KeyboardEvent('keydown', {
                    key: '.',
                    code: 'Period',
                    altKey: true,
                    bubbles: true,
                    cancelable: true,
                }),
            )
        } else {
            click(root, orb)
            click(root, action)
        }
        await vi.waitFor(() => expect(check.mock.calls.length).toBeGreaterThan(1))
        return JSON.stringify(check.mock.calls[0]![0])
    }

    it.each([
        ['panel Accept all', '[data-action="accept-all"]', 'I cannot go tonight.'],
        ['accept hotkey', 'hotkey', 'I cannot go tonight.'],
        ['high-confidence only', '[data-action="accept-high"]', 'I cannot go today.'],
        [
            'spelling category',
            '[data-action="accept-category"][data-category="spelling"]',
            'I cannot go today.',
        ],
    ])(
        '%s applies length-changing replacements at their original offsets',
        async (_label, action, expected) => {
            expect(await accept(original, replacements, action)).toBe(
                '{"text":"I cant gooo today.","picky":false,"source":"browser"}',
            )
            expect(field.value).toBe(expected)
        },
    )

    it('keeps a zero-width insertion at the end of a length-changing replacement', async () => {
        await accept(
            'Wel gooo.',
            [
                { span: { start: 0, end: 3 }, replacement: 'Well', model: 'harper' },
                { span: { start: 3, end: 3 }, replacement: ',', model: 'harper' },
                { span: { start: 4, end: 8 }, replacement: 'go', model: 'harper' },
            ],
            '[data-action="accept-all"]',
        )
        expect(field.value).toBe('Well, go.')
    })

    it('offers and applies normal fixes from the fast frame before the final response', async () => {
        await accept(original, replacements, '[data-action="accept-all"]', true)
        expect(field.value).toBe('I cannot go tonight.')
    })

    it.each([
        ['Apply All', '[data-action="accept-all"]', 'I cant go tonight.'],
        ['accept hotkey', 'hotkey', 'I cant go tonight.'],
        ['high-confidence accept', '[data-action="accept-high"]', 'I cant go today.'],
        ['category accept', '[data-action="accept-category"][data-category="spelling"]', 'I cant go today.'],
    ])('%s skips an advisory but still applies a real deletion', async (_label, action, expected) => {
        await setSettings({ advisorySuggestions: true })
        const advisory = { ...replacements[0]!, applyable: false, replacements: ['cannot', "can't"] }
        const deletion = { ...replacements[1]!, span: { start: 9, end: 11 }, replacement: '' }
        const body = await accept(original, [advisory, deletion, replacements[2]!], action)
        expect(field.value).toBe(expected)
        expect(body).toBe('{"text":"I cant gooo today.","picky":false,"source":"browser","advisory":true}')
    })

    it.each([[true, 'direct'], [false, 'direct'], [true, 'retained'], [true, 'removed']] as const)('requires an explicit candidate (available: %s, final: %s)', async (hasCandidates, final) => {
        const streamed = final !== 'direct'
        await setSettings({ advisorySuggestions: true })
        vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue(new DOMRect(10, 10, 150, 20))
        const signal = vi.spyOn(BridgeClient.prototype, 'signal').mockResolvedValue(undefined)
        const suggestions = [{ ...replacements[0]!, id: 42, applyable: false,
            replacement: hasCandidates ? 'cannot' : '', replacements: hasCandidates ? ['cannot', "can't"] : [] }]
        let finish = () => {}
        vi.spyOn(BridgeClient.prototype, 'correctStream').mockImplementation(async ({ text }, onFast) => {
            const result = { original: text, suggestions: text === original ? suggestions : [], score: 90 }
            if (!streamed || text !== original) return result
            onFast({ ...result, suggestions: suggestions.map((item) => ({ ...item, id: undefined })) })
            return new Promise((resolve) => {
                finish = () => resolve(final === 'removed'
                    ? { ...result, suggestions: [{ ...suggestions[0]!, applyable: undefined }] }
                    : result)
            })
        })
        contentScript.main(context)
        await vi.waitFor(() => expect(field.getAttribute('spellcheck')).toBe('false'))
        field.value = original
        await fakeBrowser.runtime.onMessage.trigger(
            { type: 'TRIGGER_CHECK' },
            { id: fakeBrowser.runtime.id, url: fakeBrowser.runtime.getURL('/') },
            vi.fn(),
        )
        const root = document.querySelector('[data-grammarforge-overlay]')!.shadowRoot!
        await vi.waitFor(() => expect(root.querySelector('.gf-u--advisory')).not.toBeNull())
        expect(root.querySelector('.gf-orb__body')?.getAttribute('title')).toContain('0 available fixes')
        const shortcut = new KeyboardEvent('keydown', { key: '.', code: 'Period', altKey: true, bubbles: true, cancelable: true })
        field.dispatchEvent(shortcut)
        expect(shortcut.defaultPrevented).toBe(false)
        expect(field.value).toBe(original)
        const openCard = () => field.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: 11, clientY: 11 }))
        const candidateSelector = '.gf-card [data-action="apply-alt"][data-index="1"]'
        openCard()
        const previewCandidate = streamed ? root.querySelector<HTMLButtonElement>(candidateSelector) : null
        previewCandidate?.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
        if (streamed) await vi.advanceTimersByTimeAsync(1100)
        expect([field.value, signal.mock.calls.length, previewCandidate?.disabled]).toEqual([original, 0, streamed ? true : undefined])
        if (streamed) {
            finish()
            await vi.advanceTimersByTimeAsync(0)
        }
        expect(root.querySelector('.gf-card') !== null).toBe(final !== 'removed')
        if (final === 'removed') return
        expect(root.querySelector('.gf-card [data-action="apply"]')).toBeNull()
        const card = root.querySelector('.gf-card')!
        card.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }))
        expect(field.value).toBe(original)
        expect(card.querySelectorAll('[data-action="apply-alt"]')).toHaveLength(hasCandidates ? 2 : 0)
        click(root, hasCandidates ? candidateSelector : '.gf-card [data-action="dismiss"]')
        expect(field.value).toBe(hasCandidates ? "I can't gooo today." : original)
        await vi.runOnlyPendingTimersAsync()
        expect(signal).toHaveBeenCalledExactlyOnceWith([hasCandidates
            ? { id: 42, action: 'accepted', category: 'spelling', source: 'browser', replacement: "can't" }
            : { id: 42, action: 'ignored', category: 'spelling', source: 'browser' },
        ])
    })

    it('closes the preview card when a newer check returns the same advisory', async () => {
        await setSettings({ advisorySuggestions: true })
        vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue(new DOMRect(10, 10, 150, 20))
        const suggestion = { ...replacements[0]!, id: 42, applyable: false, replacements: ['cannot'] }
        const result = { original, suggestions: [suggestion], score: 90 }
        let finish = () => {}
        vi.spyOn(BridgeClient.prototype, 'correctStream')
            .mockImplementationOnce(async (_request, onFast) => {
                onFast({ ...result, suggestions: [{ ...suggestion, id: undefined }] })
                return new Promise((resolve) => { finish = () => resolve(result) })
            })
            .mockResolvedValue(result)
        contentScript.main(context)
        await vi.waitFor(() => expect(field.getAttribute('spellcheck')).toBe('false'))
        field.value = original
        const triggerCheck = () => fakeBrowser.runtime.onMessage.trigger(
            { type: 'TRIGGER_CHECK' },
            { id: fakeBrowser.runtime.id, url: fakeBrowser.runtime.getURL('/') },
            vi.fn(),
        )
        await triggerCheck()
        const root = document.querySelector('[data-grammarforge-overlay]')!.shadowRoot!
        await vi.waitFor(() => expect(root.querySelector('.gf-u--advisory')).not.toBeNull())
        field.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: 11, clientY: 11 }))
        expect(root.querySelector<HTMLButtonElement>('.gf-card [data-action="apply-alt"]')?.disabled).toBe(true)

        await triggerCheck()
        await vi.advanceTimersByTimeAsync(0)
        expect(root.querySelector('.gf-u--advisory')).not.toBeNull()
        expect(root.querySelector('.gf-card')).toBeNull()
        finish()
        await vi.advanceTimersByTimeAsync(0)
        expect(root.querySelector('.gf-card')).toBeNull()
    })
})
