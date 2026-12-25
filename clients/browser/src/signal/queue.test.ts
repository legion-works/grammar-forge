import { afterEach, describe, expect, it, vi } from 'vitest'
import { createSignalQueue } from '@/signal/queue'
import type { SignalEvent } from '@/api/client'

afterEach(() => {
    vi.useRealTimers()
})

describe('createSignalQueue', () => {
    it('sends the events of one debounce window one at a time, in order', async () => {
        vi.useFakeTimers()
        const send = vi
            .fn<(events: SignalEvent[]) => Promise<unknown>>()
            .mockResolvedValue(undefined)
        const q = createSignalQueue({ send, debounceMs: 1000 })

        q.enqueue({ action: 'accepted', source: 'browser' })
        q.enqueue({ action: 'rejected', category: 'spelling', source: 'browser' })
        q.enqueue({ action: 'ignored', category: 'grammar', source: 'browser' })

        expect(send).not.toHaveBeenCalled()

        await vi.advanceTimersByTimeAsync(1000)
        await Promise.resolve()

        const batch = send.mock.calls.flatMap(([events]) => events)
        expect(send).toHaveBeenCalledTimes(3)
        expect(batch[0]).toEqual({ action: 'accepted', source: 'browser' })
        expect(batch[1]).toEqual({ action: 'rejected', category: 'spelling', source: 'browser' })
        expect(batch[2]).toEqual({ action: 'ignored', category: 'grammar', source: 'browser' })
    })

    it('flush() sends buffered events immediately and clears the buffer', async () => {
        const send = vi
            .fn<(events: SignalEvent[]) => Promise<unknown>>()
            .mockResolvedValue(undefined)
        const q = createSignalQueue({ send, debounceMs: 1000 })

        q.enqueue({ action: 'accepted', category: 'style', source: 'browser' })
        await q.flush()

        expect(send).toHaveBeenCalledTimes(1)
        expect(send.mock.calls[0]![0]).toEqual([
            { action: 'accepted', category: 'style', source: 'browser' },
        ])

        await q.flush()
        expect(send).toHaveBeenCalledTimes(1)
    })

    it('swallows send errors and does not throw out of enqueue or flush', async () => {
        const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
        const send = vi
            .fn<(events: SignalEvent[]) => Promise<unknown>>()
            .mockRejectedValue(new Error('network down'))
        const q = createSignalQueue({ send, debounceMs: 1000 })

        expect(() => q.enqueue({ action: 'accepted', source: 'browser' })).not.toThrow()
        await expect(q.flush()).resolves.toBeUndefined()
        expect(warn).toHaveBeenCalled()
    })

    it('P0-2: requeues a failed batch instead of dropping it, so the next flush retries it', async () => {
        vi.spyOn(console, 'warn').mockImplementation(() => {})
        const send = vi
            .fn<(events: SignalEvent[]) => Promise<unknown>>()
            .mockRejectedValueOnce(new Error('network down'))
            .mockResolvedValue(undefined)
        const q = createSignalQueue({ send, debounceMs: 1000 })

        q.enqueue({ action: 'accepted', category: 'spelling', source: 'browser' })
        await q.flush()
        expect(send).toHaveBeenCalledTimes(1)

        // The failed batch must not be lost — it should go out again on the
        // next flush, ahead of anything enqueued after the failure.
        q.enqueue({ action: 'rejected', category: 'grammar', source: 'browser' })
        await q.flush()

        expect(send.mock.calls.slice(1).flatMap(([events]) => events)).toEqual([
            { action: 'accepted', category: 'spelling', source: 'browser' },
            { action: 'rejected', category: 'grammar', source: 'browser' },
        ])
    })

    const event = (id: number): SignalEvent => ({ id, action: 'accepted', source: 'browser' })

    it('does not send an event again when a later one fails', async () => {
        vi.spyOn(console, 'warn').mockImplementation(() => {})
        const send = vi
            .fn<(events: SignalEvent[]) => Promise<unknown>>()
            .mockResolvedValueOnce(undefined)
            .mockRejectedValueOnce(new Error('503'))
            .mockResolvedValue(undefined)
        const q = createSignalQueue({ send })
        q.enqueue(event(1))
        q.enqueue(event(2))
        q.enqueue(event(3))
        await q.flush()
        await q.flush()
        const ids = send.mock.calls.flatMap(([events]) => events.map(({ id }) => id))
        expect(ids).toEqual([1, 2, 2, 3])
    })

    it('keeps the order when a flush starts during a slow send', async () => {
        let finish = (): void => {}
        const send = vi
            .fn<(events: SignalEvent[]) => Promise<unknown>>()
            .mockReturnValueOnce(new Promise<void>((resolve) => (finish = resolve)))
            .mockResolvedValue(undefined)
        const q = createSignalQueue({ send })
        q.enqueue(event(1))
        const first = q.flush()
        q.enqueue(event(2))
        const second = q.flush()
        expect(send).toHaveBeenCalledTimes(1)
        finish()
        await Promise.all([first, second])
        expect(send.mock.calls.map(([events]) => events[0]!.id)).toEqual([1, 2])
    })

    it('does not send the event of a running drain also through sendFinal', async () => {
        let finish = (): void => {}
        const send = vi
            .fn<(events: SignalEvent[]) => Promise<unknown>>()
            .mockReturnValueOnce(new Promise<void>((resolve) => (finish = resolve)))
        const sendFinal = vi.fn<(events: SignalEvent[]) => void>()
        const q = createSignalQueue({ send, sendFinal })
        q.enqueue(event(1))
        q.enqueue(event(2))
        const running = q.flush()
        q.flushFinal()
        finish()
        await running
        expect(sendFinal).toHaveBeenCalledExactlyOnceWith([event(2)])
        expect(send).toHaveBeenCalledTimes(1)
    })

    it('retryFailed() sends only after a failure', async () => {
        vi.spyOn(console, 'warn').mockImplementation(() => {})
        const send = vi
            .fn<(events: SignalEvent[]) => Promise<unknown>>()
            .mockRejectedValueOnce(new Error('network down'))
            .mockResolvedValue(undefined)
        const q = createSignalQueue({ send })
        q.enqueue(event(1))
        q.retryFailed()
        expect(send).not.toHaveBeenCalled()
        await q.flush()
        q.retryFailed()
        expect(send).toHaveBeenCalledTimes(2)
    })

    it('warns one time for each outage', async () => {
        const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
        warn.mockClear()
        const send = vi
            .fn<(events: SignalEvent[]) => Promise<unknown>>()
            .mockRejectedValue(new Error('network down'))
        const q = createSignalQueue({ send })
        q.enqueue({ id: 1, action: 'accepted', source: 'browser' })
        await q.flush()
        await q.flush()
        expect(warn).toHaveBeenCalledTimes(1)

        send.mockResolvedValueOnce(undefined)
        await q.flush()
        q.enqueue({ id: 2, action: 'accepted', source: 'browser' })
        await q.flush()
        expect(warn).toHaveBeenCalledTimes(2)
    })

    it('P0-2: caps the requeue buffer and drops the OLDEST events first', async () => {
        vi.spyOn(console, 'warn').mockImplementation(() => {})
        const send = vi
            .fn<(events: SignalEvent[]) => Promise<unknown>>()
            .mockRejectedValueOnce(new Error('network down'))
            .mockResolvedValue(undefined)
        const q = createSignalQueue({ send, debounceMs: 1000, maxBufferSize: 2 })

        q.enqueue({ id: 1, action: 'accepted', source: 'browser' })
        q.enqueue({ id: 2, action: 'accepted', source: 'browser' })
        q.enqueue({ id: 3, action: 'accepted', source: 'browser' })
        await q.flush()
        expect(send).toHaveBeenCalledTimes(1)

        await q.flush()
        // Cap is 2 — the oldest (id 1) was dropped, ids 2 and 3 survive.
        expect(send.mock.calls.slice(1).flatMap(([events]) => events)).toEqual([
            { id: 2, action: 'accepted', source: 'browser' },
            { id: 3, action: 'accepted', source: 'browser' },
        ])
    })

    it('P0-2: flushFinal() drains the buffer synchronously through sendFinal (for pagehide)', () => {
        const send = vi
            .fn<(events: SignalEvent[]) => Promise<unknown>>()
            .mockResolvedValue(undefined)
        const sendFinal = vi.fn<(events: SignalEvent[]) => void>()
        const q = createSignalQueue({ send, sendFinal, debounceMs: 1000 })

        q.enqueue({ action: 'accepted', source: 'browser' })
        q.flushFinal()

        expect(sendFinal).toHaveBeenCalledTimes(1)
        expect(sendFinal.mock.calls[0]![0]).toEqual([{ action: 'accepted', source: 'browser' }])
        expect(send).not.toHaveBeenCalled()

        // Buffer is drained — a second flushFinal with nothing queued is a no-op.
        q.flushFinal()
        expect(sendFinal).toHaveBeenCalledTimes(1)
    })

    it('P0-2: flushFinal() falls back to fire-and-forget `send` when no sendFinal is provided', () => {
        const send = vi
            .fn<(events: SignalEvent[]) => Promise<unknown>>()
            .mockResolvedValue(undefined)
        const q = createSignalQueue({ send, debounceMs: 1000 })

        q.enqueue({ action: 'accepted', source: 'browser' })
        expect(() => q.flushFinal()).not.toThrow()

        expect(send).toHaveBeenCalledTimes(1)
        expect(send.mock.calls[0]![0]).toEqual([{ action: 'accepted', source: 'browser' }])
    })
})
