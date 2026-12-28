export type CommentDraft = { body: string; version: number | null };

export function afterSave(
    current: CommentDraft | null,
    submitted: CommentDraft,
    previousBody: string,
): CommentDraft | null {
    if (!current || current.body === submitted.body) return null;
    // A no-op edit writes no revision. A later live refresh cannot authorize overwriting its text.
    if (submitted.version === null || submitted.body === previousBody) return current;
    return { ...current, version: submitted.version + 1 };
}
