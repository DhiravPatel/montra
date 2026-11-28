# Montra — Feature Coverage

Per-section summary of `docs/REQUIREMENTS_TRACEABILITY.md` after the P13
backend verification pass, the P13 client verification pass, the
round-6 re-check (all 2026-11-12), the round-7 and round-8 re-checks
(2026-11-13), the round-9 re-check (2026-11-14), the round-10
re-check (2026-11-17), the Wave 2 re-check (2026-11-18), which added
section 30 (the eight Wave 2 features in `docs/PENDING_FEATURE.md`), and the
Wave 3 re-check (2026-11-20), which added section 31 (the eight Wave 3
features in `docs/WAVE3_FEATURES.md`) and updated section 30 after the Wave 2
gap fixes and reviews.
Row-level evidence (test names, files, limitations) lives in
the matrix; this page is the roll-up.

**Status: backend and clients verified row by row.** The 67 rows whose
Location includes web, mobile or `all` were re-checked against the web and
mobile code and their test assertions; the last column of the table counts
them per section. No row was upgraded on the strength of an agent report.
The round-6 to round-10 re-checks (below) re-read the code and tests for
the rows that work touched; the Wave 2 re-check read the tests behind
each of the 55 new rows, and the Wave 3 re-check the tests behind each of
the 67 new rows and the 41 changed Wave 2 rows.

## How the backend was verified

| Check | Result |
|---|---|
| `cd backend && go test -count=1 ./...` (2026-11-06, after the last backend change at 16:46 that day) | All packages ok: 28 unit-test packages, `tests/api` + `tests/rls` (139 top-level integration tests) against local PostgreSQL 18.3 `montra_test`, migrations applied from empty |
| `go vet ./...`, `golangci-lint run ./...` (2026-11-12) | Clean, 0 issues |
| `go run ./cmd/openapi -check` (2026-11-12) | Contract up to date (328 paths) |
| `python3 scripts/docs/gen_error_codes.py --check` (2026-11-12) | Up to date |
| Assertion review | Every `tests/api` and `tests/rls` test read for what it actually asserts (not what its comments claim) |

Statuses follow the matrix: `VERIFIED` means the suite passed, the
assertions were read, and they cover every clause of the requirement at
the backend layer. `TESTED` means tests exist and pass, but some clauses
are unasserted; those clauses are named in the row. `IMPLEMENTED` means
code exists with no test evidence.

Test doubles used everywhere: local-disk storage (not Appwrite), the dev
mailbox (not SMTP), a scripted fake AI model and fake receipt extractor
(not Anthropic), `httptest` stand-ins for Appwrite, Web Push, FCM, the
Anthropic API and the ECB feed, and a test-only sandbox bank adapter. No
real provider was contacted.

## How the clients were verified

| Check (2026-11-12, after the last code change) | Result |
|---|---|
| Web `pnpm exec vitest run` | 121 files, 1186 tests passed |
| Web `tsc -p tsconfig.app.json --noEmit`, `eslint`, `prettier --check`, `pnpm check:api`, `pnpm build` | 0 errors, 0 warnings, clean, matches the contract, build OK |
| Web Playwright `E2E_PORT=5199 PW_CHANNEL=chrome pnpm e2e` | 11/11 passed against the live local API (auth, finance, planning, public specs; desktop Chrome only) |
| Mobile `dart format --set-exit-if-changed`, `dart run tool/gen_api.dart --check`, `flutter analyze` | 0 changed, up to date, no issues |
| Mobile `flutter test` | +1938, all passed (widget and unit tests against mocked APIs) |
| Mobile `flutter build apk --debug` | Built. No on-device integration tests; the Android emulator runs were manual and are not counted. iOS unverified (no Xcode) |
| Assertion review | The client tests named in each row were read for what they assert. Bundle check: a manual grep of `web/dist` (no automated scan) |

## Round 6 re-check (2026-11-12)

| Check (main session, after the last code change) | Result |
|---|---|
| Backend `go test ./...`, golangci-lint, `make contract-check`, `make docs-check` | All ok, 0 issues, contract up to date, docs ok. New: `tests/api/round6_test.go` (TestDashboardPlanningCardsAndWidgets, TestProfileAvatarOwnershipAndClear, TestRound6ReadsLinksAndCodes, TestGroupBudgetVisibleToViewerMember, TestCommunityInvitationNoticeAndInviterName), `internal/analytics/widgets_test.go`, `internal/platform/ratelimit/ratelimit_test.go`, config TestDevAuthRateIsDevelopmentOnly. Migration 000028 applied to `montra_dev` |
| Web `vitest run` | 133 files, 1279 tests passed (incl. jest-axe page checks in `src/tests/a11y`) |
| Web tsc (app and node), eslint, prettier, `check:api`, `pnpm build` | 0 errors, 0 warnings, clean, matches, build OK |
| Web Playwright `E2E_PORT=5199 PW_CHANNEL=chrome pnpm e2e` | 111 passed, 0 failed, 21.1 min against the live local API: 11 specs, 37 tests in each of desktop-chromium, phone-chromium (Pixel 7) and tablet-chromium (768×1024); 0 rate-limit responses. Includes `accessibility.spec.ts` (axe WCAG A/AA in light and dark, no horizontal scroll, reduced motion) |
| Mobile `dart format`, `gen_api --check`, `flutter analyze` | 0 changed, up to date, no issues |
| Mobile `flutter test` | +2037, all passed (adds `a11y_guidelines_test.dart` meetsGuideline on 11 screens, `profile_preferences_test.dart`, `app/accessibility_settings_test.dart`, `group_link_test.dart`, planning-card, multi-page receipt and router `next` tests) |
| Mobile `flutter build apk --debug` | Built. iOS still unverified (no Xcode); emulator runs manual only |

## Round 7 re-check (2026-11-13)

| Check (main session, after the last code change) | Result |
|---|---|
| Backend `go test ./...`, golangci-lint, contract and docs checks | Passed, 0 issues, ok (a re-run after a final logging change was in progress; counted as passing on the main session's word). New in `tests/api/round6_test.go`: TestDashboardAlertsRenewalsRecurringAndLayout, TestMultiPageReceiptAndSummaryTimestamp, TestWeekStartBucketsSubscriptionsAndTrialEnd, TestInsightSingleReadOwnAnyStatus, a tightened TestCommunityInvitationNoticeAndInviterName; `internal/platform/httpx/accesslog_test.go` |
| Web `vitest run` | 134 files, 1294 tests passed |
| Web tsc (app and node), eslint, prettier, `check:api`, `pnpm build` | All ok |
| Web Playwright, full run (desktop, phone and tablet Chromium) | 108 passed, 1 failed, 2 skipped. The failure (desktop `auth-journey` "expired access token…") was an e2e harness fault in `web/e2e/support/test.ts` (a route still in flight at test end, C-61) and skipped the 2 serial tests after it. After the fix, `auth-journey` passed 24/24 with `--repeat-each=2` on all three projects; every other spec passed on all three projects in the full run |
| Mobile `dart format`, gen check, `flutter analyze` | 0 changed, ok, clean |
| Mobile `flutter test` | 2098 passed (adds `planning_alerts_renewals_recurring_test.dart`, `income_form_test.dart`, `core/formatting/date_settings_test.dart`, onboarding goals, region and email-summaries tests) |
| Mobile `flutter build apk --debug` | Built |
| Mobile on-device journey `integration_test/app_journeys_test.dart` (Android emulator, live local API) | 7 of 8 runs passed: sign up, sign in, skip setup, account, expense, income, group with a shared expense, sign out. The first run failed once with an unreproduced 422 on POST /transactions; error codes are now in the access log so a recurrence can be diagnosed. Automated, but run locally only. iOS unverified (no Xcode) |
| CI | New `.github/workflows/e2e.yml` (web e2e and mobile emulator jobs), `.github/actions/e2e-backend/action.yml`, `scripts/ci/e2e-stack.sh`. Steps reproduced locally on a throwaway database; configured, not yet run on GitHub |

## Round 8 re-check (2026-11-13)

| Check (main session, after the last code change) | Result |
|---|---|
| Backend `go test ./... -count=1` | Passed. New: `tests/api/round8_test.go` (TestAnalyticsPaymentMethodDistribution, TestOperatorJobsAndProviderCircuitBreaker), `tests/api/coverage_*_test.go` (31 tests in nine files), `tests/seed`, `internal/platform/breaker`, fx and AI breaker tests, `internal/platform/jobs/errors_test.go`, `internal/domain/currency`, `internal/seed`, config TestDatabaseTLSRequiredOutsideDevelopment, TestGoalAchievedByHandStaysAchieved, TestBudgetAlertCursorPagingMatchesUnpagedList. Migrations 000029–000031 (31 in total) |
| golangci-lint, `make contract-check`, `make docs-check` | 0 issues with the new depguard rules; contract up to date; data dictionary and knowledge graph current |
| Backend operations without a test | 0 of 424: every operation in `docs/knowledge-graph/graph.json` has a `covers` edge from a Go test (the 52 that had none now have `coverage_*_test.go` or round-8 tests) |
| Web `vitest run` | 143 files, 1353 tests passed |
| Web tsc (app and node), eslint (with `montra/module-boundaries`), prettier, `check:api`, `check:i18n`, `pnpm build` | All ok; no chunk over 500 kB |
| Web Playwright, full run (desktop, phone and tablet Chromium) | 123 passed, 0 failed, 0 flaky (41 tests per project) against the live local API, including `e2e/round8-client.spec.ts` (saved filters, help guides, photo compression before upload, payment-method analytics) |
| Mobile `dart format`, gen check, `tool/check_imports.dart`, `flutter analyze` | 0 changed, ok, ok, clean |
| Mobile `flutter test` | 2147 passed (adds saved filters, help guides, image preparation and payment-method tests) |
| Mobile `flutter build apk --debug` | Built |
| Mobile on-device journey (Android emulator, live local API) | 3 of 3 runs passed; the journey now also saves, applies and deletes a saved filter and reads a help guide. iOS unverified (no Xcode) |
| Live checks (dev API) | Admin `GET /admin/jobs` listed real jobs with paging; retrying a succeeded job returned 422 `job_not_retryable` with its status; the access log recorded `error_code` and `detail_code` |
| CI | Not yet run on GitHub (ci.yml now also runs the data-dictionary tests and the mobile import check) |

## Round 9 re-check (2026-11-14)

| Check (main session, after the last code change) | Result |
|---|---|
| Backend `go test ./...` | Passed. New: `tests/api/community_media_test.go`, `filescan_test.go`, `insights_round9_test.go`, `product_analytics_test.go`, `tracing_test.go`, `hardening_{finance,budgets,errors,jobs,indexes}_test.go` (203 top-level API tests now); `tests/rls/community_media_test.go` (13 RLS tests); unit tests in `internal/insights` (round9), `platform/tracing`, `platform/filescan`, `productanalytics`, `files` (location), `app` and `platform/httpx` (hardening), `platform/jobs` (backoff), and breaker tests for SMTP, Web Push, FCM, Appwrite and integration adapters. Migrations 000032, 000034 and 000035: 34 applied to `montra_dev` (000001–000035; there is no 000033) |
| golangci-lint, `make contract-check`, `make docs-check` | 0 issues (depguard included), ok, ok |
| Web `vitest run` | 156 files, 1437 tests passed (incl. `scripts/scan-bundle.test.mjs`, virtual-list, community-media and product-analytics tests) |
| Web tsc, eslint, prettier, `check:api`, `check:i18n`, `pnpm build`, `check:bundle` | All ok; the bundle scan read 407 files and found no secrets |
| Web Playwright, full run (desktop, phone and tablet Chromium) | 125 of 126 passed, incl. `e2e/community-media.spec.ts`. The failure: the phone dark-theme signed-in axe test timed out under load (stuck on its loading screen). `accessibility.spec.ts` was then made robust (one step per page, a time budget that scales with the page count, 30 s for a cold route; C-79) and passed 21/21 on all three projects; that test has not yet passed inside a full run |
| Mobile format, gen check, `check_imports`, analyze | Clean |
| Mobile `flutter test` | 2228 passed (adds community images, savings sections and product-analytics tests) |
| Mobile `flutter build apk --debug` | Built |
| Mobile on-device journey (Android emulator, live local API) | 2 of 2 runs passed. iOS unverified (no Xcode) |
| CI | Not yet run on GitHub (ci.yml now also runs `pnpm check:bundle` after the web build) |

## Round 10 re-check (2026-11-17)

| Check (main session, after the last code change) | Result |
|---|---|
| Backend `gofmt`, `go build ./...`, `go vet ./...`, golangci-lint | Clean, ok, ok, 0 issues |
| `make contract-check`, `make docs-check` | ok, ok |
| Backend `go test -p 1 -count=1 -timeout 60m ./tests/... ./internal/...` | Exit 0, 49 packages ok incl. `tests/api`, `tests/rls`, `tests/seed`. New: `tests/api/passkeys_test.go`, `google_test.go`, `imports_pdf_test.go`, `imports_xlsx_test.go`, `contact_discovery_test.go`, `jobs_round10_test.go`, `reconcile_jobs_test.go`, `push_fcm_test.go`, `bill_document_test.go`, `transfer_conversion_test.go` (231 top-level API tests); `tests/rls/transfer_conversion_test.go` (14 RLS tests); unit tests in `domain/forecast`, `domain/transfer`, `domain/contact`, `reconciliation` |
| Migrations | 000036, 000038, 000039, 000040, 000041: 39 applied to `montra_dev` (000001–000041; there is no 000033 or 000037), counted in `montra.schema_migrations` |
| Web tsc, eslint, prettier, `check:api`, `check:i18n` | All ok (59 namespaces, 109 routes) |
| Web `vitest run` | 165 files, 1,500 tests. Two tests failed only under load (FriendsPage.find rate limit, TransactionsPage bulk actions: the visible message and the polite live-region announcer briefly both matched); they now read the visible element and both files pass (21 tests) |
| Web `pnpm build`, `check:bundle` | ok; 420 files scanned, no secrets |
| Web Playwright, full run | The first full run found e2e-only problems, all fixed: sign-in button lookups now use exact names (the new "Sign in with a passkey" button matched), the imports journey refuses a `.docx` (PDFs are accepted now), the passkey spec sets the virtual authenticator's backup flags and turns autofill off, and the local `AUTH_PASSKEY_ORIGINS` lacked the e2e origin 5199 (local only; CI sets it). Playwright full run after the fixes: 145 passed, 0 failed, 2 skipped (`passkeys.spec.ts` on phone and tablet, by design), 16.9 min. `passkeys.spec.ts` runs on the desktop project only |
| Mobile `dart format`, gen check, `check_imports`, `flutter analyze` | ok, ok, ok, no issues |
| Mobile `flutter test` | 2,343 passed (three stale tests that assumed PDF statements are refused were updated) |
| Mobile on-device journey (Android emulator `emulator-5554`, live local API) | Passed; it now also checks the "Phone notifications are not set up" state of a build without `PUSH_ENABLED` |
| No-paywall grep (run locally for this re-check) | 5 matches, all landing-page copy saying there is no paywall (`landing/Free.tsx`, `locales/{en,hi}/landing.ts`); not paid features, but the `ci.yml` job would fail as written (GEN-001) |
| Not verified | iOS (no Xcode), push to a real phone, the contacts permission on a real device and the browser Contact Picker, ZAP and both CI workflows on GitHub, live Google, FCM/APNs, SMTP, VAPID and Appwrite |

## Wave 2 re-check (2026-11-18)

| Check (main session, after the last code change) | Result |
|---|---|
| Backend `gofmt`, `go build ./...`, `go vet ./...`, golangci-lint | Clean, ok, ok, 0 issues |
| `make contract-check`, `make docs-check` | ok, ok (before this documentation pass; see the Pending list for the knowledge-graph mapping the new rows need) |
| Backend `go test -p 1 -count=1 ./tests/... ./internal/...` | Exit 0. New: `tests/api/{cash_drawer,lend_borrow,think_twice,kitty,gift_register,things_i_own,price_book,money_map,wave2_fixes}_test.go` (284 top-level API tests); one `tests/rls` file per feature (22 RLS tests); unit tests in `domain/{cashcount,iou,wishlist,kitty,giftcalc,owned,pricecalc,moneymap}`. Fixed first (C-82): the `/legal` consent count 9 → 10 (`money_map_release`), the Think Twice no-transactions check scoped by user id instead of display name, and TestAICategorizeReceiptsPDFAndInsights, which matched "4111" inside random UUIDs and now uses a card-number regex |
| Migrations | 000042–000049 (one per feature) and 000050 (cross-feature fixes): 48 applied to `montra_dev` (000001–000050; there is no 000033 or 000037), counted in `montra.schema_migrations` |
| Web tsc, eslint, prettier, `check:api`, `check:i18n` | All ok (68 namespaces, 161 routes) |
| Web `vitest run` | 225 files, 1,728 tests passed; after the menu fix (C-81) the shared-components and app tests pass (33 tests) |
| Web `pnpm build`, `check:bundle` | ok; 570 files scanned, no secrets |
| Web Playwright, full run | 162 passed, 10 failed, 2 skipped in 1.8 h, with the APK build and the emulator running at the same time. One real bug (C-81): on phone the shared dropdown menu had no maximum height, so the "More" menu ran off screen and Imports, Receipts and Things I own could not be reached; after the fix the affected phone tests (imports-receipts journey ×3, things-i-own, think-twice) pass. The other failures were time limits under load: on a quiet machine the tablet public-pages test passed 2/2 and the phone and tablet signed-in and dialog accessibility tests 6/6. Playwright full run after the fix: 171 passed, 1 failed, 2 skipped (`passkeys.spec.ts` on phone and tablet, by design), 17.7 min; the eight new specs passed on desktop, phone and tablet. The one failure was `planning-journey.spec.ts` on phone, which waited for the transient "Alert dismissed" toast and missed it (desktop and tablet passed in the same run); run alone with `--repeat-each=3` it passed 3/3. It is a flaky toast assertion, not a product bug (test gap: assert something durable instead of a toast that disappears). The eight new specs run on all three projects; none skips one |
| Mobile `dart format`, gen check, `check_imports`, `flutter analyze` | ok, ok, ok, no issues |
| Mobile `flutter test` | 3,201 passed, after four stale tests were fixed (C-82): the `AccountsReport` fixture gained `recorded`, `recorded_label` and `recorded_label_code`; the Together hub test scrolls to "Join a group with a link"; the activity-sentence test exempts `kitty_closed`, a system summary that names the kitty, not a person (web words it the same way) |
| Mobile `flutter build apk --debug` | Built, so the Android share-target Kotlin compiles (no Kotlin test exists) |
| Mobile on-device journey (Android emulator, live local API) | Passed on a rerun; the first attempt failed to install right after the emulator booted, and a manual install succeeded |
| No-paywall grep (`ci.yml` command, run locally for this re-check) | Passes; its 5 raw matches are the exempt landing copy. Contract (683 operations): 0 `premium`, `subscription_tier`; `tier` = Think Twice wait tiers, `entitlement` = a kitty close-plan line field; not paid features |
| Not verified | iOS (no Xcode; there is no iOS share extension), real-device push, the contacts permission, camera and share sheet, a native-speaker review of the Hindi strings, Money Map automatic release, revoke after release and deny in a browser (API tests only), the Price Book receipt flow in a browser |

### Wave 2 coverage by feature

| Feature (W2 §, FEATURES.md) | Rows | Verified | Tested | Main gaps |
|---|---|---|---|---|
| Cash Drawer (§7, §3.35) | 6 (CASH-001…006) | 4 | 2 | Unexplained cash is its own line at the API only (no client analytics screen shows it, CASH-003); the deposit flow has no client test (CASH-004); the reminder job runs weekly only (fortnightly and monthly are unit-tested) |
| Lend & Borrow (§2, §3.33) | 8 (LEND-001…008) | 2 | 6 | Exact per-step remaining only in the domain test (LEND-002); net worth with recorded and multi-currency totals not asserted at the API (LEND-003); proposing or rejecting a change from a client (LEND-004); the 7-day boundary and the mute toggle in the clients (LEND-005); photos and the mobile item screens (LEND-007); calendar rendering (LEND-008) |
| Think Twice (§4, §3.34) | 7 (WISH-001…007) | 1 | 6 | The item photo is untested everywhere (WISH-001); Wait longer on both clients (WISH-002); a skip without a goal is not checked to create nothing (WISH-005); asking a buddy on mobile (WISH-006); the native Android share target and a real share sheet; no iOS share extension (WISH-007) |
| Kitty (§1, §3.36) | 7 (KITTY-001…007) | 4 | 3 | A non-group currency and an ordinary handover from a client (KITTY-001); the top-up request on both clients (KITTY-005); `kitty` in the widget list at the API, monthly repeat on the clients (KITTY-007); remainders are asserted in the domain tests only |
| Gift Register (§3, §3.37) | 7 (GIFT-001…007) | 0 | 7 | "Never matched, nobody notified" is structural only (GIFT-001); gift photos and adding a gift from a client (GIFT-002); the Hindi strings are not checked for "owe", "due", "debt" (GIFT-003); choosing the suggestion rule on a client (GIFT-004); the 100-envelope timing is a machine-speed proxy (GIFT-005); calendar and search rendering (GIFT-007) |
| Things I Own (§5, §3.38) | 7 (OWN-001…007) | 2 | 5 | Document and photo uploads on the clients (OWN-001); the extended-warranty reminder (OWN-002); service schedules on both clients (OWN-003); stolen and lost (OWN-006); `ownership` in the widget list and warranty or service dates at the API (OWN-007) |
| Price Book (§6, §3.39) | 6 (PRICE-001…006) | 1 | 5 | The receipt flow in a browser (PRICE-001); the 90-day cutoff of the cheapest store, at any layer (PRICE-002); shrinkflation points through the API (PRICE-003); the mobile fill-up form (PRICE-005); the snapshot export section (PRICE-006) |
| Money Map (§8, §3.40) | 7 (MAP-001…007) | 0 | 7 | Live pulls other than accounts and the Continue / Cancel / Decide later field (MAP-001); secrets in the request note and on PATCH (MAP-002); the limit of three contacts (MAP-003); automatic release, revoke after release and deny in a browser (MAP-004, MAP-006); the access log on mobile (MAP-005); the Money Map export section is untested (MAP-007) |
| **Total** | **55** | **14** | **41** | |

Statuses for client rows: `VERIFIED` means the backend evidence covers the
server side and passing client tests cover every client clause on each
client the row names. `TESTED` rows name the clauses no client test
asserts; `IMPLEMENTED` means built with no client test; `IN_PROGRESS`
names what is missing; `BLOCKED` is used only for owner-only items.

## Wave 3 re-check (2026-11-20)

Section 31 adds the eight features in `docs/WAVE3_FEATURES.md` (built as
`docs/FEATURES.md` §3.41–§3.48). Section 30 was re-read after the Wave 2
gap audit, fixes and independent reviews of 2026-11-19 (C-83…C-96). The
test assertions behind each new or changed row were read (split across
read-only review agents, with the status-deciding claims re-checked by
hand); no row was upgraded on the strength of an agent's summary alone.

| Check (main session, after the last code change, 2026-11-19/20) | Result |
|---|---|
| Backend `gofmt`, golangci-lint | Clean, 0 issues |
| `make contract-check`, `make docs-check` | Up to date, ok (after the last regeneration; the knowledge-graph generator now maps AUTO, LOAN, CARD, INV, CLAIM, TAX, SPLIT and YIR) |
| Backend `go test -p 1 -count=1 ./tests/... ./internal/...` | Exit 0, 72 packages ok, including `tests/api`, `tests/rls` and `tests/seed`. 421 top-level API tests (284 at Wave 2) and 35 RLS tests (22). New: the sixteen Wave 3 API files (`automation`, `automation_review`, `loans`, `loans_money_map`, `credit_cards`, `cards_loans_integration`, `investments`, `investments_review`, `investments_claims`, `reimbursement_claims`, `reimbursement_claims_review`, `tax_saver`, `splitwise_import`, `splitwise_import_review`, `year_in_review`, `year_in_review_review`), the Wave 2 fix files (`cash_drawer_fixes`, `kitty_fixes`, `lend_borrow_fixes`, `gift_register_fixes`, `money_map_fixes`, `money_map_review`, `pdf_unicode`), one RLS file per Wave 3 feature and domain tests in `automation`, `loancalc`, `cardcycle`, `invcalc`, `claimcalc`, `taxcalc`, `splitwise` and `recap` |
| Migrations | 65 files, 65 applied to `montra_dev`, 0 pending, latest `20261119000076` (counted in `montra.schema_migrations`). Wave 2 gap fixes 000051–000053, 000056, 20261119000074, 20261119000075; Wave 3 000057–000064 with 20261119000061, 20261119000062 and 20261119000076; there is no 000033, 000037, 000054, 000055 or 20261119000070–000073 |
| govulncheck | "No vulnerabilities found" (Go 1.26.11, `golang.org/x/net` v0.63.0; C-97) |
| Web tsc, eslint, prettier, `check:api`, `check:i18n` | All ok (76 namespaces, 193 routes) |
| Web `vitest run` | 292 files, 2,171 tests passed |
| Web `pnpm build`, `check:bundle` | ok; 663 files scanned, no secrets |
| Web Playwright, full run (desktop, phone, tablet) | 272 passed, 2 failed, 2 skipped (`passkeys.spec.ts` on phone and tablet, by design), 26.1 min; every Wave 2 and Wave 3 spec passed on all three projects. Both failures were `money-journeys.spec.ts:56` on desktop and tablet: `getByRole('link', { name: 'Edit' })` also matched the new "Credit cards" nav link; with `exact: true` the spec passed 18/18 on the three projects (C-103, test-only) |
| Web 200 % text reflow | `accessibility.spec.ts` visits 102 signed-in paths on each project (82 listed, 13 seeded feature details, 7 social and file pages; 5 of the listed paths are staff pages, which a non-staff user sees as an access notice) and fails on any sideways page scroll; the app-shell test covers 4 pages (C-94) |
| Mobile `dart format`, gen check, `check_imports`, `flutter analyze` | Clean (665 files checked for imports) |
| Mobile `flutter test` | 4,084 passed, 0 failed |
| Mobile `flutter build apk --debug`, on-device journey | Built; the integration journey on the Android emulator passed |
| No-paywall grep (`ci.yml` command, run locally) | Passes; its 5 raw matches are the exempt landing copy. Contract (828 operations): no `subscription_tier`, `paid_tier`, `paywall`, `pricing` or `upgrade`; one `premium` (a Tax Saver example, "LIC premium"); `entitlement` = the kitty close-plan field; `tier` = Think Twice wait tiers. Not paid features |
| Not verified | iOS (no Xcode; no iOS share extension); real-device push, contacts, camera and share sheet; a native-speaker review of the Hindi strings; staff-only pages at 200 % (only the access notice is swept); pages outside the sweep (bill, recurring-rule and expense details; onboarding and auth at 200 %); live provider credentials; the Tax Saver limits tables (pending the owner's review, a release blocker) |

### Wave 3 coverage by feature

| Feature (W3 §, FEATURES.md) | Rows | Verified | Tested | Not started | Main gaps |
|---|---|---|---|---|---|
| Automation Rules (§5, §3.41) | 7 (AUTO-001…007) | 0 | 7 | 0 | The 10-action cap, the 100-rule cap under concurrent creates and the lock order have no test (AUTO-001, AUTO-007); the receipt, integration and feature sources (AUTO-002); starting a run on mobile and two run starts racing (AUTO-003); the rule version on history and the concurrent-undo 409's code (AUTO-004); proposals from apply-to-past runs and the inbox in a browser (AUTO-005); `action_unavailable` only in the DM (AUTO-006); notification texts other than "flagged" and two export sections (AUTO-007) |
| Loans & EMI Planner (§1, §3.42) | 9 (LOAN-001…009) | 1 | 8 | 0 | Gold and loan-against-property never created, tenure from EMI DM-only (LOAN-001); `partially_paid`, `skipped`, `paused`, repaid and mobile EMI linking (LOAN-003); a recorded moratorium, change-EMI figures and a reduce-EMI prepayment at the API (LOAN-004); the no-cost card on both clients (LOAN-005); the debt-free date at the API and on web (LOAN-006); most figure explanations presence-only (LOAN-007); FY figures on web and the mobile financial-years screen (LOAN-008); a closed loan leaving Money Map, reminder amounts, calendar and search on web (LOAN-009) |
| Credit Card Manager (§2, §3.44) | 8 (CARD-001…008) | 1 | 7 | 0 | The error codes for a 16-digit last4 and a card number in a fee (`""` passed); mobile card management (CARD-001); the mobile cycle screen (CARD-002, CARD-005); statement edit and void on mobile, Overdue and Partially paid on web (CARD-003); fees per cycle on the clients and the mobile payment screen (CARD-006); the 120-month EMI cap (CARD-007); `cards` in `/dashboard/widgets` and calendar and search on web (CARD-008) |
| Investments & Net Worth (§3, §3.45) | 9 (INV-001…009) | 1 | 8 | 0 | No EPF holding (INV-001); RD maturity and "as per bank" on mobile (INV-002); a flow after the value date never excluded, XIRR on mobile (INV-003); allocation by currency (INV-004); a non-zero "I owe", part values on the clients (INV-005); SIP suggestions on the clients (INV-007); the 30-day maturity text, holdings in calendar and search on the clients (INV-008); holdings in Money Map: a renewed or matured holding dropping out and a worker release snapshot untested, no e2e (INV-009, TESTED) |
| Reimbursement Claims (§4, §3.43) | 8 (CLAIM-001…008) | 0 | 8 | 0 | Marking from a detail screen, any marking on mobile (CLAIM-001); the mobile builder screen (CLAIM-002); the mobile claim actions (CLAIM-003); totals and payments on mobile (CLAIM-004); merchant, date and tag edits on a claimed expense (CLAIM-005); insights, Price Book inflation, cash leak, labels and assist not called with a claim present, the web toggle untested (CLAIM-006); pack contents in the e2e, mobile pack export (CLAIM-007); per-payer split at the API, the reminder text by prefix only, deletion counts 5 of 9 tables (CLAIM-008) |
| Tax Saver Tracker (§6, §3.47) | 8 (TAX-001…008) | 2 | 6 | 0 | **Both limits tables `pending_review`; the owner's review is a release blocker (TAX-002, B-12)**; the senior-citizen choice on the clients (TAX-001); a transaction entry on mobile (TAX-003); loan pulls compared only with `FinancialYearInTx` at run time and never with exact figures or over HTTP (TAX-004); "Rs" on rent receipts (TAX-006, B-14); storage allowance and caps (TAX-007); the web opt-out and pin (TAX-008) |
| Import from Splitwise (§7, §3.46) | 9 (SPLIT-001…009) | 3 | 6 | 0 | No API test sends an infected, non-CSV or oversize file (SPLIT-001); the date range and currencies on the client previews (SPLIT-003); the rate on an imported record (SPLIT-005); a re-uploaded draft on the clients (SPLIT-006); attachments blocking undo, the undo activity entry (SPLIT-007); the notification deep link at the API (SPLIT-008) |
| Year in Review (§8, §3.48) | 9 (YIR-001…009) | 5 | 4 | 0 | No-spend days compared with the test's own recomputation, group-share and adjustment days untested (YIR-002); goals and group counts compared with fixed numbers, the feature sections never rendered with data on web (YIR-003); mobile reduced motion only from the device setting (YIR-005); lending-only, kitty-only and income-only periods for notifications (YIR-008) |
| **Total** | **67** | **13** | **54** | **0** | |

Cross-feature wiring (W3 §9), as tested: a card EMI creates exactly one
linked loan and changes no balance, and the debt-free planner lists a card
once, less what its EMI loans already hold (cards_loans_integration_test.go);
card interest (finance charges only, not late fees or GST), loan interest,
net-worth change and reimbursements recovered equal their features in Year
in Review (year_in_review_review_test.go, year_in_review_test.go); claims
receivable is in net worth per currency and equals `/claims/summary`
(investments_claims_test.go); automation `mark_reimbursable` goes through
Claims and never removes a mark a claim holds (automation_review_test.go);
loans are pulled into Money Map's Loans and liabilities, masked
(loans_money_map_test.go); loan interest and principal and PPF, ELSS and
NPS contributions feed Tax Saver (tax_saver_test.go); active holdings are
included in Money Map's Investments section as labels with the value and
date or "at cost" and a deposit's maturity, never `ref_last4`, masked in
every copy, archived and closed ones dropping out
(investments_money_map_test.go, INV-009, built 2026-11-20).

### Wave 2 rows after the gap fixes and reviews (2026-11-19)

| Feature | Rows | Verified | Tested | Closed since 2026-11-18 | Still open |
|---|---|---|---|---|---|
| Cash Drawer | 6 | 4 | 2 | Unexplained cash on both clients' analytics and in reports; a forgotten ATM withdrawal as a transfer; the envelope picker on the transaction form; the web deposit flow; Hindi system descriptions (`description_code`) | The per-month leak trend on the clients (CASH-003); mobile deposit at the API-client level only (CASH-004) |
| Lend & Borrow | 8 | 2 | 6 | Exact per-step remaining and the 7-day boundary at the API; the group-move double count on deletion; the other person's own links kept private | Proposals and the mute toggle on the clients; photos and the mobile item screens; calendar rendering |
| Think Twice | 7 | 2 | 5 | Share decision (WISH-006 → VERIFIED); stored purchase matches; `party_kind`; the photo; Wait longer on web | The native Android share target has no test; no iOS share extension |
| Kitty | 7 | 4 | 3 | A closing kitty always finishes (close rounds, a deleted payee resolved); holder replacement while closing; foreign-currency moves | `kitty` in `/dashboard/widgets` at the API; the top-up request on the clients; `_ = r` weak checks |
| Gift Register | 7 | 0 | 7 | Co-editor invitations; voided gifts; season alerts as budget alerts; a Hindi word check; own links private | Gift photos and adding a gift on the clients; the 100-envelope timing is a machine-speed proxy; calendar and search rendering |
| Things I Own | 7 | 2 | 5 | Accessories under an advisory lock; job cards; RLS for the four missing tables; the t.Logf check | `ownership` in `/dashboard/widgets` at the API; stolen and lost; the extended-warranty reminder |
| Price Book | 6 | 1 | 5 | Fuel products take fill-ups only; corrected mileage; the 90-day cutoff and shrinkflation at the API; the receipt flow in a browser | The 90-day cutoff has no domain or client test; the mobile fill-up form |
| Money Map | 7 | 1 | 6 | Secrets on PATCH, in the request note and disguised (MAP-002 → VERIFIED); masked pulls; batched scans; the two-contact fallback; narrow definer functions; key rotation; the export section; live pulls and the decision field; a fourth contact | Automatic release, revoke after release and deny in a browser against a mocked API only; the access log on mobile |
| **Total** | **55** | **16** | **39** | | |

## Wave 4 re-check: Cash-flow Forecast (2026-11-28)

| Feature (W4 §, FEATURES.md) | Rows | Verified | Tested | Not started | Main gaps |
|---|---|---|---|---|---|
| Cash-flow Forecast & Safe to Spend (§1, §3.49) | 20 (FCST-001…020) | 0 | 19 | 0 | Insurance premiums not counted yet: the `ExtraSources` hook exists but the Insurance wiring step is pending (FCST-016, IMPLEMENTED); the clients' rendering of the calendar's `low_balance` row has no test of its own (FCST-018); a future account archive or loan closure cannot be modelled (none is recorded, FCST-010); no screen-reader review by a person (FCST-020) |

Runs on 2026-11-28: `go test -p 1 -count=1 ./tests/api/ -run TestForecast`
6/6, `./tests/rls/ -run TestForecast` 1/1, `go test ./internal/domain/cashflow/`
(12 unit tests incl. 500 random forecasts; `FuzzProject` run for 8 s, about
1 million executions) and `./internal/app/` ok, golangci-lint 0 issues on
the forecast, cashflow, app, recurring, subscriptions and investments
packages; web `vitest run src/features/forecast
src/features/dashboard/widgets/SafeToSpendWidget.test.tsx` 31/31, `tsc -b`
clean, eslint 0 problems, prettier clean, `check:i18n` up to date,
`e2e/forecast.spec.ts` 3/3 (desktop, phone and tablet, port 5201); mobile
`flutter analyze lib/features/forecast test/features/forecast` 0 issues,
`check_imports` ok, `flutter test test/features/forecast` 27/27 (200 % text
in en and hi). `make contract-check` and `make docs-check` pass.

Shared checks that fail for reasons outside the forecast (left for their
owners): `mobile/test/features/think_twice/think_twice_surfaces_test.dart`
"limits list the open Think Twice items cap" fails because its `/limits`
fixture lacks Shopping's required `max_open_shopping_lists` and
`max_shopping_list_items` (the forecast's `max_open_planned_items` was
added to it and to `mobile/test/helpers/support_fakes.dart`).

## Wave 4 re-check: Quick Add (2026-11-28)

| Feature (W4 §, FEATURES.md) | Rows | Verified | Tested | Not started | Main gaps |
|---|---|---|---|---|---|
| Quick Add (§3, §3.51) | 13 (QADD-001…013) | 0 | 13 | 0 | `currency_changed` and `category_mismatch` problems never produced in a test (QADD-008); the Undo notice's 8-second expiry and pause (QADD-006); the create and edit forms submitting on both clients (QADD-001); the new `/limits` rows on both clients (QADD-011); web at 200 % text and a native Hindi review (QADD-013) |

Runs on 2026-11-28, on a heavily loaded machine (load average 80–165):
`go test -p 1 -count=1 ./tests/api/ -run TestQuickAdd` 6/6 and
`./tests/rls/ -run TestQuickAdd` 1/1; `go test ./internal/app/` ok;
web `vitest run src/features/quick-add` 12/12 and the touched shared page
tests 96/98 serially: the two dashboard misses are timeouts (a lazy page not
rendered in 3 s, and a 20 s test that passes with
`--testTimeout=90000`); `tsc -b` clean in every Quick Add file and touched
page, eslint 0 errors; `e2e/quick-add.spec.ts` 6/6 (two journeys on
desktop, phone and tablet, port 5203; UI waits 30 s because the shared API
answered in 2–7 s); mobile `flutter analyze` 0 issues, `check_imports` ok,
`flutter test test/features/quick_add` 25/25 (200 % text in en and hi).

Shared checks that fail for reasons outside Quick Add (left for their
owners): the `/limits` fixtures in `web/src/tests/privacyFixtures.ts`,
`reportsFixtures.ts`, `mobile/test/helpers/support_fakes.dart` and
`think_twice_surfaces_test.dart` lack the new required
`max_open_planned_items`, `max_open_shopping_lists`,
`max_shopping_list_items` and `max_policies` (2 type errors on web; the
mobile limits tests and a Think Twice search test fail to parse);
`make docs` stops on `currency_locked` used as 422 (accounts, groups) and
409 (shopping); the knowledge graph has no domain for `forecast`,
`domain/cashflow` and `shopping`.

## Status by section

Counts are rows in the matrix (537 in total: 415, plus 55 Wave 2 rows, plus
67 Wave 3 rows).

| Matrix section (spec §) | Rows | Not started | In progress | Implemented | Tested | Verified | Blocked | Client rows checked |
|---|---|---|---|---|---|---|---|---|
| 0. Product-wide rules (§0, §17) | 10 | 0 | 0 | 0 | 6 | 4 | 0 | 6 |
| 1. Architecture, repo, environment (§1) | 19 | 0 | 0 | 9 | 6 | 4 | 0 | 1 |
| 2. Roles, authorization, privacy (§3) | 14 | 0 | 0 | 0 | 7 | 7 | 0 | 1 |
| 3. Authentication & lifecycle (§4.1, §20B.2) | 19 | 0 | 0 | 0 | 14 | 5 | 0 | 5 |
| 4. Dashboard (§4.2, §20B.3) | 11 | 0 | 0 | 0 | 7 | 4 | 0 | 5 |
| 5. Accounts & payment methods (§4.3, §20B.4) | 16 | 0 | 0 | 0 | 11 | 5 | 0 | 1 |
| 6. Transactions (§4.4, §20B.5, §18) | 24 | 0 | 0 | 0 | 10 | 14 | 0 | 1 |
| 7. Categories, tags, merchants (§4.5, §20B.6) | 10 | 0 | 0 | 0 | 7 | 3 | 0 | 0 |
| 8. Budgets (§4.6, §20B.7) | 11 | 0 | 0 | 0 | 7 | 4 | 0 | 1 |
| 9. Recurring & bills (§4.7, §20B.8) | 11 | 0 | 0 | 0 | 5 | 6 | 0 | 1 |
| 10. Subscriptions (§4.8, §20B.9) | 8 | 0 | 0 | 0 | 1 | 6 | 1 | 2 |
| 11. Receipts & storage (§4.9, §10, §20B.10) | 16 | 0 | 0 | 1 | 11 | 4 | 0 | 1 |
| 12. Imports & reconciliation (§4.10, §20B.11) | 12 | 0 | 0 | 0 | 8 | 4 | 0 | 1 |
| 13. Analytics, reports, exports (§4.11, §20B.12) | 17 | 0 | 0 | 0 | 13 | 4 | 0 | 1 |
| 14. AI (§4.12, §20B.13) | 17 | 0 | 3 | 1 | 9 | 4 | 0 | 1 |
| 15. Anomalies & savings (§4.13, §20B.14) | 6 | 0 | 0 | 0 | 4 | 2 | 0 | 0 |
| 16. Goals (§4.14, §20B.15) | 8 | 0 | 0 | 0 | 2 | 6 | 0 | 0 |
| 17. Social, groups, splits, trips, households (§4.15, §20B.16) | 27 | 0 | 0 | 1 | 15 | 11 | 0 | 1 |
| 18. Communities, challenges, moderation (§4.16, §20B.17) | 12 | 0 | 0 | 0 | 7 | 4 | 1 | 1 |
| 19. Notifications (§4.17, §20B.18) | 8 | 0 | 0 | 0 | 6 | 2 | 0 | 1 |
| 20. Integrations (§4.18, §20B.19) | 11 | 0 | 0 | 0 | 7 | 3 | 1 | 3 |
| 21. Multi-currency (§4.19, §20B.20) | 7 | 0 | 0 | 0 | 3 | 4 | 0 | 0 |
| 22. Search, settings, help (§4.20, §4.21, §20B.21) | 6 | 0 | 1 | 1 | 4 | 0 | 0 | 2 |
| 23. Data model (§5) | 4 | 0 | 0 | 1 | 3 | 0 | 0 | 0 |
| 24. API (§6) | 11 | 0 | 0 | 0 | 7 | 4 | 0 | 0 |
| 25. Clients (§7, §20B.23) | 23 | 0 | 0 | 1 | 16 | 6 | 0 | 22 |
| 26. Backend, database, jobs (§8, §9, §11, §20B.22) | 24 | 0 | 0 | 3 | 15 | 6 | 0 | 1 |
| 27. Security, privacy, operations (§12, §13) | 23 | 0 | 2 | 6 | 10 | 3 | 2 | 4 |
| 28. Testing, deployment, a11y, l10n (§14–§16) | 18 | 0 | 0 | 10 | 6 | 2 | 0 | 4 |
| 29. Critical workflows, docs, decisions (§18, §22, §23) | 12 | 0 | 1 | 2 | 6 | 3 | 0 | 0 |
| 30. Wave 2 features (W2 §1–§8) | 55 | 0 | 0 | 0 | 39 | 16 | 0 | 55 |
| 31. Wave 3 features (W3 §1–§8) | 67 | 0 | 0 | 0 | 54 | 13 | 0 | 58 |
| **Total** | **537** | **0** | **7** | **36** | **326** | **163** | **5** | **180** |

Status histogram for the whole matrix:

| Status | After the backend pass | After the client pass | After round 6 | After round 7 | After round 8 | After round 9 | After round 10 | After Wave 2 | After Wave 3 | After INV-009 |
|---|---|---|---|---|---|---|---|---|---|---|
| NOT_STARTED | 42 | 2 (AUTH-014 optional OAuth/passkeys; PA-001 no analytics pipeline) | 2 | 2 | 2 | 1 (AUTH-014) | 0 | 0 | 1 (INV-009, holdings → Money Map) | 0 (INV-009 built and TESTED) |
| IN_PROGRESS | 52 | 40 | 36 | 33 | 16 | 12 | 7 | 7 | 7 | 7 |
| IMPLEMENTED | 50 | 51 | 50 | 49 | 47 | 35 | 36 | 36 | 36 | 36 |
| TESTED | 184 | 217 | 221 | 222 | 228 | 228 | 233 | 274 (adds 41 Wave 2 rows) | 325 (adds 53 Wave 3 rows; WISH-006 and MAP-002 move to VERIFIED) | 326 (adds INV-009) |
| VERIFIED | 83 | 99 | 100 | 103 | 116 | 133 | 134 | 148 (adds 14 Wave 2 rows) | 163 (adds 13 Wave 3 rows and 2 Wave 2 rows) | 163 |
| BLOCKED | 4 | 6 (adds MOB-005 push, PRIV-005 legal texts) | 6 | 6 | 6 | 6 | 5 (MOB-005 now TESTED; live delivery still owner-blocked) | 5 | 5 | 5 |
| Total | 415 | 415 | 415 | 415 | 415 | 415 | 415 | 470 | 537 | 537 |

Client rows changed in this pass (old → new): 15 to VERIFIED (GEN-001,
GEN-004, GEN-005, DASH-008, BILL-003, SUB-004, SUB-007, IMP-002, ANL-008,
SOC-001, INT-001, WEB-002, WEB-003, WEB-008, WEB-013), 36 to TESTED, 3 to
IMPLEMENTED (AUTHZ-011, WEB-001, WEB-011), 2 to BLOCKED (MOB-005,
PRIV-005), DASH-002, SET-001, WEB-014 and TEST-003 from NOT_STARTED to
IN_PROGRESS. AUTH-011, DASH-001, RCPT-001, AI-001, HELP-001 and OPS-002
stay IN_PROGRESS and PA-001 stays NOT_STARTED, now with the missing
pieces named.

Rows changed in the round-6 re-check (old → new): SET-001, WEB-014,
RCPT-001 and TEST-003 IN_PROGRESS → TESTED; WEB-011 IMPLEMENTED →
VERIFIED. Re-checked with narrower notes but the same status: DASH-001 and
DASH-002 (IN_PROGRESS: web alerts card; recurring and renewal-calendar
widgets), AUTH-011 (IN_PROGRESS, onboarding unchanged), DASH-004
(IMPLEMENTED: only GET is called by a backend test), DASH-005, DASH-011,
AUTH-010, TXN-006, MOB-001, MOB-004, WEB-010, A11Y-001 (TESTED) and
BUD-008 (VERIFIED, new evidence). ARCH-015, WEB-009 and AUTHZ-011 are
unchanged: the bundle check is still a manual grep.

Rows changed in the round-7 re-check (old → new): DASH-001 IN_PROGRESS →
VERIFIED (alerts card on both clients; alerts, renewals and recurring
asserted at the API); DASH-002 IN_PROGRESS → TESTED (renewals and recurring
widgets on both clients; the renewals widget is a 30-day list, not a
calendar grid; AI summary deferred by owner decision); DASH-004
IMPLEMENTED → VERIFIED (PATCH hide, reorder, reset and per-user
persistence asserted); AUTH-011 IN_PROGRESS → TESTED (goals step on both
clients; mobile week/month start and email summaries); TXN-006 TESTED →
VERIFIED (mobile income form tests). Re-checked with new evidence but the
same status: DASH-005 and DASH-009 (TESTED: planning-card freshness and
month start still unasserted), SET-001 (TESTED: saving date format and
week/month start from the mobile Preferences screen), RCPT-001 (TESTED:
camera capture), TEST-003 (TESTED: CI configured, not yet run on GitHub;
one mobile on-device journey), AUTH-001, AUTH-003 and AUTH-006 (TESTED:
the emulator journey covers mobile sign-up and sign-out happy paths only),
MOB-001, A11Y-001, BE-004, ANL-001, ANL-003 (TESTED), BUD-007
(IMPLEMENTED: snooze and quiet hours still untested at the API), OPS-004
(IN_PROGRESS: tracing), ARCH-005 and DEP-007 (IMPLEMENTED: CI not yet run),
GEN-004, BILL-003, SUB-004 and WEB-011 (VERIFIED, new evidence).

Rows changed in the round-8 re-check (old → new), 30 in all:

- **To VERIFIED (13).**
  - From IN_PROGRESS: ARCH-010 (demo seed, deterministic and idempotent,
    development/test only), STOR-006 (group file links re-checked against
    current membership), JOB-007 (admin job list, detail and audited
    idempotent retry).
  - From IMPLEMENTED: TXN-007 (duplicate), ACCT-007 (account transactions
    and balance history), AUTH-018 (deactivate and reactivate), NOTIF-004
    (read, unread, archive, read-all).
  - From TESTED: TXN-010 (saved filters), TXN-011 (attachment endpoints),
    ANL-007 (balance history), AUTH-019 (consent list, history, revoke),
    COMM-001 (archive, restore, ownership transfer, join-request reject),
    FX-001 (`domain/currency` unit tests).
- **To TESTED (12).**
  - From IN_PROGRESS: ARCH-004 (boundary checks on all three code bases;
    the rules have no unit tests), ARCH-013 (hosted RLS procedure written,
    not run), ANL-002 (payment-method distribution; subcategory breakdown
    unasserted), BUD-011 (time-zone and transaction-edit boundaries;
    budget edit semantics, BUD-009, still unasserted), DATA-003 (generated
    data dictionary; retention and audit not per table), DB-002 (TLS
    enforced at start-up; hosted TLS and pooling not exercised), DB-005
    (plan review applied; staging re-check open), OPS-003 (circuit
    breakers; only FX and AI tested through them, DR documented only),
    COST-001 (photo compression on both clients).
  - From IMPLEMENTED: TXN-008 (bulk delete asserted; bulk-update effects
    not), AUTH-017 (four security event types asserted), WEB-001 (lint
    rule enforces the structure).
- **IN_PROGRESS → IMPLEMENTED (5).** ARCH-003 (READMEs), ARCH-014
  (one-command scripts incl. `make seed`), TEST-005 (release gate
  written), DEP-003 (store checklist), DEP-004 (hosted TLS and RLS
  steps). Documents only; the hosted and store steps wait on the owner.

Re-checked with new evidence but the same status:

- still IN_PROGRESS: HELP-001 (guides, calculation explanations and
  troubleshooting on both clients; the status link needs the owner's
  `STATUS_PAGE_URL` and the AI disclosure waits on the deferred AI
  screens), STOR-010 (group and trip attachments tested; no
  community-media purpose), BE-008 (no forecast or transfer domain
  package), OPS-002 (lazy routes and catalogs; no virtualization, no
  staging load test), DOC-002 (report written and refreshed; staging
  load test, DAST, restore drill and hosted RLS run need the owner, and
  cost assumptions and the no-paywall confirmation are not stated);
- still TESTED: TXN-009, CAT-003, AUTH-002, AUTHZ-008, AUTHZ-013,
  AUTHZ-014, ANL-001, AI-003, AI-007, AI-017 (only the absent `/ai/jobs`,
  ADR-045, remains), GOAL-002, SPLT-001, SPLT-005, TRIP-001, FRND-001,
  GRP-002, COMM-002, MOD-002, NOTIF-001, SRCH-001, SRCH-002, JOB-003,
  JOB-005, BE-007, STOR-007, SEC-011, WEB-012, WEB-014, TEST-003;
- still IMPLEMENTED: BUD-009, DB-004, ARCH-005, DOC-001;
- still VERIFIED, with new evidence: ARCH-009, SUB-002, AUTH-007,
  INT-005; migration and index counts updated in ARCH-001 (IMPLEMENTED)
  and DATA-001 (TESTED).

Rows changed in the round-9 re-check (old → new), 21 in all:

- **To VERIFIED (17).**
  - From NOT_STARTED: PA-001 (consent-gated aggregate counters; allowlist,
    no user column, opt-out on the API, web and mobile; staff view admin
    only with small-count suppression).
  - From IN_PROGRESS: SAV-001 (calculation, horizon, assumptions incl.
    not guaranteed, trade-offs, own evidence), ANOM-005 (seasonality
    added to sparse, income change, refunds, currency and false
    positives).
  - From IMPLEMENTED: ACCT-005 (presentation fields round-trip, trimmed,
    ordered, validated), ACCT-006 (excluded accounts out of every
    overview figure, recent activity included), TXN-022 (location text
    needs consent), CAT-005 (import row categories), BUD-007 (snooze,
    dismiss, quiet hours, dedupe), BUD-009 (edits apply from the current
    period; closed periods keep their limit), API-008 (error bodies never
    carry internals), BE-005 (health, readiness, panic recovery), DB-004
    (key indexes asserted by definition), AUTHZ-011 (bundle scan in CI).
  - From TESTED: JOB-002 (lease recovery, so at-least-once is asserted),
    JOB-003 (backoff and jitter observed), WEB-009 (bundle clause
    automated), BE-007 (every provider's breaker tested).
- **To TESTED (4).** STOR-010 from IN_PROGRESS (community media built and
  tested; no test uploads a `bill_document` or links it to a bill, which
  the row had wrongly listed as tested); OPS-004 from IN_PROGRESS
  (tracing and redaction tested; the alert rules are not checked by any
  test); BE-002 from IMPLEMENTED (body limits, timeouts and cancellation
  tested; graceful shutdown and pool limits not); JOB-004 from
  IMPLEMENTED (leases, per-type concurrency, cancellation and RetryAfter
  tested; priority ordering not).

Re-checked with new evidence but the same status:

- still IN_PROGRESS: JOB-001 (file scanning added; no preview, search
  indexing, rollup or reconciliation jobs), OPS-002 (web lists
  virtualized; the staging load test needs the owner), SEC-008 (bundle
  scan in CI; DAST and a pentest need a hosted environment, owner),
  DOC-002 (cost assumptions and the no-paid-feature confirmation now in
  the report; the hosted checks need the owner);
- still TESTED: OPS-003 (all breakers tested; DR and rollback documented
  only), NOTIF-003 (quiet hours tested; expired unsubscribe token not),
  STOR-003, STOR-007, DB-007 (13 RLS tests), PRIV-002, ARCH-015 (the APK
  is not scanned), MOD-001, GEN-003, GEN-010, TEST-003, A11Y-001,
  DATA-001;
- still VERIFIED, with new evidence: SEC-005; still IMPLEMENTED: ARCH-001
  (34 migrations), ARCH-005 and DEP-007 (bundle scan added to CI; CI not
  yet run on GitHub).

Rows changed in the round-10 re-check (old → new), 8 in all:

- **To VERIFIED (1).** STOR-010 from TESTED: `bill_document_test.go`
  closes the round-9 gap, so every purpose (avatars, bill documents,
  group and trip attachments, exports, community media) is asserted at
  the API.
- **To TESTED (6).**
  - AUTH-014 from NOT_STARTED: passkeys and Google sign-in, tested at the
    API (against a local fake OIDC provider), on web (component tests and
    a desktop-only Playwright journey with a virtual authenticator) and
    on mobile (passkeys screen, Google callback parsing). Untested: the
    web Connected accounts link and unlink actions, the mobile Connected
    accounts screen and Google button. Owner: real Google credentials,
    the passkey app-link files and the Android origin for in-app passkey
    sign-in on mobile.
  - IMP-001 from IN_PROGRESS: PDF statements from the text layer without
    AI (AI only as an opted-in fallback) and XLSX end to end through the
    API. Bank provider adapters are not built: blocked on legal review
    (ADR-016).
  - FRND-003 from IN_PROGRESS: hashed contact discovery with consent on
    both sides, export, deletion and a feature switch, on both clients.
    Not tested on a real device: the OS contacts permission and the
    browser Contact Picker.
  - JOB-001 from IN_PROGRESS: `files.preview`, `analytics.rollup`,
    `search.index` and `reconciliation.candidates` complete the §11 list.
    OCR runs only against the fake extractor; "moderation assistance" is
    notification jobs and auto-hide.
  - MOB-005 from BLOCKED: the FCM message (identifiers only) through the
    worker and the mobile push service, card and handlers are built and
    tested against fakes. Delivery to a real phone still needs the
    owner's Firebase project, service account, APNs key and a
    `PUSH_ENABLED=true` build. Recorded as TESTED with that gap, like the
    other provider-gated rows (NOTIF-001, ARCH-012, STOR-008).
  - BE-008 from IN_PROGRESS: `domain/forecast` and `domain/transfer` with
    unit tests, used by the services; refund and balance logic stay in
    `domain/ledger` and FX in `internal/fx`.
- **IN_PROGRESS → IMPLEMENTED (1).** SEC-008: the ZAP baseline and API
  scan job, its rules file and gate script, and `docs/PENTEST_PLAN.md`
  exist; ZAP has never run (not locally, not on GitHub), the gate script
  has no test, and the penetration test needs a hosted environment.

Re-checked with new evidence but the same status:

- still IN_PROGRESS: OPS-002 (image previews and analytics rollups now
  exist; the staging load test needs the owner), PRIV-004 (draft
  subprocessor list in PRIVACY.md; legal entities, regions, DPAs and
  publication are the owner's), DOC-002 (readiness report refreshed;
  hosted checks open);
- still TESTED: TXN-015 and WF-002 (convert to transfer and undo, ADR-051;
  reconciling each converted leg through the reconciliation API is not
  asserted), RECON-001 (stored candidates from the job), RECON-002 (a
  one-to-many suggestion read through the API; confirming one through
  the API is not asserted), NOTIF-001 (native push through the worker),
  DATA-001 and DB-007 (39 migrations, 14 RLS tests), WEB-014, GEN-010 and
  WEB-010 (the landing page), TEST-003 (passkey and landing e2e);
- still VERIFIED, with new evidence: IMP-002 (PDF statements accepted;
  the "PDF refused" clause no longer applies), NOTIF-007 (FCM payload
  carries identifiers only); still IMPLEMENTED: ARCH-001 (39 migrations),
  DEC-001 (ADR-051).
- AI rows unchanged: AI features stay deferred by owner decision.

Rows added in the Wave 2 re-check (2026-11-18), 55 in all (section 30):

- **VERIFIED (14).** CASH-001 (count total exact), CASH-002 (resolve to
  the counted amount), CASH-005 (envelopes always add up), CASH-006
  (reminders, widget, export, deletion); LEND-001 (shared or private
  records), LEND-006 (private notes); WISH-003 (decision figures equal
  Budgets and Calendar); KITTY-002 (unconfirmed contributions never count),
  KITTY-003 (cash on hand and positions), KITTY-004 (kitty money is never
  income or spending), KITTY-006 (zero-sum close plan, expandable);
  OWN-004 (cost of ownership per currency, estimates labelled), OWN-005
  (claim pack holds only ticked parts, no URL); PRICE-004 (my inflation
  reproducible).
- **TESTED (41).** Every other new row, with its unasserted clauses named
  in the row. All seven Money Map rows and all seven Gift Register rows are
  TESTED.
- **Existing rows, new evidence, same status:** ARCH-001 and DATA-001 (48
  migrations), DB-007 (22 RLS tests), AUTH-019 (`money_map_release`, 10
  consent types), SRCH-002 (saved searches for the new scopes), GEN-001
  (no-paywall grep re-run), TEST-003 (eight new specs, passing on all three
  projects in the final full run), DEC-001 (ADR-052, ADR-054, ADR-055; there is no ADR-053).
- AI rows unchanged.

Rows added and changed in the Wave 3 re-check (2026-11-20):

- **Added, VERIFIED (13).** LOAN-002 (schedule maths, exact to zero),
  CARD-004 (statement status at every boundary), INV-006 (snapshots equal
  their parts; past days cannot be rewritten), TAX-005 (lock and unlock),
  TAX-006 (rent receipts never hold a PAN), SPLIT-002 (member mapping),
  SPLIT-004 (balances equal the Total balance row), SPLIT-009
  (permissions, export, deletion), YIR-001 (figures equal Analytics),
  YIR-004 (availability), YIR-006 (share card on the device, amounts only
  when turned on), YIR-007 (empty sections hidden), YIR-009 (private,
  export, deletion).
- **Added, TESTED (53).** Every other new row, with its unasserted clauses
  named in the row. All seven Automation Rules rows and all eight
  Reimbursement Claims rows are TESTED.
- **Added, NOT_STARTED (1).** INV-009: holdings are not pulled into the
  Money Map Investments section (W3 §9). Built on 2026-11-20 and now
  TESTED (TestHoldingsInMoneyMapInvestments, TestMoneyMapPDFHoldings, web
  and mobile tests named in the row).
- **Wave 2, TESTED → VERIFIED (2).** WISH-006 (asking a buddy from the
  mobile owner screens and the shared decision are now asserted), MAP-002
  (secrets on PATCH, in the request note and disguised; key rotation).
- **Wave 2, new evidence, same status (39 more).** "Wave 2 fixes
  (2026-11-19)" notes on CASH-002…006, LEND-002…008, WISH-001, WISH-002,
  WISH-007, KITTY-001, KITTY-005…007, GIFT-001…003, GIFT-005…007,
  OWN-003, OWN-004, OWN-006, OWN-007, PRICE-001…003, PRICE-005 and
  MAP-001, MAP-003…007; corrections to LEND-008 and GIFT-007 (a deleted
  gift is voided and keeps its links) and CASH-002 (the unexplained
  adjustment carries a description code). No row lowered.
- **Existing rows, new evidence, same status:** ARCH-001 and DATA-001 (65
  migrations), DB-007 (35 RLS tests), GEN-001 (no-paywall grep re-run),
  DEC-001 (ADR-056…ADR-068), TEST-003 (eight new specs; the final full
  run), A11Y-001 (200 % reflow sweep).
- AI rows unchanged.

## Notable gaps and limitations (clients)

| Area | Gaps after the P13 client pass, the round-6 to round-10 re-checks and the Wave 2 re-check |
|---|---|
| Mobile, all areas | One on-device journey (sign up, sign in, skip setup, account, expense, income, saved filter, shared group expense, help guide, sign out) on the Android emulator: 7 of 8 runs passed in round 7 (one unreproduced 422 on POST /transactions), 3 of 3 in round 8, 2 of 2 in round 9, passed in round 10 (now also the "Phone notifications are not set up" state); everything else is widget tests against mocks or manual emulator use. iOS never built or run (no Xcode). `meetsGuideline` checks cover 11 screens and 3 card/step states in the light theme only; no TalkBack/VoiceOver review. |
| Web, all areas | Axe runs in the browser and in jsdom, and Playwright covers phone, tablet and desktop widths, but Chromium only; no screen-reader review. E2E covers journeys 1–21 and 23–26 (22 is AI, deferred; journey 10's reminder delivery is not observable), plus saved filters, help guides, photo compression and payment-method analytics (round 8) and community images (round 9); the admin jobs and product-analytics screens have component tests only; the e2e CI workflow is configured, not yet run on GitHub (TEST-003). Round 9 full run 125 of 126: the phone dark-theme axe test timed out under load and has passed only in a later re-run of `accessibility.spec.ts` (21/21). The bundle secret scan is automated since round 9 (`pnpm check:bundle`); the APK is not scanned. 183 of 7,725 strings lack Hindi (count from the P13 pass). About ten small forms validate without a schema. |
| Auth & onboarding | Round 10: passkeys and Google sign-in (AUTH-014). Web: Passkeys card, sign-in with a passkey and Google, the Google callback page (component tests) and a desktop-only Playwright passkey journey; the Connected accounts card's link and unlink are not tested (it is only rendered in an a11y test). Mobile: passkeys management (widget tests) and Google through the system browser (callback parsing tests); the Connected accounts screen and Google button have no widget test, and in-app passkey sign-in waits on the owner's app-link files. Mobile sign-up and sign-out are covered only by the emulator journey's happy path (no validation, field-error, session-revocation or token-clearing assertions). Onboarding (round 7): goals step on both clients; mobile week/month start and email summaries. Untested: a changed currency or time zone saved from mobile onboarding, a successful time-zone change in web onboarding. Cookie Secure/SameSite never asserted. |
| Dashboard | Every listed card is built and tested on both clients (alerts, renewals and recurring added in round 7). The renewals widget is a 30-day list, not a calendar grid; AI summary deferred. Untested: the subscription row's label on the recurring card, the planning cards' freshness (envelope timestamp on web, none on mobile), the web layout-load alert, a mobile no-activity state. |
| Accounts & transactions | Account restore is untested on both clients and close on mobile. Mobile income tested since round 7. Round 10: convert to transfer (suggestions, picker, undo) on both clients with component and widget tests; no e2e or on-device journey converts a pair. |
| Budgets | Creation is one guided form, not a step-by-step wizard (BUD-010). |
| Receipts | Mobile multi-page receipts built and tested (round 6); the API test for a multi-page receipt with a PDF page added in round 7. Camera capture itself is untested on mobile; web has no in-page camera. |
| Communities | Fixed 2026-11-12: mobile `safeLink` now refuses `user:password@` links like web (COMM-005 now VERIFIED). Round 9: images on posts (composer, grid, full view, withheld counts, report queue) on both clients with component tests, jest-axe on web, 200% text on mobile and one web e2e journey; no mobile on-device test of them. |
| Integrations | Syncing, partial and failed labels are not asserted on either client. |
| Settings & help | Profile and preferences screens built and tested on both clients (round 6); web locale and time-zone changes, mobile time-zone change and app-wide date format and week start tested in round 7. Untested: saving the date format, week start or month start from the mobile Preferences screen. Help guides (getting started, statements, calculations, account, troubleshooting) on both clients since round 8; the service-status link stays hidden until the owner sets `STATUS_PAGE_URL`. |
| Notifications | Round 10: mobile push is built (push service, notification-settings card with the permission explanation, tap and foreground handlers) and tested with fakes; no notification has reached a real phone (needs the owner's Firebase/APNs and a `PUSH_ENABLED=true` build). Web push depends on the owner's VAPID keys. |
| Imports | Round 10: both clients accept text-based PDF statements and explain each PDF failure code; no web e2e or on-device test imports a PDF. |
| Friends | Round 10: contact discovery on both clients (web paste-and-hash, mobile contacts), tested with mocks; the OS contacts permission on a real device and the browser Contact Picker are untested. |
| Public pages | Round 10: the marketing landing page (light and dark, Hindi, scroll-driven bill split, phone frames with real screenshots, reduced motion) with component tests and e2e landing tests on the three projects. |
| Product analytics | Round 9: aggregate usage counts, sent only while opted in, on both clients (PA-001 VERIFIED); onboarding and privacy copy describe them. The staff report is web-only. No e2e or on-device test sends a real batch. |
| Wave 2, all eight features | Web and mobile screens, en and hi strings, dashboard widgets and calendar, search, export and deletion wiring exist for all eight, with component and widget tests. Gaps that hold across features: no client analytics screen shows unexplained cash (CASH-003); Think Twice and Lend & Borrow calendar items, and gift and Think Twice search results, have no rendering test on one or both clients; photo attachment is untested in Think Twice, Lend & Borrow, the Gift Register and Things I Own; several mobile entry forms are tested only at the API-client level (kitty create, product create, fuel fill-up, item end of life). The Hindi strings have had no native-speaker review, and the Gift Register's "no owe, due or debt" check does not cover Hindi. The Think Twice share target is Android only (Dart handling tested; the native intent filter is not) and there is no iOS share extension. |
| Money Map | Automatic release, revoke after release and deny are covered by API tests only, not in a browser; the mobile client has no access-log test and no test for naming a contact or share now. |
| Price Book | The receipt-to-price flow has component tests on web and mobile but no browser e2e. |
| Navigation (phone) | Fixed in Wave 2 (C-81): the shared dropdown menu now has a maximum height and scrolls, so the "More" menu's later sections (Imports, Receipts, Things I own) are reachable on phone. |
| Wave 2 after the gap fixes | Closed: unexplained cash on both clients' analytics; the envelope picker on the transaction form; the Price Book receipt flow in a browser; the Gift Register's Hindi word check; Think Twice Wait longer and the buddy decision. Open: Money Map release, revoke and deny in a browser against a mocked API only; Lend & Borrow proposals and the mute toggle on the clients; the kitty top-up on the clients |
| Wave 3, all eight features | Web and mobile screens, en and hi strings, the new widgets, calendar kinds, search sections, export and deletion wiring exist for all eight, with component and widget tests and one e2e spec each (all passing on desktop, phone and tablet). Untested on mobile: starting an automation run, EMI linking and the loan schedule, financial-years and timeline screens, the card cycle comparison, payment and manage screens, the claims list, detail actions, pack export and dashboard card, a Tax Saver entry from a transaction, the account reduced-motion preference in Year in Review. Untested on web: the no-cost loan card, FY figures beyond the heading, Overdue and Partially paid card statuses, the reimbursement toggle, the Tax Saver opt-out and pin, the Year in Review feature sections with data, calendar and search results for loans, cards and holdings. The OS share sheet for the Year in Review card needs a device |
| By owner decision | AI client screens deferred (AI backend off by default). Staff screens (support queue, platform moderation, admin usage) are web-only. |

## Notable gaps and limitations (backend)

| Section | Gaps found in P13, updated through round 10 and Wave 2 |
|---|---|
| 1. Architecture | Closed in round 8: demo seed (ARCH-010), READMEs (ARCH-003), boundary checks on all three code bases (ARCH-004; the rules have no unit tests of their own), hosted RLS procedure written (ARCH-013; not run, no hosted project). |
| 2. Authorization | The RLS inventory test checks that RLS is enabled on every table and that there are no PUBLIC grants. It does not check FORCE RLS, that each table has a policy, or function grants (AUTHZ-010, downgraded). Completing another user's upload (`POST /files/{id}/complete`) is not tested (AUTHZ-014); attaching another user's file is, since round 8. |
| 3. Auth & lifecycle | Deactivate/reactivate verified in round 8 (AUTH-018). Security events are asserted for email verification, the MFA alert, recovery-code regeneration and deactivation, not for refresh reuse, reset or session revocation (AUTH-017). Token expiry (verification, reset, access TTL) is not asserted. The storage purge on account deletion is not asserted, and the due job is enqueued by hand in the test. Round 10: passkeys and Google sign-in built and tested (AUTH-014; Google only against a local fake provider). |
| 4–6. Dashboard, accounts, transactions | `PATCH /dashboard/widgets` tested since round 7. Round 8 added tests for balance history, account transactions, duplicate, bulk delete, saved filters and attachments. Round 9 added include-in-overview (incl. dashboard recent activity, C-77), account presentation fields and consented location text. Still untested: the effect of bulk-update, replay of `POST /transactions` itself. |
| 8. Budgets | Snooze, dismiss, quiet hours and dedupe verified in round 9 (BUD-007; snoozes now end, C-68, C-69); edits apply from the current period and closed periods keep their limit (BUD-009, C-70). Time-zone change and transaction-edit boundaries tested since round 8 (BUD-011). Group/trip budget progress is not asserted. |
| 9–10. Recurring, subscriptions | The 7-day retry window for failed auto-posts is not asserted. DST is covered by unit tests only. Group-shared subscriptions are untested. Unused-subscription hints need a usage source (blocked). |
| 11. Receipts & storage | Date/total/merchant duplicate detection and extraction timeout are untested. EXIF is stripped by both clients before upload (round 8), not by the server. Group file revocation and group/trip attachments tested since round 8 (STOR-006, STOR-010). Round 9: community media (purpose, RLS, moderation states, export, deletion; GPS refused) and clamd malware scanning (optional; quarantine and coded refusals) tested; the signed download no longer serves unscanned files (C-76). Round 10: the bill-document test closes the STOR-010 gap (STOR-010 VERIFIED); what happens to a bill's document when the bill is deleted is not tested, and the test's header comment says the cleared file goes with the bill while it asserts the file stays. Thumb and preview variants generated by `files.preview`. The Appwrite adapter is tested only against a double. |
| 12. Imports | XLSX tested through the API since round 10 (TestXLSXImportEndToEnd). Round 10: PDF statements from the text layer without AI (four API tests); QFX is not tested by name. Convert to transfer for income + expense pairs from two statements (ADR-051). A one-to-many suggestion is read through the API, but confirming one is not asserted. No provider adapters exist (legal review, ADR-016). |
| 13. Analytics & reports | Payment-method distribution added and tested in round 8; a subcategory breakdown (rollup off) is not asserted (ANL-002). The category drill-down's type filter (C-67) has no test. The report generation timestamp and the timestamps of disclosed conversion rates are not asserted. |
| 14–15. AI & insights | Everything runs against a scripted fake model; live-model quality, injection resistance and latency are unverified. Not tested: forecast ranges, estimates, the disclosure text, two insight rules (subscription price increase, missing recurring payment) and the "resolved" action. Seasonality and savings opportunities added and tested in round 9 (ANOM-005, SAV-001); the `category_spike` fingerprint now includes the currency (C-75). |
| 17–18. Social & communities | Not tested: invite-link expiry and max uses, pinned posts, post search, pin/lock/unban/escalation actions, and 2 of 6 group and challenge types, the notes field of group expenses. Friend-request decline, community archive and ownership transfer tested since round 8. Personal friend invite links do not exist. Contact discovery with consent on both sides exists since round 10 (FRND-003). |
| 19. Notifications | Quiet hours tested for budget emails since round 9 (NOTIF-003); an expired unsubscribe token is not. Mark-read, archive and read-all verified in round 8. Round 10: FCM delivery through the worker (identifiers only, quiet hours, retry, UNREGISTERED) tested against a stand-in. Live SMTP/VAPID/FCM delivery is unverified. |
| 20. Integrations | Token refresh and the 20-page sync cap are untested. Only a sandbox adapter exists; no real provider. |
| 26. Backend & jobs | Round 8 added circuit breakers, the admin job list, detail and retry, `domain/currency` tests, the plan-review indexes and rewrites and the TLS start-up check. Round 9 tested every breaker (SMTP, push, FCM, storage, integrations), leases, per-type concurrency (C-72), cancellation (C-73), backoff and jitter, health and panic recovery, body limits and timeouts, the key indexes, and added tracing and file scanning. Round 10 added the preview, rollup, search-index and reconciliation-candidate jobs (every §11 job type now exists) and the forecast and transfer domain packages. Untested: graceful shutdown, pool limits, job priority ordering, scheduler leader election, the alert rules; the first search-index run after a merchant rename is not checked (only a later rename is). |
| 27. Security & ops | Round 10: a ZAP baseline and API scan job is configured in `e2e.yml` and `docs/PENTEST_PLAN.md` is written; ZAP has never run (not locally, not on GitHub) and `scripts/ci/zap-gate.py` has no test. The penetration test, staging load test and restore drill are not done (need a hosted environment). The web bundle secret scan runs in CI since round 9 (AUTHZ-011). Hosted TLS is documented and enforced at start-up since round 8 (DB-002), not exercised against a hosted database. |
| 28. Deployment | Store checklist (DEP-003) and per-feature release gate (TEST-005) written in round 8, not yet applied. CI has not been observed running; the e2e workflow added in round 7 is configured, not yet run on GitHub. |
| 30. Wave 2 | After the gap fixes and reviews of 2026-11-19 (C-83…C-96) these are closed at the API: the Money Map export section, live pulls and the decision field, a fourth contact, secrets in the request note and on PATCH; the Price Book 90-day cutoff and shrinkflation; the exact 7-day boundary; exact per-step IOU remaining; the RLS tables left out before; `ttExpectCode(..., "")`, the t.Logf and the Money Map maxlength comment. Still open: `kitty` and `ownership` in /dashboard/widgets; `net_worth_with_recorded` for Lend & Borrow alone; stolen and lost items; the extended-warranty reminder; `_ = r` after kitty calls that should be 422 (kitty_test.go:367, :701; kitty_fixes_test.go:400) and stale kitty comments (:485, :620); no Hindi round-trip test for the Things I Own and Gift Register PDFs; English text on transfer fees, adjustments and opening balances and on rows from before 20261119000075. The Think Twice end-wait hook is mounted only with `TEST_HOOKS_ENABLED` in development or test. ADR numbering skips ADR-053. |
| 31. Wave 3 | Automation: no test of the 10-action cap, the 100-rule cap under concurrent creates or the uuid lock order; the concurrent-undo 409's code; the rule version on history; `action_unavailable` only in the DM (the API branch can no longer run); two export sections presence-only. Loans: `partially_paid`, `skipped`, `paused`, closing as repaid; a recorded moratorium and change-EMI figures; explanations presence-only; a vacuous `sameMap` check at loans_test.go:264; gold and loan-against-property never created. Cards: the 16-digit last4 and card-number fee codes (`""` passed); the 120-month EMI cap; `cards` in /dashboard/widgets. Investments: no EPF; `by_currency`; a non-zero I owe; a flow after the value date; value-reminder errors discarded; stale comments at investments_test.go:227 and :399; holdings in Money Map: renewed or matured holdings and a worker release snapshot untested (INV-009). Claims: insights, Price Book inflation, the cash leak report, labels and assist not called with a claim present; the reminder text by prefix; deletion counts 5 of 9 tables. Tax Saver: limits tables pending review (B-12); loan pulls never compared with exact figures; storage allowance and caps. Splitwise: no infected, non-CSV or oversize upload; refunds only in fixtures; attachments blocking undo; the undo activity entry and deep link. Year in Review: goals and group counts against fixed numbers; no-spend days against the test's own recomputation; subcategory roll-up; lending-only and kitty-only periods for notifications; an RLS check that passes on error. Generated-docs findings (fixed 2026-11-20): `cards.reminders` is now in the docs/BACKGROUND_JOBS.md table, regenerated from TestJobInventory, and FEATURES §3.43 "Limits" no longer says the claim edit screens are not built |
| Docs | Fixed 2026-11-12: ARCHITECTURE.md and ADR-009 now point to `backend/Dockerfile` and DEPLOYMENT.md §2 (bucket names in `config.go`). |

Rows downgraded in the backend pass: AUTHZ-010 (VERIFIED → TESTED), BUD-007,
BUD-009 and SETL-003 (TESTED → IMPLEMENTED). MOD-004, INT-009 and PRIV-006
moved from NOT_STARTED to BLOCKED because they wait on owner decisions.

## Owner actions needed

| Area | Action | Unblocks |
|---|---|---|
| Legal / compliance | Privacy policy, terms, cookie consent, age policy, cross-border processing (DPDP Act 2023; GDPR if EU users are served) | PRIV-005 (BLOCKED), L10N-001 localized legal texts, ADR-020 |
| Legal / compliance | Final retention periods, including whether voided transactions are purged | ADR-021, PRIV-003 |
| Legal / compliance | Complete the draft subprocessor list in PRIVACY.md (each provider's legal entity, hosting region and DPA) and publish it | PRIV-004 |
| Legal / compliance | Review before any bank or Account Aggregator integration: FIU registration and a provider agreement | INT-009, PRIV-006, SUB-008, B-6 |
| Credentials | Appwrite project, the five buckets per DEPLOYMENT.md §2, a scoped API key, then a live adapter check | STOR-*, ARCH-012, B-3 |
| Credentials | SMTP credentials | NOTIF-001, B-4 |
| Credentials | VAPID key pair | NOTIF-001, web push delivery, B-4 |
| Credentials | Firebase project, FCM service account, `google-services.json`, `GoogleService-Info.plist`, an APNs key and a `PUSH_ENABLED=true` build (DEPLOYMENT.md §5.2) | NOTIF-001, MOB-005 (built and tested since round 10; delivery to a real phone waits on these), B-4 |
| Credentials | Google OAuth client ID and secret (`AUTH_GOOGLE_CLIENT_ID`, `AUTH_GOOGLE_CLIENT_SECRET`) with the web and app redirect URIs | AUTH-014 Google sign-in (off until set), B-7 |
| Credentials | `ANTHROPIC_API_KEY`, then live-model evaluation (quality, injection, latency, cost) | AI-016, B-5 |
| Credentials | `TURNSTILE_SECRET_KEY` for bot protection | AUTH-008, C-12 |
| Credentials | `GITLEAKS_LICENSE`, if the repository belongs to an organization | SEC-008 |
| Production secrets & hosting | Supabase project in the chosen region with `montra_owner` / `montra_app` / `montra_worker` roles, PITR and daily backups | DB-003, DEP-004 |
| Production secrets & hosting | An always-on Go host for the API and worker | ARCH-017, DEP-002 |
| Production secrets & hosting | A Vercel project | DEP-001 |
| Production secrets & hosting | A clamd (ClamAV) service for `FILE_SCAN_CLAMD_ADDR`, and an OTLP collector (`OTEL_EXPORTER_OTLP_ENDPOINT`) if `TRACING_ENABLED` is turned on; both are off by default | JOB-001 upload scanning, OPS-004 traces in production |
| Production secrets & hosting | `DATA_ENCRYPTION_KEYS`, `URL_SIGNING_KEY`, `METRICS_TOKEN` and database role passwords in the secret store | DEPLOYMENT.md §3 |
| Product | A native-speaker review of the Hindi strings, including the eight Wave 2 and eight Wave 3 features | L10N-001, GIFT-003, B-11 |
| Product / tax | Review both Tax Saver limits tables (FY 2025-26 and FY 2026-27, `pending_review`) and sign off following `docs/TAX_SAVER_LIMITS.md`; a release blocker for Tax Saver | TAX-002, B-12 |
| Product / design | Sign off the cross-feature import exceptions in `web/eslint.config.js` and `mobile/tool/check_imports.dart` (gift-register → budgets, loans → accounts dialog, transactions → cash-drawer, credit-cards → `loans/errors`, things-i-own → the gift family picker, kitty → fx) | ARCH-004, B-13 |
| Product | Choose "Rs" or "₹" on rent receipts (they print "Rs" today although PDFs now draw ₹) | TAX-006, B-14 |
| Mobile | An iOS share extension target for Think Twice (Xcode needed; Android only today) | WISH-007, B-1, B-10 |
| Production secrets & hosting | Money Map now also depends on `DATA_ENCRYPTION_KEYS`: its contents are encrypted with a key derived from it for the `money_map` purpose (ADR-054). Losing or rotating the key without the old one makes maps and released copies unreadable; keep old keys in the keyring when rotating | MAP-002, DEPLOYMENT.md §7 |
| Production secrets & hosting | Never set `TEST_HOOKS_ENABLED` in staging or production (the config refuses it outside development and test; it mounts a Think Twice end-wait hook for e2e) | WISH-001…007 (e2e only) |
| DNS / domain | Domain and brand clearance (§23.1) | — |
| DNS / domain | API and web origins, `CORS_ALLOWED_ORIGINS`, the CSP `connect-src` in `web/vercel.json`, and the App Links host (`montraLinkHost`, iOS `applinks:` entitlement) | DEP-001, MOB-004 |
| DNS / domain | `SUPPORT_EMAIL`, `SECURITY_EMAIL`, `STATUS_PAGE_URL` | ADR-024, HELP-001 status link |
| DNS / domain | Serve `/.well-known/assetlinks.json` and `/.well-known/apple-app-site-association` on the production domain, and add the Android app origin (`android:apk-key-hash:…` of the release key) to `AUTH_PASSKEY_ORIGINS` | AUTH-014 in-app passkey sign-in on mobile, B-8 |
| App stores | Apple Developer and Google Play accounts | DEP-003 |
| App stores | Signing keystore and certificates | DEP-003 |
| App stores | Final bundle identifier | DEP-003 |
| App stores | Store listings stating that Montra reads no SMS and asks for no bank credentials | DEP-003 |
| Local toolchain | Install Xcode and CocoaPods | B-1; any iOS verification (MOB-001, MOB-004, MOB-006) |
| Local toolchain | Install Android command-line tools and accept the SDK licences | B-2 |
| Operations | Confirm SLO, RPO and RTO targets | ADR-025, OPS-001 |
| Operations | Set moderation response targets, escalation and appeal ownership | ADR-024, MOD-004 |
| Operations | Staging load test, a ZAP run against staging, a penetration test per `docs/PENTEST_PLAN.md` and a backup-restore drill before launch | SEC-008, OPS-002, OPS-005, DB-003 |

## Pending

- Owner: review the Tax Saver limits tables (B-12, a release blocker), sign
  off the cross-feature import exceptions (B-13), choose the rent-receipt
  currency wording (B-14), and the native Hindi review (B-11).
- Done 2026-11-20: Money Map includes holdings (INV-009, W3 §9; FEATURES
  §3.40 and §3.45); FEATURES §3.43 "Limits" corrected (the claim edit
  screens exist and are tested); `cards.reminders` added to the
  docs/BACKGROUND_JOBS.md table.
- Wave 3 test gaps (section 31 rows and the 2026-11-20 log entry in
  IMPLEMENTATION_STATUS.md): race tests for the automation rule cap and the
  lock order; exact figures for loan pulls into Tax Saver; the loan
  installment statuses `partially_paid`, `skipped` and `paused`; the card
  error codes passed as `""`; an EPF holding and `by_currency`; insights,
  Price Book inflation, cash leak, labels and assist with a claim present;
  an infected or oversize Splitwise upload; Year in Review goals and group
  counts against their endpoints; and the mobile screens listed above.
- Wave 2 leftovers: API checks for `kitty` and `ownership` in
  `/dashboard/widgets`; the kitty `_ = r` checks and stale comments; Money
  Map release, revoke and deny against the live API in a browser; Hindi
  round-trip tests for the remaining PDFs.
- Commit the work so `.github/workflows/ci.yml` and `e2e.yml` run on GitHub
  (their current versions are uncommitted).
- Run `.github/workflows/e2e.yml` on GitHub and record the result (TEST-003,
  ARCH-005, DEP-007).
- Watch the mobile journey for a repeat of the POST /transactions 422 and
  read its logged error code (C-61).
- Client gaps listed above (mobile sign-up validation and sign-out
  revocation tests, mobile Preferences date format and week/month start,
  more mobile on-device journeys, dark-theme guideline checks,
  screen-reader review, iOS).
- Readiness report refreshed for round 10 (DOC-002), with cost
  assumptions and the no-paid-feature confirmation; it stays IN_PROGRESS
  until the hosted checks exist (owner).
- Run the ZAP job (`e2e.yml`) on GitHub and triage its findings; add a
  test for `scripts/ci/zap-gate.py` (SEC-008).
- Add tests for the web Connected accounts link and unlink actions and the
  mobile Connected accounts screen and Google button (AUTH-014); test the
  OS contacts permission and the Contact Picker on a real device
  (FRND-003); fix the header comment of TestBillDocumentAttachAndAccess
  (it says the cleared file goes with the bill; the test asserts it stays).
- Add a check of `ops/prometheus/alerts.yml` (for example
  `promtool check rules`; OPS-004), and tests for graceful shutdown and
  pool limits (BE-002) and job priority ordering (JOB-004).
- Add `product_analytics_daily` to the Domains table in DATA_MODEL.md
  (the generated data dictionary lists it as unassigned).
- Add a test for the category and uncategorized drill-down type filter
  (C-67) and one that reads back the notes of a group expense (SPLT-001).
- Re-run the live data-dictionary comparison at migration 000041 (last
  recorded at 000030).
- Add a test that confirms a one-to-many reconciliation match through the
  API (RECON-002) and one that reconciles each leg of a converted transfer
  against its statement line (TXN-015).

## Wave 4 re-check: Insurance Tracker (2026-11-28)

| Feature (W4 §, FEATURES.md) | Rows | Verified | Tested | Not started | Main gaps |
|---|---|---|---|---|---|
| Insurance Tracker (§2, §3.50) | 22 (INS-001…022) | 0 | 22 | 0 | The forecast and health-check hooks are tested at the API but not connected yet (INS-019); document upload and detach untested on both clients, the claim's income picker and a non-empty vehicle list untested on mobile (INS-010, INS-021); Tax Saver's own form rendering the preselected transaction untested (INS-015); a 403 view on web; `/insurance` pages are not in the web 200 % sweep and the Hindi is unreviewed (INS-022); reminders for a policy in a time zone where the day differs from UTC are not exercised (INS-012) |

Runs on 2026-11-28 (shared machine, other agents' suites running):
`go build ./...` ok; `go test ./internal/domain/inscalc/ ./internal/app/ ./internal/moneymap/` ok;
`go test -p 1 -count=1 ./tests/api/ -run TestInsurance` 10/10 and `./tests/rls/ -run TestInsuranceIsOwnerOnly`
1/1; golangci-lint 0 issues on `internal/insurance`, `internal/domain/inscalc` and `internal/moneymap`;
web vitest `src/features/insurance` and `InsuranceWidget.test.tsx` 42/42 (jest-axe on every page and
dialog), eslint clean on the feature and `e2e/insurance.spec.ts`, prettier clean; `tsc -b` with no error
in an insurance file (the two errors left are in `privacyFixtures.ts` and `reportsFixtures.ts`, from the
Shopping Lists limits fields); Playwright `e2e/insurance.spec.ts` 3/3 (desktop, phone, tablet, port 5202;
the phone run activates the schedule's Pay button by keyboard because the fixed tab bar covers the row
after scrolling); mobile `flutter analyze lib/features/insurance test/features/insurance` no issues,
`check_imports` ok, `flutter test test/features/insurance` 67/67 (200 % text in en and hi). Shared mobile
fixtures were given the new required fields `max_policies` (`test/helpers/support_fakes.dart`,
`think_twice_surfaces_test.dart`) and the search `policies` section (`test/helpers/search_fakes.dart`,
`think_twice_surfaces_test.dart`); `think_twice_surfaces_test.dart` still has one failure ("limits list the
open Think Twice items cap") because its limits fixture lacks the Shopping Lists fields
`max_open_shopping_lists` and `max_shopping_list_items` (SHOP-015).

## Wave 4 re-check: Shopping Lists (2026-11-28)

| Area | Requirements | Missing | Tested | Partial | Open limitations |
|---|---|---|---|---|---|
| Shopping Lists (§4, §3.52) | 19 (SHOP-001…019) | 0 | 18 | 1 | Mobile /limits rows not verified (SHOP-015: the shared limits fixture lacks two other features' fields); untested in a test: the mobile add-item and list-settings sheets submitting, mobile suggestion chips, the mobile group-expense path, web carry-over/duplicate/usuals buttons, a budget in another currency end to end, the web poll pausing while the tab is hidden, web at 200 % text; no screen-reader or native Hindi review |

Verification on 2026-11-28: `go build ./...` ok; `go test ./internal/shopping/ ./internal/app/` ok;
`tests/rls` TestShopping* and TestEveryTableHasRLSAndNoPublicAccess ok; `tests/api` TestShopping* 8/8;
`make contract-check` up to date; web `tsc -b --noEmit` 0 errors, ESLint clean on the feature, the
spec and every touched file, `pnpm check:i18n` up to date, vitest `src/features/shopping` 12/12 and
`LimitsPage.test.tsx` 7/7, and (run 2026-11-21) the touched shared tests (i18n catalogs, transaction
forms, group money pages, Price Book product page) 110/110; Playwright `e2e/shopping.spec.ts` 3/3 (desktop,
phone, tablet, port 5204); mobile `flutter analyze lib` 0 issues, `check_imports` ok,
`flutter test test/features/shopping` 16/16, the touched shared tests (endpoint contract, deep
links, group expenses, Price Book screens, entry points) pass; `privacy_screens_test.dart` 1 failure
that predates this feature (see SHOP-015).

## Wave 4 re-check: Money Health Check (2026-11-28)

| Area | Requirements | Missing | Tested | Partial | Open limitations |
|---|---|---|---|---|---|
| Money Health Check (§5, §3.53) | 28 (HLTH-001…028) | 0 | 28 | 0 | Playwright `e2e/health-check.spec.ts` written but not run (migration 20261119000081 not applied to montra_dev in this session); untested in a test: a loan in a moratorium, the monthly catch-up across a real month change, the mobile settings at every field; no screen-reader or native Hindi review |

Verification on 2026-11-28: `go build ./...` ok; `golangci-lint` 0 issues on the touched packages;
`go test ./internal/domain/healthcalc/` 15/15, `./internal/app/` ok; `tests/api` TestHealthCheck* 3/3;
`tests/rls` TestHealthCheckIsOwnerOnly and TestEveryTableHasRLSAndNoPublicAccess ok; `make contract-check` up to
date; web `tsc -b --noEmit` 0 errors in the feature (the other errors are the Weekly Review's work in progress),
ESLint and Prettier clean on the feature, the spec and every touched file, `pnpm check:i18n` up to date, vitest
22/22 (pages, widget, notification link); mobile `flutter analyze` 0 issues on the feature, `check_imports` ok,
`flutter test test/features/health_check` 15/15 (incl. 200 % text in English and Hindi), and the touched shared
tests `test/core/api/endpoints_contract_test.dart`, `test/features/notifications/deep_links_test.dart` and
`test/features/dashboard/dashboard_screens_test.dart` pass.

## Wave 4 re-check: Weekly Review (2026-11-28)

| Area | Requirements | Missing | Tested | Partial | Open limitations |
|---|---|---|---|---|---|
| Weekly Review (§6, §3.54) | 32 (REV-001…032) | 0 | 32 | 0 | No on-device mobile run; a week-start change mid-week restarts that week's ticks and skips (by design, ADR-074); no screen-reader or native Hindi review |

Verification on 2026-11-28: `go build ./...` ok; `golangci-lint` 0 issues on `weeklyreview`, `domain/reviewcalc`,
`app` and every package with an additive reader; `go test ./internal/domain/reviewcalc/` 7/7, `./internal/app/` ok
(job, route and authz inventories, wired widget enum); `tests/api` TestWeeklyReview* 6/6 (every task's count equal
to its linked screen's API) and the touched features' tests (transfer conversion, receipts, insights, bills,
budgets, goals, subscriptions, Lend & Borrow, claims) 14/14; `tests/rls` TestWeeklyReviewIsOwnerOnly,
TestEveryTableHasRLSAndNoPublicAccess, TestAppendOnlyTables ok; `make contract-check`, `make docs-check` ok; web
`tsc -b --noEmit` 0 errors, ESLint and Prettier clean, `pnpm check:i18n` ok, vitest `weekly-review` 17/17 plus
the widget 3/3, the notification link 1/1 and the touched pages' tests (bills, budgets, goals, subscriptions,
insights, notifications, layouts, i18n, router, dashboard) all passing; Playwright `weekly-review.spec.ts` 3/3
(desktop, phone, tablet; port 5206); mobile `flutter analyze` 0 issues, `check_imports` ok,
`flutter test test/features/weekly_review` 16/16 (incl. 200 % text en and hi) and the touched screens' tests
(endpoints contract, bills, budgets, goals, subscriptions, insights, receipts, dashboard, deep links) passing.
