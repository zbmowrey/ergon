/** A flag a task read carries (02#15, W6-01): its code, level, since when and its sentence in words. */
export interface Flag {
    code: string;
    level: string;
    since: string;
    message: string;
}

/** The word and the shape a level is marked with; the shape and the word stand beside the colour (O-08 criterion 6). */
export function levelMark(level: string): { glyph: string; word: string } {
    return level === 'stuck' ? { glyph: '▲', word: 'Stuck' } : { glyph: '◆', word: 'Slow' };
}

/** The flags that mark a task: stuck and slow ones, stuck first. */
export function marked(flags: Flag[] | null | undefined): Flag[] {
    const all = (flags ?? []).filter((f) => f.level === 'stuck' || f.level === 'slow');
    return [...all.filter((f) => f.level === 'stuck'), ...all.filter((f) => f.level === 'slow')];
}

/** The stuck count's words for the frame; 200 is the most one read counts, so it reads "200+". */
export function stuckWords(n: number): string {
    return n >= 200 ? '200+' : String(n);
}
