import type { SavedView } from '../lib/views';
import { Head, router, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import Frame from '../components/Frame';
import type { Questions } from '../components/Answering';
import WaitingLists, { type Decide, type Section } from '../components/WaitingLists';
import { useLive } from '../lib/live';
import { passkeyProblem, signDecision } from '../lib/passkey';
import { useRefusal } from '../lib/refusal';
import type { Counts } from '../lib/statuses';

interface Props {
    views?: SavedView[];
    counts: Counts;
    stuck?: number;
    approvals: Section;
    review: Section;
    questions: Questions;
}

// Relative times are re-rendered from the timestamps the page holds (07 V-3).
const TICK_MS = 30_000;

/** Waiting on me at /waiting (07#3.3, W5-06, W5-09). */
export default function Waiting({ views, counts, stuck, approvals, review, questions }: Props) {
    const live = useLive();
    const { flash } = usePage();
    const [now, setNow] = useState(() => new Date());
    const [busy, setBusy] = useState(false);
    const [unsigned, setUnsigned] = useState('');
    useEffect(() => {
        const timer = window.setInterval(() => setNow(new Date()), TICK_MS);
        return () => window.clearInterval(timer);
    }, []);

    const decide: Decide = async (task, decision, note) => {
        const at = `/waiting/${encodeURIComponent(task.key)}`;
        let passkey = '';
        setUnsigned('');
        if (approvals.passkey) {
            setBusy(true);
            try {
                passkey = await signDecision(`${at}/passkey`, { decision, note, version: task.version });
            } catch (e) {
                setUnsigned(`${task.key}: ${passkeyProblem(e)}`);
                setBusy(false);
                return;
            }
        }
        router.post(
            `${at}/decide`,
            { decision, note, version: task.version, passkey },
            { preserveScroll: true, onStart: () => setBusy(true), onFinish: () => setBusy(false) },
        );
    };
    const done = typeof flash.done === 'string' ? flash.done : '';
    const refused = useRefusal();
    const problem = unsigned || refused;

    return (
        <>
            <Head title="Waiting on me" />
            <Frame view="waiting" views={views} counts={counts} stuck={stuck} live={live}>
                <h1 className="mb-4 text-xl font-semibold">Waiting on me</h1>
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
                        data-testid="decide-problem"
                        className="mb-4 rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm text-stuck"
                    >
                        ⚠ {problem}
                    </p>
                )}
                <WaitingLists
                    approvals={approvals}
                    review={review}
                    questions={questions}
                    now={now}
                    onDecide={decide}
                    busy={busy}
                />
            </Frame>
        </>
    );
}
