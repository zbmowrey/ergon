// Echo's options, read when the page loads (06#3; risk check A2, decision W1-17b). The Reverb key
// comes from the page object's shared prop `echo.key`, and the socket's address is the page's own
// origin, where the TLS proxy routes /app/ to Reverb (10#4). Nothing is baked in at build time, so
// one released image serves any deployment. The VITE_REVERB_* values of a local .env still win, for
// development, where Reverb listens on its own port.

/** The part of Vite's environment Echo may read; set only in local development. */
export interface EchoEnv {
    VITE_REVERB_APP_KEY?: string;
    VITE_REVERB_HOST?: string;
    VITE_REVERB_PORT?: string;
    VITE_REVERB_SCHEME?: string;
}

/** Where the page object can be read from: the document of a first visit. */
export interface PageSource {
    querySelector(selector: string): { textContent: string | null } | null;
}

/** The page's own address. */
export interface Origin {
    hostname: string;
    port: string;
    protocol: string;
}

export type EchoOptions =
    | {
          broadcaster: 'reverb';
          namespace: false;
          key: string;
          wsHost: string;
          wsPort: number;
          wssPort: number;
          forceTLS: boolean;
          enabledTransports: ('ws' | 'wss')[];
      }
    | { broadcaster: 'null'; namespace: false };

/** The Reverb key the server shares with every page, or '' when there is none. */
export function sharedKey(doc: PageSource): string {
    const raw = doc.querySelector('script[data-page="app"]')?.textContent;
    if (!raw) {
        return '';
    }
    try {
        const page = JSON.parse(raw) as { props?: { echo?: { key?: unknown } } };
        const key = page.props?.echo?.key;
        return typeof key === 'string' ? key : '';
    } catch {
        return '';
    }
}

/**
 * Echo's options for this page. With no key (broadcasting off) Echo gets the null broadcaster, so
 * live props stay quiet and every page still works with no socket (DOD-S-19).
 */
export function echoOptions(doc: PageSource, origin: Origin, env: EchoEnv): EchoOptions {
    const key = sharedKey(doc) || env.VITE_REVERB_APP_KEY || '';
    if (key === '') {
        return { broadcaster: 'null', namespace: false };
    }
    const scheme = env.VITE_REVERB_SCHEME || origin.protocol.replace(/:$/, '');
    const tls = scheme === 'https';
    const port = Number(env.VITE_REVERB_PORT || origin.port) || (tls ? 443 : 80);
    return {
        broadcaster: 'reverb',
        namespace: false,
        key,
        wsHost: env.VITE_REVERB_HOST || origin.hostname,
        wsPort: port,
        wssPort: port,
        forceTLS: tls,
        enabledTransports: ['ws', 'wss'],
    };
}
