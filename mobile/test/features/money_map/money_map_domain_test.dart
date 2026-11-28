import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations_en.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations_hi.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/money_map/application/money_map_providers.dart';
import 'package:montra_mobile/features/money_map/data/money_map_api.dart';
import 'package:montra_mobile/features/money_map/domain/money_map_display.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_widgets.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';
import 'package:montra_mobile/features/notifications/domain/notification_display.dart';

import '../../helpers/fakes.dart';
import '../../helpers/finance_fakes.dart' show serverError;
import '../../helpers/money_map_fakes.dart';
import '../../helpers/notifications_fakes.dart' show notificationJson;

/// Money Map domain rules on the client (secret error mapping, stale
/// edits, the last-4 field, removing a contact under "two must ask",
/// display tables, deep links), the requests the API sends, and the
/// providers with a fake API.
void main() {
  final AppLocalizations l10n = AppLocalizationsEn();
  final AppLocalizations hi = AppLocalizationsHi();

  setUpAll(registerMoneyMapFallbacks);

  group('secret error mapping', () {
    test('contains_secret and masked_only land under their field', () {
      final (Map<String, String> fields, String? general) = moneyMapFormErrors(
        l10n,
        serverError(
          ErrorObjectCode.validationError,
          details: const <Detail>[
            Detail(
              field: 'body.fields.note',
              code: 'contains_secret',
              message: 'x',
            ),
            Detail(
              field: 'body.fields.last4',
              code: 'masked_only',
              message: 'x',
            ),
          ],
        ),
      );
      expect(fields['note'], l10n.mmErrContainsSecret);
      expect(fields['last4'], l10n.mmErrMaskedOnly);
      expect(general, isNull);
    });

    test('the letter and request note map too; coded rules are localized', () {
      final (Map<String, String> fields, _) = moneyMapFormErrors(
        l10n,
        serverError(
          ErrorObjectCode.validationError,
          details: const <Detail>[
            Detail(field: 'body.letter', code: 'contains_secret', message: 'x'),
          ],
        ),
      );
      expect(fields['letter'], l10n.mmErrContainsSecret);
      expect(
        describeError(
          l10n,
          serverError(
            ErrorObjectCode.domainRuleViolation,
            details: const <Detail>[
              Detail(code: 'contact_limit_reached', message: 'x'),
            ],
          ),
        ),
        l10n.mmErrContactLimit,
      );
      expect(
        describeError(
          hi,
          serverError(
            ErrorObjectCode.conflict,
            status: 409,
            details: const <Detail>[
              Detail(code: 'already_requested', message: 'x'),
            ],
          ),
        ),
        hi.mmErrAlreadyRequested,
      );
    });
  });

  group('stale edits', () {
    test('VERSION_CONFLICT says it was reloaded; other errors as usual', () {
      final ApiException stale = serverError(
        ErrorObjectCode.versionConflict,
        status: 409,
      );
      expect(isMoneyMapVersionConflict(stale), isTrue);
      expect(
        isMoneyMapVersionConflict(
          serverError(ErrorObjectCode.conflict, status: 409),
        ),
        isFalse,
      );
      expect(isMoneyMapVersionConflict(StateError('x')), isFalse);
      expect(
        moneyMapErrorText(l10n, stale),
        'This changed somewhere else. We’ve reloaded it: try again.',
      );
      expect(moneyMapErrorText(hi, stale), hi.mmVersionConflict);
      expect(hi.mmVersionConflict, isNot(l10n.mmVersionConflict));
      expect(
        moneyMapErrorText(
          l10n,
          serverError(ErrorObjectCode.notFound, status: 404),
        ),
        l10n.errorNotFound,
      );
      final (Map<String, String> fields, String? general) = moneyMapFormErrors(
        l10n,
        stale,
      );
      expect(fields, isEmpty);
      expect(general, l10n.mmVersionConflict);
    });
  });

  group('last 4', () {
    test('a longer value keeps its last 4 letters or digits', () {
      expect(moneyMapLast4Of('1234 5678 9012 3456'), '3456');
      expect(moneyMapLast4Of('SB-30012345678901'), '8901');
      expect(moneyMapLast4Of('XXXX-XXXX-AB12'), 'AB12');
      expect(moneyMapLast4Of('1234 '), '1234');
      expect(moneyMapLast4Of('1234'), '1234');
      expect(moneyMapLast4Of('12'), '12');
      expect(moneyMapLast4Of(''), '');
    });

    test('the formatter replaces a pasted number with its last 4', () {
      const MoneyMapLast4Formatter f = MoneyMapLast4Formatter();
      final TextEditingValue pasted = f.formatEditUpdate(
        const TextEditingValue(
          text: '12',
          selection: TextSelection.collapsed(offset: 2),
        ),
        const TextEditingValue(
          text: '124111 1111 1111 1234',
          selection: TextSelection.collapsed(offset: 21),
        ),
      );
      expect(pasted.text, '1234');
      expect(pasted.selection, const TextSelection.collapsed(offset: 4));
      const TextEditingValue typed = TextEditingValue(
        text: '123',
        selection: TextSelection.collapsed(offset: 3),
      );
      expect(f.formatEditUpdate(TextEditingValue.empty, typed), same(typed));
    });
  });

  group('removing a contact', () {
    MoneyMapHome home(String mode, List<String> statuses) => moneyMapHome(
      requestMode: mode,
      contacts: <Map<String, Object?>>[
        for (int i = 0; i < statuses.length; i++)
          moneyMapContactJson(id: 'mc-$i', status: statuses[i]),
      ],
    );

    test('"two must ask" switches when fewer than two who can ask remain', () {
      final MoneyMapHome two = home('two_required', <String>[
        'accepted',
        'invited',
      ]);
      expect(moneyMapRemoveSwitchesMode(two, two.contacts.first), isTrue);
      final MoneyMapHome three = home('two_required', <String>[
        'accepted',
        'accepted',
        'invited',
      ]);
      expect(moneyMapRemoveSwitchesMode(three, three.contacts.first), isFalse);
      // A contact who declined can't ask: removing them changes nothing,
      // removing one of the other two does.
      final MoneyMapHome declined = home('two_required', <String>[
        'accepted',
        'declined',
        'accepted',
      ]);
      expect(
        moneyMapRemoveSwitchesMode(declined, declined.contacts[1]),
        isFalse,
      );
      expect(
        moneyMapRemoveSwitchesMode(declined, declined.contacts[0]),
        isTrue,
      );
      final MoneyMapHome anyOne = home('any_one', <String>[
        'accepted',
        'accepted',
      ]);
      expect(
        moneyMapRemoveSwitchesMode(anyOne, anyOne.contacts.first),
        isFalse,
      );
      expect(hi.mmRemoveSwitchesMode, isNot(l10n.mmRemoveSwitchesMode));
    });
  });

  group('display', () {
    test('every section and kind has words in both languages', () {
      for (final AppLocalizations l in <AppLocalizations>[l10n, hi]) {
        for (final String s in moneyMapSections) {
          expect(moneyMapSectionTitle(l, s), isNot(contains('_')));
          expect(moneyMapSectionHint(l, s), isNotEmpty);
        }
        for (final List<String> types in moneyMapSectionTypes.values) {
          for (final String t in types) {
            expect(moneyMapTypeLabel(l, t), isNot(contains('_')));
          }
        }
        for (final String r in moneyMapRoles) {
          expect(moneyMapTypeLabel(l, r), isNot(contains('_')));
        }
      }
    });

    test('typed entry lines never show a full number, only the last 4', () {
      const MoneyMapFields f = MoneyMapFields(
        typeValue: 'savings',
        label: 'HDFC',
        last4: '1234',
        nominee: 'Asha',
      );
      expect(moneyMapEntryTitle(l10n, f), 'HDFC');
      expect(
        moneyMapFieldsLine(l10n, f),
        'Savings · ending 1234 · Nominee: Asha',
      );
      expect(
        moneyMapEntryTitle(l10n, const MoneyMapFields(typeValue: 'life')),
        'Life',
      );
    });

    test('notification deep links and the category', () {
      expect(appRouteForDeepLink('/money-map'), '/money-map');
      expect(appRouteForDeepLink('/money-map/trusted'), '/money-map/trusted');
      expect(
        appRouteForDeepLink('/money-map/snapshots/s-1'),
        '/money-map/snapshots/s-1',
      );
      expect(notificationCategories, contains('money_map'));
      expect(notificationCategoryLabel(l10n, 'money_map'), 'Money Map');
    });

    test('"who can ask changed" opens the owner\'s Money Map', () {
      final NotificationDto n = NotificationDto.fromJson(
        notificationJson(
          category: 'money_map',
          eventType: 'money_map_mode_changed',
          title: 'Who can ask for your Money Map changed.',
          body:
              'Fewer than two trusted contacts remain, so any one contact '
              'can now ask. Open Money Map in Montra to review it.',
          deepLink: '/money-map',
          entityType: null,
          entityId: null,
          priority: 'high',
        ),
      );
      expect(notificationRoute(n), '/money-map');
    });

    test('the new notes and hints have words in both languages', () {
      for (final String Function(AppLocalizations) s
          in <String Function(AppLocalizations)>[
            (AppLocalizations l) => l.mmMaskedTitle,
            (AppLocalizations l) => l.mmMaskedNotice,
            (AppLocalizations l) => l.mmSectionMasked,
            (AppLocalizations l) => l.mmPhoneHelp,
            (AppLocalizations l) => l.mmErrInvalidPhone,
            (AppLocalizations l) => l.mmSecretHint,
          ]) {
        expect(s(hi), isNotEmpty);
        expect(s(hi), isNot(s(l10n)));
      }
      expect(l10n.mmPhoneHelp, contains('+91 22 2345 6789'));
      expect(hi.mmPhoneHelp, contains('+91 22 2345 6789'));
      expect(l10n.mmErrInvalidPhone, contains('+91 22 2345 6789'));
      expect(l10n.mmSecretHint, contains('+ and the country code'));
      expect(l10n.mmMaskedNotice, contains('••••'));
      expect(hi.mmMaskedNotice, contains('••••'));
    });
  });

  group('states and errors', () {
    test('every access log action, release and contact state has words', () {
      for (final AppLocalizations l in <AppLocalizations>[l10n, hi]) {
        for (final MoneyMapAccessEntryAction a
            in MoneyMapAccessEntryAction.values) {
          if (a == MoneyMapAccessEntryAction.unrecognized) {
            continue;
          }
          final String text = moneyMapAccessText(
            l,
            MoneyMapAccessEntry.fromJson(<String, Object?>{
              'id': 'log-1',
              'action': a.json,
              'actor_is_me': false,
              'actor_name': 'Asha',
              'at': '2026-11-18T10:00:00Z',
            }),
          );
          expect(text, isNot(l.mmStateOther), reason: a.json);
          expect(text, isNot(contains('_')), reason: a.json);
        }
        for (final MoneyMapReleaseState st in MoneyMapReleaseState.values) {
          expect(moneyMapStateLabel(l, st).$1, isNotEmpty);
        }
        for (final MoneyMapTrustedPersonState st
            in MoneyMapTrustedPersonState.values) {
          expect(moneyMapTrustedStateLabel(l, st).$1, isNotEmpty);
        }
      }
    });

    test('a 404 is "not found"; money_map_not_started is told apart', () {
      expect(
        isMoneyMapNotFound(serverError(ErrorObjectCode.notFound, status: 404)),
        isTrue,
      );
      expect(isMoneyMapNotFound(StateError('x')), isFalse);
      final ApiException notStarted = serverError(
        ErrorObjectCode.domainRuleViolation,
        details: const <Detail>[
          Detail(code: 'money_map_not_started', message: 'm'),
        ],
      );
      expect(isMoneyMapNotStarted(notStarted), isTrue);
      expect(isMoneyMapNotFound(notStarted), isFalse);
      expect(moneyMapErrorText(l10n, notStarted), l10n.mmErrNotStarted);
      expect(moneyMapErrorText(hi, notStarted), hi.mmErrNotStarted);
      expect(
        moneyMapErrorText(
          l10n,
          serverError(
            ErrorObjectCode.domainRuleViolation,
            details: const <Detail>[
              Detail(code: 'two_contacts_needed', message: 'm'),
            ],
          ),
        ),
        l10n.mmErrTwoContactsNeeded,
      );
    });

    test('refused fields are said in the user language in a message', () {
      final ApiException refused = serverError(
        ErrorObjectCode.validationError,
        details: const <Detail>[
          Detail(field: 'body.note', code: 'contains_secret', message: 'm'),
          Detail(
            field: 'body.fields.phone',
            code: 'invalid_phone',
            message: 'm',
          ),
        ],
      );
      expect(
        moneyMapErrorText(l10n, refused),
        '${l10n.mmErrContainsSecret}\n${l10n.mmErrInvalidPhone}',
      );
      expect(moneyMapErrorText(hi, refused), contains(hi.mmErrContainsSecret));
    });

    test('the last-4 field takes 1 to 4 letters or digits only', () {
      expect(moneyMapLast4Valid('1234'), isTrue);
      expect(moneyMapLast4Valid('A9'), isTrue);
      expect(moneyMapLast4Valid('12-3'), isFalse);
      expect(moneyMapLast4Valid('12345'), isFalse);
      expect(moneyMapLast4Valid(''), isFalse);
    });

    test(
      'live amounts and dates follow the locale; IOUs say promised',
      () async {
        await initializeDateFormatting('en_IN');
        final MoneyMapLive iou = MoneyMapLive.fromJson(<String, Object?>{
          'id': 'iou-1',
          'kind': 'iou',
          'name': 'Asha',
          'available': true,
          'amount': <String, Object?>{
            'amount': '150000.00',
            'amount_minor': 15000000,
            'currency': 'INR',
          },
          'next_date': '2026-12-01',
          'direction': 'owed_to_me',
        });
        final String line = moneyMapLiveLine(l10n, iou, locale: 'en_IN');
        expect(line, contains('₹1,50,000.00'));
        expect(line, contains('promised by'));
        expect(line, isNot(contains('2026-12-01')));
        // Without a locale: the exact amount and the date as stored.
        expect(moneyMapLiveLine(l10n, iou), contains('150000.00 INR'));
        expect(hi.mmLivePromised('x'), isNot(l10n.mmLivePromised('x')));
      },
    );

    test('the new state and hint texts have words in both languages', () {
      for (final String Function(AppLocalizations) s
          in <String Function(AppLocalizations)>[
            (AppLocalizations l) => l.mmSecretFieldHint,
            (AppLocalizations l) => l.mmNotFoundTitle,
            (AppLocalizations l) => l.mmNotFoundBody,
            (AppLocalizations l) => l.mmBackToMap,
            (AppLocalizations l) => l.mmSnapshotNotFound,
            (AppLocalizations l) => l.mmSnapshotNotFoundBody,
            (AppLocalizations l) => l.mmSnapshotLogged,
            (AppLocalizations l) => l.mmTrustedExplainer,
            (AppLocalizations l) => l.mmTrustedWaitingMine('Ravi'),
            (AppLocalizations l) => l.mmContactInvitedOn('1 Dec'),
            (AppLocalizations l) => l.mmContactAcceptedOn('1 Dec'),
            (AppLocalizations l) => l.mmOpenCopyNamed('Ravi'),
            (AppLocalizations l) => l.mmLast4Kept,
            (AppLocalizations l) => l.mmDenyNamed('Asha'),
          ]) {
        expect(s(hi), isNotEmpty);
        expect(s(hi), isNot(s(l10n)));
      }
      expect(l10n.mmSecretFieldHint, 'Never enter passwords or full numbers.');
      expect(l10n.mmNotFoundBody, contains("don't have access"));
    });
  });

  group('api', () {
    late FakeHttpAdapter adapter;
    late MoneyMapApi api;
    Object? answer;

    setUp(() {
      answer = envelope(moneyMapHomeJson());
      adapter = FakeHttpAdapter(
        (RequestOptions o) async => jsonResponse(200, answer),
      );
      final Dio dio = createApiDio(
        testConfig,
        adapter: adapter,
        enableLogging: false,
      );
      api = MoneyMapApi(ApiClient(dio), dio);
    });

    RequestOptions sent() => adapter.requests.last;
    Map<String, Object?> body() => sent().data is String
        ? jsonDecode(sent().data as String) as Map<String, Object?>
        : sent().data as Map<String, Object?>;

    test('release rules send the version and the consent version', () async {
      await api.saveRules(
        const MoneyMapRulesInput(
          version: 3,
          enabled: true,
          inactivityDays: 60,
          waitingDays: 14,
          requestMode: MoneyMapRulesInputRequestMode.twoRequired,
          notifyContacts: false,
          consentVersion: '2026-11-18',
        ),
      );
      expect(sent().method, 'PUT');
      expect(sent().uri.path, '/api/v1/money-map/release-settings');
      expect(body(), <String, Object?>{
        'version': 3,
        'enabled': true,
        'inactivity_days': 60,
        'waiting_days': 14,
        'request_mode': 'two_required',
        'notify_contacts': false,
        'consent_version': '2026-11-18',
      });
    });

    test('creates carry an Idempotency-Key', () async {
      answer = envelope(<String, Object?>{
        'contact_id': 'mc-1',
        'owner_user_id': 'o',
        'owner_name': 'Ravi',
        'status': 'accepted',
        'state': 'waiting',
        'can_request': false,
        'requested': true,
        'invited_at': '2026-11-18T10:00:00Z',
        'version': 2,
      });
      await api.request('mc-1', note: 'in hospital', key: 'key-12345678');
      expect(sent().uri.path, '/api/v1/money-map/trusted/mc-1/request');
      expect(sent().headers['Idempotency-Key'], 'key-12345678');
      expect(body(), <String, Object?>{'note': 'in hospital'});
    });

    test('marking the letter not relevant patches its section', () async {
      await api.setRelevant('letter', relevant: false, version: 3);
      expect(sent().method, 'PATCH');
      expect(sent().uri.path, '/api/v1/money-map/sections/letter');
      expect(body(), <String, Object?>{'relevant': false, 'version': 3});
    });

    test('removing a contact sends its version', () async {
      answer = envelope(<String, Object?>{'ok': true});
      await api.removeContact('mc-1', version: 4);
      expect(sent().method, 'DELETE');
      expect(sent().uri.path, '/api/v1/money-map/contacts/mc-1');
      expect(sent().uri.queryParameters, <String, String>{'version': '4'});
    });
  });

  group('providers', () {
    late MockMoneyMapApi api;
    late ProviderContainer container;

    setUp(() {
      api = MockMoneyMapApi();
      container = ProviderContainer(
        overrides: <Override>[
          moneyMapApiProvider.overrideWithValue(api),
          currentUserIdProvider.overrideWithValue('user-1'),
        ],
      );
      addTearDown(container.dispose);
    });

    test('start returns the started home', () async {
      when(() => api.home())
          .thenAnswer((_) async => moneyMapHome(started: false));
      when(() => api.start()).thenAnswer((_) async => moneyMapHome());
      expect(
        (await container.read(moneyMapHomeProvider.future)).started,
        false,
      );
      final MoneyMapHome h = await container
          .read(moneyMapHomeProvider.notifier)
          .start();
      expect(h.started, isTrue);
    });

    test('rules are saved with the displayed version', () async {
      when(() => api.home()).thenAnswer((_) async => moneyMapHome(version: 7));
      when(() => api.saveRules(any())).thenAnswer((_) async => moneyMapHome());
      await container.read(moneyMapHomeProvider.future);
      await container
          .read(moneyMapHomeProvider.notifier)
          .saveRules(
            (int v) => MoneyMapRulesInput(
              version: v,
              enabled: true,
              inactivityDays: 90,
              waitingDays: 7,
              requestMode: MoneyMapRulesInputRequestMode.anyOne,
              notifyContacts: false,
            ),
          );
      final MoneyMapRulesInput sent =
          verify(() => api.saveRules(captureAny())).captured.single
              as MoneyMapRulesInput;
      expect(sent.version, 7);
    });

    test('a stale change reloads the map, is rethrown, then retried', () async {
      int version = 3;
      int reads = 0;
      when(() => api.home()).thenAnswer((_) async {
        reads++;
        return moneyMapHome(version: version);
      });
      when(() => api.review(version: any(named: 'version')))
          .thenAnswer((Invocation i) async {
            if (i.namedArguments[#version] != version) {
              throw serverError(ErrorObjectCode.versionConflict, status: 409);
            }
            version++;
            return moneyMapHome(version: version);
          });
      final ProviderSubscription<AsyncValue<MoneyMapHome>> sub = container
          .listen(moneyMapHomeProvider, (_, _) {});
      addTearDown(sub.close);
      await container.read(moneyMapHomeProvider.future);
      // Changed somewhere else.
      version = 4;
      await expectLater(
        container.read(moneyMapHomeProvider.notifier).review(),
        throwsA(
          isA<ApiException>().having(
            (ApiException e) => e.code,
            'code',
            ErrorObjectCode.versionConflict,
          ),
        ),
      );
      expect(container.read(moneyMapRevisionProvider), 1);
      expect((await container.read(moneyMapHomeProvider.future)).version, 4);
      expect(reads, 2);
      await container.read(moneyMapHomeProvider.notifier).review();
      verify(() => api.review(version: 3)).called(1);
      verify(() => api.review(version: 4)).called(1);
    });

    test('a stale change waits for a paused reload before retrying', () async {
      // Nothing listens to the home (a section screen does not show it):
      // after a stale edit it is only re-read when the next change needs
      // its version.
      int version = 3;
      when(() => api.home())
          .thenAnswer((_) async => moneyMapHome(version: version));
      when(
        () => api.setRelevant(
          any(),
          relevant: any(named: 'relevant'),
          version: any(named: 'version'),
        ),
      ).thenAnswer((Invocation i) async {
        if (i.namedArguments[#version] != version) {
          throw serverError(ErrorObjectCode.versionConflict, status: 409);
        }
        version++;
        return moneyMapHome(version: version);
      });
      final ProviderSubscription<AsyncValue<MoneyMapHome>> sub = container
          .listen(moneyMapHomeProvider, (_, _) {});
      addTearDown(sub.close);
      await container.read(moneyMapHomeProvider.future);
      sub.pause();
      version = 4;
      await expectLater(
        container
            .read(moneyMapHomeProvider.notifier)
            .setRelevant('accounts', relevant: false),
        throwsA(isA<ApiException>()),
      );
      await container
          .read(moneyMapHomeProvider.notifier)
          .setRelevant('accounts', relevant: false);
      verify(() => api.setRelevant('accounts', relevant: false, version: 4))
          .called(1);
    });

    test('other failures do not reload', () async {
      when(() => api.home()).thenAnswer((_) async => moneyMapHome());
      when(() => api.review(version: any(named: 'version')))
          .thenThrow(serverError(ErrorObjectCode.internalError, status: 500));
      final ProviderSubscription<AsyncValue<MoneyMapHome>> sub = container
          .listen(moneyMapHomeProvider, (_, _) {});
      addTearDown(sub.close);
      await container.read(moneyMapHomeProvider.future);
      await expectLater(
        container.read(moneyMapHomeProvider.notifier).review(),
        throwsA(isA<ApiException>()),
      );
      expect(container.read(moneyMapRevisionProvider), 0);
    });

    test('a stale answer reloads the trusted list and is rethrown', () async {
      int calls = 0;
      when(() => api.trusted()).thenAnswer((_) async {
        calls++;
        return <MoneyMapTrustedPerson>[trustedPerson(status: 'invited')];
      });
      when(
        () => api.respond(
          any(),
          accept: any(named: 'accept'),
          version: any(named: 'version'),
        ),
      ).thenThrow(serverError(ErrorObjectCode.versionConflict, status: 409));
      final List<MoneyMapTrustedPerson> list = await container.read(
        moneyMapTrustedProvider.future,
      );
      await expectLater(
        container
            .read(moneyMapTrustedProvider.notifier)
            .respond(list.single, accept: true),
        throwsA(isA<ApiException>()),
      );
      await container.read(moneyMapTrustedProvider.future);
      expect(calls, 2);
    });

    test('a request reloads the trusted list', () async {
      int calls = 0;
      when(() => api.trusted()).thenAnswer((_) async {
        calls++;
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
      ).thenAnswer((_) async => trustedPerson(state: 'waiting'));
      final List<MoneyMapTrustedPerson> list = await container.read(
        moneyMapTrustedProvider.future,
      );
      await container
          .read(moneyMapTrustedProvider.notifier)
          .request(list.single, note: 'note', key: 'k-12345678');
      await container.read(moneyMapTrustedProvider.future);
      expect(calls, 2);
      verify(() => api.request('mc-1', note: 'note', key: 'k-12345678'))
          .called(1);
    });
  });
}
