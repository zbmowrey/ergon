import { Form, Head, usePage } from '@inertiajs/react';
import { useRef, useState } from 'react';

import { useWait } from '../lib/wait';

// The sign-in page (docs/12-sign-in-page.md). The server writes every sentence a refusal shows.

const input =
    'col-span-2 h-11 w-full rounded-md border border-edge bg-panel px-3 text-base outline-accent ' +
    'focus-visible:outline-2 focus-visible:outline-offset-2 aria-invalid:border-2 aria-invalid:border-stuck';
const fieldError = 'col-span-2 text-sm text-stuck';

export default function Login() {
    const { props, flash } = usePage<{ name: string; status?: string | null }>();
    const wait = useWait(flash);
    const [shown, setShown] = useState(false);
    const [unreachable, setUnreachable] = useState(false);
    const email = useRef<HTMLInputElement>(null);
    const password = useRef<HTMLInputElement>(null);

    return (
        <>
            <Head title={`Sign in · ${props.name}`} />

            <main className="mx-auto flex min-h-dvh w-full max-w-sm flex-col gap-6 px-4 pt-[16vh] pb-8">
                <p className="flex items-center justify-center gap-2 text-xl font-bold">
                    <svg viewBox="0 0 24 24" aria-hidden="true" className="size-7">
                        <rect x="1" y="1" width="22" height="22" rx="6" fill="#6366f1" />
                        <path d="M7 8h10M7 12h7M7 16h10" stroke="#fff" strokeWidth="2" strokeLinecap="round" />
                    </svg>
                    {props.name}
                </p>

                <Form
                    action="/login"
                    method="post"
                    resetOnError={['password']}
                    onStart={() => setUnreachable(false)}
                    onError={(errors) => (errors.email ? email : password).current?.focus()}
                    onNetworkError={() => {
                        setUnreachable(true);
                        return false;
                    }}
                    aria-labelledby="signin-title"
                    className="flex flex-col gap-4 rounded-xl border border-line bg-panel p-6 shadow-sm"
                >
                    {({ errors, processing }) => {
                        const failed = typeof errors.form === 'string' ? errors.form : '';
                        const refused = unreachable ? `Could not reach ${props.name}. Try again.` : failed;
                        const waitOver = failed !== '' && !unreachable && typeof flash.wait === 'number' && wait === 0;
                        const describedBy = (own: string | undefined, id: string) =>
                            [own && id, refused && 'signin-refused'].filter(Boolean).join(' ') || undefined;

                        return (
                            <>
                                <h1 id="signin-title" className="text-xl font-semibold">
                                    Sign in
                                </h1>

                                {refused === '' && props.status && (
                                    <p role="status" className="rounded-md border border-line bg-bg p-3 text-sm">
                                        {props.status}
                                    </p>
                                )}
                                {waitOver && (
                                    <p
                                        id="signin-refused"
                                        role="status"
                                        className="rounded-md border border-line bg-bg p-3 text-sm"
                                    >
                                        You can try again now.
                                    </p>
                                )}
                                {refused !== '' && !waitOver && (
                                    <p
                                        id="signin-refused"
                                        role="alert"
                                        className="flex gap-2 rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm font-medium text-stuck"
                                    >
                                        <svg viewBox="0 0 20 20" aria-hidden="true" className="mt-px size-4.5 shrink-0">
                                            <path
                                                fill="currentColor"
                                                d="M10 1.5 19 17.5H1L10 1.5Zm-1 6v5h2v-5H9Zm0 6.5v2h2v-2H9Z"
                                            />
                                        </svg>
                                        {refused}
                                    </p>
                                )}

                                <div className="grid grid-cols-[1fr_auto] gap-1.5">
                                    <label htmlFor="email" className="col-span-2 text-sm font-medium">
                                        Email
                                    </label>
                                    <input
                                        ref={email}
                                        id="email"
                                        name="email"
                                        type="email"
                                        autoComplete="username"
                                        autoCapitalize="none"
                                        spellCheck={false}
                                        autoFocus
                                        required
                                        aria-invalid={errors.email ? true : undefined}
                                        aria-describedby={describedBy(errors.email, 'email-error')}
                                        className={input}
                                    />
                                    {errors.email && (
                                        <p id="email-error" className={fieldError}>
                                            {errors.email}
                                        </p>
                                    )}
                                </div>

                                <div className="grid grid-cols-[1fr_auto] items-baseline gap-1.5">
                                    <label htmlFor="password" className="text-sm font-medium">
                                        Password
                                    </label>
                                    <input
                                        ref={password}
                                        id="password"
                                        name="password"
                                        type={shown ? 'text' : 'password'}
                                        autoComplete="current-password"
                                        autoCapitalize="none"
                                        spellCheck={false}
                                        required
                                        aria-invalid={errors.password ? true : undefined}
                                        aria-describedby={describedBy(errors.password, 'password-error')}
                                        className={`row-start-2 ${input}`}
                                    />
                                    <button
                                        type="button"
                                        aria-controls="password"
                                        onClick={() => setShown(!shown)}
                                        className="col-start-2 row-start-1 min-h-6 min-w-6 rounded-sm text-sm font-medium text-accent underline outline-accent focus-visible:outline-2 focus-visible:outline-offset-2"
                                    >
                                        {shown ? 'Hide' : 'Show'}
                                        <span className="sr-only"> password</span>
                                    </button>
                                    {errors.password && (
                                        <p id="password-error" className={fieldError}>
                                            {errors.password}
                                        </p>
                                    )}
                                </div>

                                <button
                                    type="submit"
                                    disabled={processing || wait > 0}
                                    className="h-11 rounded-md bg-accent font-medium text-accent-ink outline-accent hover:opacity-90 focus-visible:outline-2 focus-visible:outline-offset-2 disabled:cursor-not-allowed disabled:bg-line disabled:text-ink disabled:hover:opacity-100"
                                >
                                    {processing ? 'Signing in…' : wait > 0 ? `Wait ${wait} s` : 'Sign in'}
                                </button>
                            </>
                        );
                    }}
                </Form>

                <p className="text-center text-sm text-muted">
                    Forgot the password? Set a new one on the server with{' '}
                    <code className="font-mono text-ink">ergon user:owner-login</code>.
                </p>
            </main>
        </>
    );
}
