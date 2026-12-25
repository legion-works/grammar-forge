import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createBridgeGate, type BridgeGate } from '@/api/bridge-gate'
import { BridgeStatusError } from '@/api/status-error'

describe('createBridgeGate', () => {
    const probe = vi.fn<() => Promise<unknown>>()
    const onRecovered = vi.fn<() => void>()
    let active: boolean
    let gate: BridgeGate
    const down = new TypeError('Failed to fetch')

    beforeEach(() => {
        vi.useFakeTimers()
        probe.mockReset().mockRejectedValue(down)
        onRecovered.mockReset()
        active = true
        gate = createBridgeGate({ probe, isActive: () => active, onRecovered })
    })
    afterEach(() => {
        gate.stop()
        vi.useRealTimers()
    })

    it('holds the checks after one failure and asks for health after 3 s, then each 15 s', async () => {
        gate.begin()!.failed(down)
        expect(gate.isHeld()).toBe(true)
        expect(gate.begin()).toBeNull()
        await vi.advanceTimersByTimeAsync(2999)
        expect(probe).not.toHaveBeenCalled()
        await vi.advanceTimersByTimeAsync(1)
        expect(probe).toHaveBeenCalledTimes(1)
        await vi.advanceTimersByTimeAsync(45_000)
        expect(probe).toHaveBeenCalledTimes(4)
        probe.mockResolvedValue({})
        await vi.advanceTimersByTimeAsync(15_000)
        expect(onRecovered).toHaveBeenCalledOnce()
        expect(gate.isHeld()).toBe(false)
    })

    it('finds a silent bridge when newer checks always abort the older ones', async () => {
        gate.begin()
        await vi.advanceTimersByTimeAsync(2000)
        gate.begin()
        await vi.advanceTimersByTimeAsync(2000)
        expect(probe).toHaveBeenCalledOnce()
        expect(gate.begin()).toBeNull()
    })

    it('does not hold the checks of a slow bridge that answers /health', async () => {
        probe.mockResolvedValue({})
        const check = gate.begin()!
        await vi.advanceTimersByTimeAsync(5000)
        expect(gate.isHeld()).toBe(false)
        expect(onRecovered).not.toHaveBeenCalled()
        check.answered()
        await vi.advanceTimersByTimeAsync(60_000)
        expect(probe).toHaveBeenCalledOnce()
    })

    it('starts the check that it held when an older check gets its answer', async () => {
        probe.mockReturnValue(new Promise(() => {}))
        const slow = gate.begin()!
        await vi.advanceTimersByTimeAsync(4000)
        expect(gate.begin()).toBeNull()
        slow.answered()
        expect(onRecovered).toHaveBeenCalledOnce()
    })

    it('ignores a late failure of a replaced check when a newer check has an answer', () => {
        const old = gate.begin()!
        gate.begin()!.answered()
        old.failed(down, false)
        expect(gate.isHeld()).toBe(false)
    })

    it('checks again when the current text failed, also if a newer check has an answer', async () => {
        probe.mockResolvedValue({})
        const field = gate.begin()!
        gate.begin()!.answered()
        field.failed(down, true)
        await vi.advanceTimersByTimeAsync(3000)
        expect(onRecovered).toHaveBeenCalledOnce()
    })

    it('checks each 60 s when each check fails although the bridge answers /health', async () => {
        probe.mockResolvedValue({})
        onRecovered.mockImplementation(() => gate.begin()?.failed(down))
        gate.begin()!.failed(down)
        // At 3, 18 and 33 s, then each 60 s.
        await vi.advanceTimersByTimeAsync(33_000)
        expect(onRecovered).toHaveBeenCalledTimes(3)
        await vi.advanceTimersByTimeAsync(59_000)
        expect(onRecovered).toHaveBeenCalledTimes(3)
        await vi.advanceTimersByTimeAsync(1000)
        expect(onRecovered).toHaveBeenCalledTimes(4)
        await vi.advanceTimersByTimeAsync(600_000)
        expect(onRecovered).toHaveBeenCalledTimes(14)

        onRecovered.mockImplementation(() => gate.begin()?.answered())
        await vi.advanceTimersByTimeAsync(60_000)
        probe.mockClear()
        await vi.advanceTimersByTimeAsync(600_000)
        expect(probe).not.toHaveBeenCalled()
    })

    describe('when each check fails after 5 s and /health answers after 2 s', () => {
        let checks: number[]
        beforeEach(() => {
            const start = Date.now()
            checks = []
            const check = (): void => {
                const running = gate.begin()
                setTimeout(() => running?.failed(down), 5000)
            }
            probe.mockImplementation(() => new Promise((resolve) => setTimeout(resolve, 2000)))
            onRecovered.mockImplementation(() => {
                checks.push((Date.now() - start) / 1000)
                check()
            })
            check()
        })

        it('keeps the intervals of 3, 15 and 60 s after each failure', async () => {
            await vi.advanceTimersByTimeAsync(200_000)
            // The failures are at 5, 15, 37, 59, 126 and 193 s.
            expect(checks).toEqual([10, 32, 54, 121, 188])
        })

        it('ends the 60 s interval when the user types during the /health request', async () => {
            await vi.advanceTimersByTimeAsync(59_500)
            expect(checks).toEqual([10, 32, 54])
            expect(gate.begin()).toBeNull()
            await vi.advanceTimersByTimeAsync(20_000)
            expect(checks).toEqual([10, 32, 54, 76.5])
        })
    })

    it('ends the 60 s interval when the user types', async () => {
        probe.mockResolvedValue({})
        onRecovered.mockImplementation(() => gate.begin()?.failed(down))
        gate.begin()!.failed(down)
        await vi.advanceTimersByTimeAsync(34_000)
        expect(gate.begin()).toBeNull()
        await vi.advanceTimersByTimeAsync(15_000)
        expect(onRecovered).toHaveBeenCalledTimes(4)
    })

    it('does not repeat a text that the bridge refuses', async () => {
        probe.mockResolvedValue({})
        onRecovered.mockImplementation(() =>
            gate.begin()?.failed(new BridgeStatusError('/correct', 413)),
        )
        gate.begin()!.failed(down)
        await vi.advanceTimersByTimeAsync(600_000)
        expect(onRecovered).toHaveBeenCalledOnce()
        expect(probe).toHaveBeenCalledOnce()
    })

    it('waits for the next focus when the focus goes away during the health request', async () => {
        let finish = (_value: unknown): void => {}
        probe.mockReturnValue(new Promise((resolve) => (finish = resolve)))
        gate.begin()!.failed(down)
        await vi.advanceTimersByTimeAsync(3000)
        active = false
        finish({})
        await vi.advanceTimersByTimeAsync(60_000)
        expect(onRecovered).not.toHaveBeenCalled()
        expect(gate.isHeld()).toBe(true)
        active = true
        probe.mockResolvedValue({})
        gate.wake()
        await vi.advanceTimersByTimeAsync(0)
        expect(onRecovered).toHaveBeenCalledOnce()
    })

    it('stays open when the bridge refuses one text', () => {
        gate.begin()!.failed(new BridgeStatusError('/correct', 400))
        expect(gate.isHeld()).toBe(false)
        gate.begin()!.failed(new BridgeStatusError('/correct', 404))
        expect(gate.isHeld()).toBe(true)
    })

    it('asks for health only with the focus and never more than one time in 15 s', async () => {
        gate.begin()!.failed(down)
        active = false
        await vi.advanceTimersByTimeAsync(60_000)
        gate.wake()
        await vi.advanceTimersByTimeAsync(60_000)
        expect(probe).not.toHaveBeenCalled()
        active = true
        for (let i = 0; i < 10; i++) {
            gate.wake()
            await vi.advanceTimersByTimeAsync(1000)
        }
        expect(probe).toHaveBeenCalledOnce()
    })

    it('does nothing after stop, also for a late answer', async () => {
        const checks = [gate.begin()!, gate.begin()!, gate.begin()!]
        gate.begin()!.failed(down)
        gate.stop()
        gate.wake()
        checks[0]!.answered()
        checks[1]!.heard()
        checks[2]!.failed(down)
        await vi.advanceTimersByTimeAsync(60_000)
        expect(probe).not.toHaveBeenCalled()
        expect(onRecovered).not.toHaveBeenCalled()
        expect(gate.isHeld()).toBe(true)
    })
})
