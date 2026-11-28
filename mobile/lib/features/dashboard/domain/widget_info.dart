import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';

/// The Home widgets this app version can draw, by their wire key, in the
/// server's default order (`backend/internal/analytics/dashboard.go`).
///
/// The same keys as the generated `WidgetDtoKey` (a test keeps them
/// in step). The layout is kept as wire keys ([DashboardWidget.key]) rather
/// than that enum: a key from a newer server would decode as
/// `unrecognized` and lose its name, so saving the layout could not send it
/// back. Such keys are not drawn, and are saved back unchanged.
enum DashboardWidgetKind {
  /// Tracked balances per currency.
  balances('balances'),

  /// Income, spending and net cash flow.
  cashFlow('cash_flow'),

  /// Active budget alerts, with dismiss and snooze
  /// (`GET /dashboard/planning`).
  alerts('alerts'),

  /// Fullest budgets (`GET /dashboard/planning`).
  budgets('budgets'),

  /// Overdue and upcoming bills, recurring payments, renewals and goal
  /// dates (`GET /dashboard/planning`).
  upcoming('upcoming'),

  /// Subscription renewals and trial ends in the next 30 days
  /// (`GET /dashboard/planning`).
  renewals('renewals'),

  /// Income vs spending chart.
  incomeVsExpense('income_vs_expense'),

  /// Cash-flow trend chart.
  cashFlowTrend('cash_flow_trend'),

  /// Spending by category.
  categoryBreakdown('category_breakdown'),

  /// Top merchants.
  topMerchants('top_merchants'),

  /// Recurring commitments as monthly amounts per kind and currency
  /// (`GET /dashboard/planning`).
  recurring('recurring'),

  /// Nearest goals (`GET /dashboard/planning`).
  goals('goals'),

  /// Groups with an open balance (`GET /dashboard/planning`).
  groupBalances('group_balances'),

  /// Latest transactions.
  recentTransactions('recent_transactions'),

  /// What the figures are based on.
  dataCoverage('data_coverage'),

  /// Think Twice: items ready to decide and money kept this month
  /// (`GET /think-twice/summary`).
  thinkTwice('think_twice'),

  /// Cash Drawer: cash accounts, when they were last counted and their
  /// envelopes (`GET /cash-drawer`).
  cashDrawer('cash_drawer'),

  /// Lend & Borrow: owed to me, I owe and the next promise date
  /// (`GET /lend-borrow/summary`).
  lendBorrow('lend_borrow'),

  /// Gift Register: upcoming gift events with planned amounts
  /// (`GET /gift-register/upcoming`).
  giftEvents('gift_events'),

  /// Things I Own: return windows, warranties and cover ending soon and
  /// services due (`GET /owned-items/summary`).
  ownership('ownership'),

  /// Kitty: the user's open kitties with cash on hand and their position
  /// (`GET /kitties`). Kept last, as in the contract (after `ownership`).
  kitty('kitty'),

  /// Reimbursement Claims: what employers owe per currency, open claims
  /// and the oldest wait (`GET /claims/summary`).
  claims('claims'),

  /// Loans & EMI Planner: what the schedules say is owed and the monthly
  /// EMIs per currency, the next EMI and the debt-free date
  /// (`GET /loans/summary`).
  loans('loans'),

  /// Investments & Net Worth: today's net worth per currency (accounts,
  /// holdings not counted in an account, recorded loans and claims;
  /// `GET /net-worth`).
  netWorth('net_worth'),

  /// Credit Card Manager: outstanding, limits and utilization per
  /// currency, the soonest due date and cards overdue, due soon, waiting
  /// for a statement or missing their cycle days (`GET /cards/summary`).
  cards('cards'),

  /// Tax Saver Tracker: the current financial year's categories against
  /// their limits and sources to confirm (`GET /tax-saver/summary`; drawn
  /// only in January–March or when pinned).
  taxSaver('tax_saver'),

  /// Insurance Tracker: premiums coming up (each open policy's next
  /// premium due within 30 days or already past due;
  /// `GET /insurance/summary`).
  insurance('insurance'),

  /// Cash-flow Forecast: safe to spend per currency until the next income
  /// and low days ahead (`GET /forecast/safe-to-spend`).
  safeToSpend('safe_to_spend'),

  /// Money Health Check: x of y measures in the good band and the ones in
  /// the attention band (`GET /health-check/summary`; no score).
  healthCheck('health_check'),

  /// Weekly Review: this week's open task count and the weeks finished in
  /// a row (`GET /weekly-review/summary`; counts only).
  weeklyReview('weekly_review');

  const DashboardWidgetKind(this.key);

  /// The wire key.
  final String key;

  /// The kind for wire [key], or null when this version does not know it.
  static DashboardWidgetKind? of(String key) {
    for (final DashboardWidgetKind kind in values) {
      if (kind.key == key) {
        return kind;
      }
    }
    return null;
  }

  /// Whether the widget reads `GET /dashboard/planning` (one request feeds
  /// all of them) instead of the period summary.
  bool get isPlanning =>
      this == alerts ||
      this == budgets ||
      this == upcoming ||
      this == renewals ||
      this == recurring ||
      this == goals ||
      this == groupBalances;
}

/// One entry of the Home layout (`WidgetDTO`), keeping the wire key.
@immutable
class DashboardWidget {
  /// Creates the entry.
  const DashboardWidget({
    required this.key,
    required this.position,
    required this.visible,
    this.settings = const <String, Object?>{},
  });

  /// Decodes one `WidgetDTO`. Throws [FormatException] when a member has
  /// the wrong type (the API client reports it as an invalid response).
  factory DashboardWidget.fromJson(Map<String, Object?> json) {
    final Object? key = json['key'];
    final Object? position = json['position'];
    final Object? visible = json['visible'];
    if (key is! String || position is! int || visible is! bool) {
      throw const FormatException('WidgetDTO has an unexpected shape');
    }
    return DashboardWidget(
      key: key,
      position: position,
      visible: visible,
      settings: json['settings'] ?? const <String, Object?>{},
    );
  }

  /// The wire key (also for widgets this version does not know).
  final String key;

  /// Position saved by the server (0 first).
  final int position;

  /// Whether Home shows it.
  final bool visible;

  /// Widget-specific settings, sent back unchanged.
  final Object? settings;

  /// The kind, or null for a widget from a newer server.
  DashboardWidgetKind? get kind => DashboardWidgetKind.of(key);

  /// A copy with another visibility or position.
  DashboardWidget copyWith({bool? visible, int? position}) => DashboardWidget(
    key: key,
    position: position ?? this.position,
    visible: visible ?? this.visible,
    settings: settings,
  );

  @override
  bool operator ==(Object other) =>
      other is DashboardWidget &&
      other.key == key &&
      other.position == position &&
      other.visible == visible;

  @override
  int get hashCode => Object.hash(key, position, visible);

  @override
  String toString() => 'DashboardWidget($key, $position, $visible)';
}

/// Localized name of a dashboard widget; [kind] is null for keys added by
/// a newer server (not drawn by this app version).
String widgetTitle(AppLocalizations l10n, DashboardWidgetKind? kind) =>
    switch (kind) {
      DashboardWidgetKind.balances => l10n.widgetBalances,
      DashboardWidgetKind.cashFlow => l10n.widgetCashFlow,
      DashboardWidgetKind.alerts => l10n.widgetAlerts,
      DashboardWidgetKind.budgets => l10n.widgetBudgets,
      DashboardWidgetKind.upcoming => l10n.widgetUpcoming,
      DashboardWidgetKind.renewals => l10n.widgetRenewals,
      DashboardWidgetKind.incomeVsExpense => l10n.widgetIncomeVsExpense,
      DashboardWidgetKind.cashFlowTrend => l10n.widgetCashFlowTrend,
      DashboardWidgetKind.categoryBreakdown => l10n.widgetCategoryBreakdown,
      DashboardWidgetKind.topMerchants => l10n.widgetTopMerchants,
      DashboardWidgetKind.recurring => l10n.widgetRecurring,
      DashboardWidgetKind.goals => l10n.widgetGoals,
      DashboardWidgetKind.groupBalances => l10n.widgetGroupBalances,
      DashboardWidgetKind.recentTransactions => l10n.widgetRecentTransactions,
      DashboardWidgetKind.dataCoverage => l10n.widgetDataCoverage,
      DashboardWidgetKind.thinkTwice => l10n.widgetThinkTwice,
      DashboardWidgetKind.cashDrawer => l10n.widgetCashDrawer,
      DashboardWidgetKind.lendBorrow => l10n.widgetLendBorrow,
      DashboardWidgetKind.giftEvents => l10n.widgetGiftEvents,
      DashboardWidgetKind.ownership => l10n.widgetOwnership,
      DashboardWidgetKind.kitty => l10n.widgetKitty,
      DashboardWidgetKind.claims => l10n.widgetClaims,
      DashboardWidgetKind.loans => l10n.widgetLoans,
      DashboardWidgetKind.netWorth => l10n.widgetNetWorth,
      DashboardWidgetKind.cards => l10n.widgetCards,
      DashboardWidgetKind.taxSaver => l10n.widgetTaxSaver,
      DashboardWidgetKind.safeToSpend => l10n.forecastWidgetTitle,
      DashboardWidgetKind.healthCheck => l10n.widgetHealthCheck,
      DashboardWidgetKind.weeklyReview => l10n.wrWidgetTitle,
      DashboardWidgetKind.insurance => l10n.widgetInsurance,
      null => l10n.widgetUnknownTitle,
    };

/// One-line description of a widget for the layout settings.
String widgetDescription(AppLocalizations l10n, DashboardWidgetKind? kind) =>
    switch (kind) {
      DashboardWidgetKind.balances => l10n.widgetBalancesHelp,
      DashboardWidgetKind.cashFlow => l10n.widgetCashFlowHelp,
      DashboardWidgetKind.alerts => l10n.widgetAlertsHelp,
      DashboardWidgetKind.budgets => l10n.widgetBudgetsHelp,
      DashboardWidgetKind.upcoming => l10n.widgetUpcomingHelp,
      DashboardWidgetKind.renewals => l10n.widgetRenewalsHelp,
      DashboardWidgetKind.incomeVsExpense => l10n.widgetIncomeVsExpenseHelp,
      DashboardWidgetKind.cashFlowTrend => l10n.widgetCashFlowTrendHelp,
      DashboardWidgetKind.categoryBreakdown => l10n.widgetCategoryBreakdownHelp,
      DashboardWidgetKind.topMerchants => l10n.widgetTopMerchantsHelp,
      DashboardWidgetKind.recurring => l10n.widgetRecurringHelp,
      DashboardWidgetKind.goals => l10n.widgetGoalsHelp,
      DashboardWidgetKind.groupBalances => l10n.widgetGroupBalancesHelp,
      DashboardWidgetKind.recentTransactions =>
        l10n.widgetRecentTransactionsHelp,
      DashboardWidgetKind.dataCoverage => l10n.widgetDataCoverageHelp,
      DashboardWidgetKind.thinkTwice => l10n.widgetThinkTwiceHelp,
      DashboardWidgetKind.cashDrawer => l10n.widgetCashDrawerHelp,
      DashboardWidgetKind.lendBorrow => l10n.widgetLendBorrowHelp,
      DashboardWidgetKind.giftEvents => l10n.widgetGiftEventsHelp,
      DashboardWidgetKind.ownership => l10n.widgetOwnershipHelp,
      DashboardWidgetKind.kitty => l10n.widgetKittyHelp,
      DashboardWidgetKind.claims => l10n.widgetClaimsHelp,
      DashboardWidgetKind.loans => l10n.widgetLoansHelp,
      DashboardWidgetKind.netWorth => l10n.widgetNetWorthHelp,
      DashboardWidgetKind.cards => l10n.widgetCardsHelp,
      DashboardWidgetKind.taxSaver => l10n.widgetTaxSaverHelp,
      DashboardWidgetKind.safeToSpend => l10n.forecastWidgetHelp,
      DashboardWidgetKind.healthCheck => l10n.widgetHealthCheckHelp,
      DashboardWidgetKind.weeklyReview => l10n.wrWidgetHelp,
      DashboardWidgetKind.insurance => l10n.widgetInsuranceHelp,
      null => l10n.widgetUnknownHelp,
    };

/// Icon of a widget.
IconData widgetIcon(DashboardWidgetKind? kind) => switch (kind) {
  DashboardWidgetKind.balances => Icons.account_balance_wallet_outlined,
  DashboardWidgetKind.cashFlow => Icons.swap_vert,
  DashboardWidgetKind.alerts => Icons.notifications_active_outlined,
  DashboardWidgetKind.budgets => Icons.savings_outlined,
  DashboardWidgetKind.upcoming => Icons.event_outlined,
  DashboardWidgetKind.renewals => Icons.autorenew,
  DashboardWidgetKind.incomeVsExpense => Icons.bar_chart,
  DashboardWidgetKind.cashFlowTrend => Icons.show_chart,
  DashboardWidgetKind.categoryBreakdown => Icons.donut_small_outlined,
  DashboardWidgetKind.topMerchants => Icons.storefront_outlined,
  DashboardWidgetKind.recurring => Icons.event_repeat_outlined,
  DashboardWidgetKind.goals => Icons.flag_outlined,
  DashboardWidgetKind.groupBalances => Icons.groups_outlined,
  DashboardWidgetKind.recentTransactions => Icons.receipt_long_outlined,
  DashboardWidgetKind.dataCoverage => Icons.fact_check_outlined,
  DashboardWidgetKind.thinkTwice => Icons.hourglass_top_outlined,
  DashboardWidgetKind.cashDrawer => Icons.payments_outlined,
  DashboardWidgetKind.lendBorrow => Icons.handshake_outlined,
  DashboardWidgetKind.giftEvents => Icons.redeem_outlined,
  DashboardWidgetKind.ownership => Icons.inventory_2_outlined,
  DashboardWidgetKind.kitty => Icons.savings_outlined,
  DashboardWidgetKind.claims => Icons.receipt_long_outlined,
  DashboardWidgetKind.loans => Icons.account_balance_outlined,
  DashboardWidgetKind.netWorth => Icons.show_chart,
  DashboardWidgetKind.cards => Icons.credit_card_outlined,
  DashboardWidgetKind.taxSaver => Icons.receipt_long_outlined,
  DashboardWidgetKind.safeToSpend => Icons.waterfall_chart,
  DashboardWidgetKind.healthCheck => Icons.monitor_heart_outlined,
  DashboardWidgetKind.weeklyReview => Icons.fact_check_outlined,
  DashboardWidgetKind.insurance => Icons.shield_outlined,
  null => Icons.widgets_outlined,
};
