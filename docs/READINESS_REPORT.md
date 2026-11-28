# Montra — Pre-production Readiness Report

Date: 2026-11-20 (counts, evidence, owner actions and risks refreshed for Wave 3, the eight features in `WAVE3_FEATURES.md`, the Wave 2 gap fixes and the independent reviews of all 16 Wave 2 and Wave 3 features; before that 2026-11-18 for Wave 2). Audience: the owner and reviewers. Requirement DOC-002
(spec §22).

Sources:

- [`IMPLEMENTATION_STATUS.md`](IMPLEMENTATION_STATUS.md), test results
  log, the Wave 3 entry (2026-11-20) being the latest;
- [`REQUIREMENTS_TRACEABILITY.md`](REQUIREMENTS_TRACEABILITY.md) (537
  rows, of which 55 are the Wave 2 section 30 and 67 the Wave 3 section 31), with the per-section roll-up in
  [`FEATURE_COVERAGE.md`](FEATURE_COVERAGE.md);
- the checks run for this report (last section).

Nothing here is claimed beyond what those records show. Agent reports
that were not re-run are marked as such.

## Verdict

**Not ready for a production launch.** The product is built and verified
locally on all three surfaces (Go API and worker, web, Android), against
a local PostgreSQL and test doubles for every provider. Nothing has run on
hosted infrastructure yet:

- no staging environment exists;
- iOS has never been built;
- no real provider has been contacted;
- the launch gates (staging load test, DAST, restore drill, legal review,
  store accounts) are all open.

Each is an owner action, listed below. Tax Saver additionally must not
ship until the owner has reviewed both of its limits tables (B-12).

## What is verified (with evidence)

### Requirements

Status counts in `REQUIREMENTS_TRACEABILITY.md` on 2026-11-20, counted
from the rows; they match the Wave 3 test-log entry:

| Status | Rows | Meaning (matrix legend) |
|---|---|---|
| VERIFIED | 163 | suite passed, assertions read, every clause covered |
| TESTED | 326 | tests exist and pass; the unasserted clauses are named in the row |
| IMPLEMENTED | 36 | code exists, no test evidence |
| IN_PROGRESS | 7 | partly done; the gap is named in the row (AI-001, AI-002, AI-016: AI deferred by owner decision; HELP-001, OPS-002, PRIV-004, DOC-002) |
| BLOCKED | 5 | needs an owner decision or credentials (SUB-008, MOD-004, INT-009, PRIV-005, PRIV-006) |
| NOT_STARTED | 0 | INV-009 (holdings in the Money Map Investments section, W3 §9) was built and is TESTED since 2026-11-20. AUTH-014 was built in round 10 |
| **Total** | **537** | 489 (91 %) TESTED or VERIFIED |

Nine of the ten documentation and guardrail rows this pass addressed
moved in the round-8 re-check: ARCH-003, DEP-003, DEP-004 and TEST-005 to
IMPLEMENTED; ARCH-004, ARCH-013, DATA-003, DB-002 and DB-005 to TESTED.
The round-9 re-check moved 21 rows: 17 to VERIFIED (among them PA-001,
SAV-001, ANOM-005, BUD-007, BUD-009, API-008, AUTHZ-011) and 4 to TESTED
(STOR-010, OPS-004, BE-002, JOB-004). The round-10 re-check moved 8
rows: STOR-010 to VERIFIED; AUTH-014 (from NOT_STARTED), IMP-001,
FRND-003, JOB-001, BE-008 (from IN_PROGRESS) and MOB-005 (from BLOCKED)
to TESTED; SEC-008 to IMPLEMENTED. MOB-005 is TESTED because phone push
is built and tested against fakes; delivery to a real phone still waits
on the owner's Firebase/APNs credentials. DOC-002 (this report) stays
IN_PROGRESS until the hosted checks exist.

The Wave 2 pass (2026-11-18) changed no existing status. It added 55 rows
for the eight features in `PENDING_FEATURE.md` (Cash Drawer, Lend &
Borrow, Think Twice, Kitty, Shagun & Gift Register, Things I Own, My Price
Book, Money Map & Trusted Contact), set from the test assertions: 14
VERIFIED and 41 TESTED. Every Money Map and Gift Register row is TESTED;
the clauses no test asserts are named in each row and summarized in
FEATURE_COVERAGE.md "Wave 2 coverage by feature".

The Wave 3 pass (2026-11-20) added 67 rows for the eight features in
`WAVE3_FEATURES.md` (Automation Rules, Loans & EMI Planner, Credit Card
Manager, Investments & Net Worth, Reimbursement Claims, Tax Saver Tracker,
Import from Splitwise, Year in Review), set from the test assertions: 13
VERIFIED, 53 TESTED and 1 NOT_STARTED (INV-009). After the Wave 2 gap
fixes and reviews, WISH-006 and MAP-002 moved from TESTED to VERIFIED and
41 Wave 2 rows gained evidence; no row was lowered. Every Automation Rules
and Reimbursement Claims row is TESTED; see FEATURE_COVERAGE.md "Wave 3
coverage by feature". The INV-009 pass (2026-11-20) built holdings in Money
Map and moved INV-009 from NOT_STARTED to TESTED
(TestHoldingsInMoneyMapInvestments, TestMoneyMapPDFHoldings, web and
mobile tests): section 31 is now 13 VERIFIED and 54 TESTED.

### Tests (latest recorded runs)

| Area | Evidence | Date |
|---|---|---|
| Backend | `go test -p 1 -count=1 ./tests/... ./internal/...` exit 0 (72 packages ok): unit tests, `tests/api`, `tests/rls` and `tests/seed` against local PostgreSQL 18.3 `montra_test`, 65 migrations applied from empty. `tests/api` has 421 top-level tests (284 at Wave 2): the sixteen Wave 3 files and the Wave 2 fix files (`*_fixes_test.go`, `money_map_review_test.go`, `pdf_unicode_test.go`). The contract has 828 operations. gofmt clean, golangci-lint 0 issues, `make contract-check` up to date, `make docs-check` ok. govulncheck: "No vulnerabilities found" (Go 1.26.11, `golang.org/x/net` v0.63.0) | 2026-11-19/20 (Wave 3) |
| RLS | `backend/tests/rls`: 35 tests. Since Wave 3, one per new feature (Automation, Loans, Credit Cards, Investments (incl. snapshots the API role cannot rewrite), Reimbursement Claims, Tax Saver, Splitwise import, Year in Review), and five from the Wave 2 fixes (Lend & Borrow item proposals, Think Twice waits, matches and shared decisions, Gift Register invitations and leave, Things I Own documents and disposals, Money Map narrow functions); before that, every table has RLS and no PUBLIC access, owner isolation, group and household boundaries, append-only tables, and one test per Wave 2 feature. Some stranger-update checks pass on any error (`err == nil && n != 0`) | 2026-11-19/20 (Wave 3) |
| Web | Vitest 292 files / 2,171 tests. tsc, ESLint (module boundaries included), Prettier, `check:api`, `check:i18n` (76 namespaces, 193 routes), `pnpm build` and `check:bundle` (663 files, no findings) clean. Playwright full run on desktop, phone and tablet: 272 passed, 2 failed, 2 skipped (`passkeys.spec.ts` on phone and tablet, by design), 26.1 min; every Wave 2 and Wave 3 spec passed on all three projects. Both failures were `money-journeys.spec.ts:56` on desktop and tablet, a test-only locator (`name: 'Edit'` also matched the new "Credit cards" link); with `exact: true` the spec passed 18/18 on the three projects (C-103) | 2026-11-20 (Wave 3) |
| Mobile (Android) | `flutter test` 4,084 passed, 0 failed; `dart format`, generated models, `check_imports` (665 files) and `flutter analyze` clean; debug APK built. The on-device `integration_test` journey on the Android emulator against the live local API passed. Earlier: passed on a rerun in Wave 2, passed in round 10, 2 of 2 in round 9, 3 of 3 in round 8, 7 of 8 in round 7 (one unreproduced 422 on `POST /transactions`) | 2026-11-20 (Wave 3) |
| Accessibility | 200 % text reflow (C-94): `accessibility.spec.ts` visits 102 signed-in paths on desktop, phone and tablet and fails on any sideways page scroll, and checks the app shell (header, sidebar, phone tab bar, More menu) on 4 pages; passed inside the final full run. Earlier: axe WCAG A/AA (light and dark), reduced motion and no horizontal scroll in Playwright; jest-axe, incl. virtualized lists and community images; Flutter accessibility guideline and large-text tests | 2026-11-20 (reflow); 2026-11-12 to 14 |
| Load (local only) | `cmd/loadtest`, 10 users for 60 s: 1,190 requests, read p95 13 ms, write p95 12 ms, 0 errors. ADR-025 targets are read p95 < 500 ms and write p95 < 800 ms. This is a laptop baseline, not a capacity result. | 2026-11-04 |
| CI | `ci.yml` (validate only, never deploys; the web job runs the bundle secret scan; Go comes from `backend/go.mod`, now 1.26.11) and `e2e.yml` (journeys and an OWASP ZAP job). Neither workflow has **run on GitHub**: their current versions are part of the uncommitted working tree. The ZAP job has not run anywhere | 2026-11-20 |

Every provider was replaced by a test double: local disk instead of
Appwrite, the dev mailbox instead of SMTP, a scripted fake model instead
of Anthropic, `httptest` stand-ins for Web Push, FCM and ECB, a local
fake OpenID provider instead of Google (`internal/auth/oidctest`),
Chromium's virtual authenticator for passkeys in Playwright, and a
sandbox bank adapter.

### Checked in this pass (2026-11-13)

- **Schema matches the migrations.** `docs/DATA_DICTIONARY.md` is now
  generated from `supabase/migrations` (`scripts/docs/gen_data_dictionary.py`,
  in `make docs`, `make docs-check` and CI). A read-only comparison with
  the live `montra_dev` catalog (applied migrations at the time: 001–028)
  found **0 differences**:

  | Compared | Count |
  |---|---|
  | Tables | 113 |
  | Columns (type, nullability, presence of a default) | 1,418 |
  | Constraints | 896 |
  | Indexes | 314 |
  | Policies (name, command, roles) | 331 |
  | Runtime-role privilege sets | 226 |
  | Triggers | 56 |

  Re-run after migrations 029 and 030 were applied (30 migrations): still
  **0 differences**, with 1,419 columns, 897 constraints and 315 indexes
  (the other counts unchanged).
- **Dependency boundaries are enforced.** The checks fail on a new
  violation, and each was proven with temporary violations that were then
  removed:
  - backend: depguard rules for domain, platform, apitypes, store, every
    feature and the composition root;
  - web: the `montra/module-boundaries` ESLint rule;
  - mobile: `tool/check_imports.dart`, in CI and `make check`.

  Today's deliberate cross-module imports are allowlisted explicitly:
  backend, 23 features with edges; web, 16 features (47 modules); mobile, 192
  feature-to-feature file imports and 11 core-to-feature imports.
- **Database role hygiene, read-only on `montra_dev`.**
  - The three `montra_*` roles have no superuser, BYPASSRLS, CREATEROLE
    or CREATEDB.
  - No table privilege exists for any other role.
  - PUBLIC has no USAGE on schema `montra`.
  - The only security-definer functions PUBLIC could execute are five
    trigger functions. They cannot be called directly and the schema is
    unreachable for PUBLIC, so this is noted, not a finding.
- **Query plans** for the high-volume reads were reviewed
  ([`QUERY_PLAN_REVIEW.md`](QUERY_PLAN_REVIEW.md)) as `montra_app` under
  RLS, first on the existing development data and then on the demo seed
  users; the findings were the same both times. Most are user- or
  group-bounded index scans. The review recommends:
  - a missing index for the group-expense list (`transactions.group_expense_id`)
    and the settlement links (`transactions.settlement_id`);
  - rewrites for global search and the budget list, which scan more rows
    than they return;
  - re-checks at staging volume.

  Applied on 2026-11-13 (QUERY_PLAN_REVIEW.md, "Applied"): indexes
  R1–R3 in migration `20261113000031`, the search rewrite R-A, the
  budget-list union R-B and the split first-page/cursor queries R-F, with
  new cursor-paging tests; R-E was not done. The staging re-check is
  still open.
- **Documentation** added:
  - `backend/`, `supabase/` and `contracts/` READMEs;
  - in DEPLOYMENT.md: hosted RLS verification (§1.2), TLS and
    `sslmode=verify-full` guidance (§1.1), and the Flutter store
    build/sign/release checklist (§5.1);
  - the per-feature release gate (TESTING.md).

## What is not verified

| Area | State | Why |
|---|---|---|
| Hosted database (Supabase) | Never provisioned. Role creation, the `extensions` schema grants and the Data API exposure are documented but not rehearsed. Hosted RLS verification has a written procedure (DEPLOYMENT §1.2) that has not been executed. | no hosted project |
| TLS to the database | Documented (`verify-full`) and enforced at start-up: in staging and production the backend configuration refuses a `DATABASE_URL` or `DATABASE_MIGRATION_URL` weaker than `verify-full` (config test, round 8). Never exercised against a hosted database. | no hosted project |
| iOS | Never built or run. No `PrivacyInfo.xcprivacy` in the Runner target, and the Associated Domains placeholder is `montra.example`. | Xcode and CocoaPods not installed (B-1) |
| Android release build | Only debug APKs were built. Release signing is not set up (no `key.properties`; the build would fall back to the debug key). | owner keystore |
| Providers | Appwrite storage, SMTP, Web Push (VAPID), FCM, Google sign-in, Anthropic (live model) and the ECB feed have only been tested against fakes | credentials (B-3 to B-5, B-7) |
| Mobile push | Built and tested against fakes since round 10 (MOB-005 TESTED): the push service, the settings card with the permission explanation, tap and foreground handlers, and the identifiers-only FCM message through the worker. No notification has reached a real phone; the emulator journey only checks the "not set up" state of a build without `PUSH_ENABLED` | owner Firebase project, FCM service account, APNs key, a `PUSH_ENABLED=true` build (B-4) |
| Passkeys on mobile | Passkey management works; in-app passkey sign-in cannot work until the production domain serves `assetlinks.json` and `apple-app-site-association` and `AUTH_PASSKEY_ORIGINS` lists the Android origin. Web passkeys are tested on desktop Chromium only | owner domain and release key (B-8) |
| Device permissions | The OS contacts permission (contact discovery, FRND-003) and the browser Contact Picker were tested only with fakes, never on a real device or browser | a real device |
| Wave 2 and Wave 3 on devices | The Think Twice share target exists on Android only: its Dart handling is tested against a mocked channel, the native intent filter has no test and no real share sheet was used; there is no iOS share extension (B-10). Photos (wishlist items, lent things, gifts, owned items, tax proofs, claim receipts) and the camera were not used on a device. The Year in Review share card is drawn and exported as a PNG in tests; the OS share sheet was not used | a real device; Xcode for iOS |
| Hindi | All sixteen Wave 2 and Wave 3 features ship en and hi strings; the hi catalogs are checked for key parity, and since 2026-11-19 the Gift Register strings are also checked against a Hindi list of debt words. No native speaker has reviewed them. Every PDF now prints Hindi (ADR-068) | a native-speaker review (B-11) |
| Money Map release in a browser | Automatic release, revoke after release and deny are covered by API tests, mobile widget tests, and since 2026-11-19 by web e2e tests against a mocked API (not the live API). Check-ins by email, push and in-app are asserted at the API (TestMoneyMapCheckInChannels), not delivered by a real provider. The export section is now read back (TestMoneyMapExportBothSides) | a staging check |
| Bank and account-aggregator integrations | Disabled. Only a sandbox adapter exists. | legal and compliance review (INT-009, PRIV-006, B-6) |
| e2e CI | `e2e.yml` has never run on GitHub. Locally, the mobile on-device journey passed in every round since round 8 (7 of 8 runs in round 7). | needs a commit and a push |
| Tax Saver limits | Both financial-year tables (FY 2025-26, FY 2026-27) are `pending_review`; every Tax Saver screen and document says so. The tests pin the pending state; nobody has checked the limits against the Act | the owner's review (B-12), a release blocker for Tax Saver |
| Pages at 200 % outside the sweep | Staff pages with a staff role (the sweep's user sees their access notice), bill, recurring-rule and expense detail pages, onboarding and the auth pages | add them to `accessibility.spec.ts`; a staff user in e2e |
| Holdings in Money Map | Built 2026-11-20 (INV-009, TESTED): active holdings appear in the Money Map Investments section as labels with the value and date or "at cost" and a deposit's maturity, never `ref_last4`. Not tested: a renewed or matured holding dropping out, a worker release snapshot with holdings, and a browser e2e with a holding | an e2e with a holding |
| Scale | Plans reviewed on development data only (a few hundred to a few thousand rows per table, demo seed). The only load figures are a local 10-user baseline. | no staging |
| Security testing | A ZAP baseline and API scan job is configured in `e2e.yml` (rules in `ops/zap/rules.tsv`, gate `scripts/ci/zap-gate.py`, which has no test) and `docs/PENTEST_PLAN.md` is written (SEC-008, IMPLEMENTED). ZAP has never run, locally or on GitHub, and no penetration test has been done. SAST, dependency and secret scans run in CI (gosec, govulncheck, `pnpm audit`, gitleaks, and the web bundle secret scan since round 9). | ZAP: a GitHub run; pentest: a hosted environment |
| Disaster recovery | Restore drill not done. PITR and backups are documented only. | needs a hosted environment |
| Legal | Privacy policy, terms, AI disclosure, cookie consent, age policy and cross-border transfer need legal review (PRIV-005). A draft subprocessor list is in PRIVACY.md "Subprocessors" since round 10; each provider's legal entity, region and DPA still have to be added and the list published (PRIV-004). Moderation response targets and escalation are owner decisions (MOD-004). | owner and counsel |
| Remaining product gaps | 7 IN_PROGRESS and 36 IMPLEMENTED rows. Examples: AI live-model evaluation (AI-016; AI deferred by owner decision); bank provider adapters for statements (IMP-001, legal review); the staging load test (OPS-002); the published subprocessor list (PRIV-004); the help status link, which needs the owner's `STATUS_PAGE_URL` (HELP-001). Untested clauses in TESTED rows include the Connected accounts actions on both clients (AUTH-014), the alert rules (OPS-004), graceful shutdown and pool limits (BE-002), job priority (JOB-004), confirming a one-to-many reconciliation match through the API (RECON-002) and reconciling each leg of a converted transfer (TXN-015). | see the matrix rows Wave 2 (section 30, all TESTED or VERIFIED): the Money Map export section, the Price Book 90-day cheapest-store cutoff, `kitty` and `ownership` in the dashboard widget list at the API, the Price Book receipt flow in a browser and unexplained cash on the client analytics screens are untested. | see the matrix rows |
| Working tree | The round-9, round-10, Wave 2, Wave 2 fixes and Wave 3 changes are uncommitted (Wave 3: eight feature packages and their domain packages, migrations 000057–000064 and 20261119000061/062/076, ADR-058…ADR-068, the web and mobile clients). The final checks ran on that working tree. The release commit must pass CI as committed. | in progress |

## Cost assumptions

Spec §17 makes every feature free, so the operator pays for everything.
No hosted account exists yet (see above), so none of this has been
measured. This report names no prices: plans and free tiers change, so
**check current pricing** with each provider before launch.

### Services the stack assumes

| Service | Used for | What the code and docs assume | Limits to check on the chosen plan |
|---|---|---|---|
| Supabase PostgreSQL | all data, RLS, the job queue (ADR-011) | one project per environment, same region as the Go host; each API or worker process opens up to `DATABASE_MAX_CONNS` (default 10); the disaster-recovery plan relies on backups and PITR (DISASTER_RECOVERY.md) | database size, connection limit and pooler, whether backups and PITR are included or an add-on, and whether an idle free project is paused |
| Vercel | the web portal only: a static build, SPA rewrites and headers (`web/vercel.json` defines no functions) | no server code runs on Vercel; the API and worker never do (spec §22) | bandwidth and build minutes; whether the free plan's terms allow a commercial product |
| Go host (Fly.io, Render, Cloud Run or ECS) | the API and the worker: two always-on processes from one image | the worker must run continuously (scheduler, outbox, jobs), so a "scale to zero" free offering does not fit it | always-on instance pricing; this is likely the first fixed monthly cost |
| Appwrite | receipts, attachments, group documents, exports, community media, and since round 10 thumb and preview variants of images (counted in each user's storage allowance) (ADR-009) | five buckets; uploads and downloads pass through the API (backend-proxied), so file bytes are transferred twice, Appwrite to API and API to client | storage, bandwidth and request limits, maximum file size |
| Email (an SMTP provider: SES, Postmark, Resend or SendGrid relay; ADR-014) | verification, password reset, security notices, notification emails, digests | not configured until the owner supplies credentials; in-app notifications work without it | daily and monthly send caps of the free tier |
| Web Push (VAPID) | browser notifications | sent directly to the browsers' push services; no provider account | no provider fee is assumed; worker CPU only |
| FCM and APNs | native push | built since round 10 (MOB-005) and off until the owner's Firebase project, service account and APNs key exist and the app is built with `PUSH_ENABLED=true`; messages carry identifiers only | check current Firebase and Apple developer terms before enabling |
| Google sign-in (optional, `AUTH_GOOGLE_CLIENT_ID`) | "Sign in with Google" (AUTH-014) | **off by default** (hidden, endpoints 404) until an OAuth client is configured | OAuth consent-screen verification requirements for the requested scopes |
| FX | currency conversion | manual rates by default (`FX_PROVIDER=manual`); the optional ECB reference-rate feed is public and fetched by `fx.refresh` every 6 h | none expected for ECB; re-check if the source changes |
| Anthropic (optional AI, ADR-012) | AI features | **off by default** (`AI_PROVIDER=disabled`), when deterministic logic runs instead and nothing is billed | per-token pricing applies when enabled |
| ClamAV (optional, `FILE_SCAN_CLAMD_ADDR`) | malware scanning of uploads (`files.scan`) | **off by default** (files marked `skipped`); when on, a `clamd` service the operator runs (e.g. the `clamav/clamav` image) beside the worker; unreachable clamd retries through a circuit breaker | memory for the signature database (several hundred MB), CPU per scanned upload |
| OTLP tracing collector (optional, `TRACING_ENABLED`) | request, query and job traces | **off by default**; any OTLP collector (Jaeger, Grafana Tempo, a vendor) at `OTEL_EXPORTER_OTLP_ENDPOINT`; sampled at `TRACING_SAMPLE_RATIO` (default 0.1) | trace ingestion and retention volume |
| GitHub Actions | CI (`ci.yml`, `e2e.yml`) | validation only, never deploys | included minutes for the repository's visibility |
| App stores | Android and iOS releases | not opened yet (owner action 4) | developer program fees apply |

### Operator cost controls in the code

- **Fair-use caps, the same for everyone** (`GET /limits`, ADR-050):
  - storage allowance 2 GiB per user (`STORAGE_USER_QUOTA_BYTES`; uploads
    in flight count at their declared size);
  - largest upload 20 MiB (`STORAGE_MAX_UPLOAD_BYTES`);
  - statement imports up to 20,000 rows;
  - open records: 500 recurring rules, 200 bills, 500 subscriptions,
    200 goals (`platform/caps`);
  - 10 support requests a day;
  - 200 AI requests per user a day and at most 1,500 output tokens per
    AI response, when AI is on (`AI_DAILY_REQUEST_CAP_PER_USER`,
    `AI_MAX_OUTPUT_TOKENS`).
- **Rate limits** (`platform/ratelimit`), as token buckets: default
  about 600 requests a minute, write 240, upload 20, AI 20, social 30,
  export 2 and auth 10. The buckets are **per process**, so N API
  instances allow up to N times these rates. Login throttling is durable
  in PostgreSQL.
- **Retention** (ADR-021, still an owner decision): temporary files 24 h,
  export downloads 7 days, deletion grace 7 days, raw import rows 180
  days, AI history 90 days, security events 365 days. The hourly
  `platform.retention_cleanup` and `files.cleanup` jobs enforce them.
- **Async work**: imports, exports and reports, insights and
  notification delivery run in the worker. Each job type has its own
  timeout and concurrency (BACKGROUND_JOBS.md), so request handlers stay
  short.
- **Image compression** (COST-001): on web and mobile, photos are scaled
  to at most 2048 px on the long edge and re-encoded as JPEG (quality
  0.85) only when that is smaller. Metadata is stripped and PDFs are
  untouched.
- **Efficient queries**: cursor paging everywhere, plus the indexes and
  rewrites in QUERY_PLAN_REVIEW.md "Applied". Deterministic logic runs
  before AI, and AI context is minimized (COST-001).
- **Provider circuit breakers** (OPS-003) stop repeated calls to a
  failing provider.
- **Visibility**: the admin usage dashboard (`GET /admin/usage`, counts
  only) and the alerts in `ops/prometheus/alerts.yml`.
  `MontraAICostHigh` fires above 50,000,000 micro-USD of estimated AI
  cost in 24 h. That threshold is a setting in the repository, not a
  price; set it to the owner's budget.

### What would incur cost at scale

ADR-025 sizes for 10,000 monthly active users and 2 million transactions.
At or beyond that:

- **Database**: size grows with transactions, import rows (kept 180
  days) and audit and security history. Connections grow with API and
  worker instances times `DATABASE_MAX_CONNS`. PITR and backups may need
  a paid plan.
- **File storage and transfer**: the worst case is 2 GiB per user.
  Backend-proxied transfer counts against the Go host's egress as well as
  Appwrite's.
- **Compute**: more API instances for traffic, and worker capacity for
  imports, reports, insights and digests. Every instance raises the
  effective rate limit (per-process buckets).
- **Email volume**: verification, resets, notifications and digests
  grow with users and their notification preferences.
- **AI tokens**, only if AI is enabled: up to 200 requests per user a
  day.
- **Monitoring**: metrics and log retention, and a tracing backend if
  `TRACING_ENABLED` is turned on (off by default).
- **Web hosting**: static assets only, served from Vercel's CDN; the
  smallest of these costs.

## No paid features (confirmation)

Spec §17 forbids paid tiers, checkout, entitlements, plan-based flags and
upgrade prompts. Checked on 2026-11-13, and re-checked on 2026-11-17 for
round 10, on 2026-11-18 for Wave 2 and on 2026-11-20 for Wave 3 (see the
notes after the table):

| Check | Command or source | Result |
|---|---|---|
| CI no-paywall guard | the `no-paywall` job in `.github/workflows/ci.yml`: a case-insensitive grep for `premium(_\|-)?(plan\|tier\|only)`, `paywall`, `upgrade to pro`, `subscription checkout` and `billing portal` over `*.go`, `*.ts`, `*.tsx` and `*.dart` in `backend`, `web/src` and `mobile/lib` | run locally: **no matches**, so the job passes. It has not run on GitHub yet (see "What is not verified"). It is a pattern guard: it would not catch other wording. |
| The same limits for every user | `backend/internal/fairuse/fairuse.go` (`GET /limits`) and `TestFairUseLimitsAndStorageAllowance` in `backend/tests/api/fairuse_admin_test.go` | Every limit in the response comes from server configuration or constants, and the handler takes no plan, role or per-user input. Only `storage_used_bytes` is the caller's own usage. The response carries `note_code: fair_use_same_for_everyone`. The test checks the configured values for a registered user (storage quota from configuration, 20,000 import rows, AI 0 when off, rate limits listed) and that the storage allowance is enforced with `storage_quota_exceeded`. It passed in the round-8 and round-9 full backend runs. |
| No plan or entitlement fields in the API contract | case-insensitive search of `contracts/openapi/montra.v1.json` (426 operations, 615 schemas, re-checked 2026-11-14) for `plan`, `tier`, `premium`, `subscription_tier` and `entitlement` | `tier`, `premium`, `subscription_tier`, `entitlement`: **0 matches**. `plan`: 45 substring matches, none an entitlement. Most are `planning`, `planned`, `planned_contribution`, `planned_completion` and `explanation` (it contains "plan"). Five are the word "plan" in descriptions: a goal contribution's planned amount, the group settlement plan (twice), a proposed settlement, and searching subscriptions by "name or plan". One is the `meal_planning` challenge type. `plan_name` is a field of `SubscriptionDTO`, `SubscriptionDetail`, `SubscriptionInput` and `SubscriptionPatch`: the name of the plan of a **third-party** subscription the user tracks (for example a streaming plan), not a Montra plan. |

No paid-feature gates were found. The only per-user differences in
access are authorization (ownership, group and community membership,
platform staff roles) and the fair-use limits above, which are the same
for everyone.

**Round-10 re-check (2026-11-17).** The contract search still finds
**0** matches for `tier`, `premium`, `subscription_tier` and
`entitlement`, and 45 `plan` substrings, the same count as on 2026-11-14 (447
operations, 648 schemas now). Sign-in with Google and passkeys add no plan or
entitlement. But the CI no-paywall grep **now matches five lines**, all
in the new marketing landing page saying there is no paywall:
`web/src/features/marketing/landing/Free.tsx` (the key
`landing.free.none.paywall`) and `web/src/shared/i18n/locales/{en,hi}/landing.ts`
("Free for everyone. No plans, no paywall, no ads.", "Montra has none of
these: plans, a Pro tier, a paywall, upgrade prompts, ads.", and the
"Paywall" label in English and Hindi). These are statements that no
paywall exists, not paid features, and the landing tests assert that
honesty (`LandingPage.test.tsx`). The `no-paywall` job in `ci.yml` now exempts only the landing component folder and its locale files. Run locally it passes, and a planted `paywall` string elsewhere is still caught.

**Wave 2 re-check (2026-11-18).** The `no-paywall` command from `ci.yml`,
run locally as written, **passes**: it finds the same five lines of
landing-page copy as in round 10, all inside the exempt landing folder
and locale files, and nothing in the Wave 2 code. The contract search (683
operations, 1,065 schemas) finds **0** matches for `premium` and
`subscription_tier`. Two terms now match, and neither is a paid feature:
`tier` (19 substrings) is the Think Twice cooling-off wait tiers
(`WishlistTier`, `tiers`, `tier_min`, `tier_wait_hours`), the person's own
price bands for how long to wait; `entitlement` (2) is a field of a kitty
close-plan line (`KittyPlanLineDTO`), the amount a member gets back when
the kitty closes. `plan` has 109 substrings, up from 45: the new ones are
the kitty close plan, planned Think Twice goal contributions
(`planned_contribution`, `WishlistPlanInput`) and planned gifts
(`planned_amount`). The Wave 2 record caps (for example 300 waiting Think
Twice items, 500 open Lend & Borrow records, 5,000 gifts and 2,000
families) are fair-use limits, the same for everyone and listed in
`GET /limits`. No paid-feature gates were found.

**Wave 3 re-check (2026-11-20).** The `no-paywall` command from `ci.yml`,
run locally as written, **passes**: its 5 raw matches are the same
landing-page copy inside the exempt folder and locale files, and nothing
in the Wave 3 code or the Wave 2 fixes. The contract (828 operations,
1,408 schemas) has **0** matches for `subscription_tier`, `paid_tier`,
`paywall`, `pricing` and `upgrade`. The terms that do match are not paid
features: `premium` (1) is a Tax Saver entry's example description ("LIC
premium", an insurance premium); `entitlement` (2) is still the kitty
close-plan field; `tier` (19) the Think Twice wait tiers. `plan` has 225
substrings, up from 109: the new ones are the Loans debt-free planner
(`LoanPlanner*`), planned loan events, and explanation objects
(`LoanExplanation`, `TaxExplanation`, `YearReviewExplanation`, which
contain "plan"); `plan_name` is the plan label a person records on a
tracked subscription, not a Montra plan. The Wave 3 caps (50 active loans,
500 holdings, 100 automation rules, 50,000 transactions per apply run,
200 open claims, 200 payers, 2,000 Tax Saver entries per year, 5,000
Splitwise rows and 30 uploads a day) are fair-use limits, the same for
everyone and listed in `GET /limits`. No paid-feature gates were found.

## Owner actions

Ordered by what unblocks the most.

1. **Accounts and environments.** Create a staging and a production
   Supabase project, Appwrite project and Go host in one region
   (DEPLOYMENT.md, Topology). Create the `montra_*` roles and the
   `extensions` grants (supabase/README.md), turn on "Enforce SSL",
   download the CA certificate and set `sslmode=verify-full` URLs in the
   secret store.
2. **Secrets.** Generate `DATA_ENCRYPTION_KEYS`, `URL_SIGNING_KEY`,
   `METRICS_TOKEN`, the VAPID keys and the role passwords in the host's
   secret manager. Provide SMTP, Appwrite and (optionally) Anthropic
   credentials. For Google sign-in (optional, AUTH-014), create a Google
   OAuth client and set `AUTH_GOOGLE_CLIENT_ID` and
   `AUTH_GOOGLE_CLIENT_SECRET` with the web and app redirect URIs (B-7);
   until then the feature stays hidden. Never commit any of them, and never use the Supabase
   `postgres`/`service_role` credentials at runtime. Money Map (Wave 2)
   now also depends on `DATA_ENCRYPTION_KEYS`: its entries, letters and released copies are encrypted
   with a key derived from each keyring key for the `money_map` purpose
   (ADR-054, SECURITY.md). Back the keyring up with the database backups,
   and when rotating, prepend the new key and keep the old one (DEPLOYMENT
   §7); losing a key makes the maps and released copies written with it
   unreadable.
3. **Staging bring-up.** Apply the migrations (`migrate up -yes`). Run the
   hosted RLS procedure: `tests/rls` against a throwaway `_test` database,
   then the read-only catalog comparison (DEPLOYMENT §1.2). Deploy the
   API, worker and web, then run the smoke test and the per-feature
   release gate items H1–H2 (TESTING.md). **Never set
   `TEST_HOOKS_ENABLED` in staging or production.** It mounts a
   development and test hook that ends a Think Twice wait at once (for the
   e2e suite); the configuration refuses it outside development and test
   (TestTestHooksAreDevelopmentAndTestOnly), and the hosted environment
   should not define it at all.
4. **Mobile.** Install Xcode and CocoaPods (B-1) and the Android
   cmdline-tools and licenses (B-2). Open the Google Play Console and
   Apple Developer accounts. Confirm `app.montra.mobile`. Create the
   upload keystore and Apple signing in the owner's keychain. Follow
   DEPLOYMENT §5.1 through internal testing and TestFlight. For phone
   push (MOB-005), create the Firebase project, an FCM service account,
   `google-services.json`, `GoogleService-Info.plist` and an APNs key,
   build with `PUSH_ENABLED=true` (DEPLOYMENT §5.2), and confirm a
   notification reaches a real Android phone and iPhone (B-4). For
   Think Twice's "share to Montra", add an iOS share extension target
   (B-10; Android only today) and try the share sheet on a real Android
   phone and iPhone.
5. **Domains and links.** Set the production web and API domains. Update
   the CSP `connect-src` in `web/vercel.json`, `-Pmontra.linkHost`, the
   iOS entitlements, `assetlinks.json` and the Apple app site association
   file. Both files are also what in-app passkey sign-in on mobile needs,
   together with the Android origin (`android:apk-key-hash:…` of the
   release key) in `AUTH_PASSKEY_ORIGINS` (AUTH-014, B-8).
6. **Legal.** Get the privacy policy, terms, AI disclosure, cookie and
   age policy, cross-border transfer and subprocessor list reviewed and
   published (PRIV-004, PRIV-005). The subprocessor list is drafted in
   PRIVACY.md "Subprocessors" (round 10); add each provider's legal
   entity, hosting region and DPA before publishing it (B-9). Decide moderation response targets
   (MOD-004). Keep bank and aggregator integrations off until their legal
   review (INT-009, PRIV-006).
7. **Review the remaining query-plan items.** R1–R3 and the search,
   budget-list and cursor rewrites are applied (migration 000031,
   `docs/QUERY_PLAN_REVIEW.md` "Applied"); R4, R5, R-D and R-E wait for the
   staging load test.
8. **Push CI.** Commit the working tree, run the `ci` and `e2e` workflows
   on GitHub, including the ZAP job, and fix anything that differs from
   the local runs.
9. **Hindi review.** Have a native Hindi speaker review the web and mobile
   hi strings, including all eight Wave 2 and all eight Wave 3 features,
   and confirm the Gift Register's Hindi wording avoids "owe", "due" and
   "debt" (B-11, L10N-001, GIFT-003).
10. **Tax Saver limits.** Review both limits tables (FY 2025-26 and FY
    2026-27, `backend/internal/taxsaver/limits/`) against the Act and sign
    off following the steps in `docs/TAX_SAVER_LIMITS.md`; the tests that
    pin the pending state change with the sign-off. Tax Saver must not
    ship before this (B-12, TAX-002).
11. **Cross-feature import exceptions.** Sign off the deliberate imports
    between feature modules in `web/eslint.config.js` and
    `mobile/tool/check_imports.dart`: gift-register → budgets (alert
    actions), loans → the accounts dialog, transactions → cash-drawer (the
    envelope field), credit-cards → `loans/errors` (web), things-i-own →
    the gift family picker, kitty → fx (B-13).
12. **Rent-receipt wording.** Rent receipts print "Rs 30000.00"; every PDF
    can now draw ₹ (ADR-068). Switching to ₹ (and Indian digit grouping)
    is a wording choice (B-14, TAX-006).
13. **Decided and built.** Money Map includes investment holdings
    (INV-009, W3 §9; built and TESTED on 2026-11-20).

## Risks and what must happen before launch

| # | Risk | If ignored | Must happen before launch |
|---|---|---|---|
| R1 | Unknown performance at real volume | Slow lists and dashboards and pool exhaustion: the group-expense list scans `transactions` per row; global search and the budget list scan more than they return | The plan-review indexes and rewrites are applied (R1–R3, R-A, R-B, R-F); run a **staging load test** at the expected launch volume with seeded data. Meet ADR-025 targets and record the results. Re-run `EXPLAIN (ANALYZE, BUFFERS)` there. |
| R2 | Hosted RLS or grants differ from local | Cross-tenant data exposure | **Hosted RLS verification** (DEPLOYMENT §1.2, both parts) on staging. Repeat part B on production after every migration. |
| R3 | Plaintext or unverified database connections | Credential and data interception | `sslmode=verify-full` on every hosted URL, Supabase "Enforce SSL" on, the `pg_stat_ssl` check. The API and worker refuse to start in staging and production unless every database URL resolves to `verify-full` (`config.CheckDatabaseTLS`). |
| R4 | Untested security surface on the hosted stack | Exploitable issues found by users first | The ZAP job (round 10) green on GitHub, then **DAST** against staging (authenticated and unauthenticated) and the **penetration test** in `docs/PENTEST_PLAN.md` (SEC-008). Fix high and critical findings before launch. |
| R5 | Backups never restored | Unrecoverable data loss | **Restore drill**: PITR restore of staging into a new project, migrate status check, application smoke test. Record the RTO/RPO achieved (DISASTER_RECOVERY.md). |
| R6 | Legal and compliance exposure (personal finance data, India) | Regulatory action, store rejection | **Legal review** of the published policies, AI disclosure and age policy. Subprocessor list completed from the round-10 draft and published. Contact discovery (consent on both sides, hashes only) reviewed with the privacy policy. Integrations stay off until reviewed. |
| R7 | Leaked or mishandled credentials | Account or data compromise | **Credentials** only in the host secret managers and the owner's keychain. Rotation procedure (DEPLOYMENT §7) rehearsed once. gitleaks stays in CI. No production credentials on developer machines. |
| R8 | Store rejection or a debug-signed build | Delayed launch, an un-updatable app | **Store accounts** opened. Release builds signed with the owner's upload key (verified with `keytool -printcert`). Data safety and App Privacy forms. iOS built and tested at least once on a device. |
| R9 | Provider behavior differs from the fakes | Lost emails, failed uploads, push not delivered, sign-in failures | Owner-run provider checks (release gate H1) for Appwrite, SMTP and Web Push, and for FCM/APNs, Google sign-in and AI if enabled; passkey sign-in on a real Android phone and iPhone once the app-link files are live. |
| R10 | CI never exercised on GitHub | A regression merges unnoticed | `ci` and `e2e` (with ZAP) green on GitHub for the release commit (DEPLOYMENT §6, step 1).  |
| R11 | iOS-specific defects | Crashes or broken flows for iOS users | iOS build, TestFlight and the smoke test. Accessibility checks with VoiceOver. |
| R12 | Money Map key loss or mishandling | Maps and released copies become unreadable, or are readable by anyone with the key | `DATA_ENCRYPTION_KEYS` in the secret manager and in backups, rotation rehearsed with the old key kept (DEPLOYMENT §7, ADR-054). |
| R13 | Money Map release path tested at the API and in a browser against a mocked API only | A release to a contact when the owner is active, or no release when it should happen; check-ins that never arrive | Release, revoke after release and deny run once against the live API on staging; check-in delivery by email and push confirmed on staging (MAP-004, MAP-006). The export section is tested since 2026-11-19 (MAP-007). |
| R14 | A test hook enabled in a hosted environment | Anyone could end their own Think Twice wait early (only their own items; no other data is reachable) | Confirm staging and production do not set `TEST_HOOKS_ENABLED`; the configuration already refuses it outside development and test. |
| R15 | Unreviewed Hindi strings in the sixteen Wave 2 and Wave 3 features | Wrong or hurtful wording, especially in the Gift Register, Money Map and Tax Saver | Native-speaker review (B-11). |
| R16 | Tax Saver limits wrong for the year | People are told they have room left, or are over, against wrong limits or section labels | The owner reviews both limits tables and signs off (B-12, `docs/TAX_SAVER_LIMITS.md`); until then Tax Saver does not ship, or ships with its "Pending review" notice visible. |
| R17 | Concurrency paths the reviews fixed but no test exercises | Two creates passing the 100-rule automation cap; a deadlock between a bulk edit and a rule run | Race tests for the automation rule cap and the transaction lock order (C-98), or a staging soak that runs bulk edits and apply-to-past runs together. |
| R18 | Spending figures outside Analytics with claims present | A reimbursed expense counted in insights, Price Book inflation, the cash leak report, label spending or assist | API tests that call each of them with a paid-back claim (C-99); they share the tested expression today. |
Launch is a go only when R1–R8, R10 and R12–R18 have recorded evidence,
R9 is done for every enabled provider and R11 is done if iOS ships at
launch. The
per-feature release gate in [`TESTING.md`](TESTING.md#per-feature-release-gate-test-005)
applies to every feature in the release.

## Checks run for this report (2026-11-13)

Recorded in the final verification of this pass:

- `make docs-check`;
- `golangci-lint run ./...` in `backend/`;
- `pnpm exec eslint . --max-warnings=0` in `web/`;
- `dart run tool/check_imports.dart` in `mobile/`;
- `python3 -B -m unittest scripts/docs/test_gen_data_dictionary.py`;
- the read-only data-dictionary comparison against `montra_dev`.

Results:

- docs check, data-dictionary unit tests (11), ESLint and the mobile
  import check: clean;
- golangci-lint: 0 issues, depguard included (an earlier run that day
  had 4 findings in the parallel agents' in-progress files; they were
  fixed before the final run);
- live comparison at migration `20261113000030`: 0 differences.

Round-8 refresh (2026-11-13), recorded by the main session after the last
code change (details in the IMPLEMENTATION_STATUS.md test log):

- backend `go test ./... -count=1`, golangci-lint, `make contract-check`
  and `make docs-check`: passed, 0 issues, ok, ok. The generated data
  dictionary now covers 31 migrations; the live comparison was not re-run
  after migration 000031;
- web Vitest, type checks, lint, `check:api`, `check:i18n`, build and the
  full Playwright run: passed (123 of 123);
- mobile format, generated-code and import checks, analyze, `flutter
  test`, debug build and the emulator journey: passed (journey 3 of 3);
- live: `GET /admin/jobs` paged real jobs, and a retry of a succeeded job
  returned 422 `job_not_retryable`.

Round-9 refresh (2026-11-14), recorded by the main session after the last
code change (details in the IMPLEMENTATION_STATUS.md test log):

- backend `go test ./...`, golangci-lint (depguard included), `make
  contract-check` and `make docs-check`: passed, 0 issues, ok, ok. 34
  migrations are applied to `montra_dev` (000001–000035, no 000033); the
  live data-dictionary comparison was not re-run after migration 000030;
- web Vitest (156 files, 1,437 tests), type checks, lint, Prettier,
  `check:api`, `check:i18n`, build and `check:bundle` (407 files, no
  secrets): passed. Playwright full run: 125 of 126; the failing phone
  dark-theme axe test passed after the spec was hardened (21/21), not yet
  inside a full run;
- mobile format, generated-code and import checks, analyze, `flutter
  test` (2,228), debug build and the emulator journey (2 of 2): passed.

Round-10 refresh (2026-11-17), recorded by the main session after the
last code change (details in the IMPLEMENTATION_STATUS.md test log):

- backend `gofmt`, `go build ./...`, `go vet ./...`, golangci-lint (0
  issues), `make contract-check`, `make docs-check` and `go test -p 1
  -count=1 -timeout 60m ./tests/... ./internal/...` (exit 0, 49
  packages): passed. 39 migrations are applied to `montra_dev`
  (000001–000041, no 000033 or 000037; counted while writing this); the
  live data-dictionary comparison was not re-run after migration 000030;
- web tsc, ESLint, Prettier, `check:api`, `check:i18n`, Vitest (165
  files, 1,500 tests; two load-only failures fixed and re-run), build and
  `check:bundle` (420 files, no secrets): passed. Playwright: e2e-only
  problems from the first full run fixed (C-80); Playwright full run after the fixes: 145 passed, 0 failed, 2 skipped (passkeys.spec.ts on phone and tablet, by design), 16.9 min;
- mobile format, generated-code and import checks, analyze and `flutter
  test` (2,343): passed; the Android emulator journey passed;
- checked for this report: the no-paywall grep (passes; the landing copy saying there is no paywall is exempt; see "No paid features") and
  the contract search (0 entitlement terms); `montra.schema_migrations`
  in `montra_dev` (39 rows);
- not verified: iOS, push to a real phone, the contacts permission on a
  real device and the browser Contact Picker, ZAP and both CI workflows on
  GitHub, live Google, FCM/APNs, SMTP, VAPID and Appwrite.

Wave 2 refresh (2026-11-18), recorded by the main session after the last
code change (details in the IMPLEMENTATION_STATUS.md test log):

- backend `gofmt`, `go build ./...`, `go vet ./...`, golangci-lint (0
  issues), `make contract-check`, `make docs-check` and `go test -p 1
  -count=1 ./tests/... ./internal/...` (exit 0): passed, after two stale
  tests and one chance failure were fixed (C-82). 48 migrations are
  applied to `montra_dev` (000001–000050, no 000033 or 000037; 48 rows in
  `montra.schema_migrations`, counted while writing this); the live
  data-dictionary comparison was not re-run after migration 000030;
- web tsc, ESLint, Prettier, `check:api`, `check:i18n` (68 namespaces, 161
  routes), Vitest (225 files, 1,728 tests), build and `check:bundle` (570
  files, no secrets): passed. Playwright: the first full run found the
  phone menu bug C-81 (fixed); the final full run after the fix had 171
  passed, 1 failed and 2 skipped (`passkeys.spec.ts` on phone and tablet,
  by design) in 17.7 min, with every Wave 2 spec passing on all three
  projects; the failure was a flaky toast assertion in
  `planning-journey.spec.ts` on phone (3/3 alone);
- mobile format, generated-code and import checks, analyze, `flutter
  test` (3,201) and the debug build: passed; the Android emulator journey
  passed on a rerun;
- checked for this report: the no-paywall command (passes) and the
  contract search (no paid-feature terms; see "No paid features");
  `montra.schema_migrations` in `montra_dev` (48 rows). After this
  documentation pass `make docs-check` fails until the eight new
  requirement prefixes are mapped in the knowledge-graph generator's
  `DOMAINS` (a script change outside this pass);
- not verified: iOS (and an iOS share extension, which does not exist),
  real-device push, the contacts permission, camera and share sheet, the
  Hindi strings with a native speaker, Money Map automatic release, revoke
  after release and deny in a browser, the Price Book receipt flow in a
  browser, ZAP and both CI workflows on GitHub, and every live provider.

Wave 3 refresh (2026-11-20), recorded by the main session after the last
code change (details in the IMPLEMENTATION_STATUS.md test log):

- backend `gofmt` clean, golangci-lint 0 issues, `make contract-check` up
  to date, `make docs-check` ok, `go test -p 1 -count=1 ./tests/...
  ./internal/...` exit 0 (72 packages ok); govulncheck "No vulnerabilities
  found". 65 migrations are applied to `montra_dev`, 0 pending (65 files,
  65 rows in `montra.schema_migrations`, latest `20261119000076`, counted
  while writing this); the live data-dictionary comparison was not re-run
  after migration 000030;
- web tsc, ESLint, Prettier, `check:api`, `check:i18n` (76 namespaces, 193
  routes), Vitest (292 files, 2,171 tests), build and `check:bundle` (663
  files, no secrets): passed. Playwright full run: 272 passed, 2 failed, 2
  skipped (by design), 26.1 min; the two failures were one test-only
  locator in `money-journeys.spec.ts`, fixed and re-run 18/18 (C-103);
- mobile format, generated-code and import checks (665 files), analyze,
  `flutter test` (4,084 passed, 0 failed) and the debug build: passed; the
  Android emulator journey passed;
- checked for this report: the no-paywall command (passes) and the
  contract search (no paid-feature terms; see "No paid features");
  `montra.schema_migrations` (65 rows); the Tax Saver limits tables (both
  `pending_review`); the 200 % sweep's page list (102 paths);
- not verified: iOS (no iOS share extension), real-device push, contacts,
  camera and share sheet, the Hindi strings with a native speaker,
  staff-only pages at 200 %, pages outside the sweep, ZAP and both CI
  workflows on GitHub, every live provider, and the Tax Saver limits.
