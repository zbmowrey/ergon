import type { SavedView } from '../lib/views';
import { Head, router, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import Frame from '../components/Frame';
import WorkersView, { type HoldAct } from '../components/WorkersView';
import { useLive } from '../lib/live';
import { useRefusal } from '../lib/refusal';
import type { Counts } from '../lib/statuses';
import type { WorkersPage } from '../lib/workers';

interface Props {
    views?: SavedView[];
    counts: Counts;
    workers: WorkersPage;
}

const TICK_MS = 30_000;

/** Workers at /workers (07#3.4, O-18, W6-05). */
export default function Workers({ views, counts, workers }: Props) {
    const live = useLive();
    const { flash } = usePage();
    const [now, setNow] = useState(() => new Date());
    const [busy, setBusy] = useState(false);
    useEffect(() => {
        const timer = window.setInterval(() => setNow(new Date()), TICK_MS);
        return () => window.clearInterval(timer);
    }, []);
    const hold: HoldAct = (handle, on, reason) =>
        router.post(
            `/workers/${encodeURIComponent(handle)}/${on ? 'hold' : 'unhold'}`,
            { reason },
            { preserveScroll: true, onStart: () => setBusy(true), onFinish: () => setBusy(false) },
        );
    const done = typeof flash.done === 'string' ? flash.done : '';
    const problem = useRefusal();
    return (
        <>
            <Head title="Workers" />
            <Frame view="workers" views={views} counts={counts} live={live}>
                <h1 className="mb-4 text-xl font-semibold">Workers</h1>
                {done && (
                    <p
                        role="status"
                        data-testid="done"
                        className="mb-4 rounded-md border border-ok bg-ok-bg p-3 text-sm text-ok"
                    >
                        ✓ {done}
                    </p>
                )}
                {problem && (
                    <p
                        role="alert"
                        data-testid="hold-problem"
                        className="mb-4 rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm text-stuck"
                    >
                        ⚠ {problem}
                    </p>
                )}
                <WorkersView page={workers} now={now} onHold={hold} busy={busy} />
            </Frame>
        </>
    );
}
