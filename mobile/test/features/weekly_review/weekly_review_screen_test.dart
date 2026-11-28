import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';

import 'weekly_review_fixtures.dart';

/// Weekly Review (WAVE4 §6): the tasks with their live counts and links to
/// the screen and filter the count comes from, "not this week", finishing
/// with a private note and an Idempotency-Key, the reminder, honest error
/// states, and 200 % text in English and Hindi.
void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  Finder task(String code) => find.byKey(ValueKey<String>('review-task-$code'));

  testWidgets('tasks show their counts and status in words; done is ticked', (
    WidgetTester tester,
  ) async {
    await pumpReview(tester, AppRoutes.weeklyReview, FakeWeeklyReviewApi());
    expect(find.text(en.wrTitle), findsOneWidget);
    expect(find.text(en.wrStreakWeeks(2)), findsOneWidget);
    expect(find.text(en.wrStreakUntilLastWeek), findsOneWidget);
    expect(find.text(en.wrOpenTasks(2)), findsOneWidget);
    expect(find.text(en.wrTasksSummary(2, 1, 0)), findsOneWidget);
    expect(
      find.descendant(
        of: task('uncategorized_transactions'),
        matching: find.text(en.wrTaskUncategorizedBody(3)),
      ),
      findsOneWidget,
    );
    expect(
      find.descendant(
        of: task('bills_due'),
        matching: find.text(en.wrTaskBillsBody(1)),
      ),
      findsOneWidget,
    );
    expect(
      find.descendant(
        of: task('receipts_to_review'),
        matching: find.text(en.wrStatusDone),
      ),
      findsOneWidget,
    );
    expect(
      find.descendant(
        of: task('receipts_to_review'),
        matching: find.text(en.wrTaskOpen),
      ),
      findsNothing,
    );
    // The week in numbers.
    expect(find.text(en.wrNumbersTitle), findsOneWidget);
    expect(find.text('Groceries'), findsOneWidget);
    expect(find.text('FreshMart'), findsOneWidget);
  });

  testWidgets('a task opens its screen with the same filter as its link', (
    WidgetTester tester,
  ) async {
    await pumpReview(tester, AppRoutes.weeklyReview, FakeWeeklyReviewApi());
    await tester.tap(
      find.descendant(
        of: task('bills_due'),
        matching: find.text(en.wrTaskOpen),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('$openedPrefix/bills?due_within_days=7'), findsOneWidget);
  });

  testWidgets('"Not this week" is sent for the shown week and can be undone', (
    WidgetTester tester,
  ) async {
    final FakeWeeklyReviewApi api = FakeWeeklyReviewApi();
    await pumpReview(tester, AppRoutes.weeklyReview, api);
    await tester.tap(
      find.descendant(
        of: task('bills_due'),
        matching: find.text(en.wrTaskSkip),
      ),
    );
    await tester.pumpAndSettle();
    expect(api.skips.single, ('bills_due', weekStart, true));
    expect(
      find.descendant(
        of: task('bills_due'),
        matching: find.text(en.wrStatusSkipped),
      ),
      findsOneWidget,
    );
    await tester.tap(
      find.descendant(
        of: task('bills_due'),
        matching: find.text(en.wrTaskUnskip),
      ),
    );
    await tester.pumpAndSettle();
    expect(api.skips.last, ('bills_due', weekStart, false));
  });

  testWidgets('finishing sends the note once with an Idempotency-Key, then '
      'shows the week finished', (WidgetTester tester) async {
    final FakeWeeklyReviewApi api = FakeWeeklyReviewApi();
    await pumpReview(tester, AppRoutes.weeklyReview, api);
    await tester.enterText(
      find.widgetWithText(TextField, en.wrNoteLabel),
      '  Sorted the receipts.  ',
    );
    await tester.tap(find.text(en.wrFinishAction).last);
    await tester.pumpAndSettle();
    final (WeeklyReviewFinishInput input, String key) = api.finishes.single;
    expect(input.weekStart, weekStart);
    expect(input.note, 'Sorted the receipts.');
    expect(key.length, greaterThanOrEqualTo(Idempotency.minLength));
    expect(find.text(en.wrFinishDoneTitle), findsOneWidget);
    expect(find.text(en.wrFinishedBadge), findsOneWidget);
    expect(find.text(en.wrStreakWeeks(3)), findsOneWidget);
    await tester.tap(find.text(en.wrFinishView));
    await tester.pumpAndSettle();
    expect(find.text(en.wrRecordSnapshot), findsOneWidget);
  });

  testWidgets('a secret in the note is shown under the field; nothing else '
      'changes', (WidgetTester tester) async {
    final FakeWeeklyReviewApi api = FakeWeeklyReviewApi()
      ..finishError = const ApiException(
        kind: ApiErrorKind.server,
        code: ErrorObjectCode.validationError,
        details: <Detail>[
          Detail(code: 'contains_secret', field: 'body.note', message: 'x'),
        ],
      );
    await pumpReview(tester, AppRoutes.weeklyReview, api);
    await tester.enterText(
      find.widgetWithText(TextField, en.wrNoteLabel),
      'pin 1234',
    );
    await tester.tap(find.text(en.wrFinishAction).last);
    await tester.pumpAndSettle();
    expect(find.text(en.wrErrNoteSecret), findsOneWidget);
    expect(find.text(en.wrFinishDoneTitle), findsNothing);
  });

  testWidgets('nothing to do says so; a failed load shows the error and a '
      'retry', (WidgetTester tester) async {
    final FakeWeeklyReviewApi api = FakeWeeklyReviewApi(
      review: reviewJson(tasks: <Map<String, Object?>>[], streak: 0),
      currentError: const ApiException(
        kind: ApiErrorKind.server,
        statusCode: 500,
      ),
    );
    await pumpReview(tester, AppRoutes.weeklyReview, api);
    expect(find.text(en.actionRetry), findsOneWidget);
    api.currentError = null;
    await tester.tap(find.text(en.actionRetry));
    await tester.pumpAndSettle();
    expect(find.text(en.wrTasksEmptyTitle), findsOneWidget);
    expect(find.text(en.wrStreakNone), findsOneWidget);
  });

  testWidgets('the reminder is saved with the shown version', (
    WidgetTester tester,
  ) async {
    final FakeWeeklyReviewApi api = FakeWeeklyReviewApi();
    await pumpReview(tester, AppRoutes.weeklyReview, api);
    final Finder toggle = find.widgetWithText(
      SwitchListTile,
      en.wrReminderEnable,
    );
    await tester.ensureVisible(toggle);
    await tester.tap(toggle);
    await tester.pumpAndSettle();
    await tester.tap(find.text(en.wrReminderSave));
    await tester.pumpAndSettle();
    final WeeklyReviewSettingsInput saved = api.savedSettings.single;
    expect(saved.reminderEnabled, isTrue);
    expect(saved.reminderWeekday.json, 'sunday');
    expect(saved.reminderTime, '18:00');
    expect(saved.version, 0);
    expect(find.text(en.wrReminderSaved), findsOneWidget);
  });

  for (final Locale locale in const <Locale>[Locale('en'), Locale('hi')]) {
    testWidgets('200 % text in ${locale.languageCode} lays out without '
        'overflow', (WidgetTester tester) async {
      await pumpReview(
        tester,
        AppRoutes.weeklyReview,
        FakeWeeklyReviewApi(),
        locale: locale,
        textScale: 2,
        phone: true,
      );
      final AppLocalizations l = locale.languageCode == 'hi' ? hi : en;
      expect(find.text(l.wrTitle), findsOneWidget);
      expect(tester.takeException(), isNull);
      final Finder list = find.byType(Scrollable).first;
      for (int i = 0; i < 60; i++) {
        await tester.drag(list, const Offset(0, -500));
        await tester.pump();
        expect(tester.takeException(), isNull);
        if (find.text(l.wrReminderSave).evaluate().isNotEmpty) {
          break;
        }
      }
      await tester.pumpAndSettle();
      expect(find.text(l.wrReminderSave), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }
}
