// The content-script pipeline. The pure orchestrator: ask the bridge for
// corrections, verify every byte span, attach a display category, and return
// renderable items. Kept free of DOM and network state so it can be unit-tested
// with stubbed dependencies. The wiring (event listeners, debouncing, overlay
// render) lives in entrypoints/content; this file knows nothing about the page.

import { deriveCategory, type CATEGORY_META } from '@/api/category'
import { verifyByteSpan, verifyByteSpanWithCache } from '@/api/offset'
import { wordLevelDiff } from '@/lib/word-diff'
import type { BridgeSuggestion, Category, CorrectResponse, ItemStatus } from '@/api/types'

/** A renderable correction item — one highlight + one popover. */
export interface RenderableItem {
    /** Correction-log row id from the bridge (set once the bridge persisted the
     *  correction). Sent back with the accept/reject/ignore signal so the bridge
     *  can attribute it. Undefined when the bridge did not log this suggestion. */
    id?: number
    /** UTF-16 code-unit offsets of the minimal edit into the original `text`.
     *  Used to APPLY the fix (applyFix) and to validate staleness — NOT for the
     *  highlight rect (an insertion is zero-width here). */
    cuStart: number
    cuEnd: number
    /** Code-unit range to HIGHLIGHT (the surrounding whole word(s)). Differs
     *  from [cuStart,cuEnd) so a zero-width insertion (e.g. "sw"->"saw") still
     *  highlights its word. Used for the highlight rect + hover/click hit-test. */
    hlStart: number
    hlEnd: number
    /** Display category (resolves colour / texture / popover label). */
    category: Category
    /** Bridge-supplied message (e.g. explanation). May be empty. */
    message: string
    /** Index 0 is the default only for a non-advisory item. */
    replacements: string[]
    applyable?: boolean
    /** Original text the suggestion is replacing (the exact edit span). */
    original: string
    /** Snapshot text immediately before a zero-width edit. Used to reject an
     *  insertion whose offset shifted before the next check completes. */
    contextBefore?: string
    /** Snapshot text immediately after a zero-width edit. */
    contextAfter?: string
    /** Word-level preview of the primary replacement: the surrounding whole
     *  word(s) before vs after the edit (e.g. "was" -> "were" even though the
     *  raw span is "as" -> "ere"). Display only — apply uses the exact span. */
    diffOriginal: string
    diffCorrected: string
    /** True when the primary correction removes the text (deletion). */
    diffIsDeletion: boolean
    /** The original UTF-8 byte span from the bridge (kept for re-check + signal). */
    byteSpan: { start: number; end: number }
    /** Bridge model tag (kept for signal context). */
    model: BridgeSuggestion['model']
    /** Bridge rule id (kept for signal context). */
    ruleId?: string
    /** Bridge confidence in [0, 1]. Drives the correction-card confidence bar
     *  band (High ≥ 0.90, Medium ≥ 0.75, Low < 0.75). Undefined for LLM items
     *  the bridge did not score — those render with no bar (treated as
     *  high-confidence by the bulk accept). */
    confidence?: number
    /** Lifecycle status. New items default to `'open'`. Accepted/dismissed
     *  items are filtered out of `visibleItems()` and the card nav math. */
    status: ItemStatus
    /** True for fast-path preview frames (no id, Apply disabled until the
     *  final frame replaces the item). Set per-frame by the caller, never
     *  inferred from a missing id (a failed log also yields id-less FINAL
     *  items, which must stay fully actionable for apply-without-signal). */
    preview?: boolean
}

export interface RunCheckDeps {
    /** Call the bridge's /correct. Async; the orchestrator may debounce. */
    correct: (text: string) => Promise<CorrectResponse>
    /** Override for tests. Defaults to @/api/offset's verifyByteSpan. */
    verify?: (
        text: string,
        span: { start: number; end: number },
    ) => { start: number; end: number } | null
    /** Override for tests. Defaults to @/api/category's deriveCategory. */
    derive?: (s: BridgeSuggestion) => Category
}

export interface RunCheckResult {
    items: RenderableItem[]
    /** Suggestions that were dropped because their byte span failed verification. */
    dropped: number
}

/** Options for buildRenderableItems. */
export interface BuildItemsOptions {
    /** Mark every produced item as a fast-path preview (see RenderableItem.preview). */
    preview?: boolean
}

interface RenderableItemKey {
    cuStart: number
    cuEnd: number
    replacement: string
    advisory: boolean
}

const INSERTION_CONTEXT_WINDOW_CODE_UNITS = 12

/**
 * Transform one /correct-shaped response into renderable items. Pure and
 * synchronous — the SSE staged path calls this once per frame; runCheck
 * wraps it for the single-shot path.
 */
export function buildRenderableItems(
    text: string,
    res: CorrectResponse,
    deps: Omit<RunCheckDeps, 'correct'> = {},
    opts: BuildItemsOptions = {},
): RunCheckResult {
    const verify = deps.verify ?? verifyByteSpan
    const derive = deps.derive ?? ((s: BridgeSuggestion) => deriveCategory(s))
    // The plan's P1 fix: cache the per-suggestion byte→code-unit
    // mapping keyed on (suggestionId, text). `verifyByteSpan` is
    // O(N) per call; caching the result on cache hit turns the loop
    // into O(K) verify calls. The text-hash defaults to the text
    // itself — V8 hashes strings in O(1) on identity, O(length) on
    // inequality (same as the existing `text.slice` round-trip but
    // per-id). `verifyByteSpanWithCache` short-circuits to a direct
    // `verify` call when `suggestionId === undefined` (the preview
    // path — id-less fast frames).
    const textHash = text

    const items: RenderableItem[] = []
    const seenItems = new Set<string>()
    let dropped = 0
    // Defensive: a malformed response (missing/non-array suggestions) must not
    // throw inside the orchestrator and kill the check; treat it as "no edits".
    const suggestions = Array.isArray(res?.suggestions) ? res.suggestions : []
    for (const s of suggestions) {
        const cu = verifyByteSpanWithCache(text, s.span, s.id, textHash, verify)
        if (!cu) {
            // oxlint-disable-next-line no-console
            console.warn('grammarforge: dropped suggestion with unverifiable byte span', s.span, s)
            dropped += 1
            continue
        }
        // C1 client belt (newline→spurious-correction). The bridge's C2 fix
        // is the root cause; this is an instant client guard + regression
        // test, redundant once C2 ships but cheap and defensive. Mirrors the
        // OpenCode part-filter pattern (clients/opencode/src/part-filter.ts)
        // — the spec calls this out by name.
        //
        // Contract: drop suggestions whose span CONTAINS a newline. A
        // suggestion that merely ABUTS a newline (its end is right before a
        // \n, or its start right after) is a legit in-line correction on a
        // word that ends / starts a line — keep it. The earlier `+1`
        // lookahead was too aggressive: it caught the "has→have" case in
        // "I has\na apple" and dropped a correct correction.
        if (text.slice(cu.start, cu.end).includes('\n')) {
            // oxlint-disable-next-line no-console
            console.warn('grammarforge: dropped suggestion crossing newline', cu, s)
            dropped += 1
            continue
        }
        const advisory = isAdvisory(s)
        const replacements = advisory
            ? (s.replacements ?? (s.replacement ? [s.replacement] : [])).filter((candidate) => candidate !== '')
            : s.replacements && s.replacements.length > 0 ? s.replacements : [s.replacement]
        const itemKey: RenderableItemKey = {
            cuStart: cu.start,
            cuEnd: cu.end,
            replacement: replacements[0] ?? '',
            advisory,
        }
        const serializedItemKey = JSON.stringify(itemKey)
        if (seenItems.has(serializedItemKey)) continue
        seenItems.add(serializedItemKey)
        const original = text.slice(cu.start, cu.end)
        // The bridge gives the whole misspelling. Expansion can include punctuation in the dictionary word.
        const diff = advisory
            ? { wordStart: cu.start, wordEnd: cu.end, original, corrected: original, isDeletion: false }
            : wordLevelDiff(text, cu.start, cu.end, replacements[0] ?? '')
        items.push({
            id: s.id,
            cuStart: cu.start,
            cuEnd: cu.end,
            hlStart: diff.wordStart,
            hlEnd: diff.wordEnd,
            category: derive(s),
            message: s.message ?? '',
            replacements,
            applyable: s.applyable,
            original,
            contextBefore: text.slice(
                Math.max(0, cu.start - INSERTION_CONTEXT_WINDOW_CODE_UNITS),
                cu.start,
            ),
            contextAfter: text.slice(
                cu.end,
                Math.min(text.length, cu.end + INSERTION_CONTEXT_WINDOW_CODE_UNITS),
            ),
            diffOriginal: diff.original,
            diffCorrected: diff.corrected,
            diffIsDeletion: diff.isDeletion,
            byteSpan: { start: s.span.start, end: s.span.end },
            model: s.model,
            ruleId: s.ruleId,
            confidence: s.confidence,
            status: 'open',
            preview: opts.preview || undefined,
        })
    }
    return { items, dropped }
}

export function isAdvisory(item: Pick<RenderableItem, 'applyable'>): boolean {
    return item.applyable === false
}

export function findFinalAdvisory(items: readonly RenderableItem[], preview: RenderableItem): RenderableItem | undefined {
    return items.find((item) => isAdvisory(item)
        && item.cuStart === preview.cuStart && item.cuEnd === preview.cuEnd
        && item.original === preview.original && item.ruleId === preview.ruleId)
}

export function correctionReplacement(item: RenderableItem, selectedIndex?: number): string | undefined {
    if (isAdvisory(item) && selectedIndex === undefined) return undefined
    return item.replacements[selectedIndex ?? 0]
}

/**
 * Run the check pipeline for a single text snapshot. Pure(ish) — no DOM, no
 * network unless the injected `correct` makes one. The caller (the content
 * orchestrator) decides when to call this; we just transform and return.
 *
 * Drops any suggestion whose byte span cannot be verified against the original
 * text (mid-codepoint, out of range, round-trip mismatch). A console.warn is
 * emitted for each drop — silently swallowing a broken span would hide a real
 * bridge bug.
 */
export async function runCheck(text: string, deps: RunCheckDeps): Promise<RunCheckResult> {
    const res = await deps.correct(text)
    return buildRenderableItems(text, res, deps)
}

/** Aggregate renderable items by category (used by the status pill summary). */
export function tallyByCategory(
    items: readonly RenderableItem[],
): Partial<Record<Category, number>> {
    const out: Partial<Record<Category, number>> = {}
    for (const it of items) {
        out[it.category] = (out[it.category] ?? 0) + 1
    }
    return out
}

/**
 * Decide whether a renderable item's span is still applicable to the LIVE
 * field text. Suggestions are computed against a text snapshot from a
 * debounced run; the user may have typed (or accepted/deleted) since. If the
 * slice at [cuStart, cuEnd] no longer matches the original substring the
 * suggestion was generated against, applying the fix would corrupt the text
 * (e.g. replacing a word that has since moved).
 *
 * Returns true when safe to apply, false when stale (the caller should hide
 * the overlay for that item and re-run the check).
 */
export function isSpanStillValid(
    text: string,
    item: Pick<RenderableItem, 'cuStart' | 'cuEnd' | 'original' | 'contextBefore' | 'contextAfter'>,
): boolean {
    if (item.cuStart < 0 || item.cuEnd < item.cuStart) return false
    if (item.cuStart > text.length || item.cuEnd > text.length) return false
    if (item.cuStart === item.cuEnd && item.contextBefore !== undefined && item.contextAfter !== undefined) {
        const contextBefore = text.slice(Math.max(0, item.cuStart - item.contextBefore.length), item.cuStart)
        if (contextBefore !== item.contextBefore) return false
        // cuStart is absolute; a prefix edit changes contextBefore at that offset,
        // so truncated leading context needs no separate boundary anchor.
        // Apply-all runs descending, so post-offset text legitimately changes before
        // lower items are checked; comparing contextAfter would skip those items.
        if (item.contextAfter.length === 0 && item.cuEnd !== text.length) return false
    }
    return text.slice(item.cuStart, item.cuEnd) === item.original
}

/** Re-export of the category metadata for renderers that want a single import. */
export type { CATEGORY_META }
