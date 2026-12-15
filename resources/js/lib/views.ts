// Saved views in the pages (07#8, SV-1): which view an address was opened from, and whether the
// filters have changed since.

export interface SavedView {
    id: string;
    slug: string;
    name: string;
    kind: 'list' | 'board' | 'flow' | 'waiting' | 'workers';
    query: string;
    position: number;
    is_default: boolean;
    builtin: boolean;
    version: number;
}

/** The page each kind of view opens. */
export const KIND_PATHS: Record<SavedView['kind'], string> = {
    list: '/tasks',
    board: '/board',
    flow: '/flow',
    waiting: '/waiting',
    workers: '/workers',
};

/** The words of an address that are the view's own, not the page's: the view marker, the open task and the paging cursor. */
const NOT_THE_QUERY = ['v', 'task', 'cursor'];

/** The query's words in a fixed order, so two addresses of the same filters compare equal. */
export function canonical(search: string): string {
    const params = new URLSearchParams(search);
    return [...params.entries()]
        .filter(([name]) => !NOT_THE_QUERY.includes(name))
        .map(([name, value]) => `${name}=${value}`)
        .sort()
        .join('&');
}

/** The kind of page a path is, or undefined for a page a view cannot be saved from. */
export function kindOf(pathname: string): SavedView['kind'] | undefined {
    return (Object.keys(KIND_PATHS) as SavedView['kind'][]).find((k) => KIND_PATHS[k] === pathname);
}

/** The saved view an address was opened from (its `v` word), if it still exists. */
export function openedFrom(views: SavedView[], search: string): SavedView | undefined {
    const slug = new URLSearchParams(search).get('v');
    return slug ? views.find((v) => v.slug === slug) : undefined;
}

/** Whether the address's filters differ from the view's saved query (SV-1: "modified"). */
export function isModified(view: SavedView, pathname: string, search: string): boolean {
    return KIND_PATHS[view.kind] !== pathname || canonical(view.query) !== canonical(search);
}

/** The query a Save writes: the address's query without the view marker, the open task and the cursor. */
export function queryOf(search: string): string {
    const params = new URLSearchParams(search);
    for (const name of NOT_THE_QUERY) params.delete(name);
    return params.toString();
}
