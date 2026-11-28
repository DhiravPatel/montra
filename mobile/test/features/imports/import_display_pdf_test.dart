import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations_en.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations_hi.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/imports/domain/import_display.dart';

import '../../helpers/imports_fakes.dart';

/// PDF statements read from their text layer: the batch's reasons, notes
/// and the line saying which path read the file, in both languages.
void main() {
  final AppLocalizations en = AppLocalizationsEn();
  final AppLocalizations hi = AppLocalizationsHi();

  ImportBatchDto pdfBatch({
    List<String> codes = const <String>[],
    Map<String, String> params = const <String, String>{},
    String status = 'preview_ready',
    String? errorCode,
  }) => ImportBatchDto.fromJson(<String, Object?>{
    ...importBatch(
      status: status,
      errorCode: errorCode,
      errorMessage: errorCode == null ? null : 'server words',
      notes: <String>[for (final String c in codes) 'English for $c.'],
      noteCodes: codes,
      noteParams: params,
      withTotals: false,
    ).toJson(),
    'source_format': 'pdf',
    'parser_version': 'pdf-text-1',
  });

  test('each way reading a PDF can fail has its own words', () {
    const Map<String, String> expectEn = <String, String>{
      'pdf_no_text_layer': 'scanned image',
      'pdf_encrypted': 'password-protected',
      'pdf_table_not_found': 'column headings',
      'pdf_too_many_pages': 'too many pages',
      'pdf_needs_ai': 'AI reading is off',
      'pdf_unreadable': "couldn't be read reliably",
    };
    for (final MapEntry<String, String> e in expectEn.entries) {
      final ImportBatchDto b = pdfBatch(status: 'failed', errorCode: e.key);
      expect(importErrorText(en, b), contains(e.value), reason: e.key);
      expect(importErrorText(hi, b), isNot('server words'), reason: e.key);
      expect(importErrorText(hi, b), contains('PDF'), reason: e.key);
    }
  });

  test('text-layer notes are localized, with the joined-lines count', () {
    final ImportBatchDto b = pdfBatch(
      codes: const <String>[
        'pdf_text_layer',
        'pdf_table_detected_by_header',
        'pdf_rows_joined',
        'pdf_balance_column_used_for_sign',
        'pdf_credit_suffix_used_for_sign',
      ],
      params: const <String, String>{
        'header_page': '1',
        'joined_lines': '6',
        'unsigned_rows': '0',
      },
    );
    final List<String> notes = importMappingNotes(en, b);
    expect(notes, hasLength(5));
    expect(notes[0], contains('without AI'));
    expect(notes[1], contains('column headings'));
    expect(notes[2], startsWith('6 wrapped lines were joined'));
    expect(notes[3], contains('running balance'));
    expect(notes[4], contains('marked Cr'));
    expect(
      importMappingNotes(
        en,
        pdfBatch(
          codes: const <String>['pdf_rows_joined'],
          params: const <String, String>{'joined_lines': '1'},
        ),
      ).single,
      startsWith('1 wrapped line was joined'),
    );
    // Without the count the server's English note stays.
    expect(
      importMappingNotes(
        en,
        pdfBatch(codes: const <String>['pdf_rows_joined']),
      ),
      <String>['English for pdf_rows_joined.'],
    );
    for (final String n in importMappingNotes(hi, b)) {
      expect(n, isNot(startsWith('English for')));
    }
  });

  test('says which path read a PDF, and nothing for other formats', () {
    expect(
      importReadPathText(
        en,
        pdfBatch(codes: const <String>['pdf_text_layer', 'pdf_rows_joined']),
      ),
      "Read from the PDF's text, without AI.",
    );
    expect(
      importReadPathText(en, pdfBatch(codes: const <String>['pdf_read_by_ai'])),
      'Read from the PDF by AI, as you allowed.',
    );
    expect(importReadPathText(en, pdfBatch()), isNull);
    expect(
      importReadPathText(
        en,
        importBatch(noteCodes: const <String>['pdf_text_layer']),
      ),
      isNull,
    );
    expect(
      importReadPathText(hi, pdfBatch(codes: const <String>['pdf_text_layer'])),
      contains('AI'),
    );
  });
}
