// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { OVERLAY_CSS } from '@/overlay/styles'
import { showToast } from '@/overlay/toast'

function declaredPointerEvents(css: string, selector: string): string | null {
    const stripped = css.replace(/\/\*[\s\S]*?\*\//g, '')
    const rule = new RegExp(`${selector}\\s*\\{([^}]*)\\}`, 's').exec(stripped)
    const declaration = /(?:^|;)\s*pointer-events:\s*([^;]+);/.exec(rule?.[1] ?? '')
    return declaration?.[1]?.trim() ?? null
}

function mkRoot(): ShadowRoot {
    const host = document.createElement('div')
    document.body.appendChild(host)
    return host.attachShadow({ mode: 'open' })
}

describe('showToast', () => {
    beforeEach(() => {
        vi.useFakeTimers()
    })
    afterEach(() => {
        vi.useRealTimers()
    })

    it('renders the message and an action button styled as .gf-btn-soft', () => {
        const root = mkRoot()
        showToast(root, { message: 'Ignored', actionLabel: 'Undo', onAction: () => {} })
        const toast = root.querySelector('.gf-toast') as HTMLElement
        expect(toast).not.toBeNull()
        expect(toast.getAttribute('role')).toBe('status')
        const btn = toast.querySelector('button') as HTMLButtonElement
        expect(btn).not.toBeNull()
        expect(btn.classList.contains('gf-btn-soft')).toBe(true)
        expect(btn.classList.contains('gf-toast__action')).toBe(false)
        expect(btn.textContent).toBe('Undo')
    })

    it('clears a supplied host rect while preserving the default bottom placement', () => {
        const root = mkRoot()
        const clearRect = new DOMRect(10, Math.floor(window.innerHeight / 2), 300, 120)
        showToast(root, { message: 'Applied', clearRect } as Parameters<typeof showToast>[1])
        const clearedToast = root.querySelector('.gf-toast') as HTMLElement
        const resolvedBottom = Number.parseFloat(clearedToast.style.bottom)

        expect(window.innerHeight - resolvedBottom).toBe(clearRect.top - 12)

        showToast(root, { message: 'Default placement' })
        const defaultToast = root.querySelector('.gf-toast') as HTMLElement
        expect(defaultToast.style.bottom).toBe('')
    })

    it('keeps the toast on screen when there is not enough room above the host', () => {
        const root = mkRoot()
        const toastHeight = 48
        const measure = vi
            .spyOn(Element.prototype, 'getBoundingClientRect')
            .mockReturnValue(new DOMRect(0, 0, 100, toastHeight))
        try {
            showToast(root, { message: 'Applied', clearRect: new DOMRect(10, 20, 300, 120) })
        } finally {
            measure.mockRestore()
        }
        const toast = root.querySelector<HTMLElement>('.gf-toast')!
        expect(toast.style.bottom).toBe(`${window.innerHeight - toastHeight}px`)
    })

    it('makes only the toast action clickable', () => {
        expect(declaredPointerEvents(OVERLAY_CSS, '\\.gf-toast')).toBe('none')
        expect(declaredPointerEvents(OVERLAY_CSS, '\\.gf-toast\\s+\\.gf-btn-soft')).toBe('auto')
    })

    it('renders the primary message in .gf-toast__text', () => {
        const root = mkRoot()
        showToast(root, { message: 'Won\u2019t flag this again', onAction: () => {} })
        const text = root.querySelector('.gf-toast__text') as HTMLElement
        expect(text).not.toBeNull()
        expect(text.textContent).toBe('Won\u2019t flag this again')
    })

    it('renders the sub line in .gf-toast__sub when subText is provided', () => {
        const root = mkRoot()
        showToast(root, {
            message: 'Accepted',
            subText: 'Grammar rule \u00b7 signal sent',
            onAction: () => {},
        })
        const sub = root.querySelector('.gf-toast__sub') as HTMLElement
        expect(sub).not.toBeNull()
        expect(sub.textContent).toBe('Grammar rule \u00b7 signal sent')
    })

    it('omits .gf-toast__sub when no subText is provided', () => {
        const root = mkRoot()
        showToast(root, { message: 'Accepted', onAction: () => {} })
        expect(root.querySelector('.gf-toast__sub')).toBeNull()
    })

    it('renders the leading icon emoji in .gf-toast__icon when provided', () => {
        const root = mkRoot()
        showToast(root, { message: 'Accepted', icon: '\u2728', onAction: () => {} })
        const icon = root.querySelector('.gf-toast__icon') as HTMLElement
        expect(icon).not.toBeNull()
        expect(icon.textContent).toBe('\u2728')
    })

    it('omits the icon span when no icon is provided', () => {
        const root = mkRoot()
        showToast(root, { message: 'Accepted', onAction: () => {} })
        expect(root.querySelector('.gf-toast__icon')).toBeNull()
    })

    it('fires onUndo and dismisses when the Undo button is clicked', () => {
        const root = mkRoot()
        const onUndo = vi.fn<() => void>()
        showToast(root, { message: 'Ignored', onUndo })
        const btn = root.querySelector('button') as HTMLButtonElement
        btn.click()
        expect(onUndo).toHaveBeenCalledTimes(1)
        expect(root.querySelector('.gf-toast')).toBeNull()
    })

    it('treats onAction as a back-compat alias for onUndo (still fires on click)', () => {
        const root = mkRoot()
        const onAction = vi.fn<() => void>()
        showToast(root, { message: 'Ignored', onAction })
        const btn = root.querySelector('button') as HTMLButtonElement
        btn.click()
        expect(onAction).toHaveBeenCalledTimes(1)
        expect(root.querySelector('.gf-toast')).toBeNull()
    })

    it('prefers onUndo over onAction when both are passed', () => {
        const root = mkRoot()
        const onAction = vi.fn<() => void>()
        const onUndo = vi.fn<() => void>()
        showToast(root, { message: 'Ignored', onAction, onUndo })
        const btn = root.querySelector('button') as HTMLButtonElement
        btn.click()
        expect(onUndo).toHaveBeenCalledTimes(1)
        expect(onAction).not.toHaveBeenCalled()
    })

    it('auto-dismisses after the default duration (1200ms) and fires onDismiss', () => {
        const root = mkRoot()
        const onDismiss = vi.fn<() => void>()
        showToast(root, { message: 'Ignored', onAction: () => {}, onDismiss })
        expect(root.querySelector('.gf-toast')).not.toBeNull()
        vi.advanceTimersByTime(1199)
        expect(root.querySelector('.gf-toast')).not.toBeNull()
        expect(onDismiss).not.toHaveBeenCalled()
        vi.advanceTimersByTime(1)
        expect(root.querySelector('.gf-toast')).toBeNull()
        expect(onDismiss).toHaveBeenCalledTimes(1)
    })

    it('auto-dismisses after a custom durationMs and fires onDismiss', () => {
        const root = mkRoot()
        const onDismiss = vi.fn<() => void>()
        showToast(root, {
            message: 'Ignored',
            onAction: () => {},
            onDismiss,
            durationMs: 500,
        })
        expect(root.querySelector('.gf-toast')).not.toBeNull()
        vi.advanceTimersByTime(500)
        expect(root.querySelector('.gf-toast')).toBeNull()
        expect(onDismiss).toHaveBeenCalledTimes(1)
    })

    it('the Undo click cancels the auto-dismiss timer and does NOT fire onDismiss', () => {
        const root = mkRoot()
        const onDismiss = vi.fn<() => void>()
        showToast(root, { message: 'Ignored', onAction: () => {}, onDismiss })
        const btn = root.querySelector('button') as HTMLButtonElement
        btn.click()
        vi.advanceTimersByTime(5000)
        expect(onDismiss).not.toHaveBeenCalled()
    })

    it('manual dismiss() fires onDismiss exactly once (idempotent)', () => {
        const root = mkRoot()
        const onDismiss = vi.fn<() => void>()
        const h = showToast(root, { message: 'Ignored', onAction: () => {}, onDismiss })
        h.dismiss()
        expect(onDismiss).toHaveBeenCalledTimes(1)
        expect(() => h.dismiss()).not.toThrow()
        expect(onDismiss).toHaveBeenCalledTimes(1)
    })

    it('manual dismiss() cancels the auto-dismiss timer — timer callback is a no-op', () => {
        const root = mkRoot()
        const onDismiss = vi.fn<() => void>()
        const h = showToast(root, {
            message: 'Ignored',
            onAction: () => {},
            onDismiss,
            durationMs: 500,
        })
        // Manual dismiss fires onDismiss once and clears the timer.
        h.dismiss()
        expect(onDismiss).toHaveBeenCalledTimes(1)
        // Advance well past the original auto-dismiss — the cleared timer's
        // callback must not fire into a detached node and must not
        // double-report onDismiss.
        vi.advanceTimersByTime(5000)
        expect(onDismiss).toHaveBeenCalledTimes(1)
        expect(root.querySelector('.gf-toast')).toBeNull()
    })

    it('keeps only one toast per root (the new one replaces the old)', () => {
        const root = mkRoot()
        showToast(root, { message: 'A', onAction: () => {} })
        showToast(root, { message: 'B', onAction: () => {} })
        const toasts = root.querySelectorAll('.gf-toast')
        expect(toasts).toHaveLength(1)
        expect(toasts[0]!.querySelector('.gf-toast__text')?.textContent).toBe('B')
    })

    it('placement audit: replacing a toast fires the OLD toast\'s onDismiss immediately (matches the documented "or replacement" contract)', () => {
        // Previously the replacement path was a blunt DOM sweep
        // (querySelectorAll('.gf-toast').forEach(n => n.remove())) that
        // bypassed the old toast's own dismiss() entirely — its onDismiss
        // never fired at replacement time (contradicting the "or
        // replacement" contract documented at the top of this file) and its
        // auto-dismiss timer kept ticking in the background.
        const root = mkRoot()
        const onDismissA = vi.fn<() => void>()
        showToast(root, { message: 'A', onAction: () => {}, onDismiss: onDismissA })
        expect(onDismissA).not.toHaveBeenCalled()
        showToast(root, { message: 'B', onAction: () => {} })
        expect(onDismissA).toHaveBeenCalledTimes(1)
    })

    it("placement audit: replacing a toast cancels the OLD toast's auto-dismiss timer — no orphaned late-firing onDismiss", () => {
        const root = mkRoot()
        const onDismissA = vi.fn<() => void>()
        showToast(root, {
            message: 'A',
            onAction: () => {},
            onDismiss: onDismissA,
            durationMs: 5000,
        })
        showToast(root, { message: 'B', onAction: () => {} })
        expect(onDismissA).toHaveBeenCalledTimes(1)
        // Advance well past toast A's original 5000ms duration — its timer
        // must already be cleared, so onDismiss must NOT fire a second time.
        vi.advanceTimersByTime(10000)
        expect(onDismissA).toHaveBeenCalledTimes(1)
    })

    it('a rapid-fire sequence of several toasts only ever leaves the LAST one mounted, each prior firing onDismiss exactly once', () => {
        const root = mkRoot()
        const dismisses: string[] = []
        showToast(root, { message: 'A', onAction: () => {}, onDismiss: () => dismisses.push('A') })
        showToast(root, { message: 'B', onAction: () => {}, onDismiss: () => dismisses.push('B') })
        showToast(root, { message: 'C', onAction: () => {}, onDismiss: () => dismisses.push('C') })
        expect(dismisses).toEqual(['A', 'B'])
        expect(root.querySelectorAll('.gf-toast')).toHaveLength(1)
        expect(root.querySelector('.gf-toast__text')?.textContent).toBe('C')
        vi.advanceTimersByTime(5000)
        // C auto-dismisses naturally; A and B must not fire again.
        expect(dismisses).toEqual(['A', 'B', 'C'])
    })
})
