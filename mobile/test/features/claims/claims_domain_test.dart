import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/claims/domain/claims_display.dart';
import 'package:montra_mobile/features/dashboard/domain/widget_info.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';
import 'package:montra_mobile/features/notifications/domain/notification_display.dart';
import 'package:montra_mobile/features/search/domain/search_display.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_filter.dart';

/// Reimbursement Claims domain: every coded error has its own words in
/// English and Hindi, statuses and tabs are labelled, and the shared sites
/// (dashboard widget, search section, notification category, deep links,
/// the reimbursable transaction filter) know claims.
void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  Detail detail(String code, [Map<String, String>? params]) =>
      Detail(code: code, message: 'server text', params: params);

  test('every claims detail code has a localized message in en and hi', () {
    for (final String code in claimDetailCodes) {
      for (final AppLocalizations l in <AppLocalizations>[en, hi]) {
        final String? text = claimDetailMessage(l, detail(code));
        expect(text, isNotNull, reason: code);
        expect(text, isNot('server text'), reason: '$code (${l.localeName})');
      }
    }
    expect(
      claimDetailMessage(
        en,
        detail('record_limit_reached', <String, String>{'resource': 'claims'}),
      ),
      en.claimsErrLimit,
    );
    expect(claimDetailMessage(en, detail('something_else')), isNull);
  });

  test('a coded API error reads in the claims words', () {
    final ApiException error = ApiException(
      kind: ApiErrorKind.server,
      statusCode: 422,
      code: ErrorObjectCode.domainRuleViolation,
      message: 'rule',
      details: <Detail>[detail('claim_overpaid')],
    );
    expect(claimsError(en, error), en.claimsErrOverpaid);
  });

  test('statuses and tabs are labelled in both languages', () {
    for (final String s in <String>[
      'draft',
      'submitted',
      'approved',
      'paid',
      'closed',
      'cancelled',
    ]) {
      expect(claimStatusLabel(en, s), isNot(s));
      expect(claimStatusLabel(hi, s), isNotEmpty);
    }
    for (final ClaimsView v in ClaimsView.values) {
      expect(v.label(hi), isNotEmpty);
    }
    expect(ClaimsView.submitted.json, 'submitted');
  });

  test('shared sites know claims', () {
    expect(DashboardWidgetKind.of('claims'), DashboardWidgetKind.claims);
    expect(widgetTitle(en, DashboardWidgetKind.claims), 'Reimbursement claims');
    expect(SearchSection.claims.wire, 'claims');
    expect(searchSectionLabel(hi, SearchSection.claims), isNotEmpty);
    expect(notificationCategories, contains('claims'));
    expect(notificationCategoryLabel(en, 'claims'), 'Reimbursement claims');
    expect(appRouteForDeepLink('/claims/c-1'), AppRoutes.claim('c-1'));
    expect(appRouteForDeepLink('/claims'), AppRoutes.claims);
    expect(
      routeForEntity('reimbursement_claim', 'c-1'),
      AppRoutes.claim('c-1'),
    );
    final TransactionFilter f = TransactionFilter.fromQuery(
      const <String, String>{'reimbursable': 'unclaimed'},
    );
    expect(f.reimbursable, 'unclaimed');
    expect(f.toQuery()['reimbursable'], 'unclaimed');
    expect(f.activeCount, 1);
  });
}
