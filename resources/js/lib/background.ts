import { router } from '@inertiajs/react';

/** Marks a read the page makes on its own. The server leaves the session alone for it
 * (services/background.go), so it cannot use up a refusal that waits there for a form (LV-8). */
export const BACKGROUND = { 'X-Ergon-Background': '1' };

type ReloadOptions = NonNullable<Parameters<typeof router.reload>[0]>;

/** Reloads the page's props in the background, and keeps the refusals the page shows, as Inertia's
 * own background reloads do. Use it for every reload, never router.reload. */
export function reload(options: ReloadOptions = {}): void {
    router.reload({ preserveErrors: true, ...options, headers: { ...options.headers, ...BACKGROUND } });
}
