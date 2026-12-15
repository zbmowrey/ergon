// Leaving the task page (O-03 criterion 5): Escape or Close goes back to the view as it was left.

/** Whether Escape closes the page: not while typing in a field, where Escape belongs to the field. */
export function closesOnEscape(key: string, target: string): boolean {
    return key === 'Escape' && !['INPUT', 'TEXTAREA', 'SELECT'].includes(target.toUpperCase());
}

/** Where closing goes: back in history when the page was opened from a view of this site (the
 * browser and Inertia restore that view's scroll and filters), else the List. */
export function closeTarget(referrer: string, origin: string, depth: number): 'back' | '/tasks' {
    return depth > 1 && referrer.startsWith(origin + '/') ? 'back' : '/tasks';
}

/** What the page shows after a read (O-03 criterion 4): a task that was shown and is now gone
 * (deleted, or not visible) keeps its last view, marked not current, instead of "No task". */
export function keepLast<P extends { requested: string; task: unknown; missing: unknown }>(
    shown: P | null,
    next: P,
): { props: P; gone: boolean } {
    if (next.missing && shown?.task && shown.requested === next.requested) return { props: shown, gone: true };
    return { props: next, gone: false };
}
