import { Head } from '@inertiajs/react';

import Frame from '../components/Frame';
import { useLive } from '../lib/live';
import type { Counts } from '../lib/statuses';

interface Props {
    counts: Counts;
}

export default function Tasks({ counts }: Props) {
    const live = useLive();

    return (
        <>
            <Head title="Tasks" />
            <Frame view="list" counts={counts} live={live}>
                <h1 className="text-lg font-medium">Tasks</h1>
            </Frame>
        </>
    );
}
