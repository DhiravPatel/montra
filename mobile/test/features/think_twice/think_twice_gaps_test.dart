import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_uploader.dart';
import 'package:montra_mobile/features/accounts/application/accounts_providers.dart';
import 'package:montra_mobile/features/goals/application/goals_providers.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';
import 'package:montra_mobile/features/people/application/people_providers.dart';
import 'package:montra_mobile/features/think_twice/application/think_twice_providers.dart';
import 'package:montra_mobile/features/think_twice/data/think_twice_api.dart';
import 'package:montra_mobile/features/think_twice/presentation/think_twice_dashboard_card.dart';

import '../../helpers/files_fakes.dart';
import '../../helpers/finance_fakes.dart';
import '../../helpers/goals_fakes.dart';
import '../../helpers/people_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/test_app.dart';
import '../../helpers/think_twice_fakes.dart';

const String _onePixelPng =
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA'
    '60e6kgAAAABJRU5ErkJggg==';

/// Think Twice flows driven through the screens with fakes: linking and
/// recording the purchase, reopening and planning a skipped item, asking a
/// buddy (with and without sharing the decision), sharing the decision
/// later (and a stale version), what the buddy sees, party names, the
/// "Possible purchase found" badge and alerts setting, and the photo
/// field's location refusal.
void main() {
  late MockThinkTwiceApi api;
  late MockLabelsApi labels;
  late MockFileUploader uploader;
  late FakeFileSource source;

  setUpAll(() {
    registerFinanceFallbacks();
    registerThinkTwiceFallbacks();
    registerFileFallbacks();
  });

  setUp(() {
    api = MockThinkTwiceApi();
    labels = MockLabelsApi();
    uploader = MockFileUploader();
    source = FakeFileSource();
    stubLabels(
      labels,
      categories: <CategoryDto>[category(id: 'cat-1', name: 'Gadgets')],
    );
    when(
      () => api.list(
        tab: any(named: 'tab'),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => const CursorPage<WishlistItem>(<WishlistItem>[], null),
    );
    when(() => api.get('item-1')).thenAnswer((_) async => wishlistDetail());
    when(() => api.purchaseMatches('item-1'))
        .thenAnswer((_) async => <WishlistPurchaseMatch>[]);
  });

  List<Override> overrides() => <Override>[
    thinkTwiceApiProvider.overrideWithValue(api),
    labelsApiProvider.overrideWithValue(labels),
    thinkTwiceClockProvider.overrideWithValue(() => ttNow),
    fileUploaderProvider.overrideWithValue(uploader),
    fileSourceProvider.overrideWithValue(source),
    friendsProvider.overrideWith((Ref ref) async => <PublicProfile>[friend()]),
    usableAccountsProvider.overrideWith(
      (Ref ref) async => <AccountDto>[account()],
    ),
    goalsProvider.overrideWith(
      (Ref ref, String? status) async => <GoalDto>[goal()],
    ),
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

  Future<void> tap(WidgetTester tester, Finder f) async {
    await tester.ensureVisible(f.last);
    await tester.pumpAndSettle();
    await tester.tap(f.last);
    await tester.pumpAndSettle();
  }

  Future<void> tapText(WidgetTester tester, String text) =>
      tap(tester, find.text(text));

  WishlistItemDetail bought({int version = 3, String? linked}) =>
      wishlistDetail(
        status: 'bought',
        version: version,
        linkedTransactionId: linked,
        boughtAt: '2026-11-10T06:00:00Z',
      );

  group('purchase', () {
    testWidgets('a suggested match is linked with the item version', (
      WidgetTester tester,
    ) async {
      when(() => api.get('item-1')).thenAnswer((_) async => bought());
      when(() => api.purchaseMatches('item-1')).thenAnswer(
        (_) async => <WishlistPurchaseMatch>[
          WishlistPurchaseMatch.fromJson(<String, Object?>{
            'transaction_id': 'tx-9',
            'local_date': '2026-11-10',
            'amount': moneyJson('23800.00'),
            'merchant_name': 'Croma',
            'reason_codes': <String>['amount_within_10_percent'],
          }),
        ],
      );
      when(() => api.link('item-1', any()))
          .thenAnswer((_) async => bought(version: 4, linked: 'tx-9'));
      await pump(tester, '/think-twice/items/item-1');
      expect(find.text('These look like this purchase'), findsOneWidget);

      await tapText(tester, 'Link this purchase');
      final WishlistLinkInput sent =
          verify(() => api.link('item-1', captureAny())).captured.single
              as WishlistLinkInput;
      expect(sent.version, 3);
      expect(sent.transactionId, 'tx-9');
      expect(find.text('Purchase linked.'), findsOneWidget);
    });

    testWidgets('recording the purchase creates one expense: a retry after a '
        'lost connection sends the same Idempotency-Key', (
      WidgetTester tester,
    ) async {
      when(() => api.get('item-1')).thenAnswer((_) async => bought());
      int calls = 0;
      when(() => api.recordPurchase('item-1', any(), key: any(named: 'key')))
          .thenAnswer((_) async {
            calls++;
            if (calls == 1) {
              throw offline;
            }
            return bought(version: 4, linked: 'tx-new');
          });
      await pump(tester, '/think-twice/items/item-1');

      Future<void> record() async {
        await tap(
          tester,
          find.widgetWithText(OutlinedButton, 'Record the purchase'),
        );
        await tap(tester, find.text('Account'));
        await tapText(tester, 'HDFC Savings');
        await tap(
          tester,
          find.widgetWithText(FilledButton, 'Record the purchase'),
        );
      }

      await record();
      await record();
      final List<Object?> captured = verify(
        () => api.recordPurchase(
          'item-1',
          captureAny(),
          key: captureAny(named: 'key'),
        ),
      ).captured;
      final WishlistPurchaseInput first = captured[0]! as WishlistPurchaseInput;
      expect(first.version, 3);
      expect(first.accountId, 'acc-1');
      // Same body, same key: the server records one expense.
      expect(captured[1], isNotEmpty);
      expect(captured[3], captured[1]);
      expect(find.text('Purchase recorded and linked.'), findsOneWidget);
    });
  });

  group('skipped', () {
    WishlistItemDetail skipped({String? goalId}) => wishlistDetail(
      status: 'skipped',
      kept: '23800.00',
      plannedGoalId: goalId,
    );

    testWidgets('reopening asks first and sends the version', (
      WidgetTester tester,
    ) async {
      when(() => api.get('item-1')).thenAnswer((_) async => skipped());
      when(() => api.reopen('item-1', version: any(named: 'version')))
          .thenAnswer((_) async => wishlistDetail(version: 4));
      await pump(tester, '/think-twice/items/item-1');
      await tap(tester, find.widgetWithText(TextButton, 'Reopen'));
      expect(find.text('Reopen this item?'), findsOneWidget);
      await tap(tester, find.widgetWithText(FilledButton, 'Reopen'));
      verify(() => api.reopen('item-1', version: 3)).called(1);
      expect(find.text('Item reopened.'), findsOneWidget);
    });

    testWidgets('the kept amount is planned into a goal in its currency', (
      WidgetTester tester,
    ) async {
      when(() => api.get('item-1')).thenAnswer((_) async => skipped());
      when(() => api.plan('item-1', any()))
          .thenAnswer((_) async => skipped(goalId: 'goal-1'));
      await pump(tester, '/think-twice/items/item-1');
      await tapText(tester, 'Plan it into a goal');
      expect(find.text('Choose a goal'), findsOneWidget);
      await tapText(tester, 'Emergency fund');
      final WishlistPlanInput sent =
          verify(() => api.plan('item-1', captureAny())).captured.single
              as WishlistPlanInput;
      expect(sent.goalId, 'goal-1');
      expect(sent.version, 3);
      expect(find.text('Planned into your goal.'), findsOneWidget);
    });
  });

  group('buddy', () {
    Future<WishlistBuddyAskInput> ask(
      WidgetTester tester, {
      required bool shareDecision,
    }) async {
      when(() => api.askBuddy('item-1', any())).thenAnswer(
        (_) async => wishlistDetail(
          version: 4,
          buddy: buddyJson(answer: null, shareDecision: shareDecision),
        ),
      );
      await pump(tester, '/think-twice/items/item-1');
      await tap(tester, find.widgetWithText(OutlinedButton, 'Ask a friend'));
      await tapText(tester, 'Asha Rao');
      expect(find.text('Ask Asha Rao?'), findsOneWidget);
      expect(find.text('Also share my decision'), findsOneWidget);
      if (shareDecision) {
        await tapText(tester, 'Also share my decision');
      }
      await tap(tester, find.widgetWithText(FilledButton, 'Ask'));
      return verify(() => api.askBuddy('item-1', captureAny())).captured.single
          as WishlistBuddyAskInput;
    }

    testWidgets('asking without sharing the decision sends no share_decision', (
      WidgetTester tester,
    ) async {
      final WishlistBuddyAskInput sent = await ask(
        tester,
        shareDecision: false,
      );
      expect(sent.buddyUserId, 'u-asha');
      expect(sent.version, 3);
      expect(sent.shareDecision, isNull);
      expect(sent.toJson().containsKey('share_decision'), isFalse);
      expect(find.text('Your friend has been asked.'), findsOneWidget);
    });

    testWidgets('"Also share my decision" sends share_decision true', (
      WidgetTester tester,
    ) async {
      final WishlistBuddyAskInput sent = await ask(tester, shareDecision: true);
      expect(sent.shareDecision, isTrue);
      expect(sent.toJson()['share_decision'], isTrue);
    });

    testWidgets('sharing the decision later shows what the buddy sees', (
      WidgetTester tester,
    ) async {
      // The server answers the shared state from then on.
      WishlistItemDetail current = wishlistDetail(buddy: buddyJson());
      when(() => api.get('item-1')).thenAnswer((_) async => current);
      when(() => api.shareDecision('item-1', any())).thenAnswer(
        (_) async => current = wishlistDetail(
          version: 4,
          buddy: buddyJson(shareDecision: true, sharedDecision: 'waiting'),
        ),
      );
      await pump(tester, '/think-twice/items/item-1');
      expect(find.text('Share my decision with Asha'), findsOneWidget);
      expect(
        find.text(
          'Asha sees only whether you’re still waiting, bought it or skipped '
          'it, nothing else.',
        ),
        findsOneWidget,
      );
      expect(find.textContaining('Asha sees:'), findsNothing);

      await tap(tester, find.byType(SwitchListTile));
      final WishlistShareDecisionInput sent =
          verify(() => api.shareDecision('item-1', captureAny()))
                  .captured
                  .single
              as WishlistShareDecisionInput;
      expect(sent.version, 3);
      expect(sent.shareDecision, isTrue);
      expect(find.text('Asha sees: Still waiting'), findsOneWidget);
      expect(find.text('Your decision is shared.'), findsOneWidget);
    });

    testWidgets('a stale version reloads the item instead of overwriting', (
      WidgetTester tester,
    ) async {
      when(() => api.get('item-1'))
          .thenAnswer((_) async => wishlistDetail(buddy: buddyJson()));
      when(() => api.shareDecision('item-1', any()))
          .thenThrow(serverError(ErrorObjectCode.versionConflict, status: 409));
      await pump(tester, '/think-twice/items/item-1');
      await tap(tester, find.byType(SwitchListTile));
      verify(() => api.get('item-1')).called(2);
      expect(
        find.text(
          'This was changed somewhere else, so we loaded the latest version. '
          'Review it and make your change again.',
        ),
        findsOneWidget,
      );
      // The switch shows the server's value again.
      expect(
        tester.widget<SwitchListTile>(find.byType(SwitchListTile)).value,
        isFalse,
      );
    });

    testWidgets('a deleted or unnamed buddy is never "Your friend"', (
      WidgetTester tester,
    ) async {
      when(() => api.get('item-1')).thenAnswer(
        (_) async => wishlistDetail(buddy: buddyJson(partyKind: 'deleted')),
      );
      await pump(tester, '/think-twice/items/item-1');
      expect(find.text('You asked Deleted member'), findsOneWidget);
      expect(find.textContaining('Your friend'), findsNothing);
      // Nobody is left to share the decision with.
      expect(find.byType(SwitchListTile), findsNothing);
      expect(
        find.text(
          'This person deleted their Montra account, so your decision '
          'isn’t shared with anyone.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('a refused share names the deleted account', (
      WidgetTester tester,
    ) async {
      when(() => api.get('item-1'))
          .thenAnswer((_) async => wishlistDetail(buddy: buddyJson()));
      when(() => api.shareDecision('item-1', any())).thenThrow(
        serverError(
          ErrorObjectCode.domainRuleViolation,
          details: const <Detail>[
            Detail(field: '', code: 'buddy_account_deleted', message: 'x'),
          ],
        ),
      );
      await pump(tester, '/think-twice/items/item-1');
      await tap(tester, find.byType(SwitchListTile));
      expect(
        find.text(
          'This person deleted their Montra account, so there is nobody to '
          'share your decision with.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('a Montra member without a visible name', (
      WidgetTester tester,
    ) async {
      when(() => api.get('item-1')).thenAnswer(
        (_) async => wishlistDetail(buddy: buddyJson(partyKind: 'montra_user')),
      );
      await pump(tester, '/think-twice/items/item-1');
      expect(find.text('You asked Montra member'), findsOneWidget);
      expect(find.text('Share my decision with Montra member'), findsOneWidget);
    });

    testWidgets('the buddy sees the decision only while it is shared', (
      WidgetTester tester,
    ) async {
      when(() => api.buddyRequest('req-1'))
          .thenAnswer((_) async => buddyRequest(decision: 'bought'));
      await pump(tester, '/think-twice/buddy/req-1');
      expect(find.text('Their decision: Bought'), findsOneWidget);
    });

    testWidgets('without a shared decision nothing is said about it', (
      WidgetTester tester,
    ) async {
      when(() => api.buddyRequest('req-1'))
          .thenAnswer((_) async => buddyRequest());
      await pump(tester, '/think-twice/buddy/req-1');
      expect(find.text('Ravi wants your opinion'), findsOneWidget);
      expect(find.textContaining('Their decision'), findsNothing);
    });

    testWidgets('the inbox names a deleted owner and shows the decision', (
      WidgetTester tester,
    ) async {
      when(() => api.buddyRequests()).thenAnswer(
        (_) async => <WishlistBuddyRequest>[
          buddyRequest(ownerPartyKind: 'deleted', decision: 'skipped'),
        ],
      );
      await pump(tester, '/think-twice/buddy');
      expect(find.text('Deleted member wants your opinion'), findsOneWidget);
      expect(find.textContaining('Their decision: Skipped'), findsOneWidget);
    });
  });

  group('possible purchase', () {
    testWidgets('a bought item with matches has the badge on its card', (
      WidgetTester tester,
    ) async {
      when(
        () => api.list(
          tab: 'bought',
          cursor: any(named: 'cursor'),
          limit: any(named: 'limit'),
        ),
      ).thenAnswer(
        (_) async => CursorPage<WishlistItem>(<WishlistItem>[
          wishlistItem(
            status: 'bought',
            boughtAt: '2026-11-10T06:00:00Z',
            possiblePurchases: 2,
          ),
          wishlistItem(
            id: 'item-2',
            status: 'bought',
            boughtAt: '2026-11-10T06:00:00Z',
            possiblePurchases: 1,
            linkedTransactionId: 'tx-1',
          ),
        ], null),
      );
      await pump(tester, '/think-twice?tab=bought');
      expect(
        find.text('2 possible purchases found: check and link one'),
        findsOneWidget,
      );
      // Already linked: no prompt.
      expect(
        find.text('Possible purchase found: check and link it'),
        findsNothing,
      );
    });

    testWidgets('the dashboard card counts them and opens Bought', (
      WidgetTester tester,
    ) async {
      when(() => api.summary())
          .thenAnswer((_) async => wishlistSummary(possiblePurchases: 2));
      final GoRouter router = GoRouter(
        routes: <RouteBase>[
          GoRoute(
            path: '/',
            builder: (BuildContext context, GoRouterState state) =>
                const Scaffold(
                  body: SingleChildScrollView(
                    child: ThinkTwiceDashboardCard(title: 'Think Twice'),
                  ),
                ),
          ),
          GoRoute(
            path: '/think-twice',
            builder: (BuildContext context, GoRouterState state) =>
                Text('tab=${state.uri.queryParameters['tab']}'),
          ),
        ],
      );
      await tester.pumpWidget(
        testApp(Router.withConfig(config: router), overrides: overrides()),
      );
      await tester.pumpAndSettle();
      expect(
        find.text('2 possible purchases found: check and link them'),
        findsOneWidget,
      );
      await tapText(tester, '2 possible purchases found: check and link them');
      expect(find.text('tab=bought'), findsOneWidget);
    });

    testWidgets('with only possible purchases the card is not "empty"', (
      WidgetTester tester,
    ) async {
      when(() => api.summary()).thenAnswer(
        (_) async => wishlistSummary(empty: true, possiblePurchases: 1),
      );
      await tester.pumpWidget(
        testApp(
          const Scaffold(body: ThinkTwiceDashboardCard(title: 'Think Twice')),
          overrides: overrides(),
        ),
      );
      await tester.pumpAndSettle();
      expect(
        find.text('1 possible purchase found: check and link it'),
        findsOneWidget,
      );
      expect(
        find.textContaining('Nothing on your Think Twice list'),
        findsNothing,
      );
    });

    testWidgets('the alerts can be turned off with the rules', (
      WidgetTester tester,
    ) async {
      when(() => api.settings()).thenAnswer((_) async => wishlistSettings());
      when(() => api.updateSettings(any()))
          .thenAnswer((_) async => wishlistSettings(version: 3));
      await pump(tester, '/think-twice/settings');
      expect(
        find.text('Tell me when a purchase may have been made'),
        findsOneWidget,
      );
      await tapText(tester, 'Tell me when a purchase may have been made');
      await tapText(tester, 'Save rules');
      final WishlistSettingsInput sent =
          verify(() => api.updateSettings(captureAny())).captured.single
              as WishlistSettingsInput;
      expect(sent.purchaseMatchAlerts, isFalse);
      expect(sent.version, 2);
    });
  });

  group('photo', () {
    void stubUpload(Future<FileDto> Function() answer) => when(
      () => uploader.upload(
        any(),
        any(),
        onStage: any(named: 'onStage'),
        onProgress: any(named: 'onProgress'),
        cancelToken: any(named: 'cancelToken'),
      ),
    ).thenAnswer((_) => answer());

    testWidgets('a photo that still records its location is refused in '
        'words', (WidgetTester tester) async {
      source.enqueue(pickedFile(name: 'shoes.jpg'));
      stubUpload(
        () async => throw serverError(
          ErrorObjectCode.unsupportedMediaType,
          status: 422,
          details: const <Detail>[
            Detail(field: 'file', code: 'location_metadata', message: 'x'),
          ],
        ),
      );
      await pump(tester, '/think-twice/new');
      await tapText(tester, 'Add photo');
      await tapText(tester, 'Choose a photo');
      expect(source.requests.single.$2.wire, 'wishlist_photo');
      expect(
        find.text(
          'This photo still records where it was taken, so it can\'t be '
          'shared here. Choose another photo, or remove the location in your '
          'photos app and try again.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('a ready photo is uploaded for the wishlist', (
      WidgetTester tester,
    ) async {
      // A real 1×1 PNG, so the preview can be drawn.
      source.enqueue(
        PickedFile(
          name: 'shoes.png',
          mimeType: 'image/png',
          bytes: Uint8List.fromList(base64Decode(_onePixelPng)),
        ),
      );
      stubUpload(() async => fileDto(id: 'photo-1', purpose: 'wishlist_photo'));
      await pump(tester, '/think-twice/new');
      await tapText(tester, 'Add photo');
      await tapText(tester, 'Choose a photo');
      final List<Object?> args = verify(
        () => uploader.upload(
          captureAny(),
          captureAny(),
          onStage: any(named: 'onStage'),
          onProgress: any(named: 'onProgress'),
          cancelToken: any(named: 'cancelToken'),
        ),
      ).captured;
      expect((args[0]! as PickedFile).name, 'shoes.png');
      expect(args[1], UploadPurpose.wishlistPhoto);
    });
  });
}
