import { Form, Head } from '@inertiajs/react';

export default function Login() {
    return (
        <>
            <Head title="Log in" />

            <main className="mx-auto flex max-w-sm flex-col gap-4 p-8 text-[#1b1b18]">
                <h1 className="text-lg font-medium">Log in</h1>
                <Form action="/login" method="post" className="flex flex-col gap-3">
                    {({ errors, processing }) => (
                        <>
                            <label className="flex flex-col gap-1 text-sm">
                                Email
                                <input
                                    name="email"
                                    type="email"
                                    autoComplete="username"
                                    required
                                    className="border p-2"
                                />
                            </label>
                            {errors.email && <p className="text-sm">{errors.email}</p>}
                            <label className="flex flex-col gap-1 text-sm">
                                Password
                                <input
                                    name="password"
                                    type="password"
                                    autoComplete="current-password"
                                    required
                                    className="border p-2"
                                />
                            </label>
                            {errors.password && <p className="text-sm">{errors.password}</p>}
                            <button type="submit" disabled={processing} className="border p-2">
                                Log in
                            </button>
                        </>
                    )}
                </Form>
            </main>
        </>
    );
}
