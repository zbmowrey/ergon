import { router, usePage } from '@inertiajs/react';
import { useState } from 'react';

import type { SavedView } from '../lib/views';
import ViewsMenu from './ViewsMenu';

type Refusals = Record<string, string>;

/** Posts a change to the views and hands its refusals to set. They are kept from the post itself: the
 * page's own errors are gone at the next live reload (LV-8). */
export function postView(path: string, data: Record<string, string | number>, set: (r: Refusals) => void): void {
    router.post(path, data, {
        preserveScroll: true,
        preserveState: true,
        onSuccess: () => set({}),
        onError: (refused) => set(refused),
    });
}

/** The views menu wired to the page: its address, and the forms that post to /views. */
export default function ViewsBar({ views }: { views: SavedView[] }) {
    const { url } = usePage();
    // A refusal belongs to the address it was drawn at: a filter change leaves it behind.
    const [refused, setRefused] = useState<{ at: string; errors: Refusals }>({ at: '', errors: {} });
    const at = url.indexOf('?');
    return (
        <ViewsMenu
            views={views}
            pathname={at < 0 ? url : url.slice(0, at)}
            search={at < 0 ? '' : url.slice(at)}
            errors={refused.at === url ? refused.errors : {}}
            post={(path, data) => postView(path, data, (errors) => setRefused({ at: url, errors }))}
        />
    );
}
