import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/automation/data/automation_api.dart';

import '../../helpers/automation_fakes.dart';

void main() {
  late MockAutomationApi api;

  setUpAll(registerAutomationFallbacks);

  setUp(() {
    api = MockAutomationApi();
    when(() => api.rules())
        .thenAnswer((_) async => autoRules(<AutomationRuleDto>[autoRule()]));
    when(() => api.runs()).thenAnswer((_) async => <AutomationRunDto>[]);
    when(() => api.suggestions())
        .thenAnswer((_) async => <AutomationSuggestionDto>[]);
    when(() => api.preview(any())).thenAnswer((_) async => autoPreview());
    when(() => api.rule('rule-1')).thenAnswer((_) async => autoRule());
  });

  List<Override> overrides() => <Override>[
    automationApiProvider.overrideWithValue(api),
  ];

  Future<GoRouter> pump(WidgetTester tester, String location) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = automationApp(
      location,
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  Future<void> scrollTo(WidgetTester tester, Finder f) async {
    await tester.scrollUntilVisible(
      f,
      300,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
  }

  /// A draft the form accepts: a name, description text, and Notify me
  /// instead of the set-category action that needs a category.
  Future<void> fillValidDraft(WidgetTester tester) async {
    await tester.enterText(find.byKey(const Key('automation.name')), 'Food');
    await tester.enterText(
      find.byKey(const ValueKey<String>('cond-text-0')),
      'swiggy',
    );
    await scrollTo(tester, find.textContaining('Add action ('));
    await tester.tap(find.textContaining('Add action ('));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Notify me'));
    await tester.pumpAndSettle();
    await scrollTo(tester, find.byTooltip('Options for action 1'));
    await tester.tap(find.byTooltip('Options for action 1'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Remove'));
    await tester.pumpAndSettle();
  }

  bool hasFocus(WidgetTester tester, Finder input) {
    final FocusNode? focus = FocusManager.instance.primaryFocus;
    return focus != null &&
        focus.context != null &&
        find
            .descendant(
              of: input,
              matching: find.byWidget(focus.context!.widget),
            )
            .evaluate()
            .isNotEmpty;
  }

  testWidgets('the form checks the draft before saving: messages at each '
      'invalid input, focus on the first one, nothing sent', (
    WidgetTester tester,
  ) async {
    await pump(tester, '/automation/new');
    await tester.enterText(find.byKey(const Key('automation.name')), 'Food');
    await tester.tap(find.text('Save rule'));
    await tester.pumpAndSettle();
    verifyNever(() => api.create(any(), key: any(named: 'key')));
    // The description text and the set-category action are missing.
    expect(find.text('This is required.'), findsNWidgets(2));
    expect(hasFocus(tester, find.byKey(const Key('automation.name'))), isFalse);
    expect(
      hasFocus(tester, find.byKey(const ValueKey<String>('cond-text-0'))),
      isTrue,
    );
  });

  testWidgets('a server error on a condition (body.conditions[0].text) '
      'shows at that condition and focuses its input', (
    WidgetTester tester,
  ) async {
    when(() => api.create(any(), key: any(named: 'key'))).thenThrow(
      const ApiException(
        kind: ApiErrorKind.server,
        code: ErrorObjectCode.validationError,
        statusCode: 422,
        message: 'Check the rule.',
        details: <Detail>[
          Detail(
            field: 'body.conditions[0].text',
            code: 'invalid_characters',
            message: 'Use plain text.',
          ),
        ],
      ),
    );
    await pump(tester, '/automation/new');
    await fillValidDraft(tester);
    await tester.tap(find.text('Save rule'));
    await tester.pumpAndSettle();
    expect(find.text('Use plain text.'), findsOneWidget);
    expect(
      hasFocus(tester, find.byKey(const ValueKey<String>('cond-text-0'))),
      isTrue,
    );
  });

  testWidgets('the editor works at 200% text', (WidgetTester tester) async {
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    await pump(tester, '/automation/rule-1');
    expect(tester.takeException(), isNull);
    await scrollTo(tester, find.text('Live preview'));
    expect(tester.takeException(), isNull);
  });

  testWidgets('the live preview shows counts, changes, effects and '
      'localized skip reasons', (WidgetTester tester) async {
    await pump(tester, '/automation/new');
    await scrollTo(tester, find.text('Live preview'));
    await scrollTo(tester, find.textContaining('120 transactions checked'));
    expect(
      find.text('120 transactions checked · 3 match · 2 would change'),
      findsOneWidget,
    );
    await scrollTo(tester, find.text('Swiggy order'));
    expect(find.text('category Shopping → Food'), findsOneWidget);
    expect(find.text('added tag Work'), findsOneWidget);
    expect(find.text('You would be notified'), findsOneWidget);
    expect(
      find.text(
        'Set merchant skipped: you set it by hand, and the rule does not '
        'change values you set',
      ),
      findsOneWidget,
    );
  });

  testWidgets('typing previews the draft after a pause', (
    WidgetTester tester,
  ) async {
    await pump(tester, '/automation/new');
    clearInteractions(api);
    await tester.enterText(
      find.byKey(const ValueKey<String>('cond-text-0')),
      'swi',
    );
    await tester.pump(const Duration(milliseconds: 200));
    await tester.enterText(
      find.byKey(const ValueKey<String>('cond-text-0')),
      'swiggy',
    );
    await tester.pump(const Duration(milliseconds: 300));
    verifyNever(() => api.preview(any()));
    await tester.pump(const Duration(milliseconds: 400));
    await tester.pumpAndSettle();
    final AutomationPreviewInput input =
        verify(() => api.preview(captureAny())).captured.single
            as AutomationPreviewInput;
    final Map<String, Object?> rule =
        input.toJson()['rule']! as Map<String, Object?>;
    expect(rule['name'], 'Untitled rule');
    expect((rule['conditions']! as List<Object?>).single, <String, Object?>{
      'field': 'description',
      'operator': 'contains',
      'text': 'swiggy',
    });
  });

  testWidgets('the condition builder shows the inputs of the chosen field '
      'and test; the action builder adds actions and marks unavailable '
      'ones', (WidgetTester tester) async {
    await pump(tester, '/automation/new');
    await tester.tap(find.byKey(const ValueKey<String>('cond-field-0')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Amount').last);
    await tester.pumpAndSettle();
    expect(find.text('From amount'), findsOneWidget);
    expect(find.text('To amount'), findsOneWidget);
    expect(find.text('INR'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey<String>('cond-op-0-amount')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('above').last);
    await tester.pumpAndSettle();
    expect(find.text('From amount'), findsNothing);
    expect(find.text('Amount'), findsWidgets);

    await scrollTo(tester, find.textContaining('Add action ('));
    await tester.tap(find.textContaining('Add action ('));
    await tester.pumpAndSettle();
    expect(find.text('Set category'), findsNothing);
    expect(find.text('Not available here'), findsOneWidget);
    await tester.tap(find.text('Notify me'));
    await tester.pumpAndSettle();
    expect(find.text('2. Notify me'), findsOneWidget);
  });

  testWidgets('save creates the rule with an Idempotency-Key reused on '
      'retry, and maps field errors to their inputs', (
    WidgetTester tester,
  ) async {
    final List<String> keys = <String>[];
    when(() => api.create(any(), key: any(named: 'key')))
        .thenAnswer((Invocation i) async {
          keys.add(i.namedArguments[#key]! as String);
          throw const ApiException(
            kind: ApiErrorKind.server,
            code: ErrorObjectCode.validationError,
            statusCode: 422,
            message: 'Check the rule.',
            details: <Detail>[
              Detail(
                field: 'body.name',
                code: 'required',
                message: 'Name the rule.',
              ),
              Detail(
                field: 'body.conditions[0].text',
                code: 'contains_secret',
                message: 'No secrets',
              ),
              Detail(
                field: 'body.actions[0].ref_id',
                code: 'not_found',
                message: 'Gone',
              ),
            ],
          );
        });
    await pump(tester, '/automation/new');
    await fillValidDraft(tester);
    await tester.tap(find.text('Save rule'));
    await tester.pumpAndSettle();
    expect(find.text('This is required.'), findsOneWidget);
    // The first invalid input (the name) has focus.
    expect(
      tester
          .widget<TextField>(find.byKey(const Key('automation.name')))
          .focusNode!
          .hasFocus,
      isTrue,
    );
    expect(
      find.text('Do not store card numbers, CVVs, PINs or OTPs in Montra.'),
      findsWidgets,
    );
    await tester.tap(find.text('Save rule'));
    await tester.pumpAndSettle();
    expect(keys, hasLength(2));
    expect(keys.first, keys.last);
    await scrollTo(tester, find.text('Choose one of yours; this one is gone.'));
  });

  testWidgets('a saved rule is edited with its version; a version conflict '
      'reloads it', (WidgetTester tester) async {
    when(() => api.update(any(), any()))
        .thenThrow(autoError(ErrorObjectCode.versionConflict, status: 409));
    await pump(tester, '/automation/rule-1');
    expect(find.text('Edit rule'), findsOneWidget);
    expect(find.text('Swiggy is food'), findsOneWidget);
    await tester.enterText(
      find.byKey(const Key('automation.name')),
      'Swiggy and Zomato',
    );
    await tester.tap(find.text('Save rule'));
    await tester.pumpAndSettle();
    final AutomationRulePatch patch =
        verify(() => api.update('rule-1', captureAny())).captured.single
            as AutomationRulePatch;
    expect(patch.version, 3);
    expect(patch.name, 'Swiggy and Zomato');
    expect(find.textContaining('This changed somewhere else'), findsOneWidget);
    verify(() => api.rule('rule-1')).called(2);
  });

  testWidgets('a rule that is not yours shows not found', (
    WidgetTester tester,
  ) async {
    when(() => api.rule('rule-x'))
        .thenThrow(autoError(ErrorObjectCode.notFound, status: 404));
    await pump(tester, '/automation/rule-x');
    expect(find.text('Rule not found'), findsOneWidget);
    expect(find.text('Back to rules'), findsOneWidget);
  });
}
