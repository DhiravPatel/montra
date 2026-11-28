import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/groups/domain/group_display.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';
import 'package:montra_mobile/features/splitwise_import/domain/splitwise_import_codes.dart';
import 'package:montra_mobile/features/splitwise_import/domain/splitwise_import_display.dart';
import 'package:montra_mobile/features/splitwise_import/presentation/splitwise_load_error.dart';

import '../../helpers/group_money_fakes.dart';
import '../../helpers/social_fakes.dart' show activityEvent;
import 'splitwise_fakes.dart';

void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  ApiException rule(String code, [Map<String, String>? params]) =>
      splitwiseError(
        ErrorObjectCode.domainRuleViolation,
        detail: code,
        params: params,
      );

  ApiException conflict(String code, [Map<String, String>? params]) =>
      splitwiseError(
        ErrorObjectCode.conflict,
        detail: code,
        params: params,
        status: 409,
      );

  group('error codes', () {
    test('every code of this area has its own words in both languages', () {
      final List<ApiException> errors = <ApiException>[
        rule('splitwise_file_invalid', <String, String>{'reason': 'empty'}),
        rule('splitwise_members_unmapped', <String, String>{
          'names': 'Kabir, Zoya',
          'count': '2',
        }),
        rule('splitwise_rate_required', <String, String>{
          'currencies': 'USD,EUR',
        }),
        rule('splitwise_totals_mismatch'),
        rule('splitwise_nothing_to_import'),
        conflict('splitwise_file_already_imported'),
        conflict('splitwise_rows_already_imported'),
        conflict('splitwise_import_not_draft'),
        conflict('splitwise_import_changed', <String, String>{
          'reason': 'commented',
        }),
        conflict('splitwise_import_not_imported'),
      ];
      for (final AppLocalizations l10n in <AppLocalizations>[en, hi]) {
        final Set<String> seen = <String>{};
        for (final ApiException e in errors) {
          final String text = describeError(l10n, e);
          expect(text, isNot('Server message'), reason: e.details.first.code);
          expect(text, isNotEmpty);
          seen.add(text);
        }
        expect(seen, hasLength(errors.length), reason: l10n.localeName);
      }
    });

    test('a refused mapping or rate names the member or currency', () {
      ApiException field(String code, Map<String, String> params) =>
          splitwiseError(
            ErrorObjectCode.validationError,
            detail: code,
            params: params,
          );
      final List<ApiException> errors = <ApiException>[
        field('splitwise_member_twice', <String, String>{
          'name': 'Kabir',
          'other': 'Zoya',
        }),
        field('splitwise_member_not_active', <String, String>{'name': 'Kabir'}),
        field('splitwise_name_unknown', <String, String>{'name': 'Zed'}),
        field('splitwise_rate_currency', <String, String>{'currency': 'JPY'}),
        field('splitwise_rate_invalid', <String, String>{'currency': 'USD'}),
      ];
      expect(
        describeSplitwiseError(en, errors[0]),
        "“Kabir” and “Zoya” can't both be the same member. "
        'Choose a different member for one of them.',
      );
      expect(
        describeSplitwiseError(en, errors[1]),
        "Match “Kabir” to a current member of the group. Invite them first if they aren't in it.",
      );
      expect(describeSplitwiseError(en, errors[3]), contains('JPY'));
      expect(describeSplitwiseError(en, errors[4]), contains('USD'));
      for (final AppLocalizations l10n in <AppLocalizations>[en, hi]) {
        final Set<String> seen = <String>{
          for (final ApiException e in errors) describeSplitwiseError(l10n, e),
        };
        expect(seen, hasLength(errors.length), reason: l10n.localeName);
        expect(seen, isNot(contains(l10n.errorValidation)));
      }
      // Other field answers keep the shared wording.
      expect(
        describeSplitwiseError(
          en,
          splitwiseError(ErrorObjectCode.validationError, detail: 'required'),
        ),
        describeError(
          en,
          splitwiseError(ErrorObjectCode.validationError, detail: 'required'),
        ),
      );
    });

    test('names and currencies from the params are shown', () {
      expect(
        describeError(
          en,
          rule('splitwise_members_unmapped', <String, String>{
            'names': 'Kabir, Zoya',
            'count': '2',
          }),
        ),
        contains('Kabir, Zoya'),
      );
      expect(
        describeError(
          en,
          rule('splitwise_rate_required', <String, String>{
            'currencies': 'USD,EUR',
          }),
        ),
        'Enter a rate for USD, EUR.',
      );
      expect(
        describeError(
          en,
          conflict('splitwise_import_changed', <String, String>{
            'reason': 'disputed',
          }),
        ),
        "Can't be undone: a member questioned an imported record.",
      );
    });

    test('every unreadable-file reason is explained', () {
      final Map<String, Map<String, String>> reasons =
          <String, Map<String, String>>{
            'empty': <String, String>{},
            'malformed': <String, String>{},
            'not_splitwise': <String, String>{},
            'too_large': <String, String>{'max_bytes': '10485760'},
            'too_many_rows': <String, String>{'max': '5000'},
            'too_many_columns': <String, String>{'max': '50'},
            'cell_too_long': <String, String>{'line': '7', 'max': '500'},
            'duplicate_member': <String, String>{'name': 'Ravi'},
            'no_total_row': <String, String>{},
          };
      final Set<String> texts = <String>{};
      for (final MapEntry<String, Map<String, String>> r in reasons.entries) {
        final String text = splitwiseFileProblem(en, <String, String>{
          'reason': r.key,
          ...r.value,
        });
        expect(text, isNot(en.swiErrFileInvalid), reason: r.key);
        texts.add(text);
      }
      expect(texts, hasLength(reasons.length));
      expect(
        splitwiseFileProblem(en, <String, String>{'reason': 'too_many_rows'}),
        en.swiErrFileInvalid,
        reason: 'a missing parameter falls back to the general sentence',
      );
      expect(
        splitwiseFileProblem(en, <String, String>{
          'reason': 'duplicate_member',
          'name': 'Ravi',
        }),
        contains('Ravi'),
      );
    });

    test('codes of other areas are left to them', () {
      expect(
        splitwiseDetailMessage(
          en,
          const Detail(code: 'kitty_state', message: 'x'),
        ),
        isNull,
      );
    });
  });

  group('display', () {
    test('every skip reason, blocker and undo reason has words', () {
      for (final AppLocalizations l10n in <AppLocalizations>[en, hi]) {
        expect(
          SplitwiseSkippedRowDtoReason.values.map((
            SplitwiseSkippedRowDtoReason r,
          ) {
            return splitwiseSkipReason(l10n, r);
          }).toSet(),
          hasLength(SplitwiseSkippedRowDtoReason.values.length),
        );
        expect(
          SplitwiseBatchDtoBlockersItem.values.map((
            SplitwiseBatchDtoBlockersItem b,
          ) {
            return splitwiseBlocker(l10n, b);
          }).toSet(),
          hasLength(SplitwiseBatchDtoBlockersItem.values.length),
        );
        expect(
          SplitwiseBatchDtoUndoBlocked.values.map((
            SplitwiseBatchDtoUndoBlocked b,
          ) {
            return splitwiseUndoBlockedReason(l10n, b.json);
          }).toSet(),
          hasLength(SplitwiseBatchDtoUndoBlocked.values.length),
        );
      }
    });

    test('statuses are named in words with their own icon', () {
      final Set<String> words = <String>{};
      for (final String s in <String>[
        'draft',
        'imported',
        'undone',
        'discarded',
      ]) {
        words.add(splitwiseStatusLabel(en, s).$1);
      }
      expect(words, hasLength(4));
    });

    test('the rates step only appears for files in other currencies', () {
      expect(splitwiseSteps(batch()), <SplitwiseWizardStep>[
        SplitwiseWizardStep.mapping,
        SplitwiseWizardStep.preview,
      ]);
      final SplitwiseBatchDto foreign = batch(
        rates: <Map<String, Object?>>[
          <String, Object?>{'currency': 'USD'},
        ],
      );
      expect(splitwiseSteps(foreign), <SplitwiseWizardStep>[
        SplitwiseWizardStep.mapping,
        SplitwiseWizardStep.rates,
        SplitwiseWizardStep.preview,
      ]);
      expect(splitwiseAllRates(foreign), isFalse);
    });

    test('a name without a member keeps the mapping open', () {
      expect(splitwiseAllMapped(batch()), isTrue);
      expect(
        splitwiseAllMapped(
          batch(
            members: <Map<String, Object?>>[
              <String, Object?>{
                'name': 'Asha',
                'user_id': me,
                'suggested': true,
              },
              <String, Object?>{'name': 'Kabir', 'suggested': false},
            ],
            unmapped: <String>['Kabir'],
          ),
        ),
        isFalse,
      );
    });

    test('rates must be exact positive decimals', () {
      for (final String ok in <String>['83.5', '1', '0.012345678912', '90']) {
        expect(isValidSplitwiseRate(ok), isTrue, reason: ok);
      }
      for (final String bad in <String>['', '0', '0.00', '-1', '1,5', 'abc']) {
        expect(isValidSplitwiseRate(bad), isFalse, reason: bad);
      }
    });

    test('only admins of an active group may import', () {
      expect(canImportSplitwise(goaGroup()), isTrue);
      expect(canImportSplitwise(goaGroup(myRole: 'admin')), isTrue);
      expect(canImportSplitwise(goaGroup(myRole: 'member')), isFalse);
      expect(canImportSplitwise(goaGroup(status: 'archived')), isFalse);
    });

    test('the upload purpose accepts CSV only, up to 10 MB', () {
      const UploadPurpose p = UploadPurpose.splitwiseImport;
      expect(p.wire, 'splitwise_import');
      expect(p.kinds, <FileKind>[FileKind.csv]);
      expect(p.maxBytes, 10 * 1024 * 1024);
      expect(p.check('export.csv', 2048), isNull);
      expect(p.check('export.pdf', 2048), FileProblem.unsupportedType);
      expect(UploadIntentInputPurpose.fromJson(p.wire).json, p.wire);
    });
  });

  group('group activity', () {
    test('an import and its undo read as one sentence each, with counts', () {
      expect(
        activitySentence(
          en,
          activityEvent(
            kind: 'splitwise_imported',
            entityType: 'splitwise_import',
            entity: kBatch,
            summary: <String, Object?>{
              'count': 15,
              'expenses': 12,
              'payments': 3,
            },
          ),
          actor: 'Asha',
          target: 'Ben',
        ),
        'Asha imported 15 records from Splitwise.',
      );
      expect(
        activitySentence(
          en,
          activityEvent(
            kind: 'splitwise_import_undone',
            entityType: 'splitwise_import',
            entity: kBatch,
            summary: <String, Object?>{'count': 1},
          ),
          actor: 'Asha',
          target: 'Ben',
        ),
        'Asha undid a Splitwise import (1 record removed).',
      );
      final String hindi = activitySentence(
        hi,
        activityEvent(
          kind: 'splitwise_imported',
          entityType: 'splitwise_import',
          entity: kBatch,
          summary: <String, Object?>{'count': 15},
        ),
        actor: 'Asha',
        target: 'Ben',
      );
      expect(hindi, contains('Asha'));
      expect(hindi, contains('15'));
      expect(hindi, isNot(contains('imported')));
    });

    test('an import event opens the import', () {
      expect(
        activityLink(
          gid,
          activityEvent(
            kind: 'splitwise_imported',
            entityType: 'splitwise_import',
            entity: kBatch,
          ),
        ),
        '/groups/$gid/splitwise-import/$kBatch',
      );
    });

    test('notification links open the import screens', () {
      expect(
        appRouteForDeepLink('/groups/$gid/splitwise-import'),
        '/groups/$gid/splitwise-import',
      );
      expect(
        appRouteForDeepLink('/groups/$gid/splitwise-import/$kBatch'),
        '/groups/$gid/splitwise-import/$kBatch',
      );
      expect(
        routeForEntity('splitwise_import', kBatch, groupId: gid),
        '/groups/$gid/splitwise-import/$kBatch',
      );
    });
  });
}
