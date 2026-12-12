import { router, usePage } from '@inertiajs/react';
import { echo, useConnectionStatus } from '@laravel/echo-react';
import { useCallback, useEffect, useState } from 'react';

// How long the socket may be down before the page says it is not live (06#6.5, provisional).
export const NOT_LIVE_AFTER_MS = 3000;

export interface LiveState {
    /** Echo's connection state: connected, connecting, reconnecting, disconnected or failed. */
    status: string;
    /** True once the socket has been down for longer than NOT_LIVE_AFTER_MS. */
    notLive: boolean;
    /** The socket id Inertia sends with each request, or null with no socket. */
    socketId: () => string | null;
    /** Reloads every live prop of the page now (R3; the resync of 06#6.3 uses it). */
    reloadLive: () => void;
}

/** The client hook of 06#6: connection state, the not-live marker and a reload of all live props. */
export function useLive(): LiveState {
    const status = useConnectionStatus();
    const page = usePage();
    const [notLive, setNotLive] = useState(false);

    useEffect(() => {
        if (status === 'connected') {
            setNotLive(false);
            return;
        }
        const timer = window.setTimeout(() => setNotLive(true), NOT_LIVE_AFTER_MS);
        return () => window.clearTimeout(timer);
    }, [status]);

    const liveProps = Object.keys(page.liveProps ?? {});
    const reloadLive = useCallback(() => {
        if (liveProps.length > 0) {
            router.reload({ only: liveProps });
        }
    }, [liveProps.join(',')]);

    const socketId = useCallback(() => echo().socketId() ?? null, []);

    return { status, notLive, socketId, reloadLive };
}
