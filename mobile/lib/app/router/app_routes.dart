import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/auth/session_tokens.dart';
import 'package:montra_mobile/core/help/help_guide.dart';

/// Route paths. Deep links use the same paths as the web portal so one
/// emailed URL works for both clients.
abstract final class AppRoutes {
  static const String root = '/';
  static const String splash = '/splash';
  static const String welcome = '/welcome';
  static const String signIn = '/sign-in';
  static const String signUp = '/sign-up';
  static const String checkEmail = '/check-email';
  static const String forgotPassword = '/forgot-password';
  static const String verifyEmail = '/verify-email';
  static const String resetPassword = '/reset-password';

  static const String profile = '/profile';
  static const String security = '/profile/security';
  static const String sessions = '/profile/security/sessions';
  static const String changePassword = '/profile/security/password';
  static const String twoStep = '/profile/security/two-step';

  /// Passkeys registered on the web: rename and remove (AUTH-014).
  static const String passkeys = '/profile/security/passkeys';

  /// Connected accounts (Google) (AUTH-014).
  static const String linkedAccounts = '/profile/security/linked-accounts';

  /// Where Google sends the browser back (`?code=…&state=…`); opened as an
  /// App Link or from the pasted link. Same path as the web portal.
  static const String googleCallback = '/auth/google/callback';

  /// Profile details and photo (`PATCH /me`).
  static const String editProfile = '/profile/edit';

  /// Preferences and accessibility (`PATCH /me/preferences`).
  static const String preferences = '/profile/preferences';

  /// Post-sign-up setup (every step can be skipped).
  static const String onboarding = '/onboarding';

  /// Home tab: the dashboard.
  static const String home = '/home';
  static const String dashboardWidgets = '/home/widgets';

  /// Transactions tab. Accepts the list filters as query parameters
  /// (`from`, `to`, `category_id`, `merchant_id`, `account_id`, …), so the
  /// server's dashboard `drill_down_path` links open directly.
  static const String transactions = '/transactions';
  static const String newTransaction = '/transactions/new';
  static const String newTransfer = '/transactions/transfer';

  /// Possible transfers: expense + income pairs to convert (or dismiss).
  static const String transferSuggestions =
      '/transactions/transfer-suggestions';

  /// Accounts and payment methods (opened from Profile and Home).
  static const String accounts = '/accounts';
  static const String newAccount = '/accounts/new';
  static const String paymentMethods = '/payment-methods';
  static const String newPaymentMethod = '/payment-methods/new';

  static String accountDetail(String id) => '/accounts/${_seg(id)}';
  static String editAccount(String id) => '/accounts/${_seg(id)}/edit';

  /// The balance-adjustment flow of account [id]; [target] pre-fills the
  /// balance it should have (e.g. a loan's schedule).
  static String adjustAccount(String id, {String? target}) => Uri(
    path: '/accounts/${_seg(id)}/adjust',
    queryParameters: _query(<String, String>{'target': ?target}),
  ).toString();
  static String editPaymentMethod(String id) =>
      '/payment-methods/${_seg(id)}/edit';
  static String transactionDetail(String id) => '/transactions/${_seg(id)}';
  static String editTransaction(String id) => '/transactions/${_seg(id)}/edit';
  static String refundTransaction(String id, {bool reimbursement = false}) =>
      '/transactions/${_seg(id)}/refund'
      '${reimbursement ? '?type=reimbursement' : ''}';
  static String transferDetail(String id) =>
      '/transactions/transfers/${_seg(id)}';

  /// Converts expense or income [id] into a transfer (counterpart picker).
  static String convertToTransfer(String id) =>
      '/transactions/${_seg(id)}/convert-transfer';

  /// New expense or income, optionally preset to [accountId].
  static String newTransactionOf(String type, {String? accountId}) => Uri(
    path: newTransaction,
    queryParameters: <String, String>{'type': type, 'account_id': ?accountId},
  ).toString();

  // Round 2: organizing (categories, rules, tags, merchants).
  static const String categories = '/categories';
  static const String newCategory = '/categories/new';
  static String editCategory(String id) => '/categories/${_seg(id)}/edit';
  static const String categoryRules = '/category-rules';
  static const String newCategoryRule = '/category-rules/new';
  static String editCategoryRule(String id) =>
      '/category-rules/${_seg(id)}/edit';
  static const String tags = '/tags';
  static const String merchants = '/merchants';
  static String merchantDetail(String id) => '/merchants/${_seg(id)}';
  static String editMerchant(String id) => '/merchants/${_seg(id)}/edit';

  // Round 2: budgets.
  static const String budgets = '/budgets';
  static const String newBudget = '/budgets/new';
  static const String budgetAlerts = '/budget-alerts';
  static String budgetDetail(String id) => '/budgets/${_seg(id)}';
  static String editBudget(String id) => '/budgets/${_seg(id)}/edit';

  // Round 2: recurring rules, bills and the planning calendar.
  static const String recurring = '/recurring';
  static const String newRecurring = '/recurring/new';
  static String recurringDetail(String id) => '/recurring/${_seg(id)}';
  static String editRecurring(String id) => '/recurring/${_seg(id)}/edit';
  static const String bills = '/bills';
  static const String newBill = '/bills/new';
  static String billDetail(String id) => '/bills/${_seg(id)}';
  static String editBill(String id) => '/bills/${_seg(id)}/edit';
  static String payBill(String id) => '/bills/${_seg(id)}/pay';
  static const String calendar = '/calendar';

  // Round 2: subscriptions.
  static const String subscriptions = '/subscriptions';
  static const String newSubscription = '/subscriptions/new';
  static const String subscriptionDetections = '/subscriptions/detections';
  static String subscriptionDetail(String id) => '/subscriptions/${_seg(id)}';
  static String editSubscription(String id) =>
      '/subscriptions/${_seg(id)}/edit';

  // Round 2: goals.
  static const String goals = '/goals';
  static const String newGoal = '/goals/new';
  static String goalDetail(String id) => '/goals/${_seg(id)}';
  static String editGoal(String id) => '/goals/${_seg(id)}/edit';

  // Think Twice: the cooling-off wishlist. Item and buddy paths match the
  // notification deep links (`/think-twice/items/{id}`,
  // `/think-twice/items/{id}/decide`, `/think-twice/buddy/{requestId}`).
  static const String thinkTwice = '/think-twice';
  static const String thinkTwiceNew = '/think-twice/new';
  static const String thinkTwiceStats = '/think-twice/stats';
  static const String thinkTwiceSettings = '/think-twice/settings';
  static const String thinkTwiceBuddyInbox = '/think-twice/buddy';

  /// The list opened on one tab (`waiting`, `decide`, `bought`, `skipped`).
  static String thinkTwiceTab(String tab) => Uri(
    path: thinkTwice,
    queryParameters: <String, String>{'tab': tab},
  ).toString();

  /// Add, with [link] (an https link shared from another app) filled in.
  static String thinkTwiceNewWithLink(String link) => Uri(
    path: thinkTwiceNew,
    queryParameters: <String, String>{'link': link},
  ).toString();
  static String thinkTwiceItem(String id) => '/think-twice/items/${_seg(id)}';
  static String editThinkTwiceItem(String id) =>
      '/think-twice/items/${_seg(id)}/edit';
  static String thinkTwiceDecide(String id) =>
      '/think-twice/items/${_seg(id)}/decide';
  static String thinkTwiceBuddyRequest(String id) =>
      '/think-twice/buddy/${_seg(id)}';

  // Lend & Borrow: one-to-one IOUs for money and things. IOU and item
  // paths match the notification deep links (`/lend-borrow/ious/{id}`,
  // `/lend-borrow/items/{id}`).
  static const String lendBorrow = '/lend-borrow';
  static const String lendBorrowNewMoney = '/lend-borrow/ious/new';
  static const String lendBorrowNewThing = '/lend-borrow/items/new';

  /// The home screen opened on one tab (`money`, `things`, `settled`).
  static String lendBorrowTab(String tab) => Uri(
    path: lendBorrow,
    queryParameters: <String, String>{'tab': tab},
  ).toString();

  /// New money record, optionally as `lent` or `borrowed` and with a
  /// friend ([userId]) or a typed [name] filled in.
  static String lendBorrowNewMoneyFor({
    String? direction,
    String? userId,
    String? name,
  }) => Uri(
    path: lendBorrowNewMoney,
    queryParameters: _query(<String, String>{
      'direction': ?direction,
      'user_id': ?userId,
      'name': ?name,
    }),
  ).toString();

  /// New thing record, optionally `lent` or `borrowed`.
  static String lendBorrowNewThingFor({String? direction}) => Uri(
    path: lendBorrowNewThing,
    queryParameters: _query(<String, String>{'direction': ?direction}),
  ).toString();
  static String lendBorrowIou(String id) => '/lend-borrow/ious/${_seg(id)}';
  static String editLendBorrowIou(String id) =>
      '/lend-borrow/ious/${_seg(id)}/edit';
  static String lendBorrowItem(String id) => '/lend-borrow/items/${_seg(id)}';
  static String editLendBorrowItem(String id) =>
      '/lend-borrow/items/${_seg(id)}/edit';

  /// Everything with one person: a Montra user ([userId]) or a typed name.
  static String lendBorrowPerson({String? userId, String? name}) => Uri(
    path: '/lend-borrow/person',
    queryParameters: _query(<String, String>{
      'user_id': ?userId,
      'name': ?name,
    }),
  ).toString();

  /// "Move to Lend & Borrow" for the balance between the user and
  /// [otherUserId] in group [groupId] ([amount] is a suggestion).
  static String lendBorrowMoveGroupBalance(
    String groupId,
    String otherUserId, {
    String? amount,
    String? currency,
  }) => Uri(
    path: '/lend-borrow/group-conversions/new',
    queryParameters: <String, String>{
      'group_id': groupId,
      'other_user_id': otherUserId,
      'amount': ?amount,
      'currency': ?currency,
    },
  ).toString();

  // Gift Register (§3.37): the private Shagun & Gift Register. Event and
  // season paths match the notification deep links (`/gifts/events/{id}`,
  // `/gifts/seasons/{id}`, `/gifts?register={id}`).
  static const String gifts = '/gifts';
  static const String giftFamilies = '/gifts/families';
  static const String giftEvents = '/gifts/events';
  static const String giftSeasons = '/gifts/seasons';
  static const String giftSettings = '/gifts/settings';

  /// Invitations to co-edit a friend's gift register (the invitation
  /// notification's deep link).
  static const String giftInvitations = '/gifts/invitations';

  /// Gifts home showing register [id] (one the user co-edits).
  static String giftsRegister(String id) => Uri(
    path: gifts,
    queryParameters: <String, String>{'register': id},
  ).toString();

  /// The family list searching for [query].
  static String giftFamiliesSearch(String query) => Uri(
    path: giftFamilies,
    queryParameters: _query(<String, String>{'q': query}),
  ).toString();
  static String giftFamily(String id) => '/gifts/families/${_seg(id)}';
  // Money Map & Trusted Contact (§3.40).
  static const String moneyMap = '/money-map';
  static const String moneyMapLetter = '/money-map/letter';
  static const String moneyMapReleaseSettings = '/money-map/release-settings';
  static const String moneyMapAccessLog = '/money-map/access-log';
  static const String moneyMapTrusted = '/money-map/trusted';
  static String moneyMapSection(String section) =>
      '/money-map/sections/${_seg(section)}';
  static String moneyMapEntryNew(String section) =>
      '/money-map/sections/${_seg(section)}/entries/new';
  static String moneyMapEntry(String section, String id) =>
      '/money-map/sections/${_seg(section)}/entries/${_seg(id)}';
  static String moneyMapPreview(String contactId) =>
      '/money-map/contacts/${_seg(contactId)}/preview';
  static String moneyMapSnapshot(String id) =>
      '/money-map/snapshots/${_seg(id)}';
  // Insurance Tracker (Wave 4 §2). `/insurance/policies/{id}` is the
  // reminders' deep link and the calendar's premium_due / policy_ends target.
  static const String insurance = '/insurance';
  static const String insuranceNew = '/insurance/new';
  static String insurancePolicy(String id) => '/insurance/policies/${_seg(id)}';
  static String insurancePolicyEdit(String id) =>
      '/insurance/policies/${_seg(id)}/edit';
  // Cash-flow Forecast & Safe to Spend (Wave 4 §1). `/forecast` is the
  // low-balance alert's deep link and the calendar's low_balance target;
  // `/forecast/planned` is the planned-item-overdue alert's.
  static const String forecast = '/forecast';
  static const String forecastPlanned = '/forecast/planned';
  static const String forecastSettings = '/forecast/settings';
  static const String forecastPlannedNew = '/forecast/planned/new';
  static String forecastPlannedEdit(String id) =>
      '/forecast/planned/${_seg(id)}/edit';
  // Money Health Check (Wave 4 §5). `/health` is the monthly notice's deep
  // link and the Home card's target.
  static const String healthCheck = '/health';
  static const String healthCheckSettings = '/health/settings';
  static String healthMeasure(String key) => '/health/measures/${_seg(key)}';
  // Weekly Review (Wave 4 §6). `/review` is the reminder's deep link and the
  // Home card's target.
  static const String weeklyReview = '/review';
  static const String weeklyReviewHistory = '/review/history';
  static String weeklyReviewRecord(String id) => '/review/${_seg(id)}';
  // Investments & Net Worth (Wave 3 §3).
  static const String investments = '/investments';
  static const String investmentsNew = '/investments/new';
  static const String netWorth = '/net-worth';
  static String holding(String id) => '/investments/holdings/${_seg(id)}';

  // Quick Add (Wave 4 §3): manage templates, add one from scratch, edit
  // (or fix) one.
  static const String quickAdd = '/quick-add';
  static const String quickAddNew = '/quick-add/new';
  static String quickAddEdit(String id) => '/quick-add/${_seg(id)}/edit';
  // Reimbursement Claims (Wave 3 §4).
  static const String claims = '/claims';
  static const String claimsNew = '/claims/new';
  static String claim(String id) => '/claims/${_seg(id)}';
  static String claimEdit(String id) => '/claims/${_seg(id)}/edit';
  static String claimAddItems(String id) => '/claims/${_seg(id)}/add';
  // Tax Saver Tracker (Wave 3 §6). Years are start years (2026 = FY
  // 2026-27); `/tax-saver` is the reminder's deep link.
  static const String taxSaver = '/tax-saver';
  static String taxSaverYear(int year) => Uri(
    path: taxSaver,
    queryParameters: <String, String>{'year': '$year'},
  ).toString();
  static String taxSaverCategory(int year, String category) =>
      '/tax-saver/years/$year/categories/${_seg(category)}';

  /// A new Tax Saver entry of [year]; [transactionId] starts it from one of
  /// your transactions ([transactionLabel] is how the form shows it), as
  /// Insurance's "Add to Tax Saver" does for a paid premium.
  static String taxSaverEntryNew(
    int year, {
    String? category,
    String? transactionId,
    String? transactionLabel,
  }) {
    final Map<String, String> q = <String, String>{
      'category': ?category,
      'transaction_id': ?transactionId,
      'transaction_label': ?transactionLabel,
    };
    return Uri(
      path: '/tax-saver/years/$year/entries/new',
      queryParameters: q.isEmpty ? null : q,
    ).toString();
  }

  static String taxSaverEntry(String id) => '/tax-saver/entries/${_seg(id)}';
  static String taxSaverEntryEdit(String id) =>
      '/tax-saver/entries/${_seg(id)}/edit';
  static String taxSaverRentReceipts(int year) =>
      '/tax-saver/years/$year/rent-receipts';
  static String taxSaverDocuments(int year) =>
      '/tax-saver/years/$year/documents';
  // Year in Review (Wave 3 §8). Periods are keys: `2025`, `FY2025` or
  // `2025-10`; `/year-in-review/{period}` is the notifications' deep link.
  static const String yearInReview = '/year-in-review';
  static String yearInReviewRecap(String period) =>
      '/year-in-review/${_seg(period)}';
  // Loans & EMI Planner (Wave 3 §1).
  static const String loans = '/loans';
  static const String loansNew = '/loans/new';
  static const String loansPlanner = '/loans/planner';
  static String loan(String id) => '/loans/${_seg(id)}';
  static String loanEdit(String id) => '/loans/${_seg(id)}/edit';
  static String loanSchedule(String id) => '/loans/${_seg(id)}/schedule';
  static String loanWhatIf(String id) => '/loans/${_seg(id)}/what-if';
  static String loanMatch(String id) => '/loans/${_seg(id)}/match';
  static String loanTimeline(String id) => '/loans/${_seg(id)}/timeline';
  static String loanYears(String id) => '/loans/${_seg(id)}/years';
  static String loanLenderSchedule(String id) =>
      '/loans/${_seg(id)}/lender-schedule';

  /// Records a `prepayment`, `rate_change`, `moratorium` or `foreclosure`.
  static String loanRecordEvent(String id, String kind) => Uri(
    path: '/loans/${_seg(id)}/events/new',
    queryParameters: <String, String>{'kind': kind},
  ).toString();

  /// Loans opened on one `status` filter (`closed`, `archived`, `all`).
  static String loansFilter(String status) => Uri(
    path: loans,
    queryParameters: <String, String>{'status': status},
  ).toString();
  // Credit Card Manager (Wave 3 §2).
  static const String creditCards = '/cards';
  static String creditCard(String id) => '/cards/${_seg(id)}';
  static String creditCardSettings(String id) => '/cards/${_seg(id)}/settings';
  static String creditCardPayment(String id) => '/cards/${_seg(id)}/payment';
  static String creditCardFee(String id) => '/cards/${_seg(id)}/fees/new';
  static String creditCardEmi(String id) => '/cards/${_seg(id)}/emis/new';

  /// A cycle's statement next to Montra's total (`YYYY-MM-DD`).
  static String creditCardCycle(String id, String statementDate) =>
      '/cards/${_seg(id)}/cycles/${_seg(statementDate)}';

  /// Records the statement of [statementDate] (`YYYY-MM-DD`) or, with
  /// [statementId], edits that recorded statement.
  static String creditCardStatement(
    String id, {
    String? statementDate,
    String? statementId,
  }) => Uri(
    path: '/cards/${_seg(id)}/statements/new',
    queryParameters: _query(<String, String>{
      'date': ?statementDate,
      'statement_id': ?statementId,
    }),
  ).toString();
  static String creditCardStatementHistory(String id, String statementId) =>
      '/cards/${_seg(id)}/statements/${_seg(statementId)}/history';
  // Things I Own (§3.38).
  static const thingsIOwn = '/things-i-own';
  static String ownedItem(String id) => '/things-i-own/items/${_seg(id)}';
  static const String thingsIOwnNew = '/things-i-own/new';
  static const String thingsIOwnInventory = '/things-i-own/inventory';
  static const String thingsIOwnSettings = '/things-i-own/settings';

  /// Things I Own opened on one filter (`returnable`, `warranty_ending`,
  /// `service_due`, `ended`, `all`).
  static String thingsIOwnFilter(String filter) => Uri(
    path: thingsIOwn,
    queryParameters: <String, String>{'filter': filter},
  ).toString();

  /// A new item, pre-filled from a transaction, a receipt or a bought
  /// Think Twice item (`GET /owned-items/prefill`).
  static String ownedItemNew({
    String? transactionId,
    String? receiptId,
    String? wishlistItemId,
  }) => Uri(
    path: thingsIOwnNew,
    queryParameters: _query(<String, String>{
      'transaction_id': ?transactionId,
      'receipt_id': ?receiptId,
      'wishlist_item_id': ?wishlistItemId,
    }),
  ).toString();
  static String editOwnedItem(String id) =>
      '/things-i-own/items/${_seg(id)}/edit';

  /// The claim flow of item [id], optionally for claim [claimId].
  static String ownedItemClaimPack(String id, {String? claimId}) => Uri(
    path: '/things-i-own/items/${_seg(id)}/claim-pack',
    queryParameters: _query(<String, String>{'claim_id': ?claimId}),
  ).toString();
  // My Price Book (§6).
  // Shopping Lists (WAVE4 §4).
  static const String shopping = '/shopping';
  static String shoppingList(String id) => '/shopping/${_seg(id)}';
  static String shoppingFinish(String id) => '/shopping/${_seg(id)}/finish';

  static const String priceBook = '/price-book';
  static const String priceBookNew = '/price-book/new';
  static const String priceBookInflation = '/price-book/inflation';
  static const String priceBookSettings = '/price-book/settings';
  static String priceBookProduct(String id) =>
      '/price-book/products/${_seg(id)}';
  static String priceBookEdit(String id) =>
      '/price-book/products/${_seg(id)}/edit';

  /// Fuel product [id]'s page with its fill-up form open (IDs only: a
  /// receipt's fuel line for a vehicle).
  static String priceBookFill(String id) => '${priceBookProduct(id)}?fill=1';
  static String priceBookVehicle(String vehicleItemId) =>
      '/price-book/vehicles/${_seg(vehicleItemId)}';

  /// Tracked products found on receipt [receiptId] (confirm or edit).
  static String priceBookReceipt(String receiptId) =>
      '/price-book/receipts/${_seg(receiptId)}';

  /// "Add to Price Book" from expense [transactionId].
  static String priceBookFromTransaction(String transactionId) => Uri(
    path: '/price-book/add',
    queryParameters: <String, String>{'transaction_id': transactionId},
  ).toString();

  /// "Track this product" from line [lineItemId] of receipt [receiptId]
  /// (IDs only: the form reads the line's name and capture rule from the
  /// receipt's suggestions).
  static String priceBookNewFromReceipt({
    required String receiptId,
    required String lineItemId,
  }) => Uri(
    path: priceBookNew,
    queryParameters: <String, String>{
      'receipt_id': receiptId,
      'line_item_id': lineItemId,
    },
  ).toString();

  static String giftEvent(String id) => '/gifts/events/${_seg(id)}';
  static String giftEventEdit(String id) => '/gifts/events/${_seg(id)}/edit';
  static String giftEnvelopes(String id) =>
      '/gifts/events/${_seg(id)}/envelopes';
  static String giftEnvelopesFinish(String id) =>
      '/gifts/events/${_seg(id)}/envelopes/finish';
  static String giftSeason(String id) => '/gifts/seasons/${_seg(id)}';

  /// Edit one gift.
  static String giftEdit(String id) => '/gifts/entries/${_seg(id)}/edit';

  /// A new event, optionally `ours` / `theirs` and hosted by [familyId].
  static String giftEventNew({String? side, String? familyId}) => Uri(
    path: '/gifts/events/new',
    queryParameters: _query(<String, String>{
      'side': ?side,
      'family': ?familyId,
    }),
  ).toString();

  /// A new gift, optionally `given` / `received`, at [eventId], from or to
  /// [familyId].
  static String giftNew({
    String? direction,
    String? eventId,
    String? familyId,
  }) => Uri(
    path: '/gifts/new',
    queryParameters: _query(<String, String>{
      'direction': ?direction,
      'event': ?eventId,
      'family': ?familyId,
    }),
  ).toString();

  // Round 3: receipts (reviewed by hand; nothing is read automatically).
  static const String receipts = '/receipts';

  /// Add receipts from photos and files (several pages or receipts).
  static const String newReceipt = '/receipts/new';
  static String receiptDetail(String id) => '/receipts/${_seg(id)}';
  static String reviewReceipt(String id) => '/receipts/${_seg(id)}/review';
  static String matchReceipt(String id) => '/receipts/${_seg(id)}/match';
  static String recordReceipt(String id) => '/receipts/${_seg(id)}/record';

  // Round 3: statement imports.
  static const String imports = '/imports';
  static const String newImport = '/imports/new';

  /// Import history, optionally for one account.
  static String importsOf({String? accountId}) => Uri(
    path: imports,
    queryParameters: _query(<String, String>{'account_id': ?accountId}),
  ).toString();

  /// The import wizard, optionally starting with [accountId] chosen.
  static String newImportFor({String? accountId}) => Uri(
    path: newImport,
    queryParameters: _query(<String, String>{'account_id': ?accountId}),
  ).toString();
  static String importDetail(String id) => '/imports/${_seg(id)}';
  static String importMapping(String id) => '/imports/${_seg(id)}/mapping';

  /// An import's rows, optionally only those with [status].
  static String importRows(String id, {String? status}) => Uri(
    path: '/imports/${_seg(id)}/rows',
    queryParameters: _query(<String, String>{'status': ?status}),
  ).toString();

  // Cash Drawer: a cash account's drawer and its count screen (from the
  // account, Home and count reminders `/accounts/{id}/cash`).
  static String cashDrawer(String accountId) =>
      '/accounts/${_seg(accountId)}/cash';

  /// Counting the whole drawer, or one envelope with [envelopeId].
  static String cashCount(String accountId, {String? envelopeId}) => Uri(
    path: '/accounts/${_seg(accountId)}/cash/count',
    queryParameters: _query(<String, String>{'envelope': ?envelopeId}),
  ).toString();

  /// One count of a cash account (from the drawer's history).
  static String cashCountDetail(String accountId, String countId) =>
      '/accounts/${_seg(accountId)}/cash/counts/${_seg(countId)}';

  // Automation Rules: the rules list (with recent runs and the proposals
  // inbox), the rule editor, apply-to-past and its run screen. Deep links:
  // `/automation/suggestions`, `/automation/runs/{id}`.
  static const String automationRules = '/automation';
  static const String newAutomationRule = '/automation/new';
  static const String automationSuggestions = '/automation/suggestions';
  static String automationRule(String id) => '/automation/${_seg(id)}';
  static String automationApply(String id) => '/automation/${_seg(id)}/apply';
  static String automationRun(String id) => '/automation/runs/${_seg(id)}';

  // Round 3: reconciliation (from the account detail screen).
  static String reconcileAccount(String accountId) =>
      '/accounts/${_seg(accountId)}/reconcile';

  /// A new statement balance check, optionally for an import's statement.
  static String newReconciliation(String accountId, {String? importBatchId}) =>
      Uri(
        path: '/accounts/${_seg(accountId)}/reconcile/new',
        queryParameters: _query(<String, String>{
          'import_batch_id': ?importBatchId,
        }),
      ).toString();

  // Round 3: analytics and reports.
  static const String analytics = '/analytics';
  static const String analyticsCompare = '/analytics/compare';

  /// One analytics report (`cash-flow`, `categories`, `expenses`, `income`,
  /// `merchants`, `accounts`, `budgets`, `goals`, `subscriptions`,
  /// `recurring`), with the period and currency in [query].
  static String analyticsReport(
    String report, {
    Map<String, String> query = const <String, String>{},
  }) => Uri(
    path: '/analytics/${_seg(report)}',
    queryParameters: query.isEmpty ? null : query,
  ).toString();
  static const String reports = '/reports';
  static const String newReport = '/reports/new';
  static const String reportSchedules = '/reports/schedules';
  static const String newReportSchedule = '/reports/schedules/new';
  static String reportDetail(String id) => '/reports/${_seg(id)}';

  // Round 3: exchange rates (opened from Profile).
  static const String exchangeRates = '/exchange-rates';
  static const String newExchangeRate = '/exchange-rates/new';
  static const String currencyConverter = '/exchange-rates/convert';

  // Round 4: friends (exact-username search; privacy settings).
  static const String friends = '/friends';
  static const String blockedAndMuted = '/friends/blocked';
  static const String socialSettings = '/friends/settings';

  /// The friends screen opened on one tab (`friends`, `requests`, `find`).
  static String friendsTab(String tab) => Uri(
    path: friends,
    queryParameters: <String, String>{'tab': tab},
  ).toString();

  // Round 4: groups.
  static const String groups = '/groups';
  static const String newGroup = '/groups/new';

  /// Join by link: the invitation token travels in the URL fragment
  /// (`/groups/join#token=…`), never in the path or query.
  static const String joinGroup = '/groups/join';
  static String groupDetail(String id) => '/groups/${_seg(id)}';
  static String groupSettings(String id) => '/groups/${_seg(id)}/settings';
  static String groupActivity(String id) => '/groups/${_seg(id)}/activity';

  // Round 4: group money.
  static String groupExpenses(String id) => '/groups/${_seg(id)}/expenses';
  static String newGroupExpense(String id) =>
      '/groups/${_seg(id)}/expenses/new';
  static String groupExpenseDetail(String id, String expenseId) =>
      '/groups/${_seg(id)}/expenses/${_seg(expenseId)}';
  static String editGroupExpense(String id, String expenseId) =>
      '/groups/${_seg(id)}/expenses/${_seg(expenseId)}/edit';
  static String groupBalances(String id) => '/groups/${_seg(id)}/balances';
  static String groupSettlements(String id) =>
      '/groups/${_seg(id)}/settlements';

  /// Record a settlement, optionally preset from a suggestion.
  static String newGroupSettlement(
    String id, {
    String? payerId,
    String? payeeId,
    String? amount,
  }) => Uri(
    path: '/groups/${_seg(id)}/settlements/new',
    queryParameters: _query(<String, String>{
      'payer': ?payerId,
      'payee': ?payeeId,
      'amount': ?amount,
    }),
  ).toString();
  static String groupSettlementDetail(String id, String settlementId) =>
      '/groups/${_seg(id)}/settlements/${_seg(settlementId)}';
  static String groupRecurring(String id) => '/groups/${_seg(id)}/recurring';
  static String newGroupRecurring(String id) =>
      '/groups/${_seg(id)}/recurring/new';
  static String groupRecurringDetail(String id, String ruleId) =>
      '/groups/${_seg(id)}/recurring/${_seg(ruleId)}';
  static String groupReports(String id) => '/groups/${_seg(id)}/reports';

  // Kitty — Group Pool (a group's pools of money held by one member).
  static String groupKitties(String id) => '/groups/${_seg(id)}/kitties';
  static String newGroupKitty(String id) => '/groups/${_seg(id)}/kitties/new';
  static String groupKitty(String id, String kittyId) =>
      '/groups/${_seg(id)}/kitties/${_seg(kittyId)}';

  // Import from Splitwise (a group's import history, a new import and one
  // import draft or result).
  static String groupSplitwiseImport(String id) =>
      '/groups/${_seg(id)}/splitwise-import';
  static String newGroupSplitwiseImport(String id) =>
      '/groups/${_seg(id)}/splitwise-import/new';
  static String groupSplitwiseImportBatch(String id, String batchId) =>
      '/groups/${_seg(id)}/splitwise-import/${_seg(batchId)}';

  // Round 5: communities, posts and challenges.
  static const String communities = '/communities';
  static const String newCommunity = '/communities/new';

  /// Join by link (`/communities/join#token=…`).
  static const String joinCommunity = '/communities/join';

  /// A community by ID or URL name (slug).
  static String communityPage(String ref) => '/communities/${_seg(ref)}';
  static String communitySettings(String ref) =>
      '/communities/${_seg(ref)}/settings';
  static String communityModeration(String ref) =>
      '/communities/${_seg(ref)}/moderation';
  static String communityMembers(String ref) =>
      '/communities/${_seg(ref)}/members';
  static String postDetail(String id) => '/posts/${_seg(id)}';
  static const String challenges = '/challenges';
  static const String newChallenge = '/challenges/new';
  static String challengeDetail(String id) => '/challenges/${_seg(id)}';

  /// A new challenge for group [groupId].
  static String newGroupChallenge(String groupId) => Uri(
    path: newChallenge,
    queryParameters: <String, String>{'group_id': groupId},
  ).toString();
  static String editChallenge(String id) => '/challenges/${_seg(id)}/edit';

  /// Moderation decisions about the signed-in user, their appeals and the
  /// reports they filed.
  static const String myModeration = '/moderation';

  // Round 5: notifications, search, insights and integrations.
  static const String notifications = '/notifications';
  static const String notificationSettings = '/notifications/settings';
  static const String search = '/search';

  /// Insights tab.
  static const String insights = '/insights';
  static const String insightMutes = '/insights/mutes';
  static String insightDetail(String id) => '/insights/${_seg(id)}';
  static const String integrations = '/integrations';

  /// Connected services, offering to connect [accountId].
  static String integrationsFor(String accountId) => Uri(
    path: integrations,
    queryParameters: <String, String>{'account_id': accountId},
  ).toString();

  /// Together tab: friends, groups, communities and challenges.
  static const String together = '/together';

  // Round 5: help, privacy and data.
  static const String help = '/help';
  static const String newSupportRequest = '/help/new';
  static String supportRequestDetail(String id) => '/help/requests/${_seg(id)}';

  /// Help guides, optionally only one topic's (`?topic=`).
  static const String helpGuides = HelpGuide.listPath;
  static String helpGuidesTopic(String topic) => Uri(
    path: helpGuides,
    queryParameters: <String, String>{'topic': topic},
  ).toString();

  /// One help guide.
  static String helpGuide(HelpGuide guide) => guide.path;

  /// Contact form for people who are signed out (public).
  static const String contact = '/contact';
  static const String privacy = '/privacy';

  /// Privacy screen scrolled to a data export (`/settings/privacy?export=`
  /// on the web).
  static String privacyExport(String exportId) => Uri(
    path: privacy,
    queryParameters: <String, String>{'export': exportId},
  ).toString();
  static const String deactivateAccount = '/privacy/deactivate';
  static const String deleteAccount = '/privacy/delete';
  static const String limits = '/limits';

  static String _seg(String id) => Uri.encodeComponent(id);

  /// `Uri(queryParameters: {})` adds a trailing `?`; leave the query out
  /// when every optional value is null.
  static Map<String, String>? _query(Map<String, String> q) =>
      q.isEmpty ? null : q;

  /// Where signed-in users land.
  static const String signedInHome = home;

  /// Only meaningful while signed out.
  static const Set<String> signedOutOnly = <String>{
    welcome,
    signIn,
    signUp,
    checkEmail,
    forgotPassword,
  };

  /// Emailed-link routes, reachable in every auth state.
  static const Set<String> linkRoutes = <String>{
    verifyEmail,
    resetPassword,
    googleCallback,
  };

  /// Public screens, reachable signed in or out (the signed-out contact
  /// form; signed-in users have Help & support).
  static const Set<String> publicRoutes = <String>{contact};

  /// Invitation links that need a signed-in user: a signed-out user is sent
  /// to sign-in with the link as `next`, and lands on it afterwards.
  static const Set<String> joinRoutes = <String>{joinGroup, joinCommunity};

  /// Query parameter carrying where to go after signing in.
  static const String nextParam = 'next';

  /// A safe in-app location from a `next` value: an absolute app path (no
  /// scheme or host, not `//…`) that is not an auth screen (sign-in,
  /// welcome, splash, onboarding, emailed-link screens, …), so following it
  /// can never leave the app or loop back to authentication. Otherwise null.
  static String? safeNext(String? value) {
    if (value == null || !value.startsWith('/') || value.startsWith('//')) {
      return null;
    }
    final Uri? uri = Uri.tryParse(value);
    if (uri == null || uri.hasScheme || uri.hasAuthority) {
      return null;
    }
    if (_notANextTarget.contains(_normalizePath(uri.path))) {
      return null;
    }
    return value;
  }

  /// Screens that are never a `next` destination.
  static const Set<String> _notANextTarget = <String>{
    ...signedOutOnly,
    ...linkRoutes,
    root,
    splash,
    onboarding,
  };

  /// Whether [path] is a screen that needs a signed-in user and is worth
  /// returning to after signing in.
  static bool isProtected(String path) {
    final String p = _normalizePath(path);
    return !_notANextTarget.contains(p) && !publicRoutes.contains(p);
  }

  /// [path] with `next` in its query when [next] is a safe destination
  /// (otherwise [path] unchanged).
  static String withNext(String path, String? next) {
    final String? safe = safeNext(next);
    if (safe == null) {
      return path;
    }
    return Uri(
      path: path,
      queryParameters: <String, String>{nextParam: safe},
    ).toString();
  }

  /// The safe `next` carried by [location], if any.
  static String? nextOf(Uri location) =>
      safeNext(location.queryParameters[nextParam]);

  static String _normalizePath(String path) {
    if (path.isEmpty) {
      return root;
    }
    if (path.length > 1 && path.endsWith('/')) {
      return path.substring(0, path.length - 1);
    }
    return path;
  }
}

/// The auth guard used by the router's top-level `redirect`.
///
/// Returns the location to redirect to, or null to stay on [location].
///
/// A protected location opened while signed out (or while the session is
/// being restored) is kept as `next` and opened after signing in, or after
/// the (skippable) setup for a new account. `next` is always an in-app path
/// and never an auth screen ([AppRoutes.safeNext]).
String? authRedirect(AuthState auth, Uri location) {
  final String path = _normalize(location.path);
  if (AppRoutes.linkRoutes.contains(path) ||
      AppRoutes.publicRoutes.contains(path)) {
    return null;
  }
  // Where to return to: this location when it is a protected screen,
  // otherwise the `next` it already carries (sign-in, splash, …).
  final String? next = AppRoutes.isProtected(path)
      ? AppRoutes.safeNext(_inApp(location))
      : AppRoutes.nextOf(location);
  switch (auth) {
    case AuthRestoring() || AuthRestoreFailed():
      if (path == AppRoutes.splash) {
        return null;
      }
      return AppRoutes.withNext(AppRoutes.splash, next);
    case SignedOut(:final SessionEndReason? reason):
      if (AppRoutes.signedOutOnly.contains(path)) {
        return null;
      }
      // An invitation link needs an account: sign in (or up) first and
      // come back to it. The token stays in the fragment of `next`.
      if (AppRoutes.joinRoutes.contains(path)) {
        return AppRoutes.withNext(AppRoutes.signIn, next);
      }
      // A voluntary sign-out starts over; nothing to return to.
      if (reason == SessionEndReason.signedOut) {
        return AppRoutes.welcome;
      }
      // After an involuntary or account-wide sign-out, go straight to the
      // sign-in form (which explains what happened).
      return AppRoutes.withNext(
        reason != null ? AppRoutes.signIn : AppRoutes.welcome,
        next,
      );
    case SignedIn(:final UserDto user):
      if (AppRoutes.signedOutOnly.contains(path) ||
          path == AppRoutes.splash ||
          path == AppRoutes.root) {
        // New accounts start with the (skippable) setup and continue to
        // the waiting link afterwards.
        if (!user.onboardingCompleted) {
          return AppRoutes.withNext(AppRoutes.onboarding, next);
        }
        return next ?? AppRoutes.signedInHome;
      }
      if (path == AppRoutes.onboarding && user.onboardingCompleted) {
        return next ?? AppRoutes.signedInHome;
      }
      return null;
  }
}

/// [location] as an in-app path with its query and fragment (a full URL
/// opened through an App Link keeps only those parts).
String _inApp(Uri location) => Uri(
  path: location.path.isEmpty ? AppRoutes.root : location.path,
  query: location.hasQuery ? location.query : null,
  fragment: location.hasFragment ? location.fragment : null,
).toString();

String _normalize(String path) {
  if (path.isEmpty) {
    return AppRoutes.root;
  }
  if (path.length > 1 && path.endsWith('/')) {
    return path.substring(0, path.length - 1);
  }
  return path;
}
