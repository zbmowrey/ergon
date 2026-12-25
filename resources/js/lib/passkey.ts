/** The owner's passkey in the browser (02#11.1): ask Ergon for the challenge of one decision, let the
 * device sign it after a fingerprint, and hand the answer to the form. Ergon checks everything again;
 * nothing here decides. Bytes travel in base64. */

/** What Ergon answers a request for a challenge with: the challenge, or why there is none. */
interface Prompt {
    challenge?: string;
    site?: string;
    keys?: string[];
    problem?: string;
}

/** A new passkey as the page sends it to Ergon. */
export interface NewPasskey {
    [part: string]: string;
}

const ES256 = -7;

export function toBytes(base64: string): Uint8Array<ArrayBuffer> {
    return Uint8Array.from(atob(base64), (c) => c.charCodeAt(0));
}

export function toBase64(bytes: ArrayBuffer): string {
    return btoa(Array.from(new Uint8Array(bytes), (b) => String.fromCharCode(b)).join(''));
}

async function ask(url: string, body: Record<string, unknown>): Promise<Required<Prompt>> {
    const res = await fetch(url, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
        body: JSON.stringify(body),
    });
    if (!res.ok) throw new Error('Ergon gave no challenge for the passkey. Reload the page and try again.');
    const got = (await res.json()) as Prompt;
    if (got.problem || !got.challenge) throw new Error(got.problem || 'Ergon gave no challenge for the passkey.');
    return { challenge: got.challenge, site: got.site ?? '', keys: got.keys ?? [], problem: '' };
}

const known = (keys: string[]): PublicKeyCredentialDescriptor[] =>
    keys.map((id) => ({ type: 'public-key', id: toBytes(id) }));

/** Sign one decision: `body` is the form as it will be sent. Returns the form's passkey field. */
export async function signDecision(url: string, body: Record<string, unknown>): Promise<string> {
    const p = await ask(url, body);
    const made = await navigator.credentials.get({
        publicKey: {
            challenge: toBytes(p.challenge),
            rpId: p.site,
            allowCredentials: known(p.keys),
            userVerification: 'required',
        },
    });
    if (!(made instanceof PublicKeyCredential)) throw new Error('The device gave no passkey.');
    const answer = made.response as AuthenticatorAssertionResponse;
    return JSON.stringify({
        id: toBase64(made.rawId),
        client_data: toBase64(answer.clientDataJSON),
        auth_data: toBase64(answer.authenticatorData),
        signature: toBase64(answer.signature),
    });
}

/** Make a new passkey with the console's one-time code. */
export async function makePasskey(code: string, name: string): Promise<NewPasskey> {
    const p = await ask('/passkeys/prompt', { code });
    const made = await navigator.credentials.create({
        publicKey: {
            challenge: toBytes(p.challenge),
            rp: { id: p.site, name: 'Ergon' },
            user: { id: new TextEncoder().encode('owner'), name: 'owner', displayName: 'Owner' },
            pubKeyCredParams: [{ type: 'public-key', alg: ES256 }],
            excludeCredentials: known(p.keys),
            authenticatorSelection: { userVerification: 'required', residentKey: 'preferred' },
            attestation: 'none',
        },
    });
    if (!(made instanceof PublicKeyCredential)) throw new Error('The device made no passkey.');
    const answer = made.response as AuthenticatorAttestationResponse;
    const key = answer.getPublicKey();
    if (!key) throw new Error('The device made a kind of passkey Ergon does not take.');
    return {
        code,
        name,
        client_data: toBase64(answer.clientDataJSON),
        auth_data: toBase64(answer.getAuthenticatorData()),
        public_key: toBase64(key),
    };
}

/** What to tell the owner when no passkey came: the browser's own error says little. */
export function passkeyProblem(e: unknown): string {
    if (e instanceof Error && e.name === 'NotAllowedError')
        return 'The passkey was cancelled or took too long. Nothing was decided.';
    if (e instanceof Error && e.name === 'InvalidStateError') return 'This device holds a passkey for Ergon already.';
    return e instanceof Error && e.message ? e.message : 'The passkey did not work. Nothing was decided.';
}
