import { Fragment } from 'react';
import { vars } from './motion';

/** Sentence boundaries in English (". ") and Hindi ("। "). */
const SENTENCE = /(?<=[.!?।])\s+/u;

/**
 * Splits a paragraph into sentences that rise one after another inside
 * masked wrappers (a line-by-line reveal: transform and opacity only).
 * Each sentence stays a block of normal text for assistive technology.
 */
export function Lines({ text, from = 0 }: { text: string; from?: number }) {
  const lines = text.split(SENTENCE).filter((line) => line.length > 0);
  return (
    <>
      {lines.map((line, index) => (
        <Fragment key={index}>
          <span className="ld-line">
            <span className="ld-line-in" style={vars({ '--i': from + index })}>
              {line}
            </span>
          </span>
        </Fragment>
      ))}
    </>
  );
}
