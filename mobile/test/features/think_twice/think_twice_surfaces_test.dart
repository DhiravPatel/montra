import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/calendar/presentation/calendar_screen.dart';
import 'package:montra_mobile/features/dashboard/domain/widget_info.dart';
import 'package:montra_mobile/features/notifications/domain/notification_display.dart';
import 'package:montra_mobile/features/search/data/search_api.dart';
import 'package:montra_mobile/features/search/domain/search_display.dart';
import 'package:montra_mobile/features/settings/data/limits_api.dart';

import '../../helpers/router_app.dart';
import '../../helpers/search_fakes.dart';
import '../../helpers/support_fakes.dart';

/// Where Think Twice shows up outside its own screens: the dashboard
/// widget key, the calendar kind, the search section, the notification
/// category and the fair-use limits.
void main() {
  late AppLocalizations en;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
  });

  test('the dashboard knows the think_twice widget', () {
    expect(
      DashboardWidgetKind.of('think_twice'),
      DashboardWidgetKind.thinkTwice,
    );
    expect(widgetTitle(en, DashboardWidgetKind.thinkTwice), 'Think Twice');
    expect(DashboardWidgetKind.thinkTwice.isPlanning, isFalse);
  });

  test('calendar decision dates have a kind, a status and open the item', () {
    final CalendarItem item = CalendarItem.fromJson(<String, Object?>{
      'date': '2026-11-24',
      'kind': 'think_twice_decision',
      'status': 'decision',
      'title': 'Noise-cancelling headphones',
      'entity_type': 'wishlist_item',
      'entity_id': 'item-1',
    });
    expect(calendarKindLabel(en, item.kind), 'Think Twice decision');
    expect(calendarStatusLabel(en, item.status).$1, 'Decision due');
    expect(calendarItemLocation(item), AppRoutes.thinkTwiceItem('item-1'));
  });

  test('notification preferences label the think_twice category', () {
    expect(notificationCategories, contains('think_twice'));
    expect(notificationCategoryLabel(en, 'think_twice'), 'Think Twice');
  });

  test('search names wishlist hits by status and opens the item', () {
    const NamedHit hit = NamedHit(
      id: 'item-1',
      name: 'Headphones',
      kind: 'ready_to_decide',
    );
    expect(SearchSection.wishlistItems.wire, 'wishlist_items');
    expect(searchSectionLabel(en, SearchSection.wishlistItems), 'Think Twice');
    expect(
      namedHitKind(en, SearchSection.wishlistItems, hit.kind),
      'Ready to decide',
    );
    expect(
      namedHitRoute(SearchSection.wishlistItems, hit),
      AppRoutes.thinkTwiceItem('item-1'),
    );
  });

  testWidgets('a wishlist search hit opens the item', (
    WidgetTester tester,
  ) async {
    final MockSearchApi api = MockSearchApi();
    when(api.recent).thenAnswer((_) async => <RecentDto>[]);
    when(
      () => api.search(
        any(),
        scope: any(named: 'scope'),
        sort: any(named: 'sort'),
        limit: any(named: 'limit'),
        save: any(named: 'save'),
      ),
    ).thenAnswer(
      (_) async => Results.fromJson(<String, Object?>{
        'query': 'head',
        'scope': 'all',
        'sort': 'relevance',
        for (final String section in <String>[
          'transactions',
          'merchants',
          'accounts',
          'groups',
          'posts',
          'users',
          'goals',
          'categories',
          'bills',
          'subscriptions',
          'recurring_rules',
          'budgets',
          'ious',
          'gift_families',
          'gift_events',
          'owned_items',
          'tracked_products',
          'holdings',
          'loans',
          'claims',
          'cards',
          'tax_entries',
          'policies',
        ])
          section: <Object?>[],
        'wishlist_items': <Map<String, Object?>>[
          <String, Object?>{
            'id': 'item-1',
            'name': 'Headphones',
            'kind': 'waiting',
          },
        ],
      }),
    );
    final ({Widget app, GoRouter router}) r = routedApp(
      '/search',
      overrides: [searchApiProvider.overrideWithValue(api)],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'head');
    await tester.testTextInput.receiveAction(TextInputAction.search);
    await tester.pumpAndSettle();
    expect(find.text('Headphones'), findsOneWidget);
    await tester.tap(find.text('Headphones'));
    await tester.pumpAndSettle();
    expect(r.router.state.uri.path, '/think-twice/items/item-1');
  });

  testWidgets('limits list the open Think Twice items cap', (
    WidgetTester tester,
  ) async {
    final MockLimitsApi limits = MockLimitsApi();
    final Map<String, Object?> json = <String, Object?>{
      'storage_quota_bytes': 2147483648,
      'storage_used_bytes': 0,
      'max_upload_bytes': 20971520,
      'import_max_rows': 20000,
      'max_open_recurring_rules': 500,
      'max_open_bills': 200,
      'max_open_subscriptions': 500,
      'max_open_goals': 200,
      'max_open_wishlist_items': 300,
      'max_open_ious': 500,
      'max_open_item_loans': 500,
      'max_gifts': 5000,
      'max_gift_families': 1000,
      'max_owned_items': 1000,
      'max_tracked_products': 500,
      'max_price_points': 20000,
      'max_open_shopping_lists': 50,
      'max_shopping_list_items': 200,
      'support_requests_per_day': 10,
      'rate_limits': <Object?>[],
      'max_active_loans': 50,
      'max_holdings': 500,
      'max_policies': 200,
      'max_open_planned_items': 200,
      'max_cards': 50,
      'max_automation_rules': 100,
      'max_automation_apply_transactions': 5000,
      'splitwise_uploads_per_day': 10,
      'splitwise_import_max_rows': 5000,
      'max_open_claims': 200,
      'max_tax_saver_entries_per_year': 2000,
      'max_quick_add_templates': 100,
      'max_quick_add_pins': 8,
      'max_reimbursement_payers': 50,
      'deletion_grace_days': 7,
      'export_download_days': 7,
      'ai_requests_per_day': 0,
      'note': 'Every feature is free for everyone.',
      'note_code': 'fair_use_same_for_everyone',
    };
    when(limits.get).thenAnswer((_) async => Limits.fromJson(json));
    tester.view.physicalSize = const Size(1200, 4800);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = routedApp(
      '/limits',
      overrides: [limitsApiProvider.overrideWithValue(limits)],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    expect(
      find.text('Think Twice items waiting or ready to decide'),
      findsOneWidget,
    );
    expect(find.text('300'), findsOneWidget);
  });
}
