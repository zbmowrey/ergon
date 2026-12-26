import { router, usePage } from '@inertiajs/react';

import type { SavedView } from '../lib/views';
import ViewsMenu from './ViewsMenu';

/** The views menu wired to the page: its address and refusals, and the forms that post to /views. */
export default function ViewsBar({ views }: { views: SavedView[] }) {
    const { url, props } = usePage();
    const at = url.indexOf('?');
    const errors = (props.errors ?? {}) as Record<string, string>;
    return (
        <ViewsMenu
            views={views}
            pathname={at < 0 ? url : url.slice(0, at)}
            search={at < 0 ? '' : url.slice(at)}
            errors={errors}
            post={(path, data) => router.post(path, data, { preserveScroll: true, preserveState: true })}
        />
    );
}
