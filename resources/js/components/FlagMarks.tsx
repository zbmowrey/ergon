import { type Flag, levelMark, marked } from '../lib/flags';

/** A task's stuck and slow markers (O-08, O-09): a shape and a word beside the colour, and the
 * flag's sentence on hover and to a screen reader. With `detail` the sentence is on the page. */
export default function FlagMarks({ flags, detail = false }: { flags?: Flag[] | null; detail?: boolean }) {
    const list = marked(flags);
    if (list.length === 0) return null;
    return (
        <span className={detail ? 'flex flex-col gap-1' : 'inline-flex flex-wrap gap-1'} data-testid="flags">
            {list.map((f) => {
                const { glyph, word } = levelMark(f.level);
                return (
                    <span key={f.code} className={'fl fl-' + f.level} title={f.message} data-testid="flag">
                        <span aria-hidden="true">{glyph}</span> {word}
                        {detail ? <> · {f.message}</> : <span className="sr-only"> · {f.message}</span>}
                    </span>
                );
            })}
        </span>
    );
}
