import '../css/app.css';
import { createInertiaApp, http, router } from '@inertiajs/react';
import { echo } from '@inertiajs/react/echo';
import { configureEcho } from '@laravel/echo-react';

import { echoOptions } from './lib/echo';
import { takeTurns } from './lib/turns';

// 06#3: Echo talks to Reverb; Inertia's live props are the only consumer of signals. The key and
// the socket's address are read when the page loads, not at build time (decision W1-17b).
configureEcho(echoOptions(document, window.location, import.meta.env));

takeTurns({
    onBefore: (fn) => router.on('before', (event) => fn(event.detail.visit)),
    onRequest: (fn) => http.onRequest(fn),
    onFinish: (fn) => router.on('finish', (event) => fn(event.detail.visit)),
});

void createInertiaApp({
    serverHead: true,
    live: echo(),
    progress: {
        color: '#6366f1',
    },
});
