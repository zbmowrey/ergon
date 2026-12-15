import { Link } from '@inertiajs/react';
import { useState } from 'react';

import { isModified, kindOf, openedFrom, queryOf, type SavedView } from '../lib/views';

export type Post = (path: string, data: Record<string, string | number>) => void;

interface Props {
    views: SavedView[];
    pathname: string;
    search: string;
    /** The refusals the last save or change drew, by form key (name, view, position). */
    errors?: Record<string, string>;
    post: Post;
}

/**
 * The views menu and the Save controls (07#8, O-12): the saved views as links in menu order with
 * the default marked in words, Save and Save as for the page the owner is on, "modified" once the
 * filters differ from the view the page was opened from, and a name already in use offering to
 * replace that view or choose another (O-12 criterion 4).
 */
export default function ViewsMenu({ views, pathname, search, errors = {}, post }: Props) {
    const [name, setName] = useState('');
    const current = openedFrom(views, search);
    const kind = kindOf(pathname);
    const modified = current !== undefined && isModified(current, pathname, search);
    const inUse = errors.name ? views.find((v) => v.name.toLowerCase() === name.trim().toLowerCase()) : undefined;
    const saveAs = (replace?: SavedView) =>
        post('/views', {
            name: name.trim() || (current?.name ?? ''),
            kind: kind ?? 'list',
            query: queryOf(search),
            back: pathname + (search ? search : ''),
            ...(replace ? { id: replace.id, expected_version: replace.version } : {}),
        });
    const move = (i: number, by: -1 | 1) => {
        const to = views[i + by];
        if (to) post(`/views/${views[i].id}/move`, { position: to.position, back: pathname + search });
    };

    return (
        <section aria-label="Saved views" className="mb-3 flex flex-col gap-2 text-sm">
            <ul data-testid="views" className="flex flex-wrap items-center gap-2">
                {views.map((v, i) => (
                    <li key={v.id} className="flex items-center gap-1">
                        <Link
                            href={`/views/${v.slug}`}
                            aria-current={v.id === current?.id ? 'page' : undefined}
                            className="chip inline-flex min-h-6 items-center"
                        >
                            {v.name}
                            {v.is_default && ' (default)'}
                            {v.id === current?.id && modified && ' (modified)'}
                        </Link>
                        <button
                            type="button"
                            className="link inline-flex min-h-6 min-w-6 cursor-pointer items-center justify-center px-1"
                            aria-label={`Move ${v.name} up`}
                            disabled={i === 0}
                            onClick={() => move(i, -1)}
                        >
                            ↑
                        </button>
                        <button
                            type="button"
                            className="link inline-flex min-h-6 min-w-6 cursor-pointer items-center justify-center px-1"
                            aria-label={`Move ${v.name} down`}
                            disabled={i === views.length - 1}
                            onClick={() => move(i, 1)}
                        >
                            ↓
                        </button>
                        {!v.is_default && (
                            <button
                                type="button"
                                className="link inline-flex min-h-6 min-w-6 cursor-pointer items-center justify-center px-1"
                                onClick={() => post(`/views/${v.id}/default`, {})}
                            >
                                Make {v.name} default
                            </button>
                        )}
                        <button
                            type="button"
                            className="link inline-flex min-h-6 min-w-6 cursor-pointer items-center justify-center px-1"
                            onClick={() => post(`/views/${v.id}/delete`, {})}
                        >
                            {v.builtin ? 'Hide' : 'Delete'} {v.name}
                        </button>
                    </li>
                ))}
            </ul>
            {kind && (
                <form
                    className="flex flex-wrap items-end gap-2"
                    onSubmit={(e) => {
                        e.preventDefault();
                        saveAs();
                    }}
                >
                    <label className="flex flex-col gap-0.5 text-xs font-medium text-ink2">
                        View name
                        <input
                            className="field h-8"
                            value={name}
                            maxLength={80}
                            onChange={(e) => setName(e.target.value)}
                        />
                    </label>
                    <button type="submit" className="btn h-8" disabled={name.trim() === ''}>
                        Save as
                    </button>
                    {modified && current && !current.builtin && (
                        <button type="button" className="btn h-8" onClick={() => saveAs(current)}>
                            Save {current.name}
                        </button>
                    )}
                </form>
            )}
            {(errors.name || errors.view || errors.position) && (
                <p role="alert" data-testid="views-problem" className="text-sm text-stuck">
                    {errors.name ?? errors.view ?? errors.position}{' '}
                    {inUse && (
                        <button
                            type="button"
                            className="link inline-flex min-h-6 min-w-6 cursor-pointer items-center justify-center px-1"
                            onClick={() => saveAs(inUse)}
                        >
                            Replace {inUse.name}
                        </button>
                    )}
                </p>
            )}
        </section>
    );
}
