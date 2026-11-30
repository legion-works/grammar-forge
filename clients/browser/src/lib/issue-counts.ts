export function formatIssueCounts(issueCount: number, fixCount?: number, issueLabel = 'issue'): string {
    const issues = `${issueCount} ${issueLabel}${issueCount === 1 ? '' : 's'}`
    if (fixCount === undefined) return issues
    return `${issues} · ${fixCount} available ${fixCount === 1 ? 'fix' : 'fixes'}`
}
