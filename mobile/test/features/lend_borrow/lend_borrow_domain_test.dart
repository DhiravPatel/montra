import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/lend_borrow/domain/lend_borrow_codes.dart';
import 'package:montra_mobile/features/lend_borrow/domain/lend_borrow_display.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';
import 'package:montra_mobile/features/search/domain/search_display.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/lend_borrow_fakes.dart';
import '../../helpers/search_fakes.dart';

void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  test('IOU search hits name the person from a code, never server text', () {
    IouHit hit(String kind, [String? name]) =>
        IouHit.fromJson(<String, Object?>{
          'id': 'a1',
          'party_kind': kind,
          'name': ?name,
          'status': 'open',
        });
    expect(iouHitName(en, hit('named', 'Rohan')), 'Rohan');
    expect(iouHitName(en, hit('deleted')), 'Deleted member');
    expect(iouHitName(hi, hit('deleted')), 'हटाया गया सदस्य');
    expect(iouHitName(en, hit('montra_user')), 'Montra member');
    expect(iouHitName(hi, hit('montra_user')), 'Montra सदस्य');
    expect(
      hitCount(
        searchResults(ious: <Map<String, Object?>>[hit('deleted').toJson()]),
        SearchSection.ious,
      ),
      1,
    );
  });

  test(
    'people and timeline actors are named from party_kind, never server text',
    () {
      LendBorrowPersonRef ref({String? name, bool deleted = false}) =>
          LendBorrowPersonRef.fromJson(
            personRefJson(name: name, deleted: deleted),
          );
      expect(personName(en, ref(name: 'Rohan')), 'Rohan');
      expect(personName(hi, ref(name: 'Rohan')), 'Rohan');
      expect(personName(en, ref(deleted: true)), 'Deleted member');
      expect(personName(hi, ref(deleted: true)), 'हटाया गया सदस्य');
      expect(personName(en, ref()), 'Montra member');
      expect(personName(hi, ref()), 'Montra सदस्य');

      LendBorrowTimelineEntryDto entry(
        String kind, {
        String? name,
        bool me = false,
      }) => LendBorrowTimelineEntryDto.fromJson(<String, Object?>{
        'id': 1,
        'kind': 'created',
        'actor_is_me': me,
        'actor_kind': kind,
        'actor_name': ?name,
        'params': <String, Object?>{},
        'at': '2026-10-01T08:00:00Z',
      });
      expect(timelineActorName(en, entry('named', name: 'Asha')), 'Asha');
      expect(
        timelineActorName(en, entry('named', name: 'Asha', me: true)),
        en.lbYou,
      );
      expect(timelineActorName(en, entry('deleted')), 'Deleted member');
      expect(timelineActorName(hi, entry('deleted')), 'हटाया गया सदस्य');
      expect(timelineActorName(en, entry('montra_user')), 'Montra member');
      expect(timelineActorName(hi, entry('montra_user')), 'Montra सदस्य');
    },
  );

  group('rates', () {
    test('basis points read as an exact percent', () {
      expect(ratePercent(1200), '12');
      expect(ratePercent(1250), '12.5');
      expect(ratePercent(1205), '12.05');
      expect(ratePercent(5), '0.05');
    });

    test('a typed percent becomes basis points, or null', () {
      expect(percentToBp('12'), 1200);
      expect(percentToBp('12.5'), 1250);
      expect(percentToBp('0,05'), 5);
      expect(percentToBp(' 7 % '), 700);
      expect(percentToBp('12.555'), isNull);
      expect(percentToBp('abc'), isNull);
      expect(percentToBp(''), isNull);
    });
  });

  group('exact interest', () {
    test('minor units with 6 decimals shift into currency units', () {
      expect(shiftDecimal('14794.520548', 2), '147.94520548');
      expect(shiftDecimal('5', 2, minDecimals: 2), '0.05');
      expect(shiftDecimal('-0.479452', 2), '-0.00479452');
      expect(shiftDecimal('0', 2, minDecimals: 2), '0.00');
      expect(shiftDecimal('-0.000000', 2, minDecimals: 2), '0.00');
      expect(shiftDecimal('1200', 0), '1200');
    });
  });

  group('coded errors', () {
    test('a refused link says why, by direction', () {
      String text(String reason, String direction) => lendBorrowDetailMessage(
        en,
        Detail(
          code: 'lending_link_ineligible',
          message: 'server',
          params: <String, String>{'reason': reason, 'direction': direction},
        ),
      )!;
      expect(text('type_not_convertible', 'outflow'), contains('an expense'));
      expect(text('wrong_direction', 'inflow'), contains('an income'));
      expect(text('group_linked', 'outflow'), contains('group'));
      expect(
        lendBorrowDetailMessage(
          en,
          const Detail(
            code: 'lending_link_amount_mismatch',
            message: 'server',
            params: <String, String>{'amount': '₹10,000.00'},
          ),
        ),
        contains('₹10,000.00'),
      );
    });

    test('every Lend & Borrow code has its own text', () {
      for (final String code in <String>[
        'repayment_exceeds_remaining',
        'terms_need_acceptance',
        'change_below_repaid',
        'iou_read_only',
        'reminders_muted',
        'reminder_too_soon',
        'iou_not_shared',
        'edit_pending_directly',
        'no_balance_to_move',
        'amount_exceeds_group_balance',
        'settlement_converted_to_iou',
        'iou_not_open',
        'iou_not_pending',
        'iou_not_draft',
        'iou_not_confirmed',
        'proposal_pending',
        'proposal_not_pending',
        'account_already_linked',
        'conversion_pending',
        'group_balance_changed',
        'item_loan_closed',
        'item_loan_acknowledged',
        'nothing_remaining',
        'repayment_not_reported',
        'repayment_not_confirmed',
        'repayment_rejected',
        'date_before_given',
        'lending_link_ineligible',
        'lending_link_amount_mismatch',
        'transaction_already_linked',
        'no_declined_transfer',
        'iou_not_declined',
        'item_loan_not_shared',
      ]) {
        final Detail d = Detail(code: code, message: 'server text');
        expect(lendBorrowDetailMessage(en, d), isNotNull, reason: code);
        expect(lendBorrowDetailMessage(hi, d), isNotNull, reason: code);
        expect(detailMessage(en, d), isNot('server text'), reason: code);
      }
      expect(
        lendBorrowDetailMessage(en, const Detail(code: 'other', message: 'm')),
        isNull,
      );
    });

    test('a transaction another feature uses names the reason', () {
      for (final AppLocalizations l10n in <AppLocalizations>[en, hi]) {
        final String text = lendBorrowDetailMessage(
          l10n,
          const Detail(
            code: 'lending_link_ineligible',
            message: 'm',
            params: <String, String>{
              'reason': 'linked_elsewhere',
              'direction': 'outflow',
            },
          ),
        )!;
        expect(text, contains(l10n.lbLinkReasonLinkedElsewhere));
      }
    });

    test('the remaining amount is shown with the refusal', () {
      final String text = lendBorrowDetailMessage(
        en,
        const Detail(
          code: 'repayment_exceeds_remaining',
          message: 'm',
          params: <String, String>{
            'remaining_minor': '1014795',
            'currency': 'INR',
          },
        ),
      )!;
      expect(text, contains('10,147.95'));
    });

    test('the fair-use limit names money records or item loans', () {
      final ApiException error = serverError(
        ErrorObjectCode.domainRuleViolation,
        details: const <Detail>[
          Detail(
            code: 'record_limit_reached',
            message: 'm',
            params: <String, String>{'resource': 'ious', 'limit': '500'},
          ),
        ],
      );
      expect(lendBorrowError(en, error), en.lbErrLimitIous('500'));
    });
  });

  group('deep links', () {
    test('IOU and item links open their screens', () {
      expect(
        appRouteForDeepLink('/lend-borrow/ious/iou-1'),
        '/lend-borrow/ious/iou-1',
      );
      expect(
        appRouteForDeepLink('/lend-borrow/items/item-1'),
        '/lend-borrow/items/item-1',
      );
      expect(appRouteForDeepLink('/lend-borrow'), '/lend-borrow');
      expect(routeForEntity('iou', 'iou-2'), '/lend-borrow/ious/iou-2');
      expect(
        routeForEntity('item_loan', 'item-2'),
        '/lend-borrow/items/item-2',
      );
    });
  });

  test('statuses read in words, never color alone', () {
    for (final String s in <String>[
      'draft',
      'pending_confirmation',
      'open',
      'settled',
      'declined',
      'forgiven',
    ]) {
      expect(iouStatusLabel(en, s).$1, isNot(en.lbStatusUnknown));
      expect(iouStatusLabel(hi, s).$1, isNotEmpty);
    }
    expect(timelineLabel(en, 'forgiven'), en.lbEvForgiven);
    expect(timelineLabel(en, 'something_new'), en.lbEvUpdated);
  });
}
