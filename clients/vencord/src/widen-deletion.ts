import { codeUnitSpanToRange, getText, type CodeUnitSpan } from '@/input/text'

/**
 * Put one adjacent character into a deletion: "the " + "c" becomes "c".
 * Slate ignores a replacement event without text. applySlateFix then edits
 * through the DOM selection, and that moves the caret of the user.
 *
 * The character must be in the same text node: a mention is a different node,
 * and an edit that touches it removes the mention.
 */
export function widenDeletion(
    el: HTMLElement,
    span: CodeUnitSpan,
    replacement: string,
): { span: CodeUnitSpan; replacement: string } {
    if (replacement !== '' || span.start === span.end) return { span, replacement }
    const text = getText(el)
    const before = Array.from(text.slice(Math.max(0, span.start - 2), span.start)).at(-1) ?? ''
    const after = Array.from(text.slice(span.end, span.end + 2))[0] ?? ''
    for (const wider of [
        { span: { start: span.start - before.length, end: span.end }, replacement: before },
        { span: { start: span.start, end: span.end + after.length }, replacement: after },
    ]) {
        if (wider.replacement === '' || wider.replacement === '\n') continue
        const range = codeUnitSpanToRange(el, wider.span)
        if (range && range.startContainer === range.endContainer) return wider
    }
    return { span, replacement }
}
