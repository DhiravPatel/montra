import { Fragment } from 'react';
import { vars } from './motion';

/**
 * Splits a headline into words that rise in one after another when the
 * stage enters (translate inside an overflow-clipped wrapper: transform
 * and opacity only). Spaces stay as text so the sentence reads normally.
 */
export function Words({ text, from = 0 }: { text: string; from?: number }) {
  const words = text.split(' ');
  return (
    <>
      {words.map((word, index) => (
        <Fragment key={index}>
          <span className="ld-w">
            <span className="ld-w-in" style={vars({ '--i': from + index })}>
              {word}
            </span>
          </span>
          {index < words.length - 1 ? ' ' : null}
        </Fragment>
      ))}
    </>
  );
}
