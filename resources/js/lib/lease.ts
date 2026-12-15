/** An attempt's lease state in words (02#15, CL-8: the server reads it at the clock). Words, not colour. */
export function leaseWords(state: string | null | undefined): string {
    switch (state) {
        case 'live':
            return 'lease live';
        case 'late':
            return 'heartbeat late';
        case 'expired':
            return 'lease expired';
        case 'stopped':
            return 'lease stopped';
        case 'none':
        case null:
        case undefined:
        case '':
            return 'no lease';
        default:
            return state;
    }
}

/** Who holds a task and how the lease reads, for a row or a card; '' when nobody holds it. */
export function holdWords(holder: string | null | undefined, state: string | null | undefined): string {
    if (!holder) return '';
    return holder + ' · ' + leaseWords(state);
}

/** A time as the page shows it: YYYY-MM-DD HH:MM UTC, '' when there is none. */
export function at(iso: string | null | undefined): string {
    if (!iso) return '';
    return iso.slice(0, 16).replace('T', ' ') + ' UTC';
}
