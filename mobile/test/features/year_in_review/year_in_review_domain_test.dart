import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';
import 'package:montra_mobile/features/notifications/domain/notification_display.dart';
import 'package:montra_mobile/features/year_in_review/domain/year_in_review_codes.dart';
import 'package:montra_mobile/features/year_in_review/domain/year_in_review_display.dart';

import 'year_in_review_fixtures.dart';

/// Year in Review domain: the coded error has its own words in English and
/// Hindi, periods are named from their kind, every figure has a localized
/// rule, the share card's default lines carry no amounts or names, and the
/// shared sites (notification category, icon and deep link) know the
/// feature.
void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    await initializeDateFormatting('en');
    await initializeDateFormatting('hi');
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  test('recap_not_available has its own words in en and hi', () {
    for (final AppLocalizations l in <AppLocalizations>[en, hi]) {
      for (final String code in yearReviewDetailCodes) {
        final String text = detailMessage(
          l,
          Detail(code: code, message: 'server text'),
        );
        expect(text, isNot('server text'), reason: '$code ${l.localeName}');
        expect(text, isNotEmpty);
      }
    }
    final String withDate = yearReviewError(
      en,
      const ApiException(
        kind: ApiErrorKind.server,
        code: ErrorObjectCode.domainRuleViolation,
        statusCode: 422,
        details: <Detail>[
          Detail(
            code: 'recap_not_available',
            message: 'x',
            params: <String, String>{'available_from': '2026-12-01'},
          ),
        ],
      ),
    );
    expect(withDate, startsWith('This recap opens on '));
    expect(withDate, contains('2026'));
  });

  test('periods are named from their kind, year and month', () {
    YearReviewPeriod p(Map<String, Object?> json) =>
        YearReviewPeriod.fromJson(json);
    expect(yearReviewPeriodLabel(en, p(periodJson()), 'en'), '2025');
    final YearReviewPeriod fy = p(
      periodJson(key: 'FY2025', kind: 'financial_year', complete: false),
    );
    expect(yearReviewPeriodLabel(en, fy, 'en'), 'FY 2025-26');
    expect(yearReviewPeriodLabel(hi, fy, 'hi'), 'वित्त वर्ष 2025-26');
    expect(yearReviewPeriodTitle(en, fy, 'en'), 'FY 2025-26 (so far)');
    final YearReviewPeriod month = p(
      periodJson(key: '2026-10', kind: 'month', year: 2026, month: 10),
    );
    expect(yearReviewPeriodLabel(en, month, 'en'), 'October 2026');
    expect(isYearReviewPeriodKey('2025'), isTrue);
    expect(isYearReviewPeriodKey('FY2025'), isTrue);
    expect(isYearReviewPeriodKey('2025-10'), isTrue);
    expect(isYearReviewPeriodKey('2025-13'), isFalse);
    expect(isYearReviewPeriodKey('../x'), isFalse);
  });

  test('basis points read as percentages', () {
    expect(yearReviewPercent(2300, 'en'), '23%');
    expect(yearReviewPercent(2345, 'en'), '23.45%');
    expect(yearReviewPercent(1150, 'en'), '11.5%');
  });

  test('every figure has a localized name and rule in en and hi', () {
    for (final YearReviewExplanationFigure f
        in YearReviewExplanationFigure.values) {
      if (f == YearReviewExplanationFigure.unrecognized) {
        expect(yearReviewFigureRule(en, f, 'server rule'), 'server rule');
        continue;
      }
      for (final AppLocalizations l in <AppLocalizations>[en, hi]) {
        expect(yearReviewFigureRule(l, f, 'server rule'), isNot('server rule'));
        expect(yearReviewFigureName(l, f), isNotEmpty);
      }
    }
    for (final YearReviewRecapSectionsItem s
        in YearReviewRecapSectionsItem.values) {
      if (s != YearReviewRecapSectionsItem.unrecognized) {
        expect(yearReviewSectionTitle(hi, s), isNot(s.json));
      }
    }
  });

  test('the share lines are counts and percentages only by default', () {
    String money(Money m) => '${m.currency} ${m.amount}';
    final List<String> lines = yearReviewShareLines(
      en,
      recap(),
      locale: 'en',
      showAmounts: false,
      formatMoney: money,
    );
    expect(lines, <String>[
      'Saved 23% of income',
      '41 no-spend days',
      'Longest streak: 12 days',
      '3 goals reached',
      '2 subscriptions cancelled',
      '5 items skipped',
      '14 group expenses split',
      '8 settle-ups',
    ]);
    for (final String line in lines) {
      expect(line, isNot(contains('INR')));
      expect(line, isNot(contains('Groceries')));
      expect(line, isNot(contains('Corner Store')));
    }
    final List<String> withAmounts = yearReviewShareLines(
      en,
      recap(),
      locale: 'en',
      showAmounts: true,
      formatMoney: money,
    );
    expect(withAmounts.last, 'INR: in INR 120000.00, out INR 92400.00');
    // A hidden section adds nothing.
    expect(
      yearReviewShareLines(
        en,
        recap(sections: <String>['goals']),
        locale: 'en',
        showAmounts: true,
        formatMoney: money,
      ),
      <String>['3 goals reached'],
    );
  });

  test('notifications know the year_in_review category and its link', () {
    expect(notificationCategories, contains('year_in_review'));
    expect(notificationCategoryLabel(en, 'year_in_review'), 'Year in Review');
    expect(notificationCategoryLabel(hi, 'year_in_review'), 'साल की समीक्षा');
    expect(
      notificationCategoryIcon('year_in_review'),
      Icons.auto_stories_outlined,
    );
    expect(
      appRouteForDeepLink('/year-in-review/2025'),
      AppRoutes.yearInReviewRecap('2025'),
    );
    expect(
      appRouteForDeepLink('/year-in-review/FY2025'),
      '/year-in-review/FY2025',
    );
    expect(
      appRouteForDeepLink('/year-in-review/2026-10'),
      '/year-in-review/2026-10',
    );
    expect(appRouteForDeepLink('/year-in-review'), AppRoutes.yearInReview);
    expect(appRouteForDeepLink('/year-in-review/bad'), AppRoutes.yearInReview);
    final NotificationDto n = NotificationDto.fromJson(<String, Object?>{
      'id': 'n-1',
      'category': 'year_in_review',
      'event_type': 'year_review_ready',
      'title': 'Your year in review is ready',
      'body': 'Open it to look back.',
      'priority': 'normal',
      'deep_link': '/year-in-review/2025',
      'created_at': '2026-01-01T00:00:00Z',
    });
    expect(notificationRoute(n), '/year-in-review/2025');
  });
}
