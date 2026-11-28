import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/search/data/search_api.dart';
import 'package:montra_mobile/features/things_i_own/data/things_i_own_api.dart';

import '../../helpers/router_app.dart';
import '../../helpers/search_fakes.dart';
import '../../helpers/things_i_own_fakes.dart';

/// The `owned_items` search section: name, model and status, opening the
/// item.
void main() {
  testWidgets('owned item hits show their model and status and open', (
    WidgetTester tester,
  ) async {
    final MockSearchApi api = MockSearchApi();
    final MockThingsIOwnApi owned = MockThingsIOwnApi();
    when(api.recent).thenAnswer((_) async => <RecentDto>[]);
    when(() => owned.get('own-1')).thenAnswer((_) async => ownedDetail());
    when(
      () => api.search(
        any(),
        scope: any(named: 'scope'),
        sort: any(named: 'sort'),
        limit: any(named: 'limit'),
        save: any(named: 'save'),
      ),
    ).thenAnswer(
      (_) async => searchResults(
        query: 'pixel',
        ownedItems: <Map<String, Object?>>[
          <String, Object?>{
            'id': 'own-1',
            'name': 'Pixel phone',
            'model': 'GX7',
            'status': 'in_repair',
          },
        ],
      ),
    );
    final ({Widget app, GoRouter router}) r = routedApp(
      '/search',
      overrides: [
        searchApiProvider.overrideWithValue(api),
        thingsIOwnApiProvider.overrideWithValue(owned),
      ],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'pixel');
    await tester.testTextInput.receiveAction(TextInputAction.search);
    await tester.pumpAndSettle();
    expect(find.text('Things I Own'), findsWidgets);
    expect(find.text('GX7 · In repair'), findsOneWidget);
    await tester.tap(find.text('Pixel phone'));
    await tester.pumpAndSettle();
    expect(r.router.state.uri.path, '/things-i-own/items/own-1');
  });
}
