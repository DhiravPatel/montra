import 'package:flutter/material.dart';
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

  setUp(() {
    api = MockAutomationApi();
    when(() => api.suggestions()).thenAnswer(
      (_) async => <AutomationSuggestionDto>[autoSuggestion(version: 2)],
    );
  });

  List<Override> overrides() => <Override>[
    automationApiProvider.overrideWithValue(api),
  ];

  Future<GoRouter> pump(WidgetTester tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = automationApp(
      '/automation/suggestions',
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  testWidgets('a proposal shows the transaction, group, members and split; '
      'Confirm states exactly what will be shared and sends the version', (
    WidgetTester tester,
  ) async {
    when(() => api.confirmSuggestion(any(), version: any(named: 'version')))
        .thenAnswer((_) async => autoSuggestion());
    await pump(tester);
    expect(find.text('Dinner at Toit'), findsOneWidget);
    expect(find.text('Add to Flatmates'), findsOneWidget);
    expect(find.text('Split equally between 3 members'), findsOneWidget);
    expect(find.text('Proposed by rule Dinners are shared'), findsOneWidget);

    await tester.tap(find.text('Confirm'));
    await tester.pumpAndSettle();
    expect(find.text('Share with Flatmates?'), findsOneWidget);
    expect(
      find.textContaining('Dinner at Toit, ₹3,000.00 on '),
      findsOneWidget,
    );
    expect(
      find.textContaining(
        'will be added to Flatmates and split equally between 3 members. '
        'They will see it.',
      ),
      findsOneWidget,
    );
    await tester.tap(find.text('Add to group'));
    await tester.pumpAndSettle();
    verify(() => api.confirmSuggestion('sug-1', version: 2)).called(1);
    expect(find.text('Added to Flatmates'), findsOneWidget);
  });

  testWidgets('Dismiss sends the version; a stale proposal reloads with a '
      'message', (WidgetTester tester) async {
    when(() => api.dismissSuggestion(any(), version: any(named: 'version')))
        .thenThrow(
          autoError(
            ErrorObjectCode.conflict,
            detail: 'suggestion_not_pending',
            status: 409,
          ),
        );
    await pump(tester);
    await tester.tap(find.text('Dismiss'));
    await tester.pumpAndSettle();
    verify(() => api.dismissSuggestion('sug-1', version: 2)).called(1);
    expect(
      find.textContaining('This proposal was already confirmed'),
      findsOneWidget,
    );
    verify(() => api.suggestions()).called(2);
  });

  testWidgets('a converted proposal says so', (WidgetTester tester) async {
    when(() => api.suggestions()).thenAnswer(
      (_) async => <AutomationSuggestionDto>[autoSuggestion(converted: true)],
    );
    await pump(tester);
    expect(
      find.text(
        "In another currency: converted to INR at Montra's rate for its date.",
      ),
      findsOneWidget,
    );
  });

  testWidgets('empty: nothing is shared until you confirm', (
    WidgetTester tester,
  ) async {
    when(() => api.suggestions())
        .thenAnswer((_) async => <AutomationSuggestionDto>[]);
    await pump(tester);
    expect(find.text('No proposals waiting'), findsOneWidget);
    expect(
      find.textContaining('Nothing is shared until you confirm.'),
      findsOneWidget,
    );
  });
}
