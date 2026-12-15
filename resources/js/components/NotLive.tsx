/** The not-live banner (06#6.5, LV-5): words and a mark, not colour alone, and when the page last updated. */
export default function NotLive({ updatedAt }: { updatedAt?: Date }) {
    return (
        <p role="alert" data-testid="not-live" className="border-b border-amber-300 bg-amber-50 px-6 py-2 text-sm">
            <span aria-hidden="true">⚠ </span>
            <strong>Not live.</strong> The page still refreshes every 30 seconds; reload for the latest.
            {updatedAt && ` Last update ${updatedAt.toLocaleTimeString()}.`}
        </p>
    );
}
