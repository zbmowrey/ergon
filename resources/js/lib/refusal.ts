import { router, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

const words = (flash: Record<string, unknown>): string => (typeof flash.problem === 'string' ? flash.problem : '');

/** Calls set with each refusal the server flashes, and with '' when the person sends another change.
 * A live reload is a read with no refusal of its own, so it leaves the words alone (LV-8). */
export function followRefusal(set: (problem: string) => void): () => void {
    const offFlash = router.on('flash', ({ detail }) => set(words(detail.flash)));
    const offStart = router.on('start', ({ detail }) => {
        if (detail.visit.method !== 'get') set('');
    });
    return () => {
        offFlash();
        offStart();
    };
}

/** The refusal a page shows as its message, or ''. It stays until the person acts or leaves the page:
 * the page's own flash is gone at the next live reload. */
export function useRefusal(): string {
    const { flash } = usePage();
    const [problem, setProblem] = useState(() => words(flash));
    useEffect(() => followRefusal(setProblem), []);
    return problem;
}
