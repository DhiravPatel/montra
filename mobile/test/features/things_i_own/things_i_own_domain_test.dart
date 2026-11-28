import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations_en.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations_hi.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/dashboard/domain/widget_info.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';
import 'package:montra_mobile/features/notifications/domain/notification_display.dart';
import 'package:montra_mobile/features/search/domain/search_display.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_display.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/notifications_fakes.dart';

/// Things I Own codes, labels, deep links and the shared registrations
/// (notification category, dashboard widget, search section, uploads).
void main() {
  final AppLocalizations en = AppLocalizationsEn();
  final AppLocalizations hi = AppLocalizationsHi();

  Detail d(String code, [Map<String, String>? params]) =>
      Detail(code: code, message: 'server text', params: params);

  test('every Things I Own code has its own words in both languages', () {
    for (final AppLocalizations l10n in <AppLocalizations>[en, hi]) {
      for (final Detail detail in <Detail>[
        d('masked_only'),
        d('price_share_exceeded', <String, String>{
          'remaining': '500.00',
          'currency': 'INR',
        }),
        d('item_on_loan'),
        d('item_ended', <String, String>{'status': 'sold'}),
        d('claim_part_empty', <String, String>{'part': 'invoice'}),
        d('usage_unit_required'),
        d('owned_item_not_available', <String, String>{'status': 'lent'}),
        d('already_tracked'),
        d('accessory_parent_invalid'),
        d('accessory_of_itself'),
        d('accessory_parent_is_accessory'),
        d('accessory_has_accessories'),
        d('accessory_parent_ended', <String, String>{'status': 'sold'}),
      ]) {
        final String text = detailMessage(l10n, detail);
        expect(text, isNot('server text'), reason: detail.code);
        expect(text, isNotEmpty);
      }
    }
    expect(
      detailMessage(
        en,
        d('price_share_exceeded', <String, String>{
          'remaining': '500.00',
          'currency': 'INR',
        }),
      ),
      contains('At most 500.00 INR is left.'),
    );
    expect(
      detailMessage(
        en,
        d('claim_part_empty', <String, String>{'part': 'service_history'}),
      ),
      contains('Service history'),
    );
    expect(
      detailMessage(
        en,
        d('owned_item_not_available', <String, String>{'status': 'in_repair'}),
      ),
      contains('In repair'),
    );
    expect(
      detailMessage(en, d('masked_only')),
      'Keep only the last 4 letters or digits of the policy number.',
    );
  });

  test('the fair-use cap is told in Things I Own words', () {
    expect(
      thingsIOwnError(
        en,
        serverError(
          ErrorObjectCode.domainRuleViolation,
          details: <Detail>[
            d('record_limit_reached', <String, String>{
              'resource': 'owned_items',
              'limit': '1000',
            }),
          ],
        ),
      ),
      'You can track up to 1000 items. End or remove some first.',
    );
    expect(
      alreadyTrackedItemId(
        serverError(
          ErrorObjectCode.conflict,
          details: <Detail>[
            d('already_tracked', <String, String>{'owned_item_id': 'own-7'}),
          ],
        ),
      ),
      'own-7',
    );
  });

  test('filters and statuses', () {
    expect(alreadyTrackedItemId(Object()), isNull);
    expect(isEndedStatus('stolen'), isTrue);
    expect(isEndedStatus('lent'), isFalse);
    expect(OwnedFilter.of('warranty_ending'), OwnedFilter.warrantyEnding);
    expect(
      ownedFilterLabel(en, OwnedFilter.warrantyEnding),
      'Warranty ending in 60 days',
    );
    expect(ownedFilterLabel(en, OwnedFilter.returnable), 'Returnable now');
  });

  test('timeline entries read as words', () {
    OwnedTimelineEntry e(Map<String, Object?> json) =>
        OwnedTimelineEntry.fromJson(<String, Object?>{
          'on': '2026-11-01',
          ...json,
        });
    expect(
      timelineText(en, e(<String, Object?>{'kind': 'purchased'})),
      'Bought',
    );
    expect(
      timelineText(
        en,
        e(<String, Object?>{'kind': 'service', 'service_kind': 'cleaning'}),
      ),
      'Cleaning',
    );
    expect(
      timelineText(
        en,
        e(<String, Object?>{
          'kind': 'status',
          'event': 'sold',
          'status_to': 'sold',
        }),
      ),
      'Life ended: Sold',
    );
    expect(
      timelineText(
        en,
        e(<String, Object?>{'kind': 'claim', 'claim_status': 'approved'}),
      ),
      'Claim: Approved',
    );
  });

  test('notification links and records open the item', () {
    expect(
      appRouteForDeepLink('/things-i-own/items/own-1'),
      AppRoutes.ownedItem('own-1'),
    );
    expect(AppRoutes.ownedItem('own-1'), '/things-i-own/items/own-1');
    expect(appRouteForDeepLink('/things-i-own'), AppRoutes.thingsIOwn);
    expect(
      appRouteForDeepLink('/things-i-own/inventory'),
      AppRoutes.thingsIOwnInventory,
    );
    expect(
      notificationRoute(
        notification(
          deepLink: null,
          entityType: 'owned_item',
          entityId: 'own-2',
        ),
      ),
      AppRoutes.ownedItem('own-2'),
    );
    expect(notificationCategories, contains('ownership'));
    expect(notificationCategoryLabel(en, 'ownership'), 'Things I Own');
    expect(notificationCategoryLabel(hi, 'ownership'), isNot('ownership'));
  });

  test('pre-fill routes carry only the source IDs', () {
    expect(
      AppRoutes.ownedItemNew(transactionId: 'tx-1'),
      '/things-i-own/new?transaction_id=tx-1',
    );
    expect(AppRoutes.ownedItemNew(), '/things-i-own/new');
    expect(
      AppRoutes.ownedItemClaimPack('own-1', claimId: 'c-1'),
      '/things-i-own/items/own-1/claim-pack?claim_id=c-1',
    );
  });

  test('the dashboard widget, search section and uploads are registered', () {
    expect(DashboardWidgetKind.of('ownership'), DashboardWidgetKind.ownership);
    expect(widgetTitle(en, DashboardWidgetKind.ownership), 'Things I Own');
    expect(
      SearchSection.values.map((SearchSection s) => s.wire),
      contains('owned_items'),
    );
    expect(searchSectionLabel(en, SearchSection.ownedItems), 'Things I Own');
    expect(
      ownedItemHitSubtitle(
        en,
        OwnedItemHit.fromJson(const <String, Object?>{
          'id': 'own-1',
          'name': 'Camera',
          'model': 'X100',
          'status': 'lent',
        }),
      ),
      'X100 · Lent',
    );
    expect(UploadPurpose.ownedItemPhoto.kinds, isNot(contains(FileKind.pdf)));
    expect(UploadPurpose.ownedItemDocument.kinds, contains(FileKind.pdf));
    expect(UploadPurpose.ownedItemPhoto.wire, 'owned_item_photo');
  });
}
