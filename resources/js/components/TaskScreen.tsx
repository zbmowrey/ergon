import type { TaskPageProps } from '../lib/task';
import type { Trouble as T } from '../lib/trouble';
import NotLive from './NotLive';
import TaskView from './TaskView';
import Trouble from './Trouble';

interface ScreenProps {
    props: TaskPageProps;
    /** The task was shown and is now gone (deleted, or not visible). */
    gone: boolean;
    /** When what is shown was read. */
    shownAt: Date;
    trouble: T | null;
    notLive: boolean;
    onRetry: () => void;
    onClose?: () => void;
}

/** The task page as it is drawn: a gone task or a failed read keeps what was shown, greyed and
 * marked not current, with Retry (O-03 criterion 4, O-04 criterion 6). */
export default function TaskScreen({ props, gone, shownAt, trouble, notLive, onRetry, onClose }: ScreenProps) {
    const stale = gone || notLive || trouble !== null;
    return (
        <>
            {gone && (
                <p
                    role="alert"
                    data-testid="gone"
                    className="border-b border-stuck-line bg-stuck-bg px-4 py-2 text-sm text-ink"
                >
                    <span aria-hidden="true">⚠ </span>
                    <strong>Not current.</strong> {props.requested} is no longer there (deleted, or not visible to you).
                    What you see is how it was at {shownAt.toLocaleTimeString()}.
                </p>
            )}
            {trouble && <Trouble trouble={trouble} currentAt={shownAt} onRetry={onRetry} />}
            {notLive && <NotLive updatedAt={shownAt} />}
            <div className={stale ? 'stale' : undefined} data-stale={stale ? 'true' : undefined}>
                <TaskView {...props} onClose={onClose} />
            </div>
        </>
    );
}
