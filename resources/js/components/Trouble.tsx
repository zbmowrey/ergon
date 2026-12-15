import { type Trouble as T, retryWord, troubleWords } from '../lib/trouble';

/** The banner of a page that is not current (W5-17): what went wrong, since when, and Retry or Reload. */
export default function Trouble({ trouble, currentAt, onRetry }: { trouble: T; currentAt: Date; onRetry: () => void }) {
    return (
        <p
            role="alert"
            data-testid="trouble"
            data-kind={trouble.kind}
            className="flex flex-wrap items-center gap-3 border-b border-stuck-line bg-stuck-bg px-4 py-2 text-sm text-ink"
        >
            <span>
                <span aria-hidden="true">⚠ </span>
                <strong>Not current.</strong> {troubleWords(trouble, currentAt)}
            </span>
            <button type="button" className="btn btn-small" onClick={onRetry} data-testid="retry">
                {retryWord(trouble)}
            </button>
        </p>
    );
}
