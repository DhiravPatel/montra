import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/kitty/data/kitty_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/group_money_fakes.dart';
import '../../helpers/kitty_fakes.dart';
import '../../helpers/people_fakes.dart';
import '../../helpers/router_app.dart';

/// The quick "Paid from kitty" switch on the add-expense screen.
void main() {
  late MockGroupMoneyApi money;
  late MockPeopleApi people;
  late MockAccountsApi accounts;
  late MockKittyApi kitty;

  setUpAll(() {
    registerGroupMoneyFallbacks();
    registerKittyFallbacks();
  });

  setUp(() {
    money = MockGroupMoneyApi();
    people = MockPeopleApi();
    accounts = MockAccountsApi();
    kitty = MockKittyApi();
    stubGroupMoney(money, people, accounts);
    stubKitty(kitty);
    // The kitty has Asha (holder) and Ravi; Meera is not in it.
    when(() => kitty.get(any())).thenAnswer(
      (_) async => KittyDetailDto.fromJson(<String, Object?>{
        ...kittyDetailJson(),
        'members': <Object?>[
          for (final Object? m
              in kittyDetailJson()['members']! as List<Object?>)
            if ((((m! as Map<String, Object?>)['person']!
                    as Map<String, Object?>)['user_id']) !=
                kMeera)
              m,
        ],
      }),
    );
  });

  List<Override> overrides() => <Override>[
    ...groupMoneyOverrides(money, people, accounts),
    kittyApiProvider.overrideWithValue(kitty),
  ];

  Future<GoRouter> pump(WidgetTester tester, String location) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.5;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  ApiException shortfall({required bool canAdvance}) => ApiException(
    kind: ApiErrorKind.server,
    code: ErrorObjectCode.domainRuleViolation,
    statusCode: 422,
    details: <Detail>[
      Detail(
        code: 'kitty_insufficient_funds',
        message: 'x',
        params: <String, String>{
          'available': '1200.00',
          'shortfall': '800.00',
          'currency': 'INR',
          'can_advance': '$canAdvance',
          'kitty_id': kKitty,
        },
      ),
    ],
  );

  Future<void> fillAndSave(WidgetTester tester) async {
    await tester.enterText(
      find.widgetWithText(TextFormField, 'Description'),
      'Fuel',
    );
    await tester.enterText(
      find.widgetWithText(TextFormField, 'Amount'),
      '2000',
    );
    final Finder toggle = find.widgetWithText(
      SwitchListTile,
      'Paid from kitty',
    );
    await scrollTo(tester, toggle);
    await tester.tap(toggle);
    await tester.pumpAndSettle();
    final Finder save = find.widgetWithText(FilledButton, 'Add expense');
    await scrollTo(tester, save);
    await tester.tap(save);
    await tester.pumpAndSettle();
  }

  testWidgets('sends payer_kitty_id with the kitty members as participants; '
      'the holder confirms an advance when the kitty is short', (
    WidgetTester tester,
  ) async {
    int calls = 0;
    when(() => money.createExpense(any(), any(), key: any(named: 'key')))
        .thenAnswer((_) async {
          calls++;
          if (calls == 1) {
            throw shortfall(canAdvance: true);
          }
          return expenseDetail();
        });
    await pump(tester, '/groups/$gid/expenses/new');
    await fillAndSave(tester);
    expect(
      find.text(
        'The kitty only has ₹1,200.00. Did you pay the extra ₹800.00 yourself?',
      ),
      findsOneWidget,
    );
    await tester.tap(find.text('Yes, I paid it'));
    await tester.pumpAndSettle();
    final List<Object?> sent = verify(
      () => money.createExpense(gid, captureAny(), key: any(named: 'key')),
    ).captured;
    expect(sent, hasLength(2));
    final GroupExpenseInput first = sent.first! as GroupExpenseInput;
    final GroupExpenseInput second = sent.last! as GroupExpenseInput;
    expect(first.payerKittyId, kKitty);
    expect(first.payers, isNull);
    expect(first.kittyAdvance, isNull);
    expect(
      first.participants.map((ExpenseParticipantInput p) => p.userId).toSet(),
      <String>{me, ravi},
      reason: 'participants default to the kitty members',
    );
    expect(second.kittyAdvance, isTrue);
  });

  testWidgets('anyone else is refused with a Request top-up shortcut', (
    WidgetTester tester,
  ) async {
    when(() => money.createExpense(any(), any(), key: any(named: 'key')))
        .thenThrow(shortfall(canAdvance: false));
    final GoRouter router = await pump(tester, '/groups/$gid/expenses/new');
    await fillAndSave(tester);
    expect(find.textContaining('Ask for a top-up first.'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Request top-up'));
    await tester.pumpAndSettle();
    expect(locationOf(router), '/groups/$gid/kitties/$kKitty/top-up');
  });

  testWidgets('without an open kitty the switch is not shown', (
    WidgetTester tester,
  ) async {
    when(() => kitty.forGroup(any(), state: any(named: 'state')))
        .thenAnswer((_) async => <KittyDto>[kittyCard(role: 'viewer')]);
    await pump(tester, '/groups/$gid/expenses/new');
    expect(find.text('Paid from kitty'), findsNothing);
  });

  testWidgets('"Add expense from kitty" opens the form with the kitty on', (
    WidgetTester tester,
  ) async {
    await pump(tester, '/groups/$gid/expenses/new?kitty=$kKitty');
    final SwitchListTile toggle = tester.widget<SwitchListTile>(
      find.widgetWithText(SwitchListTile, 'Paid from kitty'),
    );
    expect(toggle.value, isTrue);
  });

  testWidgets('kitty-paid expenses carry a kitty badge', (
    WidgetTester tester,
  ) async {
    when(
      () => money.expenses(
        any(),
        filter: any(named: 'filter'),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => expensePage(<GroupExpenseDto>[
        GroupExpenseDto.fromJson(<String, Object?>{
          ...expenseJson(),
          'payers': <Object?>[],
          'paid_by_kitty': <String, Object?>{
            'kitty_id': kKitty,
            'name': 'Goa food',
            'amount': moneyJson('3300.00'),
            'advance': moneyJson('0.00'),
          },
        }),
      ]),
    );
    await pump(tester, '/groups/$gid/expenses');
    expect(find.text('Paid from kitty: Goa food'), findsOneWidget);
  });
}
