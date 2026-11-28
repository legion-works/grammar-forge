interface ClearRectPlacementOptions {
    fallbackHeight: number
    gapAbove: number
    gapBelow: number
    gutter: number
    aboveInset: 'top' | 'bottom'
}

export function positionClearRectSurface(
    surface: HTMLElement,
    anchor: DOMRect,
    clear: DOMRect,
    viewportHeight: number,
    options: ClearRectPlacementOptions,
): { top: number; height: number } {
    const { fallbackHeight, gapAbove, gapBelow, gutter, aboveInset } = options
    if (surface.style.maxHeight) {
        surface.style.removeProperty('max-height')
        surface.style.removeProperty('overflow-y')
    }
    // The entrance animation can scale the bounding box but not the layout height.
    const measuredHeight = surface.offsetHeight || fallbackHeight
    const belowTop = Math.max(0, Math.max(anchor.bottom, clear.bottom) + gapBelow)
    const aboveBottom = Math.min(viewportHeight, Math.min(anchor.top, clear.top) - gapAbove)
    const roomBelow = Math.max(0, viewportHeight - belowTop)
    const roomAbove = Math.max(0, aboveBottom)
    const fitsBelow = measuredHeight <= roomBelow
    const fitsAbove = measuredHeight <= roomAbove
    const above = !fitsBelow && (fitsAbove || roomAbove > roomBelow)

    let height = measuredHeight
    let top = above ? aboveBottom - height : belowTop
    if (!fitsBelow && !fitsAbove) {
        // The gutter keeps a surface in the viewport when neither side fits.
        const inset = Math.min(gutter, viewportHeight / 2)
        height = Math.min(height, viewportHeight - 2 * inset)
        if (height < measuredHeight) {
            surface.style.maxHeight = `${height}px`
            surface.style.overflowY = 'auto'
        }
        top = Math.max(inset, Math.min(top, viewportHeight - inset - height))
    }

    if (above && aboveInset === 'bottom') {
        surface.style.top = 'auto'
        surface.style.bottom = `${viewportHeight - top - height}px`
    } else {
        surface.style.top = `${top}px`
        surface.style.bottom = 'auto'
    }
    return { top, height }
}
