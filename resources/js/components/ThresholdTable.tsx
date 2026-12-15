import { Form } from '@inertiajs/react';

/** One threshold as the Settings page lists it (handlers/settings): times in minutes. */
export interface Threshold {
    key: string;
    label: string;
    flag: string;
    level: string;
    unit: 'minutes' | 'factor' | 'attempts';
    value: number;
    default: number;
    off_allowed: boolean;
    updated_at: string | null;
    /** The status's stays over the last 30 days (07#3.6); null when no stay measures this threshold. */
    measured?: Measured | null;
}

export interface Measured {
    status: string;
    n: number;
    too_few: boolean;
    median_seconds: number;
    p85_seconds: number;
}

/** A span in the coarsest whole unit: "45 s", "12 min", "3 h", "2 d". */
export function spanWords(seconds: number): string {
    if (seconds < 60) return `${Math.round(seconds)} s`;
    const minutes = Math.round(seconds / 60);
    if (minutes < 60) return `${minutes} min`;
    const hours = Math.round(minutes / 60);
    return hours < 48 ? `${hours} h` : `${Math.round(hours / 24)} d`;
}

/** The measured stay in words: median and 85th percentile with the count, or "too few (n = 3)". */
export function measuredWords(m: Measured | null | undefined): string {
    if (!m) return 'not measured';
    if (m.too_few) return `too few (n = ${m.n})`;
    return `median ${spanWords(m.median_seconds)}, 85th ${spanWords(m.p85_seconds)} (n = ${m.n})`;
}

export interface ThresholdSection {
    items: Threshold[];
    problem: string;
}

/** A value in its unit, in words; an ageing threshold of 0 reads Off. */
export function valueWords(t: Pick<Threshold, 'unit' | 'off_allowed'>, value: number): string {
    if (t.unit === 'minutes') return t.off_allowed && value === 0 ? 'Off' : `${value} min`;
    if (t.unit === 'attempts') return `${value} attempts`;
    return `${value} × estimate`;
}

function hint(t: Threshold): string {
    if (t.unit === 'minutes') return t.off_allowed ? 'Whole minutes; 0 turns it off.' : 'Whole minutes, at least 1.';
    if (t.unit === 'attempts') return 'A whole number, at least 1.';
    return 'A number, at least 1.';
}

/** The thresholds with their value and default, each with its own form (07#3.6, O-13). */
export default function ThresholdTable({ thresholds }: { thresholds: ThresholdSection }) {
    if (thresholds.problem) {
        return (
            <p role="alert" className="panel rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm text-stuck">
                ⚠ {thresholds.problem}
            </p>
        );
    }
    if (thresholds.items.length === 0) {
        return (
            <p data-testid="empty" className="panel empty">
                No thresholds to show.
            </p>
        );
    }
    return (
        <div className="panel overflow-x-auto">
            <table className="rows">
                <caption className="sr-only">Slow and stuck thresholds</caption>
                <thead>
                    <tr>
                        <th scope="col">Threshold</th>
                        <th scope="col">Marks</th>
                        <th scope="col">Now</th>
                        <th scope="col">Default</th>
                        <th scope="col">Measured, last 30 days</th>
                        <th scope="col">Change</th>
                    </tr>
                </thead>
                <tbody>
                    {thresholds.items.map((t) => {
                        const id = t.key.replaceAll('.', '-');
                        return (
                            <tr key={t.key} data-testid="threshold-row">
                                <td className="font-medium">
                                    {t.label}
                                    <div className="key text-xs text-muted">{t.key}</div>
                                </td>
                                <td>
                                    {t.level === 'stuck' ? '■ stuck' : '▲ slow'} · {t.flag}
                                </td>
                                <td data-testid="threshold-value">
                                    <strong>{valueWords(t, t.value)}</strong>
                                </td>
                                <td className="text-muted">{valueWords(t, t.default)}</td>
                                <td data-testid="threshold-measured" className="text-sm">
                                    {measuredWords(t.measured)}
                                    {t.measured && <div className="text-xs text-muted">in {t.measured.status}</div>}
                                </td>
                                <td>
                                    <Form
                                        action="/settings"
                                        method="post"
                                        resetOnSuccess
                                        options={{ preserveScroll: true }}
                                        className="flex flex-wrap items-end gap-2 text-sm"
                                    >
                                        {({ processing }) => (
                                            <>
                                                <input type="hidden" name="key" value={t.key} />
                                                <label htmlFor={`value-${id}`} className="flex flex-col">
                                                    New value ({t.unit})
                                                    <input
                                                        id={`value-${id}`}
                                                        name="value"
                                                        inputMode={t.unit === 'factor' ? 'decimal' : 'numeric'}
                                                        required
                                                        aria-describedby={`hint-${id}`}
                                                        className="field w-24"
                                                    />
                                                </label>
                                                <label htmlFor={`reason-${id}`} className="flex flex-col">
                                                    Reason
                                                    <input
                                                        id={`reason-${id}`}
                                                        name="reason"
                                                        required
                                                        className="field"
                                                    />
                                                </label>
                                                <button type="submit" disabled={processing} className="btn btn-primary">
                                                    Save {t.label}
                                                </button>
                                                <span id={`hint-${id}`} className="w-full text-xs text-muted">
                                                    {hint(t)}
                                                </span>
                                            </>
                                        )}
                                    </Form>
                                </td>
                            </tr>
                        );
                    })}
                </tbody>
            </table>
        </div>
    );
}
