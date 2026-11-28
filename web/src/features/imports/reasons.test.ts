import { describe, expect, it } from 'vitest';
import { createTranslator } from '@/shared/i18n/translate';
import { makeBatch } from '@/tests/importsFixtures';
import { batchReason, mappingNotes, readPathNote } from './reasons';

const t = createTranslator('en', 'en-IN');
const hi = createTranslator('hi', 'hi-IN');

/** A statement PDF read from its text layer, with the parser's notes as the server sends them. */
function pdfBatch(codes: string[], params: Record<string, string> = {}) {
  return makeBatch({
    source_format: 'pdf',
    parser_version: 'pdf-text-1',
    mapping_notes: codes.map((code) => `English for ${code}.`),
    mapping_note_codes: codes as ReturnType<typeof makeBatch>['mapping_note_codes'],
    mapping_note_params: params,
  });
}

describe('PDF import reasons', () => {
  it('explains each way reading a PDF can fail, in both languages', () => {
    const codes = [
      'pdf_no_text_layer',
      'pdf_encrypted',
      'pdf_table_not_found',
      'pdf_too_many_pages',
      'pdf_needs_ai',
      'pdf_unreadable',
    ];
    const english = codes.map((code) =>
      batchReason({ error_code: code, error_message: 'server words' }, t),
    );
    expect(english[0]).toMatch(/no text layer.*scanned.*net banking/);
    expect(english[1]).toMatch(/password-protected/);
    expect(english[2]).toMatch(/column headings/);
    expect(english[3]).toMatch(/too many pages/);
    expect(english[4]).toMatch(/AI reading is off/);
    expect(english[5]).toMatch(/couldn’t be read reliably/);
    for (const code of codes) {
      const text = batchReason({ error_code: code, error_message: 'server words' }, hi);
      expect(text).not.toBe('server words');
      expect(text).toMatch(/PDF/);
    }
  });

  it('localizes the text-layer notes, with the joined-lines count', () => {
    const batch = pdfBatch(
      [
        'pdf_text_layer',
        'pdf_table_detected_by_header',
        'pdf_rows_joined',
        'pdf_balance_column_used_for_sign',
        'pdf_credit_suffix_used_for_sign',
      ],
      { header_page: '1', joined_lines: '6', unsigned_rows: '0' },
    );
    expect(mappingNotes(batch, t)).toEqual([
      'Read from the text in the PDF itself, without AI. Check every date and amount before confirming.',
      'The transaction table was recognised by its column headings.',
      '6 wrapped lines were joined onto the rows above; check long descriptions.',
      'Amounts carry no Dr/Cr marks, so money out was worked out from the running balance. Check rows the balance couldn’t confirm.',
      'Amounts marked Cr were treated as money in and all other amounts as money out.',
    ]);
    expect(mappingNotes(pdfBatch(['pdf_rows_joined'], { joined_lines: '1' }), t)[0]).toBe(
      '1 wrapped line was joined onto the row above; check long descriptions.',
    );
    // Without the count the server's own words stay.
    expect(mappingNotes(pdfBatch(['pdf_rows_joined']), t)).toEqual([
      'English for pdf_rows_joined.',
    ]);
    for (const note of mappingNotes(batch, hi)) {
      expect(note).not.toMatch(/^English for/);
    }
  });

  it('says which path read a PDF, and nothing for other formats', () => {
    expect(readPathNote(pdfBatch(['pdf_text_layer', 'pdf_rows_joined']), t)).toBe(
      'Read from the PDF’s text, without AI.',
    );
    expect(readPathNote(pdfBatch(['pdf_read_by_ai']), t)).toBe(
      'Read from the PDF by AI, as you allowed.',
    );
    expect(mappingNotes(pdfBatch(['pdf_read_by_ai']), t)[0]).toMatch(/Read by AI/);
    expect(readPathNote(pdfBatch([]), t)).toBeNull();
    expect(readPathNote(makeBatch({ mapping_note_codes: ['pdf_text_layer'] }), t)).toBeNull();
    expect(readPathNote(pdfBatch(['pdf_text_layer']), hi)).toMatch(/AI/);
  });
});
