/** The Alt key is "Option" on an Apple keyboard. "Ctrl" stays: the Control and
 *  the Command key both match it. */
export function hotkeyLabel(label: string, platform = navigator.platform): string {
    return platform.startsWith('Mac') ? label.replace(/\bAlt\b/g, 'Option') : label
}
