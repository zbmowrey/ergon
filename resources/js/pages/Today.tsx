import { Head, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import Frame from '../components/Frame';
import TodayView from '../components/TodayView';
import { reload } from '../lib/background';
import { reloadView, useLive } from '../lib/live';
import type { Counts } from '../lib/statuses';
import type { TodayPage } from '../lib/today';

interface Props {
    counts: Counts;
    stuck?: number;
    today: TodayPage;
}

const TICK_MS = 30_000;
const FRAME = ['counts', 'stuck', 'seq'];

/** Today at /today (07#3.8, ERG-1628). It refreshes as every view does: on a signal, every 30 seconds
 * while shown, and marked not current when a read fails (07#6). */
export default function Today({ counts, stuck, today }: Props) {
    // A past day does not change by itself: its refresh reads the frame's counts only.
    const past = today.day.date !== '' && !today.day.is_today;
    const live = useLive({ refetch: past ? (h) => reload({ only: FRAME, ...h }) : reloadView });
    const { url } = usePage();
    const [now, setNow] = useState(() => new Date());
    useEffect(() => {
        const timer = window.setInterval(() => setNow(new Date()), TICK_MS);
        return () => window.clearInterval(timer);
    }, []);
    const zone = new URLSearchParams(url.split('?')[1] ?? '').get('zone') ?? '';
    return (
        <>
            <Head title="Today" />
            <Frame view="today" counts={counts} stuck={stuck} live={live}>
                <h1 className="mb-3 text-xl font-semibold">Today</h1>
                <TodayView
                    page={today}
                    now={now}
                    zone={zone}
                    browserZone={Intl.DateTimeFormat().resolvedOptions().timeZone}
                />
            </Frame>
        </>
    );
}
