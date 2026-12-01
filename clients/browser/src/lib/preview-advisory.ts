import { findFinalAdvisory, isAdvisory, type RenderableItem } from './pipeline'

export interface PreviewAdvisory {
    item: RenderableItem
    anchorRect: DOMRect
    seq: number
}

export function isPreviewAdvisory(
    item: Pick<RenderableItem, 'applyable'>,
    preview: boolean | undefined,
): boolean {
    return isAdvisory(item) && Boolean(preview)
}

export function capturePreviewAdvisory(
    item: RenderableItem,
    anchorRect: DOMRect,
    seq: number | undefined,
    preview: boolean | undefined,
): PreviewAdvisory | undefined {
    return seq !== undefined && isPreviewAdvisory(item, preview)
        ? { item, anchorRect, seq }
        : undefined
}

export function getOpenPreviewAdvisory(
    card: { handle: { isOpen: () => boolean }; previewAdvisory?: PreviewAdvisory } | undefined,
    preview = false,
): PreviewAdvisory | undefined {
    return !preview && card?.handle.isOpen() ? card.previewAdvisory : undefined
}

export function reconcilePreviewAdvisory(
    pending: PreviewAdvisory | undefined,
    seq: number,
    items: readonly RenderableItem[],
    close: () => void,
    reopen: (item: RenderableItem, anchorRect: DOMRect) => void,
): void {
    if (!pending) return
    close()
    const item = pending.seq === seq ? findFinalAdvisory(items, pending.item) : undefined
    if (item) reopen(item, pending.anchorRect)
}
