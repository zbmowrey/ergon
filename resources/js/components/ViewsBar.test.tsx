import { router } from '@inertiajs/react';
import { afterEach, describe, expect, it, vi } from 'vite-plus/test';

import { postView } from './ViewsBar';

afterEach(() => vi.restoreAllMocks());

describe('postView', () => {
    it('SV1 keeps the refusal of the post itself until a later post is taken', () => {
        const sent = vi.spyOn(router, 'post').mockImplementation(() => undefined);
        let shown: Record<string, string> = {};
        postView('/views', { name: 'Mine' }, (r) => (shown = r));
        const options = sent.mock.calls[0]?.[2];
        options?.onError?.({ name: 'taken' });
        expect(shown).toEqual({ name: 'taken' });
        options?.onSuccess?.({} as never);
        expect(shown).toEqual({});
    });
});
