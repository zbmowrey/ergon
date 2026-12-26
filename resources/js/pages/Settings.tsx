import { Head, usePage } from '@inertiajs/react';

import Frame from '../components/Frame';
import ThresholdTable, { type ThresholdSection } from '../components/ThresholdTable';
import { useLive } from '../lib/live';
import { useRefusal } from '../lib/refusal';
import type { Counts } from '../lib/statuses';

interface Props {
    counts: Counts;
    stuck?: number;
    thresholds: ThresholdSection;
}

/** Settings at /settings (07#3.6, W6-06): the slow and stuck thresholds only in phase 6 (P6-c). */
export default function Settings({ counts, stuck, thresholds }: Props) {
    const live = useLive();
    const { flash } = usePage();
    const done = typeof flash.done === 'string' ? flash.done : '';
    const problem = useRefusal();

    return (
        <>
            <Head title="Settings" />
            <Frame view="settings" counts={counts} stuck={stuck} live={live}>
                <h1 className="mb-2 text-xl font-semibold">Settings</h1>
                <p className="mb-4 text-sm text-muted">
                    When a task counts as slow or stuck. Each change is recorded with who, when and why, and every open
                    view applies it on its next refresh.
                </p>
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
                        data-testid="settings-problem"
                        className="mb-4 rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm text-stuck"
                    >
                        ⚠ {problem}
                    </p>
                )}
                <ThresholdTable thresholds={thresholds} />
            </Frame>
        </>
    );
}
