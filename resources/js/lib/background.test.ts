import { router } from '@inertiajs/react';
import { afterEach, describe, expect, it, vi } from 'vite-plus/test';

import { reload } from './background';
import { reloadView } from './live';

afterEach(() => vi.restoreAllMocks());

describe('reload', () => {
    it('O15_AC3 marks every live reload, so it cannot use up a refusal meant for a form', () => {
        const sent = vi.spyOn(router, 'reload').mockImplementation(() => undefined);
        reload();
        reload({ only: ['page'], headers: { 'X-Other': 'kept' } });
        reloadView();
        expect(sent.mock.calls.map(([o]) => o)).toEqual([
            { preserveErrors: true, headers: { 'X-Ergon-Background': '1' } },
            {
                preserveErrors: true,
                only: ['page'],
                headers: { 'X-Other': 'kept', 'X-Ergon-Background': '1' },
            },
            { preserveErrors: true, headers: { 'X-Ergon-Background': '1' } },
        ]);
    });
});
