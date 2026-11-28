interface SecretRange {
    start: number;
    end: number;
    shape: string;
}

// At equal offsets, use the shape with a `label` first.
const secretShapes: ReadonlyArray<{ shape: string; pattern: RegExp; accept?: (value: string) => boolean }> = [
    { shape: "bearer", pattern: /\bAuthorization[ \t]*:[ \t]*Bearer[ \t]+(?<value>[A-Za-z0-9._~+/-]+=*)/dgi },
    {
        shape: "bearer",
        pattern: /(?:(["'])Authorization\1|\bAuthorization)\s*:\s*(?:"\s*Bearer\s+(?<double>(?:\\[\s\S]|[^"\\])*(?:\\(?=$))?)|'\s*Bearer\s+(?<single>[^']*))/dgi,
    },
    {
        shape: "bearer",
        pattern: /\bBearer[ \t]+(?<value>[A-Za-z0-9._~+/-]{16,}=*)/dg,
        accept: (value) => /\d/.test(value) || /[A-Z]/.test(value) && /[a-z]/.test(value),
    },
    { shape: "basic", pattern: /\bAuthorization[ \t]*:[ \t]*Basic[ \t]+(?<value>[A-Za-z0-9+/]+={0,2})/dgi },
    {
        shape: "assignment",
        pattern: /(?<![A-Za-z0-9_])(?=[A-Z_])[A-Z0-9_]*(?:KEY|TOKEN|SECRET|PASSWORD|PASSWD)=(?<value>"(?:\\[\s\S]|[^"\\])*(?:"|\\?$)|'[^']*(?:'|$)|\S+)/dg,
    },
    {
        shape: "password",
        pattern: /(?<![\w-])(?:--password(?:=|[ \t]+)|password[ \t]*[:=][ \t]*)(?<value>"(?:\\[\s\S]|[^"\\])*(?:"|\\?$)|'[^']*(?:'|$))/dgi,
    },
    {
        shape: "password",
        pattern: /(?<![\w-])(?:--password(?:=|[ \t]+)|password=)(?<value>\S+)/dgi,
    },
    { shape: "url-password", pattern: /\b[a-z][a-z\d+.-]*:\/\/[^:/?#@\s]*:(?<value>[^/?#@\s]+)@/dgi },
    { shape: "stripe", pattern: /\b(?:(?:sk|rk)_(?:live|test)_|whsec_)[A-Za-z0-9]{16,}/dg },
    { shape: "provider", pattern: /\bsk-[A-Za-z0-9_-]{8,}/dg },
    { shape: "github", pattern: /\b(?:gh[opsu]_|github_pat_)[A-Za-z0-9_]{12,}/dg },
    { shape: "gitlab", pattern: /\bglpat-[A-Za-z0-9_-]{20,}/dg },
    { shape: "slack", pattern: /\bxox[abprs]-[A-Za-z0-9][A-Za-z0-9-]*/dg },
    { shape: "aws", pattern: /\b(?:AKIA|ASIA)[0-9A-Z]{16}\b/dg },
    { shape: "jwt", pattern: /\beyJ[A-Za-z0-9_-]*\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+/dg },
];

const uuidPattern = /^[a-f\d]{8}(?:-[a-f\d]{4}){3}-[a-f\d]{12}$/i;
const gitShaPattern = /^[a-f\d]{40}$/i;

const pemOpen = /^[ \t]*-----BEGIN ((?:[A-Z0-9]+ )*PRIVATE KEY)-----[ \t]*(?=\r?$)/gm;
const pemClosed = /^[ \t]*-----BEGIN ((?:[A-Z0-9]+ )*PRIVATE KEY)-----[ \t]*\r?\n[\s\S]*?^[ \t]*-----END \1-----[ \t]*(?=\r?$)/gm;

export function scanPrivateKeyBlocks(text: string): { ranges: SecretRange[]; unclosed: boolean } {
    const ranges = [...text.matchAll(pemClosed)].map(({ index, 0: block }) => ({ start: index, end: index + block.length, shape: "pem" }));
    const starts = new Set(ranges.map(({ start }) => start));
    const unclosed = [...text.matchAll(pemOpen)].some(({ index }) => !starts.has(index));
    return { ranges, unclosed };
}

function collectEntropyRanges(text: string, offset: number, matches: SecretRange[]): void {
    for (const match of text.matchAll(/[A-Za-z0-9+/_=-]{32,}/g)) {
        const value = match[0];
        if (!/[A-Za-z]/.test(value) || !/\d/.test(value)) continue;
        if (uuidPattern.test(value) || gitShaPattern.test(value)) continue;

        const counts = new Map<string, number>();
        for (const char of value) counts.set(char, (counts.get(char) ?? 0) + 1);
        let entropy = 0;
        for (const count of counts.values()) {
            const frequency = count / value.length;
            entropy -= frequency * Math.log2(frequency);
        }
        if (entropy >= 4) {
            const start = offset + match.index;
            matches.push({ start, end: start + value.length, shape: "entropy" });
        }
    }
}

/** Replace secret-shaped text with spaces. Range limits are UTF-16 code units, [start, end). */
export function maskSecretShapes(text: string, privateKeys = scanPrivateKeyBlocks(text)): { text: string; ranges: ReadonlyArray<SecretRange> } {
    if (privateKeys.unclosed) return { text: " ".repeat(text.length), ranges: [{ start: 0, end: text.length, shape: "pem" }] };
    const matches = [...privateKeys.ranges];
    const labels: Array<{ start: number; end: number }> = [];
    for (const { shape, pattern, accept } of secretShapes) {
        for (const match of text.matchAll(pattern)) {
            if (accept && !accept(match.groups?.value ?? match[0])) continue;
            const groups = match.indices?.groups;
            const value = groups?.value ?? groups?.double ?? groups?.single;
            const [start, end] = value ?? [match.index, match.index + match[0].length];
            if (start === end) continue;
            matches.push({ start, end, shape });
            if (value) labels.push({ start: match.index, end: start });
        }
    }

    // Do not examine `label` text for entropy. Its alphabet includes the equals sign.
    let offset = 0;
    for (const label of labels.sort((a, b) => a.start - b.start)) {
        if (label.start > offset) collectEntropyRanges(text.slice(offset, label.start), offset, matches);
        offset = Math.max(offset, label.end);
    }
    collectEntropyRanges(text.slice(offset), offset, matches);
    if (matches.length === 0) return { text, ranges: [] };

    const ranges: SecretRange[] = [];
    for (const match of matches.sort((a, b) => a.start - b.start)) {
        const last = ranges.at(-1);
        if (last && match.start < last.end) last.end = Math.max(last.end, match.end);
        else ranges.push(match);
    }

    // Use `split` for UTF-16 offsets. An emoji can use two code units.
    const chars = text.split("");
    for (const { start, end } of ranges) chars.fill(" ", start, end);
    return { text: chars.join(""), ranges };
}
