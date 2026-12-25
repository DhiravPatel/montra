# Changelog

Unreleased development history by phase (docs/IMPLEMENTATION_PLAN.md).
Dates are 2026-11-04 unless noted. Detailed evidence is in
IMPLEMENTATION_STATUS.md.

## Wave 5 — in progress (from 2026-12-19)

Ideas and order in `docs/FEATURE_IDEAS.md`.

- **Remembered import columns** (FEATURES.md §3.11, 2026-12-19): a CSV or
  XLSX statement whose heading line equals that of one of the person's last
  five completed imports into the same account reuses its mapping, also when
  the parser does not recognize the headings. It is used only when it reads
  at least as many rows as the suggestion; a rolled-back import is
  forgotten. Note code `mapping_remembered`; the heading line is stored in
  `import_batches.header_row` on confirm, so it outlives the raw rows. No
  migration. Web shows the note; the mobile client is still to be
  regenerated.
- **Copy a budget** (FEATURES.md §3.7, 2026-12-19): "Make a copy" on your own
  budget opens the create form with its settings. Starts today, shared with
  nobody. Web only so far.

- **Hide amounts** (FEATURES.md §3.26, 2026-12-22): an eye toggle in the
  web header masks every money figure on this device (`₹••••`, no sign or
  colour, chart axes too, "Amount hidden" for screen readers). Per device,
  followed across tabs, nothing sent to the server. Web only so far.
- **Saved splits** (FEATURES.md §3.18, 2026-12-22): save a percentage or
  shares split under a name and apply it to later group expenses. New
  `group_split_presets` and `group_split_preset_members` tables with RLS
  (members read and add; the creator or an admin edits or deletes), endpoints
  under `/groups/{id}/split-presets`, a cap of 20 per group, and inclusion
  in the data export. Web only so far.
- **Export to calendar** (FEATURES.md §3.8, 2026-12-22): download upcoming
  bills, renewals, EMIs and other dates as an `.ics` file for 30 days,
  3 months or 12 months. Built in the browser from `GET /calendar`, with
  titles in the app language, amounts only when asked, and stable UIDs so
  re-importing updates events. No API change. Web only so far.
- **Spending calendar** (FEATURES.md §3.12, 2026-12-22): a "Calendar" tab
  in Analytics with daily spending for a month, no-spend days, the longest
  no-spend streak and the biggest day, each day linking to its
  transactions. Built on `GET /analytics/expenses?granularity=day`. No API
  change. Web only so far.
- Tests: the Lend & Borrow new-loan tests now pin "today", so their
  promise and due-back dates stay in the future.
- **Renewals and Documents** (FEATURES.md §3.55, 2026-12-22): track expiry
  dates of passports, licences, PUC, vehicle registration, rent agreements,
  memberships and more, with reminders when the chosen window opens, 7 days
  before and on expiry (`renewals.reminders`, hourly; texts never name the
  document). Renew, archive, restore; expiries on the planning calendar and
  in search (scope `documents`). Only labels and at most the last four
  characters of a number; no file upload. Up to 300 per person. Migration
  `20261222000084_renewal_documents.sql`. API and web; mobile to do.
- **Household Help and Daily Hisaab** (FEATURES.md §3.56, 2026-12-23):
  attendance and salary for a maid, cook or driver (monthly or per day;
  paid leaves and optional deductions, extra days, raises from a date) and
  the daily log for milk, newspaper, tiffin and water (quantity × rate,
  skipped days). Mark only the days that differ; each month shows its sum
  line by line, with bonuses, deductions, payments and advances adjusted.
  Payments and advances can record or link a transaction. Up to 50 per
  person. Migration `20261223000085_household_hisaab.sql`. API and web;
  mobile to do.
- **Split transactions** (FEATURES.md §3.57, 2026-12-23): divide one
  expense or income across 2-20 categories (a supermarket bill into
  groceries, clothes and medicine). Category totals, budgets, insights and
  category-filtered analytics count each part in its own category; lists
  and exports stay one row per transaction. The transaction keeps the
  largest part's category; direct category and amount edits, rules and
  transfer conversion leave a split alone. Deferred trigger keeps parts
  adding up. Migration `20261223000086_transaction_splits.sql`. API and
  web; mobile to do.

## Wave 4 — in progress (from 2026-11-21)

Specified in `docs/WAVE4_FEATURES.md`, traced in section 32 of the
traceability matrix.

- **Weekly Review** (FEATURES.md §3.54, ADR-074, REV-001…032, 2026-11-28):
  a guided weekly tidy-up under Money → Weekly review. Thirteen tasks are
  computed live from the person's own records, each with a count and a link
  to the exact screen and filter that count comes from (transactions without
  a category, pending for a week or more, receipts to review, possible
  transfers and duplicates, bills due in 7 days or overdue, budgets at 80 %
  or more, renewals this week, goals behind pace, Lend & Borrow answers,
  draft claims, planned items past their date, low forecast days); a feature
  not used adds no task, a task ticks itself at zero and can be marked "not
  this week". The week in numbers (spending and income against the week
  before per currency, the three largest categories, the largest
  transaction) is in the app only. Finishing (idempotent, once a week) keeps
  a snapshot and an optional private note, immutable except the note; weeks
  finished in a row make a streak that survives a week-start change (a
  finished week counts for the week sharing four of its days). Optional
  reminder "Your weekly review is ready" (off by default, category
  `weekly_review`, job `weekly_review.reminders`). New additive list filters
  on `GET /insights`, `/bills`, `/budgets`, `/subscriptions` and `/goals`,
  shown on web and mobile with "Show all". Migration 20261119000082 (3
  tables), widget `weekly_review`, export and deletion.
- **Money Health Check** (FEATURES.md §3.53, ADR-073, HLTH-001…028, 2026-11-28):
  eight measures of the person's own money (Cushion, Savings rate, Debt
  load, Card utilization, Budgets kept, Bills on time, Cover on record,
  Records up to date), each with its exact figure (basis points or months
  with two decimals, rounded never in the person's favour), its band in
  words against thresholds the person can change (stated as rules of
  thumb), its formula, inputs with links, the records behind them and the
  period; "not enough data" naming the missing input; base currency only
  with other currencies listed as not included. No hidden score: the
  headline is "x of y in the good band". Liquid accounts (default: active
  cash, bank, savings and wallet accounts) and essential categories (none
  by default) are the person's choice; measures can be hidden. Snapshots on
  demand (at most one a day, idempotent) and monthly from the 1st for people
  who opened it (`health_check.snapshots`), immutable and figures only,
  with each measure's history as a chart and a table. Optional "Your
  monthly health check is ready." (off by default, category
  `health_check`). Pure maths `internal/domain/healthcalc`; inputs through
  `healthcheck.Sources` hooks over the features' own readers (a card EMI
  counted once, as the forecast does). Migration 20261119000081 (5 tables),
  8 operations, dashboard widget `health_check`, export and deletion. Web
  `/health` (Plan navigation), mobile from Home's "Review your money"
  shortcuts and the Home card. Small additive read-only readers:
  `analytics.CashFlowInTx`, `finance.AccountBalancesInTx`,
  `finance.SpendingCategoriesInTx`, `finance.RecordsActivityInTx`,
  `recurring.BillDuesInTx`, `cards.HealthCardsInTx`; the mobile deep links
  gained `/health…` and `/analytics`.
- **Insurance Tracker** (FEATURES.md §3.50, ADR-070, INS-001…022, 2026-11-28):
  policies of nine kinds with labels only (at most the last 4 characters of
  the policy number, a longer one refused with `masked_only`), a premium
  schedule computed from the first due date with month-end and leap-day
  handling (`domain/inscalc`), status computed on every read (active, in
  grace, lapsed as recorded; reinstate; matured, surrendered, claimed out,
  closed and reopen), premiums paid by linking one transaction (one premium
  per transaction; voiding it un-pays) or by recording the expense from the
  due row, renewals as numbered terms with history kept, cover on record per
  currency against the person's own target, premiums per year with the
  formula, a claims log with documents, reminders (30, 7 and 1 days, in
  grace, ends in 30 days; each once, each can be turned off). Migration
  20261119000078 (9 tables), 19 operations, job `insurance.reminders`,
  notification category `insurance`, search `policies`, calendar
  `premium_due` and `policy_ends`, dashboard widget `insurance`, Money Map
  `policy` records (label, kind, insurer only), file purpose
  `insurance_document`, `/limits` `max_policies` 200, export and deletion.
  Hooks `UpcomingPremiumsInTx` (forecast) and `CoverOnRecordInTx` (health
  check) are exposed, not yet connected. Web `/insurance` (Plan
  navigation), mobile from Home's Plan shortcuts. Small additive changes
  elsewhere: Tax Saver's web new-entry page accepts `?transaction_id=` (the
  "Add to Tax Saver" offer; nothing is added automatically), Money Map gained
  the `OpenPolicies` source slot.
- **Cash-flow Forecast & Safe to Spend** (FEATURES.md §3.49, ADR-069,
  FCST-001…020, 2026-11-28): the projected balance of every account for each
  day of the next 30, 60 or 90 days from what is already scheduled (unpaid
  bills and recurring rules, subscription renewals, loan EMIs, card dues as
  recorded, SIP installments and deposit maturities) and hand-added planned
  items; low days under each account's buffer; "Safe to spend" per currency
  up to the next income with its formula and every counted item; a what-if
  that saves nothing; varying amounts as "estimate, last amount" or
  excluded and counted as "amount unknown"; each item counted once (a bill
  and its rule, a card EMI that is also a loan). Pure engine
  `internal/domain/cashflow` (unit, random-invariant and fuzz tests),
  sources wired through `forecast.Source` hooks. Migration 20261119000077
  (5 tables), 13 operations, job `forecast.alerts` (two opt-in alerts),
  notification category `forecast`, dashboard widget `safe_to_spend`,
  calendar kind `low_balance`, `/limits` `max_open_planned_items` 200,
  export and deletion. Web `/forecast`, `/forecast/planned`,
  `/forecast/settings` (Plan navigation), mobile from Home's Plan
  shortcuts and the dashboard card. Small additive readers in
  `recurring`, `subscriptions` and `investments` (`ForecastInTx`).
- **Shopping Lists** (FEATURES.md §3.52, ADR-072, SHOP-001…019, 2026-11-28):
  lists with estimates from the Price Book (last price paid, per unit ×
  quantity by its unit and pack rules, labelled with the date; a typed
  estimate overrides it), exact totals that say how many items have no
  estimate, "left in <budget> this period", shared with friends or a group
  with access enforced by RLS over live friendships and membership,
  idempotent ticks that never lose each other, a short poll while a list is
  open, and "Record the purchase" through the existing add-expense forms,
  linked once, with prices paid added to the Price Book. Migration
  20261119000080 (4 tables), 19 operations, jobs `shopping.notify_shared`
  and `shopping.notify_changed`, notification categories `shopping` and
  `shopping_changes`, `/limits` `max_open_shopping_lists` 50 and
  `max_shopping_list_items` 200, export ("shared with me" for members) and
  deletion. Web `/shopping` (Plan navigation), mobile from Home's Plan
  shortcuts. Small additive changes elsewhere: the web add-expense and group
  add-expense pages accept `?shopping_list=` and return to the finish step;
  the mobile `TransactionPrefill.merchantName` and the group expense form's
  `description` / `return=created`; Price Book's point source
  `shopping_list`.
- **Quick Add** (FEATURES.md §3.51, ADR-071, QADD-001…013, 2026-11-28):
  transaction templates (expense, income, transfer) with an optional
  amount; up to 8 pinned favourites in the person's order, shown as one
  row on Home and at the top of the add form on web and mobile; one tap
  records an ordinary transaction dated today through the same function
  as a hand-made one (rules, automation, budgets, duplicate hints,
  history) with an Idempotency-Key, Undo is the existing void; templates
  whose account, category, merchant, payment method or tags went away are
  "needs fixing" and open the full form with their valid parts; versioned
  pins safe under concurrent edits; "Save as a favourite?" suggestions from
  a stated 3-times-in-60-days rule with permanent dismissals; 100
  templates per person on /limits. Migration 20261119000079. The body of
  `finance.CreateTransaction` moved, unchanged, into
  `finance.CreateManualInTx` so Quick Add can call it.

## Wave 3 — Eight new features, Wave 2 fixes and reviews (2026-11-20)

Specified in `docs/WAVE3_FEATURES.md`, described in `docs/FEATURES.md`
§3.41–§3.48 and traced in section 31 of the traceability matrix. Built on
the Go API and worker, web and mobile, with en and hi strings.

- **Automation Rules** (migration 000057, ADR-058): "when a transaction
  looks like this, do that" rules that run inside the transaction that
  creates it, with a preview that matches the result, apply to past
  transactions as a job with progress and cancel, history and exact undo,
  and group-split proposals that share nothing until confirmed.
- **Loans & EMI Planner** (000058, ADR-059): loans on liability accounts
  with an exact amortization schedule, EMI links that never change a
  balance, prepayments, rate changes, moratoriums and foreclosure,
  what-ifs, lender schedules and a debt-free planner across loans and
  cards.
- **Credit Card Manager** (000060, ADR-061): billing cycles computed from
  the existing card accounts, recorded statements compared with Montra's
  total, statement status, utilization, payments, fees and card EMIs that
  become one linked loan.
- **Investments & Net Worth** (000061, 20261119000061, 20261119000076,
  ADR-062): holdings with manual values, exact FD and RD maturity, XIRR,
  allocation, SIP suggestions, renewals and a daily net-worth timeline
  that counts every asset once, including Lend & Borrow and outstanding
  claims as recorded.
- **Reimbursement Claims** (000059, ADR-060): reimbursable marks (by hand,
  in bulk or by a rule), claims with approvals, partial payments and claim
  packs, "owed by employers" in net worth, and spending net of
  reimbursements everywhere through one shared spending expression.
- **Tax Saver Tracker (India)** (000063, ADR-064): deductions per financial
  year against versioned limits tables, amounts pulled from Loans and
  Investments after confirmation, a year lock, proofs, rent receipts with
  a blank PAN line and a proof pack. Both limits tables are pending the
  owner's review, which is required before release.
- **Import from Splitwise** (000062, 20261119000062, ADR-063): a group's CSV
  history rebuilt as group expenses and confirmed settlements whose
  balances equal the file's Total balance row, idempotent, with undo until
  anyone changes a record.
- **Year in Review** (000064, ADR-065): monthly and yearly recaps derived
  from the Analytics functions, with story and summary views, "how we
  counted", empty sections hidden and a share card drawn on the device.
- **Wave 2 gap fixes** (000051–000053, 000056, 20261119000074,
  20261119000075; ADR-056, ADR-057, ADR-066, ADR-067): a closing kitty
  always finishes; no double count when a group-balance move meets an
  account deletion; Gift Register co-editors are invited, gifts are voided
  and season alerts are budget alerts; a forgotten ATM withdrawal is a
  transfer, the transaction form has the envelope picker and unexplained
  cash shows in client analytics and reports; Money Map scans in batches,
  masks pulled text, refuses 9-digit and disguised secrets and counts all
  activity in its 24-hour guard; Think Twice can share the decision and
  stores purchase matches; Things I Own links accessories; Price Book takes
  vehicle fuel as fill-ups only; system descriptions carry a
  `description_code` so they show in Hindi (C-83…C-92).
- **Review fixes:** privacy leaks of a person's own links in Lend & Borrow
  and Gift Register (C-86); claims counted twice outside Analytics (C-99);
  Splitwise refunds blocking imports and a comment racing an undo (C-100);
  automation concurrent undo, the rule-cap race, lock order and a Cash
  Drawer 500 (C-98); editable net-worth snapshot history (C-101); Year in
  Review notices for empty periods (C-102); narrower Money Map definer
  functions (C-90).
- **PDFs** can print Hindi and ₹ in every document through embedded Noto
  fonts shaped with `go-text/typesetting` (ADR-068, C-93); rent receipts
  still say "Rs" until the owner chooses.
- **Accessibility:** the 102 signed-in web paths in the reflow sweep have
  no sideways scroll at 200 % text on desktop, phone and tablet (shared
  button, field, grid, fieldset, badge, header and app-shell fixes; C-94).
- **Security:** Go 1.26.11 and `golang.org/x/net` v0.63.0; govulncheck
  finds no vulnerabilities (C-97).
- **Tests:** the dbtest deadline now starts after the suite lock, stale
  fixtures were updated (C-95), and a Playwright locator that matched the
  new "Credit cards" link was made exact (C-103).

## Wave 2 — Eight new features (2026-11-18)

Specified in `docs/PENDING_FEATURE.md`, described in `docs/FEATURES.md`
§3.33–§3.40 and traced in section 30 of the traceability matrix. Built on
the Go API and worker, web and mobile, with en and hi strings.

- **Cash Drawer** (migration 000042): denomination counts, resolving the
  difference with the tracked balance, unexplained cash as its own
  analytics line, ATM withdrawals as transfers, envelopes and count
  reminders.
- **Lend & Borrow** (000043, ADR-052): money and things lent or borrowed,
  shared with a friend or private, with repayments, simple interest,
  forgiveness, rate-limited reminders and group balances turned into IOUs.
- **Think Twice** (000044): a cooling-off wishlist with the person's own
  wait rules, a decision screen matching Budgets and Calendar, an
  accountability buddy, Kept totals and a "Worth it?" check. Share to
  Montra on Android only.
- **Kitty** (000045, ADR-055): a group pool with a holder who accepts,
  confirmed contributions, expenses paid from the kitty, top-ups, counts,
  handovers and a zero-sum close plan.
- **Shagun & Gift Register** (000046): a private register of families,
  events and gifts, with reciprocity history, rule-based suggestions,
  envelope-counting mode, season budgets and one co-editor.
- **Things I Own** (000047): items with warranty, return window,
  insurance, services, cost of ownership, claim packs, end of life and a
  home inventory.
- **My Price Book** (000048): tracked products, per-unit prices, the
  usual-price hint, shrinkflation flags, personal inflation and fuel
  mileage.
- **Money Map & Trusted Contact** (000049, ADR-054): an encrypted map of
  the person's finances, trusted contacts and release rules, with deny,
  revoke and an access log. Not a will or legal nomination.
- **Cross-feature** (000050): saved searches for every new section, a
  given-away item recorded as a gift, and kitty holder replacement after
  account deletion. There are new dashboard widgets and calendar, search,
  export and deletion wiring.
- **Fixes:** the phone "More" menu now scrolls instead of running off
  screen (C-81). Stale and flaky tests were fixed (C-82).

## P12 — Security, reliability, operations (in progress)

- **RLS:** other people's transactions are visible only in accounts
  explicitly shared with their household (migration 000016). Services
  check the same rule explicitly.
- **Retention:** AI history, raw statement cells and abandoned-upload
  windows are now enforced. Webhook events and integration sync runs are
  cleaned up. The unused soft-deleted-transaction purge setting was
  removed (ADR-021 amendment).
- **Account deletion** asks integration providers to revoke access.
- **Inventory tests:** a job inventory test (every periodic job has a
  handler) and an authorization inventory test (an explicit public
  operation allowlist).
- **Container image** (`backend/Dockerfile`), built by CI and never pushed.
- **Docs added:** DATA_MODEL, RLS_POLICY_MATRIX (generated),
  AUTHORIZATION_MATRIX (generated), BACKGROUND_JOBS (generated),
  THREAT_MODEL, PRIVACY, DEPLOYMENT, RUNBOOKS, INCIDENT_RESPONSE,
  DISASTER_RECOVERY, INTEGRATIONS and the root README.

## P11 — Clients (in progress)

- Web and mobile screens for the personal-finance core are being built
  (round 1).

## P10 — Notifications and integrations

- **Web Push:** RFC 8291/8292, a push-service allowlist, gone-endpoint
  cleanup.
- **Other channels:** FCM HTTP v1; email digests; signed one-click
  unsubscribe; security alerts in the notification center.
- **Integration framework:** consent, single-use OAuth state, encrypted
  tokens, cursor syncs, webhooks with quarantine and a narrow definer
  queue, disconnect with data deletion.

## P9 — AI and insights

- **Claude adapter:** official Go SDK, structured outputs, strict
  read-only tools, refusal fallback.
- **Assistant:** grounded Q&A with verification, consent-gated receipt
  and PDF statement readers.
- **Insights:** deterministic insight rules.

## P8 — Social, groups, communities

- **Social and groups:** friends, groups, shared expenses (five split
  methods), settlements, disputes, linked personal records, recurring
  shared bills.
- **Communities:** communities, moderation and challenges, with guard
  triggers.

## P7 — Analytics and reports

- **FX:** manual and ECB rates.
- **Analytics and reports:** display-currency analytics; reports in
  CSV/XLSX/PDF/JSON with schedules and signed downloads.

## P6 — Receipts, imports, reconciliation

- Statement imports (CSV/XLSX/OFX), receipts pipeline, reconciliation.

## P5 — Budgets and planning

- Budgets, recurring rules and bills, subscriptions with detection,
  goals, planning calendar.

## P4 — Personal finance

- Accounts, payment methods, categories, tags, merchants, transactions,
  transfers, dashboard analytics.

## P3 — Authentication and account lifecycle

- **Sign-in:** registration with verification, sessions with refresh
  rotation, TOTP two-step verification.
- **Account lifecycle:** profile and preferences, consents, export,
  deletion.

## P0–P2 — Foundation

- **Monorepo:** Go API and worker foundation, migrations with RLS on every
  table, web and mobile foundations.
- **Process:** CI, ADRs and the traceability matrix.
