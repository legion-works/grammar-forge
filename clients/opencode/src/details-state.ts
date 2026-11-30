// The pin state of the `suggestion card` and the selected advisory candidate.
// This module has no framework dependencies and no I/O. Its only side effect
// is to tell the subscribers about a change. The orchestrator owns the
// lifecycle. This module is the model.
//
// Rules for subscriber calls:
//   - Each change of state calls the subscribers one time. A pin, unpin or
//     cycle that does not change the pin does not call them.
//   - A change of the pin always clears the selected candidate.
//   - cycleCandidate calls the subscribers only when the selected candidate
//     changes.
//   - itemsChanged clears the pin if it is out of range or if its signature
//     changed. If the pin stays, itemsChanged clears the selected candidate.
//     It calls the subscribers only if a candidate was selected or the caller
//     asks for a refresh.
//   - wrapIndex uses ((index % count) + count) % count, so that -1 gives
//     the last index.

export type DetailsState = {
    pinnedIndex: () => number | null;
    pin: (index: number) => void;
    unpin: () => void;
    cycle: (direction: 1 | -1, itemCount: number) => void;
    selectedCandidateIndex: () => number | undefined;
    /** Gives `true` if the pin has candidates, with or without a selection change. */
    cycleCandidate: (direction: 1 | -1, candidateCount: number) => boolean;
    /** Clears the selection made for the previous result. Clears the pin if the item is missing
     * or its signature changes. Use `refreshPinnedView` to update the view without a selection change. */
    itemsChanged: (itemCount: number, signatures?: ReadonlyArray<string>, refreshPinnedView?: boolean) => void;
    subscribe: (callback: () => void) => () => void;
};

export function createDetailsState(): DetailsState {
    let currentPin: number | null = null;
    let currentSignature: string | null = null;
    let selectedCandidateIndex: number | undefined;
    const subscribers = new Set<() => void>();

    const notify = (): void => {
        for (const callback of subscribers) {
            callback();
        }
    };
    const setPin = (index: number | null): void => {
        if (currentPin === index) return;
        currentPin = index;
        currentSignature = null;
        selectedCandidateIndex = undefined;
        notify();
    };

    return {
        pinnedIndex: () => currentPin,
        pin: setPin,
        unpin: () => setPin(null),
        cycle: (direction, itemCount) => {
            if (itemCount <= 0) return;
            if (currentPin === null) return;
            setPin(wrapIndex(currentPin + direction, itemCount));
        },
        selectedCandidateIndex: () => selectedCandidateIndex,
        cycleCandidate: (direction, candidateCount) => {
            if (currentPin === null || candidateCount <= 0) return false;
            const previous = selectedCandidateIndex ?? (direction === 1 ? -1 : 0);
            const index = wrapIndex(previous + direction, candidateCount);
            if (selectedCandidateIndex !== index) {
                selectedCandidateIndex = index;
                notify();
            }
            return true;
        },
        itemsChanged: (itemCount, signatures, refreshPinnedView) => {
            if (currentPin === null) return;
            if (currentPin >= itemCount) {
                setPin(null);
                return;
            }
            // Pin is in range. If a signature was provided for the
            // pinned index AND it differs from the previous signature,
            // the pin is stale (re-check produced different content
            // for the same index) — clear.
            if (signatures && currentPin < signatures.length) {
                const nextSignature = signatures[currentPin] ?? null;
                if (
                    currentSignature !== null &&
                    nextSignature !== null &&
                    currentSignature !== nextSignature
                ) {
                    setPin(null);
                    return;
                }
                currentSignature = nextSignature;
            }
            const selectionChanged = selectedCandidateIndex !== undefined;
            selectedCandidateIndex = undefined;
            if (selectionChanged || refreshPinnedView) notify();
        },
        subscribe: (callback) => {
            subscribers.add(callback);
            return () => {
                subscribers.delete(callback);
            };
        },
    };
}

function wrapIndex(index: number, count: number): number {
    return ((index % count) + count) % count;
}
