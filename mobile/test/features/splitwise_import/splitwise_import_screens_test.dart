import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart' show ProviderScope;
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/routes/splitwise_import_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/connectivity.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_uploader.dart';
import 'package:montra_mobile/core/storage/secure_store.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/people/data/people_api.dart';
import 'package:montra_mobile/features/splitwise_import/data/splitwise_import_api.dart';
import 'package:montra_mobile/features/splitwise_import/presentation/splitwise_import_chip.dart';

import '../../helpers/fakes.dart';
import '../../helpers/files_fakes.dart';
import '../../helpers/finance_fakes.dart' show signedInOverrides;
import '../../helpers/group_money_fakes.dart';
import '../../helpers/people_fakes.dart';
import '../../helpers/test_app.dart';
import 'splitwise_fakes.dart';

void main() {
  late MockSplitwiseImportApi api;
  late MockPeopleApi people;
  late MockFileUploader uploader;
  late FakeFileSource source;

  setUpAll(() {
    registerSplitwiseFallbacks();
    registerFileFallbacks();
  });

  setUp(() {
    api = MockSplitwiseImportApi();
    people = MockPeopleApi();
    uploader = MockFileUploader();
    source = FakeFileSource();
    stubPeople(people);
    when(() => people.group(any())).thenAnswer((_) async => goaGroup());
    when(() => api.list(any()))
        .thenAnswer((_) async => <SplitwiseBatchSummaryDto>[summary()]);
    when(() => api.get(any(), any())).thenAnswer((_) async => batch());
  });

  List<Override> overrides() => <Override>[
    splitwiseImportApiProvider.overrideWithValue(api),
    peopleApiProvider.overrideWithValue(people),
    fileUploaderProvider.overrideWithValue(uploader),
    fileSourceProvider.overrideWithValue(source),
  ];

  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
  }) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.5;
    addTearDown(tester.view.reset);
    // This feature's own routes (as registered in the app), so the
    // screens are tested without building every other feature.
    final GoRouter router = GoRouter(
      initialLocation: location,
      routes: <RouteBase>[
        ...splitwiseImportRoutes(),
        GoRoute(
          path: '/groups/:groupId/:rest',
          builder: (BuildContext context, GoRouterState state) =>
              Scaffold(body: Text('other ${state.uri}')),
        ),
      ],
    );
    await tester.pumpWidget(
      ProviderScope(
        retry: (int retryCount, Object error) => null,
        overrides: <Override>[
          appConfigProvider.overrideWithValue(testConfig),
          connectivityMonitorProvider.overrideWithValue(
            FakeConnectivityMonitor(),
          ),
          secureStoreProvider.overrideWithValue(MemorySecureStore()),
          ...signedInOverrides(),
          ...overrides(),
        ],
        child: MaterialApp.router(
          theme: AppTheme.light(),
          locale: locale,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          routerConfig: router,
        ),
      ),
    );
    await tester.pumpAndSettle();
    return router;
  }

  const String history = '/groups/$gid/splitwise-import';
  const String draft = '/groups/$gid/splitwise-import/$kBatch';

  /// A button of type [T] (including its `.icon` variants) labelled [text].
  Finder button<T extends Widget>(String text) => find.ancestor(
    of: find.text(text),
    matching: find.byWidgetPredicate((Widget w) => w is T),
  );

  /// The button labelled [text] in the open dialog.
  Finder inDialog(String text) =>
      find.descendant(of: find.byType(AlertDialog), matching: find.text(text));

  SubmitButton submit(WidgetTester tester, String label) =>
      tester.widget<SubmitButton>(find.widgetWithText(SubmitButton, label));

  Future<void> tapVisible(WidgetTester tester, Finder finder) async {
    await tester.ensureVisible(finder);
    await tester.pumpAndSettle();
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  group('history', () {
    testWidgets('an admin sees each import with its counts and can undo', (
      WidgetTester tester,
    ) async {
      when(() => api.step(any(), any(), any(), version: any(named: 'version')))
          .thenAnswer((_) async => batch(status: 'undone', importedCount: 15));
      await pump(tester, history);
      expect(find.text('goa-trip_2026-11-18_export.csv'), findsOneWidget);
      expect(find.text('Imported'), findsOneWidget);
      expect(
        find.text('Expenses: 12 · Payments: 3 · Skipped: 2'),
        findsOneWidget,
      );
      expect(find.text('15 records imported'), findsOneWidget);
      expect(find.text('New import'), findsOneWidget);

      await tapVisible(tester, button<OutlinedButton>('Undo import'));
      expect(find.text('Undo this import?'), findsOneWidget);
      expect(find.textContaining('15 records it added'), findsOneWidget);
      when(() => api.list(any())).thenAnswer(
        (_) async => <SplitwiseBatchSummaryDto>[
          summary(status: 'undone', canUndo: false, version: 5),
        ],
      );
      await tester.tap(inDialog('Undo import'));
      await tester.pumpAndSettle();
      verify(() => api.step(gid, kBatch, SplitwiseImportStep.undo, version: 4))
          .called(1);
      expect(find.text('Import undone.'), findsOneWidget);
      expect(find.text('Undone'), findsOneWidget);
      expect(button<OutlinedButton>('Undo import'), findsNothing);
    });

    testWidgets('undo that is no longer possible says why', (
      WidgetTester tester,
    ) async {
      when(() => api.list(any())).thenAnswer(
        (_) async => <SplitwiseBatchSummaryDto>[
          summary(canUndo: false, undoBlocked: 'commented'),
        ],
      );
      await pump(tester, history);
      expect(
        find.text("Can't be undone: a member commented on an imported record."),
        findsOneWidget,
      );
      expect(button<OutlinedButton>('Undo import'), findsNothing);
    });

    testWidgets('a refused undo is explained in words', (
      WidgetTester tester,
    ) async {
      when(() => api.step(any(), any(), any(), version: any(named: 'version')))
          .thenThrow(
            splitwiseError(
              ErrorObjectCode.conflict,
              detail: 'splitwise_import_changed',
              params: <String, String>{'reason': 'expense_changed'},
              status: 409,
            ),
          );
      await pump(tester, history);
      await tapVisible(tester, button<OutlinedButton>('Undo import'));
      await tester.tap(inDialog('Undo import'));
      await tester.pumpAndSettle();
      expect(
        find.text("Can't be undone: a member changed an imported expense."),
        findsOneWidget,
      );
    });

    testWidgets('members see the history read-only', (
      WidgetTester tester,
    ) async {
      when(() => people.group(any()))
          .thenAnswer((_) async => goaGroup(myRole: 'member'));
      await pump(tester, history);
      expect(find.textContaining('Only group admins'), findsOneWidget);
      expect(find.text('New import'), findsNothing);
      expect(button<OutlinedButton>('Undo import'), findsNothing);
      expect(find.text('Open'), findsOneWidget);
    });

    testWidgets('an empty history invites an admin to import', (
      WidgetTester tester,
    ) async {
      when(() => api.list(any()))
          .thenAnswer((_) async => <SplitwiseBatchSummaryDto>[]);
      await pump(tester, history);
      expect(find.text('Nothing imported yet'), findsOneWidget);
      expect(
        find.textContaining('Export the group from Splitwise'),
        findsOneWidget,
      );
      expect(button<FilledButton>('New import'), findsOneWidget);
    });

    testWidgets('a group the user cannot see answers not found', (
      WidgetTester tester,
    ) async {
      when(() => people.group(any()))
          .thenThrow(splitwiseError(ErrorObjectCode.notFound, status: 404));
      when(() => api.list(any()))
          .thenThrow(splitwiseError(ErrorObjectCode.notFound, status: 404));
      await pump(tester, history);
      expect(find.text('Group not found'), findsOneWidget);
      expect(
        find.text("It may have been deleted, or you're no longer a member."),
        findsOneWidget,
      );
      expect(find.text('Back to groups'), findsOneWidget);
      // Nothing about the group or its imports leaks.
      expect(find.text('New import'), findsNothing);
      expect(find.text('Undo import'), findsNothing);
    });

    testWidgets('an import that is gone answers not found', (
      WidgetTester tester,
    ) async {
      when(() => api.get(any(), any()))
          .thenThrow(splitwiseError(ErrorObjectCode.notFound, status: 404));
      await pump(tester, draft);
      expect(find.text('Import not found'), findsOneWidget);
      expect(find.text('Import history'), findsOneWidget);
      expect(find.text('Confirm import'), findsNothing);
    });

    testWidgets('a refused history shows the permission state', (
      WidgetTester tester,
    ) async {
      when(() => api.list(any()))
          .thenThrow(splitwiseError(ErrorObjectCode.forbidden, status: 403));
      await pump(tester, history);
      expect(find.byIcon(Icons.lock_outline), findsOneWidget);
    });

    testWidgets('reads in Hindi', (WidgetTester tester) async {
      await pump(tester, history, locale: const Locale('hi'));
      expect(find.text('Splitwise से इंपोर्ट करें'), findsOneWidget);
      expect(find.text('इंपोर्ट वापस लें'), findsOneWidget);
    });
  });

  group('new import', () {
    testWidgets('asks for the file first', (WidgetTester tester) async {
      await pump(tester, '/groups/$gid/splitwise-import/new');
      expect(find.text('Choose the CSV file'), findsOneWidget);
      await tapVisible(tester, find.text('Upload and read'));
      expect(find.text('Choose the Splitwise export first.'), findsOneWidget);
      verifyNever(() => api.create(any(), any(), key: any(named: 'key')));
    });

    /// Picks and uploads `goa.csv` (answered as file `f-goa`).
    Future<void> pickAndUpload(WidgetTester tester) async {
      source.enqueue(
        pickedFile(
          name: 'goa.csv',
          text: 'Date,Description',
          mimeType: 'text/csv',
        ),
      );
      when(
        () => uploader.upload(
          any(),
          any(),
          onStage: any(named: 'onStage'),
          onProgress: any(named: 'onProgress'),
          cancelToken: any(named: 'cancelToken'),
        ),
      ).thenAnswer(
        (_) async => fileDto(
          id: 'f-goa',
          purpose: 'splitwise_import',
          name: 'goa.csv',
          contentType: 'text/csv',
        ),
      );
      await pump(tester, '/groups/$gid/splitwise-import/new');
      await tapVisible(tester, find.text('Choose the CSV file'));
      expect(find.text('goa.csv'), findsOneWidget);
      await tapVisible(tester, find.text('Upload and read'));
    }

    testWidgets('a file still being checked for malware is read again '
        'without uploading it twice', (WidgetTester tester) async {
      int calls = 0;
      when(() => api.create(any(), any(), key: any(named: 'key')))
          .thenAnswer((_) async {
            calls++;
            if (calls == 1) {
              throw splitwiseError(
                ErrorObjectCode.conflict,
                detail: 'file_scan_pending',
                status: 409,
              );
            }
            return batch();
          });
      await pickAndUpload(tester);
      expect(
        find.text(
          "We're still checking this file for malware. Try again in a moment.",
        ),
        findsOneWidget,
      );
      await tapVisible(tester, find.text('Try again'));
      expect(find.text('Step 1 of 2: Match names'), findsOneWidget);
      verify(
        () => uploader.upload(
          any(),
          any(),
          onStage: any(named: 'onStage'),
          onProgress: any(named: 'onProgress'),
          cancelToken: any(named: 'cancelToken'),
        ),
      ).called(1);
      verify(() => api.create(gid, 'f-goa', key: any(named: 'key'))).called(2);
    });

    testWidgets('an infected or unreadable file is explained in words', (
      WidgetTester tester,
    ) async {
      when(() => api.create(any(), any(), key: any(named: 'key'))).thenThrow(
        splitwiseError(
          ErrorObjectCode.conflict,
          detail: 'file_infected',
          status: 409,
        ),
      );
      await pickAndUpload(tester);
      expect(
        find.text(
          'This file was blocked because it contains malware. Remove it and upload a different one.',
        ),
        findsOneWidget,
      );
      // Another file is needed: the button uploads again.
      expect(find.text('Upload and read'), findsOneWidget);
      expect(find.text('Try again'), findsNothing);

      when(() => api.create(any(), any(), key: any(named: 'key'))).thenThrow(
        splitwiseError(
          ErrorObjectCode.domainRuleViolation,
          detail: 'splitwise_file_invalid',
          params: <String, String>{'reason': 'no_total_row'},
        ),
      );
      await tapVisible(tester, find.text('Upload and read'));
      expect(
        find.text(
          'The file has no Total balance row. Export the whole group from Splitwise.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('members cannot start one', (WidgetTester tester) async {
      when(() => people.group(any()))
          .thenAnswer((_) async => goaGroup(myRole: 'member'));
      await pump(tester, '/groups/$gid/splitwise-import/new');
      expect(find.byIcon(Icons.lock_outline), findsOneWidget);
      expect(find.text('Upload and read'), findsNothing);
    });
  });

  group('wizard', () {
    testWidgets('names are matched one by one, and Next waits for all', (
      WidgetTester tester,
    ) async {
      when(() => api.get(any(), any())).thenAnswer(
        (_) async => batch(
          members: <Map<String, Object?>>[
            <String, Object?>{'name': 'Asha', 'user_id': me, 'suggested': true},
            <String, Object?>{'name': 'Ravi K', 'suggested': false},
          ],
          unmapped: <String>['Ravi K'],
          blockers: <String>['members_unmapped'],
        ),
      );
      when(() => api.update(any(), any(), any()))
          .thenAnswer((_) async => batch(version: 4));
      await pump(tester, draft);
      expect(find.text('Step 1 of 2: Match names'), findsOneWidget);
      expect(find.text('Invite these people first'), findsOneWidget);
      expect(find.textContaining('Ravi K'), findsWidgets);
      expect(find.text('Suggested: same name'), findsOneWidget);
      expect(submit(tester, 'Next').onPressed, isNull);

      await tapVisible(
        tester,
        find.byType(DropdownButtonFormField<String>).at(1),
      );
      await tester.tap(find.text('Ravi Kumar').last);
      await tester.pumpAndSettle();
      final SplitwiseUpdateInput sent =
          verify(() => api.update(gid, kBatch, captureAny())).captured.single
              as SplitwiseUpdateInput;
      expect(sent.members, <String, String>{'Ravi K': ravi});
      expect(sent.version, 3);
      expect(find.text('Invite these people first'), findsNothing);
      expect(submit(tester, 'Next').onPressed, isNotNull);
    });

    testWidgets('a refused match names the member it is about', (
      WidgetTester tester,
    ) async {
      when(() => api.update(any(), any(), any())).thenThrow(
        splitwiseError(
          ErrorObjectCode.validationError,
          detail: 'splitwise_member_not_active',
          params: <String, String>{'name': 'Asha'},
        ),
      );
      await pump(tester, draft);
      await tapVisible(
        tester,
        find.byType(DropdownButtonFormField<String>).at(0),
      );
      await tester.tap(find.text('Not matched').last);
      await tester.pumpAndSettle();
      expect(
        find.text(
          "Match “Asha” to a current member of the group. Invite them first if they aren't in it.",
        ),
        findsOneWidget,
      );
    });

    testWidgets('a change made elsewhere reloads the import', (
      WidgetTester tester,
    ) async {
      when(
        () => api.update(any(), any(), any()),
      ).thenThrow(splitwiseError(ErrorObjectCode.versionConflict, status: 409));
      await pump(tester, draft);
      await tapVisible(
        tester,
        find.byType(DropdownButtonFormField<String>).at(2),
      );
      await tester.tap(find.text('Not matched').last);
      await tester.pumpAndSettle();
      expect(find.textContaining('changed somewhere else'), findsOneWidget);
      verify(() => api.get(gid, kBatch)).called(2);
    });

    testWidgets('a balance that differs from the file blocks confirm', (
      WidgetTester tester,
    ) async {
      when(() => api.get(any(), any())).thenAnswer(
        (_) async => batch(
          balanced: false,
          blockers: <String>['totals_mismatch'],
          checkMembers: <Map<String, Object?>>[
            memberCheckJson(
              'Asha',
              userId: me,
              imported: '1500.00',
              total: '1400.00',
            ),
            memberCheckJson(
              'Ravi K',
              userId: ravi,
              imported: '-1500.00',
              total: '-1400.00',
            ),
          ],
          skipped: <Map<String, Object?>>[
            <String, Object?>{
              'line': 9,
              'description': 'Snacks',
              'reason': 'zero_row',
            },
          ],
          skippedCount: 1,
        ),
      );
      await pump(tester, draft);
      await tapVisible(tester, find.text('Next'));
      expect(find.text('Step 2 of 2: Preview'), findsOneWidget);
      expect(find.text('Before you can confirm'), findsOneWidget);
      expect(
        find.textContaining(
          "The balances don't match the file's Total balance row.",
        ),
        findsOneWidget,
      );
      expect(find.text('Differs'), findsNWidgets(2));
      // Screen readers hear each member's comparison as one sentence, the
      // result in words (not only the label's color).
      final SemanticsHandle semantics = tester.ensureSemantics();
      expect(
        find.bySemanticsLabel(
          RegExp(r'^.+: imported .+, file total .+, difference .+, Differs$'),
        ),
        findsNWidgets(2),
      );
      semantics.dispose();
      expect(find.text('Group currency'), findsOneWidget);
      expect(find.text('Line 9: Snacks'), findsOneWidget);
      expect(find.text('Nothing owed in this row'), findsOneWidget);
      expect(submit(tester, 'Confirm import').onPressed, isNull);
      verifyNever(
        () => api.step(any(), any(), any(), version: any(named: 'version')),
      );
    });

    testWidgets('confirming imports everything and shows the result', (
      WidgetTester tester,
    ) async {
      when(() => api.step(any(), any(), any(), version: any(named: 'version')))
          .thenAnswer(
            (_) async =>
                batch(status: 'imported', importedCount: 15, canUndo: true),
          );
      await pump(tester, draft);
      await tapVisible(tester, find.text('Next'));
      expect(find.text('Equal'), findsNWidgets(3));
      expect(find.textContaining('Will be owed'), findsOneWidget);
      expect(find.textContaining('Will owe'), findsOneWidget);
      await tapVisible(
        tester,
        find.widgetWithText(SubmitButton, 'Confirm import'),
      );
      expect(find.text('Import into this group?'), findsOneWidget);
      await tester.tap(inDialog('Confirm import'));
      await tester.pumpAndSettle();
      verify(
        () => api.step(gid, kBatch, SplitwiseImportStep.confirm, version: 3),
      ).called(1);
      expect(find.text('Imported from Splitwise'), findsOneWidget);
      expect(
        find.textContaining('15 records were added to the group.'),
        findsOneWidget,
      );
      expect(find.widgetWithText(SubmitButton, 'Undo import'), findsOneWidget);
    });

    testWidgets('rates are entered once per other currency', (
      WidgetTester tester,
    ) async {
      when(() => api.get(any(), any())).thenAnswer(
        (_) async => batch(
          rates: <Map<String, Object?>>[
            <String, Object?>{'currency': 'USD'},
          ],
          blockers: <String>['rate_required'],
        ),
      );
      when(() => api.update(any(), any(), any())).thenAnswer(
        (_) async => batch(
          rates: <Map<String, Object?>>[
            <String, Object?>{'currency': 'USD', 'rate': '83.5'},
          ],
          version: 4,
        ),
      );
      await pump(tester, draft);
      await tapVisible(tester, find.text('Next'));
      expect(find.text('Step 2 of 3: Rates'), findsOneWidget);
      expect(find.text('1 USD in INR'), findsOneWidget);
      await tapVisible(tester, find.widgetWithText(SubmitButton, 'Next'));
      expect(find.text('Enter a rate.'), findsOneWidget);
      verifyNever(() => api.update(any(), any(), any()));

      await tester.enterText(find.byType(TextField), '83.5');
      await tapVisible(tester, find.widgetWithText(SubmitButton, 'Next'));
      final SplitwiseUpdateInput sent =
          verify(() => api.update(gid, kBatch, captureAny())).captured.single
              as SplitwiseUpdateInput;
      expect(sent.rates, <String, String>{'USD': '83.5'});
      expect(sent.members, isNull);
      expect(find.text('Step 3 of 3: Preview'), findsOneWidget);
    });

    testWidgets('discarding a draft asks first', (WidgetTester tester) async {
      when(() => api.step(any(), any(), any(), version: any(named: 'version')))
          .thenAnswer((_) async => batch(status: 'discarded'));
      await pump(tester, draft);
      await tapVisible(tester, button<TextButton>('Discard draft'));
      expect(find.text('Discard this draft?'), findsOneWidget);
      await tester.tap(inDialog('Discard draft'));
      await tester.pumpAndSettle();
      verify(
        () => api.step(gid, kBatch, SplitwiseImportStep.discard, version: 3),
      ).called(1);
    });

    testWidgets('a member sees a draft read-only', (WidgetTester tester) async {
      when(() => people.group(any()))
          .thenAnswer((_) async => goaGroup(myRole: 'member'));
      when(() => api.get(any(), any()))
          .thenAnswer((_) async => batch(blockers: <String>['not_admin']));
      await pump(tester, draft);
      expect(find.textContaining('still a draft'), findsOneWidget);
      expect(find.text('Confirm import'), findsNothing);
      expect(find.text('Discard draft'), findsNothing);
    });

    testWidgets('the preview stays readable at 200% text', (
      WidgetTester tester,
    ) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      when(
        () => api.get(any(), any()),
      ).thenAnswer((_) async => batch(status: 'imported', importedCount: 15));
      await pump(tester, draft);
      expect(tester.takeException(), isNull);
      expect(find.text('Imported from Splitwise'), findsOneWidget);
    });
  });

  testWidgets('imported records carry their labels', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(
      testApp(
        const Scaffold(
          body: ImportedRecordLabels(
            mark: ImportMark(
              batchId: kBatch,
              net: true,
              source: ImportMarkSource.splitwise,
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Imported from Splitwise'), findsOneWidget);
    expect(find.text('Imported (net)'), findsOneWidget);
  });
}
