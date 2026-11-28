// @vitest-environment jsdom
import { fakeBrowser } from '@webext-core/fake-browser'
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
    ): Promise<void> {
        const check = vi
            .spyOn(BridgeClient.prototype, 'correctStream')
            .mockImplementation(async ({ text: checkedText }) => ({
                original: checkedText,
                suggestions: checkedText === text ? suggestions : [],
                score: 100,
            }))
        contentScript.main(context)
        await vi.waitFor(() => expect(field.getAttribute('spellcheck')).toBe('false'))
        field.value = text
        await fakeBrowser.runtime.onMessage.trigger(
            { type: 'TRIGGER_CHECK' },
            { id: fakeBrowser.runtime.id, url: fakeBrowser.runtime.getURL('/') },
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
            await accept(original, replacements, action)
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
})
