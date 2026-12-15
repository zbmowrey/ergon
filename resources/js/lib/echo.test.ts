import { describe, expect, it } from 'vite-plus/test';

import { echoOptions, sharedKey, type PageSource } from './echo';

const page = (json: string | null): PageSource => ({
    querySelector: (selector) =>
        selector === 'script[data-page="app"]' && json !== null ? { textContent: json } : null,
});
const withKey = (key: unknown) => page(JSON.stringify({ component: 'Tasks', props: { echo: { key } } }));
const deployed = { hostname: 'ergon.example.com', port: '', protocol: 'https:' };

describe('sharedKey', () => {
    it('reads echo.key from the page object', () => {
        expect(sharedKey(withKey('k1'))).toBe('k1');
    });

    it('is empty with no page object, a broken one, or a key that is not a string', () => {
        expect(sharedKey(page(null))).toBe('');
        expect(sharedKey(page('{not json'))).toBe('');
        expect(sharedKey(withKey(42))).toBe('');
        expect(sharedKey(page('{"props":{}}'))).toBe('');
    });
});

describe('echoOptions', () => {
    it('connects to the page origin over TLS on 443 when deployed behind the proxy', () => {
        expect(echoOptions(withKey('k1'), deployed, {})).toEqual({
            broadcaster: 'reverb',
            namespace: false,
            key: 'k1',
            wsHost: 'ergon.example.com',
            wsPort: 443,
            wssPort: 443,
            forceTLS: true,
            enabledTransports: ['ws', 'wss'],
        });
    });

    it("keeps the origin's explicit port and plain http", () => {
        const o = echoOptions(withKey('k1'), { hostname: 'ergon.test', port: '8443', protocol: 'http:' }, {});
        expect(o).toMatchObject({ wsHost: 'ergon.test', wsPort: 8443, wssPort: 8443, forceTLS: false });
    });

    it('lets local development point Echo at its own Reverb with VITE_REVERB_*', () => {
        const env = { VITE_REVERB_HOST: 'localhost', VITE_REVERB_PORT: '8080', VITE_REVERB_SCHEME: 'http' };
        const o = echoOptions(withKey('k1'), { hostname: 'localhost', port: '8000', protocol: 'http:' }, env);
        expect(o).toMatchObject({ key: 'k1', wsHost: 'localhost', wsPort: 8080, forceTLS: false });
    });

    it('falls back to the build-time key when the page shares none', () => {
        expect(echoOptions(withKey(''), deployed, { VITE_REVERB_APP_KEY: 'k2' })).toMatchObject({ key: 'k2' });
    });

    it('uses the null broadcaster when there is no key, so the page still works with no socket', () => {
        expect(echoOptions(withKey(''), deployed, {})).toEqual({ broadcaster: 'null', namespace: false });
    });
});
