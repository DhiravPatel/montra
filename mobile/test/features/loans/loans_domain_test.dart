import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/calendar/presentation/calendar_screen.dart';
import 'package:montra_mobile/features/dashboard/domain/widget_info.dart';
import 'package:montra_mobile/features/loans/domain/loan_types.dart';
import 'package:montra_mobile/features/loans/domain/loans_codes.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';
import 'package:montra_mobile/features/notifications/domain/notification_display.dart';
import 'package:montra_mobile/features/search/domain/search_display.dart';

/// Loans domain: every coded error has its own words in English and Hindi,
/// labels for types, statuses and the timeline, exact helpers (rates,
/// minor units, masked references) and the shared sites (dashboard widget,
/// calendar kind, search section, notification category and deep links).
void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  Detail detail(String code, [Map<String, String>? params]) =>
      Detail(code: code, message: 'server text', params: params);

  test('every Loans detail code has a localized message in en and hi', () {
    for (final String code in loanDetailCodes) {
      for (final AppLocalizations l in <AppLocalizations>[en, hi]) {
        final String text = loansDetailText(l, detail(code));
        expect(text, isNotEmpty, reason: code);
        expect(text, isNot('server text'), reason: '$code (${l.localeName})');
      }
    }
    // Shared code paths: loan-only codes resolve everywhere.
    expect(
      detailMessage(en, detail('emi_below_interest')),
      en.loansErrEmiBelowInterest,
    );
    expect(
      loansDetailText(
        en,
        detail('installment_already_covered', <String, String>{
          'installment': '14',
        }),
      ),
      contains('#14'),
    );
    expect(
      loansDetailText(
        en,
        detail('currency_mismatch', <String, String>{
          'account_currency': 'USD',
        }),
      ),
      contains('USD'),
    );
    expect(
      loansDetailText(
        en,
        detail('record_limit_reached', <String, String>{'limit': '50'}),
      ),
      contains('50'),
    );
  });

  test('a stale version reloads and says so', () {
    const ApiException conflict = ApiException(
      kind: ApiErrorKind.server,
      code: ErrorObjectCode.versionConflict,
      message: 'stale',
    );
    expect(isVersionConflict(conflict), isTrue);
    expect(loansError(en, conflict), en.versionConflictReloaded);
    expect(
      loansFormErrors(en, conflict, fieldMap: const <String, String>{}).general,
      en.versionConflictReloaded,
    );
  });

  test('labels for every loan type, status and event', () {
    expect(loanTypes, hasLength(LoanInputLoanType.values.length - 1));
    for (final String t in loanTypes) {
      expect(
        LoanInputLoanType.fromJson(t),
        isNot(LoanInputLoanType.unrecognized),
      );
      expect(loanTypeLabel(hi, t), isNotEmpty);
    }
    expect(loanTypeLabel(en, 'no_cost_emi'), 'No-cost EMI');
    for (final LoanInstallmentStatus s in LoanInstallmentStatus.values) {
      expect(installmentStatusLabel(en, s.json).$1, isNotEmpty);
    }
    expect(installmentStatusLabel(en, 'overdue').$1, 'Overdue');
    for (final LoanExplanationFigure f in LoanExplanationFigure.values) {
      expect(figureLabel(hi, f), isNotEmpty);
    }
    for (final LoanExplainInputKey k in LoanExplainInputKey.values) {
      expect(explainInputLabel(hi, k), isNotEmpty);
    }
    expect(eventModeLabel(en, 'keep_emi'), 'Keep the EMI, change the tenure');
  });

  test('timeline entries in words, numbers and kinds only', () {
    LoanTimelineEntry entry(String kind, Map<String, Object?> params) =>
        LoanTimelineEntry.fromJson(<String, Object?>{
          'id': 1,
          'kind': kind,
          'params': params,
          'created_at': '2026-11-01T10:00:00Z',
        });
    expect(
      timelineText(
        en,
        entry('links_added', <String, Object?>{
          'installments': <Object?>[3, 4],
        }),
      ),
      'Payments linked to EMI #3, #4',
    );
    expect(
      timelineText(
        en,
        entry('event_recorded', <String, Object?>{'kind': 'prepayment'}),
      ),
      'Part-prepayment recorded',
    );
    expect(
      timelineText(en, entry('closed', <String, Object?>{'reason': 'repaid'})),
      en.loansTimelineClosedRepaid,
    );
  });

  test('rates, references and minor units stay exact', () {
    expect(readRate('8.5'), '8.5');
    expect(readRate('8,25 %'), '8.25');
    expect(readRate('0'), '0');
    expect(readRate('0', allowZero: false), isNull);
    expect(readRate('100.5'), isNull);
    expect(readRate('8.12345'), isNull);
    expect(isMaskedRef('1234'), isTrue);
    expect(isMaskedRef(''), isTrue);
    expect(isMaskedRef('123456'), isFalse);
    expect(isMaskedRef('12-4'), isFalse);
    final Money m = minorMoney(123456789, 'INR');
    expect(m.amount, '1234567.89');
    expect(minorMoney(-5, 'INR').amount, '-0.05');
  });

  test('shared sites know loans', () {
    expect(DashboardWidgetKind.of('loans'), DashboardWidgetKind.loans);
    expect(widgetTitle(en, DashboardWidgetKind.loans), 'Loans');
    expect(widgetDescription(hi, DashboardWidgetKind.loans), isNotEmpty);
    expect(SearchSection.loans.wire, 'loans');
    expect(searchSectionLabel(en, SearchSection.loans), 'Loans');
    expect(notificationCategories, contains('loans'));
    expect(notificationCategoryLabel(en, 'loans'), 'Loans and EMIs');
    expect(appRouteForDeepLink('/loans/loan-1'), AppRoutes.loan('loan-1'));
    expect(appRouteForDeepLink('/loans/planner'), AppRoutes.loansPlanner);
    expect(appRouteForDeepLink('/loans'), AppRoutes.loans);
    expect(routeForEntity('loan', 'loan-1'), AppRoutes.loan('loan-1'));
    expect(calendarKindLabel(en, CalendarItemKind.emiDue), 'EMI due');
    final CalendarItem item = CalendarItem.fromJson(<String, Object?>{
      'kind': 'emi_due',
      'entity_type': 'loan',
      'entity_id': 'loan-1',
      'title': 'HDFC home loan',
      'date': '2026-12-05',
      'status': 'scheduled',
    });
    expect(calendarItemLocation(item), AppRoutes.loan('loan-1'));
    expect(
      AppRoutes.adjustAccount('acc-1', target: '-4992025.51'),
      '/accounts/acc-1/adjust?target=-4992025.51',
    );
  });
}
