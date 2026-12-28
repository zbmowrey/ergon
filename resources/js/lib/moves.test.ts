import { describe, expect, it } from 'vite-plus/test';

import { asks, canDrop, dropPlace, moveWord, stepPlace } from './moves';

const targets = { inbox: ['ready', 'blocked', 'dropped'], done: ['inbox'] };

describe('moves', () => {
    it('lets a card drop on its own column and on the targets the server names', () => {
        expect(canDrop(targets, 'inbox', 'inbox')).toBe(true);
        expect(canDrop(targets, 'inbox', 'ready')).toBe(true);
        expect(canDrop(targets, 'inbox', 'done')).toBe(false);
        expect(canDrop(targets, 'claimed', 'in_progress')).toBe(false);
    });

    it('asks for a reason or a resolution only where 9.3 says so', () => {
        expect(asks('inbox', 'ready')).toBe('nothing');
        expect(asks('in_review', 'done')).toBe('nothing');
        expect(asks('ready', 'dropped')).toBe('drop');
        expect(asks('ready', 'blocked')).toBe('reason');
        expect(asks('done', 'inbox')).toBe('reason');
        expect(asks('in_progress', 'ready')).toBe('reason');
        expect(asks('in_review', 'ready')).toBe('reason');
        expect(asks('ready', 'inbox')).toBe('nothing');
    });

    it('names each move as its operation', () => {
        expect(moveWord('inbox', 'ready')).toBe('Ready');
        expect(moveWord('done', 'inbox')).toBe('Reopen');
        expect(moveWord('blocked', 'inbox')).toBe('Unblock');
        expect(moveWord('in_review', 'ready')).toBe('Request changes');
        expect(moveWord('claimed', 'ready')).toBe('Release (take back)');
        expect(canDrop({ needs_owner: ['dropped'] }, 'needs_owner', 'ready')).toBe(false);
    });

    it('steps a card one place up or down, and not past either end', () => {
        const keys = ['E-1', 'E-2', 'E-3'];
        expect(stepPlace(keys, 'E-2', 'up')).toEqual({ before: 'E-1' });
        expect(stepPlace(keys, 'E-2', 'down')).toEqual({ after: 'E-3' });
        expect(stepPlace(keys, 'E-1', 'up')).toBeNull();
        expect(stepPlace(keys, 'E-3', 'down')).toBeNull();
    });

    it('O16_AC2 drops by its neighbours: before the card under it, or after the last card on the column', () => {
        const keys = ['E-1', 'E-2', 'E-3'];
        expect(dropPlace(keys, 'E-3', 'E-1')).toEqual({ before: 'E-1' });
        expect(dropPlace(keys, 'E-1', null)).toEqual({ after: 'E-3' });
        expect(dropPlace(keys, 'E-1', 'E-1')).toBeNull();
        expect(dropPlace(['E-1'], 'E-1', null)).toBeNull();
    });
});
