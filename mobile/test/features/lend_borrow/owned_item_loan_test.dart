import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/lend_borrow/data/lend_borrow_api.dart';
import 'package:montra_mobile/features/people/data/people_api.dart';
import 'package:montra_mobile/features/things_i_own/data/things_i_own_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/lend_borrow_fakes.dart';
import '../../helpers/people_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/things_i_own_fakes.dart';

/// Lending a thing can start from a Things I Own item that is owned now:
/// the loan carries `owned_item_id` (the item becomes lent).
void main() {
  late MockLendBorrowApi api;
  late MockPeopleApi people;
  late MockThingsIOwnApi owned;

  setUpAll(() {
    registerFinanceFallbacks();
    registerLendBorrowFallbacks();
    registerThingsIOwnFallbacks();
  });

  setUp(() {
    api = MockLendBorrowApi();
    people = MockPeopleApi();
    owned = MockThingsIOwnApi();
    stubPeople(people);
    when(() => api.item(any())).thenAnswer((_) async => itemLoan());
  });

  List<Override> overrides() => <Override>[
    lendBorrowApiProvider.overrideWithValue(api),
    peopleApiProvider.overrideWithValue(people),
    thingsIOwnApiProvider.overrideWithValue(owned),
  ];

  Future<GoRouter> pump(WidgetTester tester, String location) async {
    tester.view.physicalSize = const Size(1200, 4800);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  testWidgets('picks an owned item and lends it with its ID', (
    WidgetTester tester,
  ) async {
    when(
      () => owned.list(
        filter: any(named: 'filter'),
        status: 'owned',
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => CursorPage<OwnedItem>(<OwnedItem>[
        ownedItem(id: 'own-5', name: 'Drill machine'),
      ], null),
    );
    when(() => api.createItem(any(), key: any(named: 'key')))
        .thenAnswer((_) async => itemLoan(id: 'item-new'));
    await pump(tester, '/lend-borrow/items/new?direction=lent');
    await tester.tap(find.text('Someone else'));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.widgetWithText(TextFormField, 'Their name'),
      'Mohan',
    );
    await tester.tap(find.text('Choose an item you own'));
    await tester.pumpAndSettle();
    expect(find.text('Choose an item'), findsOneWidget);
    await tester.tap(find.text('Drill machine'));
    await tester.pumpAndSettle();
    // The thing's name is filled in from the item.
    expect(find.widgetWithText(TextFormField, 'Drill machine'), findsOneWidget);
    await tester.ensureVisible(find.text('Save record'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Save record'));
    await tester.pumpAndSettle();
    final ItemLoanInput input =
        verify(() => api.createItem(captureAny(), key: any(named: 'key')))
                .captured
                .single
            as ItemLoanInput;
    expect(input.ownedItemId, 'own-5');
    expect(input.itemName, 'Drill machine');
    expect(input.direction, ItemLoanInputDirection.lent);
  });

  testWidgets('a borrowed thing never offers owned items', (
    WidgetTester tester,
  ) async {
    await pump(tester, '/lend-borrow/items/new?direction=borrowed');
    expect(find.text('Choose an item you own'), findsNothing);
  });

  testWidgets('with nothing to lend the picker says so', (
    WidgetTester tester,
  ) async {
    when(
      () => owned.list(
        filter: any(named: 'filter'),
        status: 'owned',
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer((_) async => const CursorPage<OwnedItem>(<OwnedItem>[], null));
    await pump(tester, '/lend-borrow/items/new?direction=lent');
    await tester.tap(find.text('Choose an item you own'));
    await tester.pumpAndSettle();
    expect(find.text('Nothing to lend'), findsOneWidget);
  });
}
