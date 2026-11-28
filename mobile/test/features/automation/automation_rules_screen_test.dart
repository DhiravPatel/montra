import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/automation/data/automation_api.dart';

import '../../helpers/automation_fakes.dart';

void main() {
  late MockAutomationApi api;

  setUpAll(registerAutomationFallbacks);

  final List<AutomationRuleDto> two = <AutomationRuleDto>[
    autoRule(),
    autoRule(
      id: 'rule-2',
      name: 'Uber is travel',
      position: 2,
      version: 5,
      enabled: false,
      matches: 0,
      lastMatchedAt: null,
    ),
  ];

  setUp(() {
    api = MockAutomationApi();
    when(() => api.rules()).thenAnswer((_) async => autoRules(two));
    when(() => api.runs())
        .thenAnswer((_) async => <AutomationRunDto>[autoRun()]);
    when(() => api.suggestions())
        .thenAnswer((_) async => <AutomationSuggestionDto>[autoSuggestion()]);
  });

  List<Override> overrides() => <Override>[
    automationApiProvider.overrideWithValue(api),
  ];

  Future<GoRouter> pump(WidgetTester tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = automationApp(
      '/automation',
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  testWidgets('lists rules in order with stats, the cap, the inbox count '
      'and recent runs', (WidgetTester tester) async {
    await pump(tester);
    expect(find.text('Automation rules'), findsOneWidget);
    expect(find.text('1. Swiggy is food'), findsOneWidget);
    expect(find.text('2. Uber is travel'), findsOneWidget);
    expect(find.text('2 of 100 rules'), findsOneWidget);
    expect(find.text('1 waiting for you'), findsOneWidget);
    expect(
      find.textContaining('4 matches in the last 30 days · last matched'),
      findsOneWidget,
    );
    expect(
      find.text('No matches in the last 30 days · never matched'),
      findsOneWidget,
    );
    expect(find.text('Off'), findsOneWidget);
    await tester.scrollUntilVisible(
      find.text('Recent apply-to-past runs'),
      300,
      scrollable: find.byType(Scrollable).first,
    );
    expect(find.text('Finished'), findsOneWidget);
  });

  /// Screen-reader announcements sent while the test runs.
  List<String> announcements(WidgetTester tester) {
    final List<String> said = <String>[];
    tester.binding.defaultBinaryMessenger.setMockDecodedMessageHandler<Object?>(
      SystemChannels.accessibility,
      (Object? message) async {
        final Map<Object?, Object?> m = message! as Map<Object?, Object?>;
        if (m['type'] == 'announce') {
          said.add((m['data']! as Map<Object?, Object?>)['message']! as String);
        }
        return null;
      },
    );
    addTearDown(
      () => tester.binding.defaultBinaryMessenger
          .setMockDecodedMessageHandler<Object?>(
            SystemChannels.accessibility,
            null,
          ),
    );
    return said;
  }

  testWidgets('Move down in the menu posts every rule id in the new order '
      'and announces the move', (WidgetTester tester) async {
    when(
      () => api.reorder(any()),
    ).thenAnswer((_) async => autoRules(<AutomationRuleDto>[two[1], two[0]]));
    final List<String> said = announcements(tester);
    await pump(tester);
    await tester.tap(find.byTooltip('Actions for Swiggy is food'));
    await tester.pumpAndSettle();
    expect(find.text('Move up'), findsNothing);
    await tester.tap(find.text('Move down'));
    await tester.pumpAndSettle();
    verify(() => api.reorder(<String>['rule-2', 'rule-1'])).called(1);
    expect(said, <String>['Swiggy is food is now number 2']);
  });

  testWidgets('each rule offers Move up / Move down as accessibility '
      'actions', (WidgetTester tester) async {
    when(
      () => api.reorder(any()),
    ).thenAnswer((_) async => autoRules(<AutomationRuleDto>[two[1], two[0]]));
    await pump(tester);
    Map<CustomSemanticsAction, VoidCallback> actionsOf(int i) => tester
        .widgetList<Semantics>(
          find.byWidgetPredicate(
            (Widget w) =>
                w is Semantics &&
                (w.properties.customSemanticsActions?.isNotEmpty ?? false),
          ),
        )
        .elementAt(i)
        .properties
        .customSemanticsActions!;
    expect(
      actionsOf(0).keys.map((CustomSemanticsAction a) => a.label),
      contains('Move down'),
    );
    final Map<CustomSemanticsAction, VoidCallback> second = actionsOf(1);
    expect(
      second.keys.map((CustomSemanticsAction a) => a.label),
      isNot(contains('Move down')),
    );
    second.entries
        .firstWhere(
          (MapEntry<CustomSemanticsAction, VoidCallback> e) =>
              e.key.label == 'Move up',
        )
        .value();
    await tester.pumpAndSettle();
    verify(() => api.reorder(<String>['rule-2', 'rule-1'])).called(1);
  });

  testWidgets('a reorder that conflicts (rules_changed) reloads with a '
      'message', (WidgetTester tester) async {
    when(() => api.reorder(any())).thenThrow(
      autoError(ErrorObjectCode.conflict, detail: 'rules_changed', status: 409),
    );
    await pump(tester);
    await tester.tap(find.byTooltip('Actions for Uber is travel'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Move up'));
    await tester.pumpAndSettle();
    expect(
      find.textContaining('Your rules changed since you opened this list'),
      findsOneWidget,
    );
    verify(() => api.rules()).called(2);
    expect(find.text('1. Swiggy is food'), findsOneWidget);
  });

  testWidgets('the switch sends the version; delete confirms and sends the '
      'version', (WidgetTester tester) async {
    when(() => api.update(any(), any())).thenAnswer((_) async => two[1]);
    when(() => api.delete(any(), version: any(named: 'version')))
        .thenAnswer((_) async {});
    await pump(tester);
    await tester.tap(find.byType(Switch).last);
    await tester.pumpAndSettle();
    final AutomationRulePatch patch =
        verify(() => api.update('rule-2', captureAny())).captured.single
            as AutomationRulePatch;
    expect(patch.toJson(), <String, Object?>{'enabled': true, 'version': 5});

    await tester.tap(find.byTooltip('Actions for Swiggy is food'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Delete'));
    await tester.pumpAndSettle();
    expect(find.text('Delete Swiggy is food?'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Delete'));
    await tester.pumpAndSettle();
    verify(() => api.delete('rule-1', version: 3)).called(1);
  });

  testWidgets('duplicate reuses its Idempotency-Key on retry', (
    WidgetTester tester,
  ) async {
    int calls = 0;
    final List<String> keys = <String>[];
    when(() => api.duplicate(any(), key: any(named: 'key')))
        .thenAnswer((Invocation i) async {
          keys.add(i.namedArguments[#key]! as String);
          if (calls++ == 0) {
            throw autoError(ErrorObjectCode.serviceUnavailable, status: 503);
          }
          return autoRule(id: 'rule-3', name: 'Swiggy is food (copy)');
        });
    await pump(tester);
    for (int i = 0; i < 2; i++) {
      await tester.tap(find.byTooltip('Actions for Swiggy is food'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Duplicate'));
      await tester.pumpAndSettle();
    }
    expect(keys, hasLength(2));
    expect(keys.first, keys.last);
  });

  testWidgets('the list works at 200% text', (WidgetTester tester) async {
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    await pump(tester);
    expect(tester.takeException(), isNull);
    await tester.scrollUntilVisible(
      find.text('2. Uber is travel'),
      300,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
  });

  testWidgets('empty state offers a first rule', (WidgetTester tester) async {
    when(() => api.rules())
        .thenAnswer((_) async => autoRules(<AutomationRuleDto>[]));
    await pump(tester);
    expect(find.text('No rules yet'), findsOneWidget);
    expect(find.text('New rule'), findsWidgets);
  });

  testWidgets('at the cap the limit is shown', (WidgetTester tester) async {
    when(() => api.rules()).thenAnswer((_) async => autoRules(two, max: 2));
    await pump(tester);
    expect(
      find.text('You can have up to 2 rules. Delete one to add another.'),
      findsOneWidget,
    );
  });

  testWidgets('a failure shows the error state with retry', (
    WidgetTester tester,
  ) async {
    when(() => api.rules())
        .thenThrow(autoError(ErrorObjectCode.internalError, status: 500));
    await pump(tester);
    expect(find.text('Try again'), findsOneWidget);
  });
}
