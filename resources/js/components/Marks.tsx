import { holdWords } from '../lib/lease';
import { statusLabel } from '../lib/statuses';

/** A status as every view shows it: a colour square beside the word and its reason, never colour alone (V-6). */
export function StatusMark({ status, reason }: { status: string; reason?: string | null }) {
    return (
        <span className={'st st-' + status}>
            <i aria-hidden="true" />
            {statusLabel(status)}
            {reason ? ` · ${reason}` : ''}
        </span>
    );
}

/** A priority in its word; urgent and high stand out, low steps back. */
export function PriorityMark({ priority }: { priority: string }) {
    return <span className={'pr-' + priority}>{priority}</span>;
}

/** Who holds a task and how the lease reads, tinted by the lease state; nothing when nobody holds it. */
export function HoldMark({ holder, state }: { holder?: string | null; state?: string | null }) {
    const words = holdWords(holder, state);
    return words ? <span className={'ls-' + (state ?? 'none')}>{words}</span> : null;
}
