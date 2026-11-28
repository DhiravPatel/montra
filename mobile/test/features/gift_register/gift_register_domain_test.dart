import 'dart:convert';
import 'dart:io';

import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/data/gift_register_api.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/gift_register_fakes.dart';

/// Gift Register display rules and providers: localized "Why this number"
/// steps, who added an entry, error codes, the quiet style, the selected
/// register and the refresh after every change; voiding, invitations,
/// linkable transactions and the words a record never uses (English and
/// Hindi).
void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    registerFinanceFallbacks();
    registerGiftFallbacks();
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
    await initializeDateFormatting('en');
  });

  group('display', () {
    test('every suggestion step is localized from its code', () {
      final GiftSuggestion s = GiftSuggestion.fromJson(suggestionJson());
      final List<String> lines = <String>[
        for (final GiftSuggestionStep st in s.steps) giftStepText(en, st, 'en'),
      ];
      expect(lines[0], contains('They last gave'));
      expect(lines[0], contains('Housewarming'));
      expect(lines[1], startsWith('+ 10 % ='));
      expect(lines[2], startsWith('Shagun rounding:'));
      expect(lines[3], startsWith('Suggested:'));
      for (final GiftSuggestionStep st in s.steps) {
        expect(giftStepText(hi, st, 'hi'), isNotEmpty);
      }
    });

    test('an unknown step falls back to the server text', () {
      final GiftSuggestionStep st = GiftSuggestionStep.fromJson(
        <String, Object?>{'code': 'new_kind', 'text': 'Server words'},
      );
      expect(giftStepText(en, st, 'en'), 'Server words');
    });

    test('who added an entry', () {
      GiftAddedBy by(String kind, [String? name]) =>
          GiftAddedBy.fromJson(addedByJson(kind: kind, name: name));
      expect(giftAddedByText(en, by('you')), 'Added by you');
      expect(giftAddedByText(en, by('co_editor', 'Ravi')), 'Added by Ravi');
      expect(giftAddedByText(en, by('owner')), 'Added by A Montra member');
      expect(
        giftAddedByText(en, by('former_editor')),
        'Added by a former editor',
      );
    });

    test('items are always labelled estimated', () {
      expect(
        giftAmountText(en, money('3000.00'), estimated: true, locale: 'en'),
        endsWith('(estimated)'),
      );
      expect(
        giftAmountText(en, money('3000.00'), estimated: false, locale: 'en'),
        isNot(contains('estimated')),
      );
    });

    test('coded errors have their own words', () {
      final Object taken = serverError(
        ErrorObjectCode.conflict,
        status: 409,
        details: const <Detail>[
          Detail(
            code: 'envelope_number_taken',
            message: 'x',
            params: <String, String>{'envelope_number': '12'},
          ),
        ],
      );
      expect(
        giftError(en, taken),
        'Envelope 12 is already entered at this event.',
      );
      final Object mismatch = serverError(
        ErrorObjectCode.domainRuleViolation,
        details: const <Detail>[
          Detail(
            code: 'deposit_total_mismatch',
            message: 'x',
            params: <String, String>{'counted': '500.00', 'splits': '400.00'},
          ),
        ],
      );
      expect(giftError(en, mismatch), contains('(500.00)'));
      expect(giftNotFound(serverError(ErrorObjectCode.notFound)), isTrue);
    });

    test('condolence is the only quiet type and never celebratory', () {
      expect(giftEventTypes.where(giftQuiet), <String>['condolence']);
      expect(
        giftEventTypeIcon('condolence'),
        isNot(giftEventTypeIcon('festival')),
      );
    });

    // A record, never a debt: English "owe", "due", "debt" and the Hindi
    // बकाया (dues), कर्ज़ / कर्ज (debt), ऋण (loan), देय (payable) and देनदारी
    // (liability).
    final RegExp englishDebt = RegExp(
      r'\b(owe|owes|owing|due|debt|debts)\b',
      caseSensitive: false,
    );
    const List<String> hindiDebt = <String>[
      'बकाया',
      'कर्ज़',
      'कर्ज',
      'ऋण',
      'देय',
      'देनदारी',
    ];
    bool speaksOfDebt(String s) =>
        englishDebt.hasMatch(s) || hindiDebt.any(s.contains);

    test('the reciprocity strings never speak of debt (English and Hindi)', () {
      for (final AppLocalizations l in <AppLocalizations>[en, hi]) {
        for (final String s in <String>[
          l.giftRecordNotice,
          l.giftTheyGaveYou,
          l.giftYouGaveThem,
          l.giftReciprocityTitle('X'),
          l.giftTheyGaveTotal('INR'),
          l.giftYouGaveTotal('INR'),
          l.giftHistoryLine('X', 'Y'),
          l.giftHistoryLineAt('X', 'Y', 'Z'),
          l.giftNothingYet,
          l.giftVoidBody,
          l.giftCountsNowhere,
          l.giftInvitationHelp,
        ]) {
          expect(speaksOfDebt(s), isFalse, reason: s);
        }
      }
      // The Hindi notice stays exactly as written.
      expect(
        hi.giftRecordNotice,
        'यह सिर्फ़ एक रिकॉर्ड है, चुकाने के लिए कोई पैसा नहीं।',
      );
      // The check itself catches every word.
      for (final String w in <String>[
        'You owe them',
        'Amount due',
        'उन पर बकाया',
        'कर्ज़ चुकाना',
        'कर्ज',
        'ऋण',
        'देय राशि',
        'देनदारी',
      ]) {
        expect(speaksOfDebt(w), isTrue, reason: w);
      }
    });

    test('every gift string, in both languages, never speaks of debt', () {
      for (final String locale in <String>['en', 'hi']) {
        final Map<String, Object?> arb = jsonDecode(
          File('lib/app/l10n/arb/app_$locale.arb').readAsStringSync(),
        ) as Map<String, Object?>;
        final Map<String, String> gift = <String, String>{
          for (final MapEntry<String, Object?> e in arb.entries)
            if ((e.key.startsWith('gift') ||
                    e.key.startsWith('budgetAlertGiftSeason')) &&
                e.value is String)
              e.key: e.value! as String,
        };
        expect(gift.length, greaterThan(300), reason: locale);
        for (final MapEntry<String, String> e in gift.entries) {
          expect(speaksOfDebt(e.value), isFalse, reason: '$locale ${e.key}');
        }
      }
    });

    test('a voided gift says so, with its reason', () {
      expect(
        giftVoidedText(en, Gift.fromJson(giftJson(voided: true))),
        'Voided',
      );
      expect(
        giftVoidedText(
          en,
          Gift.fromJson(giftJson(voided: true, voidReason: 'Entered twice')),
        ),
        'Voided: Entered twice',
      );
      expect(
        giftVoidedText(
          hi,
          Gift.fromJson(giftJson(voided: true, voidReason: 'दो बार')),
        ),
        'रद्द: दो बार',
      );
    });

    test('a rule in words, with shagun rounding', () {
      const GiftRule rule = GiftRule(
        kind: GiftRuleKind.lastPlusPercent,
        percent: 10,
        shagunRounding: true,
      );
      expect(
        giftRuleText(en, rule),
        'What they last gave + 10 %, shagun rounding',
      );
      expect(
        giftRuleText(
          en,
          const GiftRule(
            kind: GiftRuleKind.average,
            percent: 0,
            shagunRounding: false,
          ),
        ),
        'Average of what they gave',
      );
    });

    test('only your own entries link to the item in Things I Own', () {
      expect(
        giftOwnedItemVisible(Gift.fromJson(giftJson(ownedItemId: 'item-1'))),
        isTrue,
      );
      expect(
        giftOwnedItemVisible(
          Gift.fromJson(giftJson(ownedItemId: 'item-1', addedBy: 'co_editor')),
        ),
        isFalse,
      );
      expect(giftOwnedItemVisible(Gift.fromJson(giftJson())), isFalse);
    });

    test('new coded errors have their own words', () {
      Object coded(String code, {Map<String, String>? params}) => serverError(
        ErrorObjectCode.conflict,
        status: 409,
        details: <Detail>[Detail(code: code, message: 'x', params: params)],
      );
      expect(
        giftError(en, coded('co_editor_invitation_pending')),
        'You have already invited someone. Cancel that invitation first.',
      );
      expect(
        giftError(en, coded('invitation_not_pending')),
        'This invitation was already answered or withdrawn.',
      );
      expect(
        giftError(en, coded('gift_voided')),
        'This gift is voided. Restore it first.',
      );
      expect(
        giftError(en, coded('gift_not_voided')),
        'This gift is not voided.',
      );
      // Restore answers it without the number.
      expect(
        giftError(en, coded('envelope_number_taken')),
        'This envelope number is already entered at this event.',
      );
      expect(
        giftError(
          en,
          serverError(
            ErrorObjectCode.domainRuleViolation,
            details: const <Detail>[
              Detail(code: 'gift_currency_mismatch', message: 'x'),
            ],
          ),
        ),
        'That transaction is in another currency than the gift.',
      );
      expect(
        giftStale(serverError(ErrorObjectCode.versionConflict, status: 409)),
        isTrue,
      );
      expect(giftHasCode(coded('gift_voided'), 'gift_voided'), isTrue);
    });

    test('a season alert says whether it is active, snoozed or dismissed', () {
      GiftSeasonAlert alert(String status, [String? until]) =>
          GiftSeasonAlert.fromJson(
            giftSeasonAlertJson(status: status, snoozedUntil: until),
          );
      expect(giftSeasonAlertStatusText(en, alert('active'), 'en'), 'Active');
      expect(
        giftSeasonAlertStatusText(en, alert('dismissed'), 'en'),
        'Dismissed',
      );
      expect(
        giftSeasonAlertStatusText(
          en,
          alert('snoozed', '2026-11-25T03:30:00Z'),
          'en',
        ),
        startsWith('Snoozed until'),
      );
    });

    test('only own, matching, live transactions can be linked', () {
      TransactionDto t({
        String type = 'expense',
        String currency = 'INR',
        String status = 'posted',
        bool owned = true,
      }) => TransactionDto.fromJson(
        transactionJson(
          type: type,
          currency: currency,
          status: status,
          owned: owned,
        ),
      );
      expect(giftCanLink(t(), type: 'expense', currency: 'INR'), isTrue);
      expect(
        giftCanLink(
          t(type: 'income'),
          type: 'expense',
          currency: 'INR',
        ),
        isFalse,
      );
      expect(
        giftCanLink(
          t(currency: 'USD'),
          type: 'expense',
          currency: 'INR',
        ),
        isFalse,
      );
      expect(
        giftCanLink(
          t(status: 'voided'),
          type: 'expense',
          currency: 'INR',
        ),
        isFalse,
      );
      expect(
        giftCanLink(t(owned: false), type: 'expense', currency: 'INR'),
        isFalse,
      );
    });

    test('notifications open the inbox and the co-editor settings', () {
      expect(appRouteForDeepLink('/gifts/invitations'), '/gifts/invitations');
      expect(appRouteForDeepLink('/gifts/settings'), '/gifts/settings');
      expect(
        routeForEntity('gift_register_invitation', 'inv-1'),
        '/gifts/invitations',
      );
      expect(appRouteForDeepLink('/gifts/events/ev-1'), '/gifts/events/ev-1');
    });
  });

  group('providers', () {
    late MockGiftRegisterApi api;
    late ProviderContainer container;

    setUp(() {
      api = MockGiftRegisterApi();
      container = ProviderContainer(
        overrides: <Override>[
          ...signedInOverrides(),
          giftRegisterApiProvider.overrideWithValue(api),
        ],
      );
      addTearDown(container.dispose);
    });

    test(
      'the selected register addresses the lists; null is your own',
      () async {
        when(() => api.settings(registerId: any(named: 'registerId')))
            .thenAnswer((_) async => GiftRegister.fromJson(giftRegisterJson()));
        final ProviderSubscription<AsyncValue<GiftRegister>> sub = container
            .listen(giftSettingsProvider, (_, _) {});
        addTearDown(sub.close);
        await container.read(giftSettingsProvider.future);
        verify(() => api.settings()).called(1);

        container.read(giftRegisterSelectionProvider.notifier).select('reg-2');
        await container.read(giftSettingsProvider.future);
        verify(() => api.settings(registerId: 'reg-2')).called(1);
      },
    );

    test('every change bumps the revision so pages read again', () async {
      when(() => api.createGift(any(), key: any(named: 'key')))
          .thenAnswer((_) async => Gift.fromJson(giftJson()));
      final int before = container.read(giftRevisionProvider);
      await container
          .read(giftActionsProvider)
          .createGift(
            const GiftInput(amount: '501', direction: GiftInputDirection.given),
            'key-12345678',
          );
      expect(container.read(giftRevisionProvider), before + 1);
      verify(() => api.createGift(any(), key: 'key-12345678')).called(1);
    });

    test('leaving a co-edited register goes back to your own', () async {
      when(() => api.leave('reg-2')).thenAnswer((_) async {});
      container.read(giftRegisterSelectionProvider.notifier).select('reg-2');
      await container.read(giftActionsProvider).leave('reg-2');
      expect(container.read(giftRegisterSelectionProvider), isNull);
    });

    test('accepting an invitation shows the register now co-edited', () async {
      when(() => api.acceptInvitation('inv-1')).thenAnswer(
        (_) async => GiftRegister.fromJson(
          giftRegisterJson(role: 'co_editor', id: 'reg-2'),
        ),
      );
      final int before = container.read(giftRevisionProvider);
      await container.read(giftActionsProvider).acceptInvitation('inv-1');
      expect(container.read(giftRegisterSelectionProvider), 'reg-2');
      expect(container.read(giftRevisionProvider), before + 1);
    });

    test(
      'voiding sends the version and the reason; restoring the version',
      () async {
        when(() => api.voidGift('g1', any())).thenAnswer(
          (_) async => Gift.fromJson(giftJson(id: 'g1', voided: true)),
        );
        when(() => api.restoreGift('g1', version: 4))
            .thenAnswer((_) async => Gift.fromJson(giftJson(id: 'g1')));
        final int before = container.read(giftRevisionProvider);
        await container
            .read(giftActionsProvider)
            .voidGift('g1', 3, reason: 'Entered twice');
        final GiftVoidInput input =
            verify(() => api.voidGift('g1', captureAny())).captured.single
                as GiftVoidInput;
        expect(input.version, 3);
        expect(input.reason, 'Entered twice');
        await container.read(giftActionsProvider).restoreGift('g1', 4);
        verify(() => api.restoreGift('g1', version: 4)).called(1);
        expect(container.read(giftRevisionProvider), before + 2);
      },
    );

    test('linked transactions are read from the active gifts of every '
        'register, page by page', () async {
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
            'owner': <String, Object?>{'user_id': 'user-2'},
          }),
        ],
      );
      when(() => api.gifts(registerId: 'reg-1', status: 'active', limit: 200))
          .thenAnswer(
            (_) async => CursorPage<Gift>(<Gift>[
              Gift.fromJson(giftJson(id: 'a', linkedTransactionId: 'tx-a')),
            ], 'next'),
          );
      when(
        () => api.gifts(
          registerId: 'reg-1',
          status: 'active',
          cursor: 'next',
          limit: 200,
        ),
      ).thenAnswer(
        (_) async => CursorPage<Gift>(<Gift>[
          Gift.fromJson(giftJson(id: 'b', linkedTransactionId: 'tx-b')),
          Gift.fromJson(giftJson(id: 'c')),
        ], null),
      );
      when(() => api.gifts(registerId: 'reg-2', status: 'active', limit: 200))
          .thenAnswer(
            (_) async => CursorPage<Gift>(<Gift>[
              Gift.fromJson(giftJson(id: 'd', linkedTransactionId: 'tx-d')),
            ], null),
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
          for (final String id in <String>['tx-a', 'tx-free', 'tx-d'])
            TransactionDto.fromJson(transactionJson(id: id)),
          TransactionDto.fromJson(
            transactionJson(id: 'tx-usd', currency: 'USD'),
          ),
        ], null),
      );
      final ProviderSubscription<AsyncValue<List<TransactionDto>>> sub =
          container.listen(
            giftLinkableTransactionsProvider(
              const GiftLinkQuery(type: 'expense', currency: 'INR'),
            ),
            (_, _) {},
          );
      addTearDown(sub.close);
      final List<TransactionDto> list = await container.read(
        giftLinkableTransactionsProvider(
          const GiftLinkQuery(type: 'expense', currency: 'INR'),
        ).future,
      );
      expect(list.map((TransactionDto t) => t.id), <String>['tx-free']);
      expect(
        await container.read(giftLinkedTransactionIdsProvider.future),
        <String>{'tx-a', 'tx-b', 'tx-d'},
      );
    });
  });
}
