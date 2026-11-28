import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/automation/data/automation_api.dart';
import 'package:montra_mobile/features/automation/presentation/automation_run_screen.dart';

import '../../helpers/automation_fakes.dart';

void main() {
  late MockAutomationApi api;

  setUpAll(registerAutomationFallbacks);

  setUp(() {
    api = MockAutomationApi();
    when(() => api.rules())
        .thenAnswer((_) async => autoRules(<AutomationRuleDto>[autoRule()]));
    when(() => api.runs()).thenAnswer((_) async => <AutomationRunDto>[]);
  });

  List<Override> overrides() => <Override>[
    automationApiProvider.overrideWithValue(api),
  ];

  Future<GoRouter> pump(WidgetTester tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = automationApp(
      '/automation/runs/run-1',
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pump();
    await tester.pump();
    return r.router;
  }

  testWidgets('a running run shows its progress, polls until it finishes '
      'and can be cancelled', (WidgetTester tester) async {
    int reads = 0;
    when(() => api.run('run-1')).thenAnswer((_) async {
      reads++;
      return reads == 1
          ? autoRun(status: 'running', processed: 50, changed: 4)
          : autoRun();
    });
    when(() => api.cancelRun(any(), version: any(named: 'version')))
        .thenAnswer((_) async => autoRun(status: 'cancelled'));
    final SemanticsHandle semantics = tester.ensureSemantics();
    await pump(tester);
    expect(find.text('Running'), findsOneWidget);
    expect(find.text('50 of 200 checked'), findsWidgets);
    expect(find.bySemanticsLabel('Progress'), findsOneWidget);
    final LinearProgressIndicator bar = tester.widget(
      find.byType(LinearProgressIndicator),
    );
    expect(bar.value, 0.25);
    expect(find.text('Cancel run'), findsOneWidget);

    await tester.pump(runPollInterval);
    await tester.pump();
    await tester.pump();
    expect(reads, 2);
    expect(find.text('Finished'), findsWidgets);
    expect(find.text('Cancel run'), findsNothing);
    expect(find.text('Undo this run'), findsOneWidget);
    semantics.dispose();
  });

  testWidgets('Cancel confirms and sends the version', (
    WidgetTester tester,
  ) async {
    when(() => api.run('run-1')).thenAnswer(
      (_) async => autoRun(status: 'running', processed: 50, version: 7),
    );
    when(() => api.cancelRun(any(), version: any(named: 'version')))
        .thenAnswer((_) async => autoRun(status: 'cancelled'));
    await pump(tester);
    await tester.tap(find.text('Cancel run'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));
    expect(find.text('Cancel this run?'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Cancel run'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));
    verify(() => api.cancelRun('run-1', version: 7)).called(1);
  });

  testWidgets('Undo this run confirms, sends the version and shows the '
      'undo progress and result', (WidgetTester tester) async {
    int stage = 0;
    when(() => api.run('run-1')).thenAnswer(
      (_) async => switch (stage) {
        0 => autoRun(version: 4),
        1 => autoRun(undoStatus: 'running', undone: 3, undoSkipped: 1),
        _ => autoRun(undoStatus: 'completed', undone: 8, undoSkipped: 2),
      },
    );
    when(() => api.undoRun(any(), version: any(named: 'version')))
        .thenAnswer((_) async {
          stage = 1;
          return autoRun(undoStatus: 'queued');
        });
    await pump(tester);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Undo this run'));
    await tester.pumpAndSettle();
    expect(
      find.textContaining('10 changes go back to how they were.'),
      findsOneWidget,
    );
    await tester.tap(find.widgetWithText(FilledButton, 'Undo this run').last);
    await tester.pump();
    await tester.pump();
    await tester.pump();
    verify(() => api.undoRun('run-1', version: 4)).called(1);
    expect(find.text('4 of 10 handled'), findsWidgets);
    stage = 2;
    await tester.pump(runPollInterval);
    await tester.pump();
    await tester.pump();
    await tester.pumpAndSettle();
    expect(
      find.text('Undone: 8 changes. Kept: 2 you changed since.'),
      findsOneWidget,
    );
    expect(find.text('Undo this run'), findsNothing);
  });

  testWidgets('a run that is not yours shows not found', (
    WidgetTester tester,
  ) async {
    when(() => api.run('run-1'))
        .thenThrow(autoError(ErrorObjectCode.notFound, status: 404));
    await pump(tester);
    await tester.pumpAndSettle();
    expect(find.text('Run not found'), findsOneWidget);
  });
}
