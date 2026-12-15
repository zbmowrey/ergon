import { useState } from 'react';

import { STATUSES } from '../lib/statuses';
import { chips, type FilterName, type Filters, PRIORITIES, SORTS, withFilter } from '../lib/task-query';

interface Props {
    filters: Filters;
    lanes: string[];
    tags: string[];
    onChange: (next: Filters) => void;
    /** The Board's bar: the filters it honours, without search, sort or closed too (O-07 criterion 5). */
    board?: boolean;
}

/** The List's filter bar (07#2, 07#3.1): search, status, priority, lane, project, tag, sort, and the active filters as removable chips. */
export default function FilterBar({ filters, lanes, tags, onChange, board = false }: Props) {
    const [q, setQ] = useState(filters.q ?? '');
    const [project, setProject] = useState(filters.project ?? '');
    const set = (name: FilterName, value: string) => onChange(withFilter(filters, name, value));
    const submit = (e: { preventDefault: () => void }) => {
        e.preventDefault();
        onChange(withFilter(withFilter(filters, 'q', q.trim()), 'project', project.trim()));
    };
    const active = chips(filters, { tag: tags, lane: lanes });

    const select = (name: FilterName, label: string, options: readonly { value: string; label: string }[]) => (
        <label className="flex flex-col gap-0.5 text-xs font-medium text-ink2">
            {label}
            <select
                name={name}
                value={filters[name] ?? ''}
                onChange={(e) => set(name, e.target.value)}
                className="field h-8"
            >
                {options.map((o) => (
                    <option key={o.value} value={o.value}>
                        {o.label}
                    </option>
                ))}
            </select>
        </label>
    );
    const any = (words: readonly string[], known: readonly string[] = words) => [
        { value: '', label: 'Any' },
        ...words.map((w) => ({ value: w, label: known.includes(w) ? w : w + ' (unknown)' })),
    ];
    // A value the menus no longer hold (a deleted tag, an archived lane) stays selectable, marked
    // unknown (07#3.1, O-02 criterion 4).
    const keep = (words: string[], value: string | undefined) =>
        value && !words.includes(value) ? [...words, value] : words;

    return (
        <section aria-label="Filters" className="mb-3 flex flex-col gap-2">
            <form onSubmit={submit} role="search" className="flex flex-wrap items-end gap-3">
                {!board && (
                    <label className="flex flex-col gap-0.5 text-xs font-medium text-ink2">
                        Search
                        <input
                            type="search"
                            name="q"
                            value={q}
                            onChange={(e) => setQ(e.target.value)}
                            placeholder="Words in title, description, comments"
                            className="field h-8 w-64 max-w-full"
                        />
                    </label>
                )}
                {select('status', 'Status', [
                    { value: '', label: 'Open' },
                    ...STATUSES.map((s) => ({ value: s.status, label: s.label })),
                ])}
                {select('priority', 'Priority', any(PRIORITIES))}
                {select('lane', 'Lane', any(keep(lanes, filters.lane), lanes))}
                {!board &&
                    select('attention', 'Attention', [
                        { value: '', label: 'Any' },
                        { value: 'stuck', label: 'Stuck' },
                        { value: 'slow', label: 'Slow' },
                        { value: 'slow,stuck', label: 'Slow or stuck' },
                    ])}
                {select('tag', 'Tag', any(keep(tags, filters.tag), tags))}
                <label className="flex flex-col gap-0.5 text-xs font-medium text-ink2">
                    Project
                    <input
                        name="project"
                        value={project}
                        onChange={(e) => setProject(e.target.value)}
                        className="field h-8 w-32"
                    />
                </label>
                {!board && select('sort', 'Sort', SORTS)}
                {!board && (
                    <label className="flex h-8 items-center gap-1.5 text-sm">
                        <input
                            type="checkbox"
                            name="include_closed"
                            checked={filters.include_closed === 'true'}
                            onChange={(e) => set('include_closed', e.target.checked ? 'true' : '')}
                        />
                        Closed too
                    </label>
                )}
                <button type="submit" className="btn h-8">
                    Apply
                </button>
            </form>
            {active.length > 0 && (
                <ul data-testid="chips" className="flex flex-wrap items-center gap-2 text-xs">
                    {active.map((c) => (
                        <li key={c.name}>
                            <button
                                type="button"
                                onClick={() => set(c.name, '')}
                                aria-label={`Remove ${c.text}`}
                                className="chip"
                                data-unknown={c.unknown ? 'true' : undefined}
                            >
                                {c.text} ✕
                            </button>
                        </li>
                    ))}
                    <li>
                        <button type="button" onClick={() => onChange({})} className="link min-h-6 cursor-pointer">
                            Clear all
                        </button>
                    </li>
                </ul>
            )}
        </section>
    );
}
