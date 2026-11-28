import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/weekly_review/domain/weekly_review_display.dart';

/// Every task opens the app screen with the same filter as its web link,
/// so the count shown there is the task's count.
void main() {
  ({String location, ReviewNavigation how}) route(String code, String link) =>
      reviewTaskRoute(
        WeeklyReviewTask.fromJson(<String, Object?>{
          'code': code,
          'count': 1,
          'status': 'open',
          'link': link,
        }),
      );

  test('each task maps to its screen and filter', () {
    final Map<String, (String, String, ReviewNavigation)>
    cases = <String, (String, String, ReviewNavigation)>{
      'uncategorized_transactions': (
        '/transactions?type=expense,income&uncategorized=true',
        '/transactions',
        ReviewNavigation.go,
      ),
      'old_pending_transactions': (
        '/transactions?status=pending&to=2026-11-19',
        '/transactions',
        ReviewNavigation.go,
      ),
      'receipts_to_review': (
        '/receipts?status=needs_review',
        '/receipts?status=needs_review',
        ReviewNavigation.push,
      ),
      'possible_transfers': (
        '/transactions/transfer-suggestions',
        '/transactions/transfer-suggestions',
        ReviewNavigation.push,
      ),
      'possible_duplicates': (
        '/insights?subtype=possible_duplicate',
        '/insights?subtype=possible_duplicate',
        ReviewNavigation.go,
      ),
      'bills_due': (
        '/planning/bills?due_within_days=7',
        '/bills?due_within_days=7',
        ReviewNavigation.push,
      ),
      'budgets_near_limit': (
        '/budgets?near_limit=true',
        '/budgets?near_limit=true',
        ReviewNavigation.push,
      ),
      'subscriptions_renewing': (
        '/subscriptions?renews_from=2026-11-23&renews_to=2026-11-29',
        '/subscriptions?renews_from=2026-11-23&renews_to=2026-11-29',
        ReviewNavigation.push,
      ),
      'goals_behind': (
        '/goals?pace=behind',
        '/goals?pace=behind',
        ReviewNavigation.push,
      ),
      'ious_waiting': ('/lend-borrow', '/lend-borrow', ReviewNavigation.push),
      'claim_drafts': ('/claims', '/claims', ReviewNavigation.push),
      'planned_past_due': (
        '/forecast/planned',
        '/forecast/planned',
        ReviewNavigation.push,
      ),
      'forecast_low_days': ('/forecast', '/forecast', ReviewNavigation.push),
    };
    expect(cases.length, WeeklyReviewTaskCode.values.length - 1);
    cases.forEach((String code, (String, String, ReviewNavigation) c) {
      final ({String location, ReviewNavigation how}) r = route(code, c.$1);
      expect(r.location, startsWith(c.$2), reason: code);
      expect(r.how, c.$3, reason: code);
    });
    final Uri tx = Uri.parse(
      route(
        'uncategorized_transactions',
        '/transactions?type=expense,income&uncategorized=true',
      ).location,
    );
    expect(tx.queryParameters['uncategorized'], 'true');
    expect(tx.queryParameters['type'], contains('expense'));
    final Uri pending = Uri.parse(
      route(
        'old_pending_transactions',
        '/transactions?status=pending&to=2026-11-19',
      ).location,
    );
    expect(pending.queryParameters['status'], 'pending');
    expect(pending.queryParameters['to'], '2026-11-19');
  });
}
