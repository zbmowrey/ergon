const LINKS = [
    ['/today', 'Today'],
    ['/tasks', 'List'],
    ['/board', 'Board'],
    ['/waiting', 'Waiting on me'],
    ['/workers', 'Workers'],
    ['/new', 'New task'],
];

/** The header of a page outside the frame (the task page, New task): the brand and the ways back.
 * Plain links, no Inertia, so it renders anywhere (tests too). */
export default function TopBar({ current }: { current?: string }) {
    return (
        <header className="top">
            <a href="/tasks" className="text-lg font-extrabold tracking-wide text-white">
                Ergon
            </a>
            <nav aria-label="Views">
                <ul className="flex flex-wrap gap-0.5">
                    {LINKS.map(([href, label]) => (
                        <li key={href}>
                            <a href={href} className="tab" aria-current={href === current ? 'page' : undefined}>
                                {label}
                            </a>
                        </li>
                    ))}
                </ul>
            </nav>
        </header>
    );
}
