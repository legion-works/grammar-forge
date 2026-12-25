import { isTextRefused } from '@/api/status-error'

// Shared by all three clients. Holds the checks back while the bridge does
// not answer, so that typing starts no request that cannot succeed.

/** An update of the bridge takes some seconds. */
const FIRST_PROBE_MS = 3_000
/** With the 8 s limit of a request, a recovery is found in less than 30 s. */
const PROBE_INTERVAL_MS = 15_000
/** A bridge can answer /health and fail each check. */
const SLOW_PROBE_INTERVAL_MS = 60_000
const FAST_AUTOMATIC_CHECKS = 3
/** A newer check can abort an older one before its time limit. Without this
 *  limit, steady typing hides a bridge that never answers. */
const SILENCE_LIMIT_MS = 4_000

export interface BridgeGateOptions {
    /** GET /health. A rejection means that the bridge does not answer. */
    probe: () => Promise<unknown>
    /** True while the user can type in a field of this window. */
    isActive: () => boolean
    /** Start the checks that did not get an answer. */
    onRecovered: () => void
}

export interface GateCheck {
    /** A partial answer came. */
    heard: () => void
    answered: () => void
    /** current: false if a newer check replaced this one. */
    failed: (error: unknown, current?: boolean) => void
}

export interface BridgeGate {
    /** Call before each check. null: do not send the check now. */
    begin: () => GateCheck | null
    isHeld: () => boolean
    /** Call when a field gets the focus. */
    wake: () => void
    stop: () => void
}

export function createBridgeGate(options: BridgeGateOptions): BridgeGate {
    let held = false
    let stopped = false
    let probing = false
    let recovering = false
    /** A text waits for a check. */
    let waiting = false
    let failedAutomaticChecks = 0
    let timer: ReturnType<typeof setTimeout> | null = null
    let nextProbeAt = 0
    /** Set by a failure while a /health request or its wait is active. */
    let nextCheckAt = 0
    let lastCheck = 0
    let lastAnswered = 0

    const clearTimer = (): void => {
        if (timer !== null) clearTimeout(timer)
        timer = null
    }

    const probeAfter = (ms: number): void => {
        clearTimer()
        nextProbeAt = Date.now() + ms
        timer = setTimeout(() => void probeBridge(), ms)
    }

    const recover = (): void => {
        held = false
        nextCheckAt = 0
        if (!waiting) return
        waiting = false
        recovering = true
        try {
            options.onRecovered()
        } finally {
            recovering = false
        }
    }

    const probeBridge = async (): Promise<void> => {
        timer = null
        if (probing || !options.isActive()) return
        held = true
        probing = true
        nextProbeAt = Date.now() + PROBE_INTERVAL_MS
        const reachable = await options.probe().then(
            () => true,
            () => false,
        )
        probing = false
        if (stopped || !held) return
        // The clock can go back, so limit the wait.
        const wait = Math.min(SLOW_PROBE_INTERVAL_MS, nextCheckAt - Date.now())
        if (!reachable) probeAfter(PROBE_INTERVAL_MS)
        else if (wait > 0) probeAfter(wait)
        else if (options.isActive()) recover()
        // The focus went away during the request. Ask again when it comes back.
        else nextProbeAt = 0
    }

    const wake = (): void => {
        if (stopped || !held || probing || timer !== null || !options.isActive()) return
        // The clock can go back, so limit the wait.
        probeAfter(Math.min(PROBE_INTERVAL_MS, Math.max(0, nextProbeAt - Date.now())))
    }

    return {
        begin: () => {
            const automatic = recovering
            if (!automatic) failedAutomaticChecks = 0
            if (held) {
                waiting = true
                // An edit ends the slow interval.
                nextCheckAt = Math.min(nextCheckAt, Date.now() + PROBE_INTERVAL_MS)
                if (timer !== null && nextProbeAt - Date.now() > PROBE_INTERVAL_MS) {
                    probeAfter(PROBE_INTERVAL_MS)
                }
                wake()
                return null
            }
            const id = ++lastCheck
            let settled = false
            const answered = (): void => {
                if (stopped || settled) return
                settled = true
                lastAnswered = Math.max(lastAnswered, id)
                clearTimer()
                if (held) recover()
            }
            if (timer === null && !probing && !stopped) probeAfter(SILENCE_LIMIT_MS)
            return {
                heard: () => {
                    if (!stopped && !held) clearTimer()
                },
                answered,
                failed: (error, current = true) => {
                    if (isTextRefused(error)) return answered()
                    if (stopped || settled) return
                    settled = true
                    // A newer check already got an answer.
                    if (!current && id < lastAnswered) return
                    waiting = true
                    if (automatic) failedAutomaticChecks += 1
                    let delay = SLOW_PROBE_INTERVAL_MS
                    if (!automatic) delay = FIRST_PROBE_MS
                    else if (failedAutomaticChecks < FAST_AUTOMATIC_CHECKS)
                        delay = PROBE_INTERVAL_MS
                    // A slow check can fail after the silence limit started /health.
                    if (held || probing) nextCheckAt = Date.now() + delay
                    else probeAfter(delay)
                    held = true
                },
            }
        },
        isHeld: () => held,
        wake,
        stop: () => {
            stopped = true
            clearTimer()
        },
    }
}
