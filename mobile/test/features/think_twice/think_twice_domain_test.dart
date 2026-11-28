import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';
import 'package:montra_mobile/features/think_twice/domain/think_twice_display.dart';

import '../../helpers/finance_fakes.dart';

void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  test('waits read as days when whole days, else hours', () {
    expect(waitText(en, 168), '7 days');
    expect(waitText(en, 24), '1 day');
    expect(waitText(en, 30), '30 hours');
    expect(waitText(en, 1), '1 hour');
    expect(waitText(hi, 72), '3 दिन');
    expect(waitAdjectiveText(en, 168), '7-day');
    expect(waitAdjectiveText(en, 30), '30-hour');
  });

  test('time left counts down and ends at "ready"', () {
    final DateTime now = DateTime.utc(2026, 11, 17, 6);
    expect(timeLeftText(en, DateTime.utc(2026, 11, 24), now), '6 d 18 h');
    expect(
      timeLeftText(en, DateTime.utc(2026, 11, 17, 9, 10), now),
      '3 h 10 min',
    );
    expect(
      timeLeftText(en, DateTime.utc(2026, 11, 17, 6, 0, 30), now),
      '1 min',
    );
    expect(timeLeftText(en, now, now), isNull);
    expect(timeLeftText(en, DateTime.utc(2026, 11, 16), now), isNull);
  });

  test('price changes are shown without a sign', () {
    final Money m = absoluteMoney(money('-1200.00'));
    expect(m.amount, '1200.00');
    expect(m.amountMinor, 120000);
    expect(absoluteMoney(money('5.00')).amount, '5.00');
  });

  test('statuses and tabs map from the wire', () {
    expect(
      ThinkTwiceStatus.of('ready_to_decide'),
      ThinkTwiceStatus.readyToDecide,
    );
    expect(ThinkTwiceStatus.of('later_status'), ThinkTwiceStatus.unknown);
    expect(ThinkTwiceStatus.waiting.isOpen, isTrue);
    expect(ThinkTwiceStatus.reviewed.isBought, isTrue);
    expect(ThinkTwiceStatus.skipped.isOpen, isFalse);
    expect(ThinkTwiceTab.of('decide'), ThinkTwiceTab.decide);
    expect(ThinkTwiceTab.of('nope'), isNull);
    expect(percentOfBp(2500), '25%');
  });

  test('coded errors are localized', () {
    String? m(String code, [Map<String, String>? p]) => thinkTwiceDetailMessage(
      en,
      Detail(code: code, message: 'server text', params: p),
    );
    expect(m('shorter_wait_needs_confirmation'), en.ttErrShorterWait);
    expect(
      m('record_limit_reached', <String, String>{'limit': '300'}),
      contains('300'),
    );
    expect(
      m('goal_currency_mismatch', <String, String>{'currency': 'INR'}),
      contains('INR'),
    );
    expect(
      m('invalid_status_transition', <String, String>{
        'from': 'skipped',
        'action': 'buy',
      }),
      contains('Skipped'),
    );
    expect(m('something_else'), isNull);
  });

  test('notification deep links open the matching screens', () {
    expect(
      appRouteForDeepLink('/think-twice/items/abc'),
      AppRoutes.thinkTwiceItem('abc'),
    );
    expect(
      appRouteForDeepLink('/think-twice/items/abc/decide'),
      AppRoutes.thinkTwiceDecide('abc'),
    );
    expect(
      appRouteForDeepLink('/think-twice/buddy/req-9'),
      AppRoutes.thinkTwiceBuddyRequest('req-9'),
    );
    expect(appRouteForDeepLink('/think-twice'), AppRoutes.thinkTwice);
    expect(
      routeForEntity('wishlist_item', 'abc'),
      AppRoutes.thinkTwiceItem('abc'),
    );
    expect(
      routeForEntity('wishlist_buddy_request', 'r1'),
      AppRoutes.thinkTwiceBuddyRequest('r1'),
    );
  });
}
