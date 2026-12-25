// Tooltip string for a given orchestrator summary. Pure — exported for the
// unit test. Lives in its own file (no React / Vencord imports) so the test
// bundle never has to resolve Vencord's ambient modules under vitest.
import { formatIssueCounts } from '@/lib/issue-counts'

export function tooltipFor(summary: {
    count: number
    fixCount?: number
    paused: boolean
    notice?: string
}): string {
    return `GrammarForge: ${summary.paused ? 'paused' : summary.notice || formatIssueCounts(summary.count, summary.fixCount)}`
}
