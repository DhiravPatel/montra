import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/features/dashboard/domain/widget_info.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';
import 'package:montra_mobile/features/notifications/domain/notification_display.dart';
import 'package:montra_mobile/features/search/domain/search_display.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_codes.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_display.dart';

import 'tax_saver_fixtures.dart';

/// Tax Saver domain: every coded error has its own words in English and
/// Hindi, the disclaimer is localized from its code and FY, category and
/// source labels never invent a section, the bar never goes past the
/// limit, and the shared sites (dashboard widget, search section,
/// notification category, deep link and upload purpose) know the feature.
void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  Detail detail(String code, [Map<String, String>? params, String? field]) =>
      Detail(code: code, message: 'server text', params: params, field: field);

  test('every Tax Saver detail code has a localized message in en and hi', () {
    for (final String code in taxDetailCodes) {
      for (final AppLocalizations l in <AppLocalizations>[en, hi]) {
        final String text = taxDetailText(l, detail(code));
        expect(text, isNotEmpty, reason: code);
        expect(text, isNot('server text'), reason: '$code (${l.localeName})');
      }
    }
  });

  test('coded errors use their params', () {
    expect(
      taxDetailText(
        en,
        detail('date_outside_year', <String, String>{
          'from': '2026-04-01',
          'to': '2027-03-31',
        }),
      ),
      'Choose a date from 2026-04-01 to 2027-03-31.',
    );
    expect(
      taxDetailText(
        en,
        detail('record_limit_reached', <String, String>{
          'resource': 'tax_saver_proofs',
          'limit': '10',
        }),
      ),
      'An entry can have up to 10 proofs.',
    );
    expect(
      taxDetailText(
        en,
        detail('transaction_not_usable', <String, String>{
          'reason': 'direction',
        }),
      ),
      contains('savings interest'),
    );
    // The shared error text knows the Tax Saver's own codes too.
    expect(
      detailMessage(en, detail('tax_year_locked')),
      'This financial year is locked. Unlock it to change its entries.',
    );
  });

  test('masked_only and contains_secret land on their fields', () {
    const ApiException e = ApiException(
      kind: ApiErrorKind.server,
      code: ErrorObjectCode.validationError,
      statusCode: 422,
      details: <Detail>[
        Detail(
          field: 'body.reference_last4',
          code: 'masked_only',
          message: 'x',
        ),
        Detail(field: 'body.notes', code: 'contains_secret', message: 'x'),
      ],
    );
    for (final AppLocalizations l in <AppLocalizations>[en, hi]) {
      final ServerFormErrors f = taxFormErrors(
        l,
        e,
        fieldMap: const <String, String>{
          'reference_last4': 'reference',
          'notes': 'notes',
        },
      );
      expect(f['reference'], l.taxErrMaskedOnly);
      expect(f['notes'], l.taxErrContainsSecret);
      expect(f.general, isNull);
    }
  });

  test('a version conflict says the latest version was loaded', () {
    const ApiException conflict = ApiException(
      kind: ApiErrorKind.server,
      code: ErrorObjectCode.versionConflict,
      statusCode: 409,
    );
    expect(isTaxVersionConflict(conflict), isTrue);
    expect(taxError(en, conflict), en.versionConflictReloaded);
  });

  test('the disclaimer is localized from its code and the FY', () {
    final TaxLimitsInfo limits = TaxLimitsInfo.fromJson(limitsJson());
    expect(
      taxDisclaimer(en, limits),
      'Limits for FY 2026-27 as recorded by Montra. These deductions apply '
      'only under the old tax regime. Check with a tax professional.',
    );
    expect(taxDisclaimer(hi, limits), contains('2026-27'));
    expect(taxDisclaimer(hi, limits), isNot(limits.disclaimer));
    // An unknown code shows the server's text rather than nothing.
    final TaxLimitsInfo unknown = TaxLimitsInfo.fromJson(<String, Object?>{
      ...limitsJson(),
      'disclaimer_code': 'something_new',
    });
    expect(taxDisclaimer(hi, unknown), unknown.disclaimer);
  });

  test('the ELSS caveat has words in en and hi', () {
    for (final AppLocalizations l in <AppLocalizations>[en, hi]) {
      expect(l.taxSourceHintElss, contains('ELSS'));
      expect(l.taxSourceMutualFund, isNotEmpty);
    }
    final TaxSource s = TaxSource.fromJson(elssSourceJson());
    expect(s.hint, TaxSourceHint.confirmOnlyIfElss);
  });

  test('financial years', () {
    expect(taxFyOf(2026), '2026-27');
    expect(taxFyOf(2099), '2099-00');
    expect(taxYearStart(2026), DateTime(2026, 4));
    expect(taxYearEnd(2026), DateTime(2027, 3, 31));
  });

  test('the bar never goes past the limit; tracked categories have none', () {
    final TaxCategoryRow over = TaxCategoryRow.fromJson(
      categoryJson(
        limit: '50000.00',
        total: '65000.00',
        counted: '50000.00',
        excess: '15000.00',
        remaining: '0.00',
      ),
    );
    expect(taxBarFraction(over), 1);
    expect(taxPositive(over.excess), isTrue);
    final TaxCategoryRow half = TaxCategoryRow.fromJson(
      categoryJson(limit: '100.00', counted: '50.00'),
    );
    expect(taxBarFraction(half), 0.5);
    final TaxCategoryRow tracked = TaxCategoryRow.fromJson(
      categoryJson(category: 'rent_paid', limit: null, remaining: null),
    );
    expect(taxBarFraction(tracked), isNull);
  });

  test('every category, source detail and part has words in en and hi', () {
    for (final AppLocalizations l in <AppLocalizations>[en, hi]) {
      for (final String c in taxCategories) {
        expect(taxCategoryLabel(l, c), isNot(l.taxCatUnknown), reason: c);
      }
      for (final TaxSourceDetail d in TaxSourceDetail.values) {
        expect(taxSourceDetailLabel(l, d), isNotEmpty);
      }
      for (final TaxSourceLinePart p in TaxSourceLinePart.values) {
        expect(taxSourcePartLabel(l, p), isNotEmpty);
      }
    }
    // The contract's category enum matches the client's list.
    expect(<String>[
      for (final TaxEntryInputCategory c in TaxEntryInputCategory.values)
        if (c != TaxEntryInputCategory.unrecognized) c.json,
    ], taxCategories);
  });

  test('shared sites know the Tax Saver', () {
    expect(DashboardWidgetKind.of('tax_saver'), DashboardWidgetKind.taxSaver);
    expect(widgetTitle(en, DashboardWidgetKind.taxSaver), 'Tax Saver');
    expect(widgetDescription(hi, DashboardWidgetKind.taxSaver), isNotEmpty);
    expect(SearchSection.taxEntries.wire, 'tax_entries');
    expect(
      searchSectionLabel(en, SearchSection.taxEntries),
      'Tax Saver entries',
    );
    expect(notificationCategories, contains('tax_saver'));
    expect(notificationCategoryLabel(hi, 'tax_saver'), 'टैक्स सेवर');
    expect(appRouteForDeepLink('/tax-saver'), AppRoutes.taxSaver);
    expect(
      appRouteForDeepLink('/tax-saver/entries/e-1'),
      AppRoutes.taxSaverEntry('e-1'),
    );
    expect(
      appRouteForDeepLink('/tax-saver/years/2025'),
      AppRoutes.taxSaverYear(2025),
    );
    const UploadPurpose p = UploadPurpose.taxProof;
    expect(p.wire, 'tax_proof');
    expect(UploadIntentInputPurpose.fromJson(p.wire).json, p.wire);
    expect(p.maxBytes, 15 * 1024 * 1024);
    expect(
      p.kinds,
      containsAll(<FileKind>[
        FileKind.jpeg,
        FileKind.png,
        FileKind.webp,
        FileKind.heic,
        FileKind.pdf,
      ]),
    );
    expect(p.kinds, isNot(contains(FileKind.csv)));
  });

  test('a search hit names its category and year, and a removed entry', () {
    final TaxEntryHit hit = TaxEntryHit.fromJson(<String, Object?>{
      'id': 'e-1',
      'start_year': 2025,
      'category': 'donations',
      'description': 'Temple trust',
      'removed': true,
    });
    expect(taxEntryHitSubtitle(en, hit), 'Donations · FY 2025-26 · Removed');
  });

  test('every backend Tax Saver answer has its own words in en and hi', () {
    ApiException coded(String code, {ErrorObjectCode? as, int status = 422}) =>
        ApiException(
          kind: ApiErrorKind.server,
          code: as ?? ErrorObjectCode.domainRuleViolation,
          statusCode: status,
          message: 'English server text',
          details: <Detail>[detail(code)],
        );
    final List<ApiException> answers = <ApiException>[
      // Every apperr code in backend/internal/taxsaver.
      for (final String code in <String>[
        'tax_year_locked',
        'tax_year_not_supported',
        'date_outside_year',
        'amount_exceeds_transaction',
        'transaction_not_usable',
        'currency_not_inr',
        'record_limit_reached',
        'proof_not_ready',
        'entry_removed',
        'unlock_not_confirmed',
        'tax_year_not_locked',
        'tax_year_empty',
        'tax_pack_no_proofs',
        'tax_pack_too_large',
        'tax_amount_too_large',
      ])
        coded(code),
      coded(
        'transaction_already_used',
        as: ErrorObjectCode.conflict,
        status: 409,
      ),
      coded(
        'proof_already_attached',
        as: ErrorObjectCode.conflict,
        status: 409,
      ),
      coded('contains_secret', as: ErrorObjectCode.validationError),
      coded('masked_only', as: ErrorObjectCode.validationError),
      const ApiException(
        kind: ApiErrorKind.server,
        code: ErrorObjectCode.storageUnavailable,
        statusCode: 503,
        message: 'English server text',
      ),
      const ApiException(
        kind: ApiErrorKind.server,
        code: ErrorObjectCode.gone,
        statusCode: 410,
        message: 'English server text',
      ),
      const ApiException(
        kind: ApiErrorKind.server,
        code: ErrorObjectCode.versionConflict,
        statusCode: 409,
        message: 'English server text',
      ),
    ];
    for (final ApiException e in answers) {
      final String label = '${e.code} ${e.details.firstOrNull?.code}';
      final String inEn = taxError(en, e);
      final String inHi = taxError(hi, e);
      expect(inEn, isNot('English server text'), reason: label);
      expect(inHi, isNot('English server text'), reason: label);
      expect(inHi, isNot(inEn), reason: label);
    }
    expect(
      taxError(en, answers[answers.length - 2]),
      'This document has expired. Create it again.',
    );
  });

  test('stale answers reload: version, lock, unlock and removal', () {
    ApiException rule(String code) => ApiException(
      kind: ApiErrorKind.server,
      code: ErrorObjectCode.domainRuleViolation,
      statusCode: 422,
      details: <Detail>[detail(code)],
    );
    expect(
      isTaxStale(
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.versionConflict,
          statusCode: 409,
        ),
      ),
      isTrue,
    );
    for (final String code in <String>[
      'tax_year_locked',
      'tax_year_not_locked',
      'entry_removed',
      'proof_already_attached',
    ]) {
      expect(isTaxStale(rule(code)), isTrue, reason: code);
    }
    expect(isTaxStale(rule('date_outside_year')), isFalse);
    expect(isTaxStale(StateError('x')), isFalse);
    expect(taxErrorCodeOf(rule('tax_year_empty')), 'tax_year_empty');
  });

  test('the Act is localized from its code; an unknown one is shown', () {
    final TaxLimitsInfo y2026 = TaxLimitsInfo.fromJson(limitsJson());
    expect(taxActLabel(en, y2026), 'Income-tax Act, 2025');
    expect(taxActLabel(hi, y2026), 'आयकर अधिनियम, 2025');
    final TaxLimitsInfo y2025 = TaxLimitsInfo.fromJson(
      limitsJson(startYear: 2025),
    );
    expect(taxActLabel(en, y2025), 'Income-tax Act, 1961');
    final TaxLimitsInfo unknown = TaxLimitsInfo.fromJson(<String, Object?>{
      ...limitsJson(),
      'act': 'income_tax_act_2040',
      'act_label': 'Some later Act',
    });
    expect(taxActLabel(hi, unknown), 'Some later Act');
  });

  test('Tax Saver strings: complete in Hindi, no section numbers, no '
      'advice', () {
    Map<String, Object?> arb(String lang) =>
        jsonDecode(File('lib/app/l10n/arb/app_$lang.arb').readAsStringSync())
            as Map<String, Object?>;
    final Map<String, Object?> enArb = arb('en');
    final Map<String, Object?> hiArb = arb('hi');
    final List<String> keys = enArb.keys
        .where((String k) => k.startsWith('tax') && !k.startsWith('@'))
        .toList();
    expect(keys, isNotEmpty);
    // The same in both languages only where the words are names or
    // numbers.
    const Set<String> sameInBoth = <String>{
      'taxExplainInputLine',
      'taxSourcePpf',
      'taxSourceElss',
      'taxSourceNps',
      'taxEligibility100',
      'taxEligibility50',
    };
    final RegExp section = RegExp(
      r'\b(80C|80CCD|80D|80E|80G|80TTA|80TTB|24\(b\)|HRA|section \d)',
      caseSensitive: false,
    );
    final RegExp advice = RegExp(
      r'(you should (invest|buy|choose)|better regime|tax payable|'
      r'tax saved|exemption of|qualifying amount:)',
      caseSensitive: false,
    );
    for (final String k in keys) {
      expect(hiArb[k], isA<String>(), reason: 'hi missing $k');
      if (!sameInBoth.contains(k)) {
        expect(hiArb[k], isNot(enArb[k]), reason: 'hi untranslated $k');
      }
      for (final Object? text in <Object?>[enArb[k], hiArb[k]]) {
        expect(section.hasMatch('$text'), isFalse, reason: '$k: $text');
        expect(advice.hasMatch('$text'), isFalse, reason: '$k: $text');
      }
    }
  });
}
