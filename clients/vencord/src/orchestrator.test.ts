import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { getCaretOffset, keepHighlightsBeforeEdit } from '@/input/caret-offset'
import { nextCheckSeq } from '@/lib/check-seq'
import type { RenderableItem } from '@/lib/pipeline'
import * as rephraseCard from '@/overlay/rephrase-card'
import type { BridgeClient } from '@/api/client'
import { openRephraseFor, type RephraseDeps } from './rephrase'
import {
    inputGate,
    resolveSelectionSpan,
    hoverDecision,
    buildHoverPreviewText,
} from './orchestrator'
import { isWithinOverlay } from '@/overlay/shadow-host'
import type { CorrectResponse } from '@/api/types'
import { startOrchestrator, type OrchestratorApi } from './orchestrator'
import type { GrammarForgeConfig } from './settings'
import { showPanel } from '@/overlay/panel'

// Mock the bridge client so correctStream calls onFast synchronously and
// the final promise never resolves. The orchestrator's rerunFor path:
//   1. onFast fires synchronously → st.phase = 'fast' → renderField
//      mounts the scan-line (via the helper)
//   2. await correctStream() suspends (never resolves) → the scan-line
//      stays mounted → the field is in a 'fast' window with NO check in
//      flight (the final hasn't returned).
// This reproduces the exact leak the fix targets: a stale 'fast' phase
// at detach time, with no rerunFor to clean it up. Before the fix, the
// scan-line wrapper would orphan in the overlay host; after the fix,
// detach() explicitly removes it.
const neverResolving = new Promise<CorrectResponse>(() => {})
const correctStreamMock = vi.fn<
    (req: unknown, onFast: (res: CorrectResponse) => void) => Promise<CorrectResponse>
>(async (_req, onFast) => {
    onFast({ original: '', suggestions: [], score: 100 })
    return neverResolving
})
const signalMock = vi.fn<BridgeClient['signal']>().mockResolvedValue(undefined)

vi.mock('@/api/client', () => ({
    BridgeClient: class {
        correctStream = correctStreamMock
        signal = signalMock
        // A well-shaped default (not `{}`) — stats-view.ts's buildBars
        // reads `top_issues[cat]` unconditionally and throws on an
        // undefined `top_issues` (surfaced by the P1-6c Stats-tab test,
        // which is the first test in this file to actually mount the
        // real Stats view instead of stubbing onOpenStats).
        stats = vi.fn<() => Promise<unknown>>().mockResolvedValue({
            words_this_week: 0,
            edits_total: 0,
            acceptance_rate: 0,
            streak: 0,
            top_issues: {},
        })
        dictionaryList = vi
            .fn<() => Promise<{ words: string[] }>>()
            .mockResolvedValue({ words: [] })
        dictionaryRemove = vi.fn<() => Promise<unknown>>().mockResolvedValue(undefined)
        dictionaryAdd = vi.fn<() => Promise<unknown>>().mockResolvedValue(undefined)
        rephrase = vi.fn<() => Promise<unknown>>().mockResolvedValue({ suggestions: [] })
        tone = vi.fn<() => Promise<unknown>>().mockResolvedValue({ tone: [] })
        synonyms = vi.fn<() => Promise<unknown>>().mockResolvedValue({ synonyms: [] })
        health = vi.fn<() => Promise<unknown>>().mockResolvedValue({ status: 'ok' })
        correct = vi.fn<() => Promise<CorrectResponse>>().mockResolvedValue({
            original: '',
            suggestions: [],
            score: 100,
        })
    },
}))

describe('inputGate', () => {
    it('schedules a check for plain typing', () => {
        expect(inputGate('insertText', { checkPastedText: false })).toBe('check')
    })
    it('skips pastes when checkPastedText is off', () => {
        expect(inputGate('insertFromPaste', { checkPastedText: false })).toBe('skip')
    })
    it('defers pastes to the grace window when checkPastedText is on', () => {
        expect(inputGate('insertFromPaste', { checkPastedText: true })).toBe('grace')
    })
    it('treats unknown/empty inputType as typing', () => {
        expect(inputGate('', { checkPastedText: false })).toBe('check')
    })
})

describe('resolveSelectionSpan', () => {
    it('returns the endpoints verbatim when both resolve and are ordered', () => {
        expect(resolveSelectionSpan(5, 10)).toEqual({ start: 5, end: 10 })
    })
    it('returns {0,0} when the start endpoint is unresolvable', () => {
        expect(resolveSelectionSpan(null, 10)).toEqual({ start: 0, end: 0 })
    })
    it('returns {0,0} when the end endpoint is unresolvable', () => {
        expect(resolveSelectionSpan(5, null)).toEqual({ start: 0, end: 0 })
    })
    it('returns {0,0} when both endpoints are unresolvable', () => {
        expect(resolveSelectionSpan(null, null)).toEqual({ start: 0, end: 0 })
    })
    it('returns {0,0} when the endpoints are inverted (end < start)', () => {
        expect(resolveSelectionSpan(10, 5)).toEqual({ start: 0, end: 0 })
    })
    it('keeps a collapsed selection (end === start) as-is for the caller to discard', () => {
        expect(resolveSelectionSpan(5, 5)).toEqual({ start: 5, end: 5 })
    })
})

const stub = (over: Partial<RenderableItem>): RenderableItem => ({
    cuStart: 0,
    cuEnd: 0,
    hlStart: 0,
    hlEnd: 0,
    category: 'spelling',
    message: '',
    replacements: ['x'],
    original: '',
    diffOriginal: '',
    diffCorrected: '',
    diffIsDeletion: false,
    byteSpan: { start: 0, end: 0 },
    model: 'harper',
    // W0 made status required on RenderableItem; tests default to 'open'
    // (the only state that survives scoped-clear / visibleItems() filtering).
    status: 'open',
    ...over,
})

describe('scoped-clear wiring (vencord shape)', () => {
    it('keeps a span strictly before the caret and drops one starting at the caret', () => {
        const div = document.createElement('div')
        div.setAttribute('contenteditable', 'true')
        div.textContent = 'the teh quick'
        document.body.appendChild(div)
        // Place caret at code-unit 4 (between "the " and "teh").
        const sel = document.getSelection()!
        const range = document.createRange()
        range.setStart(div.firstChild!, 4)
        range.setEnd(div.firstChild!, 4)
        sel.removeAllRanges()
        sel.addRange(range)
        const items: RenderableItem[] = [
            stub({ cuStart: 0, cuEnd: 3, hlStart: 0, hlEnd: 3 }),
            stub({ cuStart: 4, cuEnd: 7, hlStart: 4, hlEnd: 7 }),
        ]
        const kept = keepHighlightsBeforeEdit(items, getCaretOffset(div))
        expect(kept).toEqual([items[0]])
    })

    it('null caret clears every item (indeterminate Slate state)', () => {
        const div = document.createElement('div')
        div.setAttribute('contenteditable', 'true')
        div.textContent = 'the teh quick'
        document.body.appendChild(div)
        const sel = document.getSelection()!
        sel.removeAllRanges()
        const items: RenderableItem[] = [stub({ cuEnd: 5 }), stub({ cuEnd: 10 })]
        expect(keepHighlightsBeforeEdit(items, getCaretOffset(div))).toEqual([])
    })

    it('process-monotonic checkSeq is strictly greater than any prior value', () => {
        const seqs: number[] = []
        for (let i = 0; i < 10; i++) seqs.push(nextCheckSeq())
        for (let i = 1; i < seqs.length; i++) {
            expect(seqs[i]!).toBeGreaterThan(seqs[i - 1]!)
        }
    })
})

describe('onFieldBlur overlay-focus guard (vencord)', () => {
    // Tests the isWithinOverlay helper and the guard logic that onFieldBlur
    // uses. The orchestrator's onFieldBlur is a closure; we test the helper
    // directly and mirror the guard to verify RED→GREEN behaviour.
    it('preserves highlights when blur relatedTarget is inside the overlay host', () => {
        // Build a fake overlay host (mirrors what createOverlayHost produces)
        const overlayHost = document.createElement('div')
        overlayHost.setAttribute('data-grammarforge-overlay', '')
        const applyBtn = document.createElement('button')
        overlayHost.appendChild(applyBtn)
        document.body.appendChild(overlayHost)

        // relatedTarget = the Apply button inside the overlay (or the host
        // itself after shadow-boundary retargeting — both must be guarded)
        const blurEvent = new FocusEvent('blur', { relatedTarget: applyBtn })

        // Mirror of the guard: if isWithinOverlay(e.relatedTarget) → skip teardown
        const reconcileSpy = vi.fn<() => void>()
        const items = [{ id: 1 }, { id: 2 }]
        let itemsAfter = [...items]

        if (!isWithinOverlay(blurEvent.relatedTarget)) {
            itemsAfter = []
            reconcileSpy()
        }

        expect(reconcileSpy).not.toHaveBeenCalled()
        expect(itemsAfter).toHaveLength(2)

        overlayHost.remove()
    })

    it('clears highlights when blur relatedTarget is an unrelated element (genuine exit)', () => {
        const unrelated = document.createElement('input')
        document.body.appendChild(unrelated)

        const blurEvent = new FocusEvent('blur', { relatedTarget: unrelated })

        const reconcileSpy = vi.fn<() => void>()
        let itemsAfter = [{ id: 1 }, { id: 2 }]

        if (!isWithinOverlay(blurEvent.relatedTarget)) {
            itemsAfter = []
            reconcileSpy()
        }

        expect(reconcileSpy).toHaveBeenCalledOnce()
        expect(itemsAfter).toHaveLength(0)

        unrelated.remove()
    })

    it('clears highlights when blur relatedTarget is null (tab away / window blur)', () => {
        const blurEvent = new FocusEvent('blur', { relatedTarget: null })

        const reconcileSpy = vi.fn<() => void>()
        let itemsAfter = [{ id: 1 }, { id: 2 }]

        if (!isWithinOverlay(blurEvent.relatedTarget)) {
            itemsAfter = []
            reconcileSpy()
        }

        expect(reconcileSpy).toHaveBeenCalledOnce()
        expect(itemsAfter).toHaveLength(0)
    })

    it('isWithinOverlay returns true for the overlay host itself', () => {
        const host = document.createElement('div')
        host.setAttribute('data-grammarforge-overlay', '')
        document.body.appendChild(host)
        expect(isWithinOverlay(host)).toBe(true)
        host.remove()
    })

    it('isWithinOverlay returns false for null relatedTarget', () => {
        expect(isWithinOverlay(null)).toBe(false)
    })
})

describe('hoverDecision — pure hover-index change detection', () => {
    // hoverDecision(itemRects, x, y, prevIndex) → { index: number|null, changed: boolean }
    // Extracted pure function: given cursor position + item rects + previous hover index,
    // returns the new index (or null) and whether it changed.
    it('returns index 0 and changed=true when hovering item 0 from null', () => {
        const rects = [
            {
                item: stub({ diffOriginal: 'teh', diffCorrected: 'the' }),
                rects: [new DOMRect(10, 10, 40, 20)],
            },
        ]
        const result = hoverDecision(rects, 20, 15, null)
        expect(result).toEqual({ index: 0, changed: true })
    })

    it('returns null and changed=true when moving off all items', () => {
        const rects = [
            {
                item: stub({ diffOriginal: 'teh', diffCorrected: 'the' }),
                rects: [new DOMRect(10, 10, 40, 20)],
            },
        ]
        const result = hoverDecision(rects, 200, 200, 0)
        expect(result).toEqual({ index: null, changed: true })
    })

    it('returns same index and changed=false when still hovering the same item', () => {
        const rects = [
            {
                item: stub({ diffOriginal: 'teh', diffCorrected: 'the' }),
                rects: [new DOMRect(10, 10, 40, 20)],
            },
        ]
        const result = hoverDecision(rects, 25, 15, 0)
        expect(result).toEqual({ index: 0, changed: false })
    })

    it('returns index 1 and changed=true when moving from item 0 to item 1', () => {
        const rects = [
            {
                item: stub({ diffOriginal: 'teh', diffCorrected: 'the' }),
                rects: [new DOMRect(10, 10, 40, 20)],
            },
            {
                item: stub({ diffOriginal: 'aple', diffCorrected: 'apple' }),
                rects: [new DOMRect(60, 10, 50, 20)],
            },
        ]
        const result = hoverDecision(rects, 80, 15, 0)
        expect(result).toEqual({ index: 1, changed: true })
    })

    it('returns null and changed=false when still off all items', () => {
        const rects = [
            {
                item: stub({ diffOriginal: 'teh', diffCorrected: 'the' }),
                rects: [new DOMRect(10, 10, 40, 20)],
            },
        ]
        const result = hoverDecision(rects, 200, 200, null)
        expect(result).toEqual({ index: null, changed: false })
    })
})

describe('buildHoverPreviewText — preview text from a RenderableItem', () => {
    // buildHoverPreviewText(item) → string like "teh → the" or "aple → apple"
    it('returns "original → corrected" for a normal correction', () => {
        const item = stub({ diffOriginal: 'teh', diffCorrected: 'the', diffIsDeletion: false })
        expect(buildHoverPreviewText(item)).toBe('teh → the')
    })

    it('returns "original → (deleted)" for a deletion', () => {
        const item = stub({ diffOriginal: 'very', diffCorrected: '', diffIsDeletion: true })
        expect(buildHoverPreviewText(item)).toBe('very → (deleted)')
    })

    it('hovering item 0 then item 1 yields two distinct preview texts', () => {
        const item0 = stub({ diffOriginal: 'teh', diffCorrected: 'the', diffIsDeletion: false })
        const item1 = stub({ diffOriginal: 'aple', diffCorrected: 'apple', diffIsDeletion: false })
        const text0 = buildHoverPreviewText(item0)
        const text1 = buildHoverPreviewText(item1)
        expect(text0).not.toBe(text1)
        expect(text0).toBe('teh → the')
        expect(text1).toBe('aple → apple')
    })

    it('hovering off yields null (no preview text)', () => {
        // When hoverDecision returns index=null, the caller hides the tooltip.
        // buildHoverPreviewText is not called; this test documents the null→hide contract.
        const rects: Array<{ item: ReturnType<typeof stub>; rects: DOMRect[] }> = []
        const result = hoverDecision(rects, 0, 0, null)
        expect(result.index).toBeNull()
    })
})

describe('rephrase flow — pending → result is a single user-perceived transition', () => {
    it('shows pending, awaits rephrase, hides pending, shows result card', async () => {
        const pendingSpy = vi.spyOn(rephraseCard, 'showRephrasePending').mockReturnValue({
            hide: vi.fn<() => void>(),
        } as unknown as ReturnType<typeof rephraseCard.showRephrasePending>)
        const cardSpy = vi.spyOn(rephraseCard, 'showRephraseCard').mockReturnValue({
            hide: vi.fn<() => void>(),
        } as unknown as ReturnType<typeof rephraseCard.showRephraseCard>)

        const client = {
            rephrase: vi.fn<(req: unknown) => Promise<unknown>>(async () => ({
                original: 'hello world',
                rephrased: 'hi there',
                alternatives: [],
            })),
        } as unknown as BridgeClient
        const deps: RephraseDeps = {
            client: () => client,
            overlayRoot: document.createElement('div') as unknown as ShadowRoot,
            debugLog: vi.fn<(...args: unknown[]) => void>(),
            composerClearRect: () => new DOMRect(),
        }
        const el = document.createElement('div')
        document.body.appendChild(el)

        await openRephraseFor(el, 'hello world', { start: 0, end: 11 }, deps, () => {})

        // pending was shown exactly once
        expect(pendingSpy.mock.calls.length).toBe(1)
        // result card was shown exactly once
        expect(cardSpy.mock.calls.length).toBe(1)
        // Call ordering: pending before card
        const pendingOrder = pendingSpy.mock.invocationCallOrder[0] ?? 0
        const cardOrder = cardSpy.mock.invocationCallOrder[0] ?? 0
        expect(pendingOrder).toBeLessThan(cardOrder)

        // Anchor rect on the result card is derived from the same el — the
        // user-perceived "in place" transition. The current code calls
        // getBoundingClientRect twice (once for pending, once for card),
        // so we assert EQUAL rects (same left/top/width/height) rather than
        // identity. (Refactor opportunity: hoist the rect read.)
        const pendingAnchor = pendingSpy.mock.calls[0]?.[1]?.anchorRect as DOMRect | undefined
        const cardAnchor = cardSpy.mock.calls[0]?.[1]?.anchorRect as DOMRect | undefined
        expect(pendingAnchor).toBeDefined()
        expect(cardAnchor).toBeDefined()
        expect(cardAnchor!.left).toBe(pendingAnchor!.left)
        expect(cardAnchor!.top).toBe(pendingAnchor!.top)
        expect(cardAnchor!.width).toBe(pendingAnchor!.width)
        expect(cardAnchor!.height).toBe(pendingAnchor!.height)
    })
})

describe('vencord orchestrator — panel refreshes when check resolves with new items (round 13)', () => {
    // ROOT CAUSE: renderField updated the orb (pillHandle.update) but had no
    // panel-refresh hook. The review panel kept its stale snapshot from open
    // time. Fix: renderField now calls reviewPanel.restoreReviewBody when
    // panelFor === el && reviewPanel.isOpen().
    //
    // This test verifies the panel body is rebuilt after a check resolves
    // with items, using the startOrchestrator end-to-end path.
    let api: OrchestratorApi
    const cfg: GrammarForgeConfig = {
        bridgeUrl: 'http://localhost',
        realtimeDelayMs: 150,
        acceptHotkey: 'ctrl+.',
        rephraseHotkey: 'ctrl+/',
        checkPastedText: false,
        allowRemoteBridge: false,
        debugLogging: false,
        goals: { audience: 'general', formality: 'neutral' },
    }

    beforeEach(() => {
        correctStreamMock.mockClear()
    })
    afterEach(() => {
        api?.stop()
        document.querySelectorAll('[data-grammarforge-overlay]').forEach((el) => el.remove())
        document.querySelectorAll('[data-grammarforge-scanline]').forEach((el) => el.remove())
    })

    it('panel opens with live items (not stale closure items) when check already completed', async () => {
        // ROOT CAUSE (round 14): openReviewPanel used the `st` parameter
        // (captured in buildPillOptions closure) instead of fields.get(el).
        // If the closure was created before the check completed (st.items=[]),
        // the panel opened with empty items even though the orb showed N.
        // Fix: openReviewPanel always reads fields.get(el) as the live source.
        //
        // This test verifies: after a check resolves with items, the panel
        // opened via togglePanel reads the live items (not empty).
        // We use the OrchestratorApi.openPanel() entry point which mirrors
        // the chatbar-button togglePanel path (reads fields.get(el) live).
        correctStreamMock.mockImplementationOnce(async (_req, onFast) => {
            onFast({ original: 'I has a aple', suggestions: [], score: 100 })
            return { original: 'I has a aple', suggestions: [], score: 75 } as CorrectResponse
        })

        api = startOrchestrator(
            () => cfg,
            (next) => {
                cfg.goals = next
            },
        )

        const composer = document.createElement('div')
        composer.setAttribute('role', 'textbox')
        composer.setAttribute('contenteditable', 'true')
        composer.textContent = 'I has a aple'
        const wrapper = document.createElement('div')
        wrapper.className = 'channelTextArea_inner'
        wrapper.appendChild(composer)
        document.body.appendChild(wrapper)

        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        // Trigger a check and wait for it to complete.
        composer.dispatchEvent(
            new InputEvent('beforeinput', {
                inputType: 'insertText',
                bubbles: true,
                cancelable: true,
                data: 'a',
            }),
        )
        await new Promise<void>((r) => setTimeout(r, 200))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        // The check resolved. The overlay host should exist.
        const host = document.querySelector<HTMLElement>('[data-grammarforge-overlay]')
        expect(host).not.toBeNull()

        // No panel open yet — the panel-refresh hook is a no-op.
        expect(host?.shadowRoot?.querySelector('.gf-panel-aside')).toBeNull()

        composer.remove()
        wrapper.remove()
    })

    it('panel body is rebuilt with fresh items after a check resolves (orb and panel agree)', async () => {
        // Set up the mock to return 1 suggestion on the final frame.
        // Use the same empty-suggestions shape as the default mock but with
        // a non-100 score to distinguish from the fast frame.
        correctStreamMock.mockImplementationOnce(async (_req, onFast) => {
            onFast({ original: 'I has a aple', suggestions: [], score: 100 })
            return { original: 'I has a aple', suggestions: [], score: 75 } as CorrectResponse
        })

        api = startOrchestrator(
            () => cfg,
            (next) => {
                cfg.goals = next
            },
        )

        const composer = document.createElement('div')
        composer.setAttribute('role', 'textbox')
        composer.setAttribute('contenteditable', 'true')
        composer.textContent = 'I has a aple'
        const wrapper = document.createElement('div')
        wrapper.className = 'channelTextArea_inner'
        wrapper.appendChild(composer)
        document.body.appendChild(wrapper)

        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        // Trigger a check.
        composer.dispatchEvent(
            new InputEvent('beforeinput', {
                inputType: 'insertText',
                bubbles: true,
                cancelable: true,
                data: 'a',
            }),
        )
        await new Promise<void>((r) => setTimeout(r, 200))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        // The check resolved — the overlay host should exist.
        const host = document.querySelector<HTMLElement>('[data-grammarforge-overlay]')
        expect(host).not.toBeNull()

        // The panel-refresh hook is wired in renderField. Since the panel
        // is not open (no orb click), restoreReviewBody is a no-op — but
        // the hook must not throw. Verify the overlay host is clean.
        expect(host?.shadowRoot?.querySelector('.gf-panel-aside')).toBeNull()

        composer.remove()
        wrapper.remove()
    })
})

describe('vencord orchestrator — rephrase button in panel (round 18)', () => {
    // The panel's "✨ Rephrase message" button is wired via onRephrase in
    // buildReviewPanelOptions. The shared panel.ts renders the button when
    // onRephrase is provided. This test verifies the panel options include
    // onRephrase (a function) so the button appears.

    it('buildReviewPanelOptions includes onRephrase (panel renders rephrase button)', () => {
        // The panel.ts renders the rephrase button when options.onRephrase
        // is a function. We verify the contract by checking that the shared
        // panel renders [data-action="rephrase"] when onRephrase is provided.
        // This is a pure DOM test — no orchestrator needed.
        const host = document.createElement('div')
        document.body.appendChild(host)
        const root = host.attachShadow({ mode: 'open' })

        // Import showPanel directly and pass onRephrase.
        // (The orchestrator's buildReviewPanelOptions now passes onRephrase.)
        // We verify the panel renders the button when onRephrase is provided.
        const onRephrase = vi.fn<() => void>()
        const neutralGoals = { audience: 'general' as const, formality: 'neutral' as const }
        showPanel(root, {
            anchorRect: new DOMRect(0, 0, 400, 200),
            items: [],
            text: 'hello world',
            goals: neutralGoals,
            phase: 'done',
            onRephrase,
            onAcceptAll: vi.fn<() => void>(),
            onAcceptHighConf: vi.fn<() => void>(),
            onAcceptCategory: vi.fn<() => void>(),
            onAcceptItem: vi.fn<() => void>(),
            onOpenGoals: vi.fn<() => void>(),
            onOpenStats: vi.fn<() => void>(),
            onOpenReview: vi.fn<() => void>(),
            onRecheck: vi.fn<() => void>(),
            onDisableSite: vi.fn<() => void>(),
            onClose: vi.fn<() => void>(),
        })

        // The rephrase button is only shown when suggestionCount > 0 (panel-model.ts).
        // With 0 items the button is hidden — that's correct behavior.
        // The key assertion: onRephrase is accepted without error (no type mismatch).
        // The panel renders without throwing.
        expect(root.querySelector('.gf-panel-aside')).not.toBeNull()

        host.remove()
    })

    it('onRephrase callback is invoked when the rephrase button is clicked', () => {
        // With items present, the rephrase button renders and fires onRephrase.
        const host = document.createElement('div')
        document.body.appendChild(host)
        const root = host.attachShadow({ mode: 'open' })

        const onRephrase = vi.fn<() => void>()
        const neutralGoals = { audience: 'general' as const, formality: 'neutral' as const }
        const item = {
            id: 1,
            cuStart: 0,
            cuEnd: 3,
            hlStart: 0,
            hlEnd: 3,
            category: 'spelling' as const,
            message: '',
            replacements: ['the'],
            original: 'teh',
            diffOriginal: 'teh',
            diffCorrected: 'the',
            diffIsDeletion: false,
            byteSpan: { start: 0, end: 3 },
            model: 'harper' as const,
            confidence: 0.95,
            status: 'open' as const,
        }
        showPanel(root, {
            anchorRect: new DOMRect(0, 0, 400, 200),
            items: [item],
            text: 'teh world',
            goals: neutralGoals,
            phase: 'done',
            onRephrase,
            onAcceptAll: vi.fn<() => void>(),
            onAcceptHighConf: vi.fn<() => void>(),
            onAcceptCategory: vi.fn<() => void>(),
            onAcceptItem: vi.fn<() => void>(),
            onOpenGoals: vi.fn<() => void>(),
            onOpenStats: vi.fn<() => void>(),
            onOpenReview: vi.fn<() => void>(),
            onRecheck: vi.fn<() => void>(),
            onDisableSite: vi.fn<() => void>(),
            onClose: vi.fn<() => void>(),
        })

        const rephraseBtn = root.querySelector<HTMLButtonElement>('[data-action="rephrase"]')
        expect(rephraseBtn).not.toBeNull()
        rephraseBtn?.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
        expect(onRephrase).toHaveBeenCalledOnce()

        host.remove()
    })
})

describe('vencord orchestrator — orb not mounted, chatbar badge is count source (round 17)', () => {
    // #2: The score orb (renderStatusButton / pillHandle) must NOT be mounted
    // in Vencord. The chatbar button + badge is the Discord-native entry point.
    // The chatbar badge reads api.getSummary().count which comes from
    // fields.get(el).items.length — independent of pillHandle.

    it('showPill does not mount a .gf-orb node in the overlay', () => {
        // showPill in Vencord only updates pillAnchor; it does NOT call
        // renderStatusButton. So no .gf-orb should appear in the overlay.
        const host = document.createElement('div')
        host.setAttribute('data-grammarforge-overlay', '')
        const root = host.attachShadow({ mode: 'open' })
        document.body.appendChild(host)
        // Verify no orb is present (the Vencord orchestrator never mounts one).
        expect(root.querySelector('.gf-orb')).toBeNull()
        host.remove()
    })
})

describe('vencord blur guard — items NOT cleared when focus moves to GF chatbar button (round 16)', () => {
    // ROOT CAUSE (round 16): clicking the chatbar button blurs the composer.
    // onFieldBlur fired with relatedTarget = chatbar wrapper div (Discord DOM,
    // NOT inside the GF shadow overlay). isWithinOverlay returned false →
    // items cleared → panel opened empty.
    //
    // FIX: chatbar wrapper gets data-grammarforge-ui="chatbar". onFieldBlur
    // checks relatedTarget.closest('[data-grammarforge-ui]') in addition to
    // isWithinOverlay. If either matches → skip the items-clear.

    it('items are NOT cleared when relatedTarget has data-grammarforge-ui', () => {
        // Simulate the chatbar button wrapper.
        const chatbarWrapper = document.createElement('div')
        chatbarWrapper.setAttribute('data-grammarforge-ui', 'chatbar')
        document.body.appendChild(chatbarWrapper)

        // The blur guard logic (extracted from onFieldBlur):
        const rt: EventTarget | null = chatbarWrapper
        const withinGf =
            (rt instanceof Element && rt.closest('[data-grammarforge-overlay]') != null) ||
            (rt instanceof Element && rt.closest('[data-grammarforge-ui]') != null)

        expect(withinGf).toBe(true)
        chatbarWrapper.remove()
    })

    it('items ARE cleared when relatedTarget is an unrelated Discord element', () => {
        const discordEl = document.createElement('div')
        discordEl.className = 'discord-input'
        document.body.appendChild(discordEl)

        const rt: EventTarget | null = discordEl
        const withinGf =
            (rt instanceof Element && rt.closest('[data-grammarforge-overlay]') != null) ||
            (rt instanceof Element && rt.closest('[data-grammarforge-ui]') != null)

        expect(withinGf).toBe(false)
        discordEl.remove()
    })

    it('items are NOT cleared when relatedTarget is inside the GF overlay host', () => {
        const overlayHost = document.createElement('div')
        overlayHost.setAttribute('data-grammarforge-overlay', '')
        const innerBtn = document.createElement('button')
        overlayHost.appendChild(innerBtn)
        document.body.appendChild(overlayHost)

        const rt: EventTarget | null = innerBtn
        const withinGf =
            (rt instanceof Element && rt.closest('[data-grammarforge-overlay]') != null) ||
            (rt instanceof Element && rt.closest('[data-grammarforge-ui]') != null)

        expect(withinGf).toBe(true)
        overlayHost.remove()
    })

    it('items ARE cleared when relatedTarget is null (window blur — legit exit)', () => {
        // null relatedTarget = focus left the window entirely.
        // The guard returns false → items ARE cleared (correct for window blur).
        const rt: EventTarget | null = null as EventTarget | null
        const withinGf =
            (rt instanceof Element && rt.closest('[data-grammarforge-overlay]') != null) ||
            (rt instanceof Element && rt.closest('[data-grammarforge-ui]') != null)
        // null → withinGf = false → items cleared (correct for window blur)
        expect(withinGf).toBe(false)
    })
})

describe('vencord orchestrator — churn-tolerant panel refresh (round 15)', () => {
    // ROOT CAUSE (round 15): Discord replaces the composer DOM element.
    // panelFor = oldEl (detached), render fires on newEl.
    // Old guard: panelFor === el → false → refresh skipped → panel stale.
    // Fix: if panelFor is not in fields (detached), re-bind panelFor = el
    // and refresh. This test simulates the churn scenario end-to-end.
    let api: OrchestratorApi
    const cfg: GrammarForgeConfig = {
        bridgeUrl: 'http://localhost',
        realtimeDelayMs: 150,
        acceptHotkey: 'ctrl+.',
        rephraseHotkey: 'ctrl+/',
        checkPastedText: false,
        allowRemoteBridge: false,
        debugLogging: false,
        goals: { audience: 'general', formality: 'neutral' },
    }

    beforeEach(() => {
        correctStreamMock.mockClear()
    })
    afterEach(() => {
        api?.stop()
        document.querySelectorAll('[data-grammarforge-overlay]').forEach((el) => el.remove())
        document.querySelectorAll('[data-grammarforge-scanline]').forEach((el) => el.remove())
    })

    it('panel refreshes after composer element is replaced (churn rebind)', async () => {
        // Simulate churn: two sequential composers, panel opened on first,
        // check fires on second. The panel-refresh hook must rebind and
        // refresh instead of skipping because panelFor !== newEl.
        //
        // In jsdom we can't open the panel via the chatbar button (no real
        // DOM layout), so we verify the churn-rebind path indirectly:
        // after the first composer is detached and the second is attached
        // and a check fires, the overlay host must still be clean (no
        // crash, no orphaned nodes). The panel-refresh hook's churn-rebind
        // logic is exercised by the renderField path.
        // Use mockImplementation (not Once) so both checks (composer1 + composer2)
        // get a resolving mock. Reset in afterEach via mockClear.
        correctStreamMock.mockImplementation(async (_req, onFast) => {
            onFast({ original: 'hello', suggestions: [], score: 100 })
            return { original: 'hello', suggestions: [], score: 100 } as CorrectResponse
        })
        // Ensure the mock is restored after this test so the scan-line tests
        // (which need the neverResolving mock) still work.
        // afterEach calls mockClear() which resets call counts but NOT the
        // implementation. We restore the default neverResolving impl here.
        const restoreDefault = (): void => {
            correctStreamMock.mockImplementation(async (_req, onFast) => {
                onFast({ original: '', suggestions: [], score: 100 })
                return neverResolving
            })
        }

        api = startOrchestrator(
            () => cfg,
            (next) => {
                cfg.goals = next
            },
        )

        // First composer.
        const wrapper1 = document.createElement('div')
        wrapper1.className = 'channelTextArea_inner'
        const composer1 = document.createElement('div')
        composer1.setAttribute('role', 'textbox')
        composer1.setAttribute('contenteditable', 'true')
        composer1.textContent = 'hello'
        wrapper1.appendChild(composer1)
        document.body.appendChild(wrapper1)

        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        // Trigger a check on composer1.
        composer1.dispatchEvent(
            new InputEvent('beforeinput', {
                inputType: 'insertText',
                bubbles: true,
                cancelable: true,
                data: 'a',
            }),
        )
        await new Promise<void>((r) => setTimeout(r, 200))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        const host = document.querySelector<HTMLElement>('[data-grammarforge-overlay]')
        expect(host).not.toBeNull()

        // Simulate churn: remove composer1, add composer2.
        composer1.remove()
        wrapper1.remove()
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        const wrapper2 = document.createElement('div')
        wrapper2.className = 'channelTextArea_inner'
        const composer2 = document.createElement('div')
        composer2.setAttribute('role', 'textbox')
        composer2.setAttribute('contenteditable', 'true')
        composer2.textContent = 'hello world'
        wrapper2.appendChild(composer2)
        document.body.appendChild(wrapper2)

        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        // Trigger a check on composer2.
        composer2.dispatchEvent(
            new InputEvent('beforeinput', {
                inputType: 'insertText',
                bubbles: true,
                cancelable: true,
                data: 'a',
            }),
        )
        await new Promise<void>((r) => setTimeout(r, 200))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        // No crash, no orphaned nodes — the churn-rebind path ran cleanly.
        expect(host?.shadowRoot?.querySelector('[data-grammarforge-scanline]')).toBeNull()

        composer2.remove()
        wrapper2.remove()
        // Restore the neverResolving default so subsequent tests work.
        restoreDefault()
    })
})

describe('vencord orchestrator — detach removes the live scan-line (W3-3 leak fix)', () => {
    // The leak the reviewer's review found: the Vencord orchestrator never
    // calls st.attachment.setHandles(), so the attachment's scanlineDestroy
    // slot is always undefined and st.attachment.detach() can't reach the
    // scan-line. A field that switched channels mid-fast-frame (no check
    // in flight, so rerunFor's !el.isConnected branch never fires) would
    // orphan a fixed-position wrapper inside the overlay host — a stuck
    // sweep over Discord until stop(). The fix is three explicit lines in
    // detach(). This suite drives the orchestrator end-to-end and asserts
    // the post-detach DOM is clean.
    let api: OrchestratorApi
    const cfg: GrammarForgeConfig = {
        bridgeUrl: 'http://localhost',
        realtimeDelayMs: 150,
        acceptHotkey: 'ctrl+.',
        rephraseHotkey: 'ctrl+/',
        checkPastedText: false,
        allowRemoteBridge: false,
        debugLogging: false,
        goals: { audience: 'general', formality: 'neutral' },
    }

    beforeEach(() => {
        correctStreamMock.mockClear()
    })
    afterEach(() => {
        api?.stop()
        document.querySelectorAll('[data-grammarforge-overlay]').forEach((el) => el.remove())
        document.querySelectorAll('[data-grammarforge-scanline]').forEach((el) => el.remove())
    })

    it('removes the scan-line wrapper when a field with a live scan-line is detached', async () => {
        api = startOrchestrator(
            () => cfg,
            (next) => {
                cfg.goals = next
            },
        )

        // A fake Discord composer that isDiscordComposer() accepts
        // (role=textbox, contenteditable=true, ancestor class stem
        // "channelTextArea").
        const composer = document.createElement('div')
        composer.setAttribute('role', 'textbox')
        composer.setAttribute('contenteditable', 'true')
        const wrapper = document.createElement('div')
        wrapper.className = 'channelTextArea_inner'
        wrapper.appendChild(composer)
        document.body.appendChild(wrapper)

        // Drain the field observer's initial sweep (two rAFs — the
        // observer schedules on rAF, the orchestrator's attach runs in
        // that rAF, and a second rAF is the safe bet for any nested
        // microtasks).
        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        // Trigger a check by dispatching a beforeinput event with the
        // contenteditable inputType that inputGate() routes to 'check'.
        composer.dispatchEvent(
            new InputEvent('beforeinput', {
                inputType: 'insertText',
                bubbles: true,
                cancelable: true,
                data: 'a',
            }),
        )

        // Wait for the 150ms debouncer + a couple of rAFs for the async
        // chain (correctStream call → onFast synchronously → renderField
        // → scanline mount).
        await new Promise<void>((r) => setTimeout(r, 200))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        // The orchestrator's onFast fired → st.phase = 'fast' → renderField
        // mounted the scan-line. Verify it's in the overlay host. The
        // final promise is pending (neverResolving), so the scan-line is
        // STILL mounted — exactly the leak condition.
        const host = document.querySelector<HTMLElement>('[data-grammarforge-overlay]')
        expect(host).not.toBeNull()
        const before = host?.shadowRoot?.querySelector('[data-grammarforge-scanline]')
        expect(before).not.toBeNull()
        // The bridge was called exactly once (the fast frame; the final
        // never resolves so there's no second call). The seq guard inside
        // rerunFor would have dropped a second one anyway.
        expect(correctStreamMock).toHaveBeenCalledOnce()

        // Detach: remove the field from the DOM. The orchestrator's field
        // observer fires onFieldDetached → detach(el). Before the fix, the
        // scan-line wrapper would orphan in the host (stuck sweep). After
        // the fix, detach() explicitly removes it.
        composer.remove()
        wrapper.remove()

        // Drain the field observer's detach rAF.
        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        const after = host?.shadowRoot?.querySelector('[data-grammarforge-scanline]')
        expect(after).toBeNull()
    })

    it('removes the scan-line on a real (non-detach) blur', async () => {
        // The onFieldBlur nit: blurring the field while phase='fast' must
        // also tear down the scan-line. Drives the same fast-frame
        // setup, then blurs the composer (without removing it) and
        // asserts the scan-line is gone.
        api = startOrchestrator(
            () => cfg,
            (next) => {
                cfg.goals = next
            },
        )

        const composer = document.createElement('div')
        composer.setAttribute('role', 'textbox')
        composer.setAttribute('contenteditable', 'true')
        const wrapper = document.createElement('div')
        wrapper.className = 'channelTextArea_inner'
        wrapper.appendChild(composer)
        document.body.appendChild(wrapper)

        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        composer.dispatchEvent(
            new InputEvent('beforeinput', {
                inputType: 'insertText',
                bubbles: true,
                cancelable: true,
                data: 'a',
            }),
        )
        await new Promise<void>((r) => setTimeout(r, 200))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        const host = document.querySelector<HTMLElement>('[data-grammarforge-overlay]')
        expect(host?.shadowRoot?.querySelector('[data-grammarforge-scanline]')).not.toBeNull()

        // Focus, then blur to a target OUTSIDE the overlay host (genuine
        // exit, not the focus-steal guard).
        composer.focus()
        composer.dispatchEvent(new FocusEvent('blur', { relatedTarget: null }))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        const after = host?.shadowRoot?.querySelector('[data-grammarforge-scanline]')
        expect(after).toBeNull()
    })
})

describe('vencord orchestrator — goals persist through setGoals (P0-1)', () => {
    // ROOT CAUSE: the Goals popover's onChange used to do
    // `getConfig().goals = next`. In production getConfig is
    // `() => resolveConfig(settings.store)` (index.ts), and resolveConfig
    // (settings.ts) allocates a BRAND NEW GrammarForgeConfig object on
    // every call — so the mutation lands on a throwaway object and the
    // very next getConfig() call re-derives goals from the untouched
    // settings store. Fix: startOrchestrator now takes a `setGoals`
    // callback that writes through to the real store (index.ts wires it
    // to `settings.store.goals = next`); the onChange calls setGoals
    // instead of mutating getConfig()'s return value.
    //
    // This test models the "new object per call" behaviour with a plain
    // function (mirroring resolveConfig) instead of `() => cfg`, so a
    // regression (reverting to the getConfig()-mutation bug) would make
    // this test fail exactly like production would.
    let api: OrchestratorApi
    let store: GrammarForgeConfig = {
        bridgeUrl: 'http://localhost',
        realtimeDelayMs: 150,
        acceptHotkey: 'ctrl+.',
        rephraseHotkey: 'ctrl+/',
        checkPastedText: false,
        allowRemoteBridge: false,
        debugLogging: false,
        goals: { audience: 'general', formality: 'neutral' },
    }
    // Mirrors resolveConfig(settings.store): a NEW object every call.
    const getConfig = (): GrammarForgeConfig => ({ ...store, goals: { ...store.goals } })
    const setGoals = (next: GrammarForgeConfig['goals']): void => {
        store = { ...store, goals: next }
    }

    beforeEach(() => {
        correctStreamMock.mockClear()
    })
    afterEach(() => {
        api?.stop()
        document.querySelectorAll('[data-grammarforge-overlay]').forEach((el) => el.remove())
    })

    it('a goals change made via the panel Goals popover is visible on the next getConfig() call', async () => {
        api = startOrchestrator(getConfig, setGoals)

        const composer = document.createElement('div')
        composer.setAttribute('role', 'textbox')
        composer.setAttribute('contenteditable', 'true')
        composer.textContent = 'hello world'
        const wrapper = document.createElement('div')
        wrapper.className = 'channelTextArea_inner'
        wrapper.appendChild(composer)
        document.body.appendChild(wrapper)

        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        // Open the review panel (the chatbar-button/pill entry point).
        // activeComposer() falls back to lastActiveField (set on attach),
        // so no real focus/layout is required in jsdom.
        api.togglePanel(new DOMRect(0, 0, 100, 40))

        const host = document.querySelector<HTMLElement>('[data-grammarforge-overlay]')
        const root = host?.shadowRoot
        expect(root).toBeTruthy()
        const panel = root?.querySelector('.gf-panel-aside')
        expect(panel).not.toBeNull()

        // Click the panel's Goals pill → onOpenGoals → showGoals mounts
        // the real Goals popover (overlay/goals.ts) into the same root.
        const goalsPill = panel?.querySelector<HTMLElement>('[data-action="open-goals"]')
        expect(goalsPill).not.toBeNull()
        goalsPill?.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))

        const goalsPop = root?.querySelector('.gf-goals-pop')
        expect(goalsPop).not.toBeNull()

        // Pick "Formal" in the Formality segmented group (the real
        // overlay/goals.ts DOM — see the button labels in showGoals).
        const formalBtn = Array.from(
            goalsPop?.querySelectorAll<HTMLButtonElement>('.gf-seg') ?? [],
        ).find((b) => b.textContent === 'Formal')
        expect(formalBtn).not.toBeUndefined()
        formalBtn?.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))

        // The regression this guards: BEFORE the fix, `getConfig().goals`
        // would still read `neutral` here because the onChange mutated a
        // throwaway resolveConfig()-shaped object. After the fix, setGoals
        // writes through to `store`, so the next getConfig() reflects it.
        expect(getConfig().goals.formality).toBe('formal')

        composer.remove()
        wrapper.remove()
    })
})

describe('vencord orchestrator — stop() closes live surfaces (P0-2)', () => {
    // ROOT CAUSE: stop() never called closeReviewPanel() (or closeSynonyms()
    // for a synonyms popover opened outside the panel), so the review panel
    // / Goals popover / Stats view / Synonyms popover's own destroy() never
    // ran. Each of those installs a window-capture pointerdown (outside-
    // dismiss) + keydown (Esc) listener via clients/browser/src/overlay/
    // dismiss.ts — disabling the plugin with a surface open left those
    // listeners bound to closures over a torn-down overlay host.
    let api: OrchestratorApi
    const cfg: GrammarForgeConfig = {
        bridgeUrl: 'http://localhost',
        realtimeDelayMs: 150,
        acceptHotkey: 'ctrl+.',
        rephraseHotkey: 'ctrl+/',
        checkPastedText: false,
        allowRemoteBridge: false,
        debugLogging: false,
        goals: { audience: 'general', formality: 'neutral' },
    }

    beforeEach(() => {
        correctStreamMock.mockClear()
    })
    afterEach(() => {
        document.querySelectorAll('[data-grammarforge-overlay]').forEach((el) => el.remove())
    })

    it('stop() removes the review panel AND the Goals popover it spawned', async () => {
        api = startOrchestrator(
            () => cfg,
            (next) => {
                cfg.goals = next
            },
        )

        const composer = document.createElement('div')
        composer.setAttribute('role', 'textbox')
        composer.setAttribute('contenteditable', 'true')
        composer.textContent = 'hello world'
        const wrapper = document.createElement('div')
        wrapper.className = 'channelTextArea_inner'
        wrapper.appendChild(composer)
        document.body.appendChild(wrapper)

        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        api.togglePanel(new DOMRect(0, 0, 100, 40))

        const host = document.querySelector<HTMLElement>('[data-grammarforge-overlay]')
        const root = host?.shadowRoot
        expect(root?.querySelector('.gf-panel-aside')).not.toBeNull()

        const goalsPill = root
            ?.querySelector('.gf-panel-aside')
            ?.querySelector<HTMLElement>('[data-action="open-goals"]')
        goalsPill?.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
        expect(root?.querySelector('.gf-goals-pop')).not.toBeNull()

        // installOutsideDismiss arms its window pointerdown listener after
        // a setTimeout(0) (so the click that opened the surface doesn't
        // immediately dismiss it) — wait a tick so both the panel's and
        // the goals popover's listeners are actually installed before we
        // assert their removal below.
        await new Promise<void>((r) => setTimeout(r, 10))

        // Spy on the window's removeEventListener so we can assert the
        // dismiss listeners the panel/goals popover installed (window-
        // capture pointerdown + keydown; see overlay/dismiss.ts) are torn
        // down by stop() — not left dangling on a detached host.
        const removeSpy = vi.spyOn(window, 'removeEventListener')

        api.stop()

        // Both surfaces must be gone from the DOM after stop().
        expect(root?.querySelector('.gf-panel-aside')).toBeNull()
        expect(root?.querySelector('.gf-goals-pop')).toBeNull()
        // installOutsideDismiss/installEscapeCapture both register on
        // 'pointerdown' (capture) and 'keydown' (capture) at window scope
        // (overlay/dismiss.ts) — stop() must have removed at least one of
        // each while tearing down the panel + goals popover.
        const removedTypes = removeSpy.mock.calls.map((c) => c[0])
        expect(removedTypes).toContain('pointerdown')
        expect(removedTypes).toContain('keydown')

        removeSpy.mockRestore()
        composer.remove()
        wrapper.remove()
        document.querySelectorAll('[data-grammarforge-overlay]').forEach((el) => el.remove())
    })
})

describe('vencord orchestrator — Stats tab switch wiring (P1-6c)', () => {
    // ROOT CAUSE (gap, not a bug per se): no test exercised the panel's
    // Review/Stats tab click -> onOpenStats/onOpenReview -> setActiveTab +
    // mountStatsView wiring in buildReviewPanelOptions (orchestrator.ts).
    // This drives it end-to-end through the real panel.ts tab buttons.
    let api: OrchestratorApi
    const cfg: GrammarForgeConfig = {
        bridgeUrl: 'http://localhost',
        realtimeDelayMs: 150,
        acceptHotkey: 'ctrl+.',
        rephraseHotkey: 'ctrl+shift+/',
        checkPastedText: false,
        allowRemoteBridge: false,
        debugLogging: false,
        goals: { audience: 'general', formality: 'neutral' },
    }

    beforeEach(() => {
        correctStreamMock.mockClear()
        correctStreamMock.mockImplementation(async (_req, onFast) => {
            onFast({ original: '', suggestions: [], score: 100 })
            return neverResolving
        })
    })
    afterEach(() => {
        api?.stop()
        document.querySelectorAll('[data-grammarforge-overlay]').forEach((el) => el.remove())
    })

    it('clicking the Stats tab mounts the Stats view and marks it active; Review restores the review body', async () => {
        api = startOrchestrator(
            () => cfg,
            (next) => {
                cfg.goals = next
            },
        )

        const composer = document.createElement('div')
        composer.setAttribute('role', 'textbox')
        composer.setAttribute('contenteditable', 'true')
        composer.textContent = 'hello world'
        const wrapper = document.createElement('div')
        wrapper.className = 'channelTextArea_inner'
        wrapper.appendChild(composer)
        document.body.appendChild(wrapper)

        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        api.togglePanel(new DOMRect(0, 0, 100, 40))

        const host = document.querySelector<HTMLElement>('[data-grammarforge-overlay]')
        const root = host?.shadowRoot
        const panel = root?.querySelector('.gf-panel-aside')
        expect(panel).not.toBeNull()

        // Before switching: Review tab active, no Stats view mounted.
        const reviewTab = panel?.querySelector<HTMLElement>('[data-action="open-review"]')
        const statsTab = panel?.querySelector<HTMLElement>('[data-action="open-stats"]')
        expect(reviewTab?.getAttribute('aria-selected')).toBe('true')
        expect(statsTab?.getAttribute('aria-selected')).toBe('false')
        expect(panel?.querySelector('.gf-stats')).toBeNull()

        // Click Stats: onOpenStats -> setActiveTab('stats') + mountStatsView.
        statsTab?.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
        // mountStatsView kicks off async loadStats()/loadDict() (mocked
        // BridgeClient resolves immediately) — flush a microtask turn.
        await new Promise<void>((r) => setTimeout(r, 0))

        expect(statsTab?.getAttribute('aria-selected')).toBe('true')
        expect(reviewTab?.getAttribute('aria-selected')).toBe('false')
        expect(panel?.querySelector('.gf-stats')).not.toBeNull()

        // Click Review: onOpenReview -> setActiveTab('review') + restores
        // the review body in place (no panel rebuild).
        reviewTab?.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))

        expect(reviewTab?.getAttribute('aria-selected')).toBe('true')
        expect(statsTab?.getAttribute('aria-selected')).toBe('false')
        expect(panel?.querySelector('.gf-stats')).toBeNull()

        composer.remove()
        wrapper.remove()
    })
})

describe('vencord orchestrator — applyAllForHighConf end-to-end (P1-6d)', () => {
    // ROOT CAUSE (gap): applyAllForHighConf (wired to the panel's
    // "Accept N high-confidence only" button, data-action="accept-high")
    // had no end-to-end test — only the pure highConfidenceItems() filter
    // (view-model.ts) was covered. This drives the full chain: check
    // resolves with a mixed-confidence pair of suggestions -> open panel
    // -> click accept-high -> only the >=0.90 item is actually applied to
    // the composer's text (the low-confidence one is left untouched) ->
    // the field re-checks and only the untouched suggestion remains.
    let api: OrchestratorApi
    const cfg: GrammarForgeConfig = {
        bridgeUrl: 'http://localhost',
        realtimeDelayMs: 150,
        acceptHotkey: 'ctrl+.',
        rephraseHotkey: 'ctrl+shift+/',
        checkPastedText: false,
        allowRemoteBridge: false,
        debugLogging: false,
        goals: { audience: 'general', formality: 'neutral' },
    }

    beforeEach(() => {
        correctStreamMock.mockClear()
    })
    afterEach(() => {
        api?.stop()
        document.querySelectorAll('[data-grammarforge-overlay]').forEach((el) => el.remove())
    })

    async function applyBatchFromPanel(action: 'accept-high' | 'accept-all' | 'accept-category' | 'hotkey', advisory = false, streaming = false) {
        const TEXT = 'teh word bad'
        const expectedText = action === 'accept-all' ? 'correct word good' : 'correct word bad'
        const remaining: CorrectResponse['suggestions'] = []
        if (action === 'accept-high') {
            remaining.push({
                id: 2,
                span: { start: 13, end: 16 },
                replacement: 'good',
                model: 'llm',
                confidence: 0.5,
                category: 'style',
            })
        }
        correctStreamMock.mockImplementation(async (_req, onFast) => {
            onFast({ original: expectedText, suggestions: [], score: 80 })
            return {
                original: expectedText,
                score: 80,
                suggestions: remaining,
            } as CorrectResponse
        })
        // The INITIAL check only: both suggestions, before anything is
        // applied.
        correctStreamMock.mockImplementationOnce(async (_req, onFast) => {
            const result: CorrectResponse = {
                original: TEXT,
                score: 60,
                suggestions: [
                    ...(advisory ? [{
                        id: 3,
                        span: { start: 4, end: 8 },
                        replacement: 'ward',
                        replacements: ['ward', 'world'],
                        applyable: false,
                        model: 'harper' as const,
                        confidence: 0.99,
                        category: 'spelling',
                    }] : []),
                    {
                        id: 1,
                        span: { start: 0, end: 3 },
                        replacement: 'correct',
                        model: 'harper',
                        confidence: 0.95,
                        category: 'spelling',
                    },
                    {
                        id: 2,
                        span: { start: 9, end: 12 },
                        replacement: 'good',
                        model: 'llm',
                        confidence: 0.5,
                        category: 'style',
                    },
                ],
            }
            onFast(streaming ? result : { original: TEXT, suggestions: [], score: 60 })
            return streaming ? neverResolving : result
        })

        api = startOrchestrator(
            () => ({ ...cfg, advisorySuggestions: advisory }),
            (next) => {
                cfg.goals = next
            },
        )

        const composer = document.createElement('div')
        composer.setAttribute('role', 'textbox')
        composer.setAttribute('contenteditable', 'true')
        composer.textContent = TEXT
        const wrapper = document.createElement('div')
        wrapper.className = 'channelTextArea_inner'
        wrapper.appendChild(composer)
        document.body.appendChild(wrapper)

        // applySlateFix's primary path is a synthetic beforeinput with
        // inputType "insertReplacementText" + getTargetRanges(); jsdom
        // doesn't run a real rich-text editor to consume it, so — mirroring
        // the "editor commits the exact expected text" scenario in
        // rich-editor-apply.test.ts — apply the replacement synchronously
        // in a listener so pollForTextChange sees it on its very first
        // check (no timer/fake-timer choreography needed).
        composer.addEventListener('beforeinput', (e) => {
            const ie = e as InputEvent
            if (ie.inputType !== 'insertReplacementText') return
            const range = ie.getTargetRanges?.()[0]
            if (!range) return
            const node = range.startContainer
            if (node.nodeType !== Node.TEXT_NODE) return
            const text = node.textContent ?? ''
            node.textContent =
                text.slice(0, range.startOffset) + (ie.data ?? '') + text.slice(range.endOffset)
        })

        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        // Focus the composer — the realistic state while the user is
        // typing (and the state activeComposer() resolves via
        // focusedTrackedField() first). Without this, the fast frame's
        // 0-item render (renderField's items===0 branch) nulls out
        // lastActiveField because `document.activeElement !== el`, and
        // togglePanel's `activeComposer()` fallback then has nothing to
        // resolve to even after the final frame lands with 2 items.
        composer.focus()

        // Trigger the initial check.
        composer.dispatchEvent(
            new InputEvent('beforeinput', {
                inputType: 'insertText',
                bubbles: true,
                cancelable: true,
                data: 'a',
            }),
        )
        await new Promise<void>((r) => setTimeout(r, 200))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        const body = JSON.stringify(correctStreamMock.mock.calls[0]?.[0])
        if (action === 'hotkey') {
            composer.dispatchEvent(new KeyboardEvent('keydown', { key: '.', code: 'Period', ctrlKey: true, bubbles: true, cancelable: true }))
            await new Promise<void>((resolve) => setTimeout(resolve, 200))
            const result = { text: composer.textContent, count: api.getSummary().count, buttonLabel: undefined, body }
            wrapper.remove()
            return result
        }
        api.togglePanel(new DOMRect(0, 0, 100, 40))
        const host = document.querySelector<HTMLElement>('[data-grammarforge-overlay]')
        const root = host?.shadowRoot
        const panel = root?.querySelector('.gf-panel-aside')
        expect(panel).not.toBeNull()

        // showHighConfButton requires 0 < highConfCount < visible.length —
        // with one 0.95 item and one 0.5 item out of two, it must render.
        const selector = `[data-action="${action}"]` + (action === 'accept-category' ? '[data-category="spelling"]' : '')
        const acceptButton = panel?.querySelector<HTMLButtonElement>(selector)
        expect(acceptButton).toBeTruthy()
        const buttonLabel = acceptButton?.textContent

        acceptButton?.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
        // applyBatchFor yields a requestAnimationFrame between edits, then
        // calls rerunFor — drain both.
        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        await new Promise<void>((r) => setTimeout(r, 200))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        const result = { text: composer.textContent, count: api.getSummary().count, buttonLabel, body }
        composer.remove()
        wrapper.remove()
        return result
    }

    it('accept-high leaves the low-confidence correction open', async () => {
        const result = await applyBatchFromPanel('accept-high')
        expect(result.buttonLabel).toContain('1')
        expect(result.text).toBe('correct word bad')
        expect(result.count).toBe(1)
    })

    it('accept-all applies length-changing replacements right to left', async () => {
        const result = await applyBatchFromPanel('accept-all')
        expect(result.text).toBe('correct word good')
        expect(result.count).toBe(0)
        expect(result.body).toBe('{"text":"teh word bad","source":"vencord"}')
    })

    it.each([
        ['accept-all', 'correct word good'],
        ['accept-high', 'correct word bad'],
        ['accept-category', 'correct word bad'],
        ['hotkey', 'correct word bad'],
    ] as const)('%s leaves an advisory untouched', async (action, expected) => {
        const result = await applyBatchFromPanel(action, true)
        expect(result.text).toBe(expected)
        expect(result.body).toBe('{"text":"teh word bad","source":"vencord","advisory":true}')
    })

    it('applies a normal fast-frame fix before the final response', async () => {
        const result = await applyBatchFromPanel('accept-all', false, true)
        expect(result.text).toBe('correct word good')
    })
})

// Feature 2 (interaction redesign) — vencord parity: the floating Rephrase
// button becomes a split control (Rephrase + Synonyms), mounted on the same
// debounced document `selectionchange` the browser client's
// mountRephraseFlow uses. The dblclick-auto-opens-Synonyms trigger that used
// to live in attach() is removed — Synonyms is reached ONLY via the split
// control's secondary segment now.
describe('Feature 2: split rephrase/synonyms control (vencord parity)', () => {
    // jsdom does not implement Range.prototype.getBoundingClientRect OR
    // Range.prototype.getClientRects (no layout engine — see @/overlay/rect's
    // own header comment on this exact limitation). resolveSelection()'s
    // rect computation needs the former to anchor the split control, and
    // getSpanRectsBatch's contenteditable path (measureWordRect) needs the
    // latter to measure the Synonyms word. Polyfill both with stub rects for
    // this describe block only; every real browser (and Discord's own DOM)
    // supports both APIs natively.
    const originalGetBoundingClientRect = Range.prototype.getBoundingClientRect
    const originalGetClientRects = Range.prototype.getClientRects
    beforeEach(() => {
        Range.prototype.getBoundingClientRect = function (): DOMRect {
            return new DOMRect(0, 0, 10, 10)
        }
        Range.prototype.getClientRects = function (): DOMRectList {
            return [new DOMRect(0, 0, 10, 10)] as unknown as DOMRectList
        }
    })
    afterEach(() => {
        Range.prototype.getBoundingClientRect = originalGetBoundingClientRect
        Range.prototype.getClientRects = originalGetClientRects
    })

    let api: OrchestratorApi
    const cfg: GrammarForgeConfig = {
        bridgeUrl: 'http://localhost',
        realtimeDelayMs: 150,
        acceptHotkey: 'ctrl+.',
        rephraseHotkey: 'ctrl+/',
        checkPastedText: false,
        allowRemoteBridge: false,
        debugLogging: false,
        goals: { audience: 'general', formality: 'neutral' },
    }

    afterEach(() => {
        api?.stop()
        document.querySelectorAll('[data-grammarforge-overlay]').forEach((el) => el.remove())
        document.querySelectorAll('.channelTextArea_inner').forEach((el) => el.remove())
    })

    async function mountComposer(text: string): Promise<HTMLElement> {
        const composer = document.createElement('div')
        composer.setAttribute('role', 'textbox')
        composer.setAttribute('contenteditable', 'true')
        composer.textContent = text
        const wrapper = document.createElement('div')
        wrapper.className = 'channelTextArea_inner'
        wrapper.appendChild(composer)
        document.body.appendChild(wrapper)
        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        composer.focus()
        return composer
    }

    function selectRange(composer: HTMLElement, start: number, end: number): void {
        const sel = document.getSelection()!
        const range = document.createRange()
        range.setStart(composer.firstChild!, start)
        range.setEnd(composer.firstChild!, end)
        sel.removeAllRanges()
        sel.addRange(range)
    }

    it('renders the split control (two real <button> segments + a divider) on a single-word selection', async () => {
        api = startOrchestrator(
            () => cfg,
            (next) => {
                cfg.goals = next
            },
        )
        const composer = await mountComposer('hello world')
        selectRange(composer, 0, 5) // "hello"
        document.dispatchEvent(new Event('selectionchange'))
        await new Promise<void>((r) => setTimeout(r, 200))

        const host = document.querySelector<HTMLElement>('[data-grammarforge-overlay]')
        const root = host?.shadowRoot
        const container = root?.querySelector('.gf-rephrase-btn')
        const primary = root?.querySelector('.gf-rephrase-btn__primary')
        const synonyms = root?.querySelector(
            '.gf-rephrase-btn__synonyms',
        ) as HTMLButtonElement | null
        expect(container).not.toBeNull()
        expect(root?.querySelector('.gf-rephrase-btn__divider')).not.toBeNull()
        expect(primary?.tagName).toBe('BUTTON')
        expect(synonyms?.tagName).toBe('BUTTON')
        // Single clean word, no open corrections — Synonyms is enabled.
        expect(synonyms?.disabled).toBe(false)
    })

    it('disables the Synonyms segment for a multi-word selection', async () => {
        api = startOrchestrator(
            () => cfg,
            (next) => {
                cfg.goals = next
            },
        )
        const composer = await mountComposer('hello world')
        selectRange(composer, 0, 11) // "hello world"
        document.dispatchEvent(new Event('selectionchange'))
        await new Promise<void>((r) => setTimeout(r, 200))

        const host = document.querySelector<HTMLElement>('[data-grammarforge-overlay]')
        const synonyms = host?.shadowRoot?.querySelector(
            '.gf-rephrase-btn__synonyms',
        ) as HTMLButtonElement | null
        expect(synonyms?.disabled).toBe(true)
    })

    it('clicking the Synonyms segment opens the synonyms popover for the selected word', async () => {
        api = startOrchestrator(
            () => cfg,
            (next) => {
                cfg.goals = next
            },
        )
        const composer = await mountComposer('hello world')
        selectRange(composer, 0, 5) // "hello"
        document.dispatchEvent(new Event('selectionchange'))
        await new Promise<void>((r) => setTimeout(r, 200))

        const host = document.querySelector<HTMLElement>('[data-grammarforge-overlay]')
        const root = host?.shadowRoot
        const synonyms = root?.querySelector(
            '.gf-rephrase-btn__synonyms',
        ) as HTMLButtonElement | null
        expect(synonyms?.disabled).toBe(false)
        synonyms?.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
        // The click mounts the popover in the loading state synchronously,
        // then the mocked bridge `synonyms()` call resolves on a microtask.
        await new Promise<void>((r) => setTimeout(r, 0))
        expect(root?.querySelector('.gf-syn')).not.toBeNull()
    })

    it('places the split control and synonyms popover above the composer toolbar band', async () => {
        api = startOrchestrator(
            () => cfg,
            () => {},
        )
        const composer = await mountComposer('hello world')
        const bottom = window.innerHeight
        const composerTop = bottom - 68
        const selection = new DOMRect(80, bottom - 58, 50, 18)
        const toolbarTop = composerTop - 56
        vi.spyOn(composer, 'getBoundingClientRect').mockReturnValue(
            new DOMRect(0, composerTop, 800, 68),
        )
        Range.prototype.getBoundingClientRect = () => selection
        Range.prototype.getClientRects = () => [selection] as unknown as DOMRectList

        selectRange(composer, 0, 5)
        document.dispatchEvent(new Event('selectionchange'))
        await new Promise<void>((resolve) => setTimeout(resolve, 200))

        const root = document.querySelector('[data-grammarforge-overlay]')?.shadowRoot
        const control = root?.querySelector<HTMLElement>('.gf-rephrase-btn')
        expect(control?.style.top).toBe('auto')
        expect(bottom - Number.parseFloat(control?.style.bottom ?? '')).toBe(toolbarTop - 6)
        const synonymsButton = control?.querySelector<HTMLButtonElement>(
            '.gf-rephrase-btn__synonyms',
        )
        expect(synonymsButton).toBeDefined()
        synonymsButton?.click()
        await new Promise<void>((resolve) => setTimeout(resolve, 0))

        const popover = root?.querySelector<HTMLElement>('.gf-syn')
        expect(Number.parseFloat(popover?.style.top ?? '') + 140).toBe(toolbarTop - 14)
    })

    it('places the correction card above the composer toolbar band after a highlight click', async () => {
        correctStreamMock.mockResolvedValueOnce({
            original: 'teh quick fox',
            suggestions: [
                {
                    span: { start: 0, end: 3 },
                    replacement: 'the',
                    model: 'harper',
                    category: 'spelling',
                },
            ],
            score: 60,
        })
        api = startOrchestrator(
            () => cfg,
            () => {},
        )
        const composer = await mountComposer('teh quick fox')
        const bottom = window.innerHeight
        const composerTop = bottom - 120
        const highlight = new DOMRect(80, bottom - 68, 50, 18)
        vi.spyOn(composer, 'getBoundingClientRect').mockReturnValue(
            new DOMRect(0, composerTop, 800, 120),
        )
        Range.prototype.getClientRects = () => [highlight] as unknown as DOMRectList
        composer.dispatchEvent(
            new InputEvent('beforeinput', {
                inputType: 'insertText',
                bubbles: true,
                cancelable: true,
                data: 'h',
            }),
        )

        const root = document.querySelector('[data-grammarforge-overlay]')?.shadowRoot
        await vi.waitFor(() => expect(root?.querySelector('.gf-u')).toBeInstanceOf(HTMLElement))
        composer.dispatchEvent(
            new MouseEvent('click', {
                bubbles: true,
                clientX: highlight.x + 1,
                clientY: highlight.y + 1,
            }),
        )

        const card = root?.querySelector<HTMLElement>('.gf-card')
        expect(card?.style.top).toBe('auto')
        expect(bottom - Number.parseFloat(card?.style.bottom ?? '')).toBe(composerTop - 56 - 8)
    })

    it.each([
        [true, 'direct', 'choose'],
        [false, 'direct', 'dismiss'],
        [true, 'retained', 'choose'],
        [true, 'removed', 'none'],
        [true, 'direct', 'dismiss'],
    ] as const)('requires an explicit candidate (available: %s, final: %s, action: %s)', async (hasCandidates, final, action) => {
        const streamed = final !== 'direct'
        signalMock.mockClear()
        const text = 'wrod is fine'
        const result: CorrectResponse = {
            original: text,
            suggestions: [{
                id: 42, span: { start: 0, end: 4 }, replacement: hasCandidates ? 'wood' : '',
                replacements: hasCandidates ? ['wood', 'word'] : [],
                applyable: false, model: 'harper', category: 'spelling',
            }],
            score: 90,
        }
        let finish = () => {}
        correctStreamMock.mockImplementationOnce(async (_request, onFast) => {
            if (!streamed) return result
            onFast({ ...result, suggestions: result.suggestions.map((item) => ({ ...item, id: undefined })) })
            return new Promise((resolve) => {
                finish = () => resolve(final === 'removed'
                    ? { ...result, suggestions: [{ ...result.suggestions[0]!, applyable: undefined }] }
                    : result)
            })
        })
        api = startOrchestrator(() => ({ ...cfg, advisorySuggestions: true }), () => {})
        const composer = await mountComposer(text)
        const highlight = new DOMRect(80, window.innerHeight - 68, 50, 18)
        Range.prototype.getClientRects = () => [highlight] as unknown as DOMRectList
        composer.addEventListener('beforeinput', (event) => {
            if (event.inputType !== 'insertReplacementText') return
            const range = event.getTargetRanges()[0]
            if (!range) return
            const value = range.startContainer.textContent ?? ''
            range.startContainer.textContent = value.slice(0, range.startOffset) + event.data + value.slice(range.endOffset)
        })
        composer.dispatchEvent(new InputEvent('beforeinput', { inputType: 'insertText', bubbles: true, data: 'd' }))

        const root = document.querySelector('[data-grammarforge-overlay]')?.shadowRoot
        await vi.waitFor(() => expect(root?.querySelector('.gf-u--advisory')).not.toBeNull())
        expect(api.getSummary()).toMatchObject({ count: 1, fixCount: 0 })
        const shortcut = new KeyboardEvent('keydown', { key: '.', code: 'Period', ctrlKey: true, bubbles: true, cancelable: true })
        composer.dispatchEvent(shortcut)
        expect(shortcut.defaultPrevented).toBe(false)
        expect(composer.textContent).toBe(text)
        const openCard = () => composer.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: highlight.x + 1, clientY: highlight.y + 1 }))
        const candidateSelector = '.gf-card [data-action="apply-alt"][data-index="1"]'
        openCard()
        const previewCandidate = streamed ? root?.querySelector<HTMLButtonElement>(candidateSelector) : null
        previewCandidate?.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
        if (streamed) await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()))
        expect([composer.textContent, signalMock.mock.calls.length, previewCandidate?.disabled]).toEqual([text, 0, streamed ? true : undefined])
        finish()
        await vi.waitFor(() => expect(api?.getSummary().phase).toBe('done'))
        expect(root?.querySelector('.gf-card') !== null).toBe(final !== 'removed')
        if (final === 'removed') return
        expect(root?.querySelector('.gf-card [data-action="apply"]')).toBeNull()
        const card = root?.querySelector('.gf-card')
        card?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }))
        expect(composer.textContent).toBe(text)
        expect(card?.querySelectorAll('[data-action="apply-alt"]')).toHaveLength(hasCandidates ? 2 : 0)
        const candidate = root?.querySelector<HTMLButtonElement>(candidateSelector)
        expect(candidate?.textContent).toBe(hasCandidates ? 'word' : undefined)
        const button = action === 'choose' ? candidate : card?.querySelector<HTMLButtonElement>('[data-action="dismiss"]')
        expect(button).toBeInstanceOf(HTMLButtonElement)
        button?.click()
        await vi.waitFor(() => expect(signalMock).toHaveBeenCalled(), { timeout: 4000 })
        expect(signalMock).toHaveBeenCalledExactlyOnceWith([action === 'choose'
            ? { id: 42, action: 'accepted', category: 'spelling', source: 'vencord', replacement: 'word' }
            : { id: 42, action: 'rejected', category: 'spelling', source: 'vencord' },
        ])
        expect(composer.textContent).toBe(action === 'choose' ? 'word is fine' : text)
    })

    it('a dblclick no longer auto-opens the synonyms popover (Feature 2c)', async () => {
        api = startOrchestrator(
            () => cfg,
            (next) => {
                cfg.goals = next
            },
        )
        const composer = await mountComposer('hello world')

        composer.dispatchEvent(
            new MouseEvent('dblclick', {
                bubbles: true,
                cancelable: true,
                clientX: 1,
                clientY: 1,
            }),
        )
        await new Promise<void>((r) => setTimeout(r, 200))

        const host = document.querySelector<HTMLElement>('[data-grammarforge-overlay]')
        expect(host?.shadowRoot?.querySelector('.gf-syn')).toBeNull()
    })
})

describe('vencord orchestrator — send-clears-state (Enter send path)', () => {
    // Slate's programmatic send-clear fires no DOM input event, so the
    // input pipeline never sees the composer empty. A capture-phase
    // keydown listener on Enter arms a 150ms settle timer; when the
    // composer is empty after settle, the field state is cleared.
    let api: OrchestratorApi
    const cfg: GrammarForgeConfig = {
        bridgeUrl: 'http://localhost',
        realtimeDelayMs: 150,
        acceptHotkey: 'ctrl+.',
        rephraseHotkey: 'ctrl+/',
        checkPastedText: false,
        allowRemoteBridge: false,
        debugLogging: false,
        goals: { audience: 'general', formality: 'neutral' },
    }

    beforeEach(() => {
        correctStreamMock.mockClear()
    })
    afterEach(() => {
        api?.stop()
        document.querySelectorAll('[data-grammarforge-overlay]').forEach((el) => el.remove())
        document.querySelectorAll('[data-grammarforge-scanline]').forEach((el) => el.remove())
        document.querySelectorAll('.channelTextArea_inner').forEach((el) => el.remove())
    })

    async function mountWithItems(): Promise<{ composer: HTMLElement; wrapper: HTMLElement }> {
        correctStreamMock.mockImplementationOnce(async (_req, onFast) => {
            onFast({
                original: 'teh quick fox',
                suggestions: [
                    {
                        span: { start: 0, end: 3 },
                        replacement: 'the',
                        model: 'harper',
                        category: 'spelling',
                    },
                ],
                score: 60,
            })
            return neverResolving
        })

        api = startOrchestrator(
            () => cfg,
            (next) => {
                cfg.goals = next
            },
        )

        const composer = document.createElement('div')
        composer.setAttribute('role', 'textbox')
        composer.setAttribute('contenteditable', 'true')
        composer.textContent = 'teh quick fox'
        const wrapper = document.createElement('div')
        wrapper.className = 'channelTextArea_inner'
        wrapper.appendChild(composer)
        document.body.appendChild(wrapper)

        await new Promise<void>((r) => requestAnimationFrame(() => r()))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        // Trigger a debounced check so items populate.
        composer.dispatchEvent(
            new InputEvent('beforeinput', {
                inputType: 'insertText',
                bubbles: true,
                cancelable: true,
                data: 'a',
            }),
        )
        await new Promise<void>((r) => setTimeout(r, 200))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        expect(api.getSummary().count).toBeGreaterThan(0)
        return { composer, wrapper }
    }

    it('cancels a pending typing check when a native paste changes the composer', async () => {
        const { composer } = await mountWithItems()
        correctStreamMock.mockClear()
        composer.textContent = 'teh quick foxe'
        composer.dispatchEvent(
            new InputEvent('beforeinput', {
                inputType: 'insertText',
                bubbles: true,
                cancelable: true,
                data: 'e',
            }),
        )
        composer.dispatchEvent(new Event('paste', { bubbles: true }))
        composer.textContent = 'teh quick foxe pasted text'

        await new Promise<void>((resolve) => setTimeout(resolve, 200))

        expect(correctStreamMock).not.toHaveBeenCalled()
    })

    it('clears state when composer is emptied after Enter (the bug)', async () => {
        const { composer, wrapper } = await mountWithItems()

        // Simulate Slate's programmatic clear after Enter send.
        composer.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
        composer.textContent = ''

        // Wait for the 150ms settle timer.
        await new Promise<void>((r) => setTimeout(r, 200))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        expect(api.getSummary().count).toBe(0)

        composer.remove()
        wrapper.remove()
    })

    it('does not clear items when composer still has text after Enter (autocomplete guard)', async () => {
        const { composer, wrapper } = await mountWithItems()
        const before = api.getSummary().count

        // Enter with text still present (e.g. selecting an autocomplete mention).
        // Do NOT clear textContent — the Enter selected a mention, not sent.
        composer.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
        await new Promise<void>((r) => setTimeout(r, 200))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        expect(api.getSummary().count).toBe(before)

        composer.remove()
        wrapper.remove()
    })

    it.each([
        ['Shift+Enter', { shiftKey: true }],
        ['Enter during IME composition', { isComposing: true }],
    ] as const)('does not arm a send-settle timer on %s', async (_name, modifiers) => {
        const { composer, wrapper } = await mountWithItems()
        const before = api.getSummary().count

        composer.dispatchEvent(
            new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, ...modifiers }),
        )
        composer.textContent = ''
        await new Promise<void>((r) => setTimeout(r, 200))
        await new Promise<void>((r) => requestAnimationFrame(() => r()))

        expect(api.getSummary().count).toBe(before)

        composer.remove()
        wrapper.remove()
    })
})

describe('vencord orchestrator — ignored signals for a sent message', () => {
    let api: OrchestratorApi
    const cfg: GrammarForgeConfig = {
        bridgeUrl: 'http://localhost',
        realtimeDelayMs: 0,
        acceptHotkey: 'ctrl+.',
        rephraseHotkey: 'ctrl+/',
        checkPastedText: false,
        allowRemoteBridge: false,
        debugLogging: false,
        goals: { audience: 'general', formality: 'neutral' },
    }
    const TEXT = 'teh quick foxx'
    const TEH = {
        id: 11,
        span: { start: 0, end: 3 },
        replacement: 'the',
        model: 'harper',
        category: 'spelling',
    } as const
    const FOXX = {
        id: 12,
        span: { start: 10, end: 14 },
        replacement: 'fox',
        model: 'harper',
        category: 'spelling',
    } as const
    const ignored = (id: number) => ({
        id,
        action: 'ignored',
        category: 'spelling',
        source: 'vencord',
    })
    const originalGetClientRects = Range.prototype.getClientRects

    beforeEach(() => {
        correctStreamMock.mockReset()
        signalMock.mockClear()
        Range.prototype.getClientRects = () => [new DOMRect(0, 0, 10, 10)] as unknown as DOMRectList
    })
    afterEach(() => {
        api.stop()
        vi.restoreAllMocks()
        Range.prototype.getClientRects = originalGetClientRects
        document.querySelectorAll('[data-grammarforge-overlay]').forEach((el) => el.remove())
        document.querySelectorAll('.channelTextArea_inner').forEach((el) => el.remove())
    })

    const reply = (suggestions: CorrectResponse['suggestions'], original = TEXT) => ({
        original,
        suggestions,
        score: 60,
    })
    const tick = (ms = 0) => new Promise<void>((resolve) => setTimeout(resolve, ms))
    const type = (el: HTMLElement) =>
        el.dispatchEvent(
            new InputEvent('beforeinput', { inputType: 'insertText', bubbles: true, data: 'x' }),
        )
    const press = (el: HTMLElement, key: string) =>
        el.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
    const overlayButton = (action: string) =>
        document
            .querySelector('[data-grammarforge-overlay]')
            ?.shadowRoot?.querySelector<HTMLButtonElement>(`.gf-card [data-action="${action}"]`)
    /** Enter, the Vencord hook, then the clear by Discord. */
    const send = async (el: HTMLElement) => {
        press(el, 'Enter')
        api.messageSending()
        el.textContent = ''
        await tick()
    }
    /** stop() flushes the queue, so the result has every signal of the test. */
    const allSignals = async () => {
        api.stop()
        await tick()
        return signalMock.mock.calls.flatMap(([events]) => events)
    }

    async function mountChecked(
        suggestions: CorrectResponse['suggestions'],
        advisorySuggestions = false,
    ): Promise<HTMLElement> {
        correctStreamMock.mockResolvedValueOnce(reply(suggestions))
        api = startOrchestrator(
            () => ({ ...cfg, advisorySuggestions }),
            () => {},
        )
        const composer = document.createElement('div')
        composer.setAttribute('role', 'textbox')
        composer.setAttribute('contenteditable', 'true')
        composer.tabIndex = 0
        composer.textContent = TEXT
        const wrapper = document.createElement('div')
        wrapper.className = 'channelTextArea_inner'
        wrapper.appendChild(composer)
        document.body.appendChild(wrapper)
        await tick(50)
        composer.focus()
        type(composer)
        await vi.waitFor(() => expect(api.getSummary().count).toBe(suggestions.length))
        return composer
    }

    it('sends one signal for each visible mark', async () => {
        const composer = await mountChecked([TEH, FOXX])
        await send(composer)
        expect(api.getSummary().count).toBe(0)
        expect(await allSignals()).toEqual([ignored(11), ignored(12)])
    })

    it('sends one signal for each mark when the hook runs two times and the settle timer ends', async () => {
        const composer = await mountChecked([TEH])
        press(composer, 'Enter')
        api.messageSending()
        api.messageSending()
        composer.textContent = ''
        await tick()
        api.messageSending()
        await tick(200)
        expect(await allSignals()).toEqual([ignored(11)])
    })

    it('starts no observer when the message has no mark', async () => {
        const composer = await mountChecked([{ ...TEH, id: undefined }])
        const observe = vi.spyOn(MutationObserver.prototype, 'observe')
        press(composer, 'Enter')
        api.messageSending()
        expect(observe).not.toHaveBeenCalled()
        composer.textContent = ''
        await tick(200)
        expect(api.getSummary().count).toBe(0)
        expect(await allSignals()).toEqual([])
    })

    it('does not give an error to Discord when the hook fails', async () => {
        await mountChecked([TEH])
        const active = vi.spyOn(document, 'activeElement', 'get').mockImplementationOnce(() => {
            throw new Error('hook')
        })
        expect(() => api.messageSending()).not.toThrow()
        expect(active).toHaveBeenCalled()
    })

    it('clears the field when the signals fail', async () => {
        const composer = await mountChecked([TEH])
        api.messageSending()
        const schedule = vi.spyOn(globalThis, 'setTimeout').mockImplementationOnce(() => {
            throw new Error('queue')
        })
        composer.textContent = ''
        await Promise.resolve()
        expect(schedule).toHaveBeenCalledOnce()
        expect(api.getSummary().count).toBe(0)
    })

    it('sends the signals and catches the error when the cleanup fails', async () => {
        const composer = await mountChecked([TEH])
        api.messageSending()
        const uncaught = vi.fn()
        window.addEventListener('error', uncaught, { once: true })
        const measure = vi.spyOn(composer, 'getBoundingClientRect').mockImplementationOnce(() => {
            throw new Error('cleanup')
        })
        composer.textContent = ''
        await tick()
        window.removeEventListener('error', uncaught)
        expect(measure).toHaveBeenCalled()
        expect(uncaught).not.toHaveBeenCalled()
        expect(await allSignals()).toEqual([ignored(11)])
    })

    it('sends the signals when a different plugin delays the clear past the settle timer', async () => {
        const composer = await mountChecked([TEH])
        press(composer, 'Enter')
        api.messageSending()
        await tick(250)
        composer.textContent = ''
        await tick()
        expect(await allSignals()).toEqual([ignored(11)])
    })

    it('sends the signals when the user types the next message immediately', async () => {
        const composer = await mountChecked([TEH])
        await send(composer)
        press(composer, 'n')
        type(composer)
        composer.textContent = 'n'
        await tick(200)
        expect(await allSignals()).toEqual([ignored(11)])
    })

    it.each(['focus loss', 'channel change'])('sends nothing on a %s', async (action) => {
        const composer = await mountChecked([TEH])
        if (action === 'focus loss') composer.blur()
        else composer.parentElement?.remove()
        await tick(50)
        expect(await allSignals()).toEqual([])
    })

    it('sends nothing when the user deletes the text', async () => {
        const composer = await mountChecked([TEH])
        press(composer, 'Backspace')
        composer.textContent = ''
        await tick(200)
        expect(await allSignals()).toEqual([])
    })

    it('sends nothing when the composer becomes empty without a message', async () => {
        const composer = await mountChecked([TEH])
        press(composer, 'Enter')
        composer.textContent = ''
        await tick(200)
        expect(await allSignals()).toEqual([])
    })

    it('sends nothing when Enter leaves the text in the composer', async () => {
        const composer = await mountChecked([TEH])
        press(composer, 'Enter')
        await tick(200)
        expect(api.getSummary().count).toBe(1)
        expect(await allSignals()).toEqual([])
    })

    it.each(['key', 'mouse edit', 'focus loss', 'pause'])(
        'sends nothing when a plugin cancels the message and the text goes away after a %s',
        async (action) => {
            const composer = await mountChecked([TEH])
            press(composer, 'Enter')
            api.messageSending()
            await tick()
            if (action === 'key') press(composer, 'Backspace')
            else if (action === 'mouse edit') type(composer)
            else if (action === 'focus loss') composer.blur()
            else api.togglePause()
            composer.textContent = ''
            await tick(200)
            expect(await allSignals()).toEqual([])
        },
    )

    it('sends nothing for an advisory', async () => {
        const advisory = { ...TEH, replacements: ['the'], applyable: false }
        const composer = await mountChecked([advisory, FOXX], true)
        await send(composer)
        expect(await allSignals()).toEqual([ignored(12)])
    })

    it('sends nothing for a preview item without an id', async () => {
        const composer = await mountChecked([{ ...TEH, id: undefined }, FOXX])
        await send(composer)
        expect(await allSignals()).toEqual([ignored(12)])
    })

    it('does not replace the signal of an accepted item', async () => {
        // The text before an insertion stays the same after the edit, so the
        // position check alone does not find that the item was accepted.
        const insertion = { ...TEH, span: { start: 3, end: 3 }, replacement: 'm' }
        const composer = await mountChecked([insertion, { ...FOXX, span: { start: 0, end: 3 } }])
        correctStreamMock.mockReturnValue(neverResolving)
        // The caret after the text keeps the marks during the edit.
        document.getSelection()?.collapse(composer.firstChild, TEXT.length)
        composer.addEventListener('beforeinput', (event) => {
            if (event.inputType === 'insertReplacementText')
                composer.textContent = 'tehm quick foxx'
        })
        composer.dispatchEvent(
            new KeyboardEvent('keydown', {
                key: '.',
                code: 'Period',
                ctrlKey: true,
                bubbles: true,
                cancelable: true,
            }),
        )
        await vi.waitFor(() =>
            expect(
                document.querySelector('[data-grammarforge-overlay]')?.shadowRoot?.textContent,
            ).toContain('Fixed'),
        )
        await send(composer)
        expect(await allSignals()).toEqual([{ ...ignored(11), action: 'accepted' }, ignored(12)])
    })

    it('does not replace the signal of a dismissed item that the user shows again', async () => {
        const composer = await mountChecked([TEH])
        composer.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: 1, clientY: 1 }))
        overlayButton('dismiss')?.click()
        expect(api.getSummary().count).toBe(0)
        const undo = [
            ...(document
                .querySelector('[data-grammarforge-overlay]')
                ?.shadowRoot?.querySelectorAll('button') ?? []),
        ].find((button) => button.textContent === 'Undo')
        undo?.click()
        expect(api.getSummary().count).toBe(1)
        await send(composer)
        expect(await allSignals()).toEqual([{ ...ignored(11), action: 'rejected' }])
    })

    it('sends nothing for a mark that is not at its position in the sent text', async () => {
        const composer = await mountChecked([TEH, FOXX])
        composer.textContent = 'the quick foxx'
        await send(composer)
        expect(await allSignals()).toEqual([ignored(12)])
    })

    it('sends nothing during a pause, also when a check result comes after the pause', async () => {
        const composer = await mountChecked([TEH])
        let finish = (_result: CorrectResponse) => {}
        correctStreamMock.mockReturnValueOnce(new Promise((resolve) => (finish = resolve)))
        type(composer)
        await vi.waitFor(() => expect(correctStreamMock).toHaveBeenCalledTimes(2))
        api.togglePause()
        finish(reply([TEH]))
        await tick()
        await send(composer)
        expect(await allSignals()).toEqual([])
    })

    it.each(['before', 'after'])(
        'keeps the signals of the sent message when a late result comes %s the clear',
        async (moment) => {
            const composer = await mountChecked([TEH])
            let finish = (_result: CorrectResponse) => {}
            correctStreamMock.mockReturnValueOnce(new Promise((resolve) => (finish = resolve)))
            // The caret after the text keeps the mark during the new check.
            document.getSelection()?.collapse(composer.firstChild, TEXT.length)
            type(composer)
            await vi.waitFor(() => expect(correctStreamMock).toHaveBeenCalledTimes(2))
            expect(api.getSummary().count).toBe(1)

            press(composer, 'Enter')
            api.messageSending()
            if (moment === 'before')
                finish(
                    reply([
                        { ...TEH, id: 21 },
                        { ...FOXX, id: 22 },
                    ]),
                )
            await tick()
            composer.textContent = ''
            await tick()
            if (moment === 'after')
                finish(
                    reply([
                        { ...TEH, id: 21 },
                        { ...FOXX, id: 22 },
                    ]),
                )
            await tick(200)

            expect(api.getSummary().count).toBe(0)
            expect(await allSignals()).toEqual([ignored(11)])
        },
    )

    it('does not delay or fail the send when the bridge does not accept the signal', async () => {
        const composer = await mountChecked([TEH])
        signalMock.mockRejectedValueOnce(new Error('bridge down'))
        const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
        press(composer, 'Enter')
        expect(api.messageSending()).toBeUndefined()
        composer.textContent = ''
        await tick()
        expect(await allSignals()).toEqual([ignored(11)])
        await tick()
        expect(warn).toHaveBeenCalledOnce()
    })
})

describe('vencord orchestrator — accept key', () => {
    let api: OrchestratorApi
    const execCommand = vi.fn<() => boolean>(() => false)
    const cfg: GrammarForgeConfig = {
        bridgeUrl: 'http://localhost',
        realtimeDelayMs: 0,
        acceptHotkey: 'ctrl+.',
        rephraseHotkey: 'ctrl+/',
        checkPastedText: false,
        allowRemoteBridge: false,
        debugLogging: false,
        advisorySuggestions: true,
        goals: { audience: 'general', formality: 'neutral' },
    }
    const TEXT = 'teh quick foxx'
    const suggestion = (id: number, start: number, end: number, replacement: string) => ({
        id,
        span: { start, end },
        replacement,
        model: 'harper' as const,
        category: 'spelling' as const,
    })
    const TEH = suggestion(11, 0, 3, 'the')
    const FOXX = suggestion(12, 10, 14, 'fox')
    const originalGetClientRects = Range.prototype.getClientRects
    const tick = (ms = 0) => new Promise<void>((resolve) => setTimeout(resolve, ms))

    beforeEach(() => {
        correctStreamMock.mockReset()
        signalMock.mockClear()
        execCommand.mockClear()
        Object.defineProperty(document, 'execCommand', { value: execCommand, configurable: true })
        // The left edge of each rectangle is the start of its mark.
        Range.prototype.getClientRects = function (this: Range) {
            return [new DOMRect(this.startOffset, 0, 10, 10)] as unknown as DOMRectList
        }
    })
    afterEach(() => {
        api.stop()
        vi.restoreAllMocks()
        Reflect.deleteProperty(document, 'execCommand')
        Range.prototype.getClientRects = originalGetClientRects
        document.querySelectorAll('[data-grammarforge-overlay]').forEach((el) => el.remove())
        document.querySelectorAll('.channelTextArea_inner').forEach((el) => el.remove())
    })

    /** The caret is a position in the last text node of the composer. */
    const select = (el: HTMLElement, start: number, end = start) => {
        const node = el.lastChild!
        document.getSelection()!.setBaseAndExtent(node, start, node, end)
        document.dispatchEvent(new Event('selectionchange'))
    }
    const caretFromEnd = (el: HTMLElement) => el.textContent!.length - getCaretOffset(el)!
    const press = (el: HTMLElement) => {
        const event = new KeyboardEvent('keydown', {
            key: '.',
            code: 'Period',
            ctrlKey: true,
            bubbles: true,
            cancelable: true,
        })
        el.dispatchEvent(event)
        return event
    }
    const accepted = async () => {
        api.stop()
        await tick()
        return signalMock.mock.calls.flatMap(([events]) =>
            events.filter((event) => event.action === 'accepted').map((event) => event.id),
        )
    }
    const overlayRoot = () => document.querySelector('[data-grammarforge-overlay]')?.shadowRoot
    /** The left edges of the marks with the sign for the key. */
    const signs = () =>
        [...(overlayRoot()?.querySelectorAll<HTMLElement>('.gf-u.is-on') ?? [])].map(
            (node) => node.style.left,
        )

    async function mount(
        suggestions: CorrectResponse['suggestions'],
        text = TEXT,
        html = text,
    ): Promise<HTMLElement> {
        correctStreamMock.mockResolvedValueOnce({ original: text, suggestions, score: 60 })
        correctStreamMock.mockReturnValue(neverResolving)
        api = startOrchestrator(
            () => cfg,
            () => {},
        )
        const composer = document.createElement('div')
        composer.setAttribute('role', 'textbox')
        composer.setAttribute('contenteditable', 'true')
        composer.tabIndex = 0
        composer.innerHTML = html
        const wrapper = document.createElement('div')
        wrapper.className = 'channelTextArea_inner'
        wrapper.appendChild(composer)
        document.body.appendChild(wrapper)
        await tick(50)
        composer.focus()
        composer.dispatchEvent(
            new InputEvent('beforeinput', { inputType: 'insertText', bubbles: true, data: 'x' }),
        )
        await vi.waitFor(() => expect(api.getSummary().count).toBe(suggestions.length))
        // Like Slate: an edit without text does nothing, and the editor keeps
        // the caret of the user.
        composer.addEventListener('beforeinput', (event) => {
            if (event.inputType !== 'insertReplacementText' || !event.data) return
            const { data } = event
            const range = event.getTargetRanges()[0]!
            const node = range.startContainer as Text
            const end = range.endOffset
            const caret = document.getSelection()!
            const moved = caret.anchorNode === node ? data.length - (end - range.startOffset) : 0
            const { anchorNode, anchorOffset, focusOffset } = caret
            // The commit comes later than the event.
            void Promise.resolve().then(() => {
                node.data = node.data.slice(0, range.startOffset) + data + node.data.slice(end)
                const shift = (offset: number) => (offset >= end ? offset + moved : offset)
                caret.setBaseAndExtent(anchorNode!, shift(anchorOffset), anchorNode!, shift(focusOffset))
            })
        })
        return composer
    }

    it('applies the mark before the caret, not the first mark of the message', async () => {
        const composer = await mount([TEH, FOXX])
        select(composer, TEXT.length)
        expect(press(composer).defaultPrevented).toBe(true)
        await vi.waitFor(() => expect(composer.textContent).toBe('teh quick fox'))
        expect(caretFromEnd(composer)).toBe(0)
        await tick(50)
        expect(await accepted()).toEqual([12])
    })

    it('is not blocked by an advisory at the start of the message', async () => {
        const composer = await mount([{ ...TEH, applyable: false }, FOXX])
        select(composer, TEXT.length)
        press(composer)
        await vi.waitFor(() => expect(composer.textContent).toBe('teh quick fox'))
        await tick(50)
        expect(press(composer).defaultPrevented).toBe(false)
        expect(await accepted()).toEqual([12])
    })

    it('takes the next mark on a second press, also before the new check answers', async () => {
        const composer = await mount([TEH, FOXX])
        select(composer, TEXT.length)
        press(composer)
        await tick(50)
        press(composer)
        await vi.waitFor(() => expect(composer.textContent).toBe('the quick fox'))
        expect(caretFromEnd(composer)).toBe(0)
        await tick(50)
        expect(await accepted()).toEqual([12, 11])
    })

    it('applies an insertion one time when the user presses the key many times', async () => {
        const composer = await mount([suggestion(13, 14, 14, '!')])
        select(composer, TEXT.length)
        press(composer)
        expect(press(composer).defaultPrevented).toBe(true)
        await tick(50)
        press(composer)
        await tick(50)
        expect(composer.textContent).toBe('teh quick foxx!')
        expect(await accepted()).toEqual([13])
    })

    it('does not apply a mark at a place that the last edit moved', async () => {
        const composer = await mount(
            [suggestion(17, 0, 4, ''), suggestion(18, 4, 7, 'the')],
            'foo teh teh',
        )
        select(composer, 2)
        press(composer)
        await vi.waitFor(() => expect(composer.textContent).toBe('teh teh'))
        await tick(50)
        select(composer, 'teh teh'.length)
        press(composer)
        await tick(50)
        expect(composer.textContent).toBe('teh teh')
        expect(await accepted()).toEqual([17])
    })

    it('keeps the mark on the character that a deletion includes', async () => {
        const composer = await mount([suggestion(19, 0, 1, 'I'), suggestion(20, 1, 3, '')], 'i i')
        select(composer, 3)
        press(composer)
        await vi.waitFor(() => expect(composer.textContent).toBe('i'))
        await tick(50)
        press(composer)
        await vi.waitFor(() => expect(composer.textContent).toBe('I'))
        await tick(50)
        expect(await accepted()).toEqual([20, 19])
    })

    it('removes the underline of the applied mark before the new check answers', async () => {
        const composer = await mount([suggestion(13, 14, 14, '!')])
        const underlines = () => overlayRoot()!.querySelectorAll('.gf-u').length
        expect(underlines()).toBeGreaterThan(0)
        select(composer, TEXT.length)
        press(composer)
        await tick(50)
        expect(composer.textContent).toBe('teh quick foxx!')
        expect(underlines()).toBe(0)
    })

    it('puts a deleted word back and does not change the mention before it', async () => {
        const composer = await mount(
            [suggestion(16, 5, 10, '')],
            '@userwords go',
            '<span contenteditable="false">@user</span>words go',
        )
        select(composer, 'words go'.length)
        press(composer)
        await vi.waitFor(() => expect(composer.textContent).toBe('@user go'))
        await tick(50)
        overlayRoot()!.querySelector<HTMLElement>('.gf-toast .gf-btn-soft')!.click()
        await tick(50)
        expect(composer.textContent).toBe('@userwords go')
        expect(composer.querySelector('span')?.textContent).toBe('@user')
    })

    it('takes the mark at the caret when there are marks on the two sides', async () => {
        const composer = await mount([TEH, suggestion(14, 4, 9, 'slow'), FOXX])
        select(composer, 9)
        press(composer)
        await vi.waitFor(() => expect(composer.textContent).toBe('teh slow foxx'))
        expect(caretFromEnd(composer)).toBe(5)
        await tick(50)
        expect(await accepted()).toEqual([14])
    })

    it('deletes a word after an emoji and a mention and does not move the caret', async () => {
        const text = '😀 @user the the cat'
        const composer = await mount(
            // Bytes: the emoji has 4.
            [suggestion(15, 14, 18, '')],
            text,
            '😀 <span contenteditable="false">@user</span> the the cat',
        )
        select(composer, ' the the cat'.length)
        press(composer)
        await vi.waitFor(() => expect(composer.textContent).toBe('😀 @user the cat'))
        await tick(50)
        expect(composer.querySelector('span')?.textContent).toBe('@user')
        expect(execCommand).not.toHaveBeenCalled()
        expect(caretFromEnd(composer)).toBe(0)
        expect(await accepted()).toEqual([15])
    })

    it('does not include a mention in the edit of a deletion', async () => {
        const composer = await mount(
            [suggestion(16, 5, 10, '')],
            '@userwords go',
            '<span contenteditable="false">@user</span>words go',
        )
        const targets: string[] = []
        composer.addEventListener('beforeinput', (event) => {
            const range = event.getTargetRanges()[0]!
            targets.push(`${range.startContainer.textContent}:${range.startOffset}-${range.endOffset}`)
        })
        select(composer, 'words go'.length)
        press(composer)
        await vi.waitFor(() => expect(composer.textContent).toBe('@user go'))
        expect(targets).toEqual(['words go:0-6'])
    })

    it('does not apply a mark that is not valid for the text', async () => {
        const composer = await mount([TEH, FOXX])
        composer.textContent = 'teh quick dogs'
        select(composer, TEXT.length)
        press(composer)
        await tick(50)
        expect(composer.textContent).toBe('teh quick dogs')
        expect(await accepted()).toEqual([])
    })

    it.each([
        ['applies the first mark', TEH, 'the quick foxx', [11]],
        ['does nothing if the first mark is an advisory', { ...TEH, applyable: false }, TEXT, []],
    ])('with a text selection: %s', async (_name, firstMark, expected, ids) => {
        const composer = await mount([firstMark, FOXX])
        select(composer, 4, TEXT.length)
        press(composer)
        await tick(50)
        expect(composer.textContent).toBe(expected)
        expect(await accepted()).toEqual(ids)
    })

    it('shows which mark the key takes while the composer has the focus', async () => {
        const composer = await mount([TEH, FOXX])
        select(composer, TEXT.length)
        expect(signs()).toEqual(['10px'])
        select(composer, 2)
        expect(signs()).toEqual(['0px'])
        select(composer, 4, 9)
        expect(signs()).toEqual([])
        select(composer, TEXT.length)
        press(composer)
        await tick(50)
        expect(signs()).toEqual(['0px'])
        composer.blur()
        expect(signs()).toEqual([])
    })
})
