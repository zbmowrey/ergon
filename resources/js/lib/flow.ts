// The Flow page's words and addresses (07#3.5, W6-08): spans, "too few", trends and the link to the
// tasks a number counted.

/** One number's median and 85th percentile in seconds, over n values from the tasks keys. */
export interface Stat {
    n: number;
    too_few: boolean;
    median_seconds: number;
    p85_seconds: number;
    keys: string[];
}

export interface Measure {
    id: string;
    label: string;
    stat: Stat;
    previous: Stat;
}

export interface Count {
    id: string;
    n: number;
    keys: string[];
}

export interface FlowDay {
    date: string;
    done: Count;
    wip: Count;
}

export interface FlowPage {
    period: { first: string; last: string; days: number };
    done: Count;
    previous_done: number;
    days: FlowDay[];
    measures: Measure[];
    wip_now: Count[];
    active_wip: number;
    in_status: Measure[];
    flags: Count[];
    problem: string;
}

/** A span in the coarsest whole unit: "45 s", "12 min", "3 h", "2 d". */
export function spanWords(seconds: number): string {
    if (seconds < 60) return `${Math.round(seconds)} s`;
    const minutes = Math.round(seconds / 60);
    if (minutes < 60) return `${minutes} min`;
    const hours = Math.round(minutes / 60);
    return hours < 48 ? `${hours} h` : `${Math.round(hours / 24)} d`;
}

/** A value, or "too few (n = 3)" under flow.min_samples (O-20 criterion 4). */
export function valueWords(s: Stat, seconds: number): string {
    return s.too_few ? `too few (n = ${s.n})` : spanWords(seconds);
}

/** The List of exactly the tasks a number counted (O-20 criterion 3). */
export function tasksHref(keys: string[]): string {
    return `/tasks?keys=${encodeURIComponent(keys.join(','))}`;
}

/** A trend against the previous period, in words and a shape (never colour alone); "" when there is nothing to compare. */
export function trendWords(now: number, before: number, more: string, less: string): string {
    if (before === 0 && now === 0) return '■ no change';
    if (before === 0) return `▲ new (none before)`;
    const pct = Math.round(((now - before) / before) * 100);
    if (pct === 0) return '■ no change';
    return pct > 0 ? `▲ ${pct}% ${more}` : `▼ ${-pct}% ${less}`;
}

/** A duration number's trend by its median; too few on either side says so. */
export function statTrend(m: Measure): string {
    if (m.stat.too_few || m.previous.too_few) return 'no trend (too few)';
    return trendWords(m.stat.median_seconds, m.previous.median_seconds, 'longer', 'shorter');
}

/** The previous period's address: the same filters, the same length. */
export function periodSearch(search: string, change: Record<string, string | null>): string {
    const params = new URLSearchParams(search);
    for (const [k, v] of Object.entries(change)) {
        if (v === null) params.delete(k);
        else params.set(k, v);
    }
    const s = params.toString();
    return s ? `?${s}` : '';
}
