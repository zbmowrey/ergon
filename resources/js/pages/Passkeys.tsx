import { Head, router, usePage } from '@inertiajs/react';
import { type SubmitEvent, useState } from 'react';

import Frame from '../components/Frame';
import { useLive } from '../lib/live';
import { makePasskey, passkeyProblem } from '../lib/passkey';
import type { Counts } from '../lib/statuses';
import type { SavedView } from '../lib/views';

interface Props {
    views?: SavedView[];
    counts: Counts;
    stuck?: number;
}

/** Add a passkey at /passkeys (02#11.1): the console's one-time code, a name, and the device's prompt. */
export default function Passkeys({ views, counts, stuck }: Props) {
    const live = useLive();
    const { flash } = usePage();
    const [busy, setBusy] = useState(false);
    const [failed, setFailed] = useState('');
    const [code, setCode] = useState('');
    const [name, setName] = useState('');
    const done = typeof flash.done === 'string' ? flash.done : '';
    const problem = failed || (typeof flash.problem === 'string' ? flash.problem : '');

    const add = async (e: SubmitEvent<HTMLFormElement>) => {
        e.preventDefault();
        setBusy(true);
        setFailed('');
        try {
            const key = await makePasskey(code, name);
            router.post('/passkeys', key, { onFinish: () => setBusy(false) });
        } catch (err) {
            setFailed(passkeyProblem(err));
            setBusy(false);
        }
    };

    return (
        <>
            <Head title="Passkeys" />
            <Frame view="settings" views={views} counts={counts} stuck={stuck} live={live}>
                <h1 className="mb-4 text-xl font-semibold">Add a passkey</h1>
                {done && (
                    <p role="status" className="mb-4 rounded-md border border-ok bg-ok-bg p-3 text-sm text-ok">
                        ✓ {done}
                    </p>
                )}
                {problem && (
                    <p
                        role="alert"
                        data-testid="passkey-problem"
                        className="mb-4 rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm text-stuck"
                    >
                        ⚠ {problem}
                    </p>
                )}
                <p className="mb-4 max-w-prose text-sm">
                    A passkey lets you approve risky requests with your fingerprint. Run <code>passkey:enrol</code> on
                    Ergon's console for a one-time code. Close every worker tab that can use this browser first, and
                    check with <code>passkey:list</code> afterwards.
                </p>
                <form onSubmit={(e) => void add(e)} className="flex max-w-md flex-col gap-3 text-sm">
                    <label htmlFor="passkey-code" className="flex flex-col">
                        Code from the console
                        <input
                            id="passkey-code"
                            value={code}
                            onChange={(e) => setCode(e.target.value)}
                            required
                            autoComplete="off"
                            className="field"
                        />
                    </label>
                    <label htmlFor="passkey-name" className="flex flex-col">
                        Name for this passkey
                        <input
                            id="passkey-name"
                            value={name}
                            onChange={(e) => setName(e.target.value)}
                            required
                            maxLength={200}
                            className="field"
                        />
                    </label>
                    <div>
                        <button type="submit" disabled={busy} className="btn btn-primary">
                            Add the passkey
                        </button>
                    </div>
                </form>
            </Frame>
        </>
    );
}
