import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/generated/models.dart';

/// Where a notification opens in the app, or null when it has nothing to
/// open (the notification is still marked read).
///
/// `deep_link` values are the web portal's routes carrying IDs only
/// (`/planning/bills/{id}`, `/groups/{id}/expenses/{expenseId}`,
/// `/settings/privacy?export={id}`, …); they are translated to [AppRoutes].
/// When a link is unknown, `entity_type` / `entity_id` (with `group_id`
/// for group records) are used instead.
String? notificationRoute(NotificationDto notification) {
  final String? link = notification.deepLink;
  final String? fromLink = link == null ? null : appRouteForDeepLink(link);
  return fromLink ??
      routeForEntity(
        notification.entityType,
        notification.entityId,
        groupId: notification.groupId,
      );
}

/// The app route for a web deep link, or null for links the app has no
/// screen for. Query values and the fragment (invitation tokens) are kept
/// where the app route uses them. Only app paths are accepted: links with
/// a scheme or host are ignored.
String? appRouteForDeepLink(String link) {
  final Uri? uri = Uri.tryParse(link.trim());
  if (uri == null ||
      uri.hasScheme ||
      uri.hasAuthority ||
      !uri.path.startsWith('/')) {
    return null;
  }
  final List<String> s = <String>[
    for (final String part in uri.pathSegments)
      if (part.isNotEmpty) part,
  ];
  if (s.isEmpty) {
    return null;
  }
  final Map<String, String> q = uri.queryParameters;
  String? at(int index) => s.length > index ? s[index] : null;
  final String? first = at(1);
  switch (s.first) {
    case 'planning':
      final String? record = at(2);
      return switch ((first, record)) {
        ('bills', final String r) => AppRoutes.billDetail(r),
        ('bills', null) => AppRoutes.bills,
        ('recurring', final String r) => AppRoutes.recurringDetail(r),
        ('recurring', null) => AppRoutes.recurring,
        ('subscriptions', final String r) => AppRoutes.subscriptionDetail(r),
        ('subscriptions', null) => AppRoutes.subscriptions,
        ('goals', final String r) => AppRoutes.goalDetail(r),
        ('goals', null) => AppRoutes.goals,
        ('budgets', final String r) => AppRoutes.budgetDetail(r),
        ('budgets', null) => AppRoutes.budgets,
        ('calendar', _) => AppRoutes.calendar,
        _ => null,
      };
    case 'groups':
      if (first == null) {
        return AppRoutes.groups;
      }
      if (first == 'join') {
        return _withFragment(AppRoutes.joinGroup, uri);
      }
      if (first == 'new') {
        return AppRoutes.newGroup;
      }
      final String groupId = first;
      return switch ((at(2), at(3))) {
        (null, _) => AppRoutes.groupDetail(groupId),
        ('settings', _) => AppRoutes.groupSettings(groupId),
        ('activity', _) => AppRoutes.groupActivity(groupId),
        ('balances', _) => AppRoutes.groupBalances(groupId),
        ('reports', _) => AppRoutes.groupReports(groupId),
        ('expenses', null) => AppRoutes.groupExpenses(groupId),
        ('expenses', 'new') => AppRoutes.newGroupExpense(groupId),
        ('expenses', final String e) => AppRoutes.groupExpenseDetail(
          groupId,
          e,
        ),
        ('settlements', null) => AppRoutes.groupSettlements(groupId),
        ('settlements', final String st) => AppRoutes.groupSettlementDetail(
          groupId,
          st,
        ),
        ('recurring', null) => AppRoutes.groupRecurring(groupId),
        ('recurring', final String r) => AppRoutes.groupRecurringDetail(
          groupId,
          r,
        ),
        ('kitties', null) => AppRoutes.groupKitties(groupId),
        ('kitties', 'new') => AppRoutes.newGroupKitty(groupId),
        ('kitties', final String k) => AppRoutes.groupKitty(groupId, k),
        ('splitwise-import', null) => AppRoutes.groupSplitwiseImport(groupId),
        ('splitwise-import', 'new') => AppRoutes.newGroupSplitwiseImport(
          groupId,
        ),
        ('splitwise-import', final String b) =>
          AppRoutes.groupSplitwiseImportBatch(groupId, b),
        _ => AppRoutes.groupDetail(groupId),
      };
    case 'communities':
      if (first == null) {
        return AppRoutes.communities;
      }
      if (first == 'join') {
        return _withFragment(AppRoutes.joinCommunity, uri);
      }
      if (first == 'new') {
        return AppRoutes.newCommunity;
      }
      return switch (at(2)) {
        'settings' => AppRoutes.communitySettings(first),
        'moderation' => AppRoutes.communityModeration(first),
        'members' => AppRoutes.communityMembers(first),
        _ => AppRoutes.communityPage(first),
      };
    case 'posts':
      return first == null
          ? AppRoutes.communities
          : AppRoutes.postDetail(first);
    case 'challenges':
      return first == null
          ? AppRoutes.challenges
          : AppRoutes.challengeDetail(first);
    case 'settings':
      final String? export = q['export'];
      return switch (first) {
        'moderation' => AppRoutes.myModeration,
        'privacy' when export != null && export.isNotEmpty =>
          AppRoutes.privacyExport(export),
        'privacy' => AppRoutes.privacy,
        'notifications' => AppRoutes.notificationSettings,
        'integrations' => AppRoutes.integrations,
        'security' => AppRoutes.security,
        'limits' => AppRoutes.limits,
        'exchange-rates' => AppRoutes.exchangeRates,
        _ => AppRoutes.profile,
      };
    case 'help':
      final String? requestId = first == 'requests' ? at(2) : null;
      return requestId == null
          ? AppRoutes.help
          : AppRoutes.supportRequestDetail(requestId);
    case 'reports':
      return switch (first) {
        null => AppRoutes.reports,
        'schedules' => AppRoutes.reportSchedules,
        final String r => AppRoutes.reportDetail(r),
      };
    case 'insights':
      return switch (first) {
        null => AppRoutes.insights,
        'mutes' => AppRoutes.insightMutes,
        final String i => AppRoutes.insightDetail(i),
      };
    case 'friends':
      final String? tab = q['tab'];
      return tab == null || tab.isEmpty
          ? AppRoutes.friends
          : AppRoutes.friendsTab(tab);
    case 'budgets':
      return first == null ? AppRoutes.budgets : AppRoutes.budgetDetail(first);
    case 'goals':
      return first == null ? AppRoutes.goals : AppRoutes.goalDetail(first);
    case 'bills':
      return first == null ? AppRoutes.bills : AppRoutes.billDetail(first);
    case 'recurring':
      return first == null
          ? AppRoutes.recurring
          : AppRoutes.recurringDetail(first);
    case 'subscriptions':
      return first == null
          ? AppRoutes.subscriptions
          : AppRoutes.subscriptionDetail(first);
    case 'transactions':
      if (first == null) {
        return AppRoutes.transactions;
      }
      if (first == 'transfers') {
        final String? transferId = at(2);
        return transferId == null
            ? AppRoutes.transactions
            : AppRoutes.transferDetail(transferId);
      }
      return AppRoutes.transactionDetail(first);
    case 'accounts':
      if (first == null) {
        return AppRoutes.accounts;
      }
      return switch (at(2)) {
        'cash' when at(3) == 'count' => AppRoutes.cashCount(first),
        'cash' when at(3) == 'counts' && at(4) != null =>
          AppRoutes.cashCountDetail(first, at(4)!),
        'cash' => AppRoutes.cashDrawer(first),
        _ => AppRoutes.accountDetail(first),
      };
    case 'receipts':
      return first == null
          ? AppRoutes.receipts
          : AppRoutes.receiptDetail(first);
    case 'imports':
      return first == null ? AppRoutes.imports : AppRoutes.importDetail(first);
    case 'merchants':
      return first == null
          ? AppRoutes.merchants
          : AppRoutes.merchantDetail(first);
    case 'categories':
      return AppRoutes.categories;
    case 'notifications':
      return first == 'settings'
          ? AppRoutes.notificationSettings
          : AppRoutes.notifications;
    case 'integrations':
      return AppRoutes.integrations;
    case 'search':
      return AppRoutes.search;
    case 'think-twice':
      // `/think-twice/items/{id}[/decide]`, `/think-twice/buddy/{id}`.
      final String? record = at(2);
      return switch ((first, record, at(3))) {
        ('items', final String id, 'decide') => AppRoutes.thinkTwiceDecide(id),
        ('items', final String id, _) => AppRoutes.thinkTwiceItem(id),
        ('buddy', final String id, _) => AppRoutes.thinkTwiceBuddyRequest(id),
        ('buddy', null, _) => AppRoutes.thinkTwiceBuddyInbox,
        ('stats', _, _) => AppRoutes.thinkTwiceStats,
        ('settings', _, _) => AppRoutes.thinkTwiceSettings,
        _ => AppRoutes.thinkTwice,
      };
    case 'lend-borrow':
      // `/lend-borrow/ious/{id}`, `/lend-borrow/items/{id}`.
      final String? record = at(2);
      return switch ((first, record)) {
        ('ious', final String id) => AppRoutes.lendBorrowIou(id),
        ('items', final String id) => AppRoutes.lendBorrowItem(id),
        ('items', null) => AppRoutes.lendBorrowTab('things'),
        _ => AppRoutes.lendBorrow,
      };
    case 'gifts':
      // `/gifts/events/{id}`, `/gifts/seasons/{id}`, `/gifts?register=`,
      // `/gifts/invitations` (an invitation to co-edit) and
      // `/gifts/settings` (the owner: an invitation was answered).
      final String? record = at(2);
      final String? register = q['register'];
      return switch ((first, record)) {
        ('events', final String id) => AppRoutes.giftEvent(id),
        ('seasons', final String id) => AppRoutes.giftSeason(id),
        ('families', final String id) => AppRoutes.giftFamily(id),
        ('invitations', _) => AppRoutes.giftInvitations,
        ('settings', _) => AppRoutes.giftSettings,
        _ when register != null && register.isNotEmpty =>
          AppRoutes.giftsRegister(register),
        _ => AppRoutes.gifts,
      };
    case 'money-map':
      // `/money-map` (owner) and `/money-map/trusted` (contacts), category
      // `money_map`.
      return switch (first) {
        'trusted' => AppRoutes.moneyMapTrusted,
        'access-log' => AppRoutes.moneyMapAccessLog,
        'release-settings' => AppRoutes.moneyMapReleaseSettings,
        'snapshots' when at(2) != null => AppRoutes.moneyMapSnapshot(at(2)!),
        _ => AppRoutes.moneyMap,
      };
    case 'automation':
      // `/automation/suggestions` (a rule proposed a group expense) and
      // `/automation/runs/{id}` (apply-to-past finished), category
      // `automation`; `automation_flagged` links to `/transactions/{id}`.
      return switch ((first, at(2))) {
        ('suggestions', _) => AppRoutes.automationSuggestions,
        ('runs', final String id) => AppRoutes.automationRun(id),
        ('new', _) => AppRoutes.newAutomationRule,
        (null, _) || ('runs', null) => AppRoutes.automationRules,
        (final String id, 'apply') => AppRoutes.automationApply(id),
        (final String id, _) => AppRoutes.automationRule(id),
      };
    case 'loans':
      // `/loans/{id}` (notification category `loans`) and `/loans/planner`.
      return switch (first) {
        null => AppRoutes.loans,
        'planner' => AppRoutes.loansPlanner,
        'new' => AppRoutes.loansNew,
        final String id => AppRoutes.loan(id),
      };
    case 'cards':
      // `/cards/{id}` (notification category `cards`: card_due_soon,
      // card_statement_ready, card_overdue).
      return switch (first) {
        null => AppRoutes.creditCards,
        final String id => AppRoutes.creditCard(id),
      };
    case 'shopping':
      // `/shopping/{id}` (notification categories `shopping`: a list was
      // shared with you, and `shopping_changes`: a shared list changed).
      return first == null ? AppRoutes.shopping : AppRoutes.shoppingList(first);
    case 'health':
      // `/health` (notification category `health_check`: monthly_ready),
      // `/health/settings` and `/health/measures/{key}`.
      return switch ((first, at(2))) {
        ('settings', _) => AppRoutes.healthCheckSettings,
        ('measures', final String key) => AppRoutes.healthMeasure(key),
        _ => AppRoutes.healthCheck,
      };
    case 'analytics':
      // The health check's income and spending inputs.
      return AppRoutes.analytics;
    case 'insurance':
      // `/insurance/policies/{id}` (notification category `insurance`:
      // premium_due_30, premium_due_7, premium_due_1, premium_in_grace,
      // policy_ends_30) and `/insurance`.
      final String? record = at(2);
      return switch ((first, record)) {
        ('policies', final String id) => AppRoutes.insurancePolicy(id),
        ('new', _) => AppRoutes.insuranceNew,
        _ => AppRoutes.insurance,
      };
    case 'review':
      // `/review` (notification category `weekly_review`: review_ready),
      // `/review/history` and `/review/{id}`.
      return switch (first) {
        null => AppRoutes.weeklyReview,
        'history' => AppRoutes.weeklyReviewHistory,
        final String id => AppRoutes.weeklyReviewRecord(id),
      };
    case 'forecast':
      // `/forecast` (notification category `forecast`: low_balance; the
      // calendar's low_balance rows) and `/forecast/planned`
      // (planned_item_overdue).
      return switch (first) {
        'planned' => AppRoutes.forecastPlanned,
        'settings' => AppRoutes.forecastSettings,
        _ => AppRoutes.forecast,
      };
    case 'investments':
      // `/investments/holdings/{id}` (notification category `investments`:
      // maturity_30, maturity_7) and `/investments` (value_update).
      final String? record = at(2);
      return switch ((first, record)) {
        ('holdings', final String id) => AppRoutes.holding(id),
        ('new', _) => AppRoutes.investmentsNew,
        _ => AppRoutes.investments,
      };
    case 'net-worth':
      return AppRoutes.netWorth;
    case 'claims':
      // `/claims/{id}` (notification category `claims`).
      return switch (first) {
        null => AppRoutes.claims,
        'new' => AppRoutes.claimsNew,
        final String id => AppRoutes.claim(id),
      };
    case 'tax-saver':
      // `/tax-saver` (notification category `tax_saver`: the December and
      // January proofs reminder), `/tax-saver/entries/{id}` and
      // `/tax-saver/years/{year}`.
      final int? year = int.tryParse(at(2) ?? '');
      return switch ((first, at(2))) {
        ('entries', final String id) => AppRoutes.taxSaverEntry(id),
        ('years', _) when year != null => AppRoutes.taxSaverYear(year),
        _ => AppRoutes.taxSaver,
      };
    case 'year-in-review':
      // `/year-in-review/{period}` (notification category `year_in_review`:
      // year_review_ready and month_review_ready); periods are `2025`,
      // `FY2025` or `2025-10`.
      return switch (first) {
        final String period
            when RegExp(r'^(\d{4}|FY\d{4}|\d{4}-(0[1-9]|1[0-2]))$')
                .hasMatch(period) =>
          AppRoutes.yearInReviewRecap(period),
        _ => AppRoutes.yearInReview,
      };
    case 'things-i-own':
      // `/things-i-own/items/{id}` (notification category `ownership`).
      final String? record = at(2);
      return switch ((first, record)) {
        ('items', final String id) => AppRoutes.ownedItem(id),
        ('inventory', _) => AppRoutes.thingsIOwnInventory,
        ('settings', _) => AppRoutes.thingsIOwnSettings,
        _ => AppRoutes.thingsIOwn,
      };
    case 'home':
      return AppRoutes.home;
    default:
      return null;
  }
}

/// The app route for a notification's record when its link is unknown.
String? routeForEntity(
  String? entityType,
  String? entityId, {
  String? groupId,
}) {
  if (entityType == null) {
    return null;
  }
  final String? id = entityId == null || entityId.isEmpty ? null : entityId;
  return switch (entityType) {
    'bill' when id != null => AppRoutes.billDetail(id),
    'recurring_rule' when id != null => AppRoutes.recurringDetail(id),
    'subscription' when id != null => AppRoutes.subscriptionDetail(id),
    'subscription_detection' => AppRoutes.subscriptionDetections,
    'goal' when id != null => AppRoutes.goalDetail(id),
    'wishlist_item' when id != null => AppRoutes.thinkTwiceItem(id),
    'wishlist_buddy_request' when id != null =>
      AppRoutes.thinkTwiceBuddyRequest(id),
    'goal_contribution' => AppRoutes.goals,
    'iou' when id != null => AppRoutes.lendBorrowIou(id),
    'item_loan' when id != null => AppRoutes.lendBorrowItem(id),
    'owned_item' when id != null => AppRoutes.ownedItem(id),
    'loan' when id != null => AppRoutes.loan(id),
    'credit_card' when id != null => AppRoutes.creditCard(id),
    'reimbursement_claim' when id != null => AppRoutes.claim(id),
    'investment_holding' when id != null => AppRoutes.holding(id),
    'investments' => AppRoutes.investments,
    'forecast_planned_item' => AppRoutes.forecastPlanned,
    'insurance_policy' when id != null => AppRoutes.insurancePolicy(id),
    'health_check_snapshot' => AppRoutes.healthCheck,
    'weekly_review' => AppRoutes.weeklyReview,
    'shopping_list' when id != null => AppRoutes.shoppingList(id),
    'gift_event' when id != null => AppRoutes.giftEvent(id),
    'gift_season' when id != null => AppRoutes.giftSeason(id),
    'gift_register' when id != null => AppRoutes.giftsRegister(id),
    'gift_register_invitation' => AppRoutes.giftInvitations,
    'budget' when id != null => AppRoutes.budgetDetail(id),
    'transaction' when id != null => AppRoutes.transactionDetail(id),
    'transfer' when id != null => AppRoutes.transferDetail(id),
    'account' when id != null => AppRoutes.accountDetail(id),
    'receipt' when id != null => AppRoutes.receiptDetail(id),
    'import_batch' when id != null => AppRoutes.importDetail(id),
    'merchant' when id != null => AppRoutes.merchantDetail(id),
    'category' => AppRoutes.categories,
    'group' when id != null => AppRoutes.groupDetail(id),
    'group_member' || 'group_invitation' || 'group_join_request'
        when groupId != null =>
      AppRoutes.groupSettings(groupId),
    'group_expense' when groupId != null && id != null =>
      AppRoutes.groupExpenseDetail(groupId, id),
    'settlement' when groupId != null && id != null =>
      AppRoutes.groupSettlementDetail(groupId, id),
    'group_recurring_expense' when groupId != null && id != null =>
      AppRoutes.groupRecurringDetail(groupId, id),
    'kitty' when groupId != null && id != null => AppRoutes.groupKitty(
      groupId,
      id,
    ),
    'splitwise_import' when groupId != null && id != null =>
      AppRoutes.groupSplitwiseImportBatch(groupId, id),
    'splitwise_import' when groupId != null => AppRoutes.groupSplitwiseImport(
      groupId,
    ),
    'community' when id != null => AppRoutes.communityPage(id),
    'community_post' when id != null => AppRoutes.postDetail(id),
    'community_member' ||
    'community_invitation' ||
    'community_report' => AppRoutes.communities,
    'challenge' when id != null => AppRoutes.challengeDetail(id),
    'moderation_action' || 'moderation_appeal' => AppRoutes.myModeration,
    'friend_request' => AppRoutes.friendsTab('requests'),
    'connection' || 'user_block' => AppRoutes.friends,
    'support_request' when id != null => AppRoutes.supportRequestDetail(id),
    'data_export' when id != null => AppRoutes.privacyExport(id),
    'data_export' => AppRoutes.privacy,
    'consent' || 'profile' || 'preferences' => AppRoutes.profile,
    'report' when id != null => AppRoutes.reportDetail(id),
    'report' || 'scheduled_report' => AppRoutes.reports,
    'insight' when id != null => AppRoutes.insightDetail(id),
    'integration_connection' => AppRoutes.integrations,
    'fx_rate' => AppRoutes.exchangeRates,
    'automation_run' when id != null => AppRoutes.automationRun(id),
    'automation_suggestion' => AppRoutes.automationSuggestions,
    'automation_rule' when id != null => AppRoutes.automationRule(id),
    'account_reconciliation' || 'reconciliation_match' => AppRoutes.accounts,
    _ => null,
  };
}

String _withFragment(String route, Uri uri) =>
    uri.hasFragment && uri.fragment.isNotEmpty
    ? '$route#${uri.fragment}'
    : route;
