export function hasFewerFixes(issueCount: number, fixCount: number | undefined): fixCount is number {
    return fixCount !== undefined && fixCount < issueCount
}

export function formatIssueCounts(
    issueCount: number,
    fixCount?: number,
    { issueLabel = 'issue', short = false }: { issueLabel?: string; short?: boolean } = {},
): string {
    const issues = `${issueCount} ${issueLabel}${issueCount === 1 ? '' : 's'}`
    if (!hasFewerFixes(issueCount, fixCount)) return issues
    return `${issues} · ${fixCount} ${short ? '' : 'available '}${fixCount === 1 ? 'fix' : 'fixes'}`
}
