import { useState } from 'react';

import { STATUSES } from '../lib/statuses';
import { chips, type FilterName, type Filters, PRIORITIES, SORTS, withFilter } from '../lib/task-query';

interface Props {
    filters: Filters;
    lanes: string[];
    tags: string[];
    onChange: (next: Filters) => void;
}

/** The List's filter bar (07#2, 07#3.1): search, status, priority, lane, project, tag, sort, and the active filters as removable chips. */
export default function FilterBar({ filters, lanes, tags, onChange }: Props) {
    const [q, setQ] = useState(filters.q ?? '');
    const [project, setProject] = useState(filters.project ?? '');
    const set = (name: FilterName, value: string) => onChange(withFilter(filters, name, value));
    const submit = (e: { preventDefault: () => void }) => {
        e.preventDefault();
        onChange(withFilter(withFilter(filters, 'q', q.trim()), 'project', project.trim()));
    };
    const active = chips(filters);

    const select = (name: FilterName, label: string, options: readonly { value: string; label: string }[]) => (
        <label className="flex flex-col text-xs">
            {label}
            <select
                name={name}
                value={filters[name] ?? ''}
                onChange={(e) => set(name, e.target.value)}
                className="rounded border border-gray-300 px-1 py-0.5 text-sm"
            >
                {options.map((o) => (
                    <option key={o.value} value={o.value}>
                        {o.label}
                    </option>
                ))}
            </select>
        </label>
    );
    const any = (words: readonly string[]) => [
        { value: '', label: 'Any' },
        ...words.map((w) => ({ value: w, label: w })),
    ];
    // A value the menus no longer hold (a deleted tag, an archived lane) stays selectable (07#3.1, O-02 criterion 4).
    const keep = (words: string[], value: string | undefined) =>
        value && !words.includes(value) ? [...words, value] : words;

    return (
        <section aria-label="Filters" className="mb-4 flex flex-col gap-2">
            <form onSubmit={submit} role="search" className="flex flex-wrap items-end gap-3">
                <label className="flex flex-col text-xs">
                    Search
                    <input
                        type="search"
                        name="q"
                        value={q}
                        onChange={(e) => setQ(e.target.value)}
                        placeholder="Words in title, description, comments"
                        className="w-64 rounded border border-gray-300 px-1 py-0.5 text-sm"
                    />
                </label>
                {select('status', 'Status', [
                    { value: '', label: 'Open' },
                    ...STATUSES.map((s) => ({ value: s.status, label: s.label })),
                ])}
                {select('priority', 'Priority', any(PRIORITIES))}
                {select('lane', 'Lane', any(keep(lanes, filters.lane)))}
                {select('tag', 'Tag', any(keep(tags, filters.tag)))}
                <label className="flex flex-col text-xs">
                    Project
                    <input
                        name="project"
                        value={project}
                        onChange={(e) => setProject(e.target.value)}
                        className="w-32 rounded border border-gray-300 px-1 py-0.5 text-sm"
                    />
                </label>
                {select('sort', 'Sort', SORTS)}
                <label className="flex items-center gap-1 text-xs">
                    <input
                        type="checkbox"
                        name="include_closed"
                        checked={filters.include_closed === 'true'}
                        onChange={(e) => set('include_closed', e.target.checked ? 'true' : '')}
                    />
                    Closed too
                </label>
                <button type="submit" className="rounded border border-gray-300 px-2 py-0.5 text-sm">
                    Apply
                </button>
            </form>
            {active.length > 0 && (
                <ul data-testid="chips" className="flex flex-wrap gap-2 text-xs">
                    {active.map((c) => (
                        <li key={c.name}>
                            <button
                                type="button"
                                onClick={() => set(c.name, '')}
                                aria-label={`Remove ${c.text}`}
                                className="rounded-full border border-gray-300 px-2"
                            >
                                {c.text} ✕
                            </button>
                        </li>
                    ))}
                    <li>
                        <button type="button" onClick={() => onChange({})} className="underline">
                            Clear all
                        </button>
                    </li>
                </ul>
            )}
        </section>
    );
}
