import type { components } from '@/shared/api/schema';
import type { MessageKey } from '@/shared/i18n/types';

interface WidgetLabel {
  title: MessageKey;
  description: MessageKey;
}

/**
 * Widgets drawn from GET /dashboard/summary (the chosen period and filters),
 * by the API's widget key.
 */
const summaryWidgetLabels = {
  balances: { title: 'dashboard.widget.balances', description: 'dashboard.widget.balancesHelp' },
  cash_flow: { title: 'dashboard.widget.cash_flow', description: 'dashboard.widget.cash_flowHelp' },
  income_vs_expense: {
    title: 'dashboard.widget.income_vs_expense',
    description: 'dashboard.widget.income_vs_expenseHelp',
  },
  cash_flow_trend: {
    title: 'dashboard.widget.cash_flow_trend',
    description: 'dashboard.widget.cash_flow_trendHelp',
  },
  category_breakdown: {
    title: 'dashboard.widget.category_breakdown',
    description: 'dashboard.widget.category_breakdownHelp',
  },
  top_merchants: {
    title: 'dashboard.widget.top_merchants',
    description: 'dashboard.widget.top_merchantsHelp',
  },
  recent_transactions: {
    title: 'dashboard.widget.recent_transactions',
    description: 'dashboard.widget.recent_transactionsHelp',
  },
  data_coverage: {
    title: 'dashboard.widget.data_coverage',
    description: 'dashboard.widget.data_coverageHelp',
  },
} as const satisfies Record<string, WidgetLabel>;

/**
 * Widgets drawn from GET /dashboard/planning (one request for all of them,
 * independent of the period filter).
 */
const planningWidgetLabels = {
  alerts: { title: 'dashboard.widget.alerts', description: 'dashboard.widget.alertsHelp' },
  budgets: { title: 'dashboard.widget.budgets', description: 'dashboard.widget.budgetsHelp' },
  upcoming: { title: 'dashboard.widget.upcoming', description: 'dashboard.widget.upcomingHelp' },
  renewals: { title: 'dashboard.widget.renewals', description: 'dashboard.widget.renewalsHelp' },
  recurring: { title: 'dashboard.widget.recurring', description: 'dashboard.widget.recurringHelp' },
  goals: { title: 'dashboard.widget.goals', description: 'dashboard.widget.goalsHelp' },
  group_balances: {
    title: 'dashboard.widget.group_balances',
    description: 'dashboard.widget.group_balancesHelp',
  },
} as const satisfies Record<string, WidgetLabel>;

/**
 * Widgets that load their own data (feature summaries such as Cash Drawer),
 * independent of the period filter.
 */
const standaloneWidgetLabels = {
  think_twice: {
    title: 'dashboard.widget.think_twice',
    description: 'dashboard.widget.think_twiceHelp',
  },
  cash_drawer: {
    title: 'dashboard.widget.cash_drawer',
    description: 'dashboard.widget.cash_drawerHelp',
  },
  lend_borrow: {
    title: 'dashboard.widget.lend_borrow',
    description: 'dashboard.widget.lend_borrowHelp',
  },
  gift_events: {
    title: 'dashboard.widget.gift_events',
    description: 'dashboard.widget.gift_eventsHelp',
  },
  ownership: {
    title: 'dashboard.widget.ownership',
    description: 'dashboard.widget.ownershipHelp',
  },
  kitty: {
    title: 'dashboard.widget.kitty',
    description: 'dashboard.widget.kittyHelp',
  },
  claims: {
    title: 'dashboard.widget.claims',
    description: 'dashboard.widget.claimsHelp',
  },
  loans: {
    title: 'dashboard.widget.loans',
    description: 'dashboard.widget.loansHelp',
  },
  net_worth: {
    title: 'dashboard.widget.net_worth',
    description: 'dashboard.widget.net_worthHelp',
  },
  cards: {
    title: 'dashboard.widget.cards',
    description: 'dashboard.widget.cardsHelp',
  },
  tax_saver: {
    title: 'dashboard.widget.tax_saver',
    description: 'dashboard.widget.tax_saverHelp',
  },
  insurance: {
    title: 'dashboard.widget.insurance',
    description: 'dashboard.widget.insuranceHelp',
  },
  safe_to_spend: {
    title: 'dashboard.widget.safe_to_spend',
    description: 'dashboard.widget.safe_to_spendHelp',
  },
  health_check: {
    title: 'dashboard.widget.health_check',
    description: 'dashboard.widget.health_checkHelp',
  },
  weekly_review: {
    title: 'dashboard.widget.weekly_review',
    description: 'dashboard.widget.weekly_reviewHelp',
  },
} as const satisfies Record<string, WidgetLabel>;

export type SummaryWidgetKey = keyof typeof summaryWidgetLabels;
export type StandaloneWidgetKey = keyof typeof standaloneWidgetLabels;
export type PlanningWidgetKey = keyof typeof planningWidgetLabels;
export type KnownWidgetKey = SummaryWidgetKey | PlanningWidgetKey | StandaloneWidgetKey;

/**
 * Widgets this client can draw. Keys the API adds later still appear in the
 * layout settings under a generic name, so saving the layout keeps them.
 */
export const widgetLabels: Readonly<Record<KnownWidgetKey, WidgetLabel>> = {
  ...summaryWidgetLabels,
  ...planningWidgetLabels,
  ...standaloneWidgetLabels,
};

/**
 * The API's default order (backend widget registry, the contract enum's
 * order), used when the saved layout cannot be loaded.
 */
export const DEFAULT_WIDGET_ORDER = [
  'balances',
  'cash_flow',
  'alerts',
  'budgets',
  'upcoming',
  'renewals',
  'income_vs_expense',
  'cash_flow_trend',
  'category_breakdown',
  'top_merchants',
  'recurring',
  'goals',
  'group_balances',
  'recent_transactions',
  'data_coverage',
  'think_twice',
  'cash_drawer',
  'lend_borrow',
  'gift_events',
  'ownership',
  'kitty',
  'claims',
  'loans',
  'net_worth',
  'cards',
  'tax_saver',
  'insurance',
  'safe_to_spend',
  'health_check',
  'weekly_review',
] as const satisfies readonly KnownWidgetKey[];

/** The widget keys the contract lists (GET /dashboard/widgets). */
type ContractWidgetKey = components['schemas']['WidgetDTO']['key'];

type MissingFromOrder = Exclude<
  KnownWidgetKey | ContractWidgetKey,
  (typeof DEFAULT_WIDGET_ORDER)[number]
>;
/**
 * Compile-time check: every widget this client draws, and every widget the
 * contract lists, has a default position (a widget added to the contract
 * fails compilation until it is drawn and placed).
 */
export const widgetOrderIsComplete: [MissingFromOrder] extends [never] ? true : MissingFromOrder =
  true;

export function isKnownWidget(key: string): key is KnownWidgetKey {
  return Object.hasOwn(widgetLabels, key);
}

export function isSummaryWidget(key: string): key is SummaryWidgetKey {
  return Object.hasOwn(summaryWidgetLabels, key);
}

export function isPlanningWidget(key: string): key is PlanningWidgetKey {
  return Object.hasOwn(planningWidgetLabels, key);
}

export function isStandaloneWidget(key: string): key is StandaloneWidgetKey {
  return Object.hasOwn(standaloneWidgetLabels, key);
}
