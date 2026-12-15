import { router, usePage } from '@inertiajs/react';
import { echo, useConnectionStatus } from '@laravel/echo-react';
import { useCallback, useEffect, useRef, useState } from 'react';

import { readGap, replayAction } from './replay';
import { browserTimers, REFETCH_EVERY_MS, Settler } from './settle';

// How long the socket may be down before the page says it is not live (06#6.5, provisional). E5.4
// asks for the words within 3 s of the page opening; the timer starts at mount, after the page has
// loaded, so 2.5 s leaves room for the load (W5-10a: 3,000 ms measured 3,03 to 3,07 s).
export const NOT_LIVE_AFTER_MS = 2500;

export interface LiveState {
    /** Echo's connection state: connected, connecting, reconnecting, disconnected or failed. */
    status: string;
    /** True once the socket has been down for longer than NOT_LIVE_AFTER_MS. */
    notLive: boolean;
    /** When the page's props last arrived from the server. */
    updatedAt: Date;
    /** The socket id Inertia sends with each request, or null with no socket. */
    socketId: () => string | null;
    /** Reloads every live prop of the page now (R3; the resync of 06#6.3 uses it). */
    reloadLive: () => void;
}

export interface LiveOptions {
    /**
     * The view's refetch (07#6, W5-04). Given, a signal on any of the page's live channels runs it
     * once the signals settle (LV-3), instead of reloading the live props alone; it runs every 30
     * seconds while the tab is shown (LV-4), once when a hidden tab is shown again (LV-7), and on
     * a reconnect when events came while the socket was down (LV-5, W5-13). Null keeps Inertia's own reload of
     * the live props, as the /live skeleton page wants.
     */
    refetch?: (() => void) | null;
}

/** Reloads every prop of the page, keeping its scroll and state. */
export const reloadView = (): void => router.reload();

/** The client hook of 06#6 and 07#6: connection state, the not-live marker and the view's refetch. */
export function useLive({ refetch = reloadView }: LiveOptions = {}): LiveState {
    const status = useConnectionStatus();
    const page = usePage();
    const [notLive, setNotLive] = useState(false);
    const [updatedAt, setUpdatedAt] = useState(() => new Date());

    useEffect(() => setUpdatedAt(new Date()), [page.props]);

    useEffect(() => {
        if (status === 'connected') {
            setNotLive(false);
            return;
        }
        const timer = window.setTimeout(() => setNotLive(true), NOT_LIVE_AFTER_MS);
        return () => window.clearTimeout(timer);
    }, [status]);

    // The latest refetch, so the timers set once below always call the view's current one.
    const refetchRef = useRef(refetch);
    refetchRef.current = refetch;
    const viewIsLive = refetch !== null;

    useEffect(() => {
        if (!viewIsLive) {
            return;
        }
        const run = () => {
            if (!document.hidden) {
                refetchRef.current?.();
            }
        };
        const settler = new Settler(run, browserTimers);
        const off = router.on('live', (event) => {
            event.preventDefault();
            settler.signal();
        });
        const clock = window.setInterval(run, REFETCH_EVERY_MS);
        const shown = () => run();
        document.addEventListener('visibilitychange', shown);
        return () => {
            off();
            settler.cancel();
            window.clearInterval(clock);
            document.removeEventListener('visibilitychange', shown);
        };
    }, [viewIsLive]);

    // A reconnect asks what happened after the seq the view was read at (LV-5): nothing missed does
    // nothing, a small gap refetches the view, a gap over 500 events reloads the whole page.
    const seq = typeof page.props.seq === 'number' ? page.props.seq : null;
    const seqRef = useRef(seq);
    seqRef.current = seq;
    const wasConnected = useRef<boolean | null>(null);
    useEffect(() => {
        const connected = status === 'connected';
        if (connected && wasConnected.current === false && viewIsLive) {
            const from = seqRef.current;
            if (from === null) {
                refetchRef.current?.();
            } else {
                void readGap(from).then((gap) => {
                    const what = replayAction(gap);
                    if (what === 'reload') router.reload();
                    else if (what === 'refetch') refetchRef.current?.();
                });
            }
        }
        wasConnected.current = connected;
    }, [status, viewIsLive]);

    const liveProps = Object.keys(page.liveProps ?? {});
    const reloadLive = useCallback(() => {
        if (liveProps.length > 0) {
            router.reload({ only: liveProps });
        }
    }, [liveProps.join(',')]);

    const socketId = useCallback(() => echo().socketId() ?? null, []);

    return { status, notLive, updatedAt, socketId, reloadLive };
}
