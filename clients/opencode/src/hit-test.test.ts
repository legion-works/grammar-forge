import { describe, expect, test } from "vitest";
import { hitTestEndInclusive, nearestSpanIndex } from "./hit-test";

describe("hitTestEndInclusive", () => {
    test("EXACT BUG REGRESSION: offset == span.end pins that span (was end-exclusive)", () => {
        // Pre-fix: this returned null. Post-fix: returns 0.
        const spans = [{ start: 2, end: 5 }];
        expect(hitTestEndInclusive(5, spans)).toBe(0);
    });

    test("offset strictly inside a span pins it", () => {
        const spans = [{ start: 2, end: 5 }];
        expect(hitTestEndInclusive(3, spans)).toBe(0);
        expect(hitTestEndInclusive(2, spans)).toBe(0); // start inclusive
    });

    test("offset > all span ends → null (no match)", () => {
        const spans = [
            { start: 2, end: 5 },
            { start: 8, end: 12 },
        ];
        expect(hitTestEndInclusive(13, spans)).toBeNull();
        expect(hitTestEndInclusive(100, spans)).toBeNull();
    });

    test("offset < first span start → null (no match)", () => {
        const spans = [{ start: 2, end: 5 }];
        expect(hitTestEndInclusive(0, spans)).toBeNull();
        expect(hitTestEndInclusive(1, spans)).toBeNull();
    });

    test("empty spans → null", () => {
        expect(hitTestEndInclusive(5, [])).toBeNull();
    });

    test("two adjacent spans sharing a boundary → LEFT span wins", () => {
        // offset == end of span A == start of span B. Ascending
        // start sort + first-match-wins → span A (left) wins.
        const spans = [
            { start: 0, end: 5 },
            { start: 5, end: 10 },
        ];
        expect(hitTestEndInclusive(5, spans)).toBe(0);
    });

    test("three spans: mid-span click + end click + adjacent-boundary click", () => {
        const spans = [
            { start: 0, end: 4 }, // 0-4 inclusive
            { start: 6, end: 9 }, // 6-9 inclusive
            { start: 11, end: 15 }, // 11-15 inclusive
        ];
        expect(hitTestEndInclusive(2, spans)).toBe(0); // inside [0,4]
        expect(hitTestEndInclusive(4, spans)).toBe(0); // end of [0,4]
        expect(hitTestEndInclusive(6, spans)).toBe(1); // start of [6,9] (only second match, first loop is over)
        expect(hitTestEndInclusive(9, spans)).toBe(1); // end of [6,9]
        expect(hitTestEndInclusive(11, spans)).toBe(2); // start of [11,15]
        expect(hitTestEndInclusive(5, spans)).toBeNull(); // gap between [0,4] and [6,9]
        expect(hitTestEndInclusive(10, spans)).toBeNull(); // gap between [6,9] and [11,15]
    });
});

describe("nearestSpanIndex", () => {
    const a = { start: 2, end: 5 };
    const b = { start: 8, end: 12 };
    const c = { start: 15, end: 18 };
    test.each([
        ["no span", 5, [], null],
        ["no span that can be applied", 5, [undefined, undefined], null],
        ["nearest before", 20, [a, b, c], 2],
        ["nearest before, spans in a different order", 14, [c, b, a], 1],
        ["end at the offset", 12, [a, b, c], 1],
        ["before wins, also if after is nearer", 14, [a, c], 0],
        ["first after if there is none before", 0, [c, a, b], 1],
        ["a span around the offset is not before it", 10, [a, b, c], 0],
        ["a span around the offset if there is none before", 10, [c, b], 1],
        ["skips a span that cannot be applied", 20, [a, b, undefined], 1],
        ["left one of two equal spans", 20, [a, { ...a }], 0],
    ] as const)("%s", (_, offset, spans, expected) => {
        expect(nearestSpanIndex(offset, spans)).toBe(expected);
    });
});
