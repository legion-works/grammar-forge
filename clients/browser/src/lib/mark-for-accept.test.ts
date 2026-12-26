import { describe, expect, it } from 'vitest'
import { markForAccept } from '@/lib/mark-for-accept'
import type { RenderableItem } from '@/lib/pipeline'

const mark = (start: number, end: number, over: Partial<RenderableItem> = {}): RenderableItem => ({
    cuStart: start,
    cuEnd: end,
    hlStart: start,
    hlEnd: end,
    category: 'spelling',
    message: '',
    replacements: ['x'],
    original: '',
    diffOriginal: '',
    diffCorrected: '',
    diffIsDeletion: false,
    byteSpan: { start, end },
    model: 'harper',
    status: 'open',
    ...over,
})

const first = mark(0, 3)
const middle = mark(10, 14)
const last = mark(20, 24)
const all = [first, middle, last]
const advisory = mark(10, 14, { applyable: false })
const preview = mark(10, 14, { preview: true })
const deletion = mark(10, 14, { replacements: [''] })
const noReplacement = mark(10, 14, { replacements: [] })
const touching = mark(14, 15)
// An insertion in the word at 10-14 has no width of its own.
const insertion = mark(12, 12, { hlStart: 10, hlEnd: 14 })

describe('markForAccept', () => {
    it.each<[string, RenderableItem[], number | null, RenderableItem | undefined]>([
        ['inside a mark', all, 12, middle],
        ['at the end of a mark', all, 14, middle],
        ['at the start of a mark', all, 20, last],
        ['after a mark and a space', all, 15, middle],
        ['near the next mark, but after a different one', all, 19, middle],
        ['at the end of the text', all, 30, last],
        ['before all marks', [last, middle], 5, middle],
        ['order of the list has no effect', [last, first, middle], 30, last],
        ['between two marks that touch', [touching, middle], 14, middle],
        ['in the word of an insertion', [first, insertion], 13, insertion],
        ['same end: the mark that starts later', [mark(10, 14), mark(14, 14)], 30, mark(14, 14)],
        ['advisory at the caret', [first, advisory, last], 12, first],
        ['advisory only', [advisory], 12, undefined],
        ['mark without a replacement', [first, noReplacement], 12, first],
        ['preview', [first, preview], 12, preview],
        ['deletion', [first, deletion], 12, deletion],
        ['no known caret', [last, first], null, first],
        ['no marks', [], 3, undefined],
    ])('%s', (_name, items, caret, expected) => {
        expect(markForAccept(items, caret)).toEqual(expected)
    })
})
