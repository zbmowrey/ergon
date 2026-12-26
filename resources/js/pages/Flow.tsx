import { Head, router, usePage } from '@inertiajs/react';
import { useEffect } from 'react';

import FilterBar from '../components/FilterBar';
import FlowView from '../components/FlowView';
import Frame from '../components/Frame';
import { reload } from '../lib/background';
import type { FlowPage } from '../lib/flow';
import { useLive } from '../lib/live';
import type { Counts } from '../lib/statuses';
import { type Filters, filtersFrom } from '../lib/task-query';

interface Props {
    counts: Counts;
    stuck?: number;
    flow: FlowPage;
    lanes: string[];
    tags: string[];
}

/** The numbers refresh at most once a minute while the page is open, not on every signal (07#3.5). */
export const REFRESH_MS = 60_000;

/** Flow at /flow (07#3.5, O-20, W6-08). */
export default function Flow({ counts, stuck, flow, lanes, tags }: Props) {
    const live = useLive();
    const { url } = usePage();
    const search = url.includes('?') ? url.slice(url.indexOf('?')) : '';
    const filters = filtersFrom(search);
    useEffect(() => {
        const timer = window.setInterval(
            () => reload({ only: ['flow', 'counts', 'stuck'], preserveUrl: true }),
            REFRESH_MS,
        );
        return () => window.clearInterval(timer);
    }, []);
    // A changed filter keeps the period.
    const go = (next: Filters) => {
        const params = new URLSearchParams(search);
        const data: Record<string, string> = { ...next };
        for (const k of ['days', 'from', 'to']) {
            const v = params.get(k);
            if (v) data[k] = v;
        }
        router.get('/flow', data, { preserveState: true, preserveScroll: true });
    };
    return (
        <>
            <Head title="Flow" />
            <Frame view="flow" counts={counts} stuck={stuck} live={live}>
                <h1 className="mb-3 text-xl font-semibold">Flow</h1>
                <FilterBar key={url} filters={filters} lanes={lanes} tags={tags} onChange={go} board />
                <FlowView flow={flow} search={search} />
            </Frame>
        </>
    );
}
