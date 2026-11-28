import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/routes/gift_register_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/connectivity.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/storage/secure_store.dart';
import 'package:montra_mobile/features/budgets/data/budgets_api.dart';
import 'package:montra_mobile/features/gift_register/data/gift_register_api.dart';
import 'package:montra_mobile/features/people/data/people_api.dart';

import '../../helpers/budgets_fakes.dart';
import '../../helpers/fakes.dart';
import '../../helpers/finance_fakes.dart';
import '../../helpers/gift_register_fakes.dart';
import '../../helpers/people_fakes.dart';

/// The Gift Register changes: co-editors are invited (inbox with accept and
/// decline, pending invitation with cancel), gifts are voided and restored
/// (never deleted) and edited with their version, an existing transaction
/// can be linked, events can use their own suggestion rule and be created
/// inside Add gift, a recount sends the saved count's version, season
/// alerts can be snoozed and dismissed, and a gift links back to the item
/// in Things I Own. English and Hindi at 200 % text.
void main() {
  late MockGiftRegisterApi api;
  late MockPeopleApi people;
  late MockBudgetsApi budgets;

  setUpAll(() {
    registerFinanceFallbacks();
    registerGiftFallbacks();
    registerBudgetFallbacks();
  });

  void stubGifts(List<Map<String, Object?>> gifts) {
    when(
      () => api.gifts(
        registerId: any(named: 'registerId'),
        familyId: any(named: 'familyId'),
        eventId: any(named: 'eventId'),
        direction: any(named: 'direction'),
        status: any(named: 'status'),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => CursorPage<Gift>(<Gift>[
        for (final Map<String, Object?> g in gifts) Gift.fromJson(g),
      ], null),
    );
  }

  setUp(() {
    api = MockGiftRegisterApi();
    people = MockPeopleApi();
    budgets = MockBudgetsApi();
    when(() => api.settings(registerId: any(named: 'registerId')))
        .thenAnswer((_) async => GiftRegister.fromJson(giftRegisterJson()));
    when(() => api.registers()).thenAnswer(
      (_) async => <GiftRegisterSummary>[
        GiftRegisterSummary.fromJson(<String, Object?>{
          'id': 'reg-1',
          'role': 'owner',
          'owner': <String, Object?>{'user_id': 'user-1'},
        }),
      ],
    );
    when(() => api.invitations()).thenAnswer((_) async => <GiftInvitation>[]);
    when(
      () => api.families(
        registerId: any(named: 'registerId'),
        query: any(named: 'query'),
        status: any(named: 'status'),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => CursorPage<GiftFamily>(<GiftFamily>[
        GiftFamily.fromJson(giftFamilyJson()),
        GiftFamily.fromJson(
          giftFamilyJson(id: 'fam-2', name: 'Verma uncle', city: null),
        ),
      ], null),
    );
    when(
      () => api.events(
        registerId: any(named: 'registerId'),
        tab: any(named: 'tab'),
        side: any(named: 'side'),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => CursorPage<GiftEvent>(<GiftEvent>[
        GiftEvent.fromJson(giftEventJson()),
      ], null),
    );
    stubGifts(<Map<String, Object?>>[]);
    when(() => api.seasons(registerId: any(named: 'registerId')))
        .thenAnswer((_) async => <GiftSeason>[]);
  });

  List<Override> overrides() => <Override>[
    appConfigProvider.overrideWithValue(testConfig),
    connectivityMonitorProvider.overrideWithValue(FakeConnectivityMonitor()),
    secureStoreProvider.overrideWithValue(MemorySecureStore()),
    ...signedInOverrides(),
    giftRegisterApiProvider.overrideWithValue(api),
    peopleApiProvider.overrideWithValue(people),
    budgetsApiProvider.overrideWithValue(budgets),
  ];

  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
    double textScale = 1,
  }) async {
    tester.view.physicalSize = const Size(1200, 4800);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    final GoRouter router = GoRouter(
      initialLocation: location,
      routes: <RouteBase>[
        ...giftRegisterRoutes(),
        // Other features the gift screens open.
        GoRoute(
          path: '/things-i-own/items/:id',
          builder: (BuildContext context, GoRouterState state) =>
              Text('owned ${state.pathParameters['id']}'),
        ),
        GoRoute(
          path: '/transactions/:id',
          builder: (BuildContext context, GoRouterState state) =>
              Text('transaction ${state.pathParameters['id']}'),
        ),
      ],
    );
    await tester.pumpWidget(
      ProviderScope(
        retry: (int retryCount, Object error) => null,
        overrides: overrides(),
        child: MaterialApp.router(
          theme: AppTheme.light(),
          locale: locale,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          routerConfig: router,
          builder: (BuildContext context, Widget? child) => MediaQuery(
            data: MediaQuery.of(context)
                .copyWith(textScaler: TextScaler.linear(textScale)),
            child: child!,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    return router;
  }

  /// Opens [location] over the settings screen (so the form can pop back).
  Future<GoRouter> pushOver(WidgetTester tester, String location) async {
    final GoRouter router = await pump(tester, '/gifts/settings');
    unawaited(router.push<void>(location));
    await tester.pumpAndSettle();
    return router;
  }

  Future<void> pickToday(WidgetTester tester, Finder field) async {
    await tester.tap(field);
    await tester.pumpAndSettle();
    await tester.tap(find.text('OK'));
    await tester.pumpAndSettle();
  }

  group('co-editor invitations', () {
    testWidgets('the inbox accepts an invitation and opens that register', (
      WidgetTester tester,
    ) async {
      when(() => api.invitations()).thenAnswer(
        (_) async => <GiftInvitation>[
          GiftInvitation.fromJson(giftInvitationJson()),
        ],
      );
      when(() => api.acceptInvitation('inv-1')).thenAnswer(
        (_) async => GiftRegister.fromJson(
          giftRegisterJson(role: 'co_editor', id: 'reg-2'),
        ),
      );
      final SemanticsHandle semantics = tester.ensureSemantics();
      final GoRouter router = await pump(tester, '/gifts/invitations');
      expect(
        find.text('Asha invited you to co-edit their gift register'),
        findsOneWidget,
      );
      expect(
        find.bySemanticsLabel('Accept the invitation from Asha'),
        findsOneWidget,
      );
      await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
      await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));

      await tester.tap(find.widgetWithText(FilledButton, 'Accept'));
      await tester.pumpAndSettle();
      verify(() => api.acceptInvitation('inv-1')).called(1);
      expect(router.state.uri.toString(), '/gifts?register=reg-2');
      expect(
        find.text("You now co-edit Asha's gift register."),
        findsOneWidget,
      );
      verify(() => api.settings(registerId: 'reg-2')).called(greaterThan(0));
      semantics.dispose();
    });

    testWidgets('decline asks first; the empty inbox says so', (
      WidgetTester tester,
    ) async {
      bool declined = false;
      when(() => api.invitations()).thenAnswer(
        (_) async => <GiftInvitation>[
          if (!declined) GiftInvitation.fromJson(giftInvitationJson()),
        ],
      );
      when(() => api.declineInvitation('inv-1')).thenAnswer((_) async {
        declined = true;
      });
      await pump(tester, '/gifts/invitations');
      await tester.tap(find.widgetWithText(OutlinedButton, 'Decline'));
      await tester.pumpAndSettle();
      expect(find.text('Decline this invitation?'), findsOneWidget);
      await tester.tap(find.widgetWithText(FilledButton, 'Decline'));
      await tester.pumpAndSettle();
      verify(() => api.declineInvitation('inv-1')).called(1);
      expect(find.text('Invitation declined.'), findsOneWidget);
      expect(find.text('No invitations'), findsOneWidget);
    });

    testWidgets('an invitation answered meanwhile is said and the inbox '
        'read again', (WidgetTester tester) async {
      when(() => api.invitations()).thenAnswer(
        (_) async => <GiftInvitation>[
          GiftInvitation.fromJson(giftInvitationJson()),
        ],
      );
      when(() => api.acceptInvitation('inv-1')).thenThrow(
        serverError(
          ErrorObjectCode.conflict,
          status: 409,
          details: const <Detail>[
            Detail(code: 'invitation_not_pending', message: 'x'),
          ],
        ),
      );
      await pump(tester, '/gifts/invitations');
      await tester.tap(find.widgetWithText(FilledButton, 'Accept'));
      await tester.pumpAndSettle();
      expect(
        find.text('This invitation was already answered or withdrawn.'),
        findsOneWidget,
      );
      verify(() => api.invitations()).called(2);
    });

    testWidgets('the gifts home leads to pending invitations', (
      WidgetTester tester,
    ) async {
      when(() => api.invitations()).thenAnswer(
        (_) async => <GiftInvitation>[
          GiftInvitation.fromJson(giftInvitationJson()),
          GiftInvitation.fromJson(giftInvitationJson(status: 'accepted')),
        ],
      );
      final GoRouter router = await pump(tester, '/gifts');
      expect(
        find.text('1 invitation to co-edit a gift register'),
        findsOneWidget,
      );
      await tester.tap(find.byKey(const Key('gift-invitations-entry')));
      await tester.pumpAndSettle();
      expect(router.state.uri.toString(), '/gifts/invitations');
    });

    testWidgets('no entry on the home without pending invitations', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/gifts');
      expect(find.byKey(const Key('gift-invitations-entry')), findsNothing);
    });

    testWidgets('the inbox in Hindi at 200 % text', (
      WidgetTester tester,
    ) async {
      when(() => api.invitations()).thenAnswer(
        (_) async => <GiftInvitation>[
          GiftInvitation.fromJson(giftInvitationJson()),
        ],
      );
      await pump(
        tester,
        '/gifts/invitations',
        locale: const Locale('hi'),
        textScale: 2,
      );
      expect(find.text('सह-संपादन के आमंत्रण'), findsOneWidget);
      expect(find.text('स्वीकार करें'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });

  group('settings: invite, pending, cancel', () {
    testWidgets('the owner invites a friend; the invitation shows as '
        'pending, not as a co-editor', (WidgetTester tester) async {
      Map<String, Object?> register = giftRegisterJson(version: 4);
      when(() => api.settings(registerId: any(named: 'registerId')))
          .thenAnswer((_) async => GiftRegister.fromJson(register));
      when(() => people.friends()).thenAnswer(
        (_) async => <PublicProfile>[
          friend(id: 'user-2', name: 'Ravi Kumar', username: 'ravi'),
        ],
      );
      when(() => api.setCoEditor(any())).thenAnswer((_) async {
        register = giftRegisterJson(
          version: 5,
          invitation: ownerInvitationJson(name: 'Ravi Kumar'),
        );
        return GiftRegister.fromJson(register);
      });
      await pump(tester, '/gifts/settings');
      await tester.tap(find.text('Invite a co-editor'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Ravi Kumar'));
      await tester.pumpAndSettle();
      expect(find.text('Invite Ravi Kumar to co-edit?'), findsOneWidget);
      await tester.tap(find.text('Send invitation'));
      await tester.pumpAndSettle();

      final GiftCoEditorInput input =
          verify(() => api.setCoEditor(captureAny())).captured.single
              as GiftCoEditorInput;
      expect(input.userId, 'user-2');
      expect(input.version, 4);
      expect(
        find.text(
          'Invitation sent to Ravi Kumar. They get access once they '
          'accept.',
        ),
        findsOneWidget,
      );
      expect(find.text('Invitation pending to Ravi Kumar'), findsOneWidget);
      expect(find.text('Cancel invitation'), findsOneWidget);
      expect(find.text('Invite a co-editor'), findsNothing);
      // Not a co-editor until they accept.
      expect(find.text('Remove'), findsNothing);
    });

    testWidgets('cancelling the pending invitation sends the version', (
      WidgetTester tester,
    ) async {
      Map<String, Object?> register = giftRegisterJson(
        version: 5,
        invitation: ownerInvitationJson(),
      );
      when(() => api.settings(registerId: any(named: 'registerId')))
          .thenAnswer((_) async => GiftRegister.fromJson(register));
      when(() => api.cancelInvitation(version: 5)).thenAnswer((_) async {
        register = giftRegisterJson(version: 6);
        return GiftRegister.fromJson(register);
      });
      await pump(tester, '/gifts/settings');
      expect(find.text('Invitation pending to Ravi'), findsOneWidget);
      await tester.tap(find.widgetWithText(TextButton, 'Cancel invitation'));
      await tester.pumpAndSettle();
      expect(find.text('Ravi will no longer be able to accept it.'), findsOne);
      await tester.tap(find.widgetWithText(FilledButton, 'Cancel invitation'));
      await tester.pumpAndSettle();
      verify(() => api.cancelInvitation(version: 5)).called(1);
      expect(find.text('Invitation cancelled.'), findsOneWidget);
      expect(find.text('Invite a co-editor'), findsOneWidget);
    });

    testWidgets('an invitation answered meanwhile is read again', (
      WidgetTester tester,
    ) async {
      when(() => api.settings(registerId: any(named: 'registerId'))).thenAnswer(
        (_) async => GiftRegister.fromJson(
          giftRegisterJson(version: 5, invitation: ownerInvitationJson()),
        ),
      );
      when(() => api.cancelInvitation(version: 5))
          .thenThrow(serverError(ErrorObjectCode.notFound, status: 404));
      await pump(tester, '/gifts/settings');
      await tester.tap(find.widgetWithText(TextButton, 'Cancel invitation'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Cancel invitation'));
      await tester.pumpAndSettle();
      expect(
        find.text(
          'The invitation was already answered, so we loaded the latest.',
        ),
        findsOneWidget,
      );
      verify(() => api.settings(registerId: any(named: 'registerId')))
          .called(2);
    });

    testWidgets('the co-editor shows once they have accepted', (
      WidgetTester tester,
    ) async {
      when(() => api.settings(registerId: any(named: 'registerId'))).thenAnswer(
        (_) async => GiftRegister.fromJson(
          giftRegisterJson(
            coEditor: <String, Object?>{
              'user_id': 'user-2',
              'display_name': 'Ravi',
              'since': '2026-11-12T00:00:00Z',
            },
          ),
        ),
      );
      await pump(tester, '/gifts/settings');
      expect(find.text('Ravi'), findsOneWidget);
      expect(find.text('Remove'), findsOneWidget);
      expect(find.text('Invite a co-editor'), findsNothing);
      expect(find.textContaining('Invitation pending'), findsNothing);
    });

    testWidgets('a pending invitation in Hindi at 200 % text', (
      WidgetTester tester,
    ) async {
      when(() => api.settings(registerId: any(named: 'registerId'))).thenAnswer(
        (_) async => GiftRegister.fromJson(
          giftRegisterJson(invitation: ownerInvitationJson()),
        ),
      );
      await pump(
        tester,
        '/gifts/settings',
        locale: const Locale('hi'),
        textScale: 2,
      );
      expect(find.text('Ravi को भेजे आमंत्रण के जवाब का इंतज़ार है'), findsOne);
      expect(tester.takeException(), isNull);
    });
  });

  group('gifts are voided, never deleted', () {
    Map<String, Object?> eventWithGifts() => giftEventDetailJson(
      gifts: <Map<String, Object?>>[
        giftJson(
          id: 'g1',
          family: 'Verma uncle',
          familyId: 'fam-2',
          direction: 'given',
        ),
        giftJson(
          id: 'g2',
          voided: true,
          voidReason: 'Entered twice',
          version: 3,
        ),
      ],
    );

    testWidgets('the event page marks voided gifts; a gift is voided with '
        'an optional reason', (WidgetTester tester) async {
      when(() => api.event('ev-1'))
          .thenAnswer((_) async => GiftEventDetail.fromJson(eventWithGifts()));
      when(() => api.voidGift('g1', any())).thenAnswer(
        (_) async => Gift.fromJson(giftJson(id: 'g1', voided: true)),
      );
      await pump(tester, '/gifts/events/ev-1');
      expect(find.textContaining('Voided: Entered twice'), findsOneWidget);

      await tester.tap(find.text('Verma uncle'));
      await tester.pumpAndSettle();
      expect(find.widgetWithText(FilledButton, 'Edit'), findsOneWidget);
      await tester.tap(find.widgetWithText(OutlinedButton, 'Void'));
      await tester.pumpAndSettle();
      expect(find.text('Void this gift?'), findsOneWidget);
      await tester.enterText(
        find.byKey(const Key('gift-void-reason')),
        'Duplicate',
      );
      await tester.tap(find.text('Void gift'));
      await tester.pumpAndSettle();

      final GiftVoidInput input =
          verify(() => api.voidGift('g1', captureAny())).captured.single
              as GiftVoidInput;
      expect(input.version, 1);
      expect(input.reason, 'Duplicate');
      expect(find.text('Gift voided. It no longer counts.'), findsOneWidget);
      // The page is read again (totals leave the voided gift out).
      verify(() => api.event('ev-1')).called(2);
    });

    testWidgets('a voided gift is restored from its sheet', (
      WidgetTester tester,
    ) async {
      when(() => api.event('ev-1'))
          .thenAnswer((_) async => GiftEventDetail.fromJson(eventWithGifts()));
      when(
        () => api.restoreGift('g2', version: 3),
      ).thenAnswer((_) async => Gift.fromJson(giftJson(id: 'g2', version: 4)));
      await pump(tester, '/gifts/events/ev-1');
      await tester.tap(find.textContaining('Voided: Entered twice'));
      await tester.pumpAndSettle();
      expect(find.textContaining('It counts in no total.'), findsOneWidget);
      expect(find.widgetWithText(OutlinedButton, 'Void'), findsNothing);
      await tester.tap(find.widgetWithText(FilledButton, 'Restore'));
      await tester.pumpAndSettle();
      verify(() => api.restoreGift('g2', version: 3)).called(1);
      expect(find.text('Gift restored. It counts again.'), findsOneWidget);
    });

    testWidgets('restoring a gift whose envelope number was reused says so', (
      WidgetTester tester,
    ) async {
      when(() => api.event('ev-1'))
          .thenAnswer((_) async => GiftEventDetail.fromJson(eventWithGifts()));
      when(() => api.restoreGift('g2', version: 3)).thenThrow(
        serverError(
          ErrorObjectCode.conflict,
          status: 409,
          details: const <Detail>[
            Detail(code: 'envelope_number_taken', message: 'x'),
          ],
        ),
      );
      await pump(tester, '/gifts/events/ev-1');
      await tester.tap(find.textContaining('Voided: Entered twice'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Restore'));
      await tester.pumpAndSettle();
      expect(
        find.text('This envelope number is already entered at this event.'),
        findsOneWidget,
      );
    });

    testWidgets('envelope mode voids an entry instead of deleting it, and '
        'restores it', (WidgetTester tester) async {
      bool voided = false;
      when(() => api.envelopes('ev-ours')).thenAnswer(
        (_) async => GiftEnvelopeSession.fromJson(
          giftSessionJson(
            entries: <Map<String, Object?>>[
              giftJson(id: 'g1', envelope: 1, voided: voided, version: 2),
            ],
            cash: '1101.00',
            next: 2,
          ),
        ),
      );
      when(() => api.voidGift('g1', any())).thenAnswer((_) async {
        voided = true;
        return Gift.fromJson(giftJson(id: 'g1', voided: true, version: 2));
      });
      when(
        () => api.restoreGift('g1', version: 2),
      ).thenAnswer((_) async => Gift.fromJson(giftJson(id: 'g1', version: 3)));
      await pump(tester, '/gifts/events/ev-ours/envelopes');
      await tester.tap(find.byTooltip('Void this entry'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Void gift'));
      await tester.pumpAndSettle();
      verify(() => api.voidGift('g1', any())).called(1);
      // Read again: the entry stays, marked voided, and can be restored.
      expect(find.textContaining('Voided'), findsWidgets);
      await tester.tap(find.byTooltip('Restore this entry'));
      await tester.pumpAndSettle();
      verify(() => api.restoreGift('g1', version: 2)).called(1);
    });
  });

  group('edit a gift', () {
    testWidgets('sends only what changed with the version; a stale edit is '
        'read again and the user is told', (WidgetTester tester) async {
      int reads = 0;
      when(() => api.gift('g1')).thenAnswer((_) async {
        reads++;
        return Gift.fromJson(
          reads == 1
              ? giftJson(id: 'g1', direction: 'given', note: 'old note')
              : giftJson(
                  id: 'g1',
                  direction: 'given',
                  note: 'changed elsewhere',
                  version: 2,
                ),
        );
      });
      int saves = 0;
      when(() => api.updateGift('g1', any())).thenAnswer((_) async {
        saves++;
        if (saves == 1) {
          throw serverError(ErrorObjectCode.versionConflict, status: 409);
        }
        return Gift.fromJson(giftJson(id: 'g1', version: 3));
      });
      final GoRouter router = await pushOver(tester, '/gifts/entries/g1/edit');
      expect(find.text('Edit gift'), findsOneWidget);
      expect(find.text('Given'), findsOneWidget);
      await tester.enterText(
        find.widgetWithText(TextField, 'old note'),
        'my note',
      );
      await tester.tap(find.widgetWithText(FilledButton, 'Save'));
      await tester.pumpAndSettle();

      final GiftPatch first =
          verify(() => api.updateGift('g1', captureAny())).captured.single
              as GiftPatch;
      expect(first.version, 1);
      expect(first.note, 'my note');
      expect(first.amount, isNull, reason: 'unchanged fields are not sent');
      expect(first.familyId, isNull);
      expect(
        find.text(
          'This was changed somewhere else, so we loaded the latest version. '
          'Review it and make your change again.',
        ),
        findsOneWidget,
      );
      expect(find.widgetWithText(TextField, 'changed elsewhere'), findsOne);

      await tester.enterText(
        find.widgetWithText(TextField, 'changed elsewhere'),
        'my note again',
      );
      await tester.tap(find.widgetWithText(FilledButton, 'Save'));
      await tester.pumpAndSettle();
      final GiftPatch second =
          verify(() => api.updateGift('g1', captureAny())).captured.single
              as GiftPatch;
      expect(second.version, 2);
      expect(second.note, 'my note again');
      expect(router.state.uri.path, '/gifts/settings');
      expect(find.text('Gift updated.'), findsOneWidget);
    });

    testWidgets('a voided gift is restored before it can be edited', (
      WidgetTester tester,
    ) async {
      when(() => api.gift('g1')).thenAnswer(
        (_) async => Gift.fromJson(giftJson(id: 'g1', voided: true)),
      );
      await pushOver(tester, '/gifts/entries/g1/edit');
      expect(
        find.text('This gift is voided. Restore it to edit it.'),
        findsOneWidget,
      );
      expect(find.widgetWithText(FilledButton, 'Restore'), findsOneWidget);
      expect(find.widgetWithText(FilledButton, 'Save'), findsNothing);
    });
  });

  group('link an existing transaction', () {
    testWidgets('the picker lists only your own matching, unlinked '
        'transactions; the gift links the one picked', (
      WidgetTester tester,
    ) async {
      TransactionDto tx(
        String id,
        String merchant, {
        String type = 'expense',
        String currency = 'INR',
        String status = 'posted',
        bool owned = true,
      }) => TransactionDto.fromJson(
        transactionJson(
          id: id,
          merchant: merchant,
          type: type,
          currency: currency,
          status: status,
          owned: owned,
          amount: '1101.00',
        ),
      );
      when(
        () => api.linkableTransactions(
          type: 'expense',
          currency: 'INR',
          query: any(named: 'query'),
          cursor: any(named: 'cursor'),
          limit: any(named: 'limit'),
        ),
      ).thenAnswer(
        (_) async => CursorPage<TransactionDto>(<TransactionDto>[
          tx('tx-ok', 'Gift shop'),
          tx('tx-income', 'Salary', type: 'income'),
          tx('tx-usd', 'US store', currency: 'USD'),
          tx('tx-shared', 'Shared account', owned: false),
          tx('tx-deleted', 'Deleted one', status: 'voided'),
          tx('tx-linked', 'Already linked'),
        ], null),
      );
      // Transactions linked to a gift that counts are left out.
      stubGifts(<Map<String, Object?>>[
        giftJson(
          id: 'gx',
          direction: 'given',
          linkedTransactionId: 'tx-linked',
        ),
      ]);
      when(() => api.createGift(any(), key: any(named: 'key'))).thenAnswer(
        (_) async => Gift.fromJson(giftJson(id: 'g-new', direction: 'given')),
      );
      await pushOver(tester, '/gifts/new?direction=given');
      await tester.tap(find.text('Family or person'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Sharma family'));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Amount'),
        '1101',
      );
      await tester.tap(find.text('Link an expense I already recorded'));
      await tester.pumpAndSettle();
      expect(
        find.text('Your own expenses in INR that no other gift links.'),
        findsOneWidget,
      );
      await tester.tap(find.byKey(const Key('gift-link-transaction')));
      await tester.pumpAndSettle();

      expect(find.text('Link an expense'), findsOneWidget);
      expect(find.text('Gift shop'), findsOneWidget);
      for (final String hidden in <String>[
        'Salary',
        'US store',
        'Shared account',
        'Deleted one',
        'Already linked',
      ]) {
        expect(find.text(hidden), findsNothing, reason: hidden);
      }
      verify(() => api.gifts(registerId: 'reg-1', status: 'active', limit: 200))
          .called(1);

      await tester.tap(find.text('Gift shop'));
      await tester.pumpAndSettle();
      expect(find.textContaining('Gift shop'), findsOneWidget);
      await tester.tap(find.widgetWithText(FilledButton, 'Save'));
      await tester.pumpAndSettle();
      final GiftInput input =
          verify(() => api.createGift(captureAny(), key: any(named: 'key')))
                  .captured
                  .single
              as GiftInput;
      expect(input.linkTransactionId, 'tx-ok');
      expect(input.payment, isNull);
      expect(input.familyId, 'fam-1');
    });

    testWidgets('linking without picking a transaction says what is '
        'missing', (WidgetTester tester) async {
      await pushOver(tester, '/gifts/new?direction=received');
      await tester.tap(find.text('Family or person'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Sharma family'));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Amount'),
        '501',
      );
      await tester.tap(find.text('Link an income I already recorded'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Save'));
      await tester.pumpAndSettle();
      expect(find.text('Choose the transaction to link.'), findsOneWidget);
      verifyNever(() => api.createGift(any(), key: any(named: 'key')));
    });
  });

  group('an event can be created inside Add gift', () {
    testWidgets('New event creates it once (idempotency key) and picks it', (
      WidgetTester tester,
    ) async {
      when(() => api.createEvent(any(), key: any(named: 'key'))).thenAnswer(
        (_) async => GiftEventDetail.fromJson(<String, Object?>{
          ...giftEventDetailJson(),
          'id': 'ev-new',
          'title': "Rahul's wedding",
        }),
      );
      when(() => api.createGift(any(), key: any(named: 'key'))).thenAnswer(
        (_) async => Gift.fromJson(giftJson(id: 'g-new', direction: 'given')),
      );
      await pushOver(tester, '/gifts/new?direction=given');
      await tester.tap(find.text('Family or person'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Sharma family'));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('gift-event')));
      await tester.pumpAndSettle();
      expect(find.text("Neha's wedding"), findsOneWidget);
      await tester.tap(find.text('New event'));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.byKey(const Key('gift-new-event-title')),
        "Rahul's wedding",
      );
      await pickToday(tester, find.text('Date').last);
      // A gift given: their event, hosted by the gift's family.
      expect(find.text('Sharma family'), findsWidgets);
      await tester.tap(find.text('Create and choose'));
      await tester.pumpAndSettle();

      final List<dynamic> captured = verify(
        () => api.createEvent(captureAny(), key: captureAny(named: 'key')),
      ).captured;
      final GiftEventInput input = captured[0] as GiftEventInput;
      expect(input.title, "Rahul's wedding");
      expect(input.side, GiftEventInputSide.theirs);
      expect(input.hostFamilyId, 'fam-1');
      expect(captured[1] as String, isNotEmpty);
      expect(find.text("Rahul's wedding"), findsOneWidget);

      await tester.enterText(
        find.widgetWithText(TextFormField, 'Amount'),
        '2101',
      );
      await tester.tap(find.widgetWithText(FilledButton, 'Save'));
      await tester.pumpAndSettle();
      final GiftInput gift =
          verify(() => api.createGift(captureAny(), key: any(named: 'key')))
                  .captured
                  .single
              as GiftInput;
      expect(gift.eventId, 'ev-new');
    });
  });

  group('a different suggestion rule for one event', () {
    testWidgets('a new event can use its own rule', (
      WidgetTester tester,
    ) async {
      when(() => api.createEvent(any(), key: any(named: 'key'))).thenAnswer(
        (_) async => GiftEventDetail.fromJson(giftEventDetailJson()),
      );
      when(() => api.event('ev-1')).thenAnswer(
        (_) async => GiftEventDetail.fromJson(giftEventDetailJson()),
      );
      await pushOver(tester, '/gifts/events/new');
      await tester.enterText(
        find.widgetWithText(TextField, 'Event name'),
        "Neha's wedding",
      );
      await pickToday(tester, find.text('Date'));
      expect(find.text("Use my register's rule"), findsOneWidget);
      expect(
        find.text('Now: What they last gave + 10 %, shagun rounding'),
        findsOneWidget,
      );
      await tester.tap(find.text('A different rule for this event'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Average of what they gave'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Save'));
      await tester.pumpAndSettle();
      final GiftEventInput input =
          verify(() => api.createEvent(captureAny(), key: any(named: 'key')))
                  .captured
                  .single
              as GiftEventInput;
      // It starts as a copy of the register's rule (+ 10 %, rounding).
      expect(
        input.ruleOverride,
        const GiftRule(
          kind: GiftRuleKind.average,
          percent: 10,
          shagunRounding: true,
        ),
      );
    });

    testWidgets("an edit can go back to the register's rule", (
      WidgetTester tester,
    ) async {
      when(() => api.event('ev-1')).thenAnswer(
        (_) async => GiftEventDetail.fromJson(
          giftEventDetailJson(
            ruleOverride: <String, Object?>{
              'kind': 'average',
              'percent': 0,
              'shagun_rounding': false,
            },
          ),
        ),
      );
      when(() => api.updateEvent('ev-1', any())).thenAnswer(
        (_) async => GiftEventDetail.fromJson(giftEventDetailJson()),
      );
      await pushOver(tester, '/gifts/events/ev-1/edit');
      expect(
        tester
            .widget<RadioGroup<bool>>(find.byType(RadioGroup<bool>))
            .groupValue,
        isTrue,
      );
      await tester.tap(find.text("Use my register's rule"));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Save'));
      await tester.pumpAndSettle();
      final GiftEventPatch patch =
          verify(() => api.updateEvent('ev-1', captureAny())).captured.single
              as GiftEventPatch;
      expect(patch.ruleOverride, isNull);
      expect(patch.clear, contains(GiftEventPatchClearItem.ruleOverride));
      expect(patch.version, 2);
    });

    testWidgets('changing the rule of an event sends it', (
      WidgetTester tester,
    ) async {
      when(() => api.event('ev-1')).thenAnswer(
        (_) async => GiftEventDetail.fromJson(
          giftEventDetailJson(
            ruleOverride: <String, Object?>{
              'kind': 'average',
              'percent': 0,
              'shagun_rounding': false,
            },
          ),
        ),
      );
      when(() => api.updateEvent('ev-1', any())).thenAnswer(
        (_) async => GiftEventDetail.fromJson(giftEventDetailJson()),
      );
      await pushOver(tester, '/gifts/events/ev-1/edit');
      await tester.tap(find.text('Match what they last gave'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Shagun rounding'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Save'));
      await tester.pumpAndSettle();
      final GiftEventPatch patch =
          verify(() => api.updateEvent('ev-1', captureAny())).captured.single
              as GiftEventPatch;
      expect(
        patch.ruleOverride,
        const GiftRule(
          kind: GiftRuleKind.matchLast,
          percent: 0,
          shagunRounding: true,
        ),
      );
      expect(
        patch.clear ?? <GiftEventPatchClearItem>[],
        isNot(contains(GiftEventPatchClearItem.ruleOverride)),
      );
    });

    testWidgets("the event page shows the event's own rule and its working", (
      WidgetTester tester,
    ) async {
      when(() => api.event('ev-1')).thenAnswer(
        (_) async => GiftEventDetail.fromJson(
          giftEventDetailJson(
            ruleOverride: <String, Object?>{
              'kind': 'last_plus_percent',
              'percent': 10,
              'shagun_rounding': true,
            },
          ),
        ),
      );
      await pump(tester, '/gifts/events/ev-1');
      expect(
        find.text(
          'What they last gave + 10 %, shagun rounding (this event only)',
        ),
        findsOneWidget,
      );
      expect(
        find.text(
          "Worked out with this event's own rule: What they last gave + "
          '10 %, shagun rounding.',
        ),
        findsOneWidget,
      );
    });
  });

  group('envelope recount', () {
    testWidgets('a recount sends the saved count version; a conflict reads '
        'the latest count and says so', (WidgetTester tester) async {
      final Map<String, Object?> session = giftSessionJson(
        entries: <Map<String, Object?>>[
          giftJson(id: 'g1', amount: '1101.00', envelope: 1),
          giftJson(id: 'g2', amount: '501.00', envelope: 2),
        ],
        cash: '1602.00',
        next: 3,
        counts: <Map<String, Object?>>[giftCountJson(version: 3)],
      );
      when(() => api.envelopes('ev-ours'))
          .thenAnswer((_) async => GiftEnvelopeSession.fromJson(session));
      when(() => api.denominations('INR')).thenAnswer(
        (_) async => CashDenominationSetDto.fromJson(<String, Object?>{
          'currency': 'INR',
          'exponent': 2,
          'has_defaults': true,
          'denominations': <Object?>[],
        }),
      );
      when(() => api.count('ev-ours', any(), key: any(named: 'key')))
          .thenThrow(serverError(ErrorObjectCode.versionConflict, status: 409));
      await pump(tester, '/gifts/events/ev-ours/envelopes/finish');
      expect(find.text('Saving again replaces the saved count.'), findsOne);
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Cash counted'),
        '1600',
      );
      await tester.tap(find.text('Save the count'));
      await tester.pumpAndSettle();
      final GiftCountInput input =
          verify(
                () =>
                    api.count('ev-ours', captureAny(), key: any(named: 'key')),
              ).captured.single
              as GiftCountInput;
      expect(input.version, 3);
      expect(
        find.text(
          'The count was changed elsewhere, so we loaded the latest count. '
          'Check it and save again.',
        ),
        findsOneWidget,
      );
      verify(() => api.envelopes('ev-ours')).called(2);
    });
  });

  group('Things I Own', () {
    testWidgets('a gift recording a given-away item links to it (your own '
        'entries only), from the row and from its sheet', (
      WidgetTester tester,
    ) async {
      stubGifts(<Map<String, Object?>>[
        giftJson(
          id: 'g1',
          family: 'Verma uncle',
          familyId: 'fam-2',
          direction: 'given',
          ownedItemId: 'item-1',
        ),
        giftJson(id: 'g2', ownedItemId: 'item-2', addedBy: 'co_editor'),
      ]);
      final GoRouter router = await pump(tester, '/gifts');
      expect(find.text('Open the item in Things I Own'), findsOneWidget);
      await tester.tap(find.text('Open the item in Things I Own'));
      await tester.pumpAndSettle();
      expect(router.state.uri.path, '/things-i-own/items/item-1');
      router.pop();
      await tester.pumpAndSettle();

      await tester.tap(find.text('Verma uncle'));
      await tester.pumpAndSettle();
      await tester.tap(
        find.widgetWithText(OutlinedButton, 'Open the item in Things I Own'),
      );
      await tester.pumpAndSettle();
      expect(router.state.uri.path, '/things-i-own/items/item-1');
    });
  });

  group('Hindi at 200 % text', () {
    Future<void> big(WidgetTester tester, String location) =>
        pump(tester, location, locale: const Locale('hi'), textScale: 2);

    testWidgets('Add gift with the transaction choices', (
      WidgetTester tester,
    ) async {
      await big(tester, '/gifts/new?direction=given');
      await tester.tap(find.text('पहले से दर्ज कोई खर्च जोड़ें'));
      await tester.pumpAndSettle();
      expect(find.text('लेन-देन चुनें'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets("an event's own rule", (WidgetTester tester) async {
      await big(tester, '/gifts/events/new');
      await tester.tap(find.text('इस अवसर के लिए अलग नियम'));
      await tester.pumpAndSettle();
      expect(find.text('उनके दिए उपहारों का औसत'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets('a voided gift and its sheet', (WidgetTester tester) async {
      when(() => api.event('ev-1')).thenAnswer(
        (_) async => GiftEventDetail.fromJson(
          giftEventDetailJson(
            gifts: <Map<String, Object?>>[
              giftJson(id: 'g2', voided: true, voidReason: 'दो बार'),
            ],
          ),
        ),
      );
      await big(tester, '/gifts/events/ev-1');
      expect(find.textContaining('रद्द: दो बार'), findsOneWidget);
      await tester.tap(find.textContaining('रद्द: दो बार'));
      await tester.pumpAndSettle();
      expect(find.widgetWithText(FilledButton, 'वापस लाएँ'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets('season alerts with their state', (WidgetTester tester) async {
      when(() => api.season('season-1'))
          .thenAnswer((_) async => GiftSeason.fromJson(giftSeasonJson()));
      await big(tester, '/gifts/seasons/season-1');
      expect(find.text('स्नूज़ करें'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });

  group('season alerts', () {
    testWidgets('each alert shows its status, with snooze and dismiss as on '
        'budget alerts', (WidgetTester tester) async {
      int reads = 0;
      when(() => api.season('season-1')).thenAnswer((_) async {
        reads++;
        return GiftSeason.fromJson(
          giftSeasonJson(
            alerts: <Map<String, Object?>>[
              giftSeasonAlertJson(status: reads == 1 ? 'active' : 'dismissed'),
              giftSeasonAlertJson(
                id: 'alert-s2',
                threshold: 100,
                status: 'snoozed',
                snoozedUntil: '2026-11-25T03:30:00Z',
              ),
            ],
          ),
        );
      });
      final List<(String, BudgetAlertsUpdateRequest)> sent =
          <(String, BudgetAlertsUpdateRequest)>[];
      when(() => budgets.updateAlert(any(), any()))
          .thenAnswer((Invocation i) async {
            sent.add((
              i.positionalArguments[0] as String,
              i.positionalArguments[1] as BudgetAlertsUpdateRequest,
            ));
          });
      await pump(tester, '/gifts/seasons/season-1');
      expect(find.text('80 % of the budget used (INR)'), findsOneWidget);
      expect(find.text('Budget fully used (INR)'), findsOneWidget);
      expect(find.textContaining('Active'), findsOneWidget);
      expect(find.textContaining('Snoozed until'), findsOneWidget);
      expect(find.text('Show again'), findsOneWidget);

      await tester.tap(find.text('Dismiss').first);
      await tester.pumpAndSettle();
      expect(sent.single.$1, 'alert-s1');
      expect(sent.single.$2.status, BudgetAlertsUpdateRequestStatus.dismissed);
      expect(find.text('Alert dismissed.'), findsOneWidget);
      expect(reads, 2);
      expect(find.textContaining('Dismissed'), findsOneWidget);
    });
  });
}
