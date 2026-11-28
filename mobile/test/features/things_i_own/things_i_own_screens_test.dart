import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/features/gift_register/data/gift_register_api.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';
import 'package:montra_mobile/features/things_i_own/data/things_i_own_api.dart';
import 'package:montra_mobile/features/things_i_own/presentation/ownership_dashboard_card.dart';
import 'package:montra_mobile/features/things_i_own/presentation/track_prompt_card.dart';

import '../../helpers/files_fakes.dart';
import '../../helpers/finance_fakes.dart';
import '../../helpers/gift_register_fakes.dart'
    show MockGiftRegisterApi, giftFamilyJson;
import '../../helpers/router_app.dart';
import '../../helpers/test_app.dart';
import '../../helpers/things_i_own_fakes.dart';
import '../../helpers/think_twice_fakes.dart';

/// Things I Own screens: list, item detail (estimated labels and the cost
/// of ownership per currency), the item form (pre-fill, masked and secret
/// errors), the claim flow (no link until access), the inventory, the
/// settings, the dashboard widget and the "Track warranty?" prompt, with
/// their empty, error and not-found states, in English and Hindi at 200 %.
void main() {
  late MockThingsIOwnApi api;
  late MockLabelsApi labels;
  late MockFileDownloader downloader;
  late FakeFileExporter exporter;
  late MockGiftRegisterApi gifts;

  setUpAll(() {
    registerFinanceFallbacks();
    registerFileFallbacks();
    registerThingsIOwnFallbacks();
    registerFallbackValue(access());
  });

  setUp(() {
    api = MockThingsIOwnApi();
    labels = MockLabelsApi();
    downloader = MockFileDownloader();
    exporter = FakeFileExporter();
    gifts = MockGiftRegisterApi();
    when(
      () => gifts.families(
        registerId: any(named: 'registerId'),
        query: any(named: 'query'),
        status: any(named: 'status'),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => CursorPage<GiftFamily>(<GiftFamily>[
        GiftFamily.fromJson(giftFamilyJson()),
      ], null),
    );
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
    ).thenAnswer(
      (_) async => CursorPage<OwnedItem>(<OwnedItem>[ownedItem()], null),
    );
    when(() => api.rooms()).thenAnswer((_) async => <String>['Bedroom']);
    when(() => api.get('own-1')).thenAnswer((_) async => ownedDetail());
  });

  List<Override> overrides() => <Override>[
    thingsIOwnApiProvider.overrideWithValue(api),
    labelsApiProvider.overrideWithValue(labels),
    fileDownloaderProvider.overrideWithValue(downloader),
    fileExporterProvider.overrideWithValue(exporter),
    giftRegisterApiProvider.overrideWithValue(gifts),
  ];

  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
    bool tall = true,
  }) async {
    if (tall) {
      tester.view.physicalSize = const Size(1200, 6000);
      tester.view.devicePixelRatio = 1.5;
      addTearDown(tester.view.reset);
    }
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: overrides(),
      locale: locale,
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  Future<void> tapText(WidgetTester tester, String text) async {
    final Finder f = find.text(text).last;
    await tester.ensureVisible(f);
    await tester.pumpAndSettle();
    await tester.tap(f);
    await tester.pumpAndSettle();
  }

  /// Taps the selector field labelled [label] (the label itself floats
  /// over the field and does not take taps).
  Future<void> tapField(WidgetTester tester, String label) async {
    final Finder f = find.widgetWithText(InkWell, label).last;
    await tester.ensureVisible(f);
    await tester.pumpAndSettle();
    await tester.tap(f);
    await tester.pumpAndSettle();
  }

  group('list', () {
    testWidgets('shows items with badges, filters and opens an item', (
      WidgetTester tester,
    ) async {
      final SemanticsHandle semantics = tester.ensureSemantics();
      final GoRouter router = await pump(tester, '/things-i-own');
      expect(find.text('Things I Own'), findsOneWidget);
      expect(find.text('Pixel phone'), findsOneWidget);
      expect(find.text('Returnable'), findsOneWidget);
      expect(find.text('In warranty'), findsOneWidget);
      for (final String f in <String>[
        'Returnable now',
        'Warranty ending in 60 days',
        'Service due',
        'Ended',
      ]) {
        expect(find.widgetWithText(ChoiceChip, f), findsOneWidget);
      }
      await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
      await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));

      await tester.ensureVisible(
        find.widgetWithText(ChoiceChip, 'Service due'),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(ChoiceChip, 'Service due'));
      await tester.pumpAndSettle();
      verify(
        () => api.list(
          filter: 'service_due',
          room: any(named: 'room'),
          q: any(named: 'q'),
          cursor: any(named: 'cursor'),
        ),
      ).called(1);

      await tester.tap(find.widgetWithText(FilterChip, 'Bedroom'));
      await tester.pumpAndSettle();
      verify(
        () => api.list(
          filter: 'service_due',
          room: 'Bedroom',
          q: any(named: 'q'),
          cursor: any(named: 'cursor'),
        ),
      ).called(1);

      await tester.tap(find.text('Pixel phone'));
      await tester.pumpAndSettle();
      expect(router.state.uri.path, '/things-i-own/items/own-1');
      semantics.dispose();
    });

    testWidgets('each filter has its own empty state', (
      WidgetTester tester,
    ) async {
      when(
        () => api.list(
          filter: any(named: 'filter'),
          room: any(named: 'room'),
          q: any(named: 'q'),
          cursor: any(named: 'cursor'),
        ),
      ).thenAnswer(
        (_) async => const CursorPage<OwnedItem>(<OwnedItem>[], null),
      );
      when(() => api.rooms()).thenAnswer((_) async => <String>[]);
      await pump(tester, '/things-i-own?filter=returnable');
      expect(find.text('Nothing to return'), findsOneWidget);
      await tester.ensureVisible(find.widgetWithText(ChoiceChip, 'In use'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(ChoiceChip, 'In use'));
      await tester.pumpAndSettle();
      expect(find.text('Nothing tracked yet'), findsOneWidget);
      expect(find.text('Track your first item'), findsOneWidget);
    });

    testWidgets('a failure shows the error with a retry', (
      WidgetTester tester,
    ) async {
      when(
        () => api.list(
          filter: any(named: 'filter'),
          room: any(named: 'room'),
          q: any(named: 'q'),
          cursor: any(named: 'cursor'),
        ),
      ).thenThrow(offline);
      await pump(tester, '/things-i-own');
      expect(find.text('Try again'), findsOneWidget);
    });
  });

  group('detail', () {
    testWidgets('labels estimated figures and itemizes the cost per currency', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/things-i-own/items/own-1');
      // Badges.
      expect(find.text('Returnable'), findsOneWidget);
      expect(find.text('In warranty'), findsOneWidget);
      // Cost of ownership: one total per currency, never added, each part
      // itemized.
      expect(find.text('Total in INR'), findsOneWidget);
      expect(find.text('Total in USD'), findsOneWidget);
      expect(find.textContaining('61,500.00'), findsWidgets);
      expect(find.text('Purchase'), findsOneWidget);
      expect(find.text('Service or repair · repair'), findsOneWidget);
      // The part, and the cover itself.
      expect(find.text('Insurance · SafeCover'), findsNWidgets(2));
      expect(
        find.text(
          'Each currency is shown on its own and never added together.',
        ),
        findsOneWidget,
      );
      // Cost per use: the falling curve's text with "down from … in month
      // one", the estimated label and the excluded currency.
      expect(find.textContaining('down from'), findsOneWidget);
      expect(find.textContaining('in month one'), findsOneWidget);
      expect(
        find.textContaining('About 40 uses since purchase (estimated)'),
        findsOneWidget,
      );
      expect(find.textContaining('Costs in USD are not counted'), findsOne);
      // Value from depreciation and cost per use: both say "estimated".
      expect(find.text('estimated'), findsNWidgets(2));
      expect(find.text('Straight-line depreciation'), findsOneWidget);
      // The curve has a text alternative.
      await tapText(tester, 'Show as a list');
      expect(find.text('2 uses'), findsOneWidget);
      expect(find.text('40 uses'), findsOneWidget);
      // Timeline.
      expect(find.text('Bought'), findsOneWidget);
    });

    testWidgets('without estimates nothing is labelled estimated', (
      WidgetTester tester,
    ) async {
      when(() => api.get('own-1')).thenAnswer(
        (_) async => ownedDetail(estimatedUses: false, estimatedValue: false),
      );
      await pump(tester, '/things-i-own/items/own-1');
      expect(find.text('estimated'), findsNothing);
      expect(find.text('Used it'), findsOneWidget);
    });

    testWidgets('an item the user may not see is not found', (
      WidgetTester tester,
    ) async {
      when(() => api.get('own-404'))
          .thenThrow(serverError(ErrorObjectCode.notFound, status: 404));
      await pump(tester, '/things-i-own/items/own-404');
      expect(find.text('Item not found'), findsOneWidget);
    });

    testWidgets('"Used it" sends a check-in with an idempotency key', (
      WidgetTester tester,
    ) async {
      when(() => api.get('own-1'))
          .thenAnswer((_) async => ownedDetail(estimatedUses: false));
      when(() => api.checkIn('own-1', any(), key: any(named: 'key')))
          .thenAnswer((_) async => ownedDetail(estimatedUses: false));
      await pump(tester, '/things-i-own/items/own-1');
      await tapText(tester, 'Used it');
      final String key =
          verify(
                () =>
                    api.checkIn('own-1', any(), key: captureAny(named: 'key')),
              ).captured.single
              as String;
      expect(key.length, greaterThanOrEqualTo(8));
      expect(find.text('Use recorded.'), findsOneWidget);
    });

    testWidgets('a stale action reloads the item and says so', (
      WidgetTester tester,
    ) async {
      when(() => api.repair('own-1', version: any(named: 'version')))
          .thenThrow(serverError(ErrorObjectCode.versionConflict, status: 409));
      await pump(tester, '/things-i-own/items/own-1');
      // The item's menu in the app bar (sections have their own).
      await tester.tap(
        find.descendant(
          of: find.byType(AppBar),
          matching: find.byTooltip('More options'),
        ),
      );
      await tester.pumpAndSettle();
      await tapText(tester, 'Send for repair');
      final int sent =
          verify(
                () =>
                    api.repair('own-1', version: captureAny(named: 'version')),
              ).captured.single
              as int;
      expect(sent, ownedDetail().version);
      expect(find.textContaining('changed somewhere else'), findsOneWidget);
      expect(find.text('Marked in repair.'), findsNothing);
      verify(() => api.get('own-1')).called(2);
    });

    testWidgets('the regret check is answered with the wishlist version', (
      WidgetTester tester,
    ) async {
      when(() => api.get('own-1')).thenAnswer(
        (_) async => ownedDetail(
          wishlist: <String, Object?>{
            'wishlist_item_id': 'w-1',
            'wishlist_version': 7,
            'status': 'bought',
            'regret_due_on': '2026-12-01',
          },
        ),
      );
      when(() => api.answerRegretCheck('w-1', any()))
          .thenAnswer((_) async => wishlistDetail(status: 'reviewed'));
      await pump(tester, '/things-i-own/items/own-1');
      expect(find.text('Regret check'), findsOneWidget);
      await tapText(tester, 'Worth it');
      final WishlistReviewInput? sent = await _captureReview(
        tester,
        api,
        () => tapText(tester, 'Save answer'),
      );
      expect(sent?.version, 7);
      expect(sent?.answer, WishlistReviewInputAnswer.worthIt);
    });

    for (final Locale locale in const <Locale>[Locale('en'), Locale('hi')]) {
      testWidgets('given away: recorded as a gift on the own register with '
          'the purchase price as the estimate ($locale)', (
        WidgetTester tester,
      ) async {
        final bool hi = locale.languageCode == 'hi';
        final OwnedItemDetail ended = ownedDetail(
          status: 'given_away',
          disposal: <String, Object?>{
            'kind': 'given_away',
            'on': '2026-11-10',
            'gift_id': 'gift-9',
            'created_at': '2026-11-10T08:00:00Z',
          },
        );
        when(() => api.end('own-1', any(), key: any(named: 'key')))
            .thenAnswer((_) async {
              when(() => api.get('own-1')).thenAnswer((_) async => ended);
              return ended;
            });
        final GoRouter router = await pump(
          tester,
          '/things-i-own/items/own-1',
          locale: locale,
        );
        await tester.tap(
          find.descendant(
            of: find.byType(AppBar),
            matching: find.byTooltip(hi ? 'और विकल्प' : 'More options'),
          ),
        );
        await tester.pumpAndSettle();
        await tapText(tester, hi ? 'जीवन का अंत' : 'End of life');
        await tapText(tester, hi ? 'दे दी' : 'Given away');
        // Off by default: no gift fields until asked.
        expect(
          find.text(hi ? 'अनुमानित मूल्य' : 'Estimated value'),
          findsNothing,
        );
        await tapText(
          tester,
          hi
              ? 'गिफ़्ट रजिस्टर में दिए गए उपहार के रूप में भी दर्ज करें'
              : 'Also record as a gift given in the Gift Register',
        );
        final Finder value = find.widgetWithText(
          TextFormField,
          hi ? 'अनुमानित मूल्य' : 'Estimated value',
        );
        expect(value, findsOneWidget);
        expect(
          tester.widget<TextFormField>(value).controller?.text,
          '60000.00',
        );
        // A family is required.
        await tapText(tester, hi ? 'दर्ज करें' : 'Record');
        expect(
          find.text(
            hi
                ? 'उपहार के लिए कोई परिवार चुनें या नाम लिखें।'
                : 'Choose a family or type a name for the gift.',
          ),
          findsOneWidget,
        );
        verifyNever(() => api.end(any(), any(), key: any(named: 'key')));
        await tapField(tester, hi ? 'किसे दिया' : 'Given to');
        await tapText(tester, 'Sharma family');
        // The picker lists the user's own register (no register_id).
        verify(
          () => gifts.families(
            registerId: null,
            query: any(named: 'query'),
            status: 'active',
            cursor: any(named: 'cursor'),
            limit: any(named: 'limit'),
          ),
        ).called(greaterThanOrEqualTo(1));
        await tapText(tester, hi ? 'दर्ज करें' : 'Record');
        final OwnedEndInput sent =
            verify(() => api.end('own-1', captureAny(), key: any(named: 'key')))
                    .captured
                    .single
                as OwnedEndInput;
        expect(sent.kind, OwnedEndInputKind.givenAway);
        expect(sent.recordGift?.familyId, 'fam-1');
        expect(sent.recordGift?.familyName, isNull);
        expect(sent.recordGift?.estimatedValue, '60000.00');
        expect(sent.recordGift?.currency, 'INR');
        // The end-of-life section links to the Gift Register.
        await tapText(
          tester,
          hi ? 'दिए गए उपहार के रूप में दर्ज' : 'Recorded as a gift given',
        );
        expect(router.state.uri.path, '/gifts');
      });
    }

    testWidgets('a gift that cannot be recorded explains which field', (
      WidgetTester tester,
    ) async {
      when(() => api.end('own-1', any(), key: any(named: 'key'))).thenThrow(
        serverError(
          ErrorObjectCode.validationError,
          status: 422,
          details: <Detail>[
            const Detail(
              field: 'body.record_gift.estimated_value',
              message: 'Enter the item\'s estimated value.',
            ),
          ],
        ),
      );
      await pump(tester, '/things-i-own/items/own-1');
      await tester.tap(
        find.descendant(
          of: find.byType(AppBar),
          matching: find.byTooltip('More options'),
        ),
      );
      await tester.pumpAndSettle();
      await tapText(tester, 'End of life');
      await tapText(tester, 'Given away');
      await tapText(tester, 'Also record as a gift given in the Gift Register');
      await tapField(tester, 'Given to');
      await tapText(tester, 'Sharma family');
      await tapText(tester, 'Record');
      expect(
        find.text("Enter the item's estimated value (more than zero)."),
        findsOneWidget,
      );
    });

    testWidgets('a lent item links to its loan and cannot end here', (
      WidgetTester tester,
    ) async {
      when(() => api.get('own-1')).thenAnswer(
        (_) async => ownedDetail(
          status: 'lent',
          loan: <String, Object?>{
            'item_loan_id': 'loan-1',
            'status': 'lent',
            'due_back_on': '2026-12-01',
          },
        ),
      );
      final GoRouter router = await pump(tester, '/things-i-own/items/own-1');
      expect(find.textContaining('Lent through Lend & Borrow'), findsOne);
      await tester.tap(find.byTooltip('More options').first);
      await tester.pumpAndSettle();
      expect(find.text('End of life'), findsNothing);
      await tester.tapAt(Offset.zero);
      await tester.pumpAndSettle();
      await tapText(tester, 'Open the loan');
      expect(router.state.uri.path, '/lend-borrow/items/loan-1');
    });
  });

  group('form', () {
    testWidgets('pre-fills from an expense and creates with its share', (
      WidgetTester tester,
    ) async {
      when(
        () => api.prefill(
          transactionId: 'tx-1',
          receiptId: any(named: 'receiptId'),
          wishlistItemId: any(named: 'wishlistItemId'),
        ),
      ).thenAnswer((_) async => prefillFromTransaction());
      when(() => api.create(any(), key: any(named: 'key')))
          .thenAnswer((_) async => ownedDetail(id: 'own-new'));
      when(() => api.get('own-new'))
          .thenAnswer((_) async => ownedDetail(id: 'own-new'));
      final GoRouter router = await pump(
        tester,
        '/things-i-own/new?transaction_id=tx-1',
      );
      expect(find.text('From your expense'), findsOneWidget);
      expect(find.text('Air conditioner'), findsOneWidget);
      expect(
        find.textContaining('Already tracked from it: Stabilizer'),
        findsOne,
      );
      expect(find.textContaining('Other items already use'), findsOneWidget);
      expect(
        find.textContaining("The receipt's 2 pages become the invoice."),
        findsOneWidget,
      );
      await tapText(tester, '10 days');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Warranty in months (optional)'),
        '24',
      );
      await tapText(tester, 'Save item');
      final OwnedItemInput input =
          verify(() => api.create(captureAny(), key: any(named: 'key')))
                  .captured
                  .single
              as OwnedItemInput;
      expect(input.transactionId, 'tx-1');
      expect(input.currency, isNull);
      expect(input.price, '40000.00');
      expect(input.returnWindowDays, 10);
      expect(input.warrantyMonths, 24);
      expect(input.warrantyStarts, OwnedItemInputWarrantyStarts.purchase);
      expect(router.state.uri.path, '/things-i-own/items/own-new');
    });

    testWidgets('editing can remove the return window and the warranty', (
      WidgetTester tester,
    ) async {
      when(() => api.update('own-1', any()))
          .thenAnswer((_) async => ownedDetail(version: 4));
      await pump(tester, '/things-i-own/items/own-1/edit');
      await tapText(tester, 'None');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Warranty in months (optional)'),
        '',
      );
      await tapText(tester, 'Save');
      final OwnedItemPatch patch =
          verify(() => api.update('own-1', captureAny())).captured.single
              as OwnedItemPatch;
      expect(patch.version, 3);
      expect(patch.returnWindowDays, 0);
      expect(patch.warrantyMonths, 0);
      expect(patch.name, isNull);
    });

    testWidgets('editing shows how uses are counted and sends only changes', (
      WidgetTester tester,
    ) async {
      when(() => api.update('own-1', any()))
          .thenAnswer((_) async => ownedDetail(version: 4));
      await pump(tester, '/things-i-own/items/own-1/edit');
      // The estimate comes from the item's usage settings.
      expect(find.widgetWithText(TextFormField, '5'), findsOneWidget);
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Name'),
        'Pixel',
      );
      await tapText(tester, 'Save');
      OwnedItemPatch patch =
          verify(() => api.update('own-1', captureAny())).captured.single
              as OwnedItemPatch;
      expect(patch.name, 'Pixel');
      expect(patch.usageMethod, isNull);
      expect(patch.usageEstimateCount, isNull);

      await pump(tester, '/things-i-own/items/own-1/edit');
      await tester.enterText(find.widgetWithText(TextFormField, '5'), '3');
      await tapText(tester, 'Month');
      await tapText(tester, 'Save');
      patch =
          verify(() => api.update('own-1', captureAny())).captured.single
              as OwnedItemPatch;
      expect(patch.usageMethod, OwnedItemPatchUsageMethod.estimated);
      expect(patch.usageEstimateCount, 3);
      expect(
        patch.usageEstimatePeriod,
        OwnedItemPatchUsageEstimatePeriod.month,
      );
    });

    testWidgets('a policy reference keeps the last 4 letters or digits', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/things-i-own/new');
      await tapText(tester, 'Add extended warranty or insurance');
      await tester.enterText(
        find.widgetWithText(
          TextFormField,
          'Last 4 characters of the policy number (optional)',
        ),
        '12-4',
      );
      await tapText(tester, 'Save');
      expect(
        find.text(
          'Keep only the last 4 letters or digits of the policy number.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('a card number in the serial is refused under the field', (
      WidgetTester tester,
    ) async {
      when(() => api.create(any(), key: any(named: 'key'))).thenThrow(
        serverError(
          ErrorObjectCode.validationError,
          details: const <Detail>[
            Detail(
              field: 'body.serial_number',
              code: 'contains_secret',
              message: 'Never store card numbers.',
            ),
          ],
        ),
      );
      await pump(tester, '/things-i-own/new');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Name'),
        'Laptop',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Price'),
        '1000',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Serial number (optional)'),
        '4111111111111111',
      );
      await tapText(tester, 'Save item');
      expect(
        find.text(
          'Remove card numbers, PINs, one-time codes and passwords before '
          'sending.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('an already tracked purchase offers the tracked item', (
      WidgetTester tester,
    ) async {
      when(
        () => api.prefill(
          transactionId: any(named: 'transactionId'),
          receiptId: any(named: 'receiptId'),
          wishlistItemId: 'w-1',
        ),
      ).thenAnswer(
        (_) async => OwnedItemPrefill.fromJson(<String, Object?>{
          'wishlist_item_id': 'w-1',
          'name': 'Headphones',
          'price': moneyJson('2000.00'),
          'existing_items': <Object?>[],
          'invoice_file_ids': <String>[],
        }),
      );
      when(() => api.create(any(), key: any(named: 'key'))).thenThrow(
        serverError(
          ErrorObjectCode.conflict,
          status: 409,
          details: const <Detail>[
            Detail(
              code: 'already_tracked',
              message: 'Already tracked.',
              params: <String, String>{'owned_item_id': 'own-1'},
            ),
          ],
        ),
      );
      final GoRouter router = await pump(
        tester,
        '/things-i-own/new?wishlist_item_id=w-1',
      );
      expect(find.text('From Think Twice'), findsOneWidget);
      await tapText(tester, 'Save item');
      expect(
        find.text('This purchase is already tracked in Things I Own.'),
        findsOneWidget,
      );
      await tapText(tester, 'View the tracked item');
      expect(router.state.uri.path, '/things-i-own/items/own-1');
    });
  });

  group('claim flow', () {
    testWidgets('creates a pack without a link, then downloads and shares', (
      WidgetTester tester,
    ) async {
      when(() => api.createClaimPack('own-1', any(), key: any(named: 'key')))
          .thenAnswer((_) async => OwnedClaimPack.fromJson(claimPackJson()));
      when(() => api.claimPackAccess('own-1', 'pack-1')).thenAnswer(
        (_) async => access(
          fileId: 'file-pack',
          filename: 'claim-pack.pdf',
          contentType: 'application/pdf',
        ),
      );
      when(() => downloader.fetch(any())).thenAnswer(
        (_) async => downloadedFile(
          name: 'claim-pack.pdf',
          mimeType: 'application/pdf',
          text: '%PDF',
        ),
      );
      await pump(tester, '/things-i-own/items/own-1/claim-pack');
      expect(
        find.text(
          'Always included: item name, model, purchase date, seller and '
          'warranty dates.',
        ),
        findsOneWidget,
      );
      // Untick the warranty card, tick the serial number.
      await tapText(tester, 'Warranty card');
      await tapText(tester, 'Serial number');
      await tapText(tester, 'Create claim pack');
      final OwnedClaimPackInput input =
          verify(
                () => api.createClaimPack(
                  'own-1',
                  captureAny(),
                  key: any(named: 'key'),
                ),
              ).captured.single
              as OwnedClaimPackInput;
      expect(input.parts, <OwnedClaimPackInputPartsItem>[
        OwnedClaimPackInputPartsItem.invoice,
        OwnedClaimPackInputPartsItem.serial,
      ]);
      expect(input.issueDescription, isNull);
      // No link until the user asks for it.
      expect(find.text('Claim pack ready'), findsOneWidget);
      verifyNever(() => api.claimPackAccess(any(), any()));
      verifyNever(() => downloader.fetch(any()));
      expect(exporter.shared, isEmpty);

      await tapText(tester, 'Download and share');
      verify(() => api.claimPackAccess('own-1', 'pack-1')).called(1);
      expect(exporter.shared.single.name, 'claim-pack.pdf');
      expect(find.textContaining('http'), findsNothing);
    });

    testWidgets('an empty ticked part is named', (WidgetTester tester) async {
      when(() => api.createClaimPack('own-1', any(), key: any(named: 'key')))
          .thenThrow(
            serverError(
              ErrorObjectCode.domainRuleViolation,
              details: const <Detail>[
                Detail(
                  code: 'claim_part_empty',
                  message: 'Nothing to include.',
                  params: <String, String>{'part': 'warranty_card'},
                ),
              ],
            ),
          );
      await pump(tester, '/things-i-own/items/own-1/claim-pack');
      await tapText(tester, 'Create claim pack');
      expect(
        find.text(
          'There is nothing to include for Warranty card. Untick it or add it '
          'to the item first.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('the issue must be described when ticked', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/things-i-own/items/own-1/claim-pack');
      await tapText(tester, 'Description of the issue');
      await tapText(tester, 'Create claim pack');
      expect(find.text('Describe the issue, or untick it.'), findsOneWidget);
      verifyNever(
        () => api.createClaimPack(any(), any(), key: any(named: 'key')),
      );
    });
  });

  group('inventory', () {
    testWidgets('totals per currency with estimated labels, and export', (
      WidgetTester tester,
    ) async {
      when(
        () => api.inventory(
          groupBy: any(named: 'groupBy'),
          valuation: any(named: 'valuation'),
        ),
      ).thenAnswer((_) async => inventory());
      when(() => api.exportInventory(any(), key: any(named: 'key'))).thenAnswer(
        (_) async => InventoryExport.fromJson(<String, Object?>{
          'file_id': 'file-inv',
          'format': 'csv',
          'size_bytes': 100,
          'expires_at': '2026-11-24T10:00:00Z',
        }),
      );
      when(() => api.exportAccess('file-inv')).thenAnswer(
        (_) async => access(fileId: 'file-inv', filename: 'inventory.csv'),
      );
      when(() => downloader.fetch(any()))
          .thenAnswer((_) async => downloadedFile(name: 'inventory.csv'));
      await pump(tester, '/things-i-own/inventory');
      expect(find.text('Total for 2 items'), findsOneWidget);
      expect(find.text('In INR'), findsOneWidget);
      expect(find.text('In USD'), findsOneWidget);
      // INR total, the Bedroom INR total and the phone's value are
      // estimated; the USD figures are not.
      expect(find.text('estimated'), findsNWidgets(3));
      expect(find.textContaining('Serial SN-12345'), findsOneWidget);

      await tester.tap(find.widgetWithText(ChoiceChip, 'Category'));
      await tester.pumpAndSettle();
      verify(() => api.inventory(groupBy: 'category', valuation: 'value'))
          .called(1);

      await tapText(tester, 'Export CSV');
      final InventoryExportInput input =
          verify(
                () => api.exportInventory(captureAny(), key: any(named: 'key')),
              ).captured.single
              as InventoryExportInput;
      expect(input.format, InventoryExportInputFormat.csv);
      expect(exporter.shared.single.name, 'inventory.csv');
    });

    testWidgets('an empty inventory says so', (WidgetTester tester) async {
      when(
        () => api.inventory(
          groupBy: any(named: 'groupBy'),
          valuation: any(named: 'valuation'),
        ),
      ).thenAnswer((_) async => inventory(count: 0));
      await pump(tester, '/things-i-own/inventory');
      expect(find.text('Nothing in the inventory'), findsOneWidget);
    });
  });

  group('settings', () {
    testWidgets('saves the prompt rule with the version', (
      WidgetTester tester,
    ) async {
      when(() => api.settings()).thenAnswer((_) async => ownershipSettings());
      when(() => api.updateSettings(any()))
          .thenAnswer((_) async => ownershipSettings(version: 2));
      await pump(tester, '/things-i-own/settings');
      expect(
        find.textContaining('Electronics, Appliances, Furniture, Vehicles'),
        findsOneWidget,
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'From this amount'),
        '8000',
      );
      await tapText(tester, 'Save');
      final OwnershipSettingsInput input =
          verify(() => api.updateSettings(captureAny())).captured.single
              as OwnershipSettingsInput;
      expect(input.version, 1);
      expect(input.promptThreshold, '8000.00');
      expect(input.promptEnabled, isTrue);
      expect(find.text('Saved.'), findsOneWidget);
    });

    testWidgets('a stale save reloads and says so', (
      WidgetTester tester,
    ) async {
      when(() => api.settings()).thenAnswer((_) async => ownershipSettings());
      when(() => api.updateSettings(any()))
          .thenThrow(serverError(ErrorObjectCode.versionConflict, status: 409));
      await pump(tester, '/things-i-own/settings');
      await tapText(tester, 'Save');
      expect(find.textContaining('changed somewhere else'), findsOneWidget);
      verify(() => api.settings()).called(2);
    });
  });

  group('dashboard widget', () {
    Future<void> pumpCard(WidgetTester tester) async {
      await tester.pumpWidget(
        testApp(
          const Scaffold(
            body: SingleChildScrollView(
              child: OwnershipDashboardCard(title: 'Things I Own'),
            ),
          ),
          overrides: <Override>[...signedInOverrides(), ...overrides()],
        ),
      );
      await tester.pumpAndSettle();
    }

    testWidgets('shows coverage ending and service due', (
      WidgetTester tester,
    ) async {
      when(() => api.summary()).thenAnswer((_) async => ownershipSummary());
      await pumpCard(tester);
      expect(find.textContaining('3 items'), findsOneWidget);
      expect(find.textContaining('1 returnable'), findsOneWidget);
      expect(find.text('Pixel phone'), findsOneWidget);
      expect(find.textContaining('Return window'), findsOneWidget);
      expect(find.text('Split AC'), findsOneWidget);
    });

    testWidgets('invites a first item when empty', (WidgetTester tester) async {
      when(() => api.summary())
          .thenAnswer((_) async => ownershipSummary(active: 0));
      await pumpCard(tester);
      expect(find.textContaining('Track what you buy'), findsOneWidget);
    });

    testWidgets('a failure offers a retry', (WidgetTester tester) async {
      when(() => api.summary()).thenThrow(offline);
      await pumpCard(tester);
      expect(find.text('Try again'), findsOneWidget);
    });
  });

  group('Track warranty? prompt', () {
    Future<void> pumpPrompt(WidgetTester tester) async {
      await tester.pumpWidget(
        testApp(
          const Scaffold(
            body: SingleChildScrollView(
              child: TrackWarrantyPromptCard(transactionId: 'tx-1'),
            ),
          ),
          overrides: <Override>[...signedInOverrides(), ...overrides()],
        ),
      );
      await tester.pumpAndSettle();
    }

    testWidgets('shows the reason and can be dismissed for good', (
      WidgetTester tester,
    ) async {
      int calls = 0;
      when(() => api.trackPrompt('tx-1')).thenAnswer(
        (_) async => calls++ == 0
            ? trackPrompt()
            : trackPrompt(show: false, reason: 'dismissed'),
      );
      when(() => api.dismissTrackPrompt('tx-1')).thenAnswer((_) async {});
      await pumpPrompt(tester);
      expect(find.text('Track warranty?'), findsOneWidget);
      expect(
        find.textContaining('Why am I seeing this: a Electronics expense'),
        findsOneWidget,
      );
      expect(find.text('Track this item'), findsOneWidget);
      await tester.tap(find.text("Don't ask again"));
      await tester.pumpAndSettle();
      verify(() => api.dismissTrackPrompt('tx-1')).called(1);
      expect(find.text('Track warranty?'), findsNothing);
    });

    testWidgets('stays hidden when the rule says no', (
      WidgetTester tester,
    ) async {
      when(() => api.trackPrompt('tx-1')).thenAnswer(
        (_) async => trackPrompt(show: false, reason: 'below_threshold'),
      );
      await pumpPrompt(tester);
      expect(find.text('Track warranty?'), findsNothing);
    });
  });

  group('Hindi at 200 % text', () {
    setUp(() {
      when(
        () => api.inventory(
          groupBy: any(named: 'groupBy'),
          valuation: any(named: 'valuation'),
        ),
      ).thenAnswer((_) async => inventory());
      when(() => api.settings()).thenAnswer((_) async => ownershipSettings());
      when(() => api.get('own-1')).thenAnswer(
        (_) async => ownedDetail(
          claims: <Map<String, Object?>>[claimJson()],
          claimPacks: <Map<String, Object?>>[claimPackJson()],
          checkItNow: <String, Object?>{
            'ends_on': '2027-11-01',
            'items': <String>['any_issues', 'book_checkup'],
          },
        ),
      );
    });

    for (final String location in <String>[
      '/things-i-own',
      '/things-i-own/new',
      '/things-i-own/items/own-1',
      '/things-i-own/items/own-1/edit',
      '/things-i-own/items/own-1/claim-pack',
      '/things-i-own/inventory',
      '/things-i-own/settings',
    ]) {
      testWidgets('$location lays out without overflow', (
        WidgetTester tester,
      ) async {
        tester.view.physicalSize = const Size(1080, 2340);
        tester.view.devicePixelRatio = 3;
        tester.platformDispatcher.textScaleFactorTestValue = 2;
        addTearDown(tester.view.reset);
        addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
        await pump(tester, location, locale: const Locale('hi'), tall: false);
        expect(tester.takeException(), isNull);
      });
    }
  });
}

/// Runs [action] and returns the review input sent to Think Twice.
Future<WishlistReviewInput?> _captureReview(
  WidgetTester tester,
  MockThingsIOwnApi api,
  Future<void> Function() action,
) async {
  await action();
  final List<dynamic> captured = verify(
    () => api.answerRegretCheck('w-1', captureAny()),
  ).captured;
  return captured.isEmpty ? null : captured.last as WishlistReviewInput;
}
