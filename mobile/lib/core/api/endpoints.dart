import 'package:flutter/foundation.dart';

/// One operation of the Montra API (`/api/v1` is added by the client).
///
/// `test/core/api/endpoints_contract_test.dart` checks every endpoint here
/// against the OpenAPI contract (method, path and whether it is protected).
@immutable
class ApiEndpoint {
  /// Creates an endpoint.
  const ApiEndpoint(
    this.method,
    this.path, {
    required this.requiresAuth,
    this.idempotent = false,
  });

  /// HTTP method.
  final String method;

  /// Path template relative to `/api/v1`, e.g. `/me/sessions/{sessionId}`.
  final String path;

  /// Whether the operation requires a bearer token (contract `security`).
  final bool requiresAuth;

  /// Whether the operation requires an `Idempotency-Key` header (financial
  /// creates; see `core/api/idempotency.dart`).
  final bool idempotent;

  /// Fills `{name}` placeholders with URL-encoded [parameters].
  String resolve([Map<String, String> parameters = const <String, String>{}]) {
    return path.replaceAllMapped(RegExp(r'\{([A-Za-z0-9_]+)\}'), (Match m) {
      final String name = m.group(1)!;
      final String? value = parameters[name];
      if (value == null || value.isEmpty) {
        throw ArgumentError.value(name, 'parameters', 'missing path parameter');
      }
      return Uri.encodeComponent(value);
    });
  }

  @override
  bool operator ==(Object other) =>
      other is ApiEndpoint &&
      other.method == method &&
      other.path == path &&
      other.requiresAuth == requiresAuth &&
      other.idempotent == idempotent;

  @override
  int get hashCode => Object.hash(method, path, requiresAuth, idempotent);

  @override
  String toString() => '$method $path';
}

/// Every endpoint the app calls.
abstract final class ApiEndpoints {
  // Auth (public).
  static const ApiEndpoint register = ApiEndpoint(
    'POST',
    '/auth/register',
    requiresAuth: false,
  );
  static const ApiEndpoint login = ApiEndpoint(
    'POST',
    '/auth/login',
    requiresAuth: false,
  );
  static const ApiEndpoint verifyMfa = ApiEndpoint(
    'POST',
    '/auth/mfa/verify',
    requiresAuth: false,
  );
  static const ApiEndpoint refresh = ApiEndpoint(
    'POST',
    '/auth/refresh',
    requiresAuth: false,
  );
  static const ApiEndpoint forgotPassword = ApiEndpoint(
    'POST',
    '/auth/password/forgot',
    requiresAuth: false,
  );
  static const ApiEndpoint resetPassword = ApiEndpoint(
    'POST',
    '/auth/password/reset',
    requiresAuth: false,
  );
  static const ApiEndpoint verifyEmail = ApiEndpoint(
    'POST',
    '/auth/email/verify',
    requiresAuth: false,
  );
  static const ApiEndpoint resendVerification = ApiEndpoint(
    'POST',
    '/auth/email/resend',
    requiresAuth: false,
  );

  // Reference data (public).
  static const ApiEndpoint listCurrencies = ApiEndpoint(
    'GET',
    '/currencies',
    requiresAuth: false,
  );

  // Auth (session required).
  static const ApiEndpoint logout = ApiEndpoint(
    'POST',
    '/auth/logout',
    requiresAuth: true,
  );
  static const ApiEndpoint logoutAll = ApiEndpoint(
    'POST',
    '/auth/logout-all',
    requiresAuth: true,
  );
  static const ApiEndpoint reauthenticate = ApiEndpoint(
    'POST',
    '/auth/reauthenticate',
    requiresAuth: true,
  );
  static const ApiEndpoint currentSession = ApiEndpoint(
    'GET',
    '/auth/session',
    requiresAuth: true,
  );

  // Account security.
  static const ApiEndpoint changePassword = ApiEndpoint(
    'POST',
    '/me/password',
    requiresAuth: true,
  );
  static const ApiEndpoint listSessions = ApiEndpoint(
    'GET',
    '/me/sessions',
    requiresAuth: true,
  );
  static const ApiEndpoint revokeSession = ApiEndpoint(
    'DELETE',
    '/me/sessions/{sessionId}',
    requiresAuth: true,
  );
  // Passkeys and linked identities (AUTH-014). Sign-in with a passkey on
  // mobile waits on the owner's domain (assetlinks / app-site-association),
  // so only management endpoints are called here.
  static const ApiEndpoint listPasskeys = ApiEndpoint(
    'GET',
    '/me/passkeys',
    requiresAuth: true,
  );
  static const ApiEndpoint renamePasskey = ApiEndpoint(
    'PATCH',
    '/me/passkeys/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint deletePasskey = ApiEndpoint(
    'DELETE',
    '/me/passkeys/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint listIdentities = ApiEndpoint(
    'GET',
    '/me/identities',
    requiresAuth: true,
  );
  static const ApiEndpoint googleLinkStart = ApiEndpoint(
    'POST',
    '/me/identities/google/start',
    requiresAuth: true,
  );
  static const ApiEndpoint unlinkIdentity = ApiEndpoint(
    'DELETE',
    '/me/identities/{provider}',
    requiresAuth: true,
  );
  static const ApiEndpoint authProviders = ApiEndpoint(
    'GET',
    '/auth/providers',
    requiresAuth: false,
  );
  static const ApiEndpoint googleStart = ApiEndpoint(
    'POST',
    '/auth/google/start',
    requiresAuth: false,
  );
  static const ApiEndpoint googleCallback = ApiEndpoint(
    'POST',
    '/auth/google/callback',
    requiresAuth: false,
  );
  static const ApiEndpoint totpSetup = ApiEndpoint(
    'POST',
    '/me/mfa/totp/setup',
    requiresAuth: true,
  );
  static const ApiEndpoint totpActivate = ApiEndpoint(
    'POST',
    '/me/mfa/totp/activate',
    requiresAuth: true,
  );
  static const ApiEndpoint totpDisable = ApiEndpoint(
    'POST',
    '/me/mfa/totp/disable',
    requiresAuth: true,
  );
  static const ApiEndpoint regenerateRecoveryCodes = ApiEndpoint(
    'POST',
    '/me/mfa/recovery-codes',
    requiresAuth: true,
  );

  // Profile, preferences and onboarding.
  static const ApiEndpoint getMe = ApiEndpoint(
    'GET',
    '/me',
    requiresAuth: true,
  );
  static const ApiEndpoint getPreferences = ApiEndpoint(
    'GET',
    '/me/preferences',
    requiresAuth: true,
  );
  static const ApiEndpoint updatePreferences = ApiEndpoint(
    'PATCH',
    '/me/preferences',
    requiresAuth: true,
  );
  static const ApiEndpoint recordOnboarding = ApiEndpoint(
    'POST',
    '/me/onboarding',
    requiresAuth: true,
  );

  // Dashboard and analytics.
  static const ApiEndpoint dashboardSummary = ApiEndpoint(
    'GET',
    '/dashboard/summary',
    requiresAuth: true,
  );
  static const ApiEndpoint dashboardWidgets = ApiEndpoint(
    'GET',
    '/dashboard/widgets',
    requiresAuth: true,
  );
  static const ApiEndpoint updateDashboardWidgets = ApiEndpoint(
    'PATCH',
    '/dashboard/widgets',
    requiresAuth: true,
  );
  static const ApiEndpoint dashboardPlanning = ApiEndpoint(
    'GET',
    '/dashboard/planning',
    requiresAuth: true,
  );

  /// `POST /analytics/events`: anonymous usage counts (204, no body).
  static const ApiEndpoint recordAnalyticsEvents = ApiEndpoint(
    'POST',
    '/analytics/events',
    requiresAuth: true,
  );
  static const ApiEndpoint analyticsAccounts = ApiEndpoint(
    'GET',
    '/analytics/accounts',
    requiresAuth: true,
  );

  // Accounts.
  static const ApiEndpoint listAccounts = ApiEndpoint(
    'GET',
    '/accounts',
    requiresAuth: true,
  );
  static const ApiEndpoint createAccount = ApiEndpoint(
    'POST',
    '/accounts',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint getAccount = ApiEndpoint(
    'GET',
    '/accounts/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateAccount = ApiEndpoint(
    'PATCH',
    '/accounts/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint adjustAccount = ApiEndpoint(
    'POST',
    '/accounts/{id}/adjustments',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint archiveAccount = ApiEndpoint(
    'POST',
    '/accounts/{id}/archive',
    requiresAuth: true,
  );
  static const ApiEndpoint restoreAccount = ApiEndpoint(
    'POST',
    '/accounts/{id}/restore',
    requiresAuth: true,
  );
  static const ApiEndpoint closeAccount = ApiEndpoint(
    'POST',
    '/accounts/{id}/close',
    requiresAuth: true,
  );
  static const ApiEndpoint accountBalance = ApiEndpoint(
    'GET',
    '/accounts/{id}/balance',
    requiresAuth: true,
  );
  static const ApiEndpoint accountTransactions = ApiEndpoint(
    'GET',
    '/accounts/{id}/transactions',
    requiresAuth: true,
  );

  // Payment methods.
  static const ApiEndpoint listPaymentMethods = ApiEndpoint(
    'GET',
    '/payment-methods',
    requiresAuth: true,
  );
  static const ApiEndpoint createPaymentMethod = ApiEndpoint(
    'POST',
    '/payment-methods',
    requiresAuth: true,
  );
  static const ApiEndpoint updatePaymentMethod = ApiEndpoint(
    'PATCH',
    '/payment-methods/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint deletePaymentMethod = ApiEndpoint(
    'DELETE',
    '/payment-methods/{id}',
    requiresAuth: true,
  );

  // Categories, tags and merchants (pickers).
  static const ApiEndpoint listCategories = ApiEndpoint(
    'GET',
    '/categories',
    requiresAuth: true,
  );
  static const ApiEndpoint listTags = ApiEndpoint(
    'GET',
    '/tags',
    requiresAuth: true,
  );
  static const ApiEndpoint listMerchants = ApiEndpoint(
    'GET',
    '/merchants',
    requiresAuth: true,
  );

  // Transactions and transfers.
  static const ApiEndpoint listTransactions = ApiEndpoint(
    'GET',
    '/transactions',
    requiresAuth: true,
  );
  static const ApiEndpoint searchTransactions = ApiEndpoint(
    'GET',
    '/transactions/search',
    requiresAuth: true,
  );
  static const ApiEndpoint createTransaction = ApiEndpoint(
    'POST',
    '/transactions',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint getTransaction = ApiEndpoint(
    'GET',
    '/transactions/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateTransaction = ApiEndpoint(
    'PATCH',
    '/transactions/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint deleteTransaction = ApiEndpoint(
    'DELETE',
    '/transactions/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint restoreTransaction = ApiEndpoint(
    'POST',
    '/transactions/{id}/restore',
    requiresAuth: true,
  );
  static const ApiEndpoint duplicateTransaction = ApiEndpoint(
    'POST',
    '/transactions/{id}/duplicate',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint refundTransaction = ApiEndpoint(
    'POST',
    '/transactions/{id}/refunds',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint transactionAudit = ApiEndpoint(
    'GET',
    '/transactions/{id}/audit',
    requiresAuth: true,
  );
  static const ApiEndpoint transactionAttachments = ApiEndpoint(
    'GET',
    '/transactions/{id}/attachments',
    requiresAuth: true,
  );
  static const ApiEndpoint detachAttachment = ApiEndpoint(
    'DELETE',
    '/transactions/{id}/attachments/{fileId}',
    requiresAuth: true,
  );
  static const ApiEndpoint bulkUpdateTransactions = ApiEndpoint(
    'POST',
    '/transactions/bulk-update',
    requiresAuth: true,
  );
  static const ApiEndpoint bulkDeleteTransactions = ApiEndpoint(
    'POST',
    '/transactions/bulk-delete',
    requiresAuth: true,
  );
  static const ApiEndpoint createTransfer = ApiEndpoint(
    'POST',
    '/transactions/transfers',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint getTransfer = ApiEndpoint(
    'GET',
    '/transactions/transfers/{id}',
    requiresAuth: true,
  );

  static const ApiEndpoint getPaymentMethod = ApiEndpoint(
    'GET',
    '/payment-methods/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint restorePaymentMethod = ApiEndpoint(
    'POST',
    '/payment-methods/{id}/restore',
    requiresAuth: true,
  );
  static const ApiEndpoint getOnboarding = ApiEndpoint(
    'GET',
    '/me/onboarding',
    requiresAuth: true,
  );
  static const ApiEndpoint deleteTransfer = ApiEndpoint(
    'DELETE',
    '/transactions/transfers/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint restoreTransfer = ApiEndpoint(
    'POST',
    '/transactions/transfers/{id}/restore',
    requiresAuth: true,
  );

  // Convert to transfer (spec §20B.11, ADR-051): bookkeeping only.
  static const ApiEndpoint transferSuggestions = ApiEndpoint(
    'GET',
    '/transactions/transfer-suggestions',
    requiresAuth: true,
  );
  static const ApiEndpoint dismissTransferSuggestion = ApiEndpoint(
    'POST',
    '/transactions/transfer-suggestions/dismissals',
    requiresAuth: true,
  );
  static const ApiEndpoint transferCounterparts = ApiEndpoint(
    'GET',
    '/transactions/{id}/transfer-counterparts',
    requiresAuth: true,
  );
  static const ApiEndpoint convertToTransfer = ApiEndpoint(
    'POST',
    '/transactions/transfers/convert',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint undoTransferConversion = ApiEndpoint(
    'POST',
    '/transactions/transfers/{id}/undo-conversion',
    requiresAuth: true,
  );

  // Round 2: Category management.
  static const ApiEndpoint createCategory = ApiEndpoint(
    'POST',
    '/categories',
    requiresAuth: true,
  );
  static const ApiEndpoint mergeCategories = ApiEndpoint(
    'POST',
    '/categories/merge',
    requiresAuth: true,
  );
  static const ApiEndpoint deleteCategory = ApiEndpoint(
    'DELETE',
    '/categories/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateCategory = ApiEndpoint(
    'PATCH',
    '/categories/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint archiveCategory = ApiEndpoint(
    'POST',
    '/categories/{id}/archive',
    requiresAuth: true,
  );
  static const ApiEndpoint restoreCategory = ApiEndpoint(
    'POST',
    '/categories/{id}/restore',
    requiresAuth: true,
  );
  static const ApiEndpoint listCategoryRules = ApiEndpoint(
    'GET',
    '/category-rules',
    requiresAuth: true,
  );
  static const ApiEndpoint createCategoryRule = ApiEndpoint(
    'POST',
    '/category-rules',
    requiresAuth: true,
  );
  static const ApiEndpoint applyCategoryRules = ApiEndpoint(
    'POST',
    '/category-rules/apply',
    requiresAuth: true,
  );
  static const ApiEndpoint previewCategoryRule = ApiEndpoint(
    'POST',
    '/category-rules/preview',
    requiresAuth: true,
  );
  static const ApiEndpoint deleteCategoryRule = ApiEndpoint(
    'DELETE',
    '/category-rules/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateCategoryRule = ApiEndpoint(
    'PUT',
    '/category-rules/{id}',
    requiresAuth: true,
  );

  // Round 2: Tags.
  static const ApiEndpoint createTag = ApiEndpoint(
    'POST',
    '/tags',
    requiresAuth: true,
  );
  static const ApiEndpoint deleteTag = ApiEndpoint(
    'DELETE',
    '/tags/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateTag = ApiEndpoint(
    'PATCH',
    '/tags/{id}',
    requiresAuth: true,
  );

  // Round 2: Merchants.
  static const ApiEndpoint addMerchantAlias = ApiEndpoint(
    'POST',
    '/merchants/aliases',
    requiresAuth: true,
  );
  static const ApiEndpoint mergeMerchants = ApiEndpoint(
    'POST',
    '/merchants/merge',
    requiresAuth: true,
  );
  static const ApiEndpoint getMerchant = ApiEndpoint(
    'GET',
    '/merchants/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateMerchant = ApiEndpoint(
    'PATCH',
    '/merchants/{id}',
    requiresAuth: true,
  );

  // Round 2: Budgets and alerts.
  static const ApiEndpoint listBudgets = ApiEndpoint(
    'GET',
    '/budgets',
    requiresAuth: true,
  );
  static const ApiEndpoint createBudget = ApiEndpoint(
    'POST',
    '/budgets',
    requiresAuth: true,
  );
  static const ApiEndpoint deleteBudget = ApiEndpoint(
    'DELETE',
    '/budgets/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint getBudget = ApiEndpoint(
    'GET',
    '/budgets/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateBudget = ApiEndpoint(
    'PATCH',
    '/budgets/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint addBudgetMember = ApiEndpoint(
    'POST',
    '/budgets/{id}/members',
    requiresAuth: true,
  );
  static const ApiEndpoint removeBudgetMember = ApiEndpoint(
    'DELETE',
    '/budgets/{id}/members/{userId}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateBudgetMember = ApiEndpoint(
    'PATCH',
    '/budgets/{id}/members/{userId}',
    requiresAuth: true,
  );
  static const ApiEndpoint pauseBudget = ApiEndpoint(
    'POST',
    '/budgets/{id}/pause',
    requiresAuth: true,
  );
  static const ApiEndpoint budgetProgress = ApiEndpoint(
    'GET',
    '/budgets/{id}/progress',
    requiresAuth: true,
  );
  static const ApiEndpoint resumeBudget = ApiEndpoint(
    'POST',
    '/budgets/{id}/resume',
    requiresAuth: true,
  );
  static const ApiEndpoint budgetTransactions = ApiEndpoint(
    'GET',
    '/budgets/{id}/transactions',
    requiresAuth: true,
  );
  static const ApiEndpoint listBudgetAlerts = ApiEndpoint(
    'GET',
    '/budget-alerts',
    requiresAuth: true,
  );
  static const ApiEndpoint updateBudgetAlert = ApiEndpoint(
    'PATCH',
    '/budget-alerts/{id}',
    requiresAuth: true,
  );

  // Round 2: Recurring rules.
  static const ApiEndpoint listRecurringRules = ApiEndpoint(
    'GET',
    '/recurring-rules',
    requiresAuth: true,
  );
  static const ApiEndpoint createRecurringRule = ApiEndpoint(
    'POST',
    '/recurring-rules',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint deleteRecurringRule = ApiEndpoint(
    'DELETE',
    '/recurring-rules/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint getRecurringRule = ApiEndpoint(
    'GET',
    '/recurring-rules/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateRecurringRule = ApiEndpoint(
    'PATCH',
    '/recurring-rules/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint pauseRecurringRule = ApiEndpoint(
    'POST',
    '/recurring-rules/{id}/pause',
    requiresAuth: true,
  );
  static const ApiEndpoint resumeRecurringRule = ApiEndpoint(
    'POST',
    '/recurring-rules/{id}/resume',
    requiresAuth: true,
  );
  static const ApiEndpoint skipNextRecurring = ApiEndpoint(
    'POST',
    '/recurring-rules/{id}/skip-next',
    requiresAuth: true,
  );
  static const ApiEndpoint stopRecurringRule = ApiEndpoint(
    'POST',
    '/recurring-rules/{id}/stop',
    requiresAuth: true,
  );
  static const ApiEndpoint recurringOccurrenceAction = ApiEndpoint(
    'POST',
    '/recurring-occurrences/{id}/actions',
    requiresAuth: true,
    idempotent: true,
  );

  // Round 2: Bills.
  static const ApiEndpoint listBills = ApiEndpoint(
    'GET',
    '/bills',
    requiresAuth: true,
  );
  static const ApiEndpoint createBill = ApiEndpoint(
    'POST',
    '/bills',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint getBill = ApiEndpoint(
    'GET',
    '/bills/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateBill = ApiEndpoint(
    'PATCH',
    '/bills/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint markBillPaid = ApiEndpoint(
    'POST',
    '/bills/{id}/mark-paid',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint billPaymentCandidates = ApiEndpoint(
    'GET',
    '/bills/{id}/payment-candidates',
    requiresAuth: true,
  );
  static const ApiEndpoint skipBill = ApiEndpoint(
    'POST',
    '/bills/{id}/skip',
    requiresAuth: true,
  );

  // Round 2: Planning calendar.
  static const ApiEndpoint planningCalendar = ApiEndpoint(
    'GET',
    '/calendar',
    requiresAuth: true,
  );

  // Round 2: Subscriptions.
  static const ApiEndpoint listSubscriptions = ApiEndpoint(
    'GET',
    '/subscriptions',
    requiresAuth: true,
  );
  static const ApiEndpoint createSubscription = ApiEndpoint(
    'POST',
    '/subscriptions',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint listSubscriptionDetections = ApiEndpoint(
    'GET',
    '/subscriptions/detections',
    requiresAuth: true,
  );
  static const ApiEndpoint refreshSubscriptionDetections = ApiEndpoint(
    'POST',
    '/subscriptions/detections/refresh',
    requiresAuth: true,
  );
  static const ApiEndpoint confirmSubscriptionDetection = ApiEndpoint(
    'POST',
    '/subscriptions/detections/{id}/confirm',
    requiresAuth: true,
  );
  static const ApiEndpoint dismissSubscriptionDetection = ApiEndpoint(
    'POST',
    '/subscriptions/detections/{id}/dismiss',
    requiresAuth: true,
  );
  static const ApiEndpoint subscriptionsSummary = ApiEndpoint(
    'GET',
    '/subscriptions/summary',
    requiresAuth: true,
  );
  static const ApiEndpoint getSubscription = ApiEndpoint(
    'GET',
    '/subscriptions/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateSubscription = ApiEndpoint(
    'PATCH',
    '/subscriptions/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint subscriptionCancellationStarted = ApiEndpoint(
    'POST',
    '/subscriptions/{id}/cancellation-started',
    requiresAuth: true,
  );
  static const ApiEndpoint subscriptionCancelled = ApiEndpoint(
    'POST',
    '/subscriptions/{id}/cancelled',
    requiresAuth: true,
  );
  static const ApiEndpoint pauseSubscription = ApiEndpoint(
    'POST',
    '/subscriptions/{id}/pause',
    requiresAuth: true,
  );
  static const ApiEndpoint recordSubscriptionPayment = ApiEndpoint(
    'POST',
    '/subscriptions/{id}/payments',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint reactivateSubscription = ApiEndpoint(
    'POST',
    '/subscriptions/{id}/reactivate',
    requiresAuth: true,
  );
  static const ApiEndpoint resumeSubscription = ApiEndpoint(
    'POST',
    '/subscriptions/{id}/resume',
    requiresAuth: true,
  );
  static const ApiEndpoint verifySubscription = ApiEndpoint(
    'POST',
    '/subscriptions/{id}/verify',
    requiresAuth: true,
  );

  // Round 2: Goals.
  static const ApiEndpoint listGoals = ApiEndpoint(
    'GET',
    '/goals',
    requiresAuth: true,
  );
  static const ApiEndpoint createGoal = ApiEndpoint(
    'POST',
    '/goals',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint deleteGoal = ApiEndpoint(
    'DELETE',
    '/goals/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint getGoal = ApiEndpoint(
    'GET',
    '/goals/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateGoal = ApiEndpoint(
    'PATCH',
    '/goals/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint achieveGoal = ApiEndpoint(
    'POST',
    '/goals/{id}/achieve',
    requiresAuth: true,
  );
  static const ApiEndpoint cancelGoal = ApiEndpoint(
    'POST',
    '/goals/{id}/cancel',
    requiresAuth: true,
  );
  static const ApiEndpoint listGoalContributions = ApiEndpoint(
    'GET',
    '/goals/{id}/contributions',
    requiresAuth: true,
  );
  static const ApiEndpoint addGoalContribution = ApiEndpoint(
    'POST',
    '/goals/{id}/contributions',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint voidGoalContribution = ApiEndpoint(
    'POST',
    '/goals/{id}/contributions/{contributionId}/void',
    requiresAuth: true,
  );
  static const ApiEndpoint exportGoal = ApiEndpoint(
    'GET',
    '/goals/{id}/export',
    requiresAuth: true,
  );
  static const ApiEndpoint goalForecast = ApiEndpoint(
    'GET',
    '/goals/{id}/forecast',
    requiresAuth: true,
  );
  static const ApiEndpoint addGoalMember = ApiEndpoint(
    'POST',
    '/goals/{id}/members',
    requiresAuth: true,
  );
  static const ApiEndpoint removeGoalMember = ApiEndpoint(
    'DELETE',
    '/goals/{id}/members/{userId}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateGoalMember = ApiEndpoint(
    'PATCH',
    '/goals/{id}/members/{userId}',
    requiresAuth: true,
  );
  static const ApiEndpoint pauseGoal = ApiEndpoint(
    'POST',
    '/goals/{id}/pause',
    requiresAuth: true,
  );
  static const ApiEndpoint resumeGoal = ApiEndpoint(
    'POST',
    '/goals/{id}/resume',
    requiresAuth: true,
  );

  // Round 2: People: friends and groups (pickers).
  static const ApiEndpoint listFriends = ApiEndpoint(
    'GET',
    '/connections',
    requiresAuth: true,
  );
  static const ApiEndpoint listGroups = ApiEndpoint(
    'GET',
    '/groups',
    requiresAuth: true,
  );
  static const ApiEndpoint getGroup = ApiEndpoint(
    'GET',
    '/groups/{id}',
    requiresAuth: true,
  );

  // Round 3 (adoption): bill and budget lifecycle, labels, subscriptions, goals, limits.
  static const ApiEndpoint pauseBill = ApiEndpoint(
    'POST',
    '/bills/{id}/pause',
    requiresAuth: true,
  );
  static const ApiEndpoint resumeBill = ApiEndpoint(
    'POST',
    '/bills/{id}/resume',
    requiresAuth: true,
  );
  static const ApiEndpoint archiveBill = ApiEndpoint(
    'POST',
    '/bills/{id}/archive',
    requiresAuth: true,
  );
  static const ApiEndpoint restoreBill = ApiEndpoint(
    'POST',
    '/bills/{id}/restore',
    requiresAuth: true,
  );
  static const ApiEndpoint restoreBudget = ApiEndpoint(
    'POST',
    '/budgets/{id}/restore',
    requiresAuth: true,
  );
  static const ApiEndpoint getCategory = ApiEndpoint(
    'GET',
    '/categories/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint applySavedCategoryRule = ApiEndpoint(
    'POST',
    '/category-rules/{id}/apply',
    requiresAuth: true,
  );
  static const ApiEndpoint removeMerchantAlias = ApiEndpoint(
    'POST',
    '/merchants/aliases/remove',
    requiresAuth: true,
  );
  static const ApiEndpoint previewMerchantMerge = ApiEndpoint(
    'POST',
    '/merchants/merge/preview',
    requiresAuth: true,
  );
  static const ApiEndpoint subscriptionPaymentCandidates = ApiEndpoint(
    'GET',
    '/subscriptions/{id}/payment-candidates',
    requiresAuth: true,
  );
  static const ApiEndpoint unlinkSubscriptionPayment = ApiEndpoint(
    'DELETE',
    '/subscriptions/{id}/payments/{transactionId}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateSubscriptionChecklistItem = ApiEndpoint(
    'PATCH',
    '/subscriptions/{id}/cancellation-checklist/{index}',
    requiresAuth: true,
  );
  static const ApiEndpoint recordGoalContribution = ApiEndpoint(
    'POST',
    '/goals/{id}/contributions/{contributionId}/record',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint getLimits = ApiEndpoint(
    'GET',
    '/limits',
    requiresAuth: true,
  );

  // Round 3: files (upload intent -> content -> complete; signed downloads).
  static const ApiEndpoint createUploadIntent = ApiEndpoint(
    'POST',
    '/files/upload-intent',
    requiresAuth: true,
  );
  static const ApiEndpoint uploadFileContent = ApiEndpoint(
    'PUT',
    '/files/{fileId}/content',
    requiresAuth: true,
  );
  static const ApiEndpoint completeFileUpload = ApiEndpoint(
    'POST',
    '/files/{fileId}/complete',
    requiresAuth: true,
  );
  static const ApiEndpoint getFile = ApiEndpoint(
    'GET',
    '/files/{fileId}',
    requiresAuth: true,
  );
  static const ApiEndpoint fileAccess = ApiEndpoint(
    'GET',
    '/files/{fileId}/access',
    requiresAuth: true,
  );
  static const ApiEndpoint downloadFile = ApiEndpoint(
    'GET',
    '/files/{fileId}/content',
    requiresAuth: false,
  );
  static const ApiEndpoint deleteFile = ApiEndpoint(
    'DELETE',
    '/files/{fileId}',
    requiresAuth: true,
  );
  static const ApiEndpoint addAttachment = ApiEndpoint(
    'POST',
    '/transactions/{id}/attachments',
    requiresAuth: true,
  );

  // Round 3: receipts (reviewed by hand; never POST /receipts/{id}/process).
  static const ApiEndpoint listReceipts = ApiEndpoint(
    'GET',
    '/receipts',
    requiresAuth: true,
  );
  static const ApiEndpoint createReceipt = ApiEndpoint(
    'POST',
    '/receipts',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint getReceipt = ApiEndpoint(
    'GET',
    '/receipts/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint reviewReceipt = ApiEndpoint(
    'PATCH',
    '/receipts/{id}/review',
    requiresAuth: true,
  );
  static const ApiEndpoint receiptMatchCandidates = ApiEndpoint(
    'GET',
    '/receipts/{id}/match-candidates',
    requiresAuth: true,
  );
  static const ApiEndpoint matchReceipt = ApiEndpoint(
    'POST',
    '/receipts/{id}/match-transaction',
    requiresAuth: true,
  );
  static const ApiEndpoint receiptCreateTransaction = ApiEndpoint(
    'POST',
    '/receipts/{id}/create-transaction',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint unlinkReceipt = ApiEndpoint(
    'POST',
    '/receipts/{id}/unlink',
    requiresAuth: true,
  );
  static const ApiEndpoint discardReceipt = ApiEndpoint(
    'POST',
    '/receipts/{id}/discard',
    requiresAuth: true,
  );
  static const ApiEndpoint restoreReceipt = ApiEndpoint(
    'POST',
    '/receipts/{id}/restore',
    requiresAuth: true,
  );

  // Round 3: statement imports (CSV, XLSX, OFX).
  static const ApiEndpoint listImports = ApiEndpoint(
    'GET',
    '/imports',
    requiresAuth: true,
  );
  static const ApiEndpoint createImport = ApiEndpoint(
    'POST',
    '/imports',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint getImport = ApiEndpoint(
    'GET',
    '/imports/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateImportMapping = ApiEndpoint(
    'PATCH',
    '/imports/{id}/mapping',
    requiresAuth: true,
  );
  static const ApiEndpoint importRows = ApiEndpoint(
    'GET',
    '/imports/{id}/rows',
    requiresAuth: true,
  );
  static const ApiEndpoint updateImportRow = ApiEndpoint(
    'PATCH',
    '/imports/{id}/rows/{rowId}',
    requiresAuth: true,
  );
  static const ApiEndpoint confirmImport = ApiEndpoint(
    'POST',
    '/imports/{id}/confirm',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint cancelImport = ApiEndpoint(
    'POST',
    '/imports/{id}/cancel',
    requiresAuth: true,
  );
  static const ApiEndpoint retryFailedImport = ApiEndpoint(
    'POST',
    '/imports/{id}/retry-failed',
    requiresAuth: true,
  );
  static const ApiEndpoint rollbackImport = ApiEndpoint(
    'POST',
    '/imports/{id}/rollback',
    requiresAuth: true,
  );

  // Round 3: reconciliation.
  static const ApiEndpoint listReconciliations = ApiEndpoint(
    'GET',
    '/accounts/{id}/reconciliations',
    requiresAuth: true,
  );
  static const ApiEndpoint createReconciliation = ApiEndpoint(
    'POST',
    '/accounts/{id}/reconciliations',
    requiresAuth: true,
  );
  static const ApiEndpoint reconciliationCandidates = ApiEndpoint(
    'GET',
    '/reconciliation/candidates',
    requiresAuth: true,
  );
  static const ApiEndpoint listReconciliationMatches = ApiEndpoint(
    'GET',
    '/reconciliation/matches',
    requiresAuth: true,
  );
  static const ApiEndpoint createReconciliationMatch = ApiEndpoint(
    'POST',
    '/reconciliation/matches',
    requiresAuth: true,
  );
  static const ApiEndpoint deleteReconciliationMatch = ApiEndpoint(
    'DELETE',
    '/reconciliation/matches/{id}',
    requiresAuth: true,
  );

  // Cash Drawer: counts, envelopes, ATM shortcuts and the cash leak.
  static const ApiEndpoint cashDrawerList = ApiEndpoint(
    'GET',
    '/cash-drawer',
    requiresAuth: true,
  );
  static const ApiEndpoint cashDrawerGet = ApiEndpoint(
    'GET',
    '/cash-drawer/accounts/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint cashDrawerSettingsUpdate = ApiEndpoint(
    'PATCH',
    '/cash-drawer/accounts/{id}/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint cashDenominationsGet = ApiEndpoint(
    'GET',
    '/cash-denominations',
    requiresAuth: true,
  );
  static const ApiEndpoint cashDenominationsUpdate = ApiEndpoint(
    'PUT',
    '/cash-denominations/{currency}',
    requiresAuth: true,
  );
  static const ApiEndpoint cashCountsCreate = ApiEndpoint(
    'POST',
    '/cash-drawer/accounts/{id}/counts',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint cashCountsList = ApiEndpoint(
    'GET',
    '/cash-drawer/accounts/{id}/counts',
    requiresAuth: true,
  );
  static const ApiEndpoint cashCountsGet = ApiEndpoint(
    'GET',
    '/cash-drawer/counts/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint cashCountsResolve = ApiEndpoint(
    'POST',
    '/cash-drawer/counts/{id}/resolve',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint cashEnvelopesBoard = ApiEndpoint(
    'GET',
    '/cash-drawer/accounts/{id}/envelopes',
    requiresAuth: true,
  );
  static const ApiEndpoint cashEnvelopesCreate = ApiEndpoint(
    'POST',
    '/cash-drawer/accounts/{id}/envelopes',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint cashEnvelopesUpdate = ApiEndpoint(
    'PATCH',
    '/cash-drawer/envelopes/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint cashEnvelopesArchive = ApiEndpoint(
    'POST',
    '/cash-drawer/envelopes/{id}/archive',
    requiresAuth: true,
  );
  static const ApiEndpoint cashEnvelopesSplit = ApiEndpoint(
    'POST',
    '/cash-drawer/accounts/{id}/envelopes/split',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint cashEnvelopeMovesCreate = ApiEndpoint(
    'POST',
    '/cash-drawer/accounts/{id}/envelope-moves',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint cashDrawerExpensesCreate = ApiEndpoint(
    'POST',
    '/cash-drawer/accounts/{id}/expenses',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint cashDrawerTransactionEnvelope = ApiEndpoint(
    'PUT',
    '/cash-drawer/transactions/{id}/envelope',
    requiresAuth: true,
  );
  static const ApiEndpoint cashDrawerEnvelopeTransactions = ApiEndpoint(
    'GET',
    '/cash-drawer/accounts/{id}/envelope-transactions',
    requiresAuth: true,
  );
  static const ApiEndpoint cashDrawerWithdraw = ApiEndpoint(
    'POST',
    '/cash-drawer/accounts/{id}/atm-withdrawals',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint cashDrawerDeposit = ApiEndpoint(
    'POST',
    '/cash-drawer/accounts/{id}/deposits',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint cashDrawerLeak = ApiEndpoint(
    'GET',
    '/cash-drawer/leak',
    requiresAuth: true,
  );

  // Automation Rules: rules, preview, apply-to-past runs, history and undo,
  // and group proposals.
  static const ApiEndpoint automationRulesList = ApiEndpoint(
    'GET',
    '/automation/rules',
    requiresAuth: true,
  );
  static const ApiEndpoint automationRulesCreate = ApiEndpoint(
    'POST',
    '/automation/rules',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint automationRulesGet = ApiEndpoint(
    'GET',
    '/automation/rules/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint automationRulesUpdate = ApiEndpoint(
    'PATCH',
    '/automation/rules/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint automationRulesDelete = ApiEndpoint(
    'DELETE',
    '/automation/rules/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint automationRulesDuplicate = ApiEndpoint(
    'POST',
    '/automation/rules/{id}/duplicate',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint automationRulesReorder = ApiEndpoint(
    'POST',
    '/automation/rules/reorder',
    requiresAuth: true,
  );
  static const ApiEndpoint automationPreview = ApiEndpoint(
    'POST',
    '/automation/preview',
    requiresAuth: true,
  );
  static const ApiEndpoint automationRunsCreate = ApiEndpoint(
    'POST',
    '/automation/rules/{id}/runs',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint automationRunsList = ApiEndpoint(
    'GET',
    '/automation/runs',
    requiresAuth: true,
  );
  static const ApiEndpoint automationRunsGet = ApiEndpoint(
    'GET',
    '/automation/runs/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint automationRunsCancel = ApiEndpoint(
    'POST',
    '/automation/runs/{id}/cancel',
    requiresAuth: true,
  );
  static const ApiEndpoint automationRunsUndo = ApiEndpoint(
    'POST',
    '/automation/runs/{id}/undo',
    requiresAuth: true,
  );
  static const ApiEndpoint automationHistory = ApiEndpoint(
    'GET',
    '/automation/transactions/{id}/history',
    requiresAuth: true,
  );
  static const ApiEndpoint automationUndoTransaction = ApiEndpoint(
    'POST',
    '/automation/transactions/{id}/undo',
    requiresAuth: true,
  );
  static const ApiEndpoint automationSuggestionsList = ApiEndpoint(
    'GET',
    '/automation/suggestions',
    requiresAuth: true,
  );
  static const ApiEndpoint automationSuggestionsConfirm = ApiEndpoint(
    'POST',
    '/automation/suggestions/{id}/confirm',
    requiresAuth: true,
  );
  static const ApiEndpoint automationSuggestionsDismiss = ApiEndpoint(
    'POST',
    '/automation/suggestions/{id}/dismiss',
    requiresAuth: true,
  );

  // Round 3: analytics (one currency at a time; never summed across currencies).
  static const ApiEndpoint analyticsCashFlow = ApiEndpoint(
    'GET',
    '/analytics/cash-flow',
    requiresAuth: true,
  );
  static const ApiEndpoint analyticsCategories = ApiEndpoint(
    'GET',
    '/analytics/categories',
    requiresAuth: true,
  );
  static const ApiEndpoint analyticsExpenses = ApiEndpoint(
    'GET',
    '/analytics/expenses',
    requiresAuth: true,
  );
  static const ApiEndpoint analyticsIncome = ApiEndpoint(
    'GET',
    '/analytics/income',
    requiresAuth: true,
  );
  static const ApiEndpoint analyticsPaymentMethods = ApiEndpoint(
    'GET',
    '/analytics/payment-methods',
    requiresAuth: true,
  );
  static const ApiEndpoint analyticsMerchants = ApiEndpoint(
    'GET',
    '/analytics/merchants',
    requiresAuth: true,
  );
  static const ApiEndpoint analyticsBudgets = ApiEndpoint(
    'GET',
    '/analytics/budgets',
    requiresAuth: true,
  );
  static const ApiEndpoint analyticsGoals = ApiEndpoint(
    'GET',
    '/analytics/goals',
    requiresAuth: true,
  );
  static const ApiEndpoint analyticsSubscriptions = ApiEndpoint(
    'GET',
    '/analytics/subscriptions',
    requiresAuth: true,
  );
  static const ApiEndpoint analyticsRecurring = ApiEndpoint(
    'GET',
    '/analytics/recurring',
    requiresAuth: true,
  );
  static const ApiEndpoint analyticsCompare = ApiEndpoint(
    'GET',
    '/analytics/compare',
    requiresAuth: true,
  );

  // Round 3: reports and schedules.
  static const ApiEndpoint listReports = ApiEndpoint(
    'GET',
    '/reports',
    requiresAuth: true,
  );
  static const ApiEndpoint createReport = ApiEndpoint(
    'POST',
    '/reports',
    requiresAuth: true,
  );
  static const ApiEndpoint getReport = ApiEndpoint(
    'GET',
    '/reports/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint downloadReport = ApiEndpoint(
    'GET',
    '/reports/{id}/download',
    requiresAuth: true,
  );
  static const ApiEndpoint listReportSchedules = ApiEndpoint(
    'GET',
    '/reports/schedules',
    requiresAuth: true,
  );
  static const ApiEndpoint createReportSchedule = ApiEndpoint(
    'POST',
    '/reports/schedules',
    requiresAuth: true,
  );
  static const ApiEndpoint deleteReportSchedule = ApiEndpoint(
    'DELETE',
    '/reports/schedules/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint getReportSchedule = ApiEndpoint(
    'GET',
    '/reports/schedules/{id}',
    requiresAuth: true,
  );

  // Round 3: exchange rates.
  static const ApiEndpoint listFxRates = ApiEndpoint(
    'GET',
    '/fx/rates',
    requiresAuth: true,
  );
  static const ApiEndpoint setFxRate = ApiEndpoint(
    'POST',
    '/fx/rates',
    requiresAuth: true,
  );
  static const ApiEndpoint deleteFxRate = ApiEndpoint(
    'DELETE',
    '/fx/rates/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint convertFx = ApiEndpoint(
    'GET',
    '/fx/convert',
    requiresAuth: true,
  );

  // Round 4 (adoption): single records, statement lines, report delete and schedule edits.
  static const ApiEndpoint getCategoryRule = ApiEndpoint(
    'GET',
    '/category-rules/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint getTag = ApiEndpoint(
    'GET',
    '/tags/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint accountStatementLines = ApiEndpoint(
    'GET',
    '/accounts/{id}/statement-lines',
    requiresAuth: true,
  );
  static const ApiEndpoint deleteReport = ApiEndpoint(
    'DELETE',
    '/reports/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateReportSchedule = ApiEndpoint(
    'PATCH',
    '/reports/schedules/{id}',
    requiresAuth: true,
  );

  // Contact discovery (FRND-003): hashed matching, consent both ways.
  static const ApiEndpoint contactDiscoveryStatus = ApiEndpoint(
    'GET',
    '/social/contacts/discovery',
    requiresAuth: true,
  );
  static const ApiEndpoint matchContacts = ApiEndpoint(
    'POST',
    '/social/contacts/match',
    requiresAuth: true,
  );

  // Round 4: friends (exact-username search, requests, blocks and mutes, profile).
  static const ApiEndpoint searchUsers = ApiEndpoint(
    'GET',
    '/users/search',
    requiresAuth: true,
  );
  static const ApiEndpoint listFriendRequests = ApiEndpoint(
    'GET',
    '/friend-requests',
    requiresAuth: true,
  );
  static const ApiEndpoint sendFriendRequest = ApiEndpoint(
    'POST',
    '/friend-requests',
    requiresAuth: true,
  );
  static const ApiEndpoint acceptFriendRequest = ApiEndpoint(
    'POST',
    '/friend-requests/{id}/accept',
    requiresAuth: true,
  );
  static const ApiEndpoint declineFriendRequest = ApiEndpoint(
    'POST',
    '/friend-requests/{id}/decline',
    requiresAuth: true,
  );
  static const ApiEndpoint cancelFriendRequest = ApiEndpoint(
    'POST',
    '/friend-requests/{id}/cancel',
    requiresAuth: true,
  );
  static const ApiEndpoint removeFriend = ApiEndpoint(
    'DELETE',
    '/connections/{userId}',
    requiresAuth: true,
  );
  static const ApiEndpoint blockUser = ApiEndpoint(
    'POST',
    '/users/{userId}/block',
    requiresAuth: true,
  );
  static const ApiEndpoint unblockUser = ApiEndpoint(
    'DELETE',
    '/users/{userId}/block',
    requiresAuth: true,
  );
  static const ApiEndpoint muteUser = ApiEndpoint(
    'POST',
    '/users/{userId}/mute',
    requiresAuth: true,
  );
  static const ApiEndpoint listBlocks = ApiEndpoint(
    'GET',
    '/blocks',
    requiresAuth: true,
  );
  static const ApiEndpoint listMutes = ApiEndpoint(
    'GET',
    '/mutes',
    requiresAuth: true,
  );
  static const ApiEndpoint updateProfile = ApiEndpoint(
    'PATCH',
    '/me',
    requiresAuth: true,
  );

  // Round 4: groups (settings, members, invitations, join requests, activity).
  static const ApiEndpoint createGroup = ApiEndpoint(
    'POST',
    '/groups',
    requiresAuth: true,
  );
  static const ApiEndpoint updateGroup = ApiEndpoint(
    'PATCH',
    '/groups/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint deleteGroup = ApiEndpoint(
    'DELETE',
    '/groups/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint archiveGroup = ApiEndpoint(
    'POST',
    '/groups/{id}/archive',
    requiresAuth: true,
  );
  static const ApiEndpoint restoreGroup = ApiEndpoint(
    'POST',
    '/groups/{id}/restore',
    requiresAuth: true,
  );
  static const ApiEndpoint transferGroupOwnership = ApiEndpoint(
    'POST',
    '/groups/{id}/transfer-ownership',
    requiresAuth: true,
  );
  static const ApiEndpoint groupActivity = ApiEndpoint(
    'GET',
    '/groups/{id}/activity',
    requiresAuth: true,
  );
  static const ApiEndpoint addGroupMember = ApiEndpoint(
    'POST',
    '/groups/{id}/members',
    requiresAuth: true,
  );
  static const ApiEndpoint updateGroupMember = ApiEndpoint(
    'PATCH',
    '/groups/{id}/members/{userId}',
    requiresAuth: true,
  );
  static const ApiEndpoint removeGroupMember = ApiEndpoint(
    'DELETE',
    '/groups/{id}/members/{userId}',
    requiresAuth: true,
  );
  static const ApiEndpoint listGroupInvitations = ApiEndpoint(
    'GET',
    '/groups/{id}/invitations',
    requiresAuth: true,
  );
  static const ApiEndpoint createGroupInvitation = ApiEndpoint(
    'POST',
    '/groups/{id}/invitations',
    requiresAuth: true,
  );
  static const ApiEndpoint revokeGroupInvitation = ApiEndpoint(
    'DELETE',
    '/groups/{id}/invitations/{invitationId}',
    requiresAuth: true,
  );
  static const ApiEndpoint myGroupInvitations = ApiEndpoint(
    'GET',
    '/group-invitations',
    requiresAuth: true,
  );
  static const ApiEndpoint previewGroupInvitation = ApiEndpoint(
    'POST',
    '/group-invitations/preview',
    requiresAuth: true,
  );
  static const ApiEndpoint acceptGroupInvitationLink = ApiEndpoint(
    'POST',
    '/group-invitations/accept',
    requiresAuth: true,
  );
  static const ApiEndpoint acceptGroupInvitation = ApiEndpoint(
    'POST',
    '/group-invitations/{invitationId}/accept',
    requiresAuth: true,
  );
  static const ApiEndpoint declineGroupInvitation = ApiEndpoint(
    'POST',
    '/group-invitations/{invitationId}/decline',
    requiresAuth: true,
  );
  static const ApiEndpoint listGroupJoinRequests = ApiEndpoint(
    'GET',
    '/groups/{id}/join-requests',
    requiresAuth: true,
  );
  static const ApiEndpoint createGroupJoinRequest = ApiEndpoint(
    'POST',
    '/groups/{id}/join-requests',
    requiresAuth: true,
  );
  static const ApiEndpoint approveGroupJoinRequest = ApiEndpoint(
    'POST',
    '/groups/{id}/join-requests/{requestId}/approve',
    requiresAuth: true,
  );
  static const ApiEndpoint declineGroupJoinRequest = ApiEndpoint(
    'POST',
    '/groups/{id}/join-requests/{requestId}/decline',
    requiresAuth: true,
  );

  // Round 4: group money (expenses, balances, settlements, recurring shared expenses, reports).
  static const ApiEndpoint listGroupExpenses = ApiEndpoint(
    'GET',
    '/groups/{id}/expenses',
    requiresAuth: true,
  );
  static const ApiEndpoint createGroupExpense = ApiEndpoint(
    'POST',
    '/groups/{id}/expenses',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint getGroupExpense = ApiEndpoint(
    'GET',
    '/groups/{id}/expenses/{expenseId}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateGroupExpense = ApiEndpoint(
    'PATCH',
    '/groups/{id}/expenses/{expenseId}',
    requiresAuth: true,
  );
  static const ApiEndpoint deleteGroupExpense = ApiEndpoint(
    'DELETE',
    '/groups/{id}/expenses/{expenseId}',
    requiresAuth: true,
  );
  static const ApiEndpoint commentGroupExpense = ApiEndpoint(
    'POST',
    '/groups/{id}/expenses/{expenseId}/comments',
    requiresAuth: true,
  );
  static const ApiEndpoint disputeGroupExpense = ApiEndpoint(
    'POST',
    '/groups/{id}/expenses/{expenseId}/disputes',
    requiresAuth: true,
  );
  static const ApiEndpoint resolveGroupDispute = ApiEndpoint(
    'POST',
    '/groups/{id}/disputes/{disputeId}/resolve',
    requiresAuth: true,
  );
  static const ApiEndpoint recordGroupExpense = ApiEndpoint(
    'POST',
    '/groups/{id}/expenses/{expenseId}/my-record',
    requiresAuth: true,
  );
  static const ApiEndpoint groupBalances = ApiEndpoint(
    'GET',
    '/groups/{id}/balances',
    requiresAuth: true,
  );
  static const ApiEndpoint groupSettlementSuggestions = ApiEndpoint(
    'GET',
    '/groups/{id}/settlement-suggestions',
    requiresAuth: true,
  );
  static const ApiEndpoint listGroupSettlements = ApiEndpoint(
    'GET',
    '/groups/{id}/settlements',
    requiresAuth: true,
  );
  static const ApiEndpoint createGroupSettlement = ApiEndpoint(
    'POST',
    '/groups/{id}/settlements',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint getGroupSettlement = ApiEndpoint(
    'GET',
    '/groups/{id}/settlements/{settlementId}',
    requiresAuth: true,
  );
  static const ApiEndpoint confirmGroupSettlement = ApiEndpoint(
    'POST',
    '/groups/{id}/settlements/{settlementId}/confirm',
    requiresAuth: true,
  );
  static const ApiEndpoint disputeGroupSettlement = ApiEndpoint(
    'POST',
    '/groups/{id}/settlements/{settlementId}/dispute',
    requiresAuth: true,
  );
  static const ApiEndpoint markGroupSettlementPaid = ApiEndpoint(
    'POST',
    '/groups/{id}/settlements/{settlementId}/mark-paid',
    requiresAuth: true,
  );
  static const ApiEndpoint recordGroupSettlement = ApiEndpoint(
    'POST',
    '/groups/{id}/settlements/{settlementId}/record',
    requiresAuth: true,
  );
  static const ApiEndpoint unlinkGroupSettlement = ApiEndpoint(
    'POST',
    '/groups/{id}/settlements/{settlementId}/unlink',
    requiresAuth: true,
  );
  static const ApiEndpoint correctGroupSettlement = ApiEndpoint(
    'POST',
    '/groups/{id}/settlements/{settlementId}/correct',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint voidGroupSettlement = ApiEndpoint(
    'POST',
    '/groups/{id}/settlements/{settlementId}/void',
    requiresAuth: true,
  );
  static const ApiEndpoint listGroupRecurring = ApiEndpoint(
    'GET',
    '/groups/{id}/recurring-expenses',
    requiresAuth: true,
  );
  static const ApiEndpoint createGroupRecurring = ApiEndpoint(
    'POST',
    '/groups/{id}/recurring-expenses',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint getGroupRecurring = ApiEndpoint(
    'GET',
    '/groups/{id}/recurring-expenses/{ruleId}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateGroupRecurring = ApiEndpoint(
    'PATCH',
    '/groups/{id}/recurring-expenses/{ruleId}',
    requiresAuth: true,
  );
  static const ApiEndpoint pauseGroupRecurring = ApiEndpoint(
    'POST',
    '/groups/{id}/recurring-expenses/{ruleId}/pause',
    requiresAuth: true,
  );
  static const ApiEndpoint resumeGroupRecurring = ApiEndpoint(
    'POST',
    '/groups/{id}/recurring-expenses/{ruleId}/resume',
    requiresAuth: true,
  );
  static const ApiEndpoint stopGroupRecurring = ApiEndpoint(
    'POST',
    '/groups/{id}/recurring-expenses/{ruleId}/stop',
    requiresAuth: true,
  );
  static const ApiEndpoint addGroupRecurringOccurrence = ApiEndpoint(
    'POST',
    '/groups/{id}/recurring-expenses/{ruleId}/occurrences/{occurrenceId}/add',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint skipGroupRecurringOccurrence = ApiEndpoint(
    'POST',
    '/groups/{id}/recurring-expenses/{ruleId}/occurrences/{occurrenceId}/skip',
    requiresAuth: true,
  );
  static const ApiEndpoint groupReports = ApiEndpoint(
    'GET',
    '/groups/{id}/reports',
    requiresAuth: true,
  );
  static const ApiEndpoint exportGroup = ApiEndpoint(
    'GET',
    '/groups/{id}/export',
    requiresAuth: true,
  );

  // Round 5: communities, posts, comments and content reports.
  static const ApiEndpoint listCommunities = ApiEndpoint(
    'GET',
    '/communities',
    requiresAuth: true,
  );
  static const ApiEndpoint createCommunity = ApiEndpoint(
    'POST',
    '/communities',
    requiresAuth: true,
  );
  static const ApiEndpoint getCommunity = ApiEndpoint(
    'GET',
    '/communities/{ref}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateCommunity = ApiEndpoint(
    'PATCH',
    '/communities/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint archiveCommunity = ApiEndpoint(
    'POST',
    '/communities/{id}/archive',
    requiresAuth: true,
  );
  static const ApiEndpoint restoreCommunity = ApiEndpoint(
    'POST',
    '/communities/{id}/restore',
    requiresAuth: true,
  );
  static const ApiEndpoint transferCommunityOwnership = ApiEndpoint(
    'POST',
    '/communities/{id}/transfer-ownership',
    requiresAuth: true,
  );
  static const ApiEndpoint joinCommunity = ApiEndpoint(
    'POST',
    '/communities/{id}/join',
    requiresAuth: true,
  );
  static const ApiEndpoint leaveCommunity = ApiEndpoint(
    'POST',
    '/communities/{id}/leave',
    requiresAuth: true,
  );
  static const ApiEndpoint listCommunityMembers = ApiEndpoint(
    'GET',
    '/communities/{id}/members',
    requiresAuth: true,
  );
  static const ApiEndpoint updateCommunityMemberRole = ApiEndpoint(
    'PATCH',
    '/communities/{id}/members/{userId}',
    requiresAuth: true,
  );
  static const ApiEndpoint approveCommunityMember = ApiEndpoint(
    'POST',
    '/communities/{id}/members/{userId}/approve',
    requiresAuth: true,
  );
  static const ApiEndpoint rejectCommunityMember = ApiEndpoint(
    'POST',
    '/communities/{id}/members/{userId}/reject',
    requiresAuth: true,
  );
  static const ApiEndpoint listCommunityInvitations = ApiEndpoint(
    'GET',
    '/communities/{id}/invitations',
    requiresAuth: true,
  );
  static const ApiEndpoint createCommunityInvitation = ApiEndpoint(
    'POST',
    '/communities/{id}/invitations',
    requiresAuth: true,
  );
  static const ApiEndpoint revokeCommunityInvitation = ApiEndpoint(
    'DELETE',
    '/communities/{id}/invitations/{invitationId}',
    requiresAuth: true,
  );
  static const ApiEndpoint myCommunityInvitations = ApiEndpoint(
    'GET',
    '/community-invitations',
    requiresAuth: true,
  );
  static const ApiEndpoint previewCommunityInvitation = ApiEndpoint(
    'POST',
    '/community-invitations/preview',
    requiresAuth: true,
  );
  static const ApiEndpoint acceptCommunityInvitationLink = ApiEndpoint(
    'POST',
    '/community-invitations/accept',
    requiresAuth: true,
  );
  static const ApiEndpoint acceptCommunityInvitation = ApiEndpoint(
    'POST',
    '/community-invitations/{id}/accept',
    requiresAuth: true,
  );
  static const ApiEndpoint declineCommunityInvitation = ApiEndpoint(
    'POST',
    '/community-invitations/{id}/decline',
    requiresAuth: true,
  );
  static const ApiEndpoint listCommunityPosts = ApiEndpoint(
    'GET',
    '/communities/{id}/posts',
    requiresAuth: true,
  );
  static const ApiEndpoint createCommunityPost = ApiEndpoint(
    'POST',
    '/communities/{id}/posts',
    requiresAuth: true,
  );
  static const ApiEndpoint getPost = ApiEndpoint(
    'GET',
    '/posts/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updatePost = ApiEndpoint(
    'PATCH',
    '/posts/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint deletePost = ApiEndpoint(
    'DELETE',
    '/posts/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint createComment = ApiEndpoint(
    'POST',
    '/posts/{id}/comments',
    requiresAuth: true,
  );
  static const ApiEndpoint updateComment = ApiEndpoint(
    'PATCH',
    '/comments/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint deleteComment = ApiEndpoint(
    'DELETE',
    '/comments/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint votePoll = ApiEndpoint(
    'POST',
    '/posts/{id}/poll/votes',
    requiresAuth: true,
  );
  static const ApiEndpoint addPostReaction = ApiEndpoint(
    'POST',
    '/posts/{id}/reactions',
    requiresAuth: true,
  );
  static const ApiEndpoint removePostReaction = ApiEndpoint(
    'DELETE',
    '/posts/{id}/reactions/{kind}',
    requiresAuth: true,
  );
  static const ApiEndpoint addCommentReaction = ApiEndpoint(
    'POST',
    '/comments/{id}/reactions',
    requiresAuth: true,
  );
  static const ApiEndpoint removeCommentReaction = ApiEndpoint(
    'DELETE',
    '/comments/{id}/reactions/{kind}',
    requiresAuth: true,
  );
  static const ApiEndpoint reportPost = ApiEndpoint(
    'POST',
    '/posts/{id}/reports',
    requiresAuth: true,
  );
  static const ApiEndpoint createContentReport = ApiEndpoint(
    'POST',
    '/content-reports',
    requiresAuth: true,
  );
  static const ApiEndpoint myContentReports = ApiEndpoint(
    'GET',
    '/content-reports',
    requiresAuth: true,
  );

  // Round 5: moderation (community moderators and what affected the user; staff tools are web-only).
  static const ApiEndpoint communityModerationReports = ApiEndpoint(
    'GET',
    '/communities/{id}/moderation/reports',
    requiresAuth: true,
  );
  static const ApiEndpoint communityModerationAct = ApiEndpoint(
    'POST',
    '/communities/{id}/moderation/actions',
    requiresAuth: true,
  );
  static const ApiEndpoint communityModerationAppeals = ApiEndpoint(
    'GET',
    '/communities/{id}/moderation/appeals',
    requiresAuth: true,
  );
  static const ApiEndpoint communityModerationLog = ApiEndpoint(
    'GET',
    '/communities/{id}/moderation/actions',
    requiresAuth: true,
  );
  static const ApiEndpoint reverseModerationAction = ApiEndpoint(
    'POST',
    '/moderation/actions/{id}/reverse',
    requiresAuth: true,
  );
  static const ApiEndpoint decideModerationAppeal = ApiEndpoint(
    'POST',
    '/moderation/appeals/{id}/decide',
    requiresAuth: true,
  );
  static const ApiEndpoint myModeration = ApiEndpoint(
    'GET',
    '/me/moderation',
    requiresAuth: true,
  );
  static const ApiEndpoint myModerationAppeals = ApiEndpoint(
    'GET',
    '/me/moderation/appeals',
    requiresAuth: true,
  );
  static const ApiEndpoint appealModerationAction = ApiEndpoint(
    'POST',
    '/moderation/actions/{id}/appeals',
    requiresAuth: true,
  );

  // Round 5: challenges.
  static const ApiEndpoint listChallenges = ApiEndpoint(
    'GET',
    '/challenges',
    requiresAuth: true,
  );
  static const ApiEndpoint createChallenge = ApiEndpoint(
    'POST',
    '/challenges',
    requiresAuth: true,
  );
  static const ApiEndpoint getChallenge = ApiEndpoint(
    'GET',
    '/challenges/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint updateChallenge = ApiEndpoint(
    'PATCH',
    '/challenges/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint cancelChallenge = ApiEndpoint(
    'POST',
    '/challenges/{id}/cancel',
    requiresAuth: true,
  );
  static const ApiEndpoint joinChallenge = ApiEndpoint(
    'POST',
    '/challenges/{id}/join',
    requiresAuth: true,
  );
  static const ApiEndpoint leaveChallenge = ApiEndpoint(
    'POST',
    '/challenges/{id}/leave',
    requiresAuth: true,
  );
  static const ApiEndpoint updateChallengeParticipation = ApiEndpoint(
    'PATCH',
    '/challenges/{id}/participation',
    requiresAuth: true,
  );
  static const ApiEndpoint recordChallengeProgress = ApiEndpoint(
    'POST',
    '/challenges/{id}/progress',
    requiresAuth: true,
  );
  static const ApiEndpoint challengeLeaderboard = ApiEndpoint(
    'GET',
    '/challenges/{id}/leaderboard',
    requiresAuth: true,
  );

  // Round 5: notifications (in-app center and preferences).
  static const ApiEndpoint listNotifications = ApiEndpoint(
    'GET',
    '/notifications',
    requiresAuth: true,
  );
  static const ApiEndpoint updateNotification = ApiEndpoint(
    'PATCH',
    '/notifications/{notificationId}',
    requiresAuth: true,
  );
  static const ApiEndpoint readAllNotifications = ApiEndpoint(
    'POST',
    '/notifications/read-all',
    requiresAuth: true,
  );
  static const ApiEndpoint unreadNotificationCount = ApiEndpoint(
    'GET',
    '/notifications/unread-count',
    requiresAuth: true,
  );
  static const ApiEndpoint notificationPreferences = ApiEndpoint(
    'GET',
    '/notifications/preferences',
    requiresAuth: true,
  );
  static const ApiEndpoint updateNotificationPreferences = ApiEndpoint(
    'PATCH',
    '/notifications/preferences',
    requiresAuth: true,
  );

  // Mobile push (MOB-005): which channels the server can send, and this
  // account's registered phones and browsers (`core/push`).
  static const ApiEndpoint pushConfig = ApiEndpoint(
    'GET',
    '/notifications/push-config',
    requiresAuth: true,
  );
  static const ApiEndpoint listPushEndpoints = ApiEndpoint(
    'GET',
    '/me/push-endpoints',
    requiresAuth: true,
  );
  static const ApiEndpoint registerPushEndpoint = ApiEndpoint(
    'POST',
    '/me/push-endpoints',
    requiresAuth: true,
  );
  static const ApiEndpoint deletePushEndpoint = ApiEndpoint(
    'DELETE',
    '/me/push-endpoints/{endpointId}',
    requiresAuth: true,
  );

  // Round 5: integrations (the OAuth callback is handled by the web app).
  static const ApiEndpoint listIntegrations = ApiEndpoint(
    'GET',
    '/integrations',
    requiresAuth: true,
  );
  static const ApiEndpoint connectIntegration = ApiEndpoint(
    'POST',
    '/integrations/{ref}/connect',
    requiresAuth: true,
  );
  static const ApiEndpoint integrationStatus = ApiEndpoint(
    'GET',
    '/integrations/{ref}/status',
    requiresAuth: true,
  );
  static const ApiEndpoint syncIntegration = ApiEndpoint(
    'POST',
    '/integrations/{ref}/sync',
    requiresAuth: true,
  );
  static const ApiEndpoint disconnectIntegration = ApiEndpoint(
    'DELETE',
    '/integrations/{ref}',
    requiresAuth: true,
  );

  // Saved filters (transactions list and search; no update, no cap).
  static const ApiEndpoint listSavedFilters = ApiEndpoint(
    'GET',
    '/saved-filters',
    requiresAuth: true,
  );
  static const ApiEndpoint createSavedFilter = ApiEndpoint(
    'POST',
    '/saved-filters',
    requiresAuth: true,
  );
  static const ApiEndpoint deleteSavedFilter = ApiEndpoint(
    'DELETE',
    '/saved-filters/{id}',
    requiresAuth: true,
  );

  // Round 5: search and insights (deterministic insights only; no AI generation).
  static const ApiEndpoint search = ApiEndpoint(
    'GET',
    '/search',
    requiresAuth: true,
  );
  static const ApiEndpoint recentSearches = ApiEndpoint(
    'GET',
    '/search/recent',
    requiresAuth: true,
  );
  static const ApiEndpoint clearRecentSearches = ApiEndpoint(
    'DELETE',
    '/search/recent',
    requiresAuth: true,
  );
  static const ApiEndpoint listInsights = ApiEndpoint(
    'GET',
    '/insights',
    requiresAuth: true,
  );
  static const ApiEndpoint getInsight = ApiEndpoint(
    'GET',
    '/insights/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint actOnInsight = ApiEndpoint(
    'POST',
    '/insights/{id}/actions',
    requiresAuth: true,
  );
  static const ApiEndpoint insightFeedback = ApiEndpoint(
    'POST',
    '/insights/{id}/feedback',
    requiresAuth: true,
  );
  static const ApiEndpoint listInsightMutes = ApiEndpoint(
    'GET',
    '/insights/mutes',
    requiresAuth: true,
  );
  static const ApiEndpoint unmuteInsights = ApiEndpoint(
    'DELETE',
    '/insights/mutes',
    requiresAuth: true,
  );

  // Round 5: help and support.
  static const ApiEndpoint listSupportRequests = ApiEndpoint(
    'GET',
    '/support/requests',
    requiresAuth: true,
  );
  static const ApiEndpoint createSupportRequest = ApiEndpoint(
    'POST',
    '/support/requests',
    requiresAuth: true,
  );
  static const ApiEndpoint getSupportRequest = ApiEndpoint(
    'GET',
    '/support/requests/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint supportRequestMessages = ApiEndpoint(
    'GET',
    '/support/requests/{id}/messages',
    requiresAuth: true,
  );
  static const ApiEndpoint createSupportRequestMessage = ApiEndpoint(
    'POST',
    '/support/requests/{id}/messages',
    requiresAuth: true,
  );
  static const ApiEndpoint contactSupport = ApiEndpoint(
    'POST',
    '/support/contact',
    requiresAuth: false,
  );

  // Round 5: privacy, legal and data.
  static const ApiEndpoint legal = ApiEndpoint(
    'GET',
    '/legal',
    requiresAuth: false,
  );
  static const ApiEndpoint listConsents = ApiEndpoint(
    'GET',
    '/me/consents',
    requiresAuth: true,
  );
  static const ApiEndpoint grantConsent = ApiEndpoint(
    'POST',
    '/me/consents',
    requiresAuth: true,
  );
  static const ApiEndpoint revokeConsent = ApiEndpoint(
    'DELETE',
    '/me/consents/{consentType}',
    requiresAuth: true,
  );
  static const ApiEndpoint requestExport = ApiEndpoint(
    'POST',
    '/me/export',
    requiresAuth: true,
  );
  static const ApiEndpoint getExport = ApiEndpoint(
    'GET',
    '/me/export/{exportId}',
    requiresAuth: true,
  );
  static const ApiEndpoint listExports = ApiEndpoint(
    'GET',
    '/me/exports',
    requiresAuth: true,
  );
  static const ApiEndpoint deactivateAccount = ApiEndpoint(
    'POST',
    '/me/deactivate',
    requiresAuth: true,
  );
  static const ApiEndpoint requestDeletion = ApiEndpoint(
    'POST',
    '/me/deletion-request',
    requiresAuth: true,
  );
  static const ApiEndpoint deletionStatus = ApiEndpoint(
    'GET',
    '/me/deletion-request',
    requiresAuth: true,
  );
  static const ApiEndpoint cancelDeletion = ApiEndpoint(
    'DELETE',
    '/me/deletion-request',
    requiresAuth: true,
  );

  // Think Twice: the cooling-off wishlist (items, decisions, buddy,
  // rules, stats and the dashboard summary).
  static const ApiEndpoint thinkTwiceList = ApiEndpoint(
    'GET',
    '/think-twice/items',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceCreate = ApiEndpoint(
    'POST',
    '/think-twice/items',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint thinkTwiceGet = ApiEndpoint(
    'GET',
    '/think-twice/items/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceUpdate = ApiEndpoint(
    'PATCH',
    '/think-twice/items/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceRemove = ApiEndpoint(
    'DELETE',
    '/think-twice/items/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceDecision = ApiEndpoint(
    'GET',
    '/think-twice/items/{id}/decision',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceBuy = ApiEndpoint(
    'POST',
    '/think-twice/items/{id}/buy',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceSkip = ApiEndpoint(
    'POST',
    '/think-twice/items/{id}/skip',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwicePlan = ApiEndpoint(
    'POST',
    '/think-twice/items/{id}/plan',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceReopen = ApiEndpoint(
    'POST',
    '/think-twice/items/{id}/reopen',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceWait = ApiEndpoint(
    'POST',
    '/think-twice/items/{id}/wait',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceReview = ApiEndpoint(
    'POST',
    '/think-twice/items/{id}/review',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwicePurchaseMatches = ApiEndpoint(
    'GET',
    '/think-twice/items/{id}/purchase-matches',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceLink = ApiEndpoint(
    'POST',
    '/think-twice/items/{id}/link',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceUnlink = ApiEndpoint(
    'POST',
    '/think-twice/items/{id}/unlink',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwicePurchase = ApiEndpoint(
    'POST',
    '/think-twice/items/{id}/purchase',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint thinkTwiceBuddyAsk = ApiEndpoint(
    'POST',
    '/think-twice/items/{id}/buddy',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceBuddyWithdraw = ApiEndpoint(
    'DELETE',
    '/think-twice/items/{id}/buddy',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceBuddyShareDecision = ApiEndpoint(
    'PUT',
    '/think-twice/items/{id}/buddy/share-decision',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceBuddyRequests = ApiEndpoint(
    'GET',
    '/think-twice/buddy-requests',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceBuddyRequest = ApiEndpoint(
    'GET',
    '/think-twice/buddy-requests/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceBuddyAnswer = ApiEndpoint(
    'POST',
    '/think-twice/buddy-requests/{id}/answer',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceSettings = ApiEndpoint(
    'GET',
    '/think-twice/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceSettingsUpdate = ApiEndpoint(
    'PUT',
    '/think-twice/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceCategoryWaitSet = ApiEndpoint(
    'PUT',
    '/think-twice/settings/category-waits/{categoryId}',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceCategoryWaitDelete = ApiEndpoint(
    'DELETE',
    '/think-twice/settings/category-waits/{categoryId}',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceWaitPreview = ApiEndpoint(
    'GET',
    '/think-twice/wait-preview',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceStats = ApiEndpoint(
    'GET',
    '/think-twice/stats',
    requiresAuth: true,
  );
  static const ApiEndpoint thinkTwiceSummary = ApiEndpoint(
    'GET',
    '/think-twice/summary',
    requiresAuth: true,
  );

  // Lend & Borrow: one-to-one IOUs for money and things, confirmed by
  // both people (summary, IOUs, repayments, proposals, item loans, the
  // person view and moving a group balance). Montra never moves money.
  static const ApiEndpoint lendBorrowSummary = ApiEndpoint(
    'GET',
    '/lend-borrow/summary',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIous = ApiEndpoint(
    'GET',
    '/lend-borrow/ious',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIouCreate = ApiEndpoint(
    'POST',
    '/lend-borrow/ious',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint lendBorrowIouGet = ApiEndpoint(
    'GET',
    '/lend-borrow/ious/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIouUpdate = ApiEndpoint(
    'PATCH',
    '/lend-borrow/ious/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIouSend = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/send',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIouKeepPrivate = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/keep-private',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIouConfirm = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/confirm',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIouDecline = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/decline',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIouPropose = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/proposals',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowProposalAccept = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/proposals/{proposalId}/accept',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowProposalReject = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/proposals/{proposalId}/reject',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowProposalWithdraw = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/proposals/{proposalId}/withdraw',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowRepaymentCreate = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/repayments',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint lendBorrowRepaymentConfirm = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/repayments/{repaymentId}/confirm',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowRepaymentReject = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/repayments/{repaymentId}/reject',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowRepaymentLinkAccount = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/repayments/{repaymentId}/link-account',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIouLinkAccount = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/link-account',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIouForgive = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/forgive',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIouRemind = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/reminders',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIouMute = ApiEndpoint(
    'PUT',
    '/lend-borrow/ious/{id}/reminder-mute',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIouNote = ApiEndpoint(
    'PUT',
    '/lend-borrow/ious/{id}/note',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowGroupConversion = ApiEndpoint(
    'POST',
    '/lend-borrow/group-conversions',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint lendBorrowPerson = ApiEndpoint(
    'GET',
    '/lend-borrow/person',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowItems = ApiEndpoint(
    'GET',
    '/lend-borrow/items',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowItemCreate = ApiEndpoint(
    'POST',
    '/lend-borrow/items',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint lendBorrowItemGet = ApiEndpoint(
    'GET',
    '/lend-borrow/items/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowItemUpdate = ApiEndpoint(
    'PATCH',
    '/lend-borrow/items/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowItemAcknowledge = ApiEndpoint(
    'POST',
    '/lend-borrow/items/{id}/acknowledge',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowItemReturn = ApiEndpoint(
    'POST',
    '/lend-borrow/items/{id}/return',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowItemClose = ApiEndpoint(
    'POST',
    '/lend-borrow/items/{id}/close',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowItemGiveAway = ApiEndpoint(
    'POST',
    '/lend-borrow/items/{id}/give-away',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowItemNote = ApiEndpoint(
    'PUT',
    '/lend-borrow/items/{id}/note',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIouDeclinedTransfer = ApiEndpoint(
    'POST',
    '/lend-borrow/ious/{id}/declined-transfer',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowIouLinkCandidates = ApiEndpoint(
    'GET',
    '/lend-borrow/ious/{id}/link-candidates',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowItemPropose = ApiEndpoint(
    'POST',
    '/lend-borrow/items/{id}/proposals',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowItemProposalAccept = ApiEndpoint(
    'POST',
    '/lend-borrow/items/{id}/proposals/{proposalId}/accept',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowItemProposalReject = ApiEndpoint(
    'POST',
    '/lend-borrow/items/{id}/proposals/{proposalId}/reject',
    requiresAuth: true,
  );
  static const ApiEndpoint lendBorrowItemProposalWithdraw = ApiEndpoint(
    'POST',
    '/lend-borrow/items/{id}/proposals/{proposalId}/withdraw',
    requiresAuth: true,
  );

  /// All endpoints, for contract tests.
  // Gift Register (§3.37): the private Shagun & Gift Register.
  static const ApiEndpoint giftRegisters = ApiEndpoint(
    'GET',
    '/gift-register/registers',
    requiresAuth: true,
  );
  static const ApiEndpoint giftRegisterGet = ApiEndpoint(
    'GET',
    '/gift-register',
    requiresAuth: true,
  );
  static const ApiEndpoint giftRegisterUpdate = ApiEndpoint(
    'PATCH',
    '/gift-register',
    requiresAuth: true,
  );
  static const ApiEndpoint giftCoEditorSet = ApiEndpoint(
    'PUT',
    '/gift-register/co-editor',
    requiresAuth: true,
  );
  static const ApiEndpoint giftCoEditorRemove = ApiEndpoint(
    'DELETE',
    '/gift-register/co-editor',
    requiresAuth: true,
  );
  static const ApiEndpoint giftRegisterLeave = ApiEndpoint(
    'POST',
    '/gift-register/registers/{id}/leave',
    requiresAuth: true,
  );
  static const ApiEndpoint giftCoEditorInvitationCancel = ApiEndpoint(
    'DELETE',
    '/gift-register/co-editor/invitation',
    requiresAuth: true,
  );
  static const ApiEndpoint giftInvitations = ApiEndpoint(
    'GET',
    '/gift-register/invitations',
    requiresAuth: true,
  );
  static const ApiEndpoint giftInvitationAccept = ApiEndpoint(
    'POST',
    '/gift-register/invitations/{id}/accept',
    requiresAuth: true,
  );
  static const ApiEndpoint giftInvitationDecline = ApiEndpoint(
    'POST',
    '/gift-register/invitations/{id}/decline',
    requiresAuth: true,
  );
  static const ApiEndpoint giftFamilies = ApiEndpoint(
    'GET',
    '/gift-register/families',
    requiresAuth: true,
  );
  static const ApiEndpoint giftFamilyCreate = ApiEndpoint(
    'POST',
    '/gift-register/families',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint giftFamilyGet = ApiEndpoint(
    'GET',
    '/gift-register/families/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint giftFamilyUpdate = ApiEndpoint(
    'PATCH',
    '/gift-register/families/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint giftFamilyDelete = ApiEndpoint(
    'DELETE',
    '/gift-register/families/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint giftFamilyArchive = ApiEndpoint(
    'POST',
    '/gift-register/families/{id}/archive',
    requiresAuth: true,
  );
  static const ApiEndpoint giftFamilyUnarchive = ApiEndpoint(
    'POST',
    '/gift-register/families/{id}/unarchive',
    requiresAuth: true,
  );
  static const ApiEndpoint giftEvents = ApiEndpoint(
    'GET',
    '/gift-register/events',
    requiresAuth: true,
  );
  static const ApiEndpoint giftEventCreate = ApiEndpoint(
    'POST',
    '/gift-register/events',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint giftEventGet = ApiEndpoint(
    'GET',
    '/gift-register/events/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint giftEventUpdate = ApiEndpoint(
    'PATCH',
    '/gift-register/events/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint giftEventDelete = ApiEndpoint(
    'DELETE',
    '/gift-register/events/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint giftEventMarkGiven = ApiEndpoint(
    'POST',
    '/gift-register/events/{id}/mark-given',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint giftEnvelopes = ApiEndpoint(
    'GET',
    '/gift-register/events/{id}/envelopes',
    requiresAuth: true,
  );
  static const ApiEndpoint giftEnvelopeAdd = ApiEndpoint(
    'POST',
    '/gift-register/events/{id}/envelopes',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint giftEnvelopeCount = ApiEndpoint(
    'POST',
    '/gift-register/events/{id}/envelopes/count',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint giftEnvelopeDeposit = ApiEndpoint(
    'POST',
    '/gift-register/events/{id}/envelopes/deposit',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint giftsList = ApiEndpoint(
    'GET',
    '/gift-register/gifts',
    requiresAuth: true,
  );
  static const ApiEndpoint giftCreate = ApiEndpoint(
    'POST',
    '/gift-register/gifts',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint giftGet = ApiEndpoint(
    'GET',
    '/gift-register/gifts/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint giftUpdate = ApiEndpoint(
    'PATCH',
    '/gift-register/gifts/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint giftDelete = ApiEndpoint(
    'DELETE',
    '/gift-register/gifts/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint giftVoid = ApiEndpoint(
    'POST',
    '/gift-register/gifts/{id}/void',
    requiresAuth: true,
  );
  static const ApiEndpoint giftRestore = ApiEndpoint(
    'POST',
    '/gift-register/gifts/{id}/restore',
    requiresAuth: true,
  );
  static const ApiEndpoint giftSeasons = ApiEndpoint(
    'GET',
    '/gift-register/seasons',
    requiresAuth: true,
  );
  static const ApiEndpoint giftSeasonCreate = ApiEndpoint(
    'POST',
    '/gift-register/seasons',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint giftSeasonGet = ApiEndpoint(
    'GET',
    '/gift-register/seasons/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint giftSeasonUpdate = ApiEndpoint(
    'PATCH',
    '/gift-register/seasons/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint giftSeasonDelete = ApiEndpoint(
    'DELETE',
    '/gift-register/seasons/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint giftSuggestion = ApiEndpoint(
    'GET',
    '/gift-register/suggestion',
    requiresAuth: true,
  );
  static const ApiEndpoint giftUpcoming = ApiEndpoint(
    'GET',
    '/gift-register/upcoming',
    requiresAuth: true,
  );
  static const ApiEndpoint giftExport = ApiEndpoint(
    'GET',
    '/gift-register/export',
    requiresAuth: true,
  );

  // Kitty — Group Pool: a group collects money into a pool held by one
  // member, spends from it and closes it fairly (cards, detail,
  // contributions, top-ups, cash counts, handovers, the close plan and
  // kitty settlements). Montra never holds or moves the money.
  static const ApiEndpoint kittiesMine = ApiEndpoint(
    'GET',
    '/kitties',
    requiresAuth: true,
  );
  static const ApiEndpoint kittiesHeld = ApiEndpoint(
    'GET',
    '/kitties/held',
    requiresAuth: true,
  );
  static const ApiEndpoint groupKitties = ApiEndpoint(
    'GET',
    '/groups/{id}/kitties',
    requiresAuth: true,
  );
  static const ApiEndpoint groupKittyCreate = ApiEndpoint(
    'POST',
    '/groups/{id}/kitties',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint kittyGet = ApiEndpoint(
    'GET',
    '/kitties/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyUpdate = ApiEndpoint(
    'PATCH',
    '/kitties/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyStart = ApiEndpoint(
    'POST',
    '/kitties/{id}/start',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyAcceptHolding = ApiEndpoint(
    'POST',
    '/kitties/{id}/accept-holding',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyDeclineHolding = ApiEndpoint(
    'POST',
    '/kitties/{id}/decline-holding',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyStartSpending = ApiEndpoint(
    'POST',
    '/kitties/{id}/start-spending',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyCancel = ApiEndpoint(
    'POST',
    '/kitties/{id}/cancel',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyApproveTreat = ApiEndpoint(
    'POST',
    '/kitties/{id}/approve-treat',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyDeclineTreat = ApiEndpoint(
    'POST',
    '/kitties/{id}/decline-treat',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyMovePosition = ApiEndpoint(
    'POST',
    '/kitties/{id}/move-position',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyAddMember = ApiEndpoint(
    'POST',
    '/kitties/{id}/members',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyHolderAccount = ApiEndpoint(
    'PUT',
    '/kitties/{id}/holder-account',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyContributionCreate = ApiEndpoint(
    'POST',
    '/kitties/{id}/contributions',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint kittyContributionConfirm = ApiEndpoint(
    'POST',
    '/kitties/{id}/contributions/{contributionId}/confirm',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyContributionDispute = ApiEndpoint(
    'POST',
    '/kitties/{id}/contributions/{contributionId}/dispute',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyContributionVoid = ApiEndpoint(
    'POST',
    '/kitties/{id}/contributions/{contributionId}/void',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyTopUpPreview = ApiEndpoint(
    'POST',
    '/kitties/{id}/top-ups/preview',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyTopUpCreate = ApiEndpoint(
    'POST',
    '/kitties/{id}/top-ups',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint kittyCashCountCreate = ApiEndpoint(
    'POST',
    '/kitties/{id}/cash-counts',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint kittyHandoverCreate = ApiEndpoint(
    'POST',
    '/kitties/{id}/handovers',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint kittyHandoverAccept = ApiEndpoint(
    'POST',
    '/kitties/{id}/handovers/{handoverId}/accept',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyHandoverDecline = ApiEndpoint(
    'POST',
    '/kitties/{id}/handovers/{handoverId}/decline',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyHandoverCancel = ApiEndpoint(
    'POST',
    '/kitties/{id}/handovers/{handoverId}/cancel',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyClosePlan = ApiEndpoint(
    'GET',
    '/kitties/{id}/close-plan',
    requiresAuth: true,
  );
  static const ApiEndpoint kittyClose = ApiEndpoint(
    'POST',
    '/kitties/{id}/close',
    requiresAuth: true,
  );
  static const ApiEndpoint kittySettlementReport = ApiEndpoint(
    'POST',
    '/kitties/{id}/settlements/{settlementId}/report',
    requiresAuth: true,
  );
  static const ApiEndpoint kittySettlementConfirm = ApiEndpoint(
    'POST',
    '/kitties/{id}/settlements/{settlementId}/confirm',
    requiresAuth: true,
  );
  static const ApiEndpoint kittySettlementDispute = ApiEndpoint(
    'POST',
    '/kitties/{id}/settlements/{settlementId}/dispute',
    requiresAuth: true,
  );
  static const ApiEndpoint kittySettlementWaive = ApiEndpoint(
    'POST',
    '/kitties/{id}/settlements/{settlementId}/waive',
    requiresAuth: true,
  );
  static const ApiEndpoint kittySettlementMove = ApiEndpoint(
    'POST',
    '/kitties/{id}/settlements/{settlementId}/move',
    requiresAuth: true,
  );

  // Import from Splitwise: a group admin reads a Splitwise group export
  // into a draft, maps its names to members, previews and confirms it (all
  // or nothing), and may undo it while nobody changed an imported record.
  static const ApiEndpoint groupSplitwiseImports = ApiEndpoint(
    'GET',
    '/groups/{id}/splitwise-imports',
    requiresAuth: true,
  );
  static const ApiEndpoint groupSplitwiseImportCreate = ApiEndpoint(
    'POST',
    '/groups/{id}/splitwise-imports',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint groupSplitwiseImportGet = ApiEndpoint(
    'GET',
    '/groups/{id}/splitwise-imports/{batchId}',
    requiresAuth: true,
  );
  static const ApiEndpoint groupSplitwiseImportUpdate = ApiEndpoint(
    'PATCH',
    '/groups/{id}/splitwise-imports/{batchId}',
    requiresAuth: true,
  );
  static const ApiEndpoint groupSplitwiseImportConfirm = ApiEndpoint(
    'POST',
    '/groups/{id}/splitwise-imports/{batchId}/confirm',
    requiresAuth: true,
  );
  static const ApiEndpoint groupSplitwiseImportUndo = ApiEndpoint(
    'POST',
    '/groups/{id}/splitwise-imports/{batchId}/undo',
    requiresAuth: true,
  );
  static const ApiEndpoint groupSplitwiseImportDiscard = ApiEndpoint(
    'POST',
    '/groups/{id}/splitwise-imports/{batchId}/discard',
    requiresAuth: true,
  );
  // Things I Own (§3.38): warranty, service and cost of ownership.
  static const ApiEndpoint ownedItems = ApiEndpoint(
    'GET',
    '/owned-items',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemCreate = ApiEndpoint(
    'POST',
    '/owned-items',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint ownedItemInventory = ApiEndpoint(
    'GET',
    '/owned-items/inventory',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemInventoryExport = ApiEndpoint(
    'POST',
    '/owned-items/inventory/exports',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint ownedItemInventoryExportAccess = ApiEndpoint(
    'POST',
    '/owned-items/inventory/exports/{file_id}/access',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemPrefill = ApiEndpoint(
    'GET',
    '/owned-items/prefill',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemRooms = ApiEndpoint(
    'GET',
    '/owned-items/rooms',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemSettings = ApiEndpoint(
    'GET',
    '/owned-items/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemSettingsUpdate = ApiEndpoint(
    'PUT',
    '/owned-items/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemSummary = ApiEndpoint(
    'GET',
    '/owned-items/summary',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemTrackPrompt = ApiEndpoint(
    'GET',
    '/owned-items/track-prompt',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemTrackPromptDismiss = ApiEndpoint(
    'POST',
    '/owned-items/track-prompt/dismissals',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemGet = ApiEndpoint(
    'GET',
    '/owned-items/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemUpdate = ApiEndpoint(
    'PATCH',
    '/owned-items/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemRepair = ApiEndpoint(
    'POST',
    '/owned-items/{id}/repair',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemBack = ApiEndpoint(
    'POST',
    '/owned-items/{id}/back',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemEnd = ApiEndpoint(
    'POST',
    '/owned-items/{id}/end',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint ownedItemCoverageAdd = ApiEndpoint(
    'POST',
    '/owned-items/{id}/coverages',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemCoverageUpdate = ApiEndpoint(
    'PUT',
    '/owned-items/{id}/coverages/{coverage_id}',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemCoverageRemove = ApiEndpoint(
    'DELETE',
    '/owned-items/{id}/coverages/{coverage_id}',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemDocumentAdd = ApiEndpoint(
    'POST',
    '/owned-items/{id}/documents',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemDocumentRemove = ApiEndpoint(
    'DELETE',
    '/owned-items/{id}/documents/{file_id}',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemScheduleAdd = ApiEndpoint(
    'POST',
    '/owned-items/{id}/schedules',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemScheduleUpdate = ApiEndpoint(
    'PUT',
    '/owned-items/{id}/schedules/{schedule_id}',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemScheduleRemove = ApiEndpoint(
    'DELETE',
    '/owned-items/{id}/schedules/{schedule_id}',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemServiceAdd = ApiEndpoint(
    'POST',
    '/owned-items/{id}/services',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint ownedItemServiceVoid = ApiEndpoint(
    'POST',
    '/owned-items/{id}/services/{service_id}/void',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemReadingAdd = ApiEndpoint(
    'POST',
    '/owned-items/{id}/readings',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint ownedItemCheckIn = ApiEndpoint(
    'POST',
    '/owned-items/{id}/check-ins',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint ownedItemUsageRemove = ApiEndpoint(
    'DELETE',
    '/owned-items/{id}/usage/{usage_id}',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemClaimOpen = ApiEndpoint(
    'POST',
    '/owned-items/{id}/claims',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemClaimUpdate = ApiEndpoint(
    'PATCH',
    '/owned-items/{id}/claims/{claim_id}',
    requiresAuth: true,
  );
  static const ApiEndpoint ownedItemClaimReplace = ApiEndpoint(
    'POST',
    '/owned-items/{id}/claims/{claim_id}/replacement',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint ownedItemClaimPackCreate = ApiEndpoint(
    'POST',
    '/owned-items/{id}/claim-packs',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint ownedItemClaimPackAccess = ApiEndpoint(
    'POST',
    '/owned-items/{id}/claim-packs/{pack_id}/access',
    requiresAuth: true,
  );
  // Shopping Lists (shopping-*).
  static const ApiEndpoint shoppingLists = ApiEndpoint(
    'GET',
    '/shopping/lists',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingListCreate = ApiEndpoint(
    'POST',
    '/shopping/lists',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint shoppingSuggestions = ApiEndpoint(
    'GET',
    '/shopping/suggestions',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingListGet = ApiEndpoint(
    'GET',
    '/shopping/lists/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingListUpdate = ApiEndpoint(
    'PATCH',
    '/shopping/lists/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingListDelete = ApiEndpoint(
    'DELETE',
    '/shopping/lists/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingListStart = ApiEndpoint(
    'POST',
    '/shopping/lists/{id}/start',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingListReopen = ApiEndpoint(
    'POST',
    '/shopping/lists/{id}/reopen',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingListArchive = ApiEndpoint(
    'POST',
    '/shopping/lists/{id}/archive',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingListRestore = ApiEndpoint(
    'POST',
    '/shopping/lists/{id}/restore',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingListFinish = ApiEndpoint(
    'POST',
    '/shopping/lists/{id}/finish',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingItemCreate = ApiEndpoint(
    'POST',
    '/shopping/lists/{id}/items',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint shoppingItemUpdate = ApiEndpoint(
    'PATCH',
    '/shopping/lists/{id}/items/{itemId}',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingItemDelete = ApiEndpoint(
    'DELETE',
    '/shopping/lists/{id}/items/{itemId}',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingItemTick = ApiEndpoint(
    'POST',
    '/shopping/lists/{id}/items/{itemId}/tick',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingMemberAdd = ApiEndpoint(
    'PUT',
    '/shopping/lists/{id}/members/{userId}',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingMemberRemove = ApiEndpoint(
    'DELETE',
    '/shopping/lists/{id}/members/{userId}',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingGroupShare = ApiEndpoint(
    'PUT',
    '/shopping/lists/{id}/group',
    requiresAuth: true,
  );
  static const ApiEndpoint shoppingGroupUnshare = ApiEndpoint(
    'DELETE',
    '/shopping/lists/{id}/group',
    requiresAuth: true,
  );
  // Cash-flow Forecast & Safe to Spend (forecast-*).
  static const ApiEndpoint forecastGet = ApiEndpoint(
    'GET',
    '/forecast',
    requiresAuth: true,
  );
  static const ApiEndpoint forecastWhatIf = ApiEndpoint(
    'POST',
    '/forecast/what-if',
    requiresAuth: true,
  );
  static const ApiEndpoint forecastSafeToSpend = ApiEndpoint(
    'GET',
    '/forecast/safe-to-spend',
    requiresAuth: true,
  );
  static const ApiEndpoint forecastPlannedList = ApiEndpoint(
    'GET',
    '/forecast/planned',
    requiresAuth: true,
  );
  static const ApiEndpoint forecastPlannedCreate = ApiEndpoint(
    'POST',
    '/forecast/planned',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint forecastPlannedGet = ApiEndpoint(
    'GET',
    '/forecast/planned/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint forecastPlannedUpdate = ApiEndpoint(
    'PATCH',
    '/forecast/planned/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint forecastPlannedDone = ApiEndpoint(
    'POST',
    '/forecast/planned/{id}/done',
    requiresAuth: true,
  );
  static const ApiEndpoint forecastPlannedReopen = ApiEndpoint(
    'POST',
    '/forecast/planned/{id}/reopen',
    requiresAuth: true,
  );
  static const ApiEndpoint forecastPlannedRemove = ApiEndpoint(
    'DELETE',
    '/forecast/planned/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint forecastPlannedLinkCandidates = ApiEndpoint(
    'GET',
    '/forecast/planned/{id}/link-candidates',
    requiresAuth: true,
  );
  static const ApiEndpoint forecastSettings = ApiEndpoint(
    'GET',
    '/forecast/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint forecastSettingsUpdate = ApiEndpoint(
    'PUT',
    '/forecast/settings',
    requiresAuth: true,
  );
  // Investments & Net Worth (investments-*, net-worth-*).
  static const ApiEndpoint investmentsPortfolio = ApiEndpoint(
    'GET',
    '/investments/portfolio',
    requiresAuth: true,
  );
  static const ApiEndpoint investmentsHoldings = ApiEndpoint(
    'GET',
    '/investments/holdings',
    requiresAuth: true,
  );
  static const ApiEndpoint investmentsHoldingCreate = ApiEndpoint(
    'POST',
    '/investments/holdings',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint investmentsCalculate = ApiEndpoint(
    'POST',
    '/investments/calculate',
    requiresAuth: true,
  );
  static const ApiEndpoint investmentsHoldingGet = ApiEndpoint(
    'GET',
    '/investments/holdings/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint investmentsHoldingUpdate = ApiEndpoint(
    'PATCH',
    '/investments/holdings/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint investmentsHoldingArchive = ApiEndpoint(
    'POST',
    '/investments/holdings/{id}/archive',
    requiresAuth: true,
  );
  static const ApiEndpoint investmentsHoldingRestore = ApiEndpoint(
    'POST',
    '/investments/holdings/{id}/restore',
    requiresAuth: true,
  );
  static const ApiEndpoint investmentsHoldingClose = ApiEndpoint(
    'POST',
    '/investments/holdings/{id}/close',
    requiresAuth: true,
  );
  static const ApiEndpoint investmentsHoldingMature = ApiEndpoint(
    'POST',
    '/investments/holdings/{id}/mature',
    requiresAuth: true,
  );
  static const ApiEndpoint investmentsFlowCreate = ApiEndpoint(
    'POST',
    '/investments/holdings/{id}/flows',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint investmentsFlowVoid = ApiEndpoint(
    'POST',
    '/investments/holdings/{id}/flows/{flowId}/void',
    requiresAuth: true,
  );
  static const ApiEndpoint investmentsValueCreate = ApiEndpoint(
    'POST',
    '/investments/holdings/{id}/values',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint investmentsValueVoid = ApiEndpoint(
    'POST',
    '/investments/holdings/{id}/values/{valueId}/void',
    requiresAuth: true,
  );
  static const ApiEndpoint investmentsLinkCandidates = ApiEndpoint(
    'GET',
    '/investments/holdings/{id}/link-candidates',
    requiresAuth: true,
  );
  static const ApiEndpoint investmentsSipSuggestions = ApiEndpoint(
    'GET',
    '/investments/holdings/{id}/sip-suggestions',
    requiresAuth: true,
  );
  static const ApiEndpoint investmentsSettings = ApiEndpoint(
    'GET',
    '/investments/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint investmentsSettingsUpdate = ApiEndpoint(
    'PUT',
    '/investments/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint netWorthTimeline = ApiEndpoint(
    'GET',
    '/net-worth',
    requiresAuth: true,
  );
  static const ApiEndpoint netWorthBreakdown = ApiEndpoint(
    'GET',
    '/net-worth/breakdown',
    requiresAuth: true,
  );
  // Insurance Tracker (insurance-*).
  static const ApiEndpoint insuranceOverview = ApiEndpoint(
    'GET',
    '/insurance/overview',
    requiresAuth: true,
  );
  static const ApiEndpoint insuranceSummary = ApiEndpoint(
    'GET',
    '/insurance/summary',
    requiresAuth: true,
  );
  static const ApiEndpoint insuranceCoverTargetSet = ApiEndpoint(
    'PUT',
    '/insurance/cover-targets',
    requiresAuth: true,
  );
  static const ApiEndpoint insurancePolicies = ApiEndpoint(
    'GET',
    '/insurance/policies',
    requiresAuth: true,
  );
  static const ApiEndpoint insurancePolicyCreate = ApiEndpoint(
    'POST',
    '/insurance/policies',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint insurancePolicyGet = ApiEndpoint(
    'GET',
    '/insurance/policies/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint insurancePolicyUpdate = ApiEndpoint(
    'PATCH',
    '/insurance/policies/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint insurancePolicyDelete = ApiEndpoint(
    'DELETE',
    '/insurance/policies/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint insurancePolicyReinstate = ApiEndpoint(
    'POST',
    '/insurance/policies/{id}/reinstate',
    requiresAuth: true,
  );
  static const ApiEndpoint insurancePolicyEnd = ApiEndpoint(
    'POST',
    '/insurance/policies/{id}/end',
    requiresAuth: true,
  );
  static const ApiEndpoint insurancePolicyReopen = ApiEndpoint(
    'POST',
    '/insurance/policies/{id}/reopen',
    requiresAuth: true,
  );
  static const ApiEndpoint insurancePolicyRenew = ApiEndpoint(
    'POST',
    '/insurance/policies/{id}/renew',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint insurancePremiumPay = ApiEndpoint(
    'POST',
    '/insurance/policies/{id}/premiums',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint insurancePremiumRemove = ApiEndpoint(
    'DELETE',
    '/insurance/policies/{id}/premiums/{paymentId}',
    requiresAuth: true,
  );
  static const ApiEndpoint insurancePremiumCandidates = ApiEndpoint(
    'GET',
    '/insurance/policies/{id}/premium-candidates',
    requiresAuth: true,
  );
  static const ApiEndpoint insuranceDocumentAttach = ApiEndpoint(
    'POST',
    '/insurance/policies/{id}/documents',
    requiresAuth: true,
  );
  static const ApiEndpoint insuranceDocumentDetach = ApiEndpoint(
    'DELETE',
    '/insurance/policies/{id}/documents/{fileId}',
    requiresAuth: true,
  );
  static const ApiEndpoint insuranceClaimCreate = ApiEndpoint(
    'POST',
    '/insurance/policies/{id}/claims',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint insuranceClaimUpdate = ApiEndpoint(
    'PATCH',
    '/insurance/claims/{claimId}',
    requiresAuth: true,
  );
  static const ApiEndpoint insuranceClaimDelete = ApiEndpoint(
    'DELETE',
    '/insurance/claims/{claimId}',
    requiresAuth: true,
  );
  static const ApiEndpoint insuranceClaimDocumentAttach = ApiEndpoint(
    'POST',
    '/insurance/claims/{claimId}/documents',
    requiresAuth: true,
  );
  static const ApiEndpoint insuranceClaimDocumentDetach = ApiEndpoint(
    'DELETE',
    '/insurance/claims/{claimId}/documents/{fileId}',
    requiresAuth: true,
  );
  static const ApiEndpoint insuranceSettings = ApiEndpoint(
    'GET',
    '/insurance/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint insuranceSettingsUpdate = ApiEndpoint(
    'PUT',
    '/insurance/settings',
    requiresAuth: true,
  );
  // Money Health Check (health-check-*).
  static const ApiEndpoint healthCheck = ApiEndpoint(
    'GET',
    '/health-check',
    requiresAuth: true,
  );
  static const ApiEndpoint healthCheckSummary = ApiEndpoint(
    'GET',
    '/health-check/summary',
    requiresAuth: true,
  );
  static const ApiEndpoint healthCheckMeasureHistory = ApiEndpoint(
    'GET',
    '/health-check/measures/{key}/history',
    requiresAuth: true,
  );
  static const ApiEndpoint healthCheckSnapshots = ApiEndpoint(
    'GET',
    '/health-check/snapshots',
    requiresAuth: true,
  );
  static const ApiEndpoint healthCheckSnapshotCreate = ApiEndpoint(
    'POST',
    '/health-check/snapshots',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint healthCheckSnapshotGet = ApiEndpoint(
    'GET',
    '/health-check/snapshots/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint healthCheckSettings = ApiEndpoint(
    'GET',
    '/health-check/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint healthCheckSettingsUpdate = ApiEndpoint(
    'PUT',
    '/health-check/settings',
    requiresAuth: true,
  );
  // Weekly Review (weekly-review-*).
  static const ApiEndpoint weeklyReview = ApiEndpoint(
    'GET',
    '/weekly-review',
    requiresAuth: true,
  );
  static const ApiEndpoint weeklyReviewSummary = ApiEndpoint(
    'GET',
    '/weekly-review/summary',
    requiresAuth: true,
  );
  static const ApiEndpoint weeklyReviewTaskSkip = ApiEndpoint(
    'POST',
    '/weekly-review/tasks/{code}/skip',
    requiresAuth: true,
  );
  static const ApiEndpoint weeklyReviewTaskUnskip = ApiEndpoint(
    'POST',
    '/weekly-review/tasks/{code}/unskip',
    requiresAuth: true,
  );
  static const ApiEndpoint weeklyReviewFinish = ApiEndpoint(
    'POST',
    '/weekly-review/finish',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint weeklyReviewHistory = ApiEndpoint(
    'GET',
    '/weekly-review/history',
    requiresAuth: true,
  );
  static const ApiEndpoint weeklyReviewRecord = ApiEndpoint(
    'GET',
    '/weekly-review/history/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint weeklyReviewNoteUpdate = ApiEndpoint(
    'PATCH',
    '/weekly-review/history/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint weeklyReviewSettings = ApiEndpoint(
    'GET',
    '/weekly-review/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint weeklyReviewSettingsUpdate = ApiEndpoint(
    'PUT',
    '/weekly-review/settings',
    requiresAuth: true,
  );
  // My Price Book (price-book-*).
  static const ApiEndpoint priceBookProducts = ApiEndpoint(
    'GET',
    '/price-book/products',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookProductCreate = ApiEndpoint(
    'POST',
    '/price-book/products',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint priceBookProductGet = ApiEndpoint(
    'GET',
    '/price-book/products/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookProductUpdate = ApiEndpoint(
    'PUT',
    '/price-book/products/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookProductArchive = ApiEndpoint(
    'POST',
    '/price-book/products/{id}/archive',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookPointsList = ApiEndpoint(
    'GET',
    '/price-book/products/{id}/points',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookProductRestore = ApiEndpoint(
    'POST',
    '/price-book/products/{id}/restore',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookPointCreate = ApiEndpoint(
    'POST',
    '/price-book/products/{id}/points',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint priceBookFuelFillCreate = ApiEndpoint(
    'POST',
    '/price-book/products/{id}/fuel-fills',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint priceBookPointUpdate = ApiEndpoint(
    'PATCH',
    '/price-book/points/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookPointDelete = ApiEndpoint(
    'DELETE',
    '/price-book/points/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookReceiptSuggestions = ApiEndpoint(
    'GET',
    '/price-book/receipts/{id}/suggestions',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookReceiptPoints = ApiEndpoint(
    'POST',
    '/price-book/receipts/{id}/points',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint priceBookInflation = ApiEndpoint(
    'GET',
    '/price-book/inflation',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookBenchmarkSet = ApiEndpoint(
    'PUT',
    '/price-book/inflation/benchmarks/{currency}',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookBenchmarkDelete = ApiEndpoint(
    'DELETE',
    '/price-book/inflation/benchmarks/{currency}',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookSnapshots = ApiEndpoint(
    'GET',
    '/price-book/inflation/snapshots',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookSnapshotCreate = ApiEndpoint(
    'POST',
    '/price-book/inflation/snapshots',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint priceBookSettings = ApiEndpoint(
    'GET',
    '/price-book/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookSettingsUpdate = ApiEndpoint(
    'PUT',
    '/price-book/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookVehicles = ApiEndpoint(
    'GET',
    '/price-book/vehicles',
    requiresAuth: true,
  );
  static const ApiEndpoint priceBookVehicleFuel = ApiEndpoint(
    'GET',
    '/price-book/vehicles/{id}/fuel',
    requiresAuth: true,
  );
  // Money Map & Trusted Contact (§3.40).
  static const ApiEndpoint moneyMapGet = ApiEndpoint(
    'GET',
    '/money-map',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapStart = ApiEndpoint(
    'POST',
    '/money-map/start',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapSection = ApiEndpoint(
    'GET',
    '/money-map/sections/{section}',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapSectionUpdate = ApiEndpoint(
    'PATCH',
    '/money-map/sections/{section}',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapLetter = ApiEndpoint(
    'GET',
    '/money-map/letter',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapLetterUpdate = ApiEndpoint(
    'PUT',
    '/money-map/letter',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapReview = ApiEndpoint(
    'POST',
    '/money-map/review',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapCheckIn = ApiEndpoint(
    'POST',
    '/money-map/check-in',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapSources = ApiEndpoint(
    'GET',
    '/money-map/sources',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapEntryCreate = ApiEndpoint(
    'POST',
    '/money-map/entries',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint moneyMapEntryUpdate = ApiEndpoint(
    'PATCH',
    '/money-map/entries/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapEntryDelete = ApiEndpoint(
    'DELETE',
    '/money-map/entries/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapReleaseSettings = ApiEndpoint(
    'PUT',
    '/money-map/release-settings',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapContactCreate = ApiEndpoint(
    'POST',
    '/money-map/contacts',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint moneyMapContactUpdate = ApiEndpoint(
    'PATCH',
    '/money-map/contacts/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapContactRemove = ApiEndpoint(
    'DELETE',
    '/money-map/contacts/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapContactPreview = ApiEndpoint(
    'GET',
    '/money-map/contacts/{id}/preview',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapContactShare = ApiEndpoint(
    'POST',
    '/money-map/contacts/{id}/share',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapContactUnshare = ApiEndpoint(
    'DELETE',
    '/money-map/contacts/{id}/share',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapRequestDeny = ApiEndpoint(
    'POST',
    '/money-map/requests/{id}/deny',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapRevoke = ApiEndpoint(
    'POST',
    '/money-map/revoke',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapAccessLog = ApiEndpoint(
    'GET',
    '/money-map/access-log',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapTrusted = ApiEndpoint(
    'GET',
    '/money-map/trusted',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapTrustedAccept = ApiEndpoint(
    'POST',
    '/money-map/trusted/{id}/accept',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapTrustedDecline = ApiEndpoint(
    'POST',
    '/money-map/trusted/{id}/decline',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapTrustedRequest = ApiEndpoint(
    'POST',
    '/money-map/trusted/{id}/request',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint moneyMapSnapshot = ApiEndpoint(
    'GET',
    '/money-map/snapshots/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint moneyMapSnapshotPdf = ApiEndpoint(
    'GET',
    '/money-map/snapshots/{id}/pdf',
    requiresAuth: true,
  );
  // Loans & EMI Planner (Wave 3 §1): loans, schedules, events, links,
  // the lender table and the debt-free planner.
  static const ApiEndpoint loansList = ApiEndpoint(
    'GET',
    '/loans',
    requiresAuth: true,
  );
  static const ApiEndpoint loansCreate = ApiEndpoint(
    'POST',
    '/loans',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint loansSummary = ApiEndpoint(
    'GET',
    '/loans/summary',
    requiresAuth: true,
  );
  static const ApiEndpoint loansPreview = ApiEndpoint(
    'POST',
    '/loans/preview',
    requiresAuth: true,
  );
  static const ApiEndpoint loansPlanner = ApiEndpoint(
    'GET',
    '/loans/planner',
    requiresAuth: true,
  );
  static const ApiEndpoint loansPlannerSimulate = ApiEndpoint(
    'POST',
    '/loans/planner/simulate',
    requiresAuth: true,
  );
  static const ApiEndpoint loansPlannerPreset = ApiEndpoint(
    'PUT',
    '/loans/planner/preset',
    requiresAuth: true,
  );
  static const ApiEndpoint loansLenderParse = ApiEndpoint(
    'POST',
    '/loans/lender-schedule/parse',
    requiresAuth: true,
  );
  static const ApiEndpoint loansGet = ApiEndpoint(
    'GET',
    '/loans/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint loansUpdate = ApiEndpoint(
    'PATCH',
    '/loans/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint loansArchive = ApiEndpoint(
    'POST',
    '/loans/{id}/archive',
    requiresAuth: true,
  );
  static const ApiEndpoint loansUnarchive = ApiEndpoint(
    'POST',
    '/loans/{id}/unarchive',
    requiresAuth: true,
  );
  static const ApiEndpoint loansSchedule = ApiEndpoint(
    'GET',
    '/loans/{id}/schedule',
    requiresAuth: true,
  );
  static const ApiEndpoint loansWhatIf = ApiEndpoint(
    'POST',
    '/loans/{id}/what-if',
    requiresAuth: true,
  );
  static const ApiEndpoint loansEventCreate = ApiEndpoint(
    'POST',
    '/loans/{id}/events',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint loansEventConfirm = ApiEndpoint(
    'POST',
    '/loans/{id}/events/{event_id}/confirm',
    requiresAuth: true,
  );
  static const ApiEndpoint loansEventVoid = ApiEndpoint(
    'POST',
    '/loans/{id}/events/{event_id}/void',
    requiresAuth: true,
  );
  static const ApiEndpoint loansTimeline = ApiEndpoint(
    'GET',
    '/loans/{id}/timeline',
    requiresAuth: true,
  );
  static const ApiEndpoint loansFinancialYears = ApiEndpoint(
    'GET',
    '/loans/{id}/financial-years',
    requiresAuth: true,
  );
  static const ApiEndpoint loansSuggestions = ApiEndpoint(
    'GET',
    '/loans/{id}/suggestions',
    requiresAuth: true,
  );
  static const ApiEndpoint loansLinksCreate = ApiEndpoint(
    'POST',
    '/loans/{id}/links',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint loansLinkRemove = ApiEndpoint(
    'DELETE',
    '/loans/{id}/links/{link_id}',
    requiresAuth: true,
  );
  static const ApiEndpoint loansLenderReplace = ApiEndpoint(
    'PUT',
    '/loans/{id}/lender-schedule',
    requiresAuth: true,
  );
  static const ApiEndpoint loansUseFormula = ApiEndpoint(
    'POST',
    '/loans/{id}/use-formula',
    requiresAuth: true,
  );
  // Credit Card Manager (Wave 3 §2): cards, cycles, statements, fees and
  // card EMIs. Payments use the existing transfer endpoint.
  static const ApiEndpoint cardsList = ApiEndpoint(
    'GET',
    '/cards',
    requiresAuth: true,
  );
  static const ApiEndpoint cardsManage = ApiEndpoint(
    'POST',
    '/cards',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint cardsSummary = ApiEndpoint(
    'GET',
    '/cards/summary',
    requiresAuth: true,
  );
  static const ApiEndpoint cardsGet = ApiEndpoint(
    'GET',
    '/cards/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint cardsUpdate = ApiEndpoint(
    'PATCH',
    '/cards/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint cardsArchive = ApiEndpoint(
    'POST',
    '/cards/{id}/archive',
    requiresAuth: true,
  );
  static const ApiEndpoint cardsUnarchive = ApiEndpoint(
    'POST',
    '/cards/{id}/unarchive',
    requiresAuth: true,
  );
  static const ApiEndpoint cardsCycle = ApiEndpoint(
    'GET',
    '/cards/{id}/cycles/{statement_date}',
    requiresAuth: true,
  );
  static const ApiEndpoint cardsStatementRecord = ApiEndpoint(
    'POST',
    '/cards/{id}/statements',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint cardsStatementUpdate = ApiEndpoint(
    'PATCH',
    '/cards/{id}/statements/{statement_id}',
    requiresAuth: true,
  );
  static const ApiEndpoint cardsStatementVoid = ApiEndpoint(
    'POST',
    '/cards/{id}/statements/{statement_id}/void',
    requiresAuth: true,
  );
  static const ApiEndpoint cardsStatementHistory = ApiEndpoint(
    'GET',
    '/cards/{id}/statements/{statement_id}/history',
    requiresAuth: true,
  );
  static const ApiEndpoint cardsFeeRecord = ApiEndpoint(
    'POST',
    '/cards/{id}/fees',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint cardsFeeRemove = ApiEndpoint(
    'DELETE',
    '/cards/{id}/fees/{fee_id}',
    requiresAuth: true,
  );
  static const ApiEndpoint cardsEmiCreate = ApiEndpoint(
    'POST',
    '/cards/{id}/emis',
    requiresAuth: true,
    idempotent: true,
  );
  // Reimbursement Claims (Wave 3 §4): marks, payers, claims, payments and packs.
  static const ApiEndpoint claimsSettings = ApiEndpoint(
    'GET',
    '/claims/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsSettingsUpdate = ApiEndpoint(
    'PATCH',
    '/claims/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsPayers = ApiEndpoint(
    'GET',
    '/claims/payers',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsPayersCreate = ApiEndpoint(
    'POST',
    '/claims/payers',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint claimsPayersUpdate = ApiEndpoint(
    'PATCH',
    '/claims/payers/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsReimbursables = ApiEndpoint(
    'GET',
    '/claims/reimbursables',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsReimbursablesMark = ApiEndpoint(
    'POST',
    '/claims/reimbursables',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsReimbursablesUnmark = ApiEndpoint(
    'POST',
    '/claims/reimbursables/remove',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsSummary = ApiEndpoint(
    'GET',
    '/claims/summary',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsList = ApiEndpoint(
    'GET',
    '/claims',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsCreate = ApiEndpoint(
    'POST',
    '/claims',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint claimsGet = ApiEndpoint(
    'GET',
    '/claims/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsUpdate = ApiEndpoint(
    'PATCH',
    '/claims/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsItemsAdd = ApiEndpoint(
    'POST',
    '/claims/{id}/items',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsItemsRemove = ApiEndpoint(
    'DELETE',
    '/claims/{id}/items/{item_id}',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsSubmit = ApiEndpoint(
    'POST',
    '/claims/{id}/submit',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsApprove = ApiEndpoint(
    'POST',
    '/claims/{id}/approve',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsPaymentCandidates = ApiEndpoint(
    'GET',
    '/claims/{id}/payment-candidates',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsPaymentsCreate = ApiEndpoint(
    'POST',
    '/claims/{id}/payments',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint claimsPaymentsRemove = ApiEndpoint(
    'DELETE',
    '/claims/{id}/payments/{payment_id}',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsClose = ApiEndpoint(
    'POST',
    '/claims/{id}/close',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsCancel = ApiEndpoint(
    'POST',
    '/claims/{id}/cancel',
    requiresAuth: true,
  );
  static const ApiEndpoint claimsPacksCreate = ApiEndpoint(
    'POST',
    '/claims/{id}/packs',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint claimsPacksAccess = ApiEndpoint(
    'POST',
    '/claims/{id}/packs/{pack_id}/access',
    requiresAuth: true,
  );
  // Tax Saver Tracker (Wave 3 §6): financial years, entries, proofs,
  // rent receipts, proof packs, the dashboard widget and settings.
  static const ApiEndpoint taxSaverYears = ApiEndpoint(
    'GET',
    '/tax-saver/years',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverYearGet = ApiEndpoint(
    'GET',
    '/tax-saver/years/{year}',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverYearUpdate = ApiEndpoint(
    'PATCH',
    '/tax-saver/years/{year}',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverYearLock = ApiEndpoint(
    'POST',
    '/tax-saver/years/{year}/lock',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverYearUnlock = ApiEndpoint(
    'POST',
    '/tax-saver/years/{year}/unlock',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverSourceDecide = ApiEndpoint(
    'PUT',
    '/tax-saver/years/{year}/sources/{kind}/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverEntriesList = ApiEndpoint(
    'GET',
    '/tax-saver/years/{year}/entries',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverEntriesCreate = ApiEndpoint(
    'POST',
    '/tax-saver/years/{year}/entries',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint taxSaverEntryGet = ApiEndpoint(
    'GET',
    '/tax-saver/entries/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverEntryUpdate = ApiEndpoint(
    'PATCH',
    '/tax-saver/entries/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverEntryRemove = ApiEndpoint(
    'POST',
    '/tax-saver/entries/{id}/remove',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverProofAttach = ApiEndpoint(
    'POST',
    '/tax-saver/entries/{id}/proofs',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverProofDetach = ApiEndpoint(
    'DELETE',
    '/tax-saver/entries/{id}/proofs/{file_id}',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverRentReceipts = ApiEndpoint(
    'POST',
    '/tax-saver/years/{year}/rent-receipts',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint taxSaverProofPack = ApiEndpoint(
    'POST',
    '/tax-saver/years/{year}/proof-pack',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint taxSaverDocuments = ApiEndpoint(
    'GET',
    '/tax-saver/years/{year}/documents',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverDocumentAccess = ApiEndpoint(
    'POST',
    '/tax-saver/documents/{id}/access',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverSummary = ApiEndpoint(
    'GET',
    '/tax-saver/summary',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverSettings = ApiEndpoint(
    'GET',
    '/tax-saver/settings',
    requiresAuth: true,
  );
  static const ApiEndpoint taxSaverSettingsUpdate = ApiEndpoint(
    'PUT',
    '/tax-saver/settings',
    requiresAuth: true,
  );

  // Year in Review (Wave 3 §8).
  static const ApiEndpoint yearReviewOverview = ApiEndpoint(
    'GET',
    '/year-in-review',
    requiresAuth: true,
  );
  static const ApiEndpoint yearReviewRecap = ApiEndpoint(
    'GET',
    '/year-in-review/recaps/{period}',
    requiresAuth: true,
  );
  static const ApiEndpoint yearReviewSettingsUpdate = ApiEndpoint(
    'PUT',
    '/year-in-review/settings',
    requiresAuth: true,
  );
  // Quick Add (quick-add-*): templates, pinned favourites and suggestions.
  static const ApiEndpoint quickAddFavourites = ApiEndpoint(
    'GET',
    '/quick-add/favourites',
    requiresAuth: true,
  );
  static const ApiEndpoint quickAddTemplates = ApiEndpoint(
    'GET',
    '/quick-add/templates',
    requiresAuth: true,
  );
  static const ApiEndpoint quickAddTemplateCreate = ApiEndpoint(
    'POST',
    '/quick-add/templates',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint quickAddTemplateFromTransaction = ApiEndpoint(
    'POST',
    '/quick-add/templates/from-transaction',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint quickAddTemplateGet = ApiEndpoint(
    'GET',
    '/quick-add/templates/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint quickAddTemplateUpdate = ApiEndpoint(
    'PATCH',
    '/quick-add/templates/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint quickAddTemplateDelete = ApiEndpoint(
    'DELETE',
    '/quick-add/templates/{id}',
    requiresAuth: true,
  );
  static const ApiEndpoint quickAddTemplateUse = ApiEndpoint(
    'POST',
    '/quick-add/templates/{id}/use',
    requiresAuth: true,
    idempotent: true,
  );
  static const ApiEndpoint quickAddPinsSet = ApiEndpoint(
    'PUT',
    '/quick-add/pins',
    requiresAuth: true,
  );
  static const ApiEndpoint quickAddTemplatePin = ApiEndpoint(
    'POST',
    '/quick-add/templates/{id}/pin',
    requiresAuth: true,
  );
  static const ApiEndpoint quickAddTemplateUnpin = ApiEndpoint(
    'POST',
    '/quick-add/templates/{id}/unpin',
    requiresAuth: true,
  );
  static const ApiEndpoint quickAddSuggestionDismiss = ApiEndpoint(
    'POST',
    '/quick-add/suggestions/dismissals',
    requiresAuth: true,
  );

  static const List<ApiEndpoint> all = <ApiEndpoint>[
    thinkTwiceList,
    thinkTwiceCreate,
    thinkTwiceGet,
    thinkTwiceUpdate,
    thinkTwiceRemove,
    thinkTwiceDecision,
    thinkTwiceBuy,
    thinkTwiceSkip,
    thinkTwicePlan,
    thinkTwiceReopen,
    thinkTwiceWait,
    thinkTwiceReview,
    thinkTwicePurchaseMatches,
    thinkTwiceLink,
    thinkTwiceUnlink,
    thinkTwicePurchase,
    thinkTwiceBuddyAsk,
    thinkTwiceBuddyWithdraw,
    thinkTwiceBuddyShareDecision,
    thinkTwiceBuddyRequests,
    thinkTwiceBuddyRequest,
    thinkTwiceBuddyAnswer,
    thinkTwiceSettings,
    thinkTwiceSettingsUpdate,
    thinkTwiceCategoryWaitSet,
    thinkTwiceCategoryWaitDelete,
    thinkTwiceWaitPreview,
    thinkTwiceStats,
    thinkTwiceSummary,
    register,
    login,
    verifyMfa,
    refresh,
    forgotPassword,
    listPasskeys,
    renamePasskey,
    deletePasskey,
    listIdentities,
    googleLinkStart,
    unlinkIdentity,
    authProviders,
    googleStart,
    googleCallback,
    resetPassword,
    verifyEmail,
    resendVerification,
    listCurrencies,
    logout,
    logoutAll,
    reauthenticate,
    currentSession,
    changePassword,
    listSessions,
    revokeSession,
    totpSetup,
    totpActivate,
    totpDisable,
    regenerateRecoveryCodes,
    getMe,
    getPreferences,
    updatePreferences,
    recordOnboarding,
    dashboardSummary,
    dashboardWidgets,
    updateDashboardWidgets,
    dashboardPlanning,
    recordAnalyticsEvents,
    analyticsAccounts,
    listAccounts,
    createAccount,
    getAccount,
    updateAccount,
    adjustAccount,
    archiveAccount,
    restoreAccount,
    closeAccount,
    accountBalance,
    accountTransactions,
    listPaymentMethods,
    createPaymentMethod,
    updatePaymentMethod,
    deletePaymentMethod,
    listCategories,
    listTags,
    listMerchants,
    listTransactions,
    searchTransactions,
    createTransaction,
    getTransaction,
    updateTransaction,
    deleteTransaction,
    restoreTransaction,
    duplicateTransaction,
    refundTransaction,
    transactionAudit,
    transactionAttachments,
    detachAttachment,
    bulkUpdateTransactions,
    bulkDeleteTransactions,
    createTransfer,
    getTransfer,
    getPaymentMethod,
    restorePaymentMethod,
    getOnboarding,
    deleteTransfer,
    restoreTransfer,
    transferSuggestions,
    dismissTransferSuggestion,
    transferCounterparts,
    convertToTransfer,
    undoTransferConversion,
    createCategory,
    mergeCategories,
    deleteCategory,
    updateCategory,
    archiveCategory,
    restoreCategory,
    listCategoryRules,
    createCategoryRule,
    applyCategoryRules,
    previewCategoryRule,
    deleteCategoryRule,
    updateCategoryRule,
    createTag,
    deleteTag,
    updateTag,
    addMerchantAlias,
    mergeMerchants,
    getMerchant,
    updateMerchant,
    listBudgets,
    createBudget,
    deleteBudget,
    getBudget,
    updateBudget,
    addBudgetMember,
    removeBudgetMember,
    updateBudgetMember,
    pauseBudget,
    budgetProgress,
    resumeBudget,
    budgetTransactions,
    listBudgetAlerts,
    updateBudgetAlert,
    listRecurringRules,
    createRecurringRule,
    deleteRecurringRule,
    getRecurringRule,
    updateRecurringRule,
    pauseRecurringRule,
    resumeRecurringRule,
    skipNextRecurring,
    stopRecurringRule,
    recurringOccurrenceAction,
    listBills,
    createBill,
    getBill,
    updateBill,
    markBillPaid,
    billPaymentCandidates,
    skipBill,
    planningCalendar,
    listSubscriptions,
    createSubscription,
    listSubscriptionDetections,
    refreshSubscriptionDetections,
    confirmSubscriptionDetection,
    dismissSubscriptionDetection,
    subscriptionsSummary,
    getSubscription,
    updateSubscription,
    subscriptionCancellationStarted,
    subscriptionCancelled,
    pauseSubscription,
    recordSubscriptionPayment,
    reactivateSubscription,
    resumeSubscription,
    verifySubscription,
    listGoals,
    createGoal,
    deleteGoal,
    getGoal,
    updateGoal,
    achieveGoal,
    cancelGoal,
    listGoalContributions,
    addGoalContribution,
    voidGoalContribution,
    exportGoal,
    goalForecast,
    addGoalMember,
    removeGoalMember,
    updateGoalMember,
    pauseGoal,
    resumeGoal,
    listFriends,
    listGroups,
    getGroup,
    pauseBill,
    resumeBill,
    archiveBill,
    restoreBill,
    restoreBudget,
    getCategory,
    applySavedCategoryRule,
    removeMerchantAlias,
    previewMerchantMerge,
    subscriptionPaymentCandidates,
    unlinkSubscriptionPayment,
    updateSubscriptionChecklistItem,
    recordGoalContribution,
    getLimits,
    createUploadIntent,
    uploadFileContent,
    completeFileUpload,
    getFile,
    fileAccess,
    downloadFile,
    deleteFile,
    addAttachment,
    listReceipts,
    createReceipt,
    getReceipt,
    reviewReceipt,
    receiptMatchCandidates,
    matchReceipt,
    receiptCreateTransaction,
    unlinkReceipt,
    discardReceipt,
    listImports,
    createImport,
    getImport,
    updateImportMapping,
    importRows,
    updateImportRow,
    confirmImport,
    cancelImport,
    retryFailedImport,
    rollbackImport,
    listReconciliations,
    createReconciliation,
    reconciliationCandidates,
    listReconciliationMatches,
    createReconciliationMatch,
    deleteReconciliationMatch,
    cashDrawerList,
    cashDrawerGet,
    cashDrawerSettingsUpdate,
    cashDenominationsGet,
    cashDenominationsUpdate,
    cashCountsCreate,
    cashCountsList,
    cashCountsGet,
    cashCountsResolve,
    cashEnvelopesBoard,
    cashEnvelopesCreate,
    cashEnvelopesUpdate,
    cashEnvelopesArchive,
    cashEnvelopesSplit,
    cashEnvelopeMovesCreate,
    cashDrawerExpensesCreate,
    cashDrawerTransactionEnvelope,
    cashDrawerEnvelopeTransactions,
    cashDrawerWithdraw,
    cashDrawerDeposit,
    cashDrawerLeak,
    automationRulesList,
    automationRulesCreate,
    automationRulesGet,
    automationRulesUpdate,
    automationRulesDelete,
    automationRulesDuplicate,
    automationRulesReorder,
    automationPreview,
    automationRunsCreate,
    automationRunsList,
    automationRunsGet,
    automationRunsCancel,
    automationRunsUndo,
    automationHistory,
    automationUndoTransaction,
    automationSuggestionsList,
    automationSuggestionsConfirm,
    automationSuggestionsDismiss,
    analyticsCashFlow,
    analyticsCategories,
    analyticsExpenses,
    analyticsIncome,
    analyticsMerchants,
    analyticsPaymentMethods,
    analyticsBudgets,
    analyticsGoals,
    analyticsSubscriptions,
    analyticsRecurring,
    analyticsCompare,
    listReports,
    createReport,
    getReport,
    downloadReport,
    listReportSchedules,
    createReportSchedule,
    deleteReportSchedule,
    getReportSchedule,
    listFxRates,
    setFxRate,
    deleteFxRate,
    convertFx,
    restoreReceipt,
    getCategoryRule,
    getTag,
    accountStatementLines,
    deleteReport,
    updateReportSchedule,
    contactDiscoveryStatus,
    matchContacts,
    searchUsers,
    listFriendRequests,
    sendFriendRequest,
    acceptFriendRequest,
    declineFriendRequest,
    cancelFriendRequest,
    removeFriend,
    blockUser,
    unblockUser,
    muteUser,
    listBlocks,
    listMutes,
    updateProfile,
    createGroup,
    updateGroup,
    deleteGroup,
    archiveGroup,
    restoreGroup,
    transferGroupOwnership,
    groupActivity,
    addGroupMember,
    updateGroupMember,
    removeGroupMember,
    listGroupInvitations,
    createGroupInvitation,
    revokeGroupInvitation,
    myGroupInvitations,
    previewGroupInvitation,
    acceptGroupInvitationLink,
    acceptGroupInvitation,
    declineGroupInvitation,
    listGroupJoinRequests,
    createGroupJoinRequest,
    approveGroupJoinRequest,
    declineGroupJoinRequest,
    listGroupExpenses,
    createGroupExpense,
    getGroupExpense,
    updateGroupExpense,
    deleteGroupExpense,
    commentGroupExpense,
    disputeGroupExpense,
    resolveGroupDispute,
    recordGroupExpense,
    groupBalances,
    groupSettlementSuggestions,
    listGroupSettlements,
    createGroupSettlement,
    getGroupSettlement,
    confirmGroupSettlement,
    disputeGroupSettlement,
    markGroupSettlementPaid,
    recordGroupSettlement,
    unlinkGroupSettlement,
    correctGroupSettlement,
    voidGroupSettlement,
    listGroupRecurring,
    createGroupRecurring,
    getGroupRecurring,
    updateGroupRecurring,
    pauseGroupRecurring,
    resumeGroupRecurring,
    stopGroupRecurring,
    addGroupRecurringOccurrence,
    skipGroupRecurringOccurrence,
    groupReports,
    exportGroup,
    listCommunities,
    createCommunity,
    getCommunity,
    updateCommunity,
    archiveCommunity,
    restoreCommunity,
    transferCommunityOwnership,
    joinCommunity,
    leaveCommunity,
    listCommunityMembers,
    updateCommunityMemberRole,
    approveCommunityMember,
    rejectCommunityMember,
    listCommunityInvitations,
    createCommunityInvitation,
    revokeCommunityInvitation,
    myCommunityInvitations,
    previewCommunityInvitation,
    acceptCommunityInvitationLink,
    acceptCommunityInvitation,
    declineCommunityInvitation,
    listCommunityPosts,
    createCommunityPost,
    getPost,
    updatePost,
    deletePost,
    createComment,
    updateComment,
    deleteComment,
    votePoll,
    addPostReaction,
    removePostReaction,
    addCommentReaction,
    removeCommentReaction,
    reportPost,
    createContentReport,
    myContentReports,
    communityModerationReports,
    communityModerationAct,
    communityModerationAppeals,
    communityModerationLog,
    reverseModerationAction,
    decideModerationAppeal,
    myModeration,
    myModerationAppeals,
    appealModerationAction,
    listChallenges,
    createChallenge,
    getChallenge,
    updateChallenge,
    cancelChallenge,
    joinChallenge,
    leaveChallenge,
    updateChallengeParticipation,
    recordChallengeProgress,
    challengeLeaderboard,
    listNotifications,
    updateNotification,
    readAllNotifications,
    unreadNotificationCount,
    notificationPreferences,
    updateNotificationPreferences,
    pushConfig,
    listPushEndpoints,
    registerPushEndpoint,
    deletePushEndpoint,
    listIntegrations,
    connectIntegration,
    integrationStatus,
    syncIntegration,
    disconnectIntegration,
    listSavedFilters,
    createSavedFilter,
    deleteSavedFilter,
    search,
    recentSearches,
    clearRecentSearches,
    listInsights,
    getInsight,
    actOnInsight,
    insightFeedback,
    listInsightMutes,
    unmuteInsights,
    listSupportRequests,
    createSupportRequest,
    getSupportRequest,
    supportRequestMessages,
    createSupportRequestMessage,
    contactSupport,
    legal,
    listConsents,
    grantConsent,
    revokeConsent,
    requestExport,
    getExport,
    listExports,
    deactivateAccount,
    requestDeletion,
    deletionStatus,
    cancelDeletion,
    lendBorrowSummary,
    lendBorrowIous,
    lendBorrowIouCreate,
    lendBorrowIouGet,
    lendBorrowIouUpdate,
    lendBorrowIouSend,
    lendBorrowIouKeepPrivate,
    lendBorrowIouConfirm,
    lendBorrowIouDecline,
    lendBorrowIouPropose,
    lendBorrowProposalAccept,
    lendBorrowProposalReject,
    lendBorrowProposalWithdraw,
    lendBorrowRepaymentCreate,
    lendBorrowRepaymentConfirm,
    lendBorrowRepaymentReject,
    lendBorrowRepaymentLinkAccount,
    lendBorrowIouLinkAccount,
    lendBorrowIouForgive,
    lendBorrowIouRemind,
    lendBorrowIouMute,
    lendBorrowIouNote,
    lendBorrowGroupConversion,
    lendBorrowPerson,
    lendBorrowItems,
    lendBorrowItemCreate,
    lendBorrowItemGet,
    lendBorrowItemUpdate,
    lendBorrowItemAcknowledge,
    lendBorrowItemReturn,
    lendBorrowItemClose,
    lendBorrowItemGiveAway,
    lendBorrowItemNote,
    lendBorrowIouDeclinedTransfer,
    lendBorrowIouLinkCandidates,
    lendBorrowItemPropose,
    lendBorrowItemProposalAccept,
    lendBorrowItemProposalReject,
    lendBorrowItemProposalWithdraw,
    giftRegisters,
    giftRegisterGet,
    giftRegisterUpdate,
    giftCoEditorSet,
    giftCoEditorRemove,
    giftRegisterLeave,
    giftCoEditorInvitationCancel,
    giftInvitations,
    giftInvitationAccept,
    giftInvitationDecline,
    giftFamilies,
    giftFamilyCreate,
    giftFamilyGet,
    giftFamilyUpdate,
    giftFamilyDelete,
    giftFamilyArchive,
    giftFamilyUnarchive,
    giftEvents,
    giftEventCreate,
    giftEventGet,
    giftEventUpdate,
    giftEventDelete,
    giftEventMarkGiven,
    giftEnvelopes,
    giftEnvelopeAdd,
    giftEnvelopeCount,
    giftEnvelopeDeposit,
    giftsList,
    giftCreate,
    giftGet,
    giftUpdate,
    giftDelete,
    giftVoid,
    giftRestore,
    giftSeasons,
    giftSeasonCreate,
    giftSeasonGet,
    giftSeasonUpdate,
    giftSeasonDelete,
    giftSuggestion,
    giftUpcoming,
    giftExport,
    kittiesMine,
    kittiesHeld,
    groupKitties,
    groupKittyCreate,
    kittyGet,
    kittyUpdate,
    kittyStart,
    kittyAcceptHolding,
    kittyDeclineHolding,
    kittyStartSpending,
    kittyCancel,
    kittyApproveTreat,
    kittyDeclineTreat,
    kittyMovePosition,
    kittyAddMember,
    kittyHolderAccount,
    kittyContributionCreate,
    kittyContributionConfirm,
    kittyContributionDispute,
    kittyContributionVoid,
    kittyTopUpPreview,
    kittyTopUpCreate,
    kittyCashCountCreate,
    kittyHandoverCreate,
    kittyHandoverAccept,
    kittyHandoverDecline,
    kittyHandoverCancel,
    kittyClosePlan,
    kittyClose,
    kittySettlementReport,
    kittySettlementConfirm,
    kittySettlementDispute,
    kittySettlementWaive,
    kittySettlementMove,
    groupSplitwiseImports,
    groupSplitwiseImportCreate,
    groupSplitwiseImportGet,
    groupSplitwiseImportUpdate,
    groupSplitwiseImportConfirm,
    groupSplitwiseImportUndo,
    groupSplitwiseImportDiscard,
    ownedItems,
    ownedItemCreate,
    ownedItemInventory,
    ownedItemInventoryExport,
    ownedItemInventoryExportAccess,
    ownedItemPrefill,
    ownedItemRooms,
    ownedItemSettings,
    ownedItemSettingsUpdate,
    ownedItemSummary,
    ownedItemTrackPrompt,
    ownedItemTrackPromptDismiss,
    ownedItemGet,
    ownedItemUpdate,
    ownedItemRepair,
    ownedItemBack,
    ownedItemEnd,
    ownedItemCoverageAdd,
    ownedItemCoverageUpdate,
    ownedItemCoverageRemove,
    ownedItemDocumentAdd,
    ownedItemDocumentRemove,
    ownedItemScheduleAdd,
    ownedItemScheduleUpdate,
    ownedItemScheduleRemove,
    ownedItemServiceAdd,
    ownedItemServiceVoid,
    ownedItemReadingAdd,
    ownedItemCheckIn,
    ownedItemUsageRemove,
    ownedItemClaimOpen,
    ownedItemClaimUpdate,
    ownedItemClaimReplace,
    ownedItemClaimPackCreate,
    ownedItemClaimPackAccess,
    investmentsPortfolio,
    investmentsHoldings,
    investmentsHoldingCreate,
    investmentsCalculate,
    investmentsHoldingGet,
    investmentsHoldingUpdate,
    investmentsHoldingArchive,
    investmentsHoldingRestore,
    investmentsHoldingClose,
    investmentsHoldingMature,
    investmentsFlowCreate,
    investmentsFlowVoid,
    investmentsValueCreate,
    investmentsValueVoid,
    investmentsLinkCandidates,
    investmentsSipSuggestions,
    investmentsSettings,
    investmentsSettingsUpdate,
    netWorthTimeline,
    netWorthBreakdown,
    forecastGet,
    forecastWhatIf,
    forecastSafeToSpend,
    forecastPlannedList,
    forecastPlannedCreate,
    forecastPlannedGet,
    forecastPlannedUpdate,
    forecastPlannedDone,
    forecastPlannedReopen,
    forecastPlannedRemove,
    forecastPlannedLinkCandidates,
    forecastSettings,
    forecastSettingsUpdate,
    insuranceOverview,
    insuranceSummary,
    insuranceCoverTargetSet,
    insurancePolicies,
    insurancePolicyCreate,
    insurancePolicyGet,
    insurancePolicyUpdate,
    insurancePolicyDelete,
    insurancePolicyReinstate,
    insurancePolicyEnd,
    insurancePolicyReopen,
    insurancePolicyRenew,
    insurancePremiumPay,
    insurancePremiumRemove,
    insurancePremiumCandidates,
    insuranceDocumentAttach,
    insuranceDocumentDetach,
    insuranceClaimCreate,
    insuranceClaimUpdate,
    insuranceClaimDelete,
    insuranceClaimDocumentAttach,
    insuranceClaimDocumentDetach,
    insuranceSettings,
    insuranceSettingsUpdate,
    healthCheck,
    healthCheckSummary,
    healthCheckMeasureHistory,
    healthCheckSnapshots,
    healthCheckSnapshotCreate,
    healthCheckSnapshotGet,
    healthCheckSettings,
    healthCheckSettingsUpdate,
    weeklyReview,
    weeklyReviewSummary,
    weeklyReviewTaskSkip,
    weeklyReviewTaskUnskip,
    weeklyReviewFinish,
    weeklyReviewHistory,
    weeklyReviewRecord,
    weeklyReviewNoteUpdate,
    weeklyReviewSettings,
    weeklyReviewSettingsUpdate,
    shoppingLists,
    shoppingListCreate,
    shoppingSuggestions,
    shoppingListGet,
    shoppingListUpdate,
    shoppingListDelete,
    shoppingListStart,
    shoppingListReopen,
    shoppingListArchive,
    shoppingListRestore,
    shoppingListFinish,
    shoppingItemCreate,
    shoppingItemUpdate,
    shoppingItemDelete,
    shoppingItemTick,
    shoppingMemberAdd,
    shoppingMemberRemove,
    shoppingGroupShare,
    shoppingGroupUnshare,
    priceBookProducts,
    priceBookProductCreate,
    priceBookProductGet,
    priceBookProductUpdate,
    priceBookProductArchive,
    priceBookProductRestore,
    priceBookPointsList,
    priceBookPointCreate,
    priceBookFuelFillCreate,
    priceBookPointUpdate,
    priceBookPointDelete,
    priceBookReceiptSuggestions,
    priceBookReceiptPoints,
    priceBookInflation,
    priceBookBenchmarkSet,
    priceBookBenchmarkDelete,
    priceBookSnapshots,
    priceBookSnapshotCreate,
    priceBookSettings,
    priceBookSettingsUpdate,
    priceBookVehicles,
    priceBookVehicleFuel,
    moneyMapGet,
    moneyMapStart,
    moneyMapSection,
    moneyMapSectionUpdate,
    moneyMapLetter,
    moneyMapLetterUpdate,
    moneyMapReview,
    moneyMapCheckIn,
    moneyMapSources,
    moneyMapEntryCreate,
    moneyMapEntryUpdate,
    moneyMapEntryDelete,
    moneyMapReleaseSettings,
    moneyMapContactCreate,
    moneyMapContactUpdate,
    moneyMapContactRemove,
    moneyMapContactPreview,
    moneyMapContactShare,
    moneyMapContactUnshare,
    moneyMapRequestDeny,
    moneyMapRevoke,
    moneyMapAccessLog,
    moneyMapTrusted,
    moneyMapTrustedAccept,
    moneyMapTrustedDecline,
    moneyMapTrustedRequest,
    moneyMapSnapshot,
    moneyMapSnapshotPdf,
    loansList,
    loansCreate,
    loansSummary,
    loansPreview,
    loansPlanner,
    loansPlannerSimulate,
    loansPlannerPreset,
    loansLenderParse,
    loansGet,
    loansUpdate,
    loansArchive,
    loansUnarchive,
    loansSchedule,
    loansWhatIf,
    loansEventCreate,
    loansEventConfirm,
    loansEventVoid,
    loansTimeline,
    loansFinancialYears,
    loansSuggestions,
    loansLinksCreate,
    loansLinkRemove,
    loansLenderReplace,
    loansUseFormula,
    cardsList,
    cardsManage,
    cardsSummary,
    cardsGet,
    cardsUpdate,
    cardsArchive,
    cardsUnarchive,
    cardsCycle,
    cardsStatementRecord,
    cardsStatementUpdate,
    cardsStatementVoid,
    cardsStatementHistory,
    cardsFeeRecord,
    cardsFeeRemove,
    cardsEmiCreate,
    claimsSettings,
    claimsSettingsUpdate,
    claimsPayers,
    claimsPayersCreate,
    claimsPayersUpdate,
    claimsReimbursables,
    claimsReimbursablesMark,
    claimsReimbursablesUnmark,
    claimsSummary,
    claimsList,
    claimsCreate,
    claimsGet,
    claimsUpdate,
    claimsItemsAdd,
    claimsItemsRemove,
    claimsSubmit,
    claimsApprove,
    claimsPaymentCandidates,
    claimsPaymentsCreate,
    claimsPaymentsRemove,
    claimsClose,
    claimsCancel,
    claimsPacksCreate,
    claimsPacksAccess,
    taxSaverYears,
    taxSaverYearGet,
    taxSaverYearUpdate,
    taxSaverYearLock,
    taxSaverYearUnlock,
    taxSaverSourceDecide,
    taxSaverEntriesList,
    taxSaverEntriesCreate,
    taxSaverEntryGet,
    taxSaverEntryUpdate,
    taxSaverEntryRemove,
    taxSaverProofAttach,
    taxSaverProofDetach,
    taxSaverRentReceipts,
    taxSaverProofPack,
    taxSaverDocuments,
    taxSaverDocumentAccess,
    taxSaverSummary,
    taxSaverSettings,
    taxSaverSettingsUpdate,
    yearReviewOverview,
    yearReviewRecap,
    yearReviewSettingsUpdate,
    quickAddFavourites,
    quickAddTemplates,
    quickAddTemplateCreate,
    quickAddTemplateFromTransaction,
    quickAddTemplateGet,
    quickAddTemplateUpdate,
    quickAddTemplateDelete,
    quickAddTemplateUse,
    quickAddPinsSet,
    quickAddTemplatePin,
    quickAddTemplateUnpin,
    quickAddSuggestionDismiss,
  ];
}
