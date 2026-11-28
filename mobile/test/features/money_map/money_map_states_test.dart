import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/routes/money_map_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/connectivity.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/core/storage/secure_store.dart';
import 'package:montra_mobile/features/money_map/data/money_map_api.dart';

import '../../helpers/fakes.dart';
import '../../helpers/files_fakes.dart' show FakeFileExporter;
import '../../helpers/finance_fakes.dart' show serverError, signedInOverrides;
import '../../helpers/money_map_fakes.dart';

/// Money Map screen states beyond the happy path: a 404 shows "not found /
/// you don't have access" (never an error to retry), `money_map_not_started`
/// on owner screens shows the start explainer, the contact side's waiting,
/// blocked and invited states, the request dialog's refusals, the PDF
/// download, re-authentication on every sensitive action, stale edits on
/// the home, the entry form's hints and checks, and 200 % text.
void main() {
  late MockMoneyMapApi api;
  late FakeFileExporter exporter;

  setUpAll(registerMoneyMapFallbacks);

  setUp(() {
    api = MockMoneyMapApi();
    exporter = FakeFileExporter();
  });

  const String disclaimer =
      'This is not a will or a legal nomination. Update nominations with '
      'your bank and insurer too.';
  const String secretHint = 'Never enter passwords or full numbers.';

  final ApiException notFound = serverError(
    ErrorObjectCode.notFound,
    status: 404,
  );
  final ApiException notStarted = serverError(
    ErrorObjectCode.domainRuleViolation,
    details: const <Detail>[
      Detail(code: 'money_map_not_started', message: 'Start first.'),
    ],
  );
  final ApiException reauth = serverError(
    ErrorObjectCode.reauthRequired,
    status: 401,
  );
  final ApiException stale = serverError(
    ErrorObjectCode.versionConflict,
    status: 409,
  );

  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
    double textScale = 1,
    Size size = const Size(1200, 6000),
  }) async {
    tester.view.physicalSize = size;
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    final GoRouter router = GoRouter(
      initialLocation: location,
      routes: <RouteBase>[
        GoRoute(path: '/', builder: (_, _) => const SizedBox()),
        ...moneyMapRoutes(),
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
          moneyMapApiProvider.overrideWithValue(api),
          fileExporterProvider.overrideWithValue(exporter),
        ],
        child: MaterialApp.router(
          theme: AppTheme.light(),
          locale: locale,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          routerConfig: router,
          builder: (BuildContext context, Widget? child) => MediaQuery(
            data: MediaQuery.of(context)
                .copyWith(textScaler: TextScaler.linear(textScale)),
            child: child!,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    return router;
  }

  group('not found and not started', () {
    testWidgets('a section that is not found offers the way back', (
      WidgetTester tester,
    ) async {
      when(() => api.section('accounts')).thenThrow(notFound);
      when(() => api.home()).thenAnswer((_) async => moneyMapHome());
      final GoRouter router = await pump(
        tester,
        '/money-map/sections/accounts',
      );
      expect(find.text('Not found'), findsOneWidget);
      expect(
        find.text("It may have been removed, or you don't have access to it."),
        findsOneWidget,
      );
      expect(find.text('Try again'), findsNothing);
      expect(find.byKey(const Key('moneyMap.entry.add')), findsNothing);
      expect(find.text(disclaimer), findsOneWidget);
      await tester.tap(find.byKey(const Key('moneyMap.notFound.back')));
      await tester.pumpAndSettle();
      expect(router.state.uri.path, '/money-map');
    });

    testWidgets('a mistyped section link is not found, without a request', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/money-map/sections/passwords');
      expect(find.byKey(const Key('moneyMap.notFound')), findsOneWidget);
      verifyNever(() => api.section(any()));
    });

    testWidgets('a section before Start shows the explainer; Start reloads', (
      WidgetTester tester,
    ) async {
      bool started = false;
      when(() => api.section('accounts')).thenAnswer((_) async {
        if (!started) {
          throw notStarted;
        }
        return moneyMapSection();
      });
      when(() => api.home())
          .thenAnswer((_) async => moneyMapHome(started: started));
      when(() => api.start()).thenAnswer((_) async {
        started = true;
        return moneyMapHome();
      });
      await pump(tester, '/money-map/sections/accounts');
      expect(find.text('If something happens to you'), findsOneWidget);
      expect(find.text(disclaimer), findsOneWidget);
      await tester.tap(find.byKey(const Key('moneyMap.start')));
      await tester.pumpAndSettle();
      verify(() => api.start()).called(1);
      expect(find.text('HDFC'), findsOneWidget);
      expect(find.byKey(const Key('moneyMap.entry.add')), findsOneWidget);
    });

    testWidgets('the access log and the letter before Start: the explainer', (
      WidgetTester tester,
    ) async {
      when(() => api.accessLog()).thenThrow(notStarted);
      when(() => api.letter()).thenThrow(notStarted);
      when(() => api.home())
          .thenAnswer((_) async => moneyMapHome(started: false));
      await pump(tester, '/money-map/access-log');
      expect(find.byKey(const Key('moneyMap.start')), findsOneWidget);
      await pump(tester, '/money-map/letter');
      expect(find.byKey(const Key('moneyMap.start')), findsOneWidget);
      await pump(tester, '/money-map/release-settings');
      expect(find.byKey(const Key('moneyMap.start')), findsOneWidget);
    });

    testWidgets('a preview of someone no longer a contact is not found', (
      WidgetTester tester,
    ) async {
      when(() => api.preview('mc-9')).thenThrow(notFound);
      when(() => api.preview('mc-1'))
          .thenAnswer((_) async => moneyMapDocument(kind: 'preview'));
      when(() => api.home()).thenAnswer(
        (_) async => moneyMapHome(
          contacts: <Map<String, Object?>>[moneyMapContactJson()],
        ),
      );
      await pump(tester, '/money-map/contacts/mc-9/preview');
      expect(find.text('Not found'), findsOneWidget);
      await pump(tester, '/money-map/contacts/mc-1/preview');
      expect(find.text('Preview as Asha'), findsOneWidget);
      expect(find.text(disclaimer), findsOneWidget);
    });

    testWidgets('not found in Hindi', (WidgetTester tester) async {
      when(() => api.snapshot('gone')).thenThrow(notFound);
      final GoRouter router = await pump(
        tester,
        '/money-map/snapshots/gone',
        locale: const Locale('hi'),
      );
      expect(find.text('यह कॉपी उपलब्ध नहीं है'), findsOneWidget);
      when(() => api.trusted())
          .thenAnswer((_) async => <MoneyMapTrustedPerson>[]);
      await tester.tap(find.byKey(const Key('moneyMap.notFound.back')));
      await tester.pumpAndSettle();
      expect(router.state.uri.path, '/money-map/trusted');
    });
  });

  group('contact side', () {
    testWidgets('invited explains; waiting says who asked; blocked says when', (
      WidgetTester tester,
    ) async {
      when(() => api.trusted()).thenAnswer(
        (_) async => <MoneyMapTrustedPerson>[
          trustedPerson(contactId: 'mc-1', status: 'invited', owner: 'Ravi'),
          trustedPerson(contactId: 'mc-2', state: 'waiting', owner: 'Meera'),
          trustedPerson(
            contactId: 'mc-3',
            state: 'waiting',
            requested: false,
            owner: 'Kiran',
          ),
          trustedPerson(
            contactId: 'mc-4',
            owner: 'Dev',
            blockedUntil: '2026-12-18T10:00:00Z',
          ),
          trustedPerson(
            contactId: 'mc-5',
            state: 'released',
            snapshotId: 'snap-1',
            owner: 'Lata',
          ),
        ],
      );
      final SemanticsHandle semantics = tester.ensureSemantics();
      await pump(tester, '/money-map/trusted');
      expect(
        find.text(
          'If you accept, you see nothing now. If they stop answering '
          'check-ins, you can ask for their Money Map, and they can deny it.',
        ),
        findsOneWidget,
      );
      expect(
        find.text("You asked. Waiting for Meera's waiting period to end."),
        findsOneWidget,
      );
      expect(
        find.text(
          'Access was requested. They can deny it during the waiting period.',
        ),
        findsOneWidget,
      );
      expect(
        find.textContaining('Your request was denied. You can ask again'),
        findsOneWidget,
      );
      expect(find.bySemanticsLabel("Open Lata's Money Map"), findsOneWidget);
      await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
      semantics.dispose();
    });

    testWidgets('a secret in the note shows under the note', (
      WidgetTester tester,
    ) async {
      when(() => api.trusted()).thenAnswer(
        (_) async => <MoneyMapTrustedPerson>[
          trustedPerson(state: 'can_request', canRequest: true),
        ],
      );
      when(
        () => api.request(
          any(),
          note: any(named: 'note'),
          key: any(named: 'key'),
        ),
      ).thenThrow(
        serverError(
          ErrorObjectCode.validationError,
          details: const <Detail>[
            Detail(
              field: 'body.note',
              code: 'contains_secret',
              message: 'Server text',
            ),
          ],
        ),
      );
      await pump(tester, '/money-map/trusted', locale: const Locale('hi'));
      await tester.tap(find.byKey(const Key('moneyMap.trusted.request.mc-1')));
      await tester.pumpAndSettle();
      expect(find.text('पासवर्ड या पूरे नंबर कभी न लिखें।'), findsOneWidget);
      await tester.enterText(
        find.byKey(const Key('moneyMap.request.note')),
        'PIN 4321',
      );
      await tester.tap(find.byKey(const Key('moneyMap.request.send')));
      await tester.pumpAndSettle();
      // Still open, with the reason under the note in Hindi.
      final TextField note = tester.widget(
        find.byKey(const Key('moneyMap.request.note')),
      );
      expect(note.decoration!.errorText, contains('कभी न लिखें'));
      expect(find.text('Server text'), findsNothing);
    });

    testWidgets('already asked: said in the dialog, and the list reloads', (
      WidgetTester tester,
    ) async {
      int reads = 0;
      when(() => api.trusted()).thenAnswer((_) async {
        reads++;
        return <MoneyMapTrustedPerson>[
          trustedPerson(state: 'can_request', canRequest: true),
        ];
      });
      when(
        () => api.request(
          any(),
          note: any(named: 'note'),
          key: any(named: 'key'),
        ),
      ).thenThrow(
        serverError(
          ErrorObjectCode.conflict,
          status: 409,
          details: const <Detail>[
            Detail(code: 'already_requested', message: 'Server text'),
          ],
        ),
      );
      await pump(tester, '/money-map/trusted');
      expect(reads, 1);
      await tester.tap(find.byKey(const Key('moneyMap.trusted.request.mc-1')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('moneyMap.request.send')));
      await tester.pumpAndSettle();
      expect(
        find.text('You already asked. Each contact can ask once.'),
        findsOneWidget,
      );
      expect(reads, 2);
    });

    testWidgets('the copy says views are logged; the PDF goes to the share '
        'sheet with progress', (WidgetTester tester) async {
      final Completer<DownloadedFile> pdf = Completer<DownloadedFile>();
      when(() => api.snapshot('snap-1'))
          .thenAnswer((_) async => moneyMapDocument());
      when(() => api.snapshotPdf('snap-1')).thenAnswer((_) => pdf.future);
      await pump(tester, '/money-map/snapshots/snap-1');
      expect(
        find.text(
          'The person can see when you open or download this copy. The PDF '
          'carries your name and the date.',
        ),
        findsOneWidget,
      );
      expect(find.textContaining('Snapshot as of'), findsOneWidget);
      expect(find.text(disclaimer), findsOneWidget);
      await tester.tap(find.byKey(const Key('moneyMap.snapshot.pdf')));
      await tester.pump();
      // Preparing: a progress indicator in place of the button.
      expect(find.byKey(const Key('moneyMap.snapshot.pdf')), findsNothing);
      expect(find.byType(CircularProgressIndicator), findsOneWidget);
      pdf.complete(
        DownloadedFile(
          name: 'money-map.pdf',
          bytes: Uint8List.fromList(<int>[37, 80, 68, 70]),
          mimeType: 'application/pdf',
        ),
      );
      await tester.pumpAndSettle();
      expect(exporter.shared.single.name, 'money-map.pdf');
      expect(find.byKey(const Key('moneyMap.snapshot.pdf')), findsOneWidget);
    });

    testWidgets('a PDF of a withdrawn copy says it is not available', (
      WidgetTester tester,
    ) async {
      int reads = 0;
      when(() => api.snapshot('snap-1')).thenAnswer((_) async {
        reads++;
        if (reads > 1) {
          throw notFound;
        }
        return moneyMapDocument();
      });
      when(() => api.snapshotPdf('snap-1')).thenThrow(notFound);
      await pump(tester, '/money-map/snapshots/snap-1');
      await tester.tap(find.byKey(const Key('moneyMap.snapshot.pdf')));
      await tester.pumpAndSettle();
      expect(exporter.shared, isEmpty);
      expect(find.text('This copy is not available'), findsOneWidget);
    });
  });

  group('owner side', () {
    Future<void> chooseAction(
      WidgetTester tester,
      String label, {
      String id = 'mc-1',
    }) async {
      await tester.tap(find.byKey(Key('moneyMap.contact.$id')));
      await tester.pumpAndSettle();
      await tester.tap(find.text(label));
      await tester.pumpAndSettle();
    }

    testWidgets('contacts show when they were named or accepted', (
      WidgetTester tester,
    ) async {
      when(() => api.home()).thenAnswer(
        (_) async => moneyMapHome(
          contacts: <Map<String, Object?>>[
            moneyMapContactJson(respondedAt: '2026-11-19T10:00:00Z'),
            moneyMapContactJson(id: 'mc-2', status: 'invited', name: 'Kiran'),
          ],
        ),
      );
      await pump(tester, '/money-map');
      expect(find.textContaining('Accepted on'), findsOneWidget);
      expect(find.textContaining('Named on'), findsOneWidget);
    });

    testWidgets('deny, share now, change and remove ask to confirm it is you', (
      WidgetTester tester,
    ) async {
      when(() => api.home()).thenAnswer(
        (_) async => moneyMapHome(
          state: 'waiting_period',
          waitingEndsAt: '2026-11-25T10:00:00Z',
          contacts: <Map<String, Object?>>[moneyMapContactJson()],
          requests: <Map<String, Object?>>[moneyMapRequestJson()],
        ),
      );
      when(() => api.deny(any())).thenThrow(reauth);
      when(() => api.share(any())).thenThrow(reauth);
      when(() => api.updateContact(any(), any())).thenThrow(reauth);
      when(() => api.removeContact(any(), version: any(named: 'version')))
          .thenThrow(reauth);

      Future<void> expectReauth() async {
        await tester.pump();
        await tester.pump(const Duration(seconds: 1));
        expect(find.byKey(const Key('reauth.password')), findsOneWidget);
        // Dismissing the prompt cancels the action.
        await tester.tapAt(const Offset(10, 10));
        await tester.pumpAndSettle();
      }

      await pump(tester, '/money-map');
      await tester.tap(find.byKey(const Key('moneyMap.deny.rq-1')));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Deny'));
      await expectReauth();
      verify(() => api.deny('rq-1')).called(1);

      await chooseAction(tester, 'Share now');
      await tester.tap(find.widgetWithText(FilledButton, 'Share now'));
      await expectReauth();
      verify(() => api.share('mc-1')).called(1);

      await chooseAction(tester, 'Change what they see');
      await tester.tap(find.byKey(const Key('moneyMap.sections.save')));
      await expectReauth();
      verify(() => api.updateContact('mc-1', any())).called(1);

      await chooseAction(tester, 'Remove contact');
      await tester.tap(find.widgetWithText(FilledButton, 'Remove contact'));
      await expectReauth();
      verify(() => api.removeContact('mc-1', version: 2)).called(1);
    });

    testWidgets('a stale deny reloads the map and says so', (
      WidgetTester tester,
    ) async {
      int reads = 0;
      when(() => api.home()).thenAnswer((_) async {
        reads++;
        return moneyMapHome(
          state: 'waiting_period',
          waitingEndsAt: '2026-11-25T10:00:00Z',
          requests: <Map<String, Object?>>[moneyMapRequestJson()],
        );
      });
      when(() => api.deny(any())).thenThrow(stale);
      final SemanticsHandle semantics = tester.ensureSemantics();
      await pump(tester, '/money-map');
      expect(reads, 1);
      expect(find.bySemanticsLabel("Deny Asha's request"), findsOneWidget);
      semantics.dispose();
      await tester.tap(find.byKey(const Key('moneyMap.deny.rq-1')));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Deny'));
      await tester.pumpAndSettle();
      expect(
        find.text('This changed somewhere else. We’ve reloaded it: try again.'),
        findsOneWidget,
      );
      expect(reads, 2);
    });

    testWidgets('contacts are told downloads cannot be recalled before '
        'release', (WidgetTester tester) async {
      when(() => api.home()).thenAnswer(
        (_) async => moneyMapHome(
          contacts: <Map<String, Object?>>[moneyMapContactJson()],
        ),
      );
      await pump(tester, '/money-map');
      expect(
        find.byKey(const Key('moneyMap.downloadsWarning')),
        findsOneWidget,
      );
      expect(
        find.text(
          "After release, copies your contacts download can't be recalled, "
          'even if you revoke access.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('"two must ask" with one contact says two are needed', (
      WidgetTester tester,
    ) async {
      when(() => api.home())
          .thenAnswer((_) async => moneyMapHome(consentRecorded: true));
      when(() => api.saveRules(any())).thenThrow(
        serverError(
          ErrorObjectCode.domainRuleViolation,
          details: const <Detail>[
            Detail(code: 'two_contacts_needed', message: 'Server text'),
          ],
        ),
      );
      await pump(tester, '/money-map/release-settings');
      await tester.tap(find.byKey(const Key('moneyMap.rules.two')));
      await tester.ensureVisible(find.byKey(const Key('moneyMap.rules.save')));
      await tester.tap(find.byKey(const Key('moneyMap.rules.save')));
      await tester.pumpAndSettle();
      expect(find.text('Server text'), findsNothing);
      expect(
        find.text(
          'Name at least two trusted contacts before requiring two of them '
          'to ask.',
        ),
        findsOneWidget,
      );
      final MoneyMapRulesInput sent =
          verify(() => api.saveRules(captureAny())).captured.single
              as MoneyMapRulesInput;
      expect(sent.requestMode, MoneyMapRulesInputRequestMode.twoRequired);
    });

    testWidgets('a record that cannot be included says so in the sheet', (
      WidgetTester tester,
    ) async {
      when(() => api.section('accounts'))
          .thenAnswer((_) async => moneyMapSection());
      when(() => api.sources('accounts')).thenAnswer(
        (_) async => <MoneyMapSourceOption>[
          MoneyMapSourceOption.fromJson(<String, Object?>{
            'record': <String, Object?>{
              'id': 'acc-1',
              'kind': 'account',
              'name': 'SBI savings',
              'available': true,
            },
          }),
        ],
      );
      when(() => api.createEntry(any(), key: any(named: 'key'))).thenThrow(
        serverError(
          ErrorObjectCode.domainRuleViolation,
          details: const <Detail>[
            Detail(code: 'source_not_available', message: 'Server text'),
          ],
        ),
      );
      await pump(tester, '/money-map/sections/accounts');
      await tester.tap(find.byKey(const Key('moneyMap.pull')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('moneyMap.source.acc-1')));
      await tester.pump();
      await tester.tap(find.byKey(const Key('moneyMap.source.include')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('moneyMap.source.error')), findsOneWidget);
      expect(
        find.text(
          "This record is archived, closed, cancelled or ended, so it can't "
          'be added.',
        ),
        findsOneWidget,
      );
    });
  });

  group('entry form', () {
    testWidgets('every free-text field says never to enter passwords', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/money-map/sections/accounts/entries/new');
      for (final String name in <String>[
        'label',
        'institution',
        'branch',
        'nominee',
        'note',
      ]) {
        final TextField field = tester.widget(
          find.descendant(
            of: find.byKey(Key('moneyMap.field.$name')),
            matching: find.byType(TextField),
          ),
        );
        expect(field.decoration!.helperText, secretHint, reason: name);
      }
    });

    testWidgets('a person to contact needs a phone or an email', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/money-map/sections/people/entries/new');
      await tester.enterText(
        find.byKey(const Key('moneyMap.field.label')),
        'Mr Shah',
      );
      await tester.ensureVisible(find.byKey(const Key('moneyMap.entry.save')));
      await tester.tap(find.byKey(const Key('moneyMap.entry.save')));
      await tester.pumpAndSettle();
      final TextField phone = tester.widget(
        find.descendant(
          of: find.byKey(const Key('moneyMap.field.phone')),
          matching: find.byType(TextField),
        ),
      );
      expect(
        phone.decoration!.errorText,
        'Enter a phone number or an email address.',
      );
      verifyNever(() => api.createEntry(any(), key: any(named: 'key')));
    });

    testWidgets('last 4: other characters are refused; a paste is cut and '
        'said', (WidgetTester tester) async {
      await pump(tester, '/money-map/sections/accounts/entries/new');
      final Finder last4 = find.byKey(const Key('moneyMap.field.last4'));
      await tester.enterText(last4, '4111 1111 1111 1234');
      await tester.pump();
      expect(
        find.text('Only the last 4 characters were kept.'),
        findsOneWidget,
      );
      final TextField field = tester.widget(
        find.descendant(of: last4, matching: find.byType(TextField)),
      );
      expect(field.controller!.text, '1234');

      await tester.enterText(last4, '12-3');
      await tester.ensureVisible(find.byKey(const Key('moneyMap.entry.save')));
      await tester.tap(find.byKey(const Key('moneyMap.entry.save')));
      await tester.pumpAndSettle();
      expect(
        find.text('Keep only the last 4 letters or digits.'),
        findsOneWidget,
      );
      verifyNever(() => api.createEntry(any(), key: any(named: 'key')));
    });
  });

  testWidgets('new states fit at 200 % text size', (WidgetTester tester) async {
    const Size phone = Size(360 * 1.5, 740 * 1.5);
    when(() => api.snapshot('gone')).thenThrow(notFound);
    await pump(tester, '/money-map/snapshots/gone', textScale: 2, size: phone);
    expect(tester.takeException(), isNull);

    when(() => api.trusted()).thenAnswer(
      (_) async => <MoneyMapTrustedPerson>[
        trustedPerson(contactId: 'mc-1', status: 'invited', owner: 'Ravi'),
        trustedPerson(
          contactId: 'mc-2',
          state: 'can_request',
          canRequest: true,
          owner: 'Meera Krishnamurthy',
        ),
      ],
    );
    await pump(
      tester,
      '/money-map/trusted',
      textScale: 2,
      size: phone,
      locale: const Locale('hi'),
    );
    expect(tester.takeException(), isNull);
    await tester.scrollUntilVisible(
      find.byKey(const Key('moneyMap.trusted.request.mc-2')),
      200,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.tap(find.byKey(const Key('moneyMap.trusted.request.mc-2')));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);

    when(() => api.section('accounts')).thenThrow(notStarted);
    when(() => api.home())
        .thenAnswer((_) async => moneyMapHome(started: false));
    await pump(
      tester,
      '/money-map/sections/accounts',
      textScale: 2,
      size: phone,
    );
    expect(tester.takeException(), isNull);
    expect(find.byKey(const Key('moneyMap.start')), findsOneWidget);
  });
}
