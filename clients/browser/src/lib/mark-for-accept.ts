import { correctionReplacement, type RenderableItem } from '@/lib/pipeline'

/**
 * The mark that the accept key applies: the mark at the caret, else the
 * nearest mark that ends before the caret, else the first mark after it.
 * The visible word range (hlStart/hlEnd) decides, because an insertion has no
 * width of its own. Advisories have no default correction and never match.
 *
 * `caret` is a UTF-16 offset in the flat text. null = no known caret; the
 * result is then the first mark.
 */
export function markForAccept(
    items: readonly RenderableItem[],
    caret: number | null,
): RenderableItem | undefined {
    const at = caret ?? 0
    // A mark that starts at the caret is "at the caret" only when no other
    // mark ends there: the user made the text to the left.
    const rank = (item: RenderableItem): [group: number, distance: number] => {
        if (item.hlStart < at && at <= item.hlEnd) return [0, 0]
        if (item.hlStart === at) return [1, 0]
        if (item.hlEnd < at) return [2, at - item.hlEnd]
        return [3, item.hlStart - at]
    }
    const compare = (a: RenderableItem, b: RenderableItem): number => {
        const [groupA, distanceA] = rank(a)
        const [groupB, distanceB] = rank(b)
        return groupA - groupB || distanceA - distanceB || b.cuStart - a.cuStart
    }
    return items.filter((item) => correctionReplacement(item) !== undefined).sort(compare)[0]
}
