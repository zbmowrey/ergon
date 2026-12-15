import { describe, expect, it } from 'vite-plus/test';

import { closesOnEscape, closeTarget, keepLast } from './close';

describe('closing the task page', () => {
    it('O03_AC5 Escape closes the page, except inside a field', () => {
        expect(closesOnEscape('Escape', 'BODY')).toBe(true);
        expect(closesOnEscape('Escape', 'textarea')).toBe(false);
        expect(closesOnEscape('Escape', 'INPUT')).toBe(false);
        expect(closesOnEscape('Enter', 'BODY')).toBe(false);
    });

    it('O03_AC5 goes back to the view it came from, or to the List when opened directly', () => {
        expect(closeTarget('https://ergon.example/board?by=lane', 'https://ergon.example', 3)).toBe('back');
        expect(closeTarget('', 'https://ergon.example', 1)).toBe('/tasks');
        expect(closeTarget('https://elsewhere.example/x', 'https://ergon.example', 4)).toBe('/tasks');
    });
});

interface P {
    requested: string;
    task: { key: string } | null;
    missing: { closest: string[] } | null;
}

describe('keepLast', () => {
    const shown: P = { requested: 'E-1', task: { key: 'E-1' }, missing: null };
    it('O03_AC4 a task deleted while open keeps its last view, marked gone', () => {
        const gone: P = { requested: 'E-1', task: null, missing: { closest: [] } };
        expect(keepLast(shown, gone)).toEqual({ props: shown, gone: true });
    });

    it('a new read, or another task, is shown as it is', () => {
        const other: P = { requested: 'E-2', task: null, missing: { closest: [] } };
        expect(keepLast(shown, other)).toEqual({ props: other, gone: false });
        expect(keepLast(null, shown)).toEqual({ props: shown, gone: false });
    });
});
