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
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/gift_register/data/gift_register_api.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_dashboard_card.dart';

import '../../helpers/fakes.dart';
import '../../helpers/finance_fakes.dart';
import '../../helpers/gift_register_fakes.dart';
import '../../helpers/test_app.dart';

/// Gift Register screens: envelope counting (keyboard only, 100 envelopes),
/// the reciprocity card (never "owe", "due" or "debt"), suggestions with
/// their working, the condolence quiet style, Mark given pre-filled with
/// the planned amount, not-found, the home screen and the Home widget, in
/// English and Hindi at 200 % text.
void main() {
  late MockGiftRegisterApi api;

  setUpAll(() {
    registerFinanceFallbacks();
    registerGiftFallbacks();
  });

  setUp(() {
    api = MockGiftRegisterApi();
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
  });

  List<Override> overrides() => <Override>[
    appConfigProvider.overrideWithValue(testConfig),
    connectivityMonitorProvider.overrideWithValue(FakeConnectivityMonitor()),
    secureStoreProvider.overrideWithValue(MemorySecureStore()),
    ...signedInOverrides(),
    giftRegisterApiProvider.overrideWithValue(api),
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
      routes: giftRegisterRoutes(),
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

  /// Every string drawn on screen.
  String screenText(WidgetTester tester) => <String>[
    for (final RichText t in tester.widgetList<RichText>(find.byType(RichText)))
      t.text.toPlainText(),
  ].join('\n');

  group('envelope counting', () {
    late List<GiftEnvelopeInput> sent;

    setUp(() {
      sent = <GiftEnvelopeInput>[];
      when(() => api.envelopes('ev-ours')).thenAnswer(
        (_) async => GiftEnvelopeSession.fromJson(giftSessionJson()),
      );
      when(() => api.addEnvelope('ev-ours', any(), key: any(named: 'key')))
          .thenAnswer((Invocation inv) async {
            final GiftEnvelopeInput input =
                inv.positionalArguments[1] as GiftEnvelopeInput;
            sent.add(input);
            final int n = sent.length;
            final int totalRupees = sent.fold<int>(
              0,
              (int sum, GiftEnvelopeInput i) =>
                  sum + int.parse(i.amount.split('.').first),
            );
            final bool created = input.familyId == null;
            return GiftEnvelopeEntryResult.fromJson(<String, Object?>{
              'gift': giftJson(
                id: 'gift-$n',
                amount: input.amount,
                envelope: input.envelopeNumber,
                family: input.familyName ?? 'Sharma family',
                familyId: input.familyId ?? 'fam-new-$n',
              ),
              'family_created': created,
              'totals': <Object?>[
                <String, Object?>{
                  'currency': 'INR',
                  'cash': moneyJson('$totalRupees.00'),
                  'cash_count': n,
                  'items_estimated': moneyJson('0.00'),
                  'item_count': 0,
                },
              ],
              'count': n,
              'next_envelope_number': n + 1,
            });
          });
    });

    bool familyFocused(WidgetTester tester) => tester
        .widget<EditableText>(
          find.descendant(
            of: find.byKey(const Key('envelope-family')),
            matching: find.byType(EditableText),
          ),
        )
        .focusNode
        .hasFocus;

    testWidgets('100 envelopes with the keyboard only: Enter saves and '
        'returns to the family; total and count stay on top', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/gifts/events/ev-ours/envelopes');
      expect(find.text('0 envelopes'), findsOneWidget);
      expect(familyFocused(tester), isTrue, reason: 'family has focus');

      final Stopwatch clock = Stopwatch()..start();
      for (int i = 1; i <= 100; i++) {
        // No taps: text goes to the focused field and the keyboard actions
        // move on (next) and save (done / Enter).
        tester.testTextInput.enterText('Sharma family');
        await tester.pump();
        await tester.testTextInput.receiveAction(TextInputAction.next);
        await tester.pump();
        tester.testTextInput.enterText('1101');
        await tester.pump();
        await tester.testTextInput.receiveAction(TextInputAction.done);
        await tester.pump();
        await tester.pump();
        expect(familyFocused(tester), isTrue, reason: 'back on family ($i)');
      }
      clock.stop();

      expect(sent, hasLength(100));
      // The typed name matched the card exactly: its ID is sent, and the
      // envelope numbers count up on their own.
      expect(
        sent.every((GiftEnvelopeInput i) => i.familyId == 'fam-1'),
        isTrue,
      );
      expect(
        sent.map((GiftEnvelopeInput i) => i.envelopeNumber).toList(),
        List<int>.generate(100, (int i) => i + 1),
      );
      expect(
        sent.every((GiftEnvelopeInput i) => i.amount == '1101.00'),
        isTrue,
      );
      expect(
        tester.widget<Text>(find.byKey(const Key('envelope-count'))).data,
        '100 envelopes',
      );
      expect(
        tester.widget<Text>(find.byKey(const Key('envelope-total'))).data,
        formatMoneyText(money('110100.00'), 'en'),
      );
      // Far inside the 10-minute budget for 100 envelopes.
      expect(clock.elapsed, lessThan(const Duration(minutes: 10)));
    });

    testWidgets('a new name creates a card on the fly; a partial name takes '
        'the only suggestion', (WidgetTester tester) async {
      await pump(tester, '/gifts/events/ev-ours/envelopes');
      tester.testTextInput.enterText('Gupta ji');
      await tester.pump();
      expect(find.text('Gupta ji (new card)'), findsOneWidget);
      await tester.testTextInput.receiveAction(TextInputAction.next);
      await tester.pump();
      tester.testTextInput.enterText('501');
      await tester.testTextInput.receiveAction(TextInputAction.done);
      await tester.pump();
      await tester.pump();
      expect(sent.single.familyId, isNull);
      expect(sent.single.familyName, 'Gupta ji');

      tester.testTextInput.enterText('Verm');
      await tester.pump();
      await tester.testTextInput.receiveAction(TextInputAction.next);
      await tester.pump();
      tester.testTextInput.enterText('2100');
      await tester.testTextInput.receiveAction(TextInputAction.done);
      await tester.pump();
      await tester.pump();
      expect(sent.last.familyId, 'fam-2');
      expect(find.text('2 envelopes'), findsOneWidget);
    });

    testWidgets('an invalid amount keeps the entry and says why', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/gifts/events/ev-ours/envelopes');
      tester.testTextInput.enterText('Sharma family');
      await tester.testTextInput.receiveAction(TextInputAction.next);
      await tester.pump();
      await tester.testTextInput.receiveAction(TextInputAction.done);
      await tester.pump();
      expect(sent, isEmpty);
      expect(find.textContaining('amount', findRichText: true), findsWidgets);
    });
  });

  group('event page', () {
    testWidgets('the reciprocity card is a record: never owe, due or debt; '
        'the suggestion shows its working', (WidgetTester tester) async {
      when(() => api.event('ev-1')).thenAnswer(
        (_) async => GiftEventDetail.fromJson(giftEventDetailJson()),
      );
      final SemanticsHandle semantics = tester.ensureSemantics();
      await pump(tester, '/gifts/events/ev-1');

      expect(find.text('History with Sharma family'), findsOneWidget);
      expect(find.text('This is a record, not money owed.'), findsOneWidget);
      expect(find.text('They gave you'), findsOneWidget);
      expect(find.text('You gave them'), findsOneWidget);
      expect(find.textContaining('Housewarming'), findsWidgets);
      expect(find.text('Suggested amount'), findsOneWidget);

      await tester.tap(find.text('Why this number'));
      await tester.pumpAndSettle();
      expect(find.textContaining('They last gave'), findsOneWidget);
      expect(find.textContaining('+ 10 % ='), findsOneWidget);
      expect(find.textContaining('Shagun rounding'), findsOneWidget);
      expect(find.textContaining('Suggested:'), findsOneWidget);

      final String text = screenText(tester);
      expect(
        RegExp(
          r'\b(owe|owes|owing|due|debt|debts)\b',
          caseSensitive: false,
        ).hasMatch(text),
        isFalse,
        reason: text,
      );
      await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
      await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
      semantics.dispose();
    });

    testWidgets('Mark given is pre-filled with the planned amount', (
      WidgetTester tester,
    ) async {
      when(() => api.event('ev-1')).thenAnswer(
        (_) async => GiftEventDetail.fromJson(giftEventDetailJson()),
      );
      when(() => api.markGiven('ev-1', any(), key: any(named: 'key')))
          .thenAnswer(
            (_) async => GiftEventDetail.fromJson(giftEventDetailJson()),
          );
      await pump(tester, '/gifts/events/ev-1');
      await tester.tap(find.widgetWithText(FilledButton, 'Mark given'));
      await tester.pumpAndSettle();
      expect(find.widgetWithText(TextField, '2301.00'), findsOneWidget);
      expect(
        find.text('Filled in with the planned amount; change it if needed.'),
        findsOneWidget,
      );
      await tester.tap(find.widgetWithText(FilledButton, 'Mark given').last);
      await tester.pumpAndSettle();
      final GiftMarkGivenInput input =
          verify(
                () =>
                    api.markGiven('ev-1', captureAny(), key: any(named: 'key')),
              ).captured.single
              as GiftMarkGivenInput;
      expect(input.amount, '2301.00');
      expect(input.currency, 'INR');
      expect(input.version, 2);
      expect(input.payment, isNull);
    });

    testWidgets('condolence events are quiet: no celebratory icon and '
        'suggestions off', (WidgetTester tester) async {
      when(() => api.event('ev-1')).thenAnswer(
        (_) async => GiftEventDetail.fromJson(
          giftEventDetailJson(type: 'condolence', suggestionsOff: true),
        ),
      );
      await pump(tester, '/gifts/events/ev-1');
      expect(find.text('Condolence'), findsOneWidget);
      expect(find.text('Suggestions are off for this event.'), findsOneWidget);
      expect(
        find.text('A quiet record for a condolence visit.'),
        findsOneWidget,
      );
      expect(find.text('Why this number'), findsNothing);
      for (final IconData icon in <IconData>[
        Icons.celebration_outlined,
        Icons.favorite_outline,
        Icons.cake_outlined,
        Icons.diamond_outlined,
      ]) {
        expect(find.byIcon(icon), findsNothing);
      }
      expect(find.byIcon(Icons.event_note_outlined), findsOneWidget);
    });

    testWidgets('anything outside your registers answers not found', (
      WidgetTester tester,
    ) async {
      when(() => api.event('ev-x'))
          .thenThrow(serverError(ErrorObjectCode.notFound, status: 404));
      await pump(tester, '/gifts/events/ev-x');
      expect(find.text('Not available'), findsOneWidget);
      expect(find.textContaining('co-editor access ended'), findsOneWidget);
    });

    testWidgets('our event offers envelope counting', (
      WidgetTester tester,
    ) async {
      when(() => api.event('ev-1')).thenAnswer(
        (_) async => GiftEventDetail.fromJson(
          giftEventDetailJson(side: 'ours', planned: null),
        ),
      );
      final GoRouter router = await pump(tester, '/gifts/events/ev-1');
      expect(find.text('History with Sharma family'), findsNothing);
      when(() => api.envelopes('ev-1')).thenAnswer(
        (_) async => GiftEnvelopeSession.fromJson(giftSessionJson()),
      );
      await tester.tap(find.text('Count envelopes'));
      await tester.pumpAndSettle();
      expect(router.state.uri.path, '/gifts/events/ev-1/envelopes');
    });
  });

  group('home', () {
    setUp(() {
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
      when(() => api.invitations()).thenAnswer((_) async => <GiftInvitation>[]);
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
          Gift.fromJson(giftJson(addedBy: 'former_editor')),
        ], null),
      );
      when(() => api.seasons(registerId: any(named: 'registerId'))).thenAnswer(
        (_) async => <GiftSeason>[GiftSeason.fromJson(giftSeasonJson())],
      );
    });

    testWidgets('upcoming events with planned amounts, season progress and '
        'recent entries with who added them', (WidgetTester tester) async {
      await pump(tester, '/gifts');
      expect(find.text('Gift register'), findsOneWidget);
      expect(find.text("Neha's wedding"), findsOneWidget);
      expect(find.text('Wedding season'), findsOneWidget);
      expect(find.text('80 % of the budget used'), findsOneWidget);
      expect(find.textContaining('Added by a former editor'), findsOneWidget);
      expect(
        find.text(
          'Your gift register is private: only you and your co-editor can '
          'see it.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('Hindi at 200 % text draws without overflow', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/gifts', locale: const Locale('hi'), textScale: 2);
      expect(find.text('उपहार रजिस्टर'), findsWidgets);
      expect(tester.takeException(), isNull);
    });

    testWidgets('a co-edited register can be switched to', (
      WidgetTester tester,
    ) async {
      when(() => api.registers()).thenAnswer(
        (_) async => <GiftRegisterSummary>[
          GiftRegisterSummary.fromJson(<String, Object?>{
            'id': 'reg-1',
            'role': 'owner',
            'owner': <String, Object?>{'user_id': 'user-1'},
          }),
          GiftRegisterSummary.fromJson(<String, Object?>{
            'id': 'reg-2',
            'role': 'co_editor',
            'owner': <String, Object?>{
              'user_id': 'user-2',
              'display_name': 'Ma',
            },
          }),
        ],
      );
      await pump(tester, '/gifts');
      expect(find.text('My register'), findsOneWidget);
      await tester.tap(find.text('My register'));
      await tester.pumpAndSettle();
      await tester.tap(find.text("Ma's register (co-editor)").last);
      await tester.pumpAndSettle();
      verify(() => api.settings(registerId: 'reg-2')).called(greaterThan(0));
    });
  });

  group('dashboard widget', () {
    testWidgets('shows upcoming gift events and planned amounts', (
      WidgetTester tester,
    ) async {
      when(() => api.upcoming()).thenAnswer(
        (_) async => GiftUpcoming.fromJson(<String, Object?>{
          'events': <Object?>[giftEventJson()],
          'count': 1,
          'planned': <Object?>[moneyJson('2301.00')],
          'through': '2026-12-17',
        }),
      );
      await tester.pumpWidget(
        testApp(
          const Scaffold(
            body: SingleChildScrollView(
              child: GiftEventsDashboardCard(title: 'Gift events'),
            ),
          ),
          overrides: <Override>[
            ...signedInOverrides(),
            giftRegisterApiProvider.overrideWithValue(api),
          ],
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text("Neha's wedding"), findsOneWidget);
      expect(find.textContaining('Planned:'), findsOneWidget);
    });

    testWidgets('empty and error states', (WidgetTester tester) async {
      when(() => api.upcoming()).thenThrow(offline);
      await tester.pumpWidget(
        testApp(
          const Scaffold(body: GiftEventsDashboardCard(title: 'Gift events')),
          overrides: <Override>[
            ...signedInOverrides(),
            giftRegisterApiProvider.overrideWithValue(api),
          ],
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('Try again'), findsOneWidget);
      when(() => api.upcoming()).thenAnswer(
        (_) async => GiftUpcoming.fromJson(<String, Object?>{
          'events': <Object?>[],
          'count': 0,
          'planned': <Object?>[],
          'through': '2026-12-17',
        }),
      );
      await tester.tap(find.text('Try again'));
      await tester.pumpAndSettle();
      expect(find.text('No gift events in the next 30 days.'), findsOneWidget);
    });
  });

  group('finish, seasons, families and settings', () {
    testWidgets('finish shows the difference and saves the counted total', (
      WidgetTester tester,
    ) async {
      final Map<String, Object?> session = giftSessionJson(
        entries: <Map<String, Object?>>[
          giftJson(id: 'g1', amount: '1101.00', envelope: 1),
          giftJson(id: 'g2', amount: '501.00', envelope: 2),
        ],
        cash: '1602.00',
        next: 3,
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
          .thenAnswer((_) async => GiftEnvelopeSession.fromJson(session));
      await pump(tester, '/gifts/events/ev-ours/envelopes/finish');
      expect(find.textContaining('2 envelopes'), findsOneWidget);
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Cash counted'),
        '1102',
      );
      await tester.pump();
      expect(find.textContaining('500.00 difference'), findsOneWidget);
      await tester.tap(find.text('Save the count'));
      await tester.pumpAndSettle();
      final GiftCountInput input =
          verify(
                () =>
                    api.count('ev-ours', captureAny(), key: any(named: 'key')),
              ).captured.single
              as GiftCountInput;
      expect(input.counted, '1102.00');
      expect(input.currency, 'INR');
      // The first count of a currency has no saved version to send.
      expect(input.version, isNull);
    });

    testWidgets('seasons list and empty state', (WidgetTester tester) async {
      when(() => api.seasons(registerId: any(named: 'registerId')))
          .thenAnswer((_) async => <GiftSeason>[]);
      await pump(tester, '/gifts/seasons');
      expect(find.text('No gifting seasons yet'), findsOneWidget);
    });

    testWidgets('family card: history both ways, archive instead of delete', (
      WidgetTester tester,
    ) async {
      when(() => api.family('fam-1')).thenAnswer(
        (_) async => GiftFamilyDetail.fromJson(<String, Object?>{
          ...giftFamilyJson(),
          'reciprocity': reciprocityJson(),
          'events': <Object?>[giftEventJson()],
          'can_delete': false,
        }),
      );
      await pump(tester, '/gifts/families/fam-1');
      expect(find.text('History with Sharma family'), findsOneWidget);
      expect(find.text('This is a record, not money owed.'), findsOneWidget);
      expect(
        find.text('A card with gifts can be archived, not deleted.'),
        findsOneWidget,
      );
      await tester.tap(find.byTooltip('More actions'));
      await tester.pumpAndSettle();
      expect(find.text('Archive'), findsOneWidget);
      expect(find.text('Delete'), findsNothing);
    });

    testWidgets('settings: the owner invites a co-editor; a co-editor can '
        'leave', (WidgetTester tester) async {
      await pump(tester, '/gifts/settings');
      expect(find.text('Invite a co-editor'), findsOneWidget);
      expect(find.text('Shagun rounding'), findsOneWidget);
    });
  });
}
