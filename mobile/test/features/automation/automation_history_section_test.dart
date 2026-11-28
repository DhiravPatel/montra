import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/automation/data/automation_api.dart';
import 'package:montra_mobile/features/automation/presentation/automation_history_section.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';

import '../../helpers/automation_fakes.dart';
import '../../helpers/test_app.dart';

void main() {
  late MockAutomationApi api;

  setUpAll(registerAutomationFallbacks);

  setUp(() {
    api = MockAutomationApi();
  });

  Future<void> pump(WidgetTester tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
      testApp(
        const Scaffold(
          body: SingleChildScrollView(
            child: AutomationHistorySection(transactionId: 'tx-1'),
          ),
        ),
        overrides: <Override>[
          automationApiProvider.overrideWithValue(api),
          ...automationSignedIn(),
        ],
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('shows what each rule changed, proposals and notifications', (
    WidgetTester tester,
  ) async {
    when(
      () => api.history('tx-1'),
    ).thenAnswer((_) async => <AutomationHistoryEntryDto>[autoHistoryEntry()]);
    await pump(tester);
    expect(find.text('Automation'), findsOneWidget);
    expect(find.text('Changed by rule Swiggy is food'), findsOneWidget);
    expect(find.textContaining('When it was added · '), findsOneWidget);
    expect(find.text('category Shopping → Food'), findsOneWidget);
    expect(find.text('added tag Work'), findsOneWidget);
    expect(
      find.text('Proposed for Flatmates (waiting for you)'),
      findsOneWidget,
    );
    expect(find.text('You were notified'), findsOneWidget);
    expect(find.text('Undo all'), findsOneWidget);
    expect(find.text('Undo'), findsOneWidget);
  });

  testWidgets('undone and kept changes say so, and cannot be undone again', (
    WidgetTester tester,
  ) async {
    when(() => api.history('tx-1')).thenAnswer(
      (_) async => <AutomationHistoryEntryDto>[
        autoHistoryEntry(undoable: false, undone: true),
      ],
    );
    await pump(tester);
    expect(find.text('category Shopping → Food · undone'), findsOneWidget);
    expect(
      find.text('added tag Work · kept: you edited it by hand'),
      findsOneWidget,
    );
    expect(find.text('Undo'), findsNothing);
    expect(find.text('Undo all'), findsNothing);
  });

  testWidgets('per-entry Undo sends the application id; Undo all sends '
      'none', (WidgetTester tester) async {
    when(
      () => api.history('tx-1'),
    ).thenAnswer((_) async => <AutomationHistoryEntryDto>[autoHistoryEntry()]);
    when(
      () => api.undoTransaction(
        any(),
        applicationId: any(named: 'applicationId'),
      ),
    ).thenAnswer(
      (_) async => AutomationUndoResultDto.fromJson(<String, Object?>{
        'undone': 1,
        'skipped': 1,
        'history': <Object?>[],
      }),
    );
    await pump(tester);
    await tester.tap(find.text('Undo'));
    await tester.pumpAndSettle();
    expect(find.text('Undo what Swiggy is food changed?'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Undo'));
    await tester.pumpAndSettle();
    verify(() => api.undoTransaction('tx-1', applicationId: 'app-1')).called(1);
    expect(find.text('Undone: 1. Kept: 1.'), findsOneWidget);

    await tester.tap(find.text('Undo all'));
    await tester.pumpAndSettle();
    expect(find.text('Undo every automation change?'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Undo'));
    await tester.pumpAndSettle();
    verify(() => api.undoTransaction('tx-1')).called(1);
  });

  testWidgets('hidden when nothing acted on the transaction or it is not '
      'yours (404)', (WidgetTester tester) async {
    when(() => api.history('tx-1'))
        .thenAnswer((_) async => <AutomationHistoryEntryDto>[]);
    await pump(tester);
    expect(find.text('Automation'), findsNothing);

    when(() => api.history('tx-1'))
        .thenThrow(autoError(ErrorObjectCode.notFound, status: 404));
    await tester.pumpWidget(const SizedBox.shrink());
    await pump(tester);
    expect(find.text('Automation'), findsNothing);
    expect(find.text('Try again'), findsNothing);
  });

  test('automation notification links open the inbox, a run or a '
      'transaction', () {
    expect(
      appRouteForDeepLink('/automation/suggestions'),
      '/automation/suggestions',
    );
    expect(
      appRouteForDeepLink('/automation/runs/run-1'),
      '/automation/runs/run-1',
    );
    expect(appRouteForDeepLink('/automation'), '/automation');
    expect(appRouteForDeepLink('/transactions/tx-1'), '/transactions/tx-1');
    expect(routeForEntity('automation_run', 'run-1'), '/automation/runs/run-1');
    expect(
      routeForEntity('automation_suggestion', 'sug-1'),
      '/automation/suggestions',
    );
  });
}
