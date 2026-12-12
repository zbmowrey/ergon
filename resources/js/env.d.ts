/// <reference types="vite/client" />

// The VITE_REVERB_* values a local .env may set for development (lib/echo.ts). A released image is
// built without them: the browser reads the key from the page at run time (decision W1-17b).
interface ImportMetaEnv {
    readonly VITE_REVERB_APP_KEY?: string;
    readonly VITE_REVERB_HOST?: string;
    readonly VITE_REVERB_PORT?: string;
    readonly VITE_REVERB_SCHEME?: string;
}
