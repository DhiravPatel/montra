import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';

import 'weekly_review_fixtures.dart';

/// Past reviews: the list, one review's snapshot and numbers, the note
/// edited with its version, another person's review as not found, and
/// 200 % text in English and Hindi.
void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  testWidgets('lists finished reviews and opens one', (
    WidgetTester tester,
  ) async {
    await pumpReview(
      tester,
      AppRoutes.weeklyReviewHistory,
      FakeWeeklyReviewApi(),
    );
    expect(find.text(en.wrHistoryTitle), findsOneWidget);
    expect(find.text(en.wrHistoryTasks(2)), findsOneWidget);
    expect(find.text(en.wrHistoryOpen(1)), findsOneWidget);
    expect(find.text(en.wrHistoryHasNote), findsOneWidget);
    await tester.tap(
      find.byKey(const ValueKey<String>('review-history-$reviewId')),
    );
    await tester.pumpAndSettle();
    expect(find.text(en.wrRecordSnapshot), findsOneWidget);
  });

  testWidgets('no finished reviews yet', (WidgetTester tester) async {
    final FakeWeeklyReviewApi api = FakeWeeklyReviewApi()
      ..finished = <WeeklyReviewListItem>[];
    await pumpReview(tester, AppRoutes.weeklyReviewHistory, api);
    expect(find.text(en.wrHistoryEmptyTitle), findsOneWidget);
  });

  testWidgets('a review shows its snapshot and numbers; the note is saved '
      'with the shown version', (WidgetTester tester) async {
    final FakeWeeklyReviewApi api = FakeWeeklyReviewApi();
    await pumpReview(tester, AppRoutes.weeklyReviewRecord(reviewId), api);
    expect(find.text(en.wrTaskUncategorized), findsOneWidget);
    expect(find.text(en.wrRecordCount(3)), findsOneWidget);
    expect(find.text(en.wrStatusOpen), findsOneWidget);
    expect(find.text(en.wrNumbersTitle), findsOneWidget);
    final Finder note = find.widgetWithText(TextField, en.wrNoteLabel);
    expect(find.text('Sorted the receipts.'), findsOneWidget);
    await tester.enterText(note, 'Edited');
    await tester.pumpAndSettle();
    await tester.tap(find.text(en.wrNoteSave));
    await tester.pumpAndSettle();
    expect(api.notes.single, (reviewId, 'Edited', 1));
    expect(find.text(en.wrNoteSaved), findsOneWidget);
  });

  testWidgets('another person\'s review answers as not found', (
    WidgetTester tester,
  ) async {
    final FakeWeeklyReviewApi api = FakeWeeklyReviewApi()
      ..recordError = const ApiException(
        kind: ApiErrorKind.server,
        code: ErrorObjectCode.notFound,
        statusCode: 404,
      );
    await pumpReview(tester, AppRoutes.weeklyReviewRecord(reviewId), api);
    expect(find.text(en.wrRecordNotFound), findsOneWidget);
    expect(find.text(en.wrRecordBack), findsOneWidget);
  });

  for (final Locale locale in const <Locale>[Locale('en'), Locale('hi')]) {
    testWidgets('200 % text in ${locale.languageCode}: a past review lays out '
        'without overflow', (WidgetTester tester) async {
      await pumpReview(
        tester,
        AppRoutes.weeklyReviewRecord(reviewId),
        FakeWeeklyReviewApi(),
        locale: locale,
        textScale: 2,
        phone: true,
      );
      final AppLocalizations l = locale.languageCode == 'hi' ? hi : en;
      expect(find.text(l.wrRecordSnapshot), findsOneWidget);
      expect(tester.takeException(), isNull);
      final Finder list = find.byType(Scrollable).first;
      for (int i = 0; i < 40; i++) {
        await tester.drag(list, const Offset(0, -500));
        await tester.pump();
        expect(tester.takeException(), isNull);
      }
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
    });
  }
}
