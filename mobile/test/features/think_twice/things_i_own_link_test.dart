import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';
import 'package:montra_mobile/features/things_i_own/data/things_i_own_api.dart';
import 'package:montra_mobile/features/think_twice/application/think_twice_providers.dart';
import 'package:montra_mobile/features/think_twice/data/think_twice_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/things_i_own_fakes.dart';
import '../../helpers/think_twice_fakes.dart';

/// A bought Think Twice item can become a Things I Own item ("Track this
/// item"), and once tracked links to it ("View in Things I Own").
void main() {
  late MockThinkTwiceApi api;
  late MockLabelsApi labels;
  late MockThingsIOwnApi owned;

  setUpAll(() {
    registerFinanceFallbacks();
    registerThinkTwiceFallbacks();
    registerThingsIOwnFallbacks();
  });

  setUp(() {
    api = MockThinkTwiceApi();
    labels = MockLabelsApi();
    owned = MockThingsIOwnApi();
    when(() => owned.get('own-1')).thenAnswer((_) async => ownedDetail());
    stubLabels(labels);
    when(() => api.purchaseMatches('item-1'))
        .thenAnswer((_) async => <WishlistPurchaseMatch>[]);
  });

  Future<GoRouter> pump(WidgetTester tester) async {
    tester.view.physicalSize = const Size(1200, 4800);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = routedApp(
      '/think-twice/items/item-1',
      overrides: [
        thinkTwiceApiProvider.overrideWithValue(api),
        thingsIOwnApiProvider.overrideWithValue(owned),
        labelsApiProvider.overrideWithValue(labels),
        thinkTwiceClockProvider.overrideWithValue(() => ttNow),
      ],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  testWidgets('a bought item offers "Track this item"', (
    WidgetTester tester,
  ) async {
    when(() => api.get('item-1')).thenAnswer(
      (_) async =>
          wishlistDetail(status: 'bought', boughtAt: '2026-11-17T06:00:00Z'),
    );
    final GoRouter router = await pump(tester);
    final Finder track = find.text('Track this item');
    await tester.ensureVisible(track);
    await tester.pumpAndSettle();
    await tester.tap(track);
    await tester.pumpAndSettle();
    expect(locationOf(router), '/things-i-own/new?wishlist_item_id=item-1');
  });

  testWidgets('a tracked purchase opens its Things I Own item', (
    WidgetTester tester,
  ) async {
    final Map<String, Object?> json = wishlistDetail(
      status: 'bought',
      boughtAt: '2026-11-17T06:00:00Z',
    ).toJson()..['owned_item_id'] = 'own-1';
    when(() => api.get('item-1'))
        .thenAnswer((_) async => WishlistItemDetail.fromJson(json));
    final GoRouter router = await pump(tester);
    expect(find.text('Track this item'), findsNothing);
    final Finder view = find.text('View in Things I Own');
    await tester.ensureVisible(view);
    await tester.pumpAndSettle();
    await tester.tap(view);
    await tester.pumpAndSettle();
    expect(router.state.uri.path, '/things-i-own/items/own-1');
  });

  testWidgets('a waiting item has nothing to track yet', (
    WidgetTester tester,
  ) async {
    when(() => api.get('item-1')).thenAnswer((_) async => wishlistDetail());
    await pump(tester);
    expect(find.text('Track this item'), findsNothing);
  });
}
