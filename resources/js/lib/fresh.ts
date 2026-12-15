import { useEffect, useRef, useState } from 'react';

/** How long a changed row stays marked, matching the stylesheet's flash. */
const FLASH_MS = 3000;

/** The ids whose signature differs from the one seen before. An id not seen before is not a
 * change (a first page, a filter, Load more), so only what moved under the reader is marked. */
export function changedIds(seen: ReadonlyMap<string, string>, now: ReadonlyMap<string, string>): string[] {
    const out: string[] = [];
    for (const [id, sig] of now) {
        const old = seen.get(id);
        if (old !== undefined && old !== sig) out.push(id);
    }
    return out;
}

/** The ids that changed in the last live refresh, for a short highlight (07 LV: a change is seen, not hunted for). */
export function useFresh(signatures: ReadonlyMap<string, string>): ReadonlySet<string> {
    const seen = useRef<ReadonlyMap<string, string>>(new Map());
    const [fresh, setFresh] = useState<ReadonlySet<string>>(new Set());
    useEffect(() => {
        const changed = changedIds(seen.current, signatures);
        seen.current = signatures;
        if (changed.length === 0) return;
        setFresh(new Set(changed));
        const timer = window.setTimeout(() => setFresh(new Set()), FLASH_MS);
        return () => window.clearTimeout(timer);
    }, [signatures]);
    return fresh;
}
