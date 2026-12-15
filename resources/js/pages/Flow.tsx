import { Head } from '@inertiajs/react';

import Frame from '../components/Frame';
import { useLive } from '../lib/live';
import type { Counts } from '../lib/statuses';

/** Flow at /flow (07#3.5, O-20, W6-08): the numbers' view follows in the next change. */
export default function Flow({ counts, stuck }: { counts: Counts; stuck?: number }) {
    const live = useLive();
    return (
        <>
            <Head title="Flow" />
            <Frame view="workers" counts={counts} stuck={stuck} live={live}>
                <h1 className="text-xl font-semibold">Flow</h1>
            </Frame>
        </>
    );
}
