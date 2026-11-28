import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/reimbursement_view.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/analytics/data/analytics_api.dart';
import 'package:montra_mobile/features/claims/data/claims_api.dart';
import 'package:montra_mobile/features/claims/domain/claims_codes.dart';
import 'package:montra_mobile/features/claims/domain/claims_display.dart';
import 'package:montra_mobile/features/claims/presentation/claim_detail_screen.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/insights_fakes.dart';
import '../../helpers/router_app.dart';

/// Reimbursement Claims review: every backend code reads in the claims
/// words (claim_linked app wide), a missing optional contract value never
/// shows a wrong figure, and the builder sends one rate per currency and
/// the date range.
class _MockClaimsApi extends Mock implements ClaimsApi {}

void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
    registerInsightsFallbacks();
  });

  Detail detail(String code, [Map<String, String>? params]) =>
      Detail(code: code, message: 'server text', params: params);

  ApiException rule(Detail d) => ApiException(
    kind: ApiErrorKind.server,
    statusCode: 422,
    code: ErrorObjectCode.domainRuleViolation,
    message: 'rule',
    details: <Detail>[d],
  );

  Money money(String amount, int minor, [String currency = 'INR']) =>
      Money(amount: amount, amountMinor: minor, currency: currency);

  group('error codes', () {
    test('every backend claims code has its own en and hi words', () {
      for (final String code in <String>[
        ...claimGlobalDetailCodes,
        ...claimSharedDetailCodes,
      ]) {
        for (final AppLocalizations l in <AppLocalizations>[en, hi]) {
          final String? text = claimDetailMessage(l, detail(code));
          expect(text, isNotNull, reason: code);
          expect(text, isNot('server text'), reason: code);
        }
      }
      for (final String code in <String>[
        'claim_linked',
        'expense_in_claim',
        'not_reimbursable',
        'payer_mismatch',
        'fx_rate_required',
        'approved_above_claimed',
        'claim_not_fully_paid',
        'claim_has_payments',
        'claim_has_items',
        'claim_empty',
        'claim_nothing_to_add',
        'claim_too_many_items',
        'claim_overpaid',
      ]) {
        expect(claimGlobalDetailCodes, contains(code));
      }
    });

    test('claim_linked is localized app wide (transaction screens)', () {
      expect(
        describeError(
          en,
          rule(detail('claim_linked', <String, String>{'link': 'payment'})),
        ),
        en.claimsErrLinkedPayment,
      );
      expect(
        describeError(
          hi,
          rule(detail('claim_linked', <String, String>{'link': 'item'})),
        ),
        hi.claimsErrLinkedItem,
      );
    });

    test('codes shared with Things I Own keep their words elsewhere', () {
      final ApiException e = rule(detail('claim_pack_too_large'));
      expect(claimsError(en, e), en.claimsErrPackTooLarge);
      expect(describeError(en, e), isNot(en.claimsErrPackTooLarge));
      expect(
        claimGlobalDetailMessage(en, detail('record_limit_reached')),
        isNull,
      );
    });

    test('amounts, currencies and limits from params are shown', () {
      final String overpaid = claimsError(
        en,
        rule(
          detail('claim_overpaid', <String, String>{
            'outstanding': '1250.00',
            'currency': 'INR',
          }),
        ),
      );
      expect(overpaid, contains('1,250.00'));
      expect(
        claimsError(
          en,
          rule(detail('fx_rate_required', <String, String>{'currency': 'USD'})),
        ),
        en.claimsErrFxRateFor('USD'),
      );
      expect(
        claimsError(
          en,
          rule(
            detail('approved_above_claimed', <String, String>{
              'max': '99.50',
              'currency': 'USD',
            }),
          ),
        ),
        contains('99.50'),
      );
      expect(
        claimsError(en, rule(detail('claim_overpaid'))),
        en.claimsErrOverpaid,
      );
      expect(
        claimsError(
          en,
          rule(detail('claim_too_many_items', <String, String>{'max': '500'})),
        ),
        en.claimsErrTooManyItems('500'),
      );
    });

    test('a version conflict says the claim was reloaded', () {
      const ApiException conflict = ApiException(
        kind: ApiErrorKind.server,
        statusCode: 409,
        code: ErrorObjectCode.versionConflict,
        message: 'conflict',
      );
      expect(claimsError(en, conflict), en.versionConflictReloaded);
      expect(isClaimNotFound(conflict), isFalse);
      expect(
        isClaimNotFound(
          const ApiException(
            kind: ApiErrorKind.server,
            statusCode: 404,
            code: ErrorObjectCode.notFound,
            message: 'nf',
          ),
        ),
        isTrue,
      );
    });
  });

  group('missing optional contract values', () {
    String fmt(Money m) => '${m.amount} ${m.currency}';

    test('no reimbursement view: nothing is said (never "net")', () {
      expect(
        reimbursementViewNote(
          en,
          view: null,
          reimbursed: money('500.00', 50000),
          format: fmt,
        ),
        isNull,
      );
      expect(
        reimbursementViewNote(en, view: '', reimbursed: null, format: fmt),
        isNull,
      );
    });

    test('net view with and without (or zero) claims_reimbursed', () {
      expect(
        reimbursementViewNote(
          en,
          view: 'net',
          reimbursed: money('500.00', 50000),
          format: fmt,
        ),
        en.claimsViewNetAmount('500.00 INR'),
      );
      expect(
        reimbursementViewNote(en, view: 'net', reimbursed: null, format: fmt),
        en.claimsViewNet,
      );
      expect(
        reimbursementViewNote(
          hi,
          view: 'net',
          reimbursed: money('0.00', 0),
          format: fmt,
        ),
        hi.claimsViewNet,
      );
    });

    test('gross view says it is included', () {
      expect(
        reimbursementViewNote(
          en,
          view: 'gross',
          reimbursed: money('500.00', 50000),
          format: fmt,
        ),
        en.claimsViewGross,
      );
    });

    test('owed by employers: hidden when missing or zero', () {
      expect(owedByEmployersShown(null), isNull);
      expect(owedByEmployersShown(money('0.00', 0)), isNull);
      expect(owedByEmployersShown(money('10.00', 1000))?.amount, '10.00');
    });

    testWidgets('net worth shows the owed-by-employers row only when sent', (
      WidgetTester tester,
    ) async {
      final MockAnalyticsApi api = MockAnalyticsApi();
      Map<String, Object?> recorded(String currency, {String? owed}) =>
          <String, Object?>{
            'currency': currency,
            'owed_to_me': moneyJson('0.00', currency: currency),
            'i_owe': moneyJson('0.00', currency: currency),
            'net_worth_with_recorded': moneyJson('100.00', currency: currency),
            if (owed != null)
              'owed_by_employers': moneyJson(owed, currency: currency),
          };
      when(() => api.accounts(overviewOnly: any(named: 'overviewOnly')))
          .thenAnswer(
            (_) async => AccountsReport.fromJson(<String, Object?>{
              ...accountsReport().toJson(),
              'recorded': <Object?>[
                recorded('INR'),
                recorded('USD', owed: '42.00'),
              ],
            }),
          );
      final ({Widget app, GoRouter router}) r = routedApp(
        '/analytics/accounts',
        overrides: <Override>[analyticsApiProvider.overrideWithValue(api)],
      );
      await tester.pumpWidget(r.app);
      await tester.pumpAndSettle();
      // Only USD sent it: one row, never a zero row for INR.
      expect(find.text(en.claimsOwedByEmployers), findsOneWidget);
    });
  });

  group('builder', () {
    ReimbursableExpenseDto expense(String id, String amount, String currency) =>
        ReimbursableExpenseDto.fromJson(<String, Object?>{
          'transaction_id': id,
          'account_name': 'Card',
          'amount': moneyJson(amount, currency: currency),
          'has_receipt': false,
          'local_date': '2026-11-02',
          'marked_at': '2026-11-02T10:00:00Z',
          'payer_id': 'p-1',
          'payer_name': 'Acme',
          'source': 'manual',
          'status': 'unclaimed',
        });

    test('rates: positive decimals only', () {
      expect(isValidClaimRate('83.25'), isTrue);
      expect(isValidClaimRate(' 1 '), isTrue);
      expect(isValidClaimRate('0'), isFalse);
      expect(isValidClaimRate('0.000'), isFalse);
      expect(isValidClaimRate('-1'), isFalse);
      expect(isValidClaimRate('1,5'), isFalse);
      expect(isValidClaimRate(''), isFalse);
    });

    test('the converted preview rounds half away from zero', () {
      expect(previewClaimAmount('10.00', '83.25', 2), '832.50');
      expect(previewClaimAmount('0.01', '0.5', 2), '0.01');
      expect(previewClaimAmount('0.01', '0.4', 2), '0.00');
      expect(previewClaimAmount('1000', '0.0067', 2), '6.70');
      expect(previewClaimAmount('12.345', '1', 0), '12');
      expect(previewClaimAmount('10.00', 'x', 2), isNull);
    });

    test('by hand: ticked items and one rate per foreign currency', () {
      final ClaimInput input = buildClaimInput(
        title: ' Trip ',
        currency: 'INR',
        payerId: 'p-1',
        payerName: null,
        chosen: <ReimbursableExpenseDto>[
          expense('t1', '10.00', 'USD'),
          expense('t2', '5.00', 'USD'),
          expense('t3', '100.00', 'INR'),
        ],
        rates: <String, String>{'USD': ' 83.25 ', 'EUR': '90'},
        periodFrom: '2026-11-01',
        reference: ' ',
      );
      final Map<String, Object?> json = input.toJson();
      expect(json['title'], 'Trip');
      expect(json['range'], isNull);
      expect((json['items']! as List<Object?>).length, 3);
      expect(json['fx_rates'], <Object?>[
        <String, Object?>{'currency': 'USD', 'rate': '83.25'},
      ]);
      expect(json['period_from'], '2026-11-01');
      expect(json.containsKey('reference_label'), isFalse);
    });

    test('by date range: the range, no items, rates of previewed ones', () {
      final ClaimInput input = buildClaimInput(
        title: 'Nov',
        currency: 'INR',
        payerId: null,
        payerName: 'Acme',
        chosen: <ReimbursableExpenseDto>[expense('t1', '10.00', 'EUR')],
        rates: <String, String>{'EUR': '90.1'},
        range: const ClaimRangeInput(from: '2026-11-01', to: '2026-11-30'),
      );
      final Map<String, Object?> json = input.toJson();
      expect(json['items'], isNull);
      expect(json['range'], <String, Object?>{
        'from': '2026-11-01',
        'to': '2026-11-30',
      });
      expect(json['payer_name'], 'Acme');
      expect(json['fx_rates'], <Object?>[
        <String, Object?>{'currency': 'EUR', 'rate': '90.1'},
      ]);
    });
  });

  test('timeline and pack parts are labelled in both languages', () {
    for (final ClaimEventDtoKind k in ClaimEventDtoKind.values) {
      expect(claimEventLabel(en, k), isNotEmpty);
      expect(claimEventLabel(hi, k), isNotEmpty);
    }
    expect(
      claimEventLabel(en, ClaimEventDtoKind.created),
      isNot(en.claimsStatusDraft),
    );
    for (final String p in <String>[
      'receipts',
      'categories',
      'descriptions',
      'notes',
      'csv',
    ]) {
      expect(claimPackPartLabel(hi, p), isNot(p));
    }
  });

  test('approved amount is checked on the field', () {
    final Money claimed = money('100.00', 10000);
    String fmt(Money m) => m.amount;
    expect(approvedAmountProblem(en, '100', claimed, fmt), isNull);
    expect(approvedAmountProblem(en, '40.5', claimed, fmt), isNull);
    expect(
      approvedAmountProblem(en, '100.01', claimed, fmt),
      en.claimsAmountTooHigh('100.00'),
    );
    expect(approvedAmountProblem(en, '0', claimed, fmt), isNotNull);
    expect(approvedAmountProblem(en, 'abc', claimed, fmt), isNotNull);
  });

  testWidgets('a claim that is not yours (404) shows not found, not retry', (
    WidgetTester tester,
  ) async {
    final _MockClaimsApi api = _MockClaimsApi();
    when(() => api.get('c-1')).thenThrow(
      const ApiException(
        kind: ApiErrorKind.server,
        statusCode: 404,
        code: ErrorObjectCode.notFound,
        message: 'Not found',
      ),
    );
    final ({Widget app, GoRouter router}) r = routedApp(
      '/claims/c-1',
      overrides: <Override>[claimsApiProvider.overrideWithValue(api)],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    expect(find.text(en.claimsNotFoundTitle), findsOneWidget);
    expect(find.text(en.claimsBackToList), findsOneWidget);
    expect(find.text(en.actionRetry), findsNothing);
  });
}
