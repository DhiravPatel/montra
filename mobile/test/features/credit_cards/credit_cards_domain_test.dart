import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/calendar/presentation/calendar_screen.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_codes.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_display.dart';
import 'package:montra_mobile/features/dashboard/domain/widget_info.dart';
import 'package:montra_mobile/features/loans/domain/loans_codes.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';
import 'package:montra_mobile/features/notifications/domain/notification_display.dart';
import 'package:montra_mobile/features/search/domain/search_display.dart';

import 'credit_cards_fixtures.dart';

/// Credit Card Manager domain: statuses, fee kinds and explanations in
/// words (English and Hindi), every coded error has its own text, the
/// statement form's checks at their boundaries, the last-4 and percent
/// rules, and the shared sites (calendar kinds, notification category and
/// deep link, search section, dashboard widget).
void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    await initializeDateFormatting();
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  Detail detail(String code, [Map<String, String>? params]) =>
      Detail(message: 'server text', code: code, params: params);

  test('every card detail code has its own words in English and Hindi', () {
    for (final String code in cardDetailCodes) {
      for (final AppLocalizations l in <AppLocalizations>[en, hi]) {
        final String text = cardsDetailText(l, detail(code));
        expect(text, isNot('server text'), reason: code);
        expect(text, isNotEmpty, reason: code);
      }
      if (code != 'masked_only') {
        // Known everywhere through the shared error mapping too.
        expect(detailMessage(en, detail(code)), isNot('server text'));
      }
    }
    expect(
      cardsDetailText(en, detail('record_limit_reached', {'limit': '30'})),
      contains('30'),
    );
  });

  test('a stale version reloads; other errors use the coded detail', () {
    const ApiException conflict = ApiException(
      kind: ApiErrorKind.server,
      code: ErrorObjectCode.versionConflict,
      statusCode: 409,
    );
    expect(isCardVersionConflict(conflict), isTrue);
    expect(cardsError(en, conflict), en.versionConflictReloaded);
    final ApiException coded = ApiException(
      kind: ApiErrorKind.server,
      code: ErrorObjectCode.domainRuleViolation,
      statusCode: 422,
      details: <Detail>[detail('card_minimum_above_amount')],
    );
    expect(cardsError(en, coded), en.cardsErrMinimumAboveAmount);
    expect(
      isCardNotFound(
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.notFound,
          statusCode: 404,
        ),
      ),
      isTrue,
    );
  });

  test('statuses are words with a tone and an icon', () {
    final Map<String, (String, StatusTone)> expected =
        <String, (String, StatusTone)>{
          'paid_in_full': ('Paid in full', StatusTone.positive),
          'minimum_paid': ('Minimum paid', StatusTone.neutral),
          'partially_paid': ('Partially paid', StatusTone.caution),
          'unpaid': ('Unpaid', StatusTone.caution),
          'overdue': ('Overdue', StatusTone.caution),
          'paid_late': ('Paid late', StatusTone.caution),
          'not_recorded': ('Statement not recorded', StatusTone.neutral),
        };
    expected.forEach((String status, (String, StatusTone) want) {
      final (String text, StatusTone tone, IconData _) = cardStatusLabel(
        en,
        status,
      );
      expect((text, tone), want, reason: status);
      expect(cardStatusLabel(hi, status).$1, isNot(text), reason: status);
    });
    // Every contract status is mapped.
    for (final CardStatementViewStatus s in CardStatementViewStatus.values) {
      if (s != CardStatementViewStatus.unrecognized) {
        expect(cardStatusLabel(en, s.json).$1, isNotEmpty);
      }
    }
  });

  test('paid late carries a note on the late fee and interest', () {
    expect(
      cardStatusNote(en, 'paid_late'),
      'Paid after the due date. Your bank may charge a late fee and interest.',
    );
    expect(cardStatusNote(hi, 'paid_late'), isNot(en.cardsStatusPaidLateNote));
    expect(cardStatusNote(hi, 'paid_late'), isNotEmpty);
    expect(cardStatusLabel(hi, 'paid_late').$1, 'देर से चुकाया');
    for (final String s in <String>['paid_in_full', 'overdue', 'unpaid']) {
      expect(cardStatusNote(en, s), isNull, reason: s);
    }
    // Every status of the three contract enums has a label of its own.
    for (final String s in <String>[
      ...CardNextDueStatus.values.map((CardNextDueStatus v) => v.json),
      ...CardsNextDueStatus.values.map((CardsNextDueStatus v) => v.json),
    ]) {
      if (s.isNotEmpty) {
        expect(cardStatusLabel(en, s).$1, isNotEmpty, reason: s);
      }
    }
    expect(CardNextDueStatus.fromJson('paid_late'), CardNextDueStatus.paidLate);
    expect(
      CardsNextDueStatus.fromJson('paid_late'),
      CardsNextDueStatus.paidLate,
    );
  });

  group('card EMI codes', () {
    test('the new codes use their params', () {
      expect(
        cardsDetailText(en, detail('card_emi_tenure_too_long', {'max': '60'})),
        'This EMI can run for at most 60 months.',
      );
      expect(
        cardsDetailText(
          en,
          detail('card_emi_first_due_invalid', {'purchase_on': '2026-11-10'}),
        ),
        'The first EMI must fall after the purchase date (Nov 10, 2026) and '
        'within a year of it.',
      );
      expect(
        cardsDetailText(en, detail('card_emi_first_due_invalid')),
        en.cardsErrEmiFirstDueInvalid,
      );
      expect(
        cardsDetailText(en, detail('card_emi_loan_limit', {'limit': '50'})),
        contains('50'),
      );
      expect(
        cardsDetailText(hi, detail('card_emi_loan_limit', {'limit': '50'})),
        contains('50'),
      );
      expect(
        cardsDetailText(
          en,
          detail('card_emi_terms_invalid', {'field': 'tenure_months'}),
        ),
        en.cardsErrEmiTermsInvalid,
      );
    });

    test('Loans rule codes passed through keep Loans\' words', () {
      for (final AppLocalizations l in <AppLocalizations>[en, hi]) {
        for (final String code in <String>[
          'balance_too_large',
          'tenure_limit_exceeded',
          'emi_below_interest',
        ]) {
          final String? loans = loanDetailMessage(l, detail(code));
          expect(loans, isNotNull, reason: code);
          expect(cardsDetailText(l, detail(code)), loans, reason: code);
        }
      }
      final ApiException e = ApiException(
        kind: ApiErrorKind.server,
        code: ErrorObjectCode.domainRuleViolation,
        statusCode: 422,
        details: <Detail>[detail('balance_too_large')],
      );
      expect(cardsError(en, e), en.loansErrBalanceTooLarge);
      expect(
        cardsFormErrors(en, e, fieldMap: const <String, String>{}).general,
        en.loansErrBalanceTooLarge,
      );
    });
  });

  group('card EMI first due date', () {
    final CardDetail card = cardDetail(recorded: true);

    test('filled in from the cycle that includes the purchase', () {
      // Current cycle 2026-11-06..2026-12-05, due 2026-12-25.
      expect(cardEmiDefaultFirstDue(card, '2026-11-06'), '2026-12-25');
      expect(cardEmiDefaultFirstDue(card, '2026-11-10'), '2026-12-25');
      expect(cardEmiDefaultFirstDue(card, '2026-12-05'), '2026-12-25');
      // Last statement 2026-10-06..2026-11-05, due 2026-11-25.
      expect(cardEmiDefaultFirstDue(card, '2026-10-06'), '2026-11-25');
      expect(cardEmiDefaultFirstDue(card, '2026-11-05'), '2026-11-25');
      // Older: the server works it out.
      expect(cardEmiDefaultFirstDue(card, '2026-10-05'), isNull);
      expect(cardEmiDefaultFirstDue(card, '2026-12-06'), isNull);
    });

    test('after the purchase and within a year of it', () {
      expect(isCardEmiFirstDueValid('2026-11-10', '2026-11-10'), isFalse);
      expect(isCardEmiFirstDueValid('2026-11-10', '2026-11-09'), isFalse);
      expect(isCardEmiFirstDueValid('2026-11-10', '2026-11-11'), isTrue);
      expect(isCardEmiFirstDueValid('2026-11-10', '2027-11-10'), isTrue);
      expect(isCardEmiFirstDueValid('2026-11-10', '2027-11-11'), isFalse);
      // 29 February: a year later is 1 March, as on the server.
      expect(isCardEmiFirstDueValid('2028-02-29', '2029-03-01'), isTrue);
      expect(isCardEmiFirstDueValid('2028-02-29', '2029-03-02'), isFalse);
      expect(isCardEmiFirstDueValid('2026-11-10', 'soon'), isFalse);
    });

    test('tenure: 60 months no-cost, 120 standard', () {
      expect(cardEmiMaxTenure(CardEmiInputKind.noCost), 60);
      expect(cardEmiMaxTenure(CardEmiInputKind.standard), 120);
    });
  });

  test('fee kinds, transaction kinds and explanations in words', () {
    expect(cardFeeKinds, <String>[
      'finance_charge',
      'late_fee',
      'gst',
      'annual_fee',
      'other',
    ]);
    expect(cardFeeKindLabel(en, 'late_fee'), 'Late fee');
    expect(cardTxnKindLabel(en, 'payment'), 'Payment');
    expect(cardTxnKindLabel(en, 'not_counted'), 'Not counted');
    for (final CardCycleComparisonExplanationItem e
        in CardCycleComparisonExplanationItem.values) {
      expect(cardExplanationText(en, e), isNotEmpty);
      expect(cardExplanationText(hi, e), isNotEmpty);
    }
  });

  test('utilization: visible text, screen-reader value and bar share', () {
    final CardUtilization u = CardUtilization.fromJson(utilizationJson());
    expect(utilizationText(en, u), '34.5 % of limit used');
    expect(utilizationFraction(u), closeTo(0.345, 1e-9));
    final CardUtilization over = CardUtilization.fromJson(
      utilizationJson(basisPoints: 12500, percent: '125'),
    );
    expect(utilizationFraction(over), 1);
    expect(utilizationText(en, over), '125 % of limit used');
  });

  test('last 4 digits are exactly 4 digits', () {
    expect(isLast4('1234'), isTrue);
    expect(isLast4('123'), isFalse);
    expect(isLast4('12345'), isFalse);
    expect(isLast4('12a4'), isFalse);
    expect(cardLast4Text('4321'), '•••• 4321');
    expect(cardLast4Text(null), isNull);
    expect(cardLast4Text(''), isNull);
  });

  test('percent text', () {
    expect(isPercentText('42', decimals: 4), isTrue);
    expect(isPercentText('3.5', decimals: 2), isTrue);
    expect(isPercentText('3.555', decimals: 2), isFalse);
    expect(isPercentText('3.5555', decimals: 4), isTrue);
    expect(isPercentText('-1', decimals: 2), isFalse);
    expect(isPercentText('', decimals: 2), isFalse);
  });

  group('statement form checks', () {
    final DateTime today = DateTime(2026, 11, 19);

    test('a valid statement has no problems', () {
      expect(
        statementProblems(
          statementDate: '2026-11-05',
          dueDate: '2026-11-25',
          amountMinor: 3450000,
          minimumMinor: 172500,
          today: today,
        ),
        isEmpty,
      );
    });

    test('the statement date cannot be after today (today is fine)', () {
      expect(
        statementProblems(
          statementDate: '2026-11-19',
          dueDate: '2026-12-09',
          amountMinor: 1,
          minimumMinor: 1,
          today: today,
        ),
        isEmpty,
      );
      expect(
        statementProblems(
          statementDate: '2026-11-20',
          dueDate: '2026-12-09',
          amountMinor: 1,
          minimumMinor: 1,
          today: today,
        ),
        <StatementProblem>{StatementProblem.inFuture},
      );
    });

    test('the due date is after the statement date, within 90 days', () {
      Set<StatementProblem> due(String d) => statementProblems(
        statementDate: '2026-11-05',
        dueDate: d,
        amountMinor: 1,
        minimumMinor: 1,
        today: today,
      );
      expect(due('2026-11-05'), <StatementProblem>{
        StatementProblem.dueNotAfterStatement,
      });
      expect(due('2026-11-06'), isEmpty);
      expect(due('2027-02-03'), isEmpty); // 90 days
      expect(due('2027-02-04'), <StatementProblem>{
        StatementProblem.dueTooLate,
      });
    });

    test('the minimum due is at most the statement amount', () {
      Set<StatementProblem> m(int amount, int minimum) => statementProblems(
        statementDate: '2026-11-05',
        dueDate: '2026-11-25',
        amountMinor: amount,
        minimumMinor: minimum,
        today: today,
      );
      expect(m(100, 100), isEmpty);
      expect(m(100, 101), <StatementProblem>{
        StatementProblem.minimumAboveAmount,
      });
      expect(m(0, 0), isEmpty);
      expect(
        statementProblemText(en, StatementProblem.minimumAboveAmount),
        en.cardsErrMinimumAboveAmount,
      );
    });
  });

  test('shared sites know cards', () {
    expect(DashboardWidgetKind.of('cards'), DashboardWidgetKind.cards);
    expect(widgetTitle(en, DashboardWidgetKind.cards), 'Credit cards');
    expect(widgetDescription(hi, DashboardWidgetKind.cards), isNotEmpty);
    expect(SearchSection.cards.wire, 'cards');
    expect(searchSectionLabel(en, SearchSection.cards), 'Credit cards');
    expect(notificationCategories, contains('cards'));
    expect(notificationCategoryLabel(en, 'cards'), 'Credit cards');
    expect(notificationCategoryLabel(hi, 'cards'), 'क्रेडिट कार्ड');
    expect(
      appRouteForDeepLink('/cards/card-1'),
      AppRoutes.creditCard('card-1'),
    );
    expect(appRouteForDeepLink('/cards'), AppRoutes.creditCards);
    expect(
      routeForEntity('credit_card', 'card-1'),
      AppRoutes.creditCard('card-1'),
    );
    expect(calendarKindLabel(en, CalendarItemKind.cardDue), 'Card payment due');
    expect(calendarKindLabel(hi, CalendarItemKind.cardStatement), isNotEmpty);
    for (final String kind in <String>['card_due', 'card_statement']) {
      final CalendarItem item = CalendarItem.fromJson(<String, Object?>{
        'kind': kind,
        'entity_type': 'credit_card',
        'entity_id': 'card-1',
        'title': 'HDFC Regalia',
        'date': '2026-11-25',
        'status': 'scheduled',
      });
      expect(calendarItemLocation(item), AppRoutes.creditCard('card-1'));
    }
    final CardHit hit = CardHit.fromJson(<String, Object?>{
      'id': 'card-2',
      'name': 'Old SBI card',
      'last4': '9999',
      'archived': true,
    });
    expect(cardHitSubtitle(en, hit), '•••• 9999 · Archived');
  });
}
