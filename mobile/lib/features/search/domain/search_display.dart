import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/accounts/domain/account_types.dart';
import 'package:montra_mobile/features/budgets/domain/budget_display.dart';
import 'package:montra_mobile/features/goals/domain/goal_display.dart';
import 'package:montra_mobile/features/labels/domain/organize_display.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';

/// A section of the search results (also a `scope` value).
enum SearchSection {
  /// Transactions.
  transactions('transactions', Icons.receipt_long_outlined),

  /// Merchants.
  merchants('merchants', Icons.storefront_outlined),

  /// Accounts.
  accounts('accounts', Icons.account_balance_wallet_outlined),

  /// Categories.
  categories('categories', Icons.category_outlined),

  /// Budgets.
  budgets('budgets', Icons.pie_chart_outline),

  /// Goals.
  goals('goals', Icons.flag_outlined),

  /// Bills.
  bills('bills', Icons.receipt_outlined),

  /// Subscriptions.
  subscriptions('subscriptions', Icons.autorenew),

  /// Recurring payments.
  recurringRules('recurring_rules', Icons.event_repeat),

  /// Think Twice items (not removed), by name or shop.
  wishlistItems('wishlist_items', Icons.hourglass_top_outlined),

  /// Lend & Borrow IOUs, by the other person's name.
  ious('ious', Icons.handshake_outlined),

  /// Gift Register family cards (name, city or a member's name).
  giftFamilies('gift_families', Icons.family_restroom),

  /// Gift Register events (title or host family).
  giftEvents('gift_events', Icons.redeem_outlined),

  /// Things I Own items (name, model or serial number).
  ownedItems('owned_items', Icons.inventory_2_outlined),

  /// My Price Book tracked products (name or group).
  trackedProducts('tracked_products', Icons.sell_outlined),

  /// Loans (lender label).
  loans('loans', Icons.account_balance_outlined),

  /// Reimbursement claims (title, payer or reference).
  claims('claims', Icons.receipt_long_outlined),

  /// Investments holdings (label or institution).
  holdings('holdings', Icons.show_chart),

  /// Credit Card Manager cards (by label).
  cards('cards', Icons.credit_card_outlined),

  /// Tax Saver entries (description), with their financial year.
  taxEntries('tax_entries', Icons.receipt_long_outlined),

  /// Insurance Tracker policies (label or insurer label, never a number).
  policies('policies', Icons.shield_outlined),

  /// Groups.
  groups('groups', Icons.group_outlined),

  /// Community posts.
  posts('posts', Icons.forum_outlined),

  /// People (exact usernames only).
  users('users', Icons.person_search_outlined);

  const SearchSection(this.wire, this.icon);

  /// The `scope` value.
  final String wire;

  /// Decorative icon.
  final IconData icon;
}

/// Name of a section.
String searchSectionLabel(AppLocalizations l10n, SearchSection s) =>
    switch (s) {
      SearchSection.transactions => l10n.searchSectionTransactions,
      SearchSection.merchants => l10n.searchSectionMerchants,
      SearchSection.accounts => l10n.searchSectionAccounts,
      SearchSection.categories => l10n.searchSectionCategories,
      SearchSection.budgets => l10n.searchSectionBudgets,
      SearchSection.goals => l10n.searchSectionGoals,
      SearchSection.bills => l10n.searchSectionBills,
      SearchSection.subscriptions => l10n.searchSectionSubscriptions,
      SearchSection.recurringRules => l10n.searchSectionRecurring,
      SearchSection.wishlistItems => l10n.searchSectionWishlist,
      SearchSection.ious => l10n.searchSectionIous,
      SearchSection.giftFamilies => l10n.searchSectionGiftFamilies,
      SearchSection.giftEvents => l10n.searchSectionGiftEvents,
      SearchSection.ownedItems => l10n.searchSectionOwnedItems,
      SearchSection.trackedProducts => l10n.searchSectionTrackedProducts,
      SearchSection.loans => l10n.searchSectionLoans,
      SearchSection.claims => l10n.searchSectionClaims,
      SearchSection.holdings => l10n.searchSectionHoldings,
      SearchSection.cards => l10n.searchSectionCards,
      SearchSection.taxEntries => l10n.searchSectionTaxEntries,
      SearchSection.policies => l10n.searchSectionPolicies,
      SearchSection.groups => l10n.searchSectionGroups,
      SearchSection.posts => l10n.searchSectionPosts,
      SearchSection.users => l10n.searchSectionPeople,
    };

/// Name of a scope value (`all` or a section), for recent searches.
String searchScopeLabel(AppLocalizations l10n, String scope) {
  for (final SearchSection s in SearchSection.values) {
    if (s.wire == scope) {
      return searchSectionLabel(l10n, s);
    }
  }
  return l10n.searchScopeAll;
}

/// Name of a sort order.
String searchSortLabel(AppLocalizations l10n, String sort) => switch (sort) {
  'name' => l10n.searchSortName,
  'recent' => l10n.searchSortRecent,
  _ => l10n.searchSortRelevance,
};

/// The named hits of [section] in [results] (empty for transactions,
/// posts and people, which have their own shapes).
List<NamedHit> namedHits(Results results, SearchSection section) =>
    switch (section) {
      SearchSection.merchants => results.merchants,
      SearchSection.accounts => results.accounts,
      SearchSection.categories => results.categories,
      SearchSection.budgets => results.budgets,
      SearchSection.goals => results.goals,
      SearchSection.bills => results.bills,
      SearchSection.subscriptions => results.subscriptions,
      SearchSection.recurringRules => results.recurringRules,
      SearchSection.wishlistItems => results.wishlistItems,
      SearchSection.giftFamilies => results.giftFamilies,
      SearchSection.giftEvents => results.giftEvents,
      SearchSection.groups => results.groups,
      _ => const <NamedHit>[],
    };

/// How many hits [section] has.
int hitCount(Results results, SearchSection section) => switch (section) {
  SearchSection.transactions => results.transactions.length,
  SearchSection.posts => results.posts.length,
  SearchSection.users => results.users.length,
  SearchSection.ious => results.ious.length,
  SearchSection.ownedItems => results.ownedItems.length,
  SearchSection.trackedProducts => results.trackedProducts.length,
  SearchSection.loans => results.loans.length,
  SearchSection.claims => results.claims.length,
  SearchSection.holdings => results.holdings.length,
  SearchSection.cards => results.cards.length,
  SearchSection.taxEntries => results.taxEntries.length,
  SearchSection.policies => results.policies.length,
  _ => namedHits(results, section).length,
};

/// Whether nothing was found.
bool isEmptyResult(Results results) =>
    SearchSection.values.every((SearchSection s) => hitCount(results, s) == 0);

/// The `kind` of a named hit in words (account type, category kind, goal
/// status, budget type, bill/subscription status, recurring kind or group
/// type), or null when there is none.
String? namedHitKind(AppLocalizations l10n, SearchSection s, String? kind) {
  if (kind == null || kind.isEmpty) {
    return null;
  }
  return switch (s) {
    SearchSection.accounts => accountTypeLabel(
      l10n,
      AccountInputAccountType.fromJson(kind),
    ),
    SearchSection.categories => categoryKindLabel(
      l10n,
      CategoryDtoKind.fromJson(kind),
    ),
    SearchSection.goals => goalStatusLabel(l10n, GoalDtoStatus.fromJson(kind)),
    SearchSection.budgets => budgetTypeLabel(
      l10n,
      BudgetInputBudgetType.fromJson(kind),
    ),
    SearchSection.bills ||
    SearchSection.subscriptions => statusWord(l10n, kind),
    SearchSection.recurringRules => switch (kind) {
      'expense' => l10n.searchKindExpense,
      'income' => l10n.searchKindIncome,
      'transfer' => l10n.searchKindTransfer,
      _ => kind.replaceAll('_', ' '),
    },
    // A Think Twice item's kind is its status.
    SearchSection.wishlistItems => switch (kind) {
      'waiting' => l10n.ttStatusWaiting,
      'ready_to_decide' => l10n.ttStatusReady,
      'bought' => l10n.ttStatusBought,
      'skipped' => l10n.ttStatusSkipped,
      'reviewed' => l10n.ttStatusReviewed,
      _ => kind.replaceAll('_', ' '),
    },
    // An IOU's kind is its status.
    SearchSection.ious => switch (kind) {
      'draft' => l10n.lbStatusDraft,
      'pending_confirmation' => l10n.lbStatusPending,
      'open' => l10n.lbStatusOpen,
      'settled' => l10n.lbStatusSettled,
      'declined' => l10n.lbStatusDeclined,
      'forgiven' => l10n.lbStatusForgiven,
      _ => kind.replaceAll('_', ' '),
    },
    // A gift family's kind is its relation; a gift event's its type.
    SearchSection.giftFamilies => switch (kind) {
      'close_family' => l10n.giftRelationCloseFamily,
      'relative' => l10n.giftRelationRelative,
      'friend' => l10n.giftRelationFriend,
      'colleague' => l10n.giftRelationColleague,
      'neighbour' => l10n.giftRelationNeighbour,
      _ => l10n.giftRelationOther,
    },
    SearchSection.giftEvents => switch (kind) {
      'wedding' => l10n.giftTypeWedding,
      'engagement' => l10n.giftTypeEngagement,
      'housewarming' => l10n.giftTypeHousewarming,
      'birthday' => l10n.giftTypeBirthday,
      'festival' => l10n.giftTypeFestival,
      'naming_ceremony' => l10n.giftTypeNamingCeremony,
      'condolence' => l10n.giftTypeCondolence,
      _ => l10n.giftTypeOther,
    },
    SearchSection.groups => switch (kind) {
      'household' => l10n.searchGroupHousehold,
      'roommates' => l10n.searchGroupRoommates,
      'trip' => l10n.searchGroupTrip,
      'event' => l10n.searchGroupEvent,
      'friends' => l10n.searchGroupFriends,
      'custom' => l10n.searchGroupCustom,
      _ => kind.replaceAll('_', ' '),
    },
    _ => kind.replaceAll('_', ' '),
  };
}

/// The other person of an IOU hit in words: the API sends a code, never
/// display text, for a deleted member or a name the caller may not see.
String iouHitName(AppLocalizations l10n, IouHit hit) => switch (hit.partyKind) {
  IouHitPartyKind.named => hit.name ?? l10n.lbMontraMember,
  IouHitPartyKind.deleted => l10n.lbDeletedMember,
  _ => l10n.lbMontraMember,
};

/// An owned item hit's second line: its model and, unless it is owned, its
/// status.
String ownedItemHitSubtitle(AppLocalizations l10n, OwnedItemHit hit) =>
    <String>[
      ?hit.model,
      if (hit.status != OwnedItemHitStatus.owned)
        switch (hit.status) {
          OwnedItemHitStatus.lent => l10n.tioStatusLent,
          OwnedItemHitStatus.inRepair => l10n.tioStatusInRepair,
          OwnedItemHitStatus.sold => l10n.tioStatusSold,
          OwnedItemHitStatus.givenAway => l10n.tioStatusGivenAway,
          OwnedItemHitStatus.discarded => l10n.tioStatusDiscarded,
          OwnedItemHitStatus.lost => l10n.tioStatusLost,
          OwnedItemHitStatus.stolen => l10n.tioStatusStolen,
          _ => l10n.tioStatusUnknown,
        },
    ].join(' · ');

/// A loan hit's second line: its type and, unless it is active, its state.
String loanHitSubtitle(AppLocalizations l10n, LoanHit hit) => <String>[
  loanTypeLabel(l10n, hit.loanType.json),
  if (hit.state != LoanHitState.active) loanStateLabel(l10n, hit.state.json).$1,
].join(' · ');

/// Where a named hit opens.
String namedHitRoute(SearchSection s, NamedHit hit) => switch (s) {
  SearchSection.merchants => AppRoutes.merchantDetail(hit.id),
  SearchSection.accounts => AppRoutes.accountDetail(hit.id),
  SearchSection.categories => Uri(
    path: AppRoutes.transactions,
    queryParameters: <String, String>{'category_id': hit.id},
  ).toString(),
  SearchSection.budgets => AppRoutes.budgetDetail(hit.id),
  SearchSection.goals => AppRoutes.goalDetail(hit.id),
  SearchSection.bills => AppRoutes.billDetail(hit.id),
  SearchSection.subscriptions => AppRoutes.subscriptionDetail(hit.id),
  SearchSection.recurringRules => AppRoutes.recurringDetail(hit.id),
  SearchSection.wishlistItems => AppRoutes.thinkTwiceItem(hit.id),
  SearchSection.ious => AppRoutes.lendBorrowIou(hit.id),
  SearchSection.giftFamilies => AppRoutes.giftFamily(hit.id),
  SearchSection.giftEvents => AppRoutes.giftEvent(hit.id),
  SearchSection.groups => AppRoutes.groupDetail(hit.id),
  _ => AppRoutes.search,
};
