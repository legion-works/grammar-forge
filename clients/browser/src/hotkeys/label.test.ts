import { expect, it } from 'vitest'
import { hotkeyLabel } from '@/hotkeys/label'

it('shows the key names of the keyboard', () => {
    expect(hotkeyLabel('Alt + .  (default)', 'MacIntel')).toBe('Option + .  (default)')
    expect(hotkeyLabel('Ctrl + /', 'MacIntel')).toBe('Ctrl + /')
    expect(hotkeyLabel('Alt + .  (default)', 'Linux x86_64')).toBe('Alt + .  (default)')
})
