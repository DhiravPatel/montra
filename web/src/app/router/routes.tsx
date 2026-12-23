import type { RouteObject } from 'react-router';
import { NotFoundPage } from '@/features/marketing/pages/NotFoundPage';
import { RouteErrorBoundary } from '../error-boundaries/RouteErrorBoundary';
import { PublicOnlyRoute } from '../guards/PublicOnlyRoute';
import { RequireAuth } from '../guards/RequireAuth';
import { PublicLayout } from '../layouts/PublicLayout';
import { RootLayout } from '../layouts/RootLayout';
import { page } from './lazyPage';
import { LegacyRedirect } from './LegacyRedirect';
import { RouteLoading } from './RouteLoading';

/** Data-dense screens use the wider content column (see AppShell). */
const wide = { wide: true } as const;

/**
 * Route tree. The not-found page loads eagerly; everything else, including
 * the landing page (a long marketing page with its own `landing` messages
 * in both languages), is code-split so its dependencies (form validation,
 * dialogs, QR codes) and its messages only load when needed. `page()`
 * loads a route module together with the message namespaces it uses
 * (routeModules.gen.ts, from `pnpm i18n:gen`).
 *
 * New features add their routes under the AppShell branch and their
 * navigation entry in app/layouts/navigation.ts. Guided flows without the
 * main navigation (onboarding) use the FocusLayout branch.
 */
export const routes: RouteObject[] = [
  {
    element: <RootLayout />,
    errorElement: <RouteErrorBoundary />,
    hydrateFallbackElement: <RouteLoading />,
    children: [
      {
        element: <PublicLayout />,
        children: [
          {
            index: true,
            // The landing page draws its own top bar (logo and theme toggle)
            // and offers its language toggle in its footer band, so the
            // public header is not rendered there.
            handle: { ownChrome: true },
            lazy: page('@/features/marketing/pages/LandingPage', 'LandingPage'),
          },
          { path: 'privacy', lazy: page('@/features/marketing/pages/PrivacyPage', 'PrivacyPage') },
          {
            path: 'security',
            lazy: page('@/features/marketing/pages/SecurityInfoPage', 'SecurityInfoPage'),
          },
          { path: 'terms', lazy: page('@/features/marketing/pages/TermsPage', 'TermsPage') },
          {
            path: 'verify-email',
            lazy: page('@/features/auth/pages/VerifyEmailPage', 'VerifyEmailPage'),
          },
          {
            path: 'forgot-password',
            lazy: page('@/features/auth/pages/ForgotPasswordPage', 'ForgotPasswordPage'),
          },
          {
            path: 'unsubscribe',
            lazy: page('@/features/notifications/pages/UnsubscribePage', 'UnsubscribePage'),
          },
          {
            path: 'contact',
            lazy: page('@/features/support/pages/ContactPage', 'ContactPage'),
          },
          {
            path: 'reset-password',
            lazy: page('@/features/auth/pages/ResetPasswordPage', 'ResetPasswordPage'),
          },
          {
            // Reachable signed out (sign-in / sign-up) and signed in (linking).
            path: 'auth/google/callback',
            lazy: page('@/features/auth/pages/GoogleCallbackPage', 'GoogleCallbackPage'),
          },
          {
            element: <PublicOnlyRoute />,
            children: [
              {
                path: 'sign-in',
                lazy: page('@/features/auth/pages/SignInPage', 'SignInPage'),
              },
              {
                path: 'sign-up',
                lazy: page('@/features/auth/pages/SignUpPage', 'SignUpPage'),
              },
            ],
          },
          { path: '*', element: <NotFoundPage /> },
        ],
      },
      {
        element: <RequireAuth />,
        children: [
          {
            lazy: page('@/app/layouts/FocusLayout', 'FocusLayout'),
            children: [
              {
                path: 'onboarding',
                lazy: page('@/features/onboarding/pages/OnboardingPage', 'OnboardingPage'),
              },
              {
                // Envelope counting: full screen, keyboard-first (no main navigation).
                path: 'gifts/events/:eventId/envelopes',
                lazy: page('@/features/gift-register/pages/EnvelopePage', 'EnvelopePage'),
              },
            ],
          },
          {
            lazy: page('@/app/layouts/AppShell', 'AppShell'),
            children: [
              {
                path: 'dashboard',
                handle: wide,
                lazy: page('@/features/dashboard/pages/DashboardPage', 'DashboardPage'),
              },
              {
                path: 'transactions',
                handle: wide,
                lazy: page('@/features/transactions/pages/TransactionsPage', 'TransactionsPage'),
              },
              {
                path: 'transactions/new',
                lazy: page(
                  '@/features/transactions/pages/TransactionCreatePage',
                  'TransactionCreatePage',
                ),
              },
              {
                path: 'transactions/transfer-suggestions',
                lazy: page(
                  '@/features/transactions/pages/TransferSuggestionsPage',
                  'TransferSuggestionsPage',
                ),
              },
              {
                path: 'transactions/:transactionId',
                handle: wide,
                lazy: page(
                  '@/features/transactions/pages/TransactionDetailPage',
                  'TransactionDetailPage',
                ),
              },
              {
                path: 'transactions/:transactionId/edit',
                lazy: page(
                  '@/features/transactions/pages/TransactionEditPage',
                  'TransactionEditPage',
                ),
              },
              {
                path: 'transfers/new',
                lazy: page(
                  '@/features/transactions/pages/TransferCreatePage',
                  'TransferCreatePage',
                ),
              },
              {
                path: 'accounts',
                handle: wide,
                lazy: page('@/features/accounts/pages/AccountsPage', 'AccountsPage'),
              },
              {
                path: 'accounts/new',
                lazy: page('@/features/accounts/pages/AccountCreatePage', 'AccountCreatePage'),
              },
              {
                path: 'accounts/payment-methods',
                lazy: page(
                  '@/features/payment-methods/pages/PaymentMethodsPage',
                  'PaymentMethodsPage',
                ),
              },
              {
                path: 'accounts/:accountId',
                handle: wide,
                lazy: page('@/features/accounts/pages/AccountDetailPage', 'AccountDetailPage'),
              },
              {
                path: 'accounts/:accountId/edit',
                lazy: page('@/features/accounts/pages/AccountEditPage', 'AccountEditPage'),
              },
              {
                path: 'categories',
                handle: wide,
                lazy: page('@/features/categories/pages/CategoriesPage', 'CategoriesPage'),
              },
              {
                path: 'categories/rules',
                handle: wide,
                lazy: page('@/features/categories/pages/CategoryRulesPage', 'CategoryRulesPage'),
              },
              {
                path: 'categories/tags',
                lazy: page('@/features/categories/pages/TagsPage', 'TagsPage'),
              },
              {
                path: 'categories/merchants',
                handle: wide,
                lazy: page('@/features/categories/pages/MerchantsPage', 'MerchantsPage'),
              },
              {
                path: 'categories/merchants/:merchantId',
                handle: wide,
                lazy: page('@/features/categories/pages/MerchantDetailPage', 'MerchantDetailPage'),
              },
              {
                path: 'automation',
                lazy: page(
                  '@/features/automation/pages/AutomationRulesPage',
                  'AutomationRulesPage',
                ),
              },
              {
                path: 'automation/new',
                handle: wide,
                lazy: page(
                  '@/features/automation/pages/AutomationRuleEditorPage',
                  'AutomationNewRulePage',
                ),
              },
              {
                path: 'automation/suggestions',
                lazy: page(
                  '@/features/automation/pages/AutomationSuggestionsPage',
                  'AutomationSuggestionsPage',
                ),
              },
              {
                path: 'automation/runs/:runId',
                lazy: page('@/features/automation/pages/AutomationRunPage', 'AutomationRunPage'),
              },
              {
                path: 'automation/:ruleId',
                handle: wide,
                lazy: page(
                  '@/features/automation/pages/AutomationRuleEditorPage',
                  'AutomationRuleEditorPage',
                ),
              },
              {
                path: 'budgets',
                handle: wide,
                lazy: page('@/features/budgets/pages/BudgetsPage', 'BudgetsPage'),
              },
              {
                path: 'budgets/new',
                lazy: page('@/features/budgets/pages/BudgetCreatePage', 'BudgetCreatePage'),
              },
              {
                path: 'budgets/:budgetId',
                handle: wide,
                lazy: page('@/features/budgets/pages/BudgetDetailPage', 'BudgetDetailPage'),
              },
              {
                path: 'budgets/:budgetId/edit',
                lazy: page('@/features/budgets/pages/BudgetEditPage', 'BudgetEditPage'),
              },
              {
                path: 'planning',
                handle: wide,
                lazy: page(
                  '@/features/planning/pages/PlanningCalendarPage',
                  'PlanningCalendarPage',
                ),
              },
              {
                path: 'planning/bills',
                handle: wide,
                lazy: page('@/features/planning/pages/BillsPage', 'BillsPage'),
              },
              {
                path: 'planning/bills/new',
                lazy: page('@/features/planning/pages/BillCreatePage', 'BillCreatePage'),
              },
              {
                path: 'planning/bills/:billId',
                handle: wide,
                lazy: page('@/features/planning/pages/BillDetailPage', 'BillDetailPage'),
              },
              {
                path: 'planning/bills/:billId/edit',
                lazy: page('@/features/planning/pages/BillEditPage', 'BillEditPage'),
              },
              {
                path: 'planning/recurring',
                handle: wide,
                lazy: page('@/features/planning/pages/RecurringRulesPage', 'RecurringRulesPage'),
              },
              {
                path: 'planning/recurring/new',
                lazy: page(
                  '@/features/planning/pages/RecurringRuleCreatePage',
                  'RecurringRuleCreatePage',
                ),
              },
              {
                path: 'planning/recurring/:ruleId',
                handle: wide,
                lazy: page(
                  '@/features/planning/pages/RecurringRuleDetailPage',
                  'RecurringRuleDetailPage',
                ),
              },
              {
                path: 'planning/recurring/:ruleId/edit',
                lazy: page(
                  '@/features/planning/pages/RecurringRuleEditPage',
                  'RecurringRuleEditPage',
                ),
              },
              {
                path: 'subscriptions',
                handle: wide,
                lazy: page('@/features/subscriptions/pages/SubscriptionsPage', 'SubscriptionsPage'),
              },
              {
                path: 'subscriptions/new',
                lazy: page(
                  '@/features/subscriptions/pages/SubscriptionCreatePage',
                  'SubscriptionCreatePage',
                ),
              },
              {
                path: 'subscriptions/review',
                handle: wide,
                lazy: page(
                  '@/features/subscriptions/pages/SubscriptionReviewPage',
                  'SubscriptionReviewPage',
                ),
              },
              {
                path: 'subscriptions/:subscriptionId',
                handle: wide,
                lazy: page(
                  '@/features/subscriptions/pages/SubscriptionDetailPage',
                  'SubscriptionDetailPage',
                ),
              },
              {
                path: 'subscriptions/:subscriptionId/edit',
                lazy: page(
                  '@/features/subscriptions/pages/SubscriptionEditPage',
                  'SubscriptionEditPage',
                ),
              },
              {
                path: 'goals',
                handle: wide,
                lazy: page('@/features/goals/pages/GoalsPage', 'GoalsPage'),
              },
              {
                path: 'goals/new',
                lazy: page('@/features/goals/pages/GoalCreatePage', 'GoalCreatePage'),
              },
              {
                path: 'goals/:goalId',
                handle: wide,
                lazy: page('@/features/goals/pages/GoalDetailPage', 'GoalDetailPage'),
              },
              {
                path: 'goals/:goalId/edit',
                lazy: page('@/features/goals/pages/GoalEditPage', 'GoalEditPage'),
              },
              {
                path: 'think-twice',
                handle: wide,
                lazy: page('@/features/think-twice/pages/ThinkTwicePage', 'ThinkTwicePage'),
              },
              {
                path: 'think-twice/new',
                lazy: page('@/features/think-twice/pages/ThinkTwiceAddPage', 'ThinkTwiceAddPage'),
              },
              {
                path: 'think-twice/stats',
                handle: wide,
                lazy: page(
                  '@/features/think-twice/pages/ThinkTwiceStatsPage',
                  'ThinkTwiceStatsPage',
                ),
              },
              {
                path: 'think-twice/settings',
                lazy: page(
                  '@/features/think-twice/pages/ThinkTwiceSettingsPage',
                  'ThinkTwiceSettingsPage',
                ),
              },
              {
                path: 'think-twice/buddy',
                handle: wide,
                lazy: page('@/features/think-twice/pages/BuddyInboxPage', 'BuddyInboxPage'),
              },
              {
                path: 'think-twice/buddy/:requestId',
                handle: wide,
                lazy: page('@/features/think-twice/pages/BuddyRequestPage', 'BuddyRequestPage'),
              },
              {
                path: 'think-twice/items/:itemId',
                handle: wide,
                lazy: page('@/features/think-twice/pages/ThinkTwiceItemPage', 'ThinkTwiceItemPage'),
              },
              {
                path: 'think-twice/items/:itemId/edit',
                lazy: page('@/features/think-twice/pages/ThinkTwiceEditPage', 'ThinkTwiceEditPage'),
              },
              {
                path: 'think-twice/items/:itemId/decide',
                handle: wide,
                lazy: page(
                  '@/features/think-twice/pages/ThinkTwiceDecidePage',
                  'ThinkTwiceDecidePage',
                ),
              },
              {
                path: 'gifts',
                handle: wide,
                lazy: page('@/features/gift-register/pages/GiftsHomePage', 'GiftsHomePage'),
              },
              {
                path: 'gifts/new',
                lazy: page('@/features/gift-register/pages/GiftAddPage', 'GiftAddPage'),
              },
              {
                path: 'gifts/families',
                handle: wide,
                lazy: page('@/features/gift-register/pages/GiftFamiliesPage', 'GiftFamiliesPage'),
              },
              {
                path: 'gifts/families/:familyId',
                handle: wide,
                lazy: page('@/features/gift-register/pages/GiftFamilyPage', 'GiftFamilyPage'),
              },
              {
                path: 'gifts/events',
                handle: wide,
                lazy: page('@/features/gift-register/pages/GiftEventsPage', 'GiftEventsPage'),
              },
              {
                path: 'gifts/events/new',
                lazy: page('@/features/gift-register/pages/GiftEventNewPage', 'GiftEventNewPage'),
              },
              {
                path: 'gifts/events/:eventId',
                handle: wide,
                lazy: page('@/features/gift-register/pages/GiftEventPage', 'GiftEventPage'),
              },
              {
                path: 'gifts/seasons',
                handle: wide,
                lazy: page('@/features/gift-register/pages/GiftSeasonsPage', 'GiftSeasonsPage'),
              },
              {
                path: 'gifts/seasons/:seasonId',
                handle: wide,
                lazy: page('@/features/gift-register/pages/GiftSeasonPage', 'GiftSeasonPage'),
              },
              {
                path: 'gifts/settings',
                lazy: page('@/features/gift-register/pages/GiftSettingsPage', 'GiftSettingsPage'),
              },
              {
                path: 'gifts/invitations',
                lazy: page(
                  '@/features/gift-register/pages/GiftInvitationsPage',
                  'GiftInvitationsPage',
                ),
              },
              {
                path: 'receipts',
                handle: wide,
                lazy: page('@/features/receipts/pages/ReceiptsPage', 'ReceiptsPage'),
              },
              {
                path: 'receipts/:receiptId',
                handle: wide,
                lazy: page('@/features/receipts/pages/ReceiptDetailPage', 'ReceiptDetailPage'),
              },
              {
                path: 'imports',
                handle: wide,
                lazy: page('@/features/imports/pages/ImportsPage', 'ImportsPage'),
              },
              {
                path: 'imports/new',
                handle: wide,
                lazy: page('@/features/imports/pages/ImportCreatePage', 'ImportCreatePage'),
              },
              {
                path: 'imports/:importId',
                handle: wide,
                lazy: page('@/features/imports/pages/ImportDetailPage', 'ImportDetailPage'),
              },
              {
                path: 'accounts/:accountId/cash',
                handle: wide,
                lazy: page('@/features/cash-drawer/pages/CashDrawerPage', 'CashDrawerPage'),
              },
              {
                path: 'accounts/:accountId/cash/count',
                lazy: page('@/features/cash-drawer/pages/CashCountPage', 'CashCountPage'),
              },
              {
                path: 'accounts/:accountId/cash/counts/:countId',
                lazy: page(
                  '@/features/cash-drawer/pages/CashCountDetailPage',
                  'CashCountDetailPage',
                ),
              },
              {
                path: 'accounts/:accountId/reconcile',
                handle: wide,
                lazy: page(
                  '@/features/reconciliation/pages/ReconciliationPage',
                  'ReconciliationPage',
                ),
              },
              {
                path: 'analytics',
                handle: wide,
                lazy: page('@/features/analytics/pages/AnalyticsPage', 'AnalyticsPage'),
              },
              {
                path: 'reports',
                handle: wide,
                lazy: page('@/features/reports/pages/ReportsPage', 'ReportsPage'),
              },
              {
                path: 'settings/exchange-rates',
                handle: wide,
                lazy: page('@/features/fx/pages/ExchangeRatesPage', 'ExchangeRatesPage'),
              },
              {
                path: 'friends',
                handle: wide,
                lazy: page('@/features/social/pages/FriendsPage', 'FriendsPage'),
              },
              {
                path: 'lend-borrow',
                handle: wide,
                lazy: page('@/features/lend-borrow/pages/LendBorrowPage', 'LendBorrowPage'),
              },
              {
                path: 'lend-borrow/new',
                lazy: page('@/features/lend-borrow/pages/LendBorrowNewPage', 'LendBorrowNewPage'),
              },
              {
                path: 'lend-borrow/person',
                handle: wide,
                lazy: page('@/features/lend-borrow/pages/PersonPage', 'PersonPage'),
              },
              {
                path: 'lend-borrow/ious/:iouId',
                handle: wide,
                lazy: page('@/features/lend-borrow/pages/IouDetailPage', 'IouDetailPage'),
              },
              {
                path: 'lend-borrow/items/:itemId',
                lazy: page('@/features/lend-borrow/pages/ItemDetailPage', 'ItemDetailPage'),
              },
              {
                path: 'claims',
                handle: wide,
                lazy: page('@/features/claims/pages/ClaimsPage', 'ClaimsPage'),
              },
              {
                path: 'claims/new',
                handle: wide,
                lazy: page('@/features/claims/pages/ClaimNewPage', 'ClaimNewPage'),
              },
              {
                path: 'claims/:claimId',
                handle: wide,
                lazy: page('@/features/claims/pages/ClaimPage', 'ClaimPage'),
              },
              {
                path: 'things-i-own',
                handle: wide,
                lazy: page('@/features/things-i-own/pages/ThingsIOwnPage', 'ThingsIOwnPage'),
              },
              {
                path: 'things-i-own/new',
                lazy: page('@/features/things-i-own/pages/OwnedItemNewPage', 'OwnedItemNewPage'),
              },
              {
                path: 'things-i-own/inventory',
                handle: wide,
                lazy: page('@/features/things-i-own/pages/InventoryPage', 'InventoryPage'),
              },
              {
                path: 'things-i-own/settings',
                lazy: page(
                  '@/features/things-i-own/pages/OwnershipSettingsPage',
                  'OwnershipSettingsPage',
                ),
              },
              {
                path: 'things-i-own/items/:itemId',
                handle: wide,
                lazy: page('@/features/things-i-own/pages/OwnedItemPage', 'OwnedItemPage'),
              },
              {
                path: 'things-i-own/items/:itemId/edit',
                lazy: page('@/features/things-i-own/pages/OwnedItemEditPage', 'OwnedItemEditPage'),
              },
              {
                path: 'things-i-own/items/:itemId/claim',
                handle: wide,
                lazy: page(
                  '@/features/things-i-own/pages/OwnedItemClaimPage',
                  'OwnedItemClaimPage',
                ),
              },
              {
                path: 'loans',
                handle: wide,
                lazy: page('@/features/loans/pages/LoansPage', 'LoansPage'),
              },
              {
                path: 'loans/new',
                handle: wide,
                lazy: page('@/features/loans/pages/LoanNewPage', 'LoanNewPage'),
              },
              {
                path: 'loans/planner',
                handle: wide,
                lazy: page('@/features/loans/pages/LoanPlannerPage', 'LoanPlannerPage'),
              },
              {
                path: 'loans/:loanId',
                handle: wide,
                lazy: page('@/features/loans/pages/LoanDetailPage', 'LoanDetailPage'),
              },
              {
                path: 'loans/:loanId/edit',
                handle: wide,
                lazy: page('@/features/loans/pages/LoanEditPage', 'LoanEditPage'),
              },
              {
                path: 'year-in-review',
                lazy: page('@/features/year-in-review/pages/YearInReviewPage', 'YearInReviewPage'),
              },
              {
                path: 'year-in-review/:period',
                lazy: page('@/features/year-in-review/pages/RecapPage', 'RecapPage'),
              },
              {
                path: 'insurance',
                handle: wide,
                lazy: page('@/features/insurance/pages/InsurancePage', 'InsurancePage'),
              },
              {
                path: 'insurance/new',
                lazy: page('@/features/insurance/pages/PolicyNewPage', 'PolicyNewPage'),
              },
              {
                path: 'insurance/policies/:policyId',
                handle: wide,
                lazy: page('@/features/insurance/pages/PolicyPage', 'PolicyPage'),
              },
              {
                path: 'insurance/policies/:policyId/edit',
                lazy: page('@/features/insurance/pages/PolicyEditPage', 'PolicyEditPage'),
              },
              {
                path: 'renewals',
                lazy: page('@/features/renewals/pages/RenewalsPage', 'RenewalsPage'),
              },
              {
                path: 'renewals/new',
                lazy: page('@/features/renewals/pages/RenewalNewPage', 'RenewalNewPage'),
              },
              {
                path: 'renewals/:documentId',
                lazy: page('@/features/renewals/pages/RenewalPage', 'RenewalPage'),
              },
              {
                path: 'renewals/:documentId/edit',
                lazy: page('@/features/renewals/pages/RenewalEditPage', 'RenewalEditPage'),
              },
              {
                path: 'hisaab',
                lazy: page('@/features/hisaab/pages/HisaabPage', 'HisaabPage'),
              },
              {
                path: 'hisaab/new',
                lazy: page('@/features/hisaab/pages/HisaabNewPage', 'HisaabNewPage'),
              },
              {
                path: 'hisaab/:itemId',
                lazy: page('@/features/hisaab/pages/HisaabItemPage', 'HisaabItemPage'),
              },
              {
                path: 'hisaab/:itemId/edit',
                lazy: page('@/features/hisaab/pages/HisaabEditPage', 'HisaabEditPage'),
              },
              {
                path: 'tax-saver',
                handle: wide,
                lazy: page('@/features/tax-saver/pages/TaxSaverPage', 'TaxSaverPage'),
              },
              {
                path: 'tax-saver/years/:year/categories/:category',
                handle: wide,
                lazy: page('@/features/tax-saver/pages/TaxCategoryPage', 'TaxCategoryPage'),
              },
              {
                path: 'tax-saver/years/:year/entries/new',
                lazy: page('@/features/tax-saver/pages/TaxEntryNewPage', 'TaxEntryNewPage'),
              },
              {
                path: 'tax-saver/years/:year/rent-receipts',
                lazy: page('@/features/tax-saver/pages/TaxRentReceiptsPage', 'TaxRentReceiptsPage'),
              },
              {
                path: 'tax-saver/years/:year/proof-pack',
                lazy: page('@/features/tax-saver/pages/TaxProofPackPage', 'TaxProofPackPage'),
              },
              {
                path: 'tax-saver/entries/:entryId',
                lazy: page('@/features/tax-saver/pages/TaxEntryPage', 'TaxEntryPage'),
              },
              {
                path: 'tax-saver/entries/:entryId/edit',
                lazy: page('@/features/tax-saver/pages/TaxEntryEditPage', 'TaxEntryEditPage'),
              },
              {
                path: 'cards',
                handle: wide,
                lazy: page('@/features/credit-cards/pages/CardsPage', 'CardsPage'),
              },
              {
                path: 'cards/:cardId',
                handle: wide,
                lazy: page('@/features/credit-cards/pages/CardDetailPage', 'CardDetailPage'),
              },
              {
                path: 'cards/:cardId/settings',
                lazy: page('@/features/credit-cards/pages/CardSettingsPage', 'CardSettingsPage'),
              },
              {
                path: 'cards/:cardId/cycles/:statementDate',
                handle: wide,
                lazy: page('@/features/credit-cards/pages/CardCyclePage', 'CardCyclePage'),
              },
              {
                path: 'shopping',
                handle: wide,
                lazy: page('@/features/shopping/pages/ShoppingListsPage', 'ShoppingListsPage'),
              },
              {
                path: 'shopping/:listId',
                handle: wide,
                lazy: page('@/features/shopping/pages/ShoppingListPage', 'ShoppingListPage'),
              },
              {
                path: 'shopping/:listId/finish',
                lazy: page('@/features/shopping/pages/ShoppingFinishPage', 'ShoppingFinishPage'),
              },
              {
                path: 'price-book',
                handle: wide,
                lazy: page('@/features/price-book/pages/PriceBookPage', 'PriceBookPage'),
              },
              {
                path: 'price-book/new',
                lazy: page('@/features/price-book/pages/ProductNewPage', 'ProductNewPage'),
              },
              {
                path: 'price-book/inflation',
                handle: wide,
                lazy: page('@/features/price-book/pages/InflationPage', 'InflationPage'),
              },
              {
                path: 'price-book/settings',
                lazy: page(
                  '@/features/price-book/pages/PriceBookSettingsPage',
                  'PriceBookSettingsPage',
                ),
              },
              {
                path: 'price-book/products/:productId',
                handle: wide,
                lazy: page('@/features/price-book/pages/ProductPage', 'ProductPage'),
              },
              {
                path: 'price-book/products/:productId/edit',
                lazy: page('@/features/price-book/pages/ProductEditPage', 'ProductEditPage'),
              },
              {
                path: 'price-book/vehicles/:vehicleId',
                handle: wide,
                lazy: page('@/features/price-book/pages/VehicleFuelPage', 'VehicleFuelPage'),
              },
              {
                path: 'price-book/receipts/:receiptId',
                handle: wide,
                lazy: page('@/features/price-book/pages/ReceiptPricesPage', 'ReceiptPricesPage'),
              },
              {
                path: 'price-book/transactions/:transactionId',
                lazy: page(
                  '@/features/price-book/pages/TransactionPricePage',
                  'TransactionPricePage',
                ),
              },
              {
                path: 'quick-add',
                lazy: page('@/features/quick-add/pages/QuickAddPage', 'QuickAddPage'),
              },
              {
                path: 'forecast',
                handle: wide,
                lazy: page('@/features/forecast/pages/ForecastPage', 'ForecastPage'),
              },
              {
                path: 'forecast/planned',
                lazy: page('@/features/forecast/pages/PlannedItemsPage', 'PlannedItemsPage'),
              },
              {
                path: 'forecast/settings',
                lazy: page(
                  '@/features/forecast/pages/ForecastSettingsPage',
                  'ForecastSettingsPage',
                ),
              },
              {
                path: 'health',
                handle: wide,
                lazy: page('@/features/health-check/pages/HealthCheckPage', 'HealthCheckPage'),
              },
              {
                path: 'health/settings',
                lazy: page(
                  '@/features/health-check/pages/HealthSettingsPage',
                  'HealthSettingsPage',
                ),
              },
              {
                path: 'health/measures/:key',
                lazy: page('@/features/health-check/pages/HealthMeasurePage', 'HealthMeasurePage'),
              },
              {
                path: 'review',
                lazy: page('@/features/weekly-review/pages/WeeklyReviewPage', 'WeeklyReviewPage'),
              },
              {
                path: 'review/history',
                lazy: page('@/features/weekly-review/pages/ReviewHistoryPage', 'ReviewHistoryPage'),
              },
              {
                path: 'review/:reviewId',
                lazy: page('@/features/weekly-review/pages/ReviewRecordPage', 'ReviewRecordPage'),
              },
              {
                path: 'investments',
                handle: wide,
                lazy: page('@/features/investments/pages/PortfolioPage', 'PortfolioPage'),
              },
              {
                path: 'investments/new',
                lazy: page('@/features/investments/pages/HoldingNewPage', 'HoldingNewPage'),
              },
              {
                path: 'investments/holdings/:holdingId',
                handle: wide,
                lazy: page('@/features/investments/pages/HoldingPage', 'HoldingPage'),
              },
              {
                path: 'net-worth',
                handle: wide,
                lazy: page('@/features/investments/pages/NetWorthPage', 'NetWorthPage'),
              },
              {
                path: 'money-map',
                handle: wide,
                lazy: page('@/features/money-map/pages/MoneyMapPage', 'MoneyMapPage'),
              },
              {
                path: 'money-map/sections/:section',
                handle: wide,
                lazy: page('@/features/money-map/pages/MoneyMapSectionPage', 'MoneyMapSectionPage'),
              },
              {
                path: 'money-map/contacts/:contactId/preview',
                handle: wide,
                lazy: page('@/features/money-map/pages/MoneyMapPreviewPage', 'MoneyMapPreviewPage'),
              },
              {
                path: 'money-map/trusted',
                handle: wide,
                lazy: page('@/features/money-map/pages/MoneyMapTrustedPage', 'MoneyMapTrustedPage'),
              },
              {
                path: 'money-map/trusted/snapshots/:snapshotId',
                handle: wide,
                lazy: page(
                  '@/features/money-map/pages/MoneyMapSnapshotPage',
                  'MoneyMapSnapshotPage',
                ),
              },
              {
                path: 'groups',
                handle: wide,
                lazy: page('@/features/groups/pages/GroupsPage', 'GroupsPage'),
              },
              {
                path: 'groups/new',
                lazy: page('@/features/groups/pages/GroupCreatePage', 'GroupCreatePage'),
              },
              {
                path: 'groups/join',
                lazy: page('@/features/groups/pages/GroupJoinPage', 'GroupJoinPage'),
              },
              {
                path: 'groups/:groupId',
                handle: wide,
                lazy: page('@/features/groups/pages/GroupDetailPage', 'GroupDetailPage'),
              },
              {
                path: 'groups/:groupId/settings',
                handle: wide,
                lazy: page('@/features/groups/pages/GroupSettingsPage', 'GroupSettingsPage'),
              },
              {
                path: 'groups/:groupId/expenses',
                handle: wide,
                lazy: page('@/features/group-money/pages/GroupExpensesPage', 'GroupExpensesPage'),
              },
              {
                path: 'groups/:groupId/expenses/new',
                handle: wide,
                lazy: page(
                  '@/features/group-money/pages/GroupExpenseCreatePage',
                  'GroupExpenseCreatePage',
                ),
              },
              {
                path: 'groups/:groupId/expenses/:expenseId',
                handle: wide,
                lazy: page(
                  '@/features/group-money/pages/GroupExpenseDetailPage',
                  'GroupExpenseDetailPage',
                ),
              },
              {
                path: 'groups/:groupId/expenses/:expenseId/edit',
                handle: wide,
                lazy: page(
                  '@/features/group-money/pages/GroupExpenseEditPage',
                  'GroupExpenseEditPage',
                ),
              },
              {
                path: 'groups/:groupId/balances',
                handle: wide,
                lazy: page('@/features/group-money/pages/GroupBalancesPage', 'GroupBalancesPage'),
              },
              {
                path: 'groups/:groupId/settlements/:settlementId',
                handle: wide,
                lazy: page(
                  '@/features/group-money/pages/SettlementDetailPage',
                  'SettlementDetailPage',
                ),
              },
              {
                path: 'groups/:groupId/recurring',
                handle: wide,
                lazy: page('@/features/group-money/pages/GroupRecurringPage', 'GroupRecurringPage'),
              },
              {
                path: 'groups/:groupId/reports',
                handle: wide,
                lazy: page('@/features/group-money/pages/GroupReportsPage', 'GroupReportsPage'),
              },
              {
                path: 'groups/:groupId/kitties',
                handle: wide,
                lazy: page('@/features/kitty/pages/KittiesPage', 'KittiesPage'),
              },
              {
                path: 'groups/:groupId/kitties/new',
                handle: wide,
                lazy: page('@/features/kitty/pages/KittyCreatePage', 'KittyCreatePage'),
              },
              {
                path: 'groups/:groupId/kitties/:kittyId',
                handle: wide,
                lazy: page('@/features/kitty/pages/KittyDetailPage', 'KittyDetailPage'),
              },
              {
                path: 'groups/:groupId/kitties/:kittyId/close',
                handle: wide,
                lazy: page('@/features/kitty/pages/KittyClosePage', 'KittyClosePage'),
              },
              {
                path: 'groups/:groupId/splitwise-import',
                handle: wide,
                lazy: page(
                  '@/features/splitwise-import/pages/SplitwiseImportPage',
                  'SplitwiseImportPage',
                ),
              },
              {
                path: 'communities',
                handle: wide,
                lazy: page('@/features/communities/pages/CommunitiesPage', 'CommunitiesPage'),
              },
              {
                path: 'communities/new',
                lazy: page(
                  '@/features/communities/pages/CommunityCreatePage',
                  'CommunityCreatePage',
                ),
              },
              {
                path: 'communities/join',
                lazy: page('@/features/communities/pages/CommunityJoinPage', 'CommunityJoinPage'),
              },
              {
                path: 'communities/:communityRef',
                handle: wide,
                lazy: page('@/features/communities/pages/CommunityPage', 'CommunityPage'),
              },
              {
                path: 'communities/:communityRef/settings',
                handle: wide,
                lazy: page(
                  '@/features/communities/pages/CommunitySettingsPage',
                  'CommunitySettingsPage',
                ),
              },
              {
                path: 'communities/:communityRef/moderation',
                handle: wide,
                lazy: page(
                  '@/features/communities/pages/CommunityModerationPage',
                  'CommunityModerationPage',
                ),
              },
              {
                path: 'posts/:postId',
                handle: wide,
                lazy: page('@/features/communities/pages/PostPage', 'PostPage'),
              },
              {
                path: 'challenges',
                handle: wide,
                lazy: page('@/features/challenges/pages/ChallengesPage', 'ChallengesPage'),
              },
              {
                path: 'challenges/new',
                lazy: page(
                  '@/features/challenges/pages/ChallengeCreatePage',
                  'ChallengeCreatePage',
                ),
              },
              {
                path: 'challenges/:challengeId',
                handle: wide,
                lazy: page(
                  '@/features/challenges/pages/ChallengeDetailPage',
                  'ChallengeDetailPage',
                ),
              },
              {
                path: 'settings/moderation',
                lazy: page('@/features/moderation/pages/MyModerationPage', 'MyModerationPage'),
              },
              {
                path: 'staff/moderation',
                handle: wide,
                lazy: page(
                  '@/features/moderation/pages/PlatformModerationPage',
                  'PlatformModerationPage',
                ),
              },
              {
                path: 'notifications',
                handle: wide,
                lazy: page('@/features/notifications/pages/NotificationsPage', 'NotificationsPage'),
              },
              {
                path: 'settings/notifications',
                lazy: page(
                  '@/features/notifications/pages/NotificationSettingsPage',
                  'NotificationSettingsPage',
                ),
              },
              {
                path: 'settings/integrations',
                lazy: page('@/features/integrations/pages/IntegrationsPage', 'IntegrationsPage'),
              },
              {
                path: 'settings/integrations/:provider/callback',
                lazy: page(
                  '@/features/integrations/pages/IntegrationCallbackPage',
                  'IntegrationCallbackPage',
                ),
              },
              {
                path: 'search',
                handle: wide,
                lazy: page('@/features/search/pages/SearchPage', 'SearchPage'),
              },
              {
                path: 'insights',
                handle: wide,
                lazy: page('@/features/insights/pages/InsightsPage', 'InsightsPage'),
              },
              {
                path: 'help',
                lazy: page('@/features/support/pages/HelpPage', 'HelpPage'),
              },
              {
                path: 'help/guides',
                lazy: page('@/features/support/pages/GuidesPage', 'GuidesPage'),
              },
              {
                path: 'help/guides/:guideId',
                handle: wide,
                lazy: page('@/features/support/pages/GuidePage', 'GuidePage'),
              },
              {
                path: 'help/requests/:requestId',
                lazy: page('@/features/support/pages/SupportRequestPage', 'SupportRequestPage'),
              },
              {
                path: 'staff/support',
                handle: wide,
                lazy: page('@/features/support/pages/SupportQueuePage', 'SupportQueuePage'),
              },
              {
                path: 'staff/usage',
                handle: wide,
                lazy: page('@/features/admin/pages/AdminUsagePage', 'AdminUsagePage'),
              },
              {
                path: 'staff/product-analytics',
                handle: wide,
                lazy: page(
                  '@/features/admin/pages/AdminProductAnalyticsPage',
                  'AdminProductAnalyticsPage',
                ),
              },
              {
                path: 'staff/jobs',
                handle: wide,
                lazy: page('@/features/admin/pages/AdminJobsPage', 'AdminJobsPage'),
              },
              {
                path: 'staff/jobs/:jobId',
                handle: wide,
                lazy: page('@/features/admin/pages/AdminJobDetailPage', 'AdminJobDetailPage'),
              },
              {
                path: 'settings/privacy',
                lazy: page('@/features/privacy/pages/PrivacySettingsPage', 'PrivacySettingsPage'),
              },
              {
                path: 'settings/limits',
                lazy: page('@/features/privacy/pages/LimitsPage', 'LimitsPage'),
              },
              {
                path: 'insights/:insightId',
                handle: wide,
                lazy: page('@/features/insights/pages/InsightsPage', 'InsightsPage'),
              },
              {
                // The return address providers are given (WEB_APP_URL/integrations/{provider}/callback).
                path: 'integrations/:provider/callback',
                lazy: page(
                  '@/features/integrations/pages/IntegrationCallbackPage',
                  'IntegrationCallbackPage',
                ),
              },
              // App-neutral deep links used in notifications and emails.
              {
                path: 'bills/:billId',
                element: <LegacyRedirect to={(p) => `/planning/bills/${p.billId ?? ''}`} />,
              },
              {
                path: 'recurring/:ruleId',
                element: <LegacyRedirect to={(p) => `/planning/recurring/${p.ruleId ?? ''}`} />,
              },
              { path: 'reports/:reportId', element: <LegacyRedirect to={() => '/reports'} /> },
              {
                path: 'me/moderation',
                element: <LegacyRedirect to={() => '/settings/moderation'} />,
              },
              { path: 'groups/invitations', element: <LegacyRedirect to={() => '/groups'} /> },
              {
                path: 'groups/:groupId/join-requests',
                element: <LegacyRedirect to={(p) => `/groups/${p.groupId ?? ''}/settings`} />,
              },
              {
                path: 'groups/:groupId/recurring-expenses/:ruleId',
                element: <LegacyRedirect to={(p) => `/groups/${p.groupId ?? ''}/recurring`} />,
              },
              {
                path: 'communities/:communityRef/members',
                element: (
                  <LegacyRedirect to={(p) => `/communities/${p.communityRef ?? ''}/settings`} />
                ),
              },
              {
                path: 'account',
                lazy: page('@/features/account/pages/AccountOverviewPage', 'AccountOverviewPage'),
              },
              {
                path: 'settings/profile',
                lazy: page('@/features/settings/pages/ProfileSettingsPage', 'ProfileSettingsPage'),
              },
              { path: 'settings', element: <LegacyRedirect to={() => '/settings/profile'} /> },
              {
                path: 'settings/security',
                lazy: page(
                  '@/features/settings/pages/SecuritySettingsPage',
                  'SecuritySettingsPage',
                ),
              },
            ],
          },
        ],
      },
    ],
  },
];
