import { Head, Link } from '@inertiajs/react';

import Frame from '../components/Frame';
import { useLive } from '../lib/live';
import type { Counts } from '../lib/statuses';

interface Props {
    counts: Counts;
    stuck?: number;
    requested: string;
}

/** An address for a saved view nobody has: a page, not an error page (07#3.7, O-19 criterion 3). */
export default function ViewMissing({ counts, stuck, requested }: Props) {
    const live = useLive();
    return (
        <>
            <Head title="No saved view" />
            <Frame view="list" counts={counts} stuck={stuck} live={live}>
                <h1 className="mb-2 text-xl font-semibold">No saved view named {requested}</h1>
                <p className="text-sm text-ink2">
                    It may have been deleted or renamed.{' '}
                    <Link href="/tasks" className="link">
                        Back to the List
                    </Link>
                </p>
            </Frame>
        </>
    );
}
