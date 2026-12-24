import type { ReactNode } from 'react';

import type { TodaySection } from '../lib/today';

export function Problem({ words }: { words: string }) {
    return (
        <p
            role="alert"
            data-testid="problem"
            className="rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm text-stuck"
        >
            ⚠ {words}
        </p>
    );
}

interface PanelProps<T> {
    id: string;
    title: string;
    section: TodaySection<T>;
    empty: string;
    /** h3 when the panel sits under a section's own h2. */
    heading?: 'h2' | 'h3';
    children: (row: T) => ReactNode;
}

/** One list with its heading: its rows, why it could not be read, or that it is empty. */
export function Panel<T>({ id, title, section, empty, heading: Heading = 'h2', children }: PanelProps<T>) {
    const left = section.total - section.items.length;
    return (
        <section aria-labelledby={id + '-h'} data-testid={'today-' + id} className="panel min-w-0 p-3">
            <Heading id={id + '-h'} className="mb-2 font-semibold">
                {title}
            </Heading>
            {section.problem && <Problem words={section.problem} />}
            {!section.problem && section.items.length === 0 && <p className="text-sm text-ink2">{empty}</p>}
            <ul className="divide-y divide-line">{section.items.map(children)}</ul>
            {(left > 0 || section.more) && (
                <p className="mt-2 text-sm text-ink2">{left > 0 ? `${left} more not listed.` : 'More not listed.'}</p>
            )}
        </section>
    );
}
