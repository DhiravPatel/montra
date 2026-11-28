import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_uploader.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';
import 'package:montra_mobile/features/price_book/data/price_book_api.dart';
import 'package:montra_mobile/features/things_i_own/data/things_i_own_api.dart';

import '../../helpers/files_fakes.dart';
import '../../helpers/finance_fakes.dart';
import '../../helpers/price_book_fakes.dart' show MockPriceBookApi, vehicleFuel;
import '../../helpers/router_app.dart';
import '../../helpers/things_i_own_fakes.dart';

/// Things I Own: accessories (the "Accessory of" picker on the edit form,
/// the Accessories section with link and unlink, the coded refusals),
/// job cards attached to a new service, and the vehicle's "Fuel and
/// mileage" link to My Price Book.
void main() {
  late MockThingsIOwnApi api;
  late MockLabelsApi labels;
  late MockFileUploader uploader;
  late FakeFileSource source;
  late MockPriceBookApi priceBook;

  setUpAll(() {
    registerFinanceFallbacks();
    registerFileFallbacks();
    registerThingsIOwnFallbacks();
    registerFallbackValue(
      const OwnedServiceInput(version: 1, kind: OwnedServiceInputKind.repair),
    );
  });

  /// The user's active items: this phone (own-1), a laptop that is free
  /// (own-3), a case already an accessory (own-2), a TV with accessories
  /// of its own (own-4) and a charger (own-5).
  List<OwnedItem> choices() => <OwnedItem>[
    ownedItem(),
    ownedItem(id: 'own-3', name: 'Laptop', version: 7),
    ownedItem(id: 'own-2', name: 'Phone case', parentItemId: 'own-1'),
    ownedItem(id: 'own-4', name: 'Television', accessoryCount: 2),
    ownedItem(id: 'own-5', name: 'Charger', version: 2),
  ];

  setUp(() {
    api = MockThingsIOwnApi();
    labels = MockLabelsApi();
    uploader = MockFileUploader();
    source = FakeFileSource();
    priceBook = MockPriceBookApi();
    stubLabels(
      labels,
      categories: <CategoryDto>[category(id: 'cat-1', name: 'Electronics')],
    );
    when(
      () => api.list(
        filter: any(named: 'filter'),
        status: any(named: 'status'),
        room: any(named: 'room'),
        categoryId: any(named: 'categoryId'),
        q: any(named: 'q'),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer((_) async => CursorPage<OwnedItem>(choices(), null));
    when(() => api.rooms()).thenAnswer((_) async => <String>['Bedroom']);
    when(() => api.get('own-1')).thenAnswer((_) async => ownedDetail());
    when(() => priceBook.vehicleFuel(any()))
        .thenAnswer((_) async => vehicleFuel());
  });

  List<Override> overrides() => <Override>[
    thingsIOwnApiProvider.overrideWithValue(api),
    labelsApiProvider.overrideWithValue(labels),
    fileDownloaderProvider.overrideWithValue(MockFileDownloader()),
    fileExporterProvider.overrideWithValue(FakeFileExporter()),
    fileUploaderProvider.overrideWithValue(uploader),
    fileSourceProvider.overrideWithValue(source),
    priceBookApiProvider.overrideWithValue(priceBook),
  ];

  Future<GoRouter> pump(WidgetTester tester, String location) async {
    tester.view.physicalSize = const Size(1200, 6000);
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

  Future<void> tap(WidgetTester tester, Finder f) async {
    await tester.ensureVisible(f.last);
    await tester.pumpAndSettle();
    await tester.tap(f.last);
    await tester.pumpAndSettle();
  }

  Future<void> tapText(WidgetTester tester, String text) =>
      tap(tester, find.text(text));

  /// The rows of the open selection sheet.
  List<String> sheetRows(WidgetTester tester) => <String>[
    for (final ListTile t in tester.widgetList<ListTile>(
      find.descendant(
        of: find.byType(BottomSheet),
        matching: find.byType(ListTile),
      ),
    ))
      if (t.title case final Text text) text.data ?? '',
  ];

  group('"Accessory of" on the edit form', () {
    testWidgets('offers other items that are not accessories and links one', (
      WidgetTester tester,
    ) async {
      when(() => api.update('own-1', any()))
          .thenAnswer((_) async => ownedDetail(version: 4));
      await pump(tester, '/things-i-own/items/own-1/edit');
      expect(find.text('Not an accessory'), findsOneWidget);
      await tap(
        tester,
        find.widgetWithText(InkWell, 'Accessory of (optional)'),
      );
      final List<String> rows = sheetRows(tester);
      expect(rows, containsAll(<String>['Laptop', 'Television', 'Charger']));
      expect(rows, isNot(contains('Pixel phone')));
      expect(rows, isNot(contains('Phone case')));

      await tapText(tester, 'Laptop');
      await tapText(tester, 'Save');
      final OwnedItemPatch patch =
          verify(() => api.update('own-1', captureAny())).captured.single
              as OwnedItemPatch;
      expect(patch.version, 3);
      expect(patch.parentItemId, 'own-3');
      expect(patch.clear, isNull);
    });

    testWidgets('"Not an accessory" clears the parent', (
      WidgetTester tester,
    ) async {
      when(() => api.get('own-1')).thenAnswer(
        (_) async => ownedDetail(
          parent: ownedRefJson(id: 'own-3', name: 'Laptop', version: 7),
        ),
      );
      when(() => api.update('own-1', any()))
          .thenAnswer((_) async => ownedDetail(version: 4));
      await pump(tester, '/things-i-own/items/own-1/edit');
      expect(find.text('Laptop'), findsOneWidget);
      await tap(
        tester,
        find.widgetWithText(InkWell, 'Accessory of (optional)'),
      );
      await tapText(tester, 'Not an accessory');
      await tapText(tester, 'Save');
      final OwnedItemPatch patch =
          verify(() => api.update('own-1', captureAny())).captured.single
              as OwnedItemPatch;
      expect(patch.parentItemId, isNull);
      expect(patch.clear, <OwnedItemPatchClearItem>[
        OwnedItemPatchClearItem.parentItemId,
      ]);
      expect(patch.toJson()['clear'], <String>['parent_item_id']);
    });

    testWidgets('an item with accessories cannot become one', (
      WidgetTester tester,
    ) async {
      when(() => api.get('own-1')).thenAnswer(
        (_) async =>
            ownedDetail(accessories: <Map<String, Object?>>[ownedRefJson()]),
      );
      await pump(tester, '/things-i-own/items/own-1/edit');
      expect(
        find.text(
          'This item has 1 accessory of its own, so it can’t be an accessory '
          'of another item.',
        ),
        findsOneWidget,
      );
      await tap(
        tester,
        find.widgetWithText(InkWell, 'Accessory of (optional)'),
      );
      expect(find.byType(BottomSheet), findsNothing);
    });

    testWidgets('a refused parent is explained under the field', (
      WidgetTester tester,
    ) async {
      when(() => api.update('own-1', any())).thenThrow(
        serverError(
          ErrorObjectCode.validationError,
          details: const <Detail>[
            Detail(
              field: 'body.parent_item_id',
              code: 'accessory_parent_is_accessory',
              message: 'x',
            ),
          ],
        ),
      );
      await pump(tester, '/things-i-own/items/own-1/edit');
      await tap(
        tester,
        find.widgetWithText(InkWell, 'Accessory of (optional)'),
      );
      await tapText(tester, 'Charger');
      await tapText(tester, 'Save');
      expect(
        find.text('That item is an accessory itself. Choose the main item.'),
        findsOneWidget,
      );
    });
  });

  group('Accessories on the item', () {
    testWidgets('lists accessories with price and status, and opens one', (
      WidgetTester tester,
    ) async {
      when(() => api.get('own-1')).thenAnswer(
        (_) async =>
            ownedDetail(accessories: <Map<String, Object?>>[ownedRefJson()]),
      );
      when(() => api.get('own-2'))
          .thenAnswer((_) async => ownedDetail(id: 'own-2'));
      final SemanticsHandle semantics = tester.ensureSemantics();
      final GoRouter router = await pump(tester, '/things-i-own/items/own-1');
      expect(find.text('Accessories'), findsOneWidget);
      expect(find.text('Phone case'), findsOneWidget);
      expect(find.text('₹800.00'), findsOneWidget);
      expect(find.bySemanticsLabel('Unlink Phone case'), findsOneWidget);
      await tapText(tester, 'Phone case');
      expect(router.state.uri.path, '/things-i-own/items/own-2');
      semantics.dispose();
    });

    testWidgets('links a free item with that item\'s version; both reload', (
      WidgetTester tester,
    ) async {
      when(() => api.update('own-5', any()))
          .thenAnswer((_) async => ownedDetail(id: 'own-5', version: 3));
      await pump(tester, '/things-i-own/items/own-1');
      expect(find.text('No accessories linked yet.'), findsOneWidget);
      await tap(
        tester,
        find.widgetWithText(OutlinedButton, 'Link an accessory'),
      );
      final List<String> rows = sheetRows(tester);
      // Not itself, not an accessory already, not one with accessories.
      expect(rows, containsAll(<String>['Laptop', 'Charger']));
      expect(rows, isNot(contains('Pixel phone')));
      expect(rows, isNot(contains('Phone case')));
      expect(rows, isNot(contains('Television')));

      await tapText(tester, 'Charger');
      final OwnedItemPatch patch =
          verify(() => api.update('own-5', captureAny())).captured.single
              as OwnedItemPatch;
      expect(patch.version, 2);
      expect(patch.parentItemId, 'own-1');
      expect(find.text('Accessory linked.'), findsOneWidget);
      // This item is read again (its cost of ownership changed).
      verify(() => api.get('own-1')).called(2);
    });

    testWidgets('the parent of an accessory is not offered', (
      WidgetTester tester,
    ) async {
      when(() => api.get('own-3'))
          .thenAnswer((_) async => ownedDetail(id: 'own-3', name: 'Laptop'));
      await pump(tester, '/things-i-own/items/own-3');
      await tap(
        tester,
        find.widgetWithText(OutlinedButton, 'Link an accessory'),
      );
      final List<String> rows = sheetRows(tester);
      expect(rows, contains('Pixel phone'));
      expect(rows, isNot(contains('Laptop')));
    });

    testWidgets('unlinks with the accessory\'s version and clear', (
      WidgetTester tester,
    ) async {
      when(() => api.get('own-1')).thenAnswer(
        (_) async =>
            ownedDetail(accessories: <Map<String, Object?>>[ownedRefJson()]),
      );
      when(() => api.update('own-2', any()))
          .thenAnswer((_) async => ownedDetail(id: 'own-2', version: 6));
      await pump(tester, '/things-i-own/items/own-1');
      await tap(tester, find.widgetWithText(TextButton, 'Unlink'));
      expect(find.text('Unlink this accessory?'), findsOneWidget);
      await tap(tester, find.widgetWithText(FilledButton, 'Unlink'));
      final OwnedItemPatch patch =
          verify(() => api.update('own-2', captureAny())).captured.single
              as OwnedItemPatch;
      expect(patch.version, 5);
      expect(patch.toJson(), <String, Object?>{
        'clear': <String>['parent_item_id'],
        'version': 5,
      });
      expect(find.text('Accessory unlinked.'), findsOneWidget);
    });

    testWidgets('a coded refusal is shown in words', (
      WidgetTester tester,
    ) async {
      when(() => api.update('own-3', any())).thenThrow(
        serverError(
          ErrorObjectCode.validationError,
          details: const <Detail>[
            Detail(
              field: 'body.parent_item_id',
              code: 'accessory_has_accessories',
              message: 'x',
            ),
          ],
        ),
      );
      await pump(tester, '/things-i-own/items/own-1');
      await tap(
        tester,
        find.widgetWithText(OutlinedButton, 'Link an accessory'),
      );
      await tapText(tester, 'Laptop');
      expect(
        find.text(
          'This item has accessories of its own, so it can’t be an accessory.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('an accessory has no "Link an accessory"', (
      WidgetTester tester,
    ) async {
      when(() => api.get('own-1')).thenAnswer(
        (_) async => ownedDetail(
          parent: ownedRefJson(id: 'own-3', name: 'Laptop'),
        ),
      );
      await pump(tester, '/things-i-own/items/own-1');
      expect(find.text('Link an accessory'), findsNothing);
      expect(find.text('Accessory of'), findsOneWidget);
    });
  });

  testWidgets('job cards are attached to a new service', (
    WidgetTester tester,
  ) async {
    source
      ..enqueue(pickedFile(name: 'card.pdf', mimeType: 'application/pdf'))
      ..enqueue(pickedFile(name: 'card-2.jpg'));
    int n = 0;
    when(
      () => uploader.upload(
        any(),
        any(),
        onStage: any(named: 'onStage'),
        onProgress: any(named: 'onProgress'),
        cancelToken: any(named: 'cancelToken'),
      ),
    ).thenAnswer((Invocation i) async {
      final PickedFile f = i.positionalArguments.first as PickedFile;
      n++;
      return fileDto(id: 'jc-$n', purpose: 'owned_item_document', name: f.name);
    });
    when(() => api.addService('own-1', any(), key: any(named: 'key')))
        .thenAnswer((_) async => ownedDetail(version: 4));
    await pump(tester, '/things-i-own/items/own-1');
    await tapText(tester, 'Add service or repair');
    await tapText(tester, 'Add a job card');
    await tapText(tester, 'Choose a file');
    expect(find.text('Job card: card.pdf'), findsOneWidget);
    await tapText(tester, 'Add a job card');
    await tapText(tester, 'Choose a file');
    expect(find.text('Job card: card-2.jpg'), findsOneWidget);
    expect(
      source.requests.map(((FileOrigin, UploadPurpose) r) => r.$2).toSet(),
      <UploadPurpose>{UploadPurpose.ownedItemDocument},
    );
    await tap(tester, find.widgetWithText(FilledButton, 'Save'));
    final OwnedServiceInput sent =
        verify(
              () =>
                  api.addService('own-1', captureAny(), key: any(named: 'key')),
            ).captured.single
            as OwnedServiceInput;
    expect(sent.toJson()['documents'], <Map<String, Object?>>[
      <String, Object?>{'file_id': 'jc-1', 'kind': 'job_card'},
      <String, Object?>{'file_id': 'jc-2', 'kind': 'job_card'},
    ]);
    expect(find.text('Service saved.'), findsOneWidget);
  });

  group('vehicle', () {
    testWidgets('a vehicle links to its fuel and mileage', (
      WidgetTester tester,
    ) async {
      when(() => api.get('own-1')).thenAnswer(
        (_) async => ownedDetail(
          usageSettings: <String, Object?>{'method': 'readings', 'unit': 'km'},
        ),
      );
      final GoRouter router = await pump(tester, '/things-i-own/items/own-1');
      expect(find.text('Fuel and mileage'), findsOneWidget);
      await tapText(tester, 'Fuel and mileage');
      expect(router.state.uri.path, '/price-book/vehicles/own-1');
    });

    testWidgets('other items have no fuel link', (WidgetTester tester) async {
      await pump(tester, '/things-i-own/items/own-1');
      expect(find.text('Fuel and mileage'), findsNothing);
    });
  });
}
