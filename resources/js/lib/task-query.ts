// The List's address (07 V-5, SV-3): its filters, sort and search live in the query string, by
// the names task.list takes, so a reload or a link restores the same screen.

/** The filters the List's bar sets; each maps to one name of the query. */
export const FILTERS = [
    'status',
    'status_group',
    'include_closed',
    'priority',
    'lane',
    'project',
    'tag',
    'attention',
    'sort',
    'q',
] as const;

export type FilterName = (typeof FILTERS)[number];

export type Filters = Partial<Record<FilterName, string>>;

/** The sorts the List offers (07#3.1): the pull order first. */
export const SORTS = [
    { value: '', label: 'Pull order' },
    { value: '-updated_at', label: 'Last change' },
    { value: 'status_changed_at', label: 'Longest in status' },
    { value: '-created_at', label: 'Newest' },
    { value: 'due_at', label: 'Due' },
] as const;

export const PRIORITIES = ['urgent', 'high', 'normal', 'low'] as const;

const LABELS: Record<FilterName, string> = {
    status: 'Status',
    status_group: 'Group',
    include_closed: 'Closed too',
    priority: 'Priority',
    lane: 'Lane',
    project: 'Project',
    tag: 'Tag',
    attention: 'Attention',
    sort: 'Sort',
    q: 'Search',
};

/** The filters an address holds; names the bar does not set are left out. */
export function filtersFrom(search: string): Filters {
    const params = new URLSearchParams(search);
    const out: Filters = {};
    for (const name of FILTERS) {
        const v = params.get(name);
        if (v !== null && v !== '') {
            out[name] = v;
        }
    }
    return out;
}

/** task.list's page sizes when none or the most are asked for (04#7.1). */
export const PAGE_DEFAULT = 50;
export const PAGE_MAX = 200;

/**
 * What a live refetch of the List asks for besides the address (W5-04): as many rows as are on
 * the screen, so rows a Load more brought in stay, up to the most one page holds.
 */
export function refetchData(loaded: number): { limit?: number } {
    return loaded > PAGE_DEFAULT ? { limit: Math.min(loaded, PAGE_MAX) } : {};
}

/** The filters with one changed; an empty value removes the name. */
export function withFilter(filters: Filters, name: FilterName, value: string): Filters {
    const out: Filters = { ...filters };
    if (value === '') {
        delete out[name];
    } else {
        out[name] = value;
    }
    return out;
}

/** The values the menus know, by filter; a filter value outside them no longer exists (a deleted tag). */
export type Known = Partial<Record<FilterName, readonly string[]>>;

/** The active filters as chips: a word for each, in the bar's order. A value the menus no longer
 * hold is shown as unknown, and stays removable (O-02 criterion 4). */
export function chips(filters: Filters, known: Known = {}): { name: FilterName; text: string; unknown: boolean }[] {
    return FILTERS.filter((n) => filters[n] !== undefined).map((name) => {
        const value = filters[name] ?? '';
        const shown = name === 'sort' ? (SORTS.find((s) => s.value === value)?.label ?? value) : value;
        const unknown = known[name] !== undefined && !known[name].includes(value);
        const text = name === 'include_closed' ? LABELS[name] : `${LABELS[name]}: ${shown}`;
        return { name, text: unknown ? text + ' (unknown)' : text, unknown };
    });
}

/** How long ago an instant was, in the coarsest whole unit ("3 min", "2 h", "5 d"). */
export function ago(iso: string | null | undefined, now: Date): string {
    if (!iso) {
        return '';
    }
    const minutes = Math.max(0, Math.floor((now.getTime() - new Date(iso).getTime()) / 60000));
    if (minutes < 60) {
        return `${minutes} min`;
    }
    const hours = Math.floor(minutes / 60);
    return hours < 48 ? `${hours} h` : `${Math.floor(hours / 24)} d`;
}
