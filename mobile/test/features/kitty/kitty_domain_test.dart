import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/kitty/domain/kitty_codes.dart';
import 'package:montra_mobile/features/kitty/domain/kitty_display.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_detail_tabs.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_expense_payer.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_widgets.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';
import 'package:montra_mobile/features/notifications/domain/notification_display.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/kitty_fakes.dart';

void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  ApiException rule(String code, [Map<String, String>? params]) => ApiException(
    kind: ApiErrorKind.server,
    code: ErrorObjectCode.domainRuleViolation,
    statusCode: 422,
    details: <Detail>[Detail(code: code, message: 'x', params: params)],
  );

  group('codes', () {
    test('every kitty code and group guard has its own words', () {
      for (final String code in <String>[
        'kitty_insufficient_funds',
        'kitty_payer_fixed',
        'kitty_member_required',
        'kitty_currency',
        'kitty_not_open',
        'kitty_state',
        'kitty_contribution_state',
        'kitty_handover_pending',
        'kitty_handover_state',
        'kitty_settlement_state',
        'kitty_in_use',
        'kitty_contributions_pending',
        'kitty_rollover_target',
        'kitty_rollover_holder',
        'kitty_rollover_currency',
        'kitty_fx_rate_required',
        'kitty_treat_pending',
        'kitty_treat_answered',
        'kitty_counterparty_deleted',
        'kitty_holder_deleted',
        'kitty_move_currency',
        'kitty_position_zero',
        'kitty_holder_position',
        'kitty_count_differs',
        'kitty_no_members',
        'kitty_position_open',
        'hand_over_first',
        'kitty_active',
      ]) {
        final Detail d = Detail(code: code, message: 'server text');
        expect(kittyDetailMessage(en, d), isNotNull, reason: code);
        expect(kittyDetailMessage(hi, d), isNotNull, reason: code);
        expect(detailMessage(en, d), isNot('server text'), reason: code);
      }
      expect(
        kittyDetailMessage(en, const Detail(code: 'other', message: 'x')),
        isNull,
      );
    });

    test('insufficient funds names the cash available', () {
      expect(
        kittyDetailMessage(
          en,
          const Detail(
            code: 'kitty_insufficient_funds',
            message: 'x',
            params: <String, String>{'available': '1200.00', 'currency': 'INR'},
          ),
        ),
        contains('1,200'),
      );
    });

    test('the open-kitty limit is told in kitty words', () {
      expect(
        kittyError(
          en,
          rule('record_limit_reached', <String, String>{'limit': '20'}),
        ),
        contains('20'),
      );
    });
  });

  group('shortfall', () {
    test('reads the holder shortfall from the 422', () {
      final KittyShortfall? s = KittyShortfall.of(
        rule('kitty_insufficient_funds', <String, String>{
          'available': '1200.00',
          'shortfall': '800.00',
          'currency': 'INR',
          'can_advance': 'true',
          'kitty_id': kKitty,
        }),
      );
      expect(s, isNotNull);
      expect(s!.available, '1200.00');
      expect(s.shortfall, '800.00');
      expect(s.canAdvance, isTrue);
      expect(s.kittyId, kKitty);
    });

    test('anyone else may not advance; other errors are not shortfalls', () {
      final KittyShortfall? s = KittyShortfall.of(
        rule('kitty_insufficient_funds', <String, String>{
          'available': '0.00',
          'shortfall': '50.00',
          'currency': 'INR',
          'can_advance': 'false',
        }),
      );
      expect(s!.canAdvance, isFalse);
      expect(KittyShortfall.of(rule('kitty_not_open')), isNull);
      expect(KittyShortfall.of(StateError('x')), isNull);
    });
  });

  group('display', () {
    test('progress is confirmed over pledged, clamped', () {
      expect(
        kittyProgress(money('10000.00'), money('15000.00')),
        closeTo(2 / 3, 1e-9),
      );
      expect(kittyProgress(money('20000.00'), money('15000.00')), 1);
      expect(kittyProgress(money('0.00'), money('0.00')), 0);
    });

    test('history entries name the people, a deleted one as such', () {
      final KittyEventDto e = KittyEventDto.fromJson(<String, Object?>{
        'id': 1,
        'kind': 'contribution_confirmed',
        'actor': kittyPerson(kMe, 'Asha Rao'),
        'subject': <String, Object?>{
          'user_id': kRavi,
          'name': 'Deleted member',
          'deleted': true,
        },
        'params': <String, Object?>{},
        'created_at': '2026-11-02T08:00:00Z',
      });
      expect(
        kittyEventText(en, e),
        'Asha Rao confirmed a contribution from Deleted member',
      );
      final KittyEventDto unknown = KittyEventDto.fromJson(<String, Object?>{
        'id': 2,
        'kind': 'something_new',
        'params': <String, Object?>{},
        'created_at': '2026-11-02T08:00:00Z',
      });
      expect(kittyEventText(en, unknown), 'Montra made a change');
    });

    test('system history entries have their own words', () {
      KittyEventDto ev(String kind) => KittyEventDto.fromJson(<String, Object?>{
        'id': 4,
        'kind': kind,
        'params': <String, Object?>{},
        'created_at': '2026-11-05T08:00:00Z',
      });
      expect(
        kittyEventText(en, ev('treat_cancelled')),
        'The treat was withdrawn because the holder deleted their account',
      );
      expect(kittyEventText(hi, ev('treat_cancelled')), hi.ktEvTreatCancelled);
      expect(kittyEventText(en, ev('period_started')), 'A new period started');
      expect(
        kittyEventText(en, ev('carried_in')),
        'The leftover was carried in',
      );
      expect(kittyEventIcon('treat_cancelled'), Icons.rule);
    });

    test('holder replacement history names the admin, the new holder and '
        'the deleted holder', () {
      KittyEventDto ev(
        String kind,
        Map<String, Object?> actor,
        Map<String, Object?> subject,
      ) => KittyEventDto.fromJson(<String, Object?>{
        'id': 3,
        'kind': kind,
        'actor': actor,
        'subject': subject,
        'params': <String, Object?>{},
        'created_at': '2026-11-05T08:00:00Z',
      });
      final Map<String, Object?> gone = kittyPerson(
        kRavi,
        'Deleted member',
        deleted: true,
      );
      expect(
        kittyEventText(
          en,
          ev(
            'holder_replacement_requested',
            kittyPerson(kMe, 'Asha Rao'),
            kittyPerson(kMeera, 'Meera Iyer'),
          ),
        ),
        'Asha Rao asked Meera Iyer to take over from the holder who deleted '
        'their account',
      );
      expect(
        kittyEventText(
          en,
          ev('holder_replaced', kittyPerson(kMeera, 'Meera Iyer'), gone),
        ),
        'Meera Iyer took over the kitty from Deleted member',
      );
      expect(
        kittyEventText(
          hi,
          ev('holder_replaced', kittyPerson(kMeera, 'Meera Iyer'), gone),
        ),
        'Meera Iyer ने ${hi.ktDeletedMember} से किटी संभाल ली',
      );
      expect(kittyEventIcon('holder_replaced'), Icons.swap_horiz);
      // An accepted handover names the new holder (the actor), not the
      // outgoing holder (the subject).
      expect(
        kittyEventText(
          en,
          ev(
            'handover_accepted',
            kittyPerson(kMeera, 'Meera Iyer'),
            kittyPerson(kMe, 'Asha Rao'),
          ),
        ),
        'Meera Iyer took over the kitty',
      );
    });

    test('only open kitties the user is in can pay an expense', () {
      expect(
        payableKitties(<KittyDto>[
          kittyCard(),
          kittyCard(id: 'k2', role: 'viewer'),
          kittyCard(id: 'k3', state: 'closing'),
          kittyCard(id: 'k4', state: 'collecting', role: 'member'),
        ]).map((KittyDto k) => k.id),
        <String>[kKitty, 'k4'],
      );
    });

    test('privilege comes from what the server shows', () {
      expect(kittyPrivileged(kittyDetail(), kMe), isTrue);
      expect(
        kittyPrivileged(kittyDetail(role: 'member', holder: kRavi), kMe),
        isFalse,
      );
    });
  });

  group('links', () {
    test('kitty notifications open the kitty', () {
      expect(
        appRouteForDeepLink('/groups/$kGroup/kitties/$kKitty'),
        AppRoutes.groupKitty(kGroup, kKitty),
      );
      expect(
        appRouteForDeepLink('/groups/$kGroup/kitties'),
        AppRoutes.groupKitties(kGroup),
      );
      expect(
        routeForEntity('kitty', kKitty, groupId: kGroup),
        '/groups/$kGroup/kitties/$kKitty',
      );
      expect(routeForEntity('kitty', kKitty), isNull);
      expect(notificationCategories, contains('kitty'));
      expect(notificationCategoryLabel(en, 'kitty'), 'Kitty');
    });

    test('feature paths', () {
      expect(
        KittyPaths.contribute(kGroup, kKitty, record: true),
        '/groups/$kGroup/kitties/$kKitty/contribute?record=1',
      );
      expect(
        KittyPaths.addExpense(kGroup, kKitty),
        '/groups/$kGroup/expenses/new?kitty=$kKitty',
      );
    });
  });

  group('rates', () {
    test('a typed rate becomes the exact decimal the API takes', () {
      expect(kittyRate('83.25'), '83.25');
      expect(kittyRate(' 83,50 '), '83.5');
      expect(kittyRate('083.2500'), '83.25');
      expect(kittyRate('1'), '1');
      expect(kittyRate('0.000000000001'), '0.000000000001');
    });

    test('anything but a positive decimal is refused', () {
      for (final String bad in <String>[
        '',
        '0',
        '0.00',
        '-1',
        '1e3',
        '1,234.5',
        '83.',
        '0.0000000000001',
      ]) {
        expect(kittyRate(bad), isNull, reason: bad);
      }
    });
  });

  test(
    'closing notices and history have their own words in both languages',
    () {
      for (final AppLocalizations l in <AppLocalizations>[en, hi]) {
        expect(l.ktEvTreatDeclined('A'), isNotEmpty);
        expect(l.ktEvCloseRuleChanged('A'), isNotEmpty);
        expect(l.ktEvSettlementResolved, isNotEmpty);
        expect(l.ktResolvedWaived, isNot(l.ktResolvedConfirmed));
      }
    },
  );
}
