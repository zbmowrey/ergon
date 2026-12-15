import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import { Card } from './BoardView';

const at = new Date('2026-12-15T12:00:00Z');
const row = {
    id: 'a',
    key: 'E-1',
    title: 'First',
    status: 'inbox',
    priority: 'high',
    lane: 'opus',
    status_changed_at: '2026-12-15T11:00:00Z',
};

describe('Board cards', () => {
    it('O06_AC3 a card changed by a live refresh is highlighted briefly, as a List row is', () => {
        const card = (fresh: boolean) =>
            renderToStaticMarkup(
                <Card
                    card={row}
                    now={at}
                    targets={[]}
                    asking={null}
                    fresh={fresh}
                    onDragStart={() => undefined}
                    onDragEnd={() => undefined}
                    onDropOnto={() => undefined}
                    onStep={() => undefined}
                    onMove={() => undefined}
                    onClose={() => undefined}
                />,
            );
        expect(card(true)).toContain('card-flash');
        expect(card(true)).toContain('data-fresh="true"');
        expect(card(false)).not.toContain('card-flash');
    });
});
