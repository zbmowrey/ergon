import { afterEach, describe, expect, it, vi } from 'vite-plus/test';

import { makePasskey, passkeyProblem, signDecision, toBase64, toBytes } from './passkey';

// 02#11.1: the browser's half of a passkey decision. The signature itself is Ergon's to check.

const buf = (s: string) => new TextEncoder().encode(s).buffer;

class FakeCredential {
    rawId = buf('key');
    constructor(public response: unknown) {}
}

function browser(answer: object, response: unknown) {
    const fetched = vi.fn<() => Promise<Response>>(() => Promise.resolve(new Response(JSON.stringify(answer))));
    const get = vi.fn<() => Promise<FakeCredential>>(() => Promise.resolve(new FakeCredential(response)));
    vi.stubGlobal('fetch', fetched);
    vi.stubGlobal('PublicKeyCredential', FakeCredential);
    vi.stubGlobal('navigator', { credentials: { get, create: get } });
    return { fetched, get };
}

afterEach(() => vi.unstubAllGlobals());

describe('passkey', () => {
    it('carries bytes in base64 both ways', () => {
        expect(toBase64(toBytes('AP8Q').buffer)).toBe('AP8Q');
    });

    it('signs the challenge Ergon gave for exactly the form, and asks for the fingerprint', async () => {
        const { fetched, get } = browser(
            { challenge: btoa('c'), site: 'ergon.test', keys: [btoa('key')] },
            { clientDataJSON: buf('client'), authenticatorData: buf('auth'), signature: buf('sig') },
        );
        const field = await signDecision('/waiting/ERG-1/passkey', { decision: 'approved', version: 4 });
        expect(JSON.parse(field)).toEqual({
            id: btoa('key'),
            client_data: btoa('client'),
            auth_data: btoa('auth'),
            signature: btoa('sig'),
        });
        expect(fetched).toHaveBeenCalledWith(
            '/waiting/ERG-1/passkey',
            expect.objectContaining({ body: '{"decision":"approved","version":4}' }),
        );
        expect(get).toHaveBeenCalledWith({
            publicKey: expect.objectContaining({ rpId: 'ergon.test', userVerification: 'required' }),
        });
    });

    it('asks for no fingerprint when Ergon refuses the challenge, and says why', async () => {
        const { get } = browser({ problem: 'The task changed.' }, {});
        await expect(signDecision('/x', {})).rejects.toThrow('The task changed.');
        expect(get).not.toHaveBeenCalled();
    });

    it('makes a new passkey with the code', async () => {
        browser(
            { challenge: btoa('c'), site: 'ergon.test', keys: [] },
            { clientDataJSON: buf('client'), getAuthenticatorData: () => buf('auth'), getPublicKey: () => buf('pub') },
        );
        await expect(makePasskey('CODE', 'laptop')).resolves.toEqual({
            code: 'CODE',
            name: 'laptop',
            client_data: btoa('client'),
            auth_data: btoa('auth'),
            public_key: btoa('pub'),
        });
    });

    it('explains a cancelled prompt', () => {
        expect(passkeyProblem(Object.assign(new Error('x'), { name: 'NotAllowedError' }))).toContain('cancelled');
        expect(passkeyProblem(new Error('The task changed.'))).toBe('The task changed.');
        expect(passkeyProblem(null)).toContain('Nothing was decided');
    });
});
