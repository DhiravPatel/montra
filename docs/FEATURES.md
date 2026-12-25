# Montra — Features and How They Work

Last checked against the code: 2026-11-13.

Montra is a free, privacy-first personal finance and shared-money app. A
person records accounts and transactions by hand, from statement files or
from receipts; plans with budgets, bills, recurring payments,
subscriptions and goals; reads analytics, reports and rule-based
insights; and shares money with friends, groups and households. It also
has communities and savings challenges. There are three clients of one
backend: a React web portal, a Flutter app for Android and iOS, and a Go
API with a Go worker in front of PostgreSQL.

This document describes every implemented feature end to end: what it
does for a person, how a request moves from the screen through the API to
the database and the background jobs, and which rules protect it. It is
written for engineers and product people who are new to the project and
for reviewers. It describes only what exists in the code today. Where
other documents disagree with the code, the code was followed and the
difference is listed in [Notes for maintainers](#8-notes-for-maintainers).

**Product principles** (spec §0, §17), and where they show up in the code:

| Principle | What it means in practice |
|---|---|
| Free for everyone, no paywalls | There are no plans, billing, premium flags or upgrade prompts. CI has a `no-paywall` job that rejects paid-tier code paths. Limits exist only for fair use and are the same for everyone (`GET /limits`). |
| Private by default | Financial records are visible only to their owner. Sharing is always explicit (household accounts, group expenses, budget and goal collaborators). The API checks ownership and PostgreSQL row-level security (RLS) enforces it again. |
| No bank linking required | Every feature works with manual entry, statement imports and receipts. Montra never asks for bank passwords, UPI PINs, OTPs or CVVs, never reads SMS and never initiates payments. |
| Exact money | Amounts are stored as integer minor units with an ISO 4217 currency. The API accepts and returns decimal strings, never floats. Currencies are never added together silently. |
| AI is advisory and off by default | The AI backend exists but is disabled unless the owner configures a provider and the person consents. By owner decision, no AI screen is built on either client. |
| Honest about what is not connected | Integrations show `unavailable` or `not_configured` with a reason. Receipts are entered by hand unless a reader is configured. Web push says when the server cannot send. Nothing shows sample or placeholder data. |

## Contents

1. [System overview](#1-system-overview)
2. [Cross-cutting conventions](#2-cross-cutting-conventions)
   - [2.1 Sessions and two-step verification](#21-sessions-and-two-step-verification)
   - [2.2 Authorization and row-level security](#22-authorization-and-row-level-security)
   - [2.3 Errors and coded responses](#23-errors-and-coded-responses)
   - [2.4 Idempotency keys](#24-idempotency-keys)
   - [2.5 Partial updates and versions](#25-partial-updates-and-versions)
   - [2.6 Lifecycle actions](#26-lifecycle-actions)
   - [2.7 Cursor paging](#27-cursor-paging)
   - [2.8 Rate limits and fair-use caps](#28-rate-limits-and-fair-use-caps)
   - [2.9 Money, currencies and exchange rates](#29-money-currencies-and-exchange-rates)
   - [2.10 Files and storage](#210-files-and-storage)
   - [2.11 Audit log](#211-audit-log)
   - [2.12 Background jobs and the outbox](#212-background-jobs-and-the-outbox)
   - [2.13 Languages](#213-languages)
   - [2.14 Accessibility](#214-accessibility)
   - [2.15 Notifications and email](#215-notifications-and-email)
3. [Feature areas](#3-feature-areas)
   - [3.1 Sign-in and account security](#31-sign-in-and-account-security)
   - [3.2 Onboarding](#32-onboarding)
   - [3.3 Dashboard](#33-dashboard)
   - [3.4 Accounts, balances and payment methods](#34-accounts-balances-and-payment-methods)
   - [3.5 Transactions](#35-transactions)
   - [3.6 Categories, merchants, tags and rules](#36-categories-merchants-tags-and-rules)
   - [3.7 Budgets and alerts](#37-budgets-and-alerts)
   - [3.8 Recurring rules, bills and the calendar](#38-recurring-rules-bills-and-the-calendar)
   - [3.9 Subscriptions and detection](#39-subscriptions-and-detection)
   - [3.10 Receipts](#310-receipts)
   - [3.11 Statement imports and reconciliation](#311-statement-imports-and-reconciliation)
   - [3.12 Analytics, reports and exports](#312-analytics-reports-and-exports)
   - [3.13 AI assistant (deferred)](#313-ai-assistant-deferred)
   - [3.14 Insights](#314-insights)
   - [3.15 Goals](#315-goals)
   - [3.16 Friends and social](#316-friends-and-social)
   - [3.17 Groups](#317-groups)
   - [3.18 Group money](#318-group-money)
   - [3.19 Communities, posts and comments](#319-communities-posts-and-comments)
   - [3.20 Challenges](#320-challenges)
   - [3.21 Moderation and appeals](#321-moderation-and-appeals)
   - [3.22 Notifications](#322-notifications)
   - [3.23 Integrations](#323-integrations)
   - [3.24 Exchange rates and multi-currency](#324-exchange-rates-and-multi-currency)
   - [3.25 Search](#325-search)
   - [3.26 Profile and preferences](#326-profile-and-preferences)
   - [3.27 Help and support](#327-help-and-support)
   - [3.28 Privacy: consents, export, deletion and deactivation](#328-privacy-consents-export-deletion-and-deactivation)
   - [3.29 Fair-use limits](#329-fair-use-limits)
   - [3.30 Admin and staff tools](#330-admin-and-staff-tools)
   - [3.31 Product analytics](#331-product-analytics)
   - [3.33 Lend & Borrow](#333-lend--borrow)
   - [3.34 Think Twice: cooling-off wishlist](#334-think-twice-cooling-off-wishlist)
   - [3.35 Cash Drawer: count cash, resolve the gap, envelopes](#335-cash-drawer-count-cash-resolve-the-gap-envelopes)
   - [3.36 Kitty: group pool](#336-kitty-group-pool)
   - [3.37 Shagun & Gift Register](#337-shagun--gift-register)
   - [3.38 Things I Own: warranty, service and cost of ownership](#338-things-i-own-warranty-service-and-cost-of-ownership)
   - [3.39 My Price Book: prices paid and personal inflation](#339-my-price-book-prices-paid-and-personal-inflation)
   - [3.40 Money Map & Trusted Contact](#340-money-map--trusted-contact)
   - [3.41 Automation Rules](#341-automation-rules)
   - [3.42 Loans & EMI Planner](#342-loans--emi-planner)
   - [3.43 Reimbursement Claims: work expenses claimed back](#343-reimbursement-claims-work-expenses-claimed-back)
   - [3.44 Credit Card Manager](#344-credit-card-manager)
   - [3.45 Investments & Net Worth](#345-investments--net-worth)
   - [3.46 Import from Splitwise](#346-import-from-splitwise)
   - [3.47 Tax Saver Tracker (India)](#347-tax-saver-tracker-india)
   - [3.48 Year in Review](#348-year-in-review)
   - [3.49 Cash-flow Forecast & Safe to Spend](#349-cash-flow-forecast--safe-to-spend)
   - [3.50 Insurance Tracker](#350-insurance-tracker)
   - [3.51 Quick Add](#351-quick-add)
   - [3.52 Shopping Lists](#352-shopping-lists)
   - [3.53 Money Health Check](#353-money-health-check)
   - [3.54 Weekly Review](#354-weekly-review)
4. [Quality and operations](#4-quality-and-operations)
5. [What needs the owner](#5-what-needs-the-owner)
6. [Glossary](#6-glossary)
7. [Related documents](#7-related-documents)
8. [Notes for maintainers](#8-notes-for-maintainers)

Feature areas follow the order of the spec's feature catalogue (§4.1 to
§4.21), followed by the platform areas (privacy, fair use, staff tools).

---

## 1. System overview

### Monorepo layout

| Path | What lives there |
|---|---|
| `backend/` | Go module `montra/backend`. `cmd/api` (HTTP API), `cmd/worker` (jobs, outbox relay, scheduler), `cmd/migrate` (forward-only migrations), `cmd/openapi` (contract export and drift check), `cmd/loadtest`. |
| `backend/internal/<module>` | One package per feature (`auth`, `users`, `finance`, `budgets`, `recurring`, `subscriptions`, `goals`, `receipts`, `imports`, `reconciliation`, `analytics`, `reports`, `fx`, `insights`, `ai`, `social`, `groups`, `communities`, `moderation`, `challenges`, `notifications`, `integrations`, `search`, `support`, `privacy`, `productanalytics`, `fairuse`, `admin`, `files`). Each holds its service, SQL and Huma route registration (`http.go`). |
| `backend/internal/domain` | Pure logic with no HTTP or SQL: `money`, `split`, `settlement`, `ledger`, `period`, `recurrence`, `budgetcalc`, `subdetect`, `statement`, `reconcile`, `textsafe`, among others. |
| `backend/internal/platform` | Config, logging, error envelope (`apperr`), HTTP middleware (`httpx`), database helpers and RLS identity, jobs, outbox, rate limiting, fair-use caps, idempotency, audit, crypto, storage, email, observability. |
| `backend/internal/app/app.go` | Wiring: builds every service, mounts the routes (`RegisterRoutes`), registers job handlers (`RegisterJobs`) and lists the periodic jobs (`Periodic`). |
| `supabase/migrations` | 28 SQL migrations, the only source of schema. They create 113 tables in schema `montra`, all with RLS. |
| `contracts/openapi/montra.v1.json` | The OpenAPI contract, generated from the Go handlers and drift-checked in CI: 330 paths and 420 operations. |
| `web/` | React 19 + TypeScript (Vite). Routing with React Router, data with TanStack Query and `openapi-fetch`, forms with React Hook Form and Zod. Features live in `web/src/features/<area>`; routes in `web/src/shared/config/paths.ts` and `web/src/app/router/routes.tsx`. |
| `mobile/` | Flutter (Android and iOS). Dio for HTTP, Riverpod for state, go_router for navigation, `flutter_secure_storage` for the refresh token. Features live in `mobile/lib/features/<area>`; routes in `mobile/lib/app/router`. |
| `storage/appwrite/` | Bucket definitions and permission conventions for hosted file storage. |
| `infra/`, `scripts/`, `.github/workflows/` | Container and deployment templates (no secrets), database bootstrap and e2e scripts, CI. |

### Request flow

```mermaid
flowchart LR
  W[Web portal<br/>cookies + CSRF] -->|HTTPS /api/v1| API
  M[Flutter app<br/>bearer token] -->|HTTPS /api/v1| API
  subgraph Go
    API[API process<br/>role montra_app]
    WK[Worker process<br/>role montra_worker<br/>jobs, outbox relay, scheduler]
  end
  API -->|set montra.user_id per transaction| DB[(PostgreSQL<br/>schema montra, RLS)]
  WK --> DB
  API --> ST[(File storage<br/>Appwrite hosted,<br/>local disk in dev)]
  WK --> ST
  WK --> EM[Email: SMTP or dev mailbox]
  WK --> PU[Web Push / FCM]
  WK -.optional.-> FX[ECB rates]
  WK -.off by default.-> AI[AI provider]
  MIG[cmd/migrate<br/>role montra_owner] --> DB
```

1. A client calls `/api/v1/...`. Clients send `X-Montra-Client` (`web`,
   `android` or `ios`) and `X-Client-Version`; every response carries
   `X-Request-ID`.
2. Middleware in the API assigns the request ID, applies security headers,
   CORS, a body limit and a timeout, resolves the session (cookie or
   bearer token), checks CSRF for cookie sessions and applies the rate
   limit (`backend/internal/app/app.go`, `NewRouter`).
3. The Huma operation validates the request against its schema, and the
   feature service checks authorization explicitly (owner, group role,
   community role, platform role).
4. The service runs its SQL inside `database.WithUserTx`, which sets
   `montra.user_id` for that transaction only. RLS policies on every
   table use it, so a missed check fails closed.
5. In the same transaction the service writes audit rows and, where other
   work must follow, an outbox event. The response is
   `{"data": …, "meta": {"request_id", "timestamp", "next_cursor?"}}`.
6. The worker relays outbox events into durable jobs and runs them
   (budget evaluation, notifications, group sync, and so on). It also
   runs the scheduler for periodic jobs.

### Database roles

| Role | Used by | Access |
|---|---|---|
| `montra_app` | the API | Subject to RLS on every table. Sees rows through policies keyed on `montra.current_user_id()`. Cannot update or delete append-only tables. |
| `montra_worker` | the worker | `worker_all` policies for system work across users. No DDL. Append-only tables stay append-only except for retention and account deletion. |
| `montra_owner` | `cmd/migrate` only | Owns the schema. Never used at runtime. |

Cross-user reads (for example another person's name in a group) never
widen table policies. They go through `SECURITY DEFINER` helpers that
require an identity, return a minimal profile (display name, username,
avatar) and honour blocks both ways. See `docs/RLS_POLICY_MATRIX.md`.

### Worker, outbox and scheduler

The worker (`cmd/worker`) runs three loops: the job worker, the outbox
relay and the scheduler. Jobs live in PostgreSQL and are claimed with
`FOR UPDATE SKIP LOCKED`. The scheduler elects one leader with a
PostgreSQL advisory lock and enqueues periodic jobs with time-bucketed
dedupe keys. Details are in [2.12](#212-background-jobs-and-the-outbox).

### Storage

Bytes live in file storage; the database keeps only metadata (`files`).
Hosted environments use Appwrite with five private buckets
(`private-user-docs`, `group-docs`, `public-media`, `temp-processing`,
`exports`). Development uses the `local_disk` adapter under `.data/`.
Clients never talk to storage directly. See [2.10](#210-files-and-storage).

### Environments

| Environment | API and worker | Database | Storage and email |
|---|---|---|---|
| Development (local) | `make api`, `make worker` on `:8080` | Local PostgreSQL, database `montra_dev` | `local_disk` and the `dev_mailbox` adapter (emails written as `.eml` files) |
| Test | `go test`; e2e uses `scripts/ci/e2e-stack.sh` | `montra_test` (the harness refuses any name not ending in `_test`) | Local disk, dev mailbox, AI disabled, manual FX |
| Staging and production | One container image (`backend/Dockerfile`), two always-on processes (`api`, `worker`) | Supabase PostgreSQL | Appwrite, SMTP, optional VAPID/FCM, optional ECB, optional AI |

`APP_ENV=production` refuses development adapters, insecure cookies,
`*` CORS and the development email-verification bypass. The web portal is
a static build for Vercel; mobile apps go through the stores. Nothing in
this repository deploys automatically (`docs/DEPLOYMENT.md`).

---

## 2. Cross-cutting conventions

These rules apply to every feature. Feature sections refer back to them
instead of repeating them.

### 2.1 Sessions and two-step verification

- **Web** uses HttpOnly, `Secure`, `SameSite=Lax` cookies. Every unsafe
  request (POST, PUT, PATCH, DELETE) must send `X-CSRF-Token`, taken from
  `csrf_token` in auth responses or the readable `montra_csrf` cookie
  (double-submit). A missing or wrong token answers 403 `CSRF_FAILED`.
- **Mobile** receives tokens in the response body. The access token stays
  in memory; the refresh token is kept in the Keychain or Keystore
  (`mobile/lib/core/auth/credential_store.dart`). Requests send
  `Authorization: Bearer`.
- **Tokens:** access tokens are 256-bit opaque values with a 15-minute
  life, stored only as SHA-256 hashes. Refresh tokens rotate on every
  use (`POST /auth/refresh`); reusing an old one revokes the session and
  records a security event.
- **Refresh rule for clients:** only `UNAUTHENTICATED` triggers one shared
  refresh and one retry. `MFA_REQUIRED`, `MFA_*` and `REAUTH_REQUIRED`
  share HTTP 401 but never trigger a refresh.
- **Two-step verification:** TOTP (RFC 6238, 6 digits, 30 s) with the
  secret encrypted using AES-256-GCM, plus 10 single-use recovery codes
  stored hashed. When it is on, `POST /auth/login` answers
  `status: mfa_required` with an `mfa_token`, and the client completes
  sign-in with `POST /auth/mfa/verify` (code or recovery code).
- **Re-authentication:** the sensitive actions (starting or disabling
  two-step verification, new recovery codes, data export, account
  deletion and deactivation) need a recent
  `POST /auth/reauthenticate` (password plus code when two-step is on).
  The window is 10 minutes by default (`AUTH_REAUTH_WINDOW`); a fresh
  sign-in counts.

### 2.2 Authorization and row-level security

- Every handler takes the user from the session. Owner IDs sent by a
  client are ignored.
- Services check ownership and roles explicitly. RLS is defence in depth.
- Anything a caller may not see answers 404 `NOT_FOUND`, never 403, so
  the existence of other people's records is not disclosed. This applies
  to non-members of groups and invite-only communities too.
- Group membership never grants access to anyone's personal records.
  Personal transactions linked to group activity are visible only to
  their owner.
- Rows addressed to another user (notifications and deliveries) are
  written only by the worker. The API role's RLS on `notifications` is
  owner-only, so a request cannot place a notification in someone else's
  inbox.
- Support and admin roles have no default access to private financial
  data. The full operation-by-operation matrix is
  `docs/AUTHORIZATION_MATRIX.md`.

### 2.3 Errors and coded responses

Errors use one envelope:

```json
{"error": {"code": "VALIDATION_ERROR", "message": "…", "details": [{"field": "body.amount", "code": "too_long", "message": "…", "params": {}}], "request_id": "…"}}
```

- `code` is a closed enum in the contract (`ErrorObject.code`), for
  example `VALIDATION_ERROR` (422), `NOT_FOUND` (404), `CONFLICT` (409),
  `VERSION_CONFLICT` (409), `DUPLICATE` (409), `GONE` (410),
  `DOMAIN_RULE_VIOLATION` (422), `RATE_LIMITED` (429),
  `CONSENT_REQUIRED` (403), `FEATURE_NOT_CONFIGURED` (503).
- Business rules answer 422 `DOMAIN_RULE_VIOLATION` with a stable
  `details[0].code` (106 codes, such as `refund_exceeds_remaining`) and
  `params` where values matter. State conflicts answer 409 `CONFLICT`
  with a detail code (41 codes, such as `settlement_voided`). Both tables
  are generated into `docs/API.md` and checked in CI.
- Clients branch on codes, never on message text. Both clients localize
  by code and fall back to the English message.
- The access log records the error code, the first detail code and its
  field for every error response, never the message or values
  (`backend/internal/platform/httpx/middleware.go`).

### 2.4 Idempotency keys

Creates that a retry could duplicate require an `Idempotency-Key` header
(8 to 128 characters, generated by the client). The contract marks each
one. They include accounts, transactions, transfers, refunds,
duplicates, balance adjustments, bills, recurring rules, group expenses
and settlements, receipts, statement imports, and payment-style actions
(bill mark-paid, recurring occurrence actions, subscription payments,
goal contributions, import confirm, receipt to transaction).

- Same key and same body: the original result, with
  `Idempotent-Replayed: true`.
- Same key, different body: 409 `IDEMPOTENCY_CONFLICT`.
- Same key while the first request is still running: 409
  `IDEMPOTENCY_IN_PROGRESS`.

Keys and responses are stored in `idempotency_keys` for 24 hours. Both
clients reuse the key when they retry the same submission
(`web/src/shared/api/idempotency.ts`,
`mobile/lib/core/api/idempotency.dart`). Natural unique keys back this up, for
example one recurring occurrence per rule and date.

### 2.5 Partial updates and versions

- Editable records carry `version`: accounts, payment methods,
  categories, category rules, tags, merchants, transactions, budgets,
  bills, recurring rules, subscriptions, goals, groups, communities,
  challenges, report schedules and receipts among them. An update must
  send the version it read; a stale one answers 409 `VERSION_CONFLICT`
  and the client reloads and reapplies.
- `PATCH` changes only the fields sent. A list replaces the whole list
  (`[]` empties it). Text is cleared with `""`. Other optional fields
  (references, numbers) are cleared by naming them in `clear`, for
  example `"clear": ["payment_account_id"]`. Sending a value and clearing
  the same field is rejected.
- Both clients send only changed fields (web form diffing;
  `mobile/lib/core/api/partial_patch.dart`).

### 2.6 Lifecycle actions

Status changes are explicit actions rather than field edits: for
example `POST /bills/{id}/pause`, `resume`, `archive`, `restore`; budget
`pause`, `resume`, `restore` (with `DELETE /budgets/{id}` archiving);
subscription `cancellation-started`, `cancelled`, `reactivate`; goal
`achieve`, `cancel`, `pause`, `resume`. An action that does not apply to
the current status answers 422 `DOMAIN_RULE_VIOLATION` with code
`invalid_status_transition` and params `from` and `to`. Records with
history are archived or voided rather than deleted.

### 2.7 Cursor paging

Long lists return `meta.next_cursor` (and `meta.has_more`); the client
passes it back as `cursor`. `limit` is usually at most 200. Cursors are
signed with the URL signing key, so they cannot be forged. Where a list
has several sorts (the community feed), a cursor from one sort is
rejected for another. Lists that were once
unpaged keep their old first page when no cursor is sent.

### 2.8 Rate limits and fair-use caps

- **Rate limits** are token buckets per user (or per IP when signed out)
  in the API process (`backend/internal/platform/ratelimit`):

  | Policy | Approximate rate | Burst |
  |---|---|---|
  | `default` | 600 per minute | 60 |
  | `auth` | 10 per minute | 10 |
  | `write` | 240 per minute | 40 |
  | `upload` | 20 per minute | 10 |
  | `ai` | 20 per minute | 10 |
  | `export` | 2 per minute | 5 |
  | `social` | 30 per minute | 15 |

  A limited request answers 429 `RATE_LIMITED` with `Retry-After`.
  Repeated failed sign-ins answer 429 `LOGIN_THROTTLED`; those counters
  are stored in PostgreSQL so they hold across instances.
- **Fair-use caps** are the same for everyone and listed in
  `GET /limits` (see [3.29](#329-fair-use-limits)): open records (500
  recurring rules, 200 bills, 500 subscriptions, 200 goals; beyond them
  `record_limit_reached`), daily caps on community actions and support
  requests (429 with detail code `daily_cap`), a storage allowance
  (`storage_quota_exceeded`) and import size limits. They are never paid
  tiers.

### 2.9 Money, currencies and exchange rates

- Stored as `amount_minor bigint` plus an ISO 4217 `currency` that
  references `currencies` (exponent 0 to 4). Sums are integer sums.
- Requests send exact decimal strings in the currency's precision
  (`"1234.50"`). Responses return
  `{"amount_minor": 123450, "amount": "1234.50", "currency": "INR"}`.
  Parsing is exact and fuzz-tested (`internal/domain/money`).
- Percentages are basis points (`percent_bp`, 10000 = 100 %).
- `GET /currencies` lists codes with their exponent. Retired currencies
  stay valid for history but have `selectable: false` and are refused for
  new accounts, budgets, goals, subscriptions, recurring rules and
  preferences.
- Totals in different currencies are never added together. Where a
  combined figure is shown, it is converted with a disclosed rate and
  policy (see [3.24](#324-exchange-rates-and-multi-currency)).
- Foreign amounts keep `original_amount`, `original_currency`, `fx_rate`,
  `fx_rate_source` and `fx_rate_at`.
- Dates are `YYYY-MM-DD` in the user's (or the record's) IANA time zone;
  instants are RFC 3339 UTC. Periods are computed in that time zone
  (`internal/domain/period`).

### 2.10 Files and storage

All uploads (receipts, attachments, avatars, statements, bill documents,
invoices, goal and group attachments) use one flow:

1. `POST /files/upload-intent` with a `purpose` (`receipt`,
   `bill_document`, `transaction_attachment`, `goal_attachment`,
   `subscription_invoice`, `statement_import`, `avatar`,
   `group_attachment`, `trip_document`, `community_media`), name, size
   and checksum. The API
   checks the purpose's allow-list, the size limit and the person's
   storage allowance, and returns a single-use upload URL.
2. `PUT /files/{fileId}/content` with `X-Upload-Token` and
   `X-Upload-Checksum`. The API sniffs the content type from magic bytes,
   checks the extension and checksum, and writes through the storage
   adapter under a randomized name.
3. `POST /files/{fileId}/complete` finalizes the file (`ready`).
4. Reading: `GET /files/{fileId}/access` re-checks authorization and
   returns a short-lived signed URL (about 5 minutes);
   `GET /files/{fileId}/content` streams it with
   `Content-Disposition: attachment` and `nosniff`.
5. Image previews: when an image (JPEG, PNG or WebP) for a receipt,
   attachment, group or trip document, community post or avatar becomes
   `ready` (after the scan gate), the `files.preview` job renders two
   metadata-free variants, `thumb` (longest edge 256 px) and `preview`
   (1024 px), stored under their own keys and recorded in
   `file_variants`. `GET /files/{fileId}/access?variant=thumb|preview`
   links to them (`/files/{fileId}/variants/{variant}`) under the same
   authorization and scan gate; while a variant is not rendered, or the
   file never gets one, the link serves the original and `note` says why
   (`variant_pending`, `variant_unavailable`). Variants count towards the
   storage allowance, go with the file when it is deleted, and are not
   part of the data export (they are derivable). The clients show them
   wherever an image is small: receipt pages and avatars on the web and
   mobile, community grids and lightboxes.
6. `DELETE /files/{fileId}` queues `files.delete`, which also removes
   the variants. The hourly `files.cleanup` removes abandoned uploads
   after 24 hours.

Defaults: 20 MiB per upload (`STORAGE_MAX_UPLOAD_BYTES`) with smaller
per-purpose limits, and a 2 GiB allowance per person
(`STORAGE_USER_QUOTA_BYTES`). There is no public link to any receipt or
document. There is no virus scanner yet (`scan_status = skipped`).
Client helpers: `web/src/shared/files`, `mobile/lib/core/files`.

### 2.11 Audit log

- `audit_events` records important writes (who, what entity, which
  action) without personal values. `security_events` records sign-ins,
  token reuse, MFA changes, deactivation and similar.
- Transactions also have their own history in `transaction_audit_events`
  (`created`, `updated`, `voided`, `restored`, `refund_added`,
  `reconciled`, `rule_categorized`, `imported`, and more), shown in
  `GET /transactions/{id}/audit`.
- These tables, plus `account_ledger_entries`, `group_activity_events`,
  `group_expense_revisions`, `subscription_events` and `ai_usage`, are
  append-only for the API role.

### 2.12 Background jobs and the outbox

- Domain writes emit `outbox_events` in the same transaction. The relay
  turns them into jobs through registered routes and marks them
  processed (deleted after 7 days).
- Delivery is at least once: leases of 5 minutes, exponential backoff
  with jitter (5 s doubling, capped at 1 h), up to 8 attempts, then
  `dead`. Every handler is idempotent (dedupe keys, unique constraints,
  status checks under row locks).
- `jobs.dedupe_key` is unique, so outbox replays and scheduler restarts
  never enqueue twice. Debounced jobs such as `budgets.evaluate` use
  "coalesce while queued" instead.
- Jobs that act for a user run as that user where reads must be scoped
  (for example reports).
- Periodic jobs (from `Periodic()` in `app.go`):

  | Job | Every | Purpose |
  |---|---|---|
  | `recurring.generate` | 15 min | Create occurrences, auto-post, add shared recurring expenses, mark overdue, send bill and recurring reminders |
  | `privacy.deletion_due` | 15 min | Start account deletions whose grace period ended |
  | `integrations.schedule` | 30 min | Recover abandoned runs, expire consents, start scheduled syncs, re-queue stale webhooks |
  | `subscriptions.renewals` | 1 h | Renewal and trial-end reminders, roll renewal dates |
  | `notifications.digest_scan` | 1 h | Find people whose digest is due at 08:00 local |
  | `reports.schedules` | 1 h | Generate scheduled reports; fail reports whose job ended without a result |
  | `groups.trip_reminders` | 1 h | Trip starting, and trip ended with open balances |
  | `support.notify_staff` | 1 h | Counts-only email to staff about open requests |
  | `platform.retention_cleanup` | 1 h | Delete expired sessions, tokens, finished jobs, old outbox events and more (ADR-021) |
  | `files.cleanup` | 1 h | Remove abandoned uploads and expired temporary files |
  | `analytics.rollup` | 1 h | Recompute the daily analytics rollups of everyone whose transactions changed (also per person after writes, debounced) |
  | `search.index` | 1 h | Backfill stored search documents and follow merchant renames; record the index health |
  | `reconciliation.candidates` | 1 h | Refresh stored reconciliation candidates of accounts whose statement lines, transactions or matches changed (also per account after writes, debounced) |
  | `goals.reminders` | 6 h | Contribution reminders |
  | `fx.refresh` | 6 h | Fetch ECB reference rates when `FX_PROVIDER=ecb` |
  | `subscriptions.detect_all` | 24 h | Fan out `subscriptions.detect` per person |
  | `insights.generate_all` | 24 h | Fan out `insights.generate` per person |

  The full inventory with timeouts and concurrency is in
  `docs/BACKGROUND_JOBS.md`, generated by `TestJobInventory`, which also
  fails if a periodic job has no handler.

### 2.13 Languages

- English and Hindi on both clients. Web strings are in
  `web/src/shared/i18n/locales/en.ts` and `hi.ts`; mobile strings in
  `mobile/lib/app/l10n/arb/app_en.arb` and `app_hi.arb`.
- The API returns stable codes next to English text (error detail codes,
  `note_codes`, insight `message_code`, import and receipt warning codes,
  reason codes) so clients can localize computed explanations.
- Amounts and dates follow the person's `locale`, `number_format`
  (`indian` or `international` grouping) and `date_format` preferences.
- Not every string has a Hindi translation yet (a count of 183 missing web
  strings was recorded in the P13 pass). Legal texts are not localized.

### 2.14 Accessibility

- Both clients apply the account's `reduced_motion`, `high_contrast` and
  `text_scale_percent` (80 to 200 %) preferences app-wide, on top of the
  device settings. Web sets `data-motion`, `data-contrast` and the root
  font size (`web/src/shared/theme/displayPreferences.ts`, applied before
  first paint by `public/theme-init.js`). Mobile adjusts `MediaQuery` and
  the theme (`mobile/lib/core/settings/app_preferences.dart`).
- Light, dark and system themes on both.
- Every feature has loading, empty, error, success and permission-denied
  states (spec §0.9).
- Checked by axe (jest-axe in `web/src/tests/a11y`, and
  `web/e2e/accessibility.spec.ts` for WCAG A/AA in light and dark at three
  widths) and by Flutter `meetsGuideline` checks on 11 screens. No
  screen-reader review has been done yet.

### 2.15 Notifications and email

- Every notification is first stored in-app (`notifications`, deduplicated
  per user by `dedupe_key`), then one `notification_deliveries` row and
  one `notifications.deliver` job per external channel.
- Channels: `in_app`, `email`, `web_push`, `push` (FCM). Categories:
  `budget`, `bill`, `subscription`, `recurring`, `goal`, `group`,
  `settlement`, `trip`, `community`, `challenge`, `security`, `import`,
  `receipt`, `export`, `account`, `insight`, `system`, `social`.
  `security` and `account` cannot be turned off.
- Titles and bodies are safe summaries with no amounts, merchants or
  descriptions. Every API test checks this
  (`internal/testutil/apitest`).
- Deep links are web paths carrying IDs only, such as
  `/planning/bills/{id}` or `/groups/{id}/settlements/{settlementId}`.
  Mobile uses the same paths.
- Quiet hours delay external deliveries; email digests batch
  non-urgent email. Details in [3.22](#322-notifications).
- Account emails (verification, password reset, security alerts,
  account-exists) are sent by `auth.send_*` jobs; locally they are written
  to the dev mailbox.

---
## 3. Feature areas

Each area uses the same sub-headings. "Web" and "Mobile" name the routes
and the main files; "Data" names the main tables. Conventions from
section 2 apply everywhere and are not repeated.

### 3.1 Sign-in and account security

#### What a person can do

Create an account with email and password, verify the email, sign in and
out, reset a forgotten password, change the password, turn on two-step
verification with an authenticator app and recovery codes, see active
sessions and sign out one session or all of them. Sign in with a passkey
(face, fingerprint or device PIN) and manage passkeys; continue with
Google when the deployment has Google credentials, and link or unlink
Google from Security.

#### How it works end to end

1. **Sign-up.** The sign-up form posts `POST /auth/register` with email,
   password, display name, country, currency, time zone, locale,
   `accept_terms`, `confirm_adult` and the current terms and privacy
   versions (from `GET /legal`). The API always answers 202, whether or
   not the email exists, so the form cannot be used to discover accounts.
   A new user gets `users`, `user_credentials` (Argon2id hash),
   `profiles`, `user_preferences`, the required consents and the starter
   categories; the `auth.send_verification` job emails a link. An email
   that is already registered gets an "account exists" email instead
   (`auth.send_account_exists`).
2. **Verification.** The link opens `/verify-email` with a token, which the
   page posts to `POST /auth/email/verify`. Tokens are 256-bit, hashed,
   single use and expire after 24 hours. `POST /auth/email/resend` sends a
   new one. Sign-in before verification answers 403
   `EMAIL_NOT_VERIFIED`.
3. **Sign-in.** `POST /auth/login` checks the throttle counters (per email
   hash and per IP), verifies the password and creates a `user_sessions`
   row. Web receives cookies plus a `csrf_token`; mobile receives
   `access_token` and `refresh_token`. If two-step verification is on,
   the answer is `status: mfa_required` with an `mfa_token`, and the
   client finishes with `POST /auth/mfa/verify`.
4. **Staying signed in.** `GET /auth/session` returns the account summary.
   `POST /auth/refresh` rotates the tokens (empty body for web cookies;
   `refresh_token` for mobile).
5. **Password reset.** `POST /auth/password/forgot` always answers the
   same way and emails a 1-hour link (`auth.send_password_reset`).
   `POST /auth/password/reset` sets the new password and revokes every
   session.
6. **Security settings.** `POST /me/password` changes the password and
   signs out other sessions. Two-step verification:
   `POST /me/mfa/totp/setup` (returns `otpauth_uri` and secret; web shows
   a QR code), `POST /me/mfa/totp/activate` with the first code (returns
   recovery codes), `POST /me/mfa/recovery-codes` and
   `POST /me/mfa/totp/disable`. Sessions: `GET /me/sessions`,
   `DELETE /me/sessions/{sessionId}`, `POST /auth/logout`,
   `POST /auth/logout-all`.
7. **Passkeys.** Security → Passkeys → Add asks for recent
   re-authentication, `POST /me/passkeys/registration-options`, the
   browser's passkey prompt and `POST /me/passkeys` with a nickname. The
   sign-in page offers "Sign in with a passkey" (and the passkeys in the
   email field's autofill where the browser supports conditional UI):
   `POST /auth/passkey/options` then `POST /auth/passkey`; no email and no
   TOTP step are needed. Rename and remove from the same card; the
   re-authentication dialog also accepts a passkey.
8. **Google.** When `GET /auth/providers` reports `google`, sign-in and
   sign-up show "Continue with Google" (`POST /auth/google/start`, then
   Google, then `/auth/google/callback`, which posts
   `POST /auth/google/callback`). A new email signs up from the sign-up page
   (consents ticked first); an existing unlinked account is told to sign in
   with its password and connect Google from Security
   (`POST /me/identities/google/start`). `DELETE /me/identities/google`
   unlinks while a password or passkey remains.
9. Security-relevant events are written to `security_events` and the
   person is emailed about important ones (`auth.send_security_email`);
   an in-app copy goes to the notification centre.

| Endpoint | Purpose |
|---|---|
| `POST /auth/register` | Create an account (always 202) |
| `POST /auth/email/verify`, `POST /auth/email/resend` | Email verification |
| `POST /auth/login`, `POST /auth/mfa/verify` | Sign in, second step |
| `POST /auth/refresh`, `GET /auth/session` | Session upkeep |
| `POST /auth/logout`, `POST /auth/logout-all` | Sign out |
| `POST /auth/password/forgot`, `POST /auth/password/reset` | Password reset |
| `POST /auth/reauthenticate` | Confirm identity before a sensitive action |
| `POST /me/password` | Change password |
| `POST /me/mfa/totp/setup`, `POST /me/mfa/totp/activate`, `POST /me/mfa/totp/disable`, `POST /me/mfa/recovery-codes` | Two-step verification |
| `GET /me/sessions`, `DELETE /me/sessions/{sessionId}` | Sessions and devices |
| `GET /auth/providers` | Optional sign-in methods enabled here |
| `POST /auth/passkey/options`, `POST /auth/passkey` | Sign in (or re-authenticate) with a passkey |
| `POST /me/passkeys/registration-options`, `POST /me/passkeys`, `GET /me/passkeys`, `PATCH /me/passkeys/{id}`, `DELETE /me/passkeys/{id}` | Passkeys |
| `POST /auth/google/start`, `POST /auth/google/callback` | Continue with Google |
| `GET /me/identities`, `POST /me/identities/google/start`, `DELETE /me/identities/{provider}` | Connected accounts |

#### Rules and safeguards

- Passwords: 10 to 128 characters, not a common password, not containing
  the email's local part, at least four distinct characters. Errors name
  the field (`body.password` or `body.new_password`).
- Sign-in errors are generic and never say whether an email exists.
  Failed attempts lead to a progressive delay and a temporary lockout
  (429 `LOGIN_THROTTLED` with `Retry-After`); a locked account answers
  403 `ACCOUNT_LOCKED`.
- The `auth` rate limit applies to sign-in and sign-up endpoints,
  including passkey and Google sign-in; failed passkey assertions count
  against the per-network sign-in throttle.
- Passkey challenges are single use (5 minutes); a passkey whose signature
  counter goes backwards is refused and recorded. Passkey registration and
  removal, and linking or unlinking Google, need recent re-authentication
  and send a security alert; the last way to sign in cannot be removed.
- Google never merges into an existing account by email; the email must be
  verified by Google.
- Two-step setup, disable and new recovery codes need recent
  re-authentication ([2.1](#21-sessions-and-two-step-verification)).
- Push endpoints belong to the session that registered them and are
  deleted when that session ends, so a shared browser never receives the
  previous person's notifications.
- Captcha (`TURNSTILE_SECRET_KEY`) is supported by the API but must stay
  off until the clients ship the widget.

#### Web

`/sign-up`, `/sign-in`, `/verify-email`, `/forgot-password`,
`/reset-password`, `/settings/security`, `/account`. Files:
`web/src/features/auth/pages/*`, `web/src/features/settings/pages/SecuritySettingsPage.tsx`
with `TwoStepCard`, `MfaEnrollment`, `RecoveryCodesPanel`,
`SessionsCard`, `ChangePasswordCard`, `SignOutEverywhereCard`,
`PasskeysCard`, `LinkedAccountsCard`; `/auth/google/callback`
(`GoogleCallbackPage`); `web/src/shared/auth/webauthn.ts` (native WebAuthn,
no library) and `providers.ts`;
`web/src/shared/api/session-recovery.ts` and `csrf.ts` handle refresh and
CSRF.

#### Mobile

`/welcome`, `/sign-up`, `/check-email`, `/sign-in`, `/verify-email`,
`/forgot-password`, `/reset-password`, `/profile/security`,
`/profile/security/sessions`, `/profile/security/password`,
`/profile/security/two-step`, `/profile/security/passkeys` (list, rename,
remove), `/profile/security/linked-accounts`, `/auth/google/callback`
(App Link, or the link pasted from the browser page). Continue with Google
opens the system browser (no `google_sign_in` package). Signing in with a
passkey on mobile waits on the owner's domain: `assetlinks.json` and
`apple-app-site-association` on the web domain plus the Android app origin
in `AUTH_PASSKEY_ORIGINS`. Files: `mobile/lib/features/auth/presentation/*`,
`mobile/lib/features/settings/presentation/security_screen.dart`,
`two_step_screen.dart`, `sessions_screen.dart`, `reauth_sheet.dart`,
`mobile/lib/core/auth/*`. A protected link opened while signed out is
kept as `next` and opened after sign-in (`authRedirect` in
`app_routes.dart`).

#### Data

`users`, `user_credentials`, `user_sessions`,
`user_session_refresh_history`, `auth_tokens`, `mfa_factors`,
`mfa_recovery_codes`, `login_attempts`, `security_events`,
`webauthn_credentials`, `webauthn_challenges`, `user_identities`,
`oauth_states` (migration `20261114000036_passkeys_oauth.sql`).

#### Background work

`auth.send_verification`, `auth.send_password_reset`,
`auth.send_account_exists`, `auth.send_security_email`;
`platform.retention_cleanup` removes login attempts after 2 days, expired
auth tokens after 7 days, expired passkey challenges and Google flow
states after 1 hour and ended sessions after 90 days.

#### Limits and not yet available

Sign in with Apple is not built. Google sign-in is off until the owner
adds Google credentials. Passkey sign-in and registration in the mobile app
wait on the owner's production domain (the app manages passkeys only). Captcha is off. The mobile sign-up form and mobile sign-out are not
covered by widget tests.

### 3.2 Onboarding

#### What a person can do

After the first sign-in, go through a short setup that can be skipped at
every step after the welcome: privacy choices, country, currency and time
zone (plus week and month start), income range, a first goal, first
accounts, which starter categories to keep, and how often to receive
email summaries. Leaving and coming back resumes at the first unanswered
step.

#### How it works end to end

1. After signing in, a user whose `onboarding_completed` is false is sent
   to `/onboarding`. The page reads `GET /me/onboarding`
   (`completed_steps`, `skipped_steps`) to resume.
2. Each step saves its own data with the normal endpoints:
   `PATCH /me/preferences` (country, currency, time zone, week and month
   start, `income_range`, `analytics_opt_in`, `email_digest`),
   `POST /goals` with an `Idempotency-Key` (goal step),
   `POST /accounts` (accounts step) and
   `POST /categories/{id}/archive` for starter categories the person
   unticks (archived, not deleted).
3. After each step the client records progress with
   `POST /me/onboarding`. The server merges steps with what it stored (a
   completed step wins over a skipped one). Finishing sends
   `complete: true`; every unanswered step counts as skipped.
4. The user lands on the dashboard, or on the link they were opening when
   they signed up.

#### Rules and safeguards

- Bank linking is never asked for.
- The analytics opt-in (off by default) is the same setting as the
  `product_analytics` consent; the copy says exactly what is counted
  (see [3.31](#331-product-analytics)). Steps finished before opting in
  are not reported.
- The goal step's idempotency key means a retry after a lost connection
  never creates a second goal.

#### Web

`/onboarding` (focus layout). Files: `web/src/features/onboarding/pages/OnboardingPage.tsx`,
`steps.ts` (step list mapped to the API's step names),
`components/*Step.tsx`.

#### Mobile

`/onboarding`. Files: `mobile/lib/features/onboarding/presentation/onboarding_screen.dart`,
`onboarding_goal_step.dart`,
`mobile/lib/features/onboarding/application/onboarding_controller.dart`.

#### Data

`user_preferences` (onboarding fields), `profiles`, plus whatever the
steps create (`goals`, `financial_accounts`, `categories`).

#### Background work

None.

#### Limits and not yet available

The server step list has separate `country`, `currency` and `timezone`
steps; both clients show them as one region page.

### 3.3 Dashboard

#### What a person can do

See money at a glance on Home: balances, cash flow for a chosen period,
income against spending, a trend, top categories and merchants, recent
activity and how complete the data is, plus planning cards for budget
alerts, budgets, what is coming up, subscription renewals, recurring
commitments, goals and group balances. The person can hide, reorder and
reset the 15 widgets; filters narrow the period-based widgets.

#### How it works end to end

1. Home reads `GET /dashboard/widgets` for the saved layout (widget key,
   position, visibility, settings). New widgets added by the server appear
   at the end, visible.
2. Period widgets come from one call, `GET /dashboard/summary`, with
   `range` or `from`/`to` and optional filters (`account_id`,
   `category_id`, `merchant_id`, `tag`, `currency`, `type`,
   `include_pending`, `display_currency`). It returns balances,
   `cash_flow` and `previous_cash_flow`, `trend`, top categories and
   merchants (ranked per currency), recent transactions, `coverage` and
   `note_codes` (for example `excludes_transfers_adjustments`,
   `refunds_reduce_spending`, `currencies_separate`).
3. Planning widgets come from one call, `GET /dashboard/planning`, which
   is independent of the period filter: up to 5 active budgets (fullest
   first), up to 8 upcoming items (overdue first, then the next 14 days:
   bills, recurring transactions, shared recurring expenses, subscription
   renewals, trial ends and goal target dates), up to 4 goals, up to 5
   group balances, up to 5 active budget alerts, up to 6 renewals and
   trial ends in the next 30 days, and monthly recurring commitments per
   kind and currency. Each list comes with its full count, so a card can
   say "N more".
4. Hidden planning widgets are not requested. Saving the layout calls
   `PATCH /dashboard/widgets` with the full list, or `{"reset": true}`.
5. Cards link to their full screens; widgets that drill down open the
   transactions list with the same filters.

The 15 widget keys, in the API's default order: `balances`, `cash_flow`,
`alerts`, `budgets`, `upcoming`, `renewals`, `income_vs_expense`,
`cash_flow_trend`, `category_breakdown`, `top_merchants`, `recurring`,
`goals`, `group_balances`, `recent_transactions`, `data_coverage`.

| Endpoint | Purpose |
|---|---|
| `GET /dashboard/summary` | Period figures for the summary widgets |
| `GET /dashboard/planning` | All planning cards in one read |
| `GET /dashboard/widgets`, `PATCH /dashboard/widgets` | Layout |

#### Rules and safeguards

- Transfers and balance adjustments never count as income or spending.
  Refunds reduce spending. Currencies are shown separately unless a
  display currency is chosen, in which case the conversion rate and
  policy are disclosed.
- Balances are labelled as tracked, not bank-verified
  (`balances_tracked_not_verified`).
- Group balances show only the caller's own net per group.
- Weekly trend buckets start on the person's `week_start` preference.

#### Web

`/dashboard`. Files: `web/src/features/dashboard/pages/DashboardPage.tsx`,
`registry.ts` (labels and default order),
`widgets/*Widget.tsx` (one per key), `components/WidgetSettingsDialog.tsx`,
`components/DashboardFilters.tsx`, `components/PlanningWidgetCard.tsx`.

#### Mobile

`/home` (Home tab) and `/home/widgets` (layout). Files:
`mobile/lib/features/dashboard/presentation/dashboard_screen.dart`,
`dashboard_widgets.dart`, `planning_cards.dart`,
`widget_settings_screen.dart`, `mobile/lib/features/dashboard/domain/widget_info.dart`.

#### Data

`dashboard_widgets` (layout); figures are computed from `transactions`,
`account_ledger_entries`, `budgets`, `recurring_occurrences`, `bills`,
`subscriptions`, `goals`, group tables and `budget_alerts`.

#### Background work

Figures are computed on read. The only exception is the trend over
windows longer than 62 days, which reads the `analytics_daily` rollups
that the `analytics.rollup` job recomputes from the ledger (never
incremented) when they are current for the person; otherwise, and for
every other filter, the live query runs. The response says which path
answered (`trend_source`: `live` or `rollup`); the figures are identical.

#### Limits and not yet available

The renewals card is a dated list, not a calendar grid (the full calendar
is the planning calendar). The spec's AI summary widget is deferred with
AI.

### 3.4 Accounts, balances and payment methods

#### What a person can do

Add cash, bank, savings, card, wallet, UPI, loan, investment, household
and custom accounts with an opening balance; see balances and their
history; correct a balance with a recorded adjustment; archive, close or
restore an account; share an account read-only with a household group;
and keep a list of payment methods (cash, UPI, cards, bank transfer,
wallet, cheque) to tag transactions with.

#### How it works end to end

1. `POST /accounts` (with `Idempotency-Key`) creates
   `financial_accounts` and, when there is an opening balance, an
   `opening_balance` ledger event. Credit cards and loans are liabilities.
2. A balance is always the opening balance plus the sum of
   `account_ledger_entries`. `GET /accounts` lists own and
   household-shared accounts with balances; `GET /accounts/{id}/balance`
   returns the balance as of a date and an optional daily history;
   `GET /accounts/{id}/transactions` lists the account's history.
3. `PATCH /accounts/{id}` edits name, label, icon, colour, last digits,
   `include_in_overview`, credit limit, statement and due days, order,
   and sharing (`share_with_group_id` or `stop_sharing`).
4. `POST /accounts/{id}/adjustments` (with `Idempotency-Key` and a
   reason) records an `adjustment` transaction so the balance matches
   reality, with an audit trail.
5. Lifecycle: `POST /accounts/{id}/archive`, `POST /accounts/{id}/close`
   (balance must be zero), `POST /accounts/{id}/restore`.
6. Payment methods: `GET /payment-methods`, `POST /payment-methods`,
   `PATCH /payment-methods/{id}` (with `version`),
   `DELETE /payment-methods/{id}` (deletes an unused one, archives a used
   one) and `POST /payment-methods/{id}/restore`.

#### Rules and safeguards

- The account currency cannot change once transactions exist
  (`currency_locked`).
- Closing needs a zero balance (`balance_not_zero`). Adjusting an
  inactive account answers `account_inactive`; an adjustment that would
  change nothing answers `balance_already_matches`.
- Accounts can be shared only with a household group
  (`share_household_only`), and shared accounts are read-only for the
  other members (`owned: false`).
- Only the last 2 to 4 digits of a card or account number are accepted
  (`masked_number`, `masked_hint`). Full card numbers and CVVs are never
  stored.
- System fields set by imports and reconciliation (`last_import_at`,
  `last_reconciled_at`) do not change the account's `version`.

#### Web

`/accounts`, `/accounts/new`, `/accounts/:accountId`,
`/accounts/:accountId/edit`, `/accounts/payment-methods`. Files:
`web/src/features/accounts/pages/*`, `web/src/features/payment-methods/pages/PaymentMethodsPage.tsx`.

#### Mobile

`/accounts`, `/accounts/new`, `/accounts/{id}`, `/accounts/{id}/edit`,
`/accounts/{id}/adjust`, `/payment-methods`, `/payment-methods/new`,
`/payment-methods/{id}/edit` (opened from Profile and Home). Files:
`mobile/lib/features/accounts/presentation/*`,
`mobile/lib/features/payment_methods/presentation/*`.

#### Data

`financial_accounts`, `account_ledger_entries`, `payment_methods`,
`transactions` (opening balance and adjustments).

#### Background work

Account changes do not emit jobs; adjustments emit
`transaction.created`, which re-evaluates budgets.

#### Limits and not yet available

Balances are tracked, never verified by a bank. Account restore is not
covered by client tests, nor is close on mobile.

### 3.5 Transactions

#### What a person can do

Record expenses and income (posted, pending or draft) with category,
merchant, tags, payment method, notes, an optional location note and a
foreign original amount; move money between own accounts with an
optional fee or exchange; record full or partial refunds and
reimbursements; edit, delete (void) and restore; duplicate; change many
at once; attach files; see each transaction's history; and search and
filter the list.

#### How it works end to end

1. **Create.** The form posts `POST /transactions` with an
   `Idempotency-Key`. The service checks that the account is active and
   the caller's own, validates the category kind, resolves
   `merchant_name` to a merchant (creating it or matching an alias),
   creates tags from `tag_names`, and applies enabled category rules whose
   `apply_to` is `manual` or `all` when no category was chosen. In one
   transaction it writes `transactions`, the ledger entry (pending and
   posted only), `transaction_tags`, a `transaction_audit_events` row and
   an outbox `transaction.created` event.
2. **Transfer.** `POST /transactions/transfers` (with `Idempotency-Key`)
   writes a `transfers` row and two linked legs, plus an optional fee
   transaction. A cross-currency transfer needs the received amount.
   `DELETE /transactions/transfers/{id}` voids all legs together;
   `POST /transactions/transfers/{id}/restore` restores them.
   **Convert to transfer** (ADR-051): when two statements carry both
   sides of a transfer as an expense and an income,
   `GET /transactions/transfer-suggestions` explains likely pairs
   (`reason_codes`, `confidence`; same currency and amount, at most 3
   days apart, each transaction in one suggestion) and
   `POST /transactions/transfer-suggestions/dismissals` hides one for
   good. From a transaction, `GET /transactions/{id}/transfer-counterparts`
   lists pairs picked by hand (up to 7 days apart).
   `POST /transactions/transfers/convert` (with `Idempotency-Key` and both
   versions) re-links the two rows as transfer legs: no money moves,
   balances, ledger entries and import links are unchanged, and income
   and spending stop counting them.
   `POST /transactions/transfers/{id}/undo-conversion` restores both
   exactly.
3. **Refunds and reimbursements.** `POST /transactions/{id}/refunds`
   (with `Idempotency-Key`, `type: refund | reimbursement`) creates a
   transaction linked to the original.
4. **Edit.** `PATCH /transactions/{id}` with `version`. When the amount,
   date, account or balance effect changes, the ledger gets a reversing
   entry for the old version and a posting for the new one.
5. **Void and restore.** `DELETE /transactions/{id}` sets
   `status = voided` with reversing ledger entries;
   `POST /transactions/{id}/restore` undoes it.
   `POST /transactions/bulk-delete` voids several with confirmation.
6. **Bulk and duplicate.** `POST /transactions/bulk-update` changes
   category, tags or account for many; `POST /transactions/{id}/duplicate`
   copies one of the person's own expenses or incomes.
7. **Attachments.** Upload a file with purpose `transaction_attachment`
   ([2.10](#210-files-and-storage)), then
   `POST /transactions/{id}/attachments`; list with
   `GET /transactions/{id}/attachments`, remove with
   `DELETE /transactions/{id}/attachments/{fileId}`.
8. **History.** `GET /transactions/{id}/audit` shows who changed what and
   when (actor `user`, `system`, `import`, `recurring`, `integration`).
9. **Search.** `GET /transactions` and `GET /transactions/search` take the
   same filters: range or dates, type, account, category, merchant,
   payment method, tag, currency, amount range, text `q`, source, status,
   reconciliation state, direction, has attachment, uncategorized,
   recurring, include shared, sort, cursor and limit.
10. After commit, the outbox routes `transaction.*`, `transfer.created`
    and `transactions.bulk_updated` events to `budgets.evaluate`.

| Endpoint | Purpose |
|---|---|
| `GET /transactions`, `GET /transactions/search`, `GET /transactions/{id}` | List, search, read |
| `POST /transactions`, `PATCH /transactions/{id}` | Create, edit |
| `DELETE /transactions/{id}`, `POST /transactions/{id}/restore`, `POST /transactions/bulk-delete` | Void and restore |
| `POST /transactions/bulk-update`, `POST /transactions/{id}/duplicate` | Bulk change, duplicate |
| `POST /transactions/{id}/refunds` | Refund or reimbursement |
| `POST /transactions/transfers`, `GET /transactions/transfers/{id}`, `DELETE /transactions/transfers/{id}`, `POST /transactions/transfers/{id}/restore` | Transfers |
| `GET /transactions/transfer-suggestions`, `POST /transactions/transfer-suggestions/dismissals`, `GET /transactions/{id}/transfer-counterparts`, `POST /transactions/transfers/convert`, `POST /transactions/transfers/{id}/undo-conversion` | Convert an expense and an income into a transfer, and undo |
| `GET /transactions/{id}/attachments`, `POST /transactions/{id}/attachments`, `DELETE /transactions/{id}/attachments/{fileId}` | Attachments |
| `GET /transactions/{id}/audit` | History |
| `GET /saved-filters`, `POST /saved-filters`, `DELETE /saved-filters/{id}` | Saved filters (API only) |

#### Rules and safeguards

- Refunds and reimbursements cannot exceed the original's remaining
  amount (`refund_exceeds_remaining`), must be in its currency
  (`currency_mismatch`), and need an active original
  (`original_not_refundable`, `original_voided`). Lowering an original
  below its refunds answers `amount_below_refunds`.
- A voided transaction must be restored before editing
  (`transaction_voided`). Transfers and system transactions cannot be
  moved between accounts (`cannot_move_transaction`).
- Transactions linked to a group expense or settlement change only
  through the group; here only description, notes, merchant and tags can
  change (`limited_edit`, `group_linked`). They carry `group_id` while the
  person can still see the group.
- Transfers are never income or spending and are voided and restored as a
  unit.
- Convert to transfer accepts only one posted expense and one posted
  income on two different active accounts, same currency and amount, at
  most 7 days apart, neither already a transfer, refunded, group-linked,
  a subscription payment, a goal contribution or recurring-generated
  (`transfer_pair_ineligible` with `params.reason`,
  `transfer_pair_currency_mismatch`, `transfer_pair_amount_mismatch`,
  `same_account`); stale versions answer `VERSION_CONFLICT`. Undo needs
  the transfer not deleted (`transfer_voided`); an undone transfer cannot
  be deleted or restored (`transfer_unconverted`).
- `location_text` can be saved only with the `location` consent.
- Drafts and voided transactions do not affect balances.

#### Web

`/transactions`, `/transactions/new`, `/transactions/:transactionId`,
`/transactions/:transactionId/edit`, `/transfers/new`,
`/transactions/transfer-suggestions` (possible transfers: confirm or
dismiss each pair; "Convert to transfer" with a counterpart picker on the
detail page, "Undo conversion" on a converted transfer). Files:
`web/src/features/transactions/pages/*` (refunds, duplicate, bulk actions,
attachments and audit live on the list and detail pages),
`web/src/features/transactions/api.ts`.

#### Mobile

Transactions tab `/transactions` (accepts list filters as query
parameters), `/transactions/new`, `/transactions/transfer`,
`/transactions/{id}`, `/transactions/{id}/edit`,
`/transactions/{id}/refund`, `/transactions/transfers/{id}`,
`/transactions/transfer-suggestions` (possible transfers),
`/transactions/{id}/convert-transfer` (counterpart picker); undo
conversion on the transfer detail. Files:
`mobile/lib/features/transactions/presentation/transactions_screen.dart`,
`transaction_form_screen.dart`, `transaction_detail_screen.dart`,
`refund_screen.dart`, `transfer_form_screen.dart`,
`transfer_detail_screen.dart`, `bulk_edit_sheet.dart`,
`transaction_filter_screen.dart`, `transfer_conversion_screens.dart`.

#### Data

`transactions`, `transfers`, `transfer_conversions`,
`transfer_pair_dismissals`, `account_ledger_entries`,
`transaction_tags`, `transaction_attachments`,
`transaction_audit_events`, `saved_filters`.

#### Background work

Outbox events `transaction.created`, `transaction.updated`,
`transaction.voided`, `transaction.restored`, `transfer.created` and
`transactions.bulk_updated` debounce `budgets.evaluate` and
`analytics.rollup`. Converting a pair and undoing it emit
`transaction.updated` for both transactions.

#### Limits and not yet available

Saved filters exist in the API but neither client offers them. Backend
tests do not yet cover duplicate, bulk delete, saved filters, location
text or the attachment endpoints.

### 3.6 Categories, merchants, tags and rules

#### What a person can do

Organize spending with categories (one level of subcategories),
merchants (with aliases and spending history), tags, and rules that
categorize transactions automatically. Merge duplicates, archive what is
no longer used and preview a merge or a rule before applying it.

#### How it works end to end

1. **Categories.** Every new user starts with starter categories (with
   `system_key` for localization). `GET /categories`, `POST /categories`,
   `GET /categories/{id}`, `PATCH /categories/{id}`,
   `POST /categories/{id}/archive`, `POST /categories/{id}/restore`.
   `DELETE /categories/{id}` deletes only an unused category; otherwise it
   answers 409 `category_in_use` with reference counts.
2. **Merging.** `POST /categories/merge` (with a preview mode) and
   `POST /merchants/merge/preview` then `POST /merchants/merge` move every
   reference: transactions, rules, allocations, budget filters, recurring
   rules, bills, subscriptions and pending detections. The merged record
   keeps `merged_into_id` (one hop), and filters naming it find the moved
   transactions.
3. **Merchants.** `GET /merchants` (active unless `status` says otherwise,
   cursor-paged), `GET /merchants/{id}` with spending history,
   `PATCH /merchants/{id}`, `POST /merchants/aliases` and
   `POST /merchants/aliases/remove`.
4. **Tags.** `GET /tags`, `POST /tags`, `GET /tags/{id}` (with usage),
   `PATCH /tags/{id}` (rename, recolor, archive), `DELETE /tags/{id}`.
5. **Rules.** `GET /category-rules`, `POST /category-rules`,
   `GET /category-rules/{id}`, `PUT /category-rules/{id}`,
   `DELETE /category-rules/{id}`. A rule matches `description`,
   `merchant` or `any` with `contains`, `equals`, `starts_with` or
   `regex`, optionally within amount bounds, and applies to `manual`
   entries, `imports` or `all`. `POST /category-rules/preview` shows what
   would change; `POST /category-rules/apply` and
   `POST /category-rules/{id}/apply` change existing transactions, each
   change audited as `rule_categorized`.

#### Rules and safeguards

- One level of subcategories (`category_depth`); names unique per level
  (409 `name_taken`); merged categories cannot be edited
  (`category_merged`); merge targets must be active and, for a category
  with children, top-level.
- Rule amount bounds carry a currency and match only that currency. A
  rule whose category is archived is skipped
  (`rule_category_unavailable`).
- Every record carries `version`.

#### Web

`/categories`, `/categories/rules`, `/categories/tags`,
`/categories/merchants`, `/categories/merchants/:merchantId`. Files:
`web/src/features/categories/pages/*`.

#### Mobile

`/categories`, `/categories/new`, `/categories/{id}/edit`,
`/category-rules`, `/category-rules/new`, `/category-rules/{id}/edit`,
`/tags`, `/merchants`, `/merchants/{id}`, `/merchants/{id}/edit`. Files:
`mobile/lib/features/labels/presentation/*`.

#### Data

`categories`, `merchants`, `merchant_aliases`, `tags`,
`transaction_tags`, `category_rules`.

#### Background work

None; merges and rule applications run in the request transaction.

#### Limits and not yet available

No AI category suggestions on the clients (the
`POST /ai/transactions/categorize` endpoint is part of the deferred AI
backend).

### 3.7 Budgets and alerts

#### What a person can do

Create budgets by total, category, merchant, account, envelope or
zero-based allocation; weekly, monthly, annual or custom periods; with
rollover of unused money or overspend; choose alert thresholds; see
progress and pace; share a budget with friends or group members as
editors or viewers; copy one of their own budgets (web); pause, resume,
archive and restore; and dismiss or snooze alerts.

#### How it works end to end

1. `POST /budgets` with type, period, limit, currency, allocations,
   filters (included accounts, excluded categories, merchants), rollover
   policy and cap, `alert_thresholds` (from a published list such as 50,
   80, 100) and `alert_forecast`.
2. `GET /budgets` and `GET /budgets/{id}` return progress: spent, limit,
   remaining, `pace` (`under_pace`, `on_track`, `ahead_of_pace`,
   `over_budget`) and `explanation_items` with codes.
   `GET /budgets/{id}/progress` returns progress alone;
   `GET /budgets/{id}/transactions` pages through exactly the transactions
   the total counts (owner only).
3. Any transaction change emits an outbox event that queues a debounced
   `budgets.evaluate` for the owner (or the group). The job recomputes
   progress, writes `budget_period_snapshots` for closed periods and
   inserts `budget_alerts` once per budget, person, period, kind and
   threshold. Kinds: `threshold` and `forecast_overspend`.
4. For each new alert the job creates a `budget` notification (high
   priority at 100 % or more) unless the person snoozed that budget's
   alerts. `GET /budget-alerts` lists alerts;
   `PATCH /budget-alerts/{id}` dismisses, snoozes until a future time or
   reactivates.
5. Sharing: `POST /budgets/{id}/members`,
   `PATCH /budgets/{id}/members/{userId}` (role `editor` or `viewer`),
   `DELETE /budgets/{id}/members/{userId}`. Members see aggregate figures
   only, never the owner's transactions.
6. Group budgets (`group_id`) count all of the group's expenses and can be
   split between current members.
7. Lifecycle: `POST /budgets/{id}/pause`, `POST /budgets/{id}/resume`,
   `DELETE /budgets/{id}` (archive), `POST /budgets/{id}/restore`.
   `PATCH /budgets/{id}` applies from the current period onward.
8. Copying (web) opens `/budgets/new?from={id}` with the owner's settings
   filled in and saves through `POST /budgets`. The copy starts today, asks
   for a new end date when the original had one, and is shared with nobody.

#### Rules and safeguards

- Zero-based budgets must allocate exactly the full limit
  (`zero_based_unallocated`).
- Group budgets refuse account, category and merchant filters and
  category allocations (`group_budget_*` codes).
- Editors may save budgets that reference the owner's categories,
  merchants and accounts. Viewers never write cached snapshots.
- `alert_thresholds: []` turns threshold alerts off.

#### Web

`/budgets`, `/budgets/new`, `/budgets/:budgetId`,
`/budgets/:budgetId/edit`; active alerts on the dashboard `alerts` card.
Files: `web/src/features/budgets/pages/*`,
`web/src/features/dashboard/widgets/AlertsWidget.tsx`.

#### Mobile

`/budgets`, `/budgets/new`, `/budgets/{id}`, `/budgets/{id}/edit`,
`/budget-alerts`. Files: `mobile/lib/features/budgets/presentation/*`
(`budget_form_screen.dart`, `allocation_editor.dart`,
`budget_member_sheet.dart`, `budget_alerts_screen.dart`).

#### Data

`budgets`, `budget_allocations`, `budget_members`,
`budget_period_snapshots`, `budget_alerts`.

#### Background work

`budgets.evaluate` (debounced; triggered by `transaction.*`,
`transfer.created`, `transactions.bulk_updated` and `group_expense.*`
events); budget notifications through `notifications.deliver`.

#### Limits and not yet available

The `unusual_spend` alert kind is reserved and not raised (unusual
transactions appear as insights). Creation is one guided form, not a
step-by-step wizard. Snooze, quiet hours and the current-period versus
future edit semantics are not covered by backend tests.

### 3.8 Recurring rules, bills and the calendar

#### What a person can do

Set up repeating income, expenses and transfers (daily to yearly, or a
custom interval, with an end date or count); let fixed ones post
automatically; skip, postpone, change the amount of, confirm or link a
single occurrence; pause, resume or stop a rule. Track bills with due
dates, reminders and overdue status, and mark them paid by linking the
real payment or recording it. See everything on one planning calendar.

#### How it works end to end

1. **Rules.** `POST /recurring-rules` (with `Idempotency-Key`) stores the
   schedule (`frequency`, `interval_count`/`interval_unit`,
   `by_month_day`, `by_weekday`, `by_week_of_month`, start, end, count,
   local time and time zone), amount (or `amount_is_variable`), account,
   category and `auto_post`.
2. **Generation.** Every 15 minutes `recurring.generate` materializes
   occurrences up to now and ahead (`recurring_occurrences`, unique per
   rule and date), auto-posts due ones under a lock (one transaction per
   occurrence), marks bills overdue and sends reminders
   `reminder_days_before` the date. After downtime it catches up on every
   missed bucket. Failed auto-posts retry within a bounded window.
3. **Occurrences.** `POST /recurring-occurrences/{id}/actions` (with
   `Idempotency-Key`): `skip`, `reopen`, `postpone`, `set_amount`,
   `confirm` (record the transaction) or `link_transaction`.
4. **Rule actions.** `PATCH /recurring-rules/{id}` edits this and future
   occurrences: if the dates do not change, postponed and own-amount
   occurrences are kept; if they change, open future occurrences are
   regenerated from today. `POST /recurring-rules/{id}/pause`, `resume`,
   `skip-next`, `stop`. `DELETE /recurring-rules/{id}` deletes an unused
   rule or ends one with history.
5. **Bills.** `POST /bills` (with `Idempotency-Key`) creates a bill with
   its own schedule, provider, amount, payment account and optional
   document. The bill's `state` is computed: `overdue`, `due_today`,
   `due_soon`, `paid`, `upcoming`, `paused`, `archived`, `ended`.
   `GET /bills/{id}/payment-candidates` suggests existing transactions
   with reason codes (`same_provider`, `same_amount`, `amount_close`,
   `on_due_date`, `near_due_date`). `POST /bills/{id}/mark-paid` (with
   `Idempotency-Key`) links one or records a new payment;
   `POST /bills/{id}/skip` skips an occurrence (by default the oldest
   unpaid one). Lifecycle:
   `pause`, `resume`, `archive`, `restore`.
6. **Calendar.** `GET /calendar?from&to` merges recurring occurrences,
   bills, shared group recurring expenses, subscription renewals, trial
   ends and goal target dates into items with a `kind`, `status` and a
   link to the source.

| Endpoint | Purpose |
|---|---|
| `GET /recurring-rules`, `POST /recurring-rules`, `GET /recurring-rules/{id}`, `PATCH /recurring-rules/{id}`, `DELETE /recurring-rules/{id}` | Rules |
| `POST /recurring-rules/{id}/pause`, `POST /recurring-rules/{id}/resume`, `POST /recurring-rules/{id}/skip-next`, `POST /recurring-rules/{id}/stop` | Rule lifecycle |
| `POST /recurring-occurrences/{id}/actions` | One occurrence |
| `GET /bills`, `POST /bills`, `GET /bills/{id}`, `PATCH /bills/{id}` | Bills |
| `POST /bills/{id}/mark-paid`, `POST /bills/{id}/skip`, `GET /bills/{id}/payment-candidates` | Paying a bill |
| `POST /bills/{id}/pause`, `POST /bills/{id}/resume`, `POST /bills/{id}/archive`, `POST /bills/{id}/restore` | Bill lifecycle |
| `GET /calendar` | Planning calendar |

#### Rules and safeguards

- Auto-posting needs a fixed amount and an account
  (`auto_post_needs_amount_and_account`); cross-currency transfers and
  bills are never auto-posted. Recurring transfers need two different
  accounts.
- One occurrence per rule and date, and at most one posted transaction
  per occurrence. Posted, paid, skipped and linked occurrences are
  history and cannot be deleted.
- Month ends (28 to 31), leap years and daylight-saving gaps are handled
  by `internal/domain/recurrence` and unit-tested.
- Fair-use caps: 500 open rules and 200 open bills.

#### Web

`/planning` (calendar), `/planning/bills`, `/planning/bills/new`,
`/planning/bills/:billId`, `/planning/bills/:billId/edit`,
`/planning/recurring`, `/planning/recurring/new`,
`/planning/recurring/:ruleId`, `/planning/recurring/:ruleId/edit`. Files:
`web/src/features/planning/pages/*`.

**Export to calendar.** "Export to calendar" on `/planning` downloads an
`.ics` file (RFC 5545) for the next 30 days, 3 months or 12 months, made in
the browser from `GET /calendar` (asked in windows of at most 93 days).
Each date becomes a free all-day event titled "Kind: title" in the app
language. Amounts are left out unless "Include amounts" is ticked, because
phone calendars often show titles on the lock screen. Paid, posted and
skipped dates are left out. Every event has a stable UID (kind, record and
occurrence or date), so importing a later export updates events instead of
duplicating them. Nothing is stored or shared, and there is no subscription
URL. Files: `web/src/features/planning/ics.ts`, `calendarExport.ts` and
`components/CalendarExportDialog.tsx`. Web only so far.

#### Mobile

`/recurring`, `/recurring/new`, `/recurring/{id}`, `/recurring/{id}/edit`,
`/bills`, `/bills/new`, `/bills/{id}`, `/bills/{id}/edit`,
`/bills/{id}/pay`, `/calendar`. Files:
`mobile/lib/features/recurring/presentation/*` (`schedule_editor.dart`,
`occurrence_sheets.dart`), `mobile/lib/features/bills/presentation/*`,
`mobile/lib/features/calendar/presentation/calendar_screen.dart`.

#### Data

`recurring_rules`, `recurring_occurrences`, `bills`, `transactions`.

#### Background work

`recurring.generate` (15 min): occurrences, auto-posting, overdue,
`bill` and `recurring` reminders, and shared group bills (see
[3.18](#318-group-money)).

#### Limits and not yet available

The retry window for failed auto-posts is not asserted by tests, and
daylight-saving behaviour is covered by unit tests only.

### 3.9 Subscriptions and detection

#### What a person can do

Keep a list of subscriptions with price, cycle, renewal date, trial end,
payment account and invoice; see monthly and yearly totals and upcoming
renewals; get reminders before renewals and trial ends; review
subscriptions that Montra noticed in the transactions and confirm or
dismiss them; link the actual charges; and work through a cancellation
checklist, recording the cancellation once the provider confirms it.

#### How it works end to end

1. `POST /subscriptions` stores a manual subscription (status `trial`
   when a trial end is given, otherwise `active`) and a `created` event.
   Duplicate warnings flag the same merchant, name or price and cycle.
2. **Detection.** Daily, `subscriptions.detect_all` queues
   `subscriptions.detect` per person; `POST /subscriptions/detections/refresh`
   queues it on demand. The deterministic detector
   (`internal/domain/subdetect`) looks for charges at the same merchant
   with intervals that fit a cadence (weekly to yearly) and amounts within
   a tolerance. `GET /subscriptions/detections` returns candidates with
   `confidence_bp` and evidence `reason_codes` (`charge_cadence`,
   `intervals_fit_cadence`, `amounts_within_tolerance`).
   `POST /subscriptions/detections/{id}/confirm` creates a subscription
   (`source: detected`); `POST /subscriptions/detections/{id}/dismiss`
   hides the candidate.
3. **Payments.** `GET /subscriptions/{id}/payment-candidates` suggests
   recorded charges; `POST /subscriptions/{id}/payments` (with
   `Idempotency-Key`) links one, and
   `DELETE /subscriptions/{id}/payments/{transactionId}` unlinks it. Each
   change is recorded in the append-only history.
4. **Renewals.** The hourly `subscriptions.renewals` job sends reminders
   `reminder_days_before` a renewal and before a trial ends, and moves the
   renewal date forward.
5. **Cancelling.** `POST /subscriptions/{id}/cancellation-started` moves to
   `cancellation_pending` with a checklist
   (`PATCH /subscriptions/{id}/cancellation-checklist/{index}`).
   `POST /subscriptions/{id}/cancelled?confirm=true` records the
   cancellation the provider confirmed. `POST /subscriptions/{id}/reactivate`,
   `pause`, `resume` and `verify` (the person checked the details) are
   the other actions.
6. `GET /subscriptions/summary` returns normalized monthly and annual
   totals per currency, upcoming renewals and trials ending.
   `PATCH /subscriptions/{id}` changes only the fields sent; price changes
   are kept as `price_changed` events.

#### Rules and safeguards

- Montra never cancels anything itself and never follows cancellation
  links on the server. Links must be `https://` URLs.
- A transaction backs at most one subscription payment
  (`payment_linked_elsewhere`). Inactive subscriptions refuse new payments
  (`subscription_inactive`).
- Deciding a detection twice answers 409 `detection_already_decided`; a
  detection whose transactions were deleted answers
  `detection_evidence_missing`.
- Fair-use cap: 500 open subscriptions.

#### Web

`/subscriptions`, `/subscriptions/new`, `/subscriptions/review`
(detections), `/subscriptions/:subscriptionId`,
`/subscriptions/:subscriptionId/edit`. Files:
`web/src/features/subscriptions/pages/*`.

#### Mobile

`/subscriptions`, `/subscriptions/new`, `/subscriptions/detections`,
`/subscriptions/{id}`, `/subscriptions/{id}/edit`. Files:
`mobile/lib/features/subscriptions/presentation/*`
(`subscription_detections_screen.dart`, `subscription_payment_sheet.dart`).

#### Data

`subscriptions`, `subscription_events`, `subscription_payments`,
`subscription_detection_candidates`.

#### Background work

`subscriptions.detect_all` (daily), `subscriptions.detect` (per person),
`subscriptions.renewals` (hourly); `subscription` notifications.

#### Limits and not yet available

No "unused subscription" hints (they need a usage source; blocked). The
AI detection endpoint (`POST /ai/subscriptions/detect`) belongs to the
deferred AI backend. Group-shared subscriptions (`group_id`) are not
covered by tests.

### 3.10 Receipts

#### What a person can do

Add receipts from photos or files (several pages per receipt, or several
receipts at once), type in or correct the merchant, date, totals and line
items, then either record the purchase as a new transaction or link the
receipt to a transaction that already exists. Unlink, discard and restore
receipts. Automatic reading is available only when the environment has a
reader configured and the person allows it.

#### How it works end to end

1. Each page is uploaded with purpose `receipt`
   ([2.10](#210-files-and-storage)).
2. `POST /receipts` (with `Idempotency-Key`) takes the page `file_ids` in
   order and an optional note. By default the receipt is `needs_review`
   and nothing is read. With `read_automatically: true` and a configured,
   allowed reader it starts `processing` and queues `receipts.extract`.
3. `receipts.extract` runs the configured `Extractor` and stores a new
   `receipt_extractions` version with candidate values, confidences,
   `receipt_line_items`, and `warnings` with `warning_codes`
   (`totals_mismatch`, `line_items_mismatch`, `amount_unreadable`,
   `date_unreadable`, `currency_unrecognized`, ...). Candidates never
   become financial data until the person reviews them.
4. `PATCH /receipts/{id}/review` saves the reviewed values (status
   `reviewed`). `POST /receipts/{id}/process` reads again (a new version).
5. `GET /receipts/{id}/match-candidates` suggests existing transactions
   with `reason_codes` (`same_amount` or `amount_close`, `same_date` or
   `near_date`, `same_merchant`). `POST /receipts/{id}/match-transaction`
   links one; `POST /receipts/{id}/create-transaction` (with
   `Idempotency-Key`) records the purchase from the reviewed values. Both
   are audited.
6. `POST /receipts/{id}/unlink`, `POST /receipts/{id}/discard` and
   `POST /receipts/{id}/restore` (optional `?version=`) are audited.
7. `GET /receipts` is the inbox, newest first, cursor-paged, filtered by
   status.

| Endpoint | Purpose |
|---|---|
| `GET /receipts`, `POST /receipts`, `GET /receipts/{id}` | Inbox, add, read |
| `PATCH /receipts/{id}/review`, `POST /receipts/{id}/process` | Review, read again |
| `GET /receipts/{id}/match-candidates`, `POST /receipts/{id}/match-transaction`, `POST /receipts/{id}/create-transaction` | Link or record |
| `POST /receipts/{id}/unlink`, `POST /receipts/{id}/discard`, `POST /receipts/{id}/restore` | State changes |

#### Rules and safeguards

- A file can be a page of only one receipt that is not discarded (409
  `file_in_use`); a page whose upload is unfinished answers 409
  `page_not_ready`.
- State conflicts have stable codes: `receipt_linked`,
  `receipt_discarded`, `receipt_processing`, `receipt_not_linked`,
  `receipt_not_discarded`; a transaction that already has a receipt
  answers 409 `transaction_has_receipt`. Recording needs reviewed values
  with a date and total (`receipt_not_reviewed`, `receipt_incomplete`).
- Payment hints keep at most the last four digits of any long number, in
  the API and in a database trigger.
- Automatic reading needs a configured reader (otherwise 503
  `FEATURE_NOT_CONFIGURED`); AI reading also needs AI on and both the
  `ai_processing` and `ai_receipt_processing` consents (403
  `CONSENT_REQUIRED`).

#### Web

`/receipts`, `/receipts/:receiptId`. Files:
`web/src/features/receipts/pages/ReceiptsPage.tsx` (inbox and the
add-receipt dialog for several pages or receipts),
`ReceiptDetailPage.tsx` (review, match, record, unlink, discard).

#### Mobile

`/receipts`, `/receipts/new`, `/receipts/{id}`, `/receipts/{id}/review`,
`/receipts/{id}/match`, `/receipts/{id}/record`. Files:
`mobile/lib/features/receipts/presentation/*`. `add_receipt_screen.dart`
takes photos from the camera or library or files (up to 20 at once),
uploads pages one at a time, and on retry uploads only what is missing
with the same `Idempotency-Key`.

#### Data

`receipts`, `receipt_files`, `receipt_extractions`, `receipt_line_items`,
`files`, `transactions`.

#### Background work

`receipts.extract` (only when reading is requested and allowed);
`files.cleanup` for abandoned pages.

#### Limits and not yet available

No receipt reader is configured by default (`NotConfigured` extractor),
so receipts are entered by hand; the AI vision reader is part of the
deferred AI backend. The web has no in-page camera. Duplicate detection
by date, total and merchant, extraction time-outs and EXIF stripping are
not covered by tests.

### 3.11 Statement imports and reconciliation

#### What a person can do

Upload a bank or card statement (CSV, XLSX, OFX, QFX or a text-based
PDF), check the column mapping, review every row with duplicates flagged,
fix or skip rows,
import the rest into an account, retry failures and roll an import back.
Then reconcile: confirm suggested matches between statement lines and
existing transactions (or pending and posted pairs, or manual entries and
imported ones), match lines by hand, and check the account balance
against a statement balance.

#### How it works end to end

1. Upload the file with purpose `statement_import`, then
   `POST /imports` (with `Idempotency-Key`) naming the account. The batch
   is `uploaded`; `imports.parse` reads the file under limits (20,000
   rows, 64 columns, bounded cell size and XLSX expansion; XLSX cells use
   cached values only, so formulas and macros never run). A PDF is read
   from its text layer without AI (IMP-001): the parser finds the
   transaction table by its column headings, clusters the positioned text
   into rows and columns, joins wrapped narrations and handles Dr/Cr
   suffixes, bracketed negatives, Indian digit grouping and the common
   Indian date formats, within 60 pages, 64 MB of inflated data and 20 s.
   The notes say how the file was read (`pdf_text_layer`,
   `pdf_table_detected_by_header`, `pdf_rows_joined`,
   `pdf_balance_column_used_for_sign`, `pdf_credit_suffix_used_for_sign`).
2. The parser suggests a mapping with `mapping_note_codes`
   (`no_header_row`, `ambiguous_date_order`, `decimal_comma`,
   `check_sign_convention`, ...). For CSV and XLSX it first looks in
   the file for the heading line of the person's last five completed imports
   into the same account and reuses that mapping (`mapping_remembered`), unless it
   would read fewer rows than the suggestion. When the mapping is complete it
   normalizes the rows; otherwise the batch waits in `needs_mapping`.
   `PATCH /imports/{id}/mapping` sets columns, date format and sign
   convention, and `imports.normalize` re-derives the rows (earlier
   decisions are reset).
3. Normalization computes fingerprints and flags duplicates:
   `already_imported` (same fingerprint or external ID) and
   `possible_duplicate` with reason codes. It checks totals and opening
   and closing balances. The batch becomes `preview_ready`.
4. `GET /imports/{id}/rows` lists rows by status;
   `PATCH /imports/{id}/rows/{rowId}` corrects a value (`posted_date`,
   `amount`, `category_id`, `description`) or sets the decision
   (`import` or `skip`).
5. `POST /imports/{id}/confirm` (with `Idempotency-Key`) queues
   `imports.process`, which creates one transaction per row in its own
   database transaction with the row locked (source `import`, category
   rules with `apply_to` `imports` or `all`). The batch ends `completed`
   or `completed_with_errors`, sets the account's `last_import_at`, and
   notifies the owner. `POST /imports/{id}/retry-failed`,
   `POST /imports/{id}/cancel` and `POST /imports/{id}/rollback` (voids
   imported transactions not edited since; `imports.rollback`) follow.
6. **Matching.** `GET /reconciliation/candidates` returns suggestions of
   kind `statement_to_ledger`, `pending_to_posted` or
   `manual_to_imported`, one-to-one or one-to-many, with confidence and
   `reason_codes`. The suggestions are computed in the background by the
   `reconciliation.candidates` job after imports, transaction changes and
   matches (and hourly), and served from storage while they still match
   the records; otherwise they are computed on request, with the same
   result (`Candidates-Source` header: `stored`, `live` or `mixed`).
   `POST /reconciliation/matches` confirms one (or a hand
   match of a line from `GET /accounts/{id}/statement-lines` with
   transactions whose amounts add up). Confirmed effects are recorded: a
   duplicate manual entry may be voided or a statement row skipped.
   `DELETE /reconciliation/matches/{id}` unmatches and restores each
   line's status. `GET /reconciliation/matches` lists matches.
7. **Balance check.** `POST /accounts/{id}/reconciliations` compares the
   ledger with a statement balance (or amount owed for a card) on a date
   and records `balanced` or `unbalanced` with counts. A balanced result
   sets `last_reconciled_at` and `last_reconciled_balance`.
   `GET /accounts/{id}/reconciliations` is the history.

| Endpoint | Purpose |
|---|---|
| `GET /imports`, `POST /imports`, `GET /imports/{id}` | Batches |
| `PATCH /imports/{id}/mapping`, `GET /imports/{id}/rows`, `PATCH /imports/{id}/rows/{rowId}` | Mapping and rows |
| `POST /imports/{id}/confirm`, `POST /imports/{id}/retry-failed`, `POST /imports/{id}/cancel`, `POST /imports/{id}/rollback` | Import actions |
| `GET /reconciliation/candidates`, `GET /reconciliation/matches`, `POST /reconciliation/matches`, `DELETE /reconciliation/matches/{id}` | Matching |
| `GET /accounts/{id}/statement-lines` | Unmatched (or matched) statement lines |
| `GET /accounts/{id}/reconciliations`, `POST /accounts/{id}/reconciliations` | Balance checks |

#### Rules and safeguards

- A statement in another currency than the account is refused
  (`currency_mismatch`). Every refused row has an `error_code`,
  `error_field` and `error_params`, so the person knows what to fix.
- Statement rows and transactions in a match must have the same direction
  and their sums must agree (`direction_mismatch`, `sums_differ`,
  `invalid_match_shape`); an already matched transaction answers 409
  `transaction_already_matched`. A pair more than a week apart gets
  `dates_far_apart` and no confidence.
- Raw statement cells are cleared 180 days after an import finishes, and
  raw rows are never logged.
- PDF statements are read from their own text, never by OCR. A scanned
  PDF fails with `pdf_no_text_layer` (the message asks for a text-based
  statement from net banking), a password-protected one is refused at
  upload (`pdf_encrypted` if it gets further; no passwords are taken), a
  PDF without a recognizable table with `pdf_table_not_found` and one over
  60 pages with `pdf_too_many_pages`. The AI reader is only a fallback:
  with `allow_ai_extraction: true` on the import, AI on and the consent,
  it reads a PDF whose text could not be read, and the batch says so
  (`pdf_read_by_ai`, `parser_version` `pdf-ai-1`); otherwise
  `pdf_needs_ai`. Encrypted, oversized or too long PDFs never reach AI.

#### Web

`/imports`, `/imports/new`, `/imports/:importId`,
`/accounts/:accountId/reconcile`. Files:
`web/src/features/imports/pages/*`,
`web/src/features/reconciliation/pages/ReconciliationPage.tsx`.

#### Mobile

`/imports`, `/imports/new`, `/imports/{id}`, `/imports/{id}/mapping`,
`/imports/{id}/rows`, `/accounts/{id}/reconcile`,
`/accounts/{id}/reconcile/new`. Files:
`mobile/lib/features/imports/presentation/*` (`import_wizard_screen.dart`),
`mobile/lib/features/reconciliation/presentation/*`.

#### Data

`import_batches`, `import_rows`, `reconciliation_matches`,
`reconciliation_match_items`, `account_reconciliations`, `transactions`,
`files`.

#### Background work

`imports.parse`, `imports.normalize`, `imports.process`,
`imports.rollback`; `import` notifications; the `montra_import_rows_total`
metric counts rows by outcome.

#### Limits and not yet available

No bank feeds: statements are uploaded by hand. XLSX is covered by unit
tests only, and a successful one-to-many reconciliation through the API is
not tested. PDF reading covers text-based statements whose table has
column headings; scanned PDFs need the AI fallback (or OCR, which Montra
does not do), and PDFs with headerless tables or amounts without any
Dr/Cr mark, debit/credit split or balance column still need the sign
checked by hand.

### 3.12 Analytics, reports and exports

#### What a person can do

Explore cash flow, income, spending, categories, merchants, accounts,
budgets, goals, recurring commitments and subscriptions over any period,
with filters; compare two periods; and generate reports as CSV, XLSX,
PDF or JSON, once or on a weekly or monthly schedule, to download for a
limited time.

#### How it works end to end

1. **Analytics** are computed on read from the person's own records:

   | Endpoint | Returns |
   |---|---|
   | `GET /analytics/cash-flow` | Income, gross expense, refunds, net expense, net cash flow per currency, a series, the previous period and coverage |
   | `GET /analytics/income`, `GET /analytics/expenses` | The same for income types or spending types |
   | `GET /analytics/categories` | Amount and `share_bp` per category (`kind=expense` net spending or `kind=income`) |
   | `GET /analytics/merchants` | Merchants ranked per currency (`limit` per currency) |
   | `GET /analytics/accounts` | Assets, liabilities and net worth per currency |
   | `GET /analytics/budgets`, `GET /analytics/goals`, `GET /analytics/subscriptions`, `GET /analytics/recurring` | Planning figures (recurring commitments normalized to a month) |
   | `GET /analytics/compare` | Two periods with the change of each total (`change_bp`) and category changes, per currency |

   Filters match the transaction list. With `display_currency`, totals
   are also converted with `rate_policy_code` (`latest_on_or_before`)
   and its date disclosed. Weekly buckets start on the person's
   `week_start`.
2. **Reports.** `POST /reports` with `report_type` (`monthly_summary`,
   `yearly_summary`, `income`, `expense`, `cash_flow`, `category`,
   `merchant`, `account`, `budget`, `subscription`, `recurring`, `goal`,
   `transactions`), `format` (`csv`, `xlsx`, `pdf`, `json`), a title and
   filters. Named ranges are resolved in the person's time zone and kept
   in `window`. The `reports.generate` job reads as the person (RLS
   applies), renders with `internal/reports/render`, stores the file in
   the exports bucket and sends a `report_ready` notification.
3. `GET /reports` and `GET /reports/{id}` show status;
   `GET /reports/{id}/download` returns a short-lived signed link while
   the report has not expired (7 days by default); `DELETE /reports/{id}`
   cancels a queued generation and deletes the file.
4. **Schedules.** `POST /reports/schedules` (weekly or monthly),
   `GET /reports/schedules`, `GET /reports/schedules/{id}`,
   `PATCH /reports/schedules/{id}` (with `version`; `enabled: false`
   pauses) and `DELETE /reports/schedules/{id}`. The hourly
   `reports.schedules` job generates due reports and fails any report
   whose job ended without a result.
5. Other exports: group expenses (`GET /groups/{id}/export`, CSV), a
   goal's contributions (`GET /goals/{id}/export`, CSV) and the full data
   export ([3.28](#328-privacy-consents-export-deletion-and-deactivation)).

#### Rules and safeguards

- Currencies are never combined; conversions disclose the rate, its
  source and date.
- CSV and XLSX cells that start with `=`, `+`, `-`, `@`, tab or carriage
  return are escaped against formula injection.
- Invalid custom ranges are refused when the report is requested (422 on
  `body.filters.from` or `body.filters.to`). Failed reports carry an
  `error_code` (`too_many_rows`, `pdf_too_large`, `storage_unavailable`,
  `generation_failed`, ...); a report never stays `running` after its last
  attempt.
- Expired downloads answer 410 `GONE`. Report requests use the `export`
  rate limit.
- PDFs print Hindi (Devanagari), ₹ and other Latin, Greek and Cyrillic
  text as typed: `internal/reports/render` shapes the text and embeds
  subsets of Noto Sans and Noto Sans Devanagari, and the text copies and
  searches correctly (ADR-068). The same renderer draws Things I Own claim
  packs and inventory, Reimbursement Claims packs, Tax Saver receipts and
  proof packs, Money Map copies (including the watermark) and Gift
  Register exports. Other scripts print as a missing-glyph box but still
  copy as text.

#### Web

`/analytics`, `/reports`. Files:
`web/src/features/analytics/pages/AnalyticsPage.tsx`,
`web/src/features/reports/pages/ReportsPage.tsx`.

**Spending calendar.** `/analytics?view=spending-calendar` (the "Calendar"
tab) shows one month as a grid of weeks, starting on the `week_start`
preference. Each day shows its net spending from
`GET /analytics/expenses?granularity=day&from&to`, with a bar compared to
the month's biggest day, and links to that day's spending transactions.
No-spend days (zero or less up to today; refunds can push a day below zero)
are tinted and ticked. Above the grid: the count of no-spend days so far,
the longest no-spend streak and the biggest day. One currency at a time
(base currency first, with a picker when there are several), never
converted. `?month=YYYY-MM` keeps the month in the address. Future days
are not links. No API change. Files: `web/src/features/analytics/spendingCalendar.ts`
and `views/SpendingCalendarView.tsx`. Web only so far.

#### Mobile

`/analytics`, `/analytics/compare`, `/analytics/{report}` (for example
`/analytics/cash-flow`), `/reports`, `/reports/new`, `/reports/schedules`,
`/reports/schedules/new`, `/reports/{id}`. Files:
`mobile/lib/features/analytics/presentation/*`,
`mobile/lib/features/reports/presentation/*`.

#### Data

`reports`, `scheduled_reports`, `files`; analytics read `transactions`,
`account_ledger_entries` and the planning tables.

#### Background work

`reports.generate` (on demand), `reports.schedules` (hourly),
`platform.retention_cleanup` marks expired reports. `analytics.rollup`
(hourly, and per person 30 s after ledger writes) maintains
`analytics_daily`, per account, currency and day, by recomputing the
affected days from posted transactions; the cash-flow, income and
expenses series read it only for windows longer than 62 days, only for
filters it can answer exactly (account, currency and overview filters;
no pending, category, merchant or tag filter) and only when nothing of
the person's changed since the last sweep. `series_source` says which
path answered; both give the same figures.

#### Limits and not yet available

No payment-method distribution chart. The AI report summary
(`POST /ai/report-summary`) is part of the deferred AI backend.

### 3.13 AI assistant (deferred)

#### What a person can do

Nothing yet. **AI screens are deferred by owner decision (2026-11-05):
neither the web portal nor the mobile app has an AI screen, and neither
client calls any `/ai/*` endpoint.** The backend exists and is tested
against a scripted fake model, but it is disabled by default.

#### How it works end to end

What is safe to say about the backend as it stands:

1. AI is off unless the owner sets `AI_PROVIDER=anthropic` and
   `ANTHROPIC_API_KEY`. The default is `disabled`.
2. Even then, a person must grant the `ai_processing` consent
   (`POST /me/consents`) and turn AI on with `PATCH /ai/preferences`;
   without the consent the answer is 403 `CONSENT_REQUIRED`. Revoking the
   consent turns AI off.
3. With the provider off, consent missing, AI turned off or the daily
   cap reached, `POST /ai/ask` and `POST /ai/report-summary` answer
   deterministically (`source: deterministic`) with a notice.
4. When on, the model gets minimal, redacted context and only read-only
   tools that run as the caller under RLS. Untrusted text is fenced,
   outputs are validated, numbers are checked against tool results, and
   suggestions always need confirmation. There are no write tools.

| Endpoint | Purpose |
|---|---|
| `GET /ai/preferences`, `PATCH /ai/preferences` | Turn AI on or off (needs consent) |
| `POST /ai/ask` | Ask a question about one's own data |
| `GET /ai/conversations`, `GET /ai/conversations/{id}`, `DELETE /ai/conversations/{id}`, `DELETE /ai/conversations` | Conversation history |
| `POST /ai/report-summary`, `POST /ai/forecast` | Summaries and forecasts |
| `POST /ai/transactions/categorize`, `POST /ai/transactions/duplicate-check`, `POST /ai/subscriptions/detect` | Suggestions (never applied automatically) |

#### Rules and safeguards

- Prompts and answers are not logged; usage is counted in `ai_usage`.
- Conversations are kept for 90 days by default (`RETENTION_AI_HISTORY`)
  or until cleared.
- Fair use: 200 requests per person per day by default and the `ai` rate
  limit.

#### Web

None (deferred).

#### Mobile

None (deferred).

#### Data

`ai_conversations`, `ai_messages`, `ai_usage`, `user_preferences.ai_enabled`.

#### Background work

None of its own; receipt and PDF-statement reading reuse the receipt and
import jobs.

#### Limits and not yet available

Everything visible to people. Live-model quality, injection resistance,
latency and cost have not been evaluated (no API key in any environment).

### 3.14 Insights

#### What a person can do

See plain explanations of unusual activity and savings opportunities
found by fixed rules: an unusually large amount, a category spike, a
large first purchase at a new merchant, a possible duplicate, a
subscription price increase, a missing recurring payment, a change in
cash flow, total subscription costs, unusually frequent spending, a
recurring amount change, repeated budget overspend, subscriptions that may
overlap, a category well above its usual month, a recurring bill that went
up and fees paid. Every savings suggestion shows its calculation, the
amount over 1, 6 and 12 months, its assumptions and trade-offs; spending
that is normal for the time of year is not called unusual. "Why am I
seeing this" names the rule, the time-of-year check and the records
behind each insight. Dismiss, snooze, mark as expected or resolved, mute a
kind of insight, reopen, and give feedback.

#### How it works end to end

1. Daily, `insights.generate_all` queues `insights.generate` per person;
   `POST /ai/insights/generate` runs it on demand. Despite the `/ai`
   prefix, this endpoint is deterministic (no model is called).
2. Each of the 15 rules (`backend/internal/insights/insights.go`,
   `more_rules.go` and `savings_rules.go`) produces candidates with
   evidence, a confidence and a fingerprint. Savings suggestions build a
   `savings` block (`savings.go`): inputs and exact steps in minor units,
   rates from which the 1/6/12-month horizon is computed, and assumption
   and trade-off codes. Anomaly rules check seasonality (`seasonality.go`)
   once 12 months of history exist in the currency. Rules that a person muted (per subtype, for one record or
   `*`) are skipped. New insights are stored with `message_code`,
   `message_params` and `rule_code` (for example `unusual_amount` →
   `amount_3x_median_above_p95`).
3. Up to three new `notice` or `warning` insights per run create an
   `insight` notification ("Something unusual in your spending"), linking
   to `/insights/{id}`.
4. `GET /insights` lists warnings first, then newest (cursor-paged;
   `all=true` includes dismissed, expected, resolved and muted).
   `GET /insights/{id}` reads one in any status.
5. `POST /insights/{id}/actions` with `dismiss`, `snooze`, `expected`,
   `resolved`, `mute` or `reopen`. `POST /insights/{id}/feedback` records
   one answer per person (`helpful`, `not_helpful`, `incorrect`,
   `expected`) with an optional note. `GET /insights/mutes` and
   `DELETE /insights/mutes?subtype=…` manage mutes; removing a mute
   reopens the insights it hid.

#### Rules and safeguards

- Insights are computed only from the person's own records and never
  change them.
- Evidence amounts are Money objects under `evidence.amounts`; rule
  thresholds are documented in ADR-046.
- `title` and `body` stay English; clients localize by `message_code`.
- Savings suggestions never mention investments, use only the person's
  own records, cite them in `evidence_refs`, and state whether the amount
  is a saving, an upper bound (`saving_up_to`) or only a cost.
- Seasonality: a candidate no more than 25% above the same period in one
  of up to 3 earlier years is not recorded; with under 12 months of
  history the rules behave as before. Currencies are judged separately.
  False-positive controls (minimum history, mutes, fingerprints) still
  apply.

#### Web

`/insights`, `/insights/:insightId` (the same page with one highlighted).
Files: `web/src/features/insights/pages/InsightsPage.tsx`,
`web/src/features/insights/api.ts`,
`web/src/features/insights/components/SavingsDetails.tsx` (horizon,
calculation, assumptions, trade-offs), `components/WhyThis.tsx` ("Why am I
seeing this"), `savings.ts`, `notes.ts`, `explain.ts` (code wording).

#### Mobile

Insights tab `/insights`, `/insights/{id}` (with the savings estimate and
"Why you see this" sections), `/insights/mutes`. Files:
`mobile/lib/features/insights/presentation/*` (`insight_sections.dart`),
`mobile/lib/features/insights/domain/insight_explanations.dart`,
`mobile/lib/features/insights/data/insights_api.dart`.

#### Data

`insights`, `insight_feedback`, `insight_mutes`.

#### Background work

`insights.generate_all` (daily), `insights.generate` (per person).

#### Limits and not yet available

Seasonality covers `unusual_amount`, `category_spike`, the spending part
of `cash_flow_change` and `category_above_median`; income seasonality and
`unusual_frequency` are not modelled. Fees are found only in a category
named for fees, charges or penalties. The subscription price increase and
missing recurring payment rules, and the `resolved` action, are not
covered by tests.

### 3.15 Goals

#### What a person can do

Save towards goals (emergency fund, travel, education, device, vehicle,
home, event, debt payoff, large purchase, custom) with a target, date,
starting amount, milestones and a planned contribution schedule; record
contributions and withdrawals, planned ones first and recorded later,
optionally linked to a real transaction; see a forecast of when the goal
will be reached; share the goal with friends or group members; get
reminders; and export the history.

#### How it works end to end

1. `POST /goals` creates the goal and its milestones; the owner is listed
   in `members` with role `owner`.
2. `POST /goals/{id}/contributions` (with `Idempotency-Key`) records a
   `contribution` or `withdrawal`, `planned` or `recorded`; linking a
   transaction marks it `verified`.
   `POST /goals/{id}/contributions/{contributionId}/record` turns a planned
   one into a recorded one; `POST /goals/{id}/contributions/{contributionId}/void`
   voids it. `GET /goals/{id}/contributions` pages the history.
3. Each change emits `goal.changed`; `goals.evaluate` marks reached
   milestones (25, 50, 75 and 100 % by default), moves the goal between
   active and achieved, and notifies active members once per milestone.
4. `GET /goals/{id}/forecast` returns the required pace and projected
   completion with `assumption_codes` (`exact_amounts_no_growth`,
   `recent_pace_window`, `planned_not_counted`).
5. Sharing: `POST /goals/{id}/members`,
   `PATCH /goals/{id}/members/{userId}` (role `contributor` or `viewer`),
   `DELETE /goals/{id}/members/{userId}`. Each member chooses how their
   contributions show to others: `amounts`, `percent_only` or `hidden`.
   `goals.notify_member` tells a new member.
6. Lifecycle: `POST /goals/{id}/pause`, `resume`, `achieve`, `cancel`, and
   `DELETE /goals/{id}` (archive, history kept). `PATCH /goals/{id}`
   changes only the fields sent and never rewrites contributions.
7. `GET /goals/{id}/export` returns CSV. `goals.reminders` (every 6 hours)
   sends contribution reminders when enabled.

#### Rules and safeguards

- A transaction can back only one contribution (409 `DUPLICATE`,
  `transaction_already_counted`); a withdrawal cannot exceed the amount
  saved (`withdrawal_exceeds_saved`); contributions go to active goals
  only (`goal_inactive`).
- Members never see other members' ledger references. Hidden
  contributions still count in progress.
- Only the owner manages members; the owner cannot leave
  (`owner_cannot_leave`). Members choose their own visibility
  (`member_controls_visibility`).
- Fair-use cap: 200 open goals.

#### Web

`/goals`, `/goals/new`, `/goals/:goalId`, `/goals/:goalId/edit`. Files:
`web/src/features/goals/pages/*`.

#### Mobile

`/goals`, `/goals/new`, `/goals/{id}`, `/goals/{id}/edit`. Files:
`mobile/lib/features/goals/presentation/*`
(`contribution_form_screen.dart`, `record_contribution_sheet.dart`,
`goal_export_screen.dart`).

#### Data

`goals`, `goal_members`, `goal_contributions`, `goal_milestones`.

#### Background work

`goals.evaluate`, `goals.notify_member`, `goals.reminders`; `goal`
notifications.

#### Limits and not yet available

Forecasts assume no growth or interest.

### 3.16 Friends and social

#### What a person can do

Find a person by their exact username (only if they opted in), find
people from their own contacts without uploading them (only people who
also opted in), send, accept, decline or cancel friend requests, remove a
friend, block or mute someone, and see their own blocked and muted lists.
Control whether they can be found, who may send requests and who can see
their profile.

#### How it works end to end

1. `GET /users/search?q=` matches only an exact username
   (case-insensitive, a leading `@` ignored, 3 or more characters) of
   people with `discoverable_by_username` on. Results are a minimal
   profile (display name, username, avatar) plus the caller's
   relationship. The lookup runs through a `SECURITY DEFINER` helper.
2. `POST /friend-requests` creates a request, honouring the addressee's
   `allow_friend_requests` (`everyone`, `friends_of_friends`, `nobody`).
   If the other person had already asked, their request is accepted
   instead. The worker notifies the addressee
   (`social.notify_friend_request`), linking to `/friends?tab=requests`.
3. `POST /friend-requests/{id}/accept`, `decline` or `cancel`; accepted
   requests become `user_connections`. `GET /friend-requests` and
   `GET /connections` list them; `DELETE /connections/{userId}` removes a
   friend.
4. `POST /users/{userId}/block` and `DELETE /users/{userId}/block`;
   `POST /users/{userId}/mute` mutes or unmutes (no more notifications
   from that person). `GET /blocks` and `GET /mutes` list one's own,
   newest first.
5. **Contact discovery (FRND-003).** With the `contacts_discovery`
   consent (version 2026-11-16, two-sided), the API stores
   HMAC-SHA256(pepper, SHA-256(identifier)) of the person's verified
   email and of the optional profile `phone_number` (E.164, unverified)
   in `user_contact_hashes`. The client normalizes its address book in
   memory, hashes each email and number (SHA-256) and calls
   `POST /social/contacts/match` with up to 500 hashes; the server
   re-hashes them with the pepper, matches through the SECURITY DEFINER
   `montra.match_contact_hashes`, discards the list and audits only the
   counts. Matches come back as minimal profiles with `matched_by` and the
   connection state. `GET /social/contacts/discovery` reports the state
   (available, consented, phone number, findable_by, limits). Withdrawing
   the consent deletes the hashes at once; database triggers drop them
   when the email changes or the account stops being active.

#### Rules and safeguards

- Blocks hide people both ways and are never disclosed: a blocked person
  looks absent (404). Profiles carry `muted` and `blocked_by_me` only for
  the caller's own actions.
- New accounts are not discoverable by default.
- Conflicts are coded: `already_friends`, `request_pending`;
  `requests_closed` when the addressee does not accept requests.
- Social actions share the `social` rate limit. Contact matching is also
  capped at 5 requests per person per 24 hours (429 with `Retry-After`)
  and 500 hashes per request; it answers 403 `CONSENT_REQUIRED` without
  the consent and 503 `FEATURE_NOT_CONFIGURED` where the deployment has
  it off (`SOCIAL_CONTACT_DISCOVERY_ENABLED`, `SOCIAL_CONTACT_HASH_KEY`).
- Contact lists never reach the server; stored hashes are peppered so a
  leaked table cannot be reversed by enumerating phone numbers
  (docs/PRIVACY.md "Contact discovery", docs/SECURITY.md).

#### Web

`/friends` with tabs for friends, requests and find. Find carries the
"Find friends from your contacts" card: the consent toggle with the
exact copy, the optional phone number, the Contact Picker API where the
browser has one (Chrome on Android), otherwise pasted emails/numbers or
a CSV read in the browser, WebCrypto hashing and the results with
"Add friend" / "Request sent" / "Friends". Files:
`web/src/features/social/pages/FriendsPage.tsx`,
`web/src/features/social/components/ContactDiscoveryCard.tsx`,
`web/src/features/social/contacts.ts`.

#### Mobile

Together tab `/together`, `/friends` (tabs via `?tab=`),
`/friends/blocked`, `/friends/settings`. The Find tab carries the
contact discovery section; the contacts permission (`READ_CONTACTS`,
`NSContactsUsageDescription`) is requested only after consent and a tap
on Find (`flutter_contacts`, read-only), with an explicit denied state.
Files: `mobile/lib/features/social/presentation/*`,
`mobile/lib/features/social/domain/contact_hashing.dart`,
`mobile/lib/features/social/data/contacts_source.dart`.

#### Data

`profiles` (with `phone_number`), `friend_requests`, `user_connections`,
`user_blocks`, `user_mutes`, `user_contact_hashes`.

#### Background work

`social.notify_friend_request`.

#### Limits and not yet available

No personal friend invite links. Phone numbers are not verified (no
SMS), so a match by phone means "someone entered this number". Declining
a friend request is not covered by backend tests.

### 3.17 Groups

#### What a person can do

Create a group for a household, roommates, a trip, an event, friends or
anything else; invite people by link or username; approve join requests
when the group asks for approval; make members admins; transfer
ownership; choose how much group activity to be notified about; see the
group's activity; archive, restore or delete the group. Households can
also share accounts read-only, and groups can have shared budgets and
goals.

#### How it works end to end

1. `POST /groups` sets the type, currency, default split method, debt
   simplification, `require_join_approval`, `allow_member_invites`, and
   for trips the destination and dates. The creator is the `owner`.
2. **Invitations.** `POST /groups/{id}/invitations` with `kind: link`
   returns a `token` and a `share_url` once (expiry 1 to 30 days, default
   7; optional `max_uses`), or `kind: username` for one person.
   `GET /groups/{id}/invitations` lists them;
   `DELETE /groups/{id}/invitations/{invitationId}` revokes one.
3. **Joining by link.** The link is `/groups/join#token=…`; the token
   stays in the URL fragment, never in a path, query or log. The page
   posts it to `POST /group-invitations/preview` (group name, type,
   member count, who invited, whether approval is needed) and then
   `POST /group-invitations/accept`: 200 with the group, or 202 with a
   pending join request when the group requires approval. Username
   invitations are listed in `GET /group-invitations` and accepted or
   declined by ID.
4. **Direct adds and requests.** `POST /groups/{id}/members` adds a
   discoverable username or a friend's `user_id`.
   `POST /groups/{id}/join-requests` asks to join; admins see
   `GET /groups/{id}/join-requests` and approve or decline. The worker
   notifies admins (`groups.join_requested`).
5. **Members.** `PATCH /groups/{id}/members/{userId}` changes a role
   (admins) or one's own `notification_level` (`all`, `important`,
   `none`). `DELETE /groups/{id}/members/{userId}` removes a member
   (admins) or leaves (oneself). `POST /groups/{id}/transfer-ownership`.
6. **Settings and lifecycle.** `PATCH /groups/{id}` with `version`
   (currency fixed once expenses exist). `POST /groups/{id}/archive`
   makes the group read-only and pauses its recurring bills;
   `POST /groups/{id}/restore`. `DELETE /groups/{id}?confirm=true` needs
   settled balances, revokes open invitations and keeps records in
   members' history.
7. **Activity.** Every change writes `group_activity_events` with an
   enumerated `kind` and a summary of IDs and names (never amounts or
   sentences). `GET /groups/{id}/activity` lists them;
   `groups.notify_activity` fans notifications out by each member's
   level.
8. **Trips.** `groups.trip_reminders` (hourly, local daytime) tells
   members when a trip starts and when it ended with open balances.

#### Rules and safeguards

- Non-members get 404 for every group resource. RLS uses
  `is_group_member` and `is_group_admin`.
- Leaving needs a zero balance (`balance_open`); the owner transfers
  ownership first (`transfer_ownership_first`). Admins may remove a member
  with an open balance; that member's records and balance stay
  (`member_status: removed`).
- Coded conflicts: `already_member`, `join_request_pending`,
  `invitation_used`, `group_archived`, `group_not_archived`. Links between
  people who blocked each other answer 410.
- Invitation tokens are stored hashed and accepted only from request
  bodies (ADR-038).

#### Web

`/groups`, `/groups/new`, `/groups/join`, `/groups/:groupId`,
`/groups/:groupId/settings`. Files: `web/src/features/groups/pages/*`.

#### Mobile

`/groups`, `/groups/new`, `/groups/join`, `/groups/{id}`,
`/groups/{id}/settings`, `/groups/{id}/activity`. Files:
`mobile/lib/features/groups/presentation/*`. Join links need a signed-in
user; a signed-out person signs in first and lands on the link.

#### Data

`groups`, `group_members`, `group_invitations`, `group_join_requests`,
`group_activity_events`; household sharing on `financial_accounts`.

#### Background work

`groups.notify_activity`, `groups.join_requested`,
`groups.trip_reminders`.

#### Limits and not yet available

Invite-link expiry and max uses are not covered by backend tests, nor are
two of the six group types.

### 3.18 Group money

#### What a person can do

Add shared expenses split equally, by exact amounts, percentages, shares
or items, with one or several payers and in a foreign currency if
needed; comment on and dispute expenses; see who owes whom (original
debts and a simplified set); record settlements and have the other person
confirm them; record one's own part in a personal account; set up
recurring shared bills; save a percentage or shares split under a name
("Rent: 40/30/30") and reuse it on later expenses; and see a group report
or export the expenses.

#### How it works end to end

1. **Expense.** `POST /groups/{id}/expenses` (with `Idempotency-Key`)
   with amount, payers, `split_method` (`equal`, `exact`, `percentage`,
   `shares`, `itemized`), participants and optional items. The split is
   computed exactly in minor units with deterministic remainders
   (`internal/domain/split`). Payers must add up to the amount; a single
   payer may leave the amount out.
2. **Foreign currency.** Send `original_amount`, `original_currency` and
   either `fx_rate` (manual) or `fx_rate_source: lookup` (Montra's rate
   for the expense date). The group amount is computed by the server.
3. **Personal records.** With `payer_account_id`, or later with
   `POST /groups/{id}/expenses/{expenseId}/my-record`, a payer records the
   payment in their own account; only their share counts as their
   spending. These linked transactions change only through the group:
   `groups.sync_expense` and `groups.sync_settlement` apply later edits,
   deletes and voids as `system` (ADR-036).
4. **Edit and history.** `PATCH /groups/{id}/expenses/{expenseId}` sends
   the full expense with `version`; each edit is kept in
   `group_expense_revisions`. `DELETE` marks it deleted.
   `POST …/comments` adds a comment; `POST …/disputes` disputes it and
   `POST /groups/{id}/disputes/{disputeId}/resolve` resolves or withdraws.
   `GET /groups/{id}/expenses` pages newest first with filters.
5. **Balances.** `GET /groups/{id}/balances` returns per member: paid,
   share, confirmed settlements, `net` (positive means owed), pending
   reported payments, `original_debts` and `simplified`. Only confirmed
   settlements count. `GET /groups/{id}/settlement-suggestions` proposes
   payments (it never changes records and is not a payment).
6. **Settlements.** `POST /groups/{id}/settlements` (with
   `Idempotency-Key`; `state: paid` by default, or `proposed`). Actions
   with `version`: `mark-paid` (payer), `confirm` (payee), `dispute`,
   `void` (reason required), `record` and `unlink` (one's own account
   record) and `correct` (voids and replaces). Statuses: `proposed`,
   `user_reported_paid`, `confirmed`, `disputed`, `voided`.
7. **Recurring shared bills.** `POST /groups/{id}/recurring-expenses`
   (with `Idempotency-Key`) stores a schedule, amount, split template and
   `auto_add`. `recurring.generate` adds due ones once; any active member
   can add an occurrence by hand
   (`…/occurrences/{occurrenceId}/add`, idempotent) and the creator or
   admins can skip one. `pause`, `resume`, `stop`; edits need `version`.
8. **Reports.** `GET /groups/{id}/reports` (totals by category, member and
   month, plus a trip summary); `GET /groups/{id}/export` returns CSV.
9. **Saved splits.** `POST /groups/{id}/split-presets` (with
   `Idempotency-Key`) saves a name, `split_method` (`percentage` or
   `shares`) and each person's value. Any member can save one and use
   them all; its creator or a group admin renames it, changes it
   (`PATCH`, with `version`) or deletes it (`DELETE ?version=`). A preset
   only fills in the add-expense form, and the expense is validated and
   split as usual. A percentage preset with someone who has left comes
   back `usable: false` (`unusable_reason: member_left`).

| Endpoint | Purpose |
|---|---|
| `GET /groups/{id}/expenses`, `POST /groups/{id}/expenses`, `GET /groups/{id}/expenses/{expenseId}`, `PATCH /groups/{id}/expenses/{expenseId}`, `DELETE /groups/{id}/expenses/{expenseId}` | Expenses |
| `POST /groups/{id}/expenses/{expenseId}/comments`, `POST /groups/{id}/expenses/{expenseId}/disputes`, `POST /groups/{id}/disputes/{disputeId}/resolve` | Comments and disputes |
| `POST /groups/{id}/expenses/{expenseId}/my-record` | Record one's own payment |
| `GET /groups/{id}/balances`, `GET /groups/{id}/settlement-suggestions` | Who owes whom |
| `GET /groups/{id}/settlements`, `POST /groups/{id}/settlements`, `GET /groups/{id}/settlements/{settlementId}` | Settlements |
| `POST /groups/{id}/settlements/{settlementId}/mark-paid`, `POST /groups/{id}/settlements/{settlementId}/confirm`, `POST /groups/{id}/settlements/{settlementId}/dispute`, `POST /groups/{id}/settlements/{settlementId}/void`, `POST /groups/{id}/settlements/{settlementId}/record`, `POST /groups/{id}/settlements/{settlementId}/unlink`, `POST /groups/{id}/settlements/{settlementId}/correct` | Settlement actions |
| `GET /groups/{id}/recurring-expenses`, `POST /groups/{id}/recurring-expenses`, `GET /groups/{id}/recurring-expenses/{ruleId}`, `PATCH /groups/{id}/recurring-expenses/{ruleId}` | Recurring shared bills |
| `POST /groups/{id}/recurring-expenses/{ruleId}/pause`, `POST /groups/{id}/recurring-expenses/{ruleId}/resume`, `POST /groups/{id}/recurring-expenses/{ruleId}/stop`, `POST /groups/{id}/recurring-expenses/{ruleId}/occurrences/{occurrenceId}/add`, `POST /groups/{id}/recurring-expenses/{ruleId}/occurrences/{occurrenceId}/skip` | Recurring actions |
| `GET /groups/{id}/reports`, `GET /groups/{id}/export` | Report and CSV |
| `GET /groups/{id}/split-presets`, `POST /groups/{id}/split-presets`, `PATCH /groups/{id}/split-presets/{presetId}`, `DELETE /groups/{id}/split-presets/{presetId}` | Saved splits |

#### Rules and safeguards

- Montra never moves money. Settlements are `user_reported`, and only the
  payee's confirmation counts them in balances.
- Splits must add up (`split_mismatch`, `payers_total_mismatch`,
  `items_exceed_total`); a conversion below the smallest unit is
  `converted_too_small`; a lookup without a rate is `fx_rate_unavailable`.
- Settlement conflicts are coded (`settlement_voided`,
  `settlement_not_confirmable`, `settlement_not_disputable`, ...).
- Group records are append-only for the API role where history matters
  (settlements, comments, revisions, disputes, activity).
- A shared recurring bill whose people left answers
  `recurring_member_inactive`; one already added or skipped answers 409
  `occurrence_already_handled`.
- CSV exports are formula-safe.
- Saved splits: at most 20 per group (`record_limit_reached`), names
  1 to 60 characters and unique in the group regardless of case, percentages
  must add up to exactly 100 (`percentages_must_total_100`), shares are
  whole numbers from 1 to 1,000,000, and everyone in one must be a current
  member. They are part of the creator's data export.

#### Web

`/groups/:groupId/expenses`, `/groups/:groupId/expenses/new`,
`/groups/:groupId/expenses/:expenseId`,
`/groups/:groupId/expenses/:expenseId/edit`, `/groups/:groupId/balances`,
`/groups/:groupId/settlements/:settlementId`,
`/groups/:groupId/recurring`, `/groups/:groupId/reports`. Files:
`web/src/features/group-money/pages/*`. The add and edit expense forms
have a "Use a saved split" picker, a "Save this split" button for
percentage and shares splits, and a "Manage saved splits" dialog
(`components/SplitPresetBar.tsx`). Saved splits are web only so far.

#### Mobile

`/groups/{id}/expenses`, `/groups/{id}/expenses/new`,
`/groups/{id}/expenses/{expenseId}`, `/groups/{id}/expenses/{expenseId}/edit`,
`/groups/{id}/balances`, `/groups/{id}/settlements`,
`/groups/{id}/settlements/new`, `/groups/{id}/settlements/{settlementId}`,
`/groups/{id}/recurring`, `/groups/{id}/recurring/new`,
`/groups/{id}/recurring/{ruleId}`, `/groups/{id}/reports`. Files:
`mobile/lib/features/group_money/presentation/*`.

#### Data

`group_expenses`, `group_expense_payers`, `group_expense_shares`,
`group_expense_items`, `group_expense_item_shares`,
`group_expense_comments`, `group_expense_revisions`, `group_disputes`,
`settlements`, `recurring_rules` and `recurring_occurrences` (shared
bills), `group_split_presets` and `group_split_preset_members` (saved
splits; values stored as basis points or weights), linked `transactions`.

#### Background work

Outbox `group_expense.*` and `settlement.changed` drive
`groups.sync_expense`, `groups.sync_settlement`,
`groups.notify_activity` and `budgets.evaluate` (group budgets);
`recurring.generate` adds shared bills.

#### Limits and not yet available

No payment initiation or provider verification (`provider_verified` is
reserved). Group-to-group transfers do not exist.

### 3.19 Communities, posts and comments

#### What a person can do

Create or join public, private (approval needed) or invite-only
communities; post discussions, questions, resources (links) and polls,
with up to four images each (alt text encouraged); comment and reply; react; vote; mention people; invite by link or
username; and, as an owner or moderator, manage members, approvals and
settings.

#### How it works end to end

1. `POST /communities` (name, URL name `slug`, description, rules,
   topics, visibility). `GET /communities` lists them;
   `GET /communities/{ref}` accepts an ID or slug. `PATCH /communities/{id}`
   with `version`; `POST /communities/{id}/archive`,
   `POST /communities/{id}/restore`,
   `POST /communities/{id}/transfer-ownership`.
2. **Membership.** `POST /communities/{id}/join` joins a public community
   or asks to join a private one (the worker notifies moderators with
   `communities.notify_membership`). Moderators approve or reject with
   `POST /communities/{id}/members/{userId}/approve` or `reject`;
   `GET /communities/{id}/members`; the owner promotes moderators with
   `PATCH /communities/{id}/members/{userId}`. `POST /communities/{id}/leave`.
3. **Invitations.** `POST /communities/{id}/invitations` (link or
   username; the token and `share_url` are shown once).
   `POST /community-invitations/preview` and
   `POST /community-invitations/accept` take the token in the body;
   username invitations are accepted or declined by ID and notify the
   invitee (`communities.notify_invitation`). Moderators list and revoke
   with `GET /communities/{id}/invitations` and
   `DELETE /communities/{id}/invitations/{invitationId}`.
4. **Posts.** `POST /communities/{id}/posts` (kind `discussion`,
   `question`, `resource` with `link_url`, `poll` with options). The feed
   `GET /communities/{id}/posts` sorts `new`, `top` or `active`, searches
   with `q` and pages by cursor. `GET /posts/{id}` returns the post with
   comments; `PATCH /posts/{id}` and `DELETE /posts/{id}` for the author.
5. **Images (STOR-010).** The author uploads each image with the files
   flow (§2.10, purpose `community_media`: JPEG, PNG or WebP, 15 MiB,
   private storage) and sends `images: [{file_id, alt_text?}]` (up to 4,
   in order) with the post. On `PATCH /posts/{id}` (published posts only)
   a list replaces the images, `[]` removes them and leaving `images` out
   keeps them; images taken off a post, and all images of a deleted post,
   go to the durable `files.delete` job. Posts return `images`
   (`file_id`, `position`, `alt_text`, `content_type`, `width`, `height`)
   and `image_count`; clients read each image with
   `GET /files/{file_id}/access` (short-lived signed URL). Reports of a
   post carry its `images` in the moderator and staff queues.
6. **Comments and reactions.** `POST /posts/{id}/comments` (with an
   optional parent for replies), `PATCH /comments/{id}`,
   `DELETE /comments/{id}`; `POST /posts/{id}/reactions`,
   `DELETE /posts/{id}/reactions/{kind}` and the same for comments
   (`like`, `helpful`, `insightful`, `support`).
   `POST /posts/{id}/poll/votes` replaces one's previous vote; results are
   aggregate only.
7. Comments notify the post author and, for replies, the author of the
   parent comment (`communities.notify_comment`);
   `@username` mentions notify up to 10 people
   (`communities.notify_mentions`).

#### Rules and safeguards

- Text is plain text, cleaned of control and invisible formatting
  characters (`internal/domain/textsafe`). Card numbers, CVVs, PINs, OTPs
  and passwords are refused (`contains_secret`). Links must be public
  `https` URLs; new accounts cannot share links on their first day.
- Daily caps over a rolling 24 hours: posts 20 (3 in an account's first
  day), comments 300 (30), communities 3. Beyond them: 429 with
  `daily_cap` and `retry_at`.
- Invite-only communities are invisible to non-members (404). Hidden
  comments are visible only to their author, moderators and staff;
  removed and deleted content has no text for anyone.
- Only moderators can label a post `verified_guidance`.
- **Who sees a post's images** follows the post (RLS
  `app_files_community_read` through `montra.can_view_community_media`,
  re-checked on every signed download): published — everyone who may see
  the community's content, except people who blocked or were blocked by
  the author; hidden — the author and moderators/staff; removed —
  moderators and staff only (the author's post shows `image_count` with
  no `images`; they keep their own upload as its owner); deleted —
  nobody. Restoring the post restores access. `image_count` larger than
  `images` means moderators withheld them.
- An image must be the author's own ready `community_media` upload and
  belong to one post only: 422 `media_file_invalid`, 409
  `media_not_ready`, 409 `media_in_use`, and validation codes
  `too_many` (4), `duplicate_image` and the alt-text codes (300
  characters, plain text). With malware scanning on, an image that is not
  clean answers 409 `file_scan_pending`, `file_infected` or
  `file_scan_failed`.
- **Location:** the clients scale photos down and strip metadata before
  upload; the server does not trust that and refuses (does not rewrite)
  an image whose Exif GPS block or XMP records a location: 422
  `UNSUPPORTED_MEDIA_TYPE` with `location_metadata`
  (`internal/files/location.go`). Orientation-only Exif passes.
- Guard triggers stop self-promotion and self-unbanning at the database
  level (ADR-044). Every validation detail has a stable code for
  localization.

#### Web

`/communities`, `/communities/new`, `/communities/join`,
`/communities/:communityRef`, `/communities/:communityRef/settings`,
`/posts/:postId`. Files: `web/src/features/communities/pages/*`.
Post images: the composer and edit form add up to four JPG/PNG/WebP
images, uploaded at once (`shared/files` prepares them) with a per-image
state, error and retry (location, malware-scan and attach codes are
localized on the image), move earlier/later and remove buttons, and an
alt-text field with a gentle, non-blocking prompt
(`components/PostImagesEditor.tsx`, `useImageDrafts.ts`). Feed cards and
the post page show a 1–4 grid without layout shift, loaded as `data:`
URLs through `shared/files/preview.ts` (CSP), with an "Image N of M"
alt fallback, skeleton and retry (`PostImages.tsx`), and an accessible
lightbox (`ImageLightbox.tsx`: arrow keys, Escape, focus return,
caption). Withheld images show "N images hidden/removed by moderators";
moderators see labels on hidden and removed posts and the images of
reported posts in the report queue.

#### Mobile

`/communities`, `/communities/new`, `/communities/join`,
`/communities/{ref}`, `/communities/{ref}/settings`,
`/communities/{ref}/members`, `/posts/{id}`. Files:
`mobile/lib/features/communities/presentation/*`
(`post_composer_screen.dart`, `post_screen.dart`). Post images: the
composer and edit screens add up to four images through `ImagePreparer`
and `FileUploader` (purpose `community_media`), with per-image upload and
"checking for malware" states, localized errors and retry, move up/down,
remove and optional alt text (`post_image_editor.dart`); feed and post
show a 1–4 grid with alt-text semantics and a full-screen viewer with
zoom and captions (`community_images.dart`); withheld counts, moderator
labels and reported images in the moderation screen. Tested at 200 %
text in English and Hindi.

#### Data

`communities`, `community_members`, `community_invitations`,
`community_posts`, `community_post_media` (post, file, position, alt
text; one post per file; migration 000032), `community_comments`,
`community_reactions`, `community_polls`, `community_poll_options`,
`community_poll_votes`; images are `files` rows with purpose
`community_media`. The data export lists them (`files.json`,
`community_post_media.json`); account deletion purges the files and
deletes the links with the posts' text.

#### Background work

`communities.notify_comment`, `communities.notify_membership`,
`communities.notify_mentions`, `communities.notify_invitation`;
`files.delete` removes the images of deleted posts and images taken off
a post.

#### Limits and not yet available

Images only (no video or GIF animation; HEIC is not accepted); images on
comments are not available. A removed post's images stay stored (for
restore or appeal) until the author deletes the post or their account.
Community archive, ownership transfer, pinned posts and post search are
not covered by backend tests.

### 3.20 Challenges

#### What a person can do

Start or join savings challenges (no-spend days, savings streaks, grocery
budget, meal planning, travel savings, custom) privately, in a group or in
a community; check in each day; choose whether to share progress and
whether to appear on the leaderboard; and see a leaderboard of
percentages.

#### How it works end to end

1. `POST /challenges` with type, metric (`days`, `streak`, `milestones`,
   `percent`), target, dates, rules and visibility (`private`, `group`,
   `community`). The creator must be an active member of the group or
   community. `GET /challenges` pages active ones first.
2. `POST /challenges/{id}/join` with `share_progress` and
   `show_on_leaderboard`; `PATCH /challenges/{id}/participation` changes
   them; `POST /challenges/{id}/leave`.
3. `POST /challenges/{id}/progress` checks in for a day; re-sending a date
   corrects it. Streaks are computed by the challenges domain logic.
4. `challenges.notify_milestone` sends one notice at halfway;
   `challenges.notify_completed` on completion.
5. `GET /challenges/{id}/leaderboard` shows opted-in participants as
   percentages only. `PATCH /challenges/{id}` (creator, with `version`)
   and `POST /challenges/{id}/cancel` (creator or the community's
   moderators).

#### Rules and safeguards

- Progress is private unless shared and never monetary.
- The leaderboard is mutual: someone who has not opted in cannot see it
  (`leaderboard_opt_in_required`).
- `public` challenges can be created only by Montra staff; others are
  told to share through a group or community.
- Daily cap: 10 new challenges.

#### Web

`/challenges`, `/challenges/new`, `/challenges/:challengeId`. Files:
`web/src/features/challenges/pages/*`.

#### Mobile

`/challenges`, `/challenges/new` (optionally `?group_id=`),
`/challenges/{id}`, `/challenges/{id}/edit`. Files:
`mobile/lib/features/challenges/presentation/*`.

#### Data

`challenges`, `challenge_participants`, `challenge_progress_events`.

#### Background work

`challenges.notify_milestone`, `challenges.notify_completed`.

#### Limits and not yet available

Not every challenge type is covered by tests.

### 3.21 Moderation and appeals

#### What a person can do

Report posts, comments, profiles, groups or communities; see what they
reported and any moderation decision about themselves; and appeal a
decision within 30 days. Community moderators work a report queue and
take actions; Montra staff handle platform-wide reports, sanctions and
appeals.

#### How it works end to end

1. `POST /posts/{id}/reports` or `POST /content-reports` (target type and
   reason: `spam`, `abuse`, `harassment`, `scam`, `impersonation`,
   `misinformation`, `privacy`, `other`). `GET /content-reports` lists
   one's own reports.
2. `moderation.reported` notifies the community's moderators. Once three
   different people report the same published content, it is hidden
   pending review.
3. Community moderators use `GET /communities/{id}/moderation/reports`,
   `GET /communities/{id}/moderation/actions` and
   `POST /communities/{id}/moderation/actions` (`hide`, `remove`,
   `restore`, `pin`, `unpin`, `lock`, `unlock`, `warn`, `restrict`,
   `ban`, `unban`, `dismiss_report`, `escalate`), and
   `GET /communities/{id}/moderation/appeals`.
4. Staff use `GET /moderation/reports`, `GET /moderation/actions`,
   `POST /moderation/actions` (account sanctions, community suspensions,
   dismissing group reports) and `GET /moderation/appeals`.
5. `POST /moderation/actions/{id}/reverse` reverses an action.
   `moderation.actioned` notifies the affected person.
6. The affected person reads `GET /me/moderation` and
   `GET /me/moderation/appeals`, and appeals with
   `POST /moderation/actions/{id}/appeals`. Another moderator or staff
   decides with `POST /moderation/appeals/{id}/decide` (`upheld` keeps the
   action, `overturned` reverses it); `moderation.appeal_decided` notifies
   the appellant.

#### Rules and safeguards

- Moderators act only on their community's content and members, never on
  their own content (`own_content`); the owner cannot be banned.
- An appeal must be decided by someone other than the moderator who acted
  (`appeal_needs_other_moderator`); only one open appeal per action
  (`appeal_pending`); the window is 30 days (`appeal_window_passed`).
- Reports: 20 per person per day; reporting the same thing twice answers
  409 `already_reported`. Reporters never see who is reported or the
  preview; moderators do.
- Actions are audited and reversible; the moderator's identity is never
  shown to the appellant.

#### Web

`/communities/:communityRef/moderation`, `/settings/moderation` (own
decisions, appeals and reports), `/staff/moderation` (staff only). Files:
`web/src/features/communities/pages/CommunityModerationPage.tsx`,
`web/src/features/moderation/pages/*`.

#### Mobile

`/communities/{ref}/moderation`, `/moderation`. Files:
`mobile/lib/features/communities/presentation/community_moderation_screen.dart`,
`mobile/lib/features/moderation/presentation/my_moderation_screen.dart`.
Staff screens are web-only.

#### Data

`community_reports`, `moderation_actions`, `moderation_appeals`.

#### Background work

`moderation.reported`, `moderation.actioned`,
`moderation.appeal_decided`.

#### Limits and not yet available

Moderation response targets and appeal ownership are owner decisions
still open. Pin, lock, unban and escalation actions are not covered by
backend tests.

### 3.22 Notifications

#### What a person can do

See notifications in an in-app centre with an unread badge; mark them
read or unread, archive them or mark all read; choose per category and
channel (in-app, email, browser push, mobile push) what to receive, with
per-group overrides; receive non-urgent email as a daily or weekly
digest; set quiet hours; turn on browser notifications; turn on phone
notifications on a device (and see and remove the phones and browsers
registered on the account); and unsubscribe from optional email with one
click.

#### How it works end to end

1. A feature (usually a worker job) calls `notifications.Create`, which
   inserts the in-app row (deduplicated by key) and one delivery plus one
   `notifications.deliver` job per enabled external channel.
2. `notifications.deliver` honours preferences and quiet hours
   (`quiet_hours_start` and `quiet_hours_end` in the person's time zone):
   inside quiet hours the delivery is rescheduled for when they end,
   except critical and security notifications. Email goes
   through SMTP (or the dev mailbox), browser push through Web Push with
   VAPID and end-to-end encrypted payloads (RFC 8291), mobile push through
   FCM HTTP v1 (`notification` title and body, `data` with
   `notification_id`, `deep_link` and `category` only, a per-category
   collapse key and the Android channel `montra_default`). Endpoints a
   push service reports as gone are disabled; for a phone
   (`UNREGISTERED`) the person also gets an in-app `system` notification
   pointing at the settings.
3. **Digests.** `PATCH /me/preferences {"email_digest": "daily" |
   "weekly" | "off"}` sets the account cadence; a category's `digest`
   overrides it. The hourly `notifications.digest_scan` finds people whose
   local time is 08:00 and queues `notifications.digest_send` (weekly on
   Mondays). High-priority, security and account email is never held.
4. **Centre.** `GET /notifications`, `GET /notifications/unread-count`,
   `PATCH /notifications/{notificationId}` (read, unread, archive),
   `POST /notifications/read-all`.
5. **Preferences.** `GET /notifications/preferences` and
   `PATCH /notifications/preferences` (items with category, channel,
   optional `group_id`, `enabled`, `digest`). Security and account items
   are `locked`.
6. **Browser push.** `GET /notifications/push-config` says whether the
   server can send and gives the public VAPID key. The browser subscribes
   and registers with `POST /me/push-endpoints`; `GET /me/push-endpoints`
   lists devices (never URLs or keys); `DELETE /me/push-endpoints/{endpointId}`
   removes one.
7. **Unsubscribe.** Optional emails link to
   `<web>/unsubscribe#token=…`; the page posts the token to
   `POST /notifications/unsubscribe` without sign-in and gets the category
   and channel turned off, or 410 for an invalid or expired link.
8. **Mobile push (MOB-005).** The Flutter app initialises Firebase
   Messaging only when built with `--dart-define=PUSH_ENABLED=true` and
   real Firebase files (the committed ones are placeholders for the
   project `montra-placeholder`, detected at runtime). "Turn on push" in
   Settings → Notifications explains what is sent *before* the phone's
   permission prompt (Android 13+ `POST_NOTIFICATIONS`, iOS alerts); the
   token is then registered with `POST /me/push-endpoints` (`kind: fcm`,
   device model and app version as the label), re-registered when FCM
   rotates it, and removed when the person turns push off or signs out.
   `GET /notifications/push-config` `fcm.available` tells the app whether
   the server can send at all. A tapped notification is re-read from the
   API (`PATCH … read: true`) and opened through the centre's route
   mapping, so payload text is never trusted; a message that arrives while
   the app is open refreshes the badge and shows a banner with the
   server's title.

#### Rules and safeguards

- Notifications to other people are written only by worker jobs.
- Titles and bodies never contain amounts, currency symbols, merchants or
  descriptions; deep links carry IDs only and authorization is checked
  again when opened.
- Web Push posts only to HTTPS endpoints on an allow-list of browser push
  services. Push subscriptions and tokens are encrypted at rest.
- Push payloads carry identifiers only; the apps re-read the notification
  before showing or opening it, and a deep link opened from a notification
  goes through the normal sign-in and authorization checks.
- Unsubscribe tokens are HMAC-signed, expire (60 days) and cannot turn
  off security or account email (`always_on_category`).

#### Web

`/notifications`, `/settings/notifications`, `/unsubscribe` (public), a
bell in the shell. Files: `web/src/features/notifications/pages/*`.

#### Mobile

`/notifications`, `/notifications/settings`; the unread badge is on the
Profile tab. The settings start with the phone-notifications card
(`push_card.dart`: not available in this build / off with "Turn on push" /
blocked with a link to the system settings / on with the account's phones
and browsers). Files: `mobile/lib/features/notifications/presentation/*`
(`notification_bell.dart`, `push_card.dart`), `mobile/lib/core/push/*`
(`PushService`, the `PushMessaging` plugin abstraction and its Firebase
implementation), `mobile/lib/app/push_handlers.dart` (taps and
foreground messages).

#### Data

`notifications`, `notification_preferences`, `notification_deliveries`,
`push_endpoints`, `user_preferences` (digest and quiet hours).

#### Background work

`notifications.deliver`, `notifications.digest_scan`,
`notifications.digest_send`, plus every `*.notify_*` job that creates
notifications.

#### Limits and not yet available

Mobile push is built and tested against a local FCM stand-in
(`backend/tests/api/push_fcm_test.go`), but sending to real phones needs
the owner's Firebase project, service-account key, `google-services.json`,
APNs key and `GoogleService-Info.plist` (docs/DEPLOYMENT.md §5.2); until
then the app shows "Phone notifications are not set up". The iOS project
was not built here (no Xcode). Web push needs the owner's VAPID keys. Live
SMTP, VAPID and FCM delivery has not been verified. Mark-read, archive and
read-all are not covered by backend tests.

### 3.23 Integrations

#### What a person can do

See which bank-data providers Montra might support and why none is
available yet. The framework for connecting a provider safely exists, but
**no provider is enabled**, so no one can connect a bank today.

#### How it works end to end

1. `GET /integrations` returns the registry with an honest `status`
   (`available`, `not_configured`, `unavailable`) and reason, plus the
   person's connections. Today the only entry is "Account Aggregator
   (India)", `unavailable`: it needs an approved partner, FIU registration
   and legal review.
2. When an adapter is registered (only with real credentials; tests use a
   sandbox adapter), connecting works like this:
   `POST /integrations/{ref}/connect` with an account and
   `consent_confirm: true` returns an `authorize_url`. The person approves
   at the provider; Montra never asks for bank credentials. The provider
   redirects to the web page `/integrations/{provider}/callback`, which
   calls `GET /integrations/{ref}/callback?state&code`. The state is
   random, hashed, bound to the user and single use (410 otherwise).
3. `POST /integrations/{ref}/sync` queues `integrations.sync` (202; 409
   `sync_running` while one runs). Syncs fetch cursor pages, map items to
   transactions by stable external ID, update pending to posted, void
   reversals, never re-create items the person deleted and skip currency
   mismatches. `GET /integrations/{ref}/status` shows the connection and
   its last 20 runs.
4. `integrations.schedule` (every 30 minutes) starts scheduled syncs every
   6 hours, expires consents (and notifies), and fails runs abandoned for
   more than 2 hours.
5. `POST /webhooks/{provider}` accepts signed provider events (at most
   256 KiB): valid ones are stored and queued (`integrations.webhook`),
   duplicates acknowledged, invalid or stale ones quarantined (401).
6. `DELETE /integrations/{ref}?confirm=true[&delete_data=true]` revokes
   at the provider, deletes tokens and can void imported transactions.

#### Rules and safeguards

- No SMS reading, notification scraping, screen scraping or payment
  initiation, ever.
- Provider tokens and webhook payloads are encrypted with per-row
  associated data and never returned. The API role can only insert into
  the webhook inbox and queues work through a narrow definer helper.
- Every connection has a recorded `integration` consent with purpose,
  scope and expiry.

#### Web

`/settings/integrations`, `/settings/integrations/:provider/callback` and
`/integrations/:provider/callback`. Files:
`web/src/features/integrations/pages/IntegrationsPage.tsx`,
`IntegrationCallbackPage.tsx`.

#### Mobile

`/integrations` (optionally `?account_id=`). Files:
`mobile/lib/features/integrations/presentation/integrations_screen.dart`,
`connection_screen.dart`.

#### Data

`integration_connections`, `integration_sync_runs`,
`integration_webhook_events`, `user_consents`.

#### Background work

`integrations.schedule`, `integrations.sync`, `integrations.webhook`.

#### Limits and not yet available

No real provider adapter exists. Adding one requires legal, compliance
and security review first (see `docs/INTEGRATIONS.md`). Token refresh and
the sync page cap are not covered by tests; neither client asserts the
syncing, partial and failed labels.

### 3.24 Exchange rates and multi-currency

#### What a person can do

Keep accounts, budgets, goals and subscriptions in different currencies;
record foreign purchases with their original amount; transfer between
accounts in different currencies; choose a display currency for combined
totals; look up and convert with Montra's rates; and add their own rates
when they know better.

#### How it works end to end

1. Every amount carries its currency ([2.9](#29-money-currencies-and-exchange-rates)).
   A transaction may also carry `original_amount`, `original_currency` and
   an FX fee. A cross-currency transfer records both amounts.
2. Rates live in `fx_rates`: provider rates (append-only) and the
   person's manual overrides. With `FX_PROVIDER=ecb`, `fx.refresh` fetches
   ECB reference rates every 6 hours; the default is `manual` (no feed).
3. `GET /fx/rates` lists rates; `POST /fx/rates` adds a manual rate with
   `as_of` (an instant, or a date meaning the start of that day in the
   person's time zone); `DELETE /fx/rates/{id}` removes one of one's own.
4. `GET /fx/convert?amount&from&to&policy&date` converts exactly and
   discloses the rate, its source and time. `historical` uses the latest
   rate on or before the end of the date in the person's time zone (also
   on 23- and 25-hour days); `current` uses the latest rate.
5. Analytics and the dashboard keep currencies separate and, when a
   display currency is chosen, add a converted total with the policy
   (`latest_on_or_before`) and date disclosed. Group expenses can use a
   manual rate or Montra's rate for the expense date.

#### Rules and safeguards

- Conversion results are rounded half away from zero in the target's
  minor units, and the response reports the `rounding_delta`; rates are
  plain decimals without padding.
- A date after today, or an instant more than an hour ahead, is refused
  on `body.as_of`.
- Without a rate, the answer says so (`fx_rate_unavailable`); it never
  guesses. Retired currencies are not selectable for new records.
- Changing the base currency converts nothing; it only changes the
  default for new records and what comes first on Home.

#### Web

`/settings/exchange-rates`. Files:
`web/src/features/fx/pages/ExchangeRatesPage.tsx`,
`web/src/shared/currency`.

#### Mobile

`/exchange-rates`, `/exchange-rates/new`, `/exchange-rates/convert`.
Files: `mobile/lib/features/fx/presentation/*`,
`mobile/lib/core/formatting/currencies.dart`.

#### Data

`currencies`, `fx_rates`; FX fields on `transactions`, `transfers` and
`group_expenses`.

#### Background work

`fx.refresh` (every 6 hours, only with `FX_PROVIDER=ecb`).

#### Limits and not yet available

No commercial FX provider; locally and in CI only manual rates are used.

### 3.25 Search

#### What a person can do

Search across their own transactions, merchants, accounts, groups, posts,
people (by exact username), goals, categories, bills, subscriptions,
recurring rules and budgets in one box, sorted by relevance, name or
recency, and see or clear recent searches.

#### How it works end to end

1. `GET /search?q&scope&limit&sort&save`. `q` is 2 to 100 characters;
   `scope` is `all` or one section; `limit` is per section (1 to 20).
2. Each section queries only records the caller may see: planning
   sections are the caller's own; groups and posts follow membership;
   users follow the exact-username discovery rule. `%` and `_` match
   literally.
3. With `save=true` (sent when the person submits, never while typing)
   the query goes to `search_history` with its section: every section
   search offers, the Think Twice, Lend & Borrow, Gift Register and Things
   I Own sections included (migration 000050). `GET /search/recent`
   returns the last 20; `DELETE /search/recent` clears them.

#### Rules and safeguards

- No section can leak another person's records; blocked people never
  appear.
- Too-short queries answer `query_too_short` with the minimum.

#### Web

`/search`. Files: `web/src/features/search/pages/SearchPage.tsx`.

#### Mobile

`/search`. Files: `mobile/lib/features/search/presentation/search_screen.dart`.

#### Data

`search_history`, plus the searched tables.

#### Background work

`search.index` (hourly): backfills `transactions.search_document` for rows
without one (the trigger fills it on insert and when description, notes
or merchant change), rebuilds the documents of transactions whose
merchant was renamed or merged, and records the index health
(`search_index_state.pending`, `montra_search_index_pending`).

#### Limits and not yet available

Transactions match on word prefixes through a stored `tsvector`
(`simple` configuration: description, notes, merchant name; a row the
index job has not reached yet still matches with `ILIKE`). The other
sections use case-insensitive `ILIKE` matching, not a full-text engine.

### 3.26 Profile and preferences

#### What a person can do

Edit their display name, username, bio, location text, interests and
photo; choose who can see the profile; and set preferences: base and
display currency, default account and period, language and region, time
zone, country, date and number format, week start and month start day,
theme, and accessibility (reduced motion, high contrast, text size).

#### How it works end to end

1. `GET /me` returns the account summary and profile; `PATCH /me` changes
   only the fields sent (`display_name`, `username`, `bio`,
   `coarse_location`, `interests`, `profile_visibility`,
   `discoverable_by_username`, `allow_friend_requests`, `avatar_file_id`).
2. **Photo.** Upload with purpose `avatar`, then
   `PATCH /me {"avatar_file_id": …}`; `""` removes it (the file is kept).
   Clients display it through a short-lived link from
   `GET /files/{fileId}/access`.
3. `GET /me/preferences` and `PATCH /me/preferences` read and change
   preferences. Clients apply them at once: theme, language, number and
   date formats, week start (also for weekly analytics buckets), and the
   accessibility settings ([2.14](#214-accessibility)).
4. Profile visibility is enforced in the database: `private` shows the
   profile only to the person, people in an active group with them and
   people in a pending friend request with them; `connections` adds
   friends; `public` shows it to anyone signed in. Blocks hide it both
   ways.

#### Rules and safeguards

- Usernames are validated (`username_invalid`, `username_reserved`, 409
  `username_taken`); a leading `@` is ignored. Display name is required;
  each interest is at most 40 characters.
- The avatar must be a ready file the person uploaded with purpose
  `avatar` (`avatar_file_invalid`).
- `show_achievements` is stored but not offered: nothing shows
  achievements today.

#### Web

`/settings/profile` (and `/settings`, which redirects there),
`/account`. Files: `web/src/features/settings/pages/ProfileSettingsPage.tsx`
with `ProfileCard`, `AvatarCard`, `RegionPreferencesCard`,
`AccessibilityCard`; `web/src/app/layouts/PreferencesMenu.tsx`;
`web/src/shared/theme/displayPreferences.ts`.

**Hide amounts** (web): the eye button in the sidebar and the small-screen
header (a pressed toggle) hides every money figure on this device, for using
Montra in public. `formatMoney` replaces the digits and the sign with a
fixed `••••` (never the real length) and keeps the currency symbol; chart
axis ticks are masked too; `MoneyText` drops its exact `value` attribute and
direction colours and reads "Amount hidden" to screen readers. Inputs still
show what is typed; nothing is sent to the server and exports are unchanged.
It is kept per device in localStorage (`montra.hideAmounts`) and followed
across tabs. Files: `web/src/shared/privacy/*`,
`web/src/shared/formatting/money.ts`.

#### Mobile

Profile tab `/profile`, `/profile/edit`, `/profile/preferences`. Files:
`mobile/lib/features/settings/presentation/profile_screen.dart`,
`edit_profile_screen.dart`, `preferences_screen.dart`,
`mobile/lib/core/settings/app_preferences.dart`.

#### Data

`profiles`, `user_preferences`, `files`.

#### Background work

None.

#### Limits and not yet available

Saving the date format, week start or month start from the mobile
Preferences screen is not covered by a test (onboarding covers week and
month start).

### 3.27 Help and support

#### What a person can do

Read short help topics, open a support request (support, bug, security,
privacy or feedback), follow the conversation with Montra staff, and,
when signed out, use a contact form. Public pages explain privacy,
security and terms.

#### How it works end to end

1. `POST /support/requests` with kind, subject and body returns an
   8-character `reference`. `GET /support/requests` and
   `GET /support/requests/{id}` list and read one's own.
2. `GET /support/requests/{id}/messages` and
   `POST /support/requests/{id}/messages` form a thread between the
   requester and staff.
3. A staff reply queues `support.notify_reply`, which notifies the
   requester (`account/support_reply`, link `/help/requests/{id}`)
   without the message text. Every post is audited without the text.
4. Signed-out people use `POST /support/contact` with a `contact_email`
   (202 with a reference).
5. Staff with the `support` role see `GET /support/queue` (security and
   privacy first) and change status with `PATCH /support/queue/{id}`
   (audited). `support.notify_staff` emails staff hourly with counts only.
6. `GET /legal` (public) returns the current terms and privacy versions
   and every consent type's version.

#### Rules and safeguards

- Text with card numbers, PINs, OTPs or passwords is refused
  (`contains_secret`).
- 10 requests and 10 messages per person per day (429 `daily_cap` with
  `Retry-After`); the contact form is capped at 10 per address per day
  and uses the `auth` rate limit. A closed request refuses new messages
  (`request_closed`).
- Only the requester and staff can read a thread; anyone else gets 404.

#### Web

`/help`, `/help/requests/:requestId`, `/contact` (public), `/privacy`,
`/security`, `/terms` (public), `/staff/support` (staff). Files:
`web/src/features/support/pages/*`, `web/src/features/marketing/pages/*`.

#### Mobile

`/help`, `/help/new`, `/help/requests/{id}`, `/contact` (public). Files:
`mobile/lib/features/support/presentation/*`. The staff queue is
web-only.

#### Data

`support_requests`, `support_messages`.

#### Background work

`support.notify_reply`, `support.notify_staff` (hourly).

#### Limits and not yet available

Help is five short topics: no guides, troubleshooting articles or status
link yet (the status link needs the owner's `STATUS_PAGE_URL`). The AI
disclosure page waits for AI.

### 3.28 Privacy: consents, export, deletion and deactivation

#### What a person can do

See and change optional consents; download a full copy of their data;
deactivate the account (reversible by signing in again); or schedule
deletion with a 7-day grace period during which it can be cancelled.

#### How it works end to end

1. **Consents.** `GET /me/consents`, `POST /me/consents` (type and the
   current version from `GET /legal`), `DELETE /me/consents/{consentType}`.
   Types: `terms` and `privacy_policy` (required, accepted at sign-up,
   not revocable), `ai_processing`, `ai_receipt_processing`,
   `marketing_email`, `product_analytics`, `location`,
   `contacts_discovery`, `push_notifications`. Some are recorded only,
   because the feature they would enable does not exist (marketing
   email). `contacts_discovery` (version 2026-11-16) turns on two-sided
   hashed contact matching ([3.16](#316-friends-and-social)).
   `product_analytics` turns on the aggregate counts
   in [3.31](#331-product-analytics) and is mirrored by the
   `analytics_opt_in` preference.
2. **Export.** `POST /me/export` (recent re-authentication, `export` rate
   limit) queues `privacy.export`, which builds a ZIP of JSON sections for
   every personal table and stores it in the exports bucket. An `export`
   notification links to `/settings/privacy?export={id}`.
   `GET /me/export/{exportId}` and `GET /me/exports` show status; the
   download is a signed link valid for the download window (7 days by
   default).
3. **Deletion.** `GET /me/deletion-request` explains the consequences,
   what is retained and the effect on each group (with codes).
   `POST /me/deletion-request` (re-authentication and typing `DELETE`)
   schedules deletion; `DELETE /me/deletion-request` cancels it during the
   grace period. `privacy.deletion_due` (every 15 minutes) starts
   `privacy.delete_account`, which revokes provider access, sessions, push
   endpoints and tokens, purges stored files, transfers or archives
   groups, deletes personal records, anonymizes community content, group
   shares, settlements and audit records ("Deleted member"), and emails
   the original address.
4. **Deactivation.** `POST /me/deactivate` (re-authentication) sets the
   account to `deactivated`, revokes every session and records a security
   event. Signing in again reactivates it.

#### Rules and safeguards

- Consents are versioned rows with grant and revocation times; an
  outdated version is refused (`consent_version_outdated`).
- Coded conflicts: `deletion_already_scheduled`, `no_deletion_scheduled`,
  `confirm_word_mismatch`.
- Logs never contain request bodies, amounts, merchants, descriptions,
  tokens or email addresses; IP addresses are hashed with a salt.

#### Web

`/settings/privacy`. Files:
`web/src/features/privacy/pages/PrivacySettingsPage.tsx`.

#### Mobile

`/privacy` (optionally `?export=`), `/privacy/deactivate`,
`/privacy/delete`. Files: `mobile/lib/features/privacy/presentation/privacy_screen.dart`,
`account_closure_screens.dart`.

#### Data

`user_consents`, `data_exports`, `account_deletion_requests`, `users`
(status), `files`.

#### Background work

`privacy.export`, `privacy.deletion_due`, `privacy.delete_account`,
`files.delete`.

#### Limits and not yet available

Retention periods are owner decisions still open (ADR-021). The privacy
policy and terms texts are owner deliverables. Deactivation and the
storage purge on deletion are not covered by tests.

### 3.29 Fair-use limits

#### What a person can do

See the limits that apply to everyone and their own usage: storage used
against the allowance, maximum upload size, import rows, support requests
per day, AI requests per day, rate limits per policy, open-record caps,
the deletion grace period and the export download window.

#### How it works end to end

1. `GET /limits` returns the values from configuration and the caller's
   storage use. `note_code` (`fair_use_same_for_everyone`) localizes the
   explanation.
2. Enforcement lives where the action happens: storage in
   `POST /files/upload-intent` (`storage_quota_exceeded` with used and
   quota bytes), open-record caps in the create or reopen transaction
   (`record_limit_reached` with resource and limit,
   `backend/internal/platform/caps`), daily caps for community and
   support actions, rate limits in middleware.

#### Rules and safeguards

The limits are the same for every person. There are no paid tiers, and
CI rejects paid-tier code paths.

#### Web

`/settings/limits`. Files: `web/src/features/privacy/pages/LimitsPage.tsx`.

#### Mobile

`/limits`. Files: `mobile/lib/features/privacy/presentation/limits_screen.dart`.

#### Data

`files` (usage); limits come from configuration.

#### Background work

None.

#### Limits and not yet available

The web limits screen shows AI as off; mobile omits AI.

### 3.30 Admin and staff tools

#### What a person can do

Montra staff (`platform_role` `support` or `admin`) handle the support
queue and platform moderation; admins see aggregate usage and cost
indicators. Ordinary users see none of this.

#### How it works end to end

1. The platform role lives on `users.platform_role` (`user`, `support`,
   `admin`) and is set by the owner in the database; there is no API to
   change it.
2. `GET /admin/usage?days=30` (admins only) calls the `admin_usage`
   database function: active, new and pending-deletion users, stored
   bytes by area, notification outcomes by channel, jobs by status, dead
   jobs by type, AI requests and estimated cost, imports, reports,
   transactions created, open support requests, and a daily series. It
   returns counts only, never personal data.
3. The support queue and staff moderation are described in
   [3.27](#327-help-and-support) and
   [3.21](#321-moderation-and-appeals).
4. The web navigation shows a Staff section only to staff roles.

#### Rules and safeguards

- Staff roles grant no access to private financial data.
- Staff endpoints check the role on the server; support-queue status
  changes and moderation actions are audited.

#### Web

`/staff/usage`, `/staff/support`, `/staff/moderation`. Files:
`web/src/features/admin/pages/AdminUsagePage.tsx`,
`web/src/features/support/pages/SupportQueuePage.tsx`,
`web/src/features/moderation/pages/PlatformModerationPage.tsx`,
`web/src/app/layouts/navigation.ts`.

#### Mobile

None: staff tools are web-only by choice.

#### Data

Aggregates over `users`, `files`, `notification_deliveries`, `jobs`,
`ai_usage`, `import_batches`, `reports`, `transactions`,
`support_requests`.

#### Background work

`support.notify_staff`.

#### Limits and not yet available

No admin job list or manual retry endpoint; dead jobs are inspected in
the database (`docs/BACKGROUND_JOBS.md`).

### 3.31 Product analytics

#### What a person can do

Turn on "Anonymous usage counts" (off by default) in onboarding or in
Privacy & data. While it is on, the app counts which kinds of screen are
opened, which features are used, how onboarding steps end and which
error codes are shown. Turning it off stops sending at once. Platform
admins read daily totals on `/staff/product-analytics`.

#### How it works end to end

1. **One setting.** The `product_analytics` consent (version
   `2026-11-13`) and the `analytics_opt_in` preference mirror each other
   on the server: setting either updates the other in the same
   transaction. Consents to the earlier "recorded only" wording were
   withdrawn by migration `20261113000034`.
2. **Clients.** One module per client
   (`web/src/shared/analytics/`, `mobile/lib/core/analytics/`) is on only
   while signed in and `analytics_opt_in` is true. It queues events,
   sends batches of up to 20 (or 30 s after the first event) and when the
   page is hidden or the app paused, never offline, with at most one
   retry (network failure or 5xx). Withdrawing the setting stops the
   module and drops its queue before the API answers.
   - `screen_view` carries the route template from the router
     definitions (web: the matched React Router routes; mobile: the
     go_router match), never the URL.
   - `feature_used` comes from one fixed table of successful API
     operations (method and contract path), shared by both clients.
   - `onboarding_step` reports each onboarding page as completed or
     skipped; `error_shown` reports the code of a full-page error state.
3. **Server.** `POST /analytics/events` validates the batch against the
   allowlists (refusing the whole batch with coded 422s), rate limits
   it, applies a per-person cap of 300 events per UTC day (in process
   memory, keyed by an HMAC under a per-process random key, never
   stored), then calls `montra.product_analytics_record`. That definer
   function checks the signed-in user's active consent of the current
   version and adds to `product_analytics_daily`; when the person has not
   opted in it writes nothing. The answer is 204 either way.
4. **Staff view.** `GET /admin/product-analytics` calls
   `montra.admin_product_analytics` (admins only), which hides buckets
   under 10 events and reports only how many were hidden.
5. **Retention.** `platform.retention_cleanup` deletes counters older
   than 400 days.

#### Rules and safeguards

- No third party and no SDK: counts go only to Montra's API.
- The counters table has no user column, no IP, no free text and no
  time finer than the UTC day; the session is used for the opt-in check
  only. Opting out leaves nothing per person to delete.
- Route templates refuse digits, emails, query strings and fragments, so
  IDs and search terms cannot be sent as a route.
- The API role cannot read or write the table directly; it can only add
  through the consent-checking function.

#### Web

`/staff/product-analytics` (admins). Files:
`web/src/shared/analytics/*` (module, feature table, route templates),
`web/src/app/providers/ProductAnalyticsOptIn.tsx`,
`web/src/features/admin/pages/AdminProductAnalyticsPage.tsx`,
`web/src/features/privacy/components/ConsentsCard.tsx`,
`web/src/features/onboarding/components/PrivacyStep.tsx`.

#### Mobile

`mobile/lib/core/analytics/product_analytics.dart`,
`mobile/lib/core/api/interceptors/feature_usage_interceptor.dart`,
`mobile/lib/app/router/screen_view_reporter.dart`; the switch is on the
onboarding privacy page and the privacy screen. No staff view on mobile.

#### Data

`product_analytics_daily` (day, event, dimension, client_kind,
app_version, event_count); reads `user_consents` for the opt-in check.

#### Background work

`platform.retention_cleanup` (hourly).

#### Limits and not yet available

- The daily cap is per API process, so several API instances each
  allow up to 300 events per person per day.
- Counts are approximate by design (opted-in people only, one retry,
  nothing queued across page loads).

---

### 3.33 Lend & Borrow

#### What a person can do

Record money lent to or borrowed from a friend on Montra (a shared record
both people confirm) or anyone else (a private record), with a promise
date, partial repayments, optional simple interest and forgiving all or
part. Lend or borrow things (name, photo, condition, due-back date). Send
one polite reminder a week, mute reminders for one loan, see "Owed to me"
and "I owe" per currency (also in net worth, labelled "recorded, not
guaranteed"), see everything with one person on one page, and move a
pair's group balance into a one-to-one IOU (for example before leaving a
group). Montra never moves, holds or collects money.

#### How it works end to end

1. `POST /lend-borrow/ious` (with `Idempotency-Key`) records the loan.
   With a friend (`counterpart_user_id`) it is shared and waits for their
   confirmation (`pending_confirmation`), or stays a private `draft` with
   `send: false` until `…/send` or `…/keep-private`; with a typed name (or
   `keep_private`) it is private and `open` at once. `account_id` records
   a `lending_transfer` out of (lent) or into (borrowed) that account;
   `transaction_id` instead links a transaction the person already has
   (for example a bank transfer imported from a statement), which is
   re-typed to a `lending_transfer` so it is not counted twice.
2. The friend is told "{name} recorded a loan with you." and can
   `…/confirm` (optionally with their own account or transaction),
   `…/decline` (with a reason) or suggest a change (`…/proposals`); the
   creator accepts or rejects the suggestion, and accepting opens the
   loan. If the creator had recorded a lending transfer and the friend
   declines, the creator is warned and chooses (`…/declined-transfer`):
   void it (the money never moved; the balance goes back) or keep it (it
   moved; it stays out of income and spending). Until then nothing
   changes on its own: a declined loan is never owed to anyone, so net
   worth shows the account exactly as it is.
3. Once confirmed, the amount, dates, interest and shared terms change
   only through a proposal the other person accepts (`PATCH` answers 422
   `terms_need_acceptance`). Notes (`PUT …/note`) are private to their
   author and free to edit.
4. `POST …/repayments` (with `Idempotency-Key`): the lender's record is
   confirmed at once; the borrower's is `reported` until the lender
   confirms or rejects it. A repayment larger than what remains on its
   date (interest included) answers 422 `repayment_exceeds_remaining`. A
   repayment in another currency keeps the amount actually paid and the
   derived, disclosed rate. Each person can record their own side in an
   account (`…/link-account`), or link a transaction they already have
   (`transaction_id`, chosen from `…/link-candidates`: an expense of
   exactly the amount for money out, an income for money in, that no
   other feature uses: not a loan EMI, reimbursable expense or claim,
   kitty, investment, gift, owned item or cash envelope, refused with
   `linked_elsewhere`). A transaction stands for one loan or repayment
   side only.
5. When nothing remains the loan is `settled` ("Settled on {date}") or,
   when forgiveness closed it, `forgiven`. `POST …/forgive` forgives the
   remaining amount or a part; it is shown as a gift given in the loan's
   history and, unless the lender turns it off (`record_as_gift`, on by
   default on web and mobile), also recorded on their Gift Register.
6. Things: `POST /lend-borrow/items`; the person who did not record it
   confirms it (`…/acknowledge`): the borrower that they have it, or, for
   "I borrowed something", the lender that they lent it. Until then the
   person who recorded it may edit it; after it, the name, photo,
   condition note and due-back date change only through a proposal the
   other person accepts (`…/proposals`). The lender marks it returned
   with its condition, or lost or damaged (`…/close`, optionally creating
   a compensation IOU the borrower confirms), or given away (the note is
   shared and labelled so).
7. Group balance: `POST /lend-borrow/group-conversions` by either member
   of a pair asks the other to accept. On confirmation a confirmed
   settlement with `converted_to_iou` (`settlements.converted_iou_id`) is
   recorded for the same amount, so both group balances move by exactly
   that amount, and the shared IOU opens. If the other member deletes
   their account before answering, the move is declined
   (`conversion_cancelled`) and the group balance stays as it was.

#### Rules and safeguards

- Remaining = principal + accrued simple interest − confirmed repayments
  − forgiven, recomputed on every read (`domain/iou`). Interest is an
  annual rate in basis points on the remaining principal, actual/365,
  accrued exactly and rounded half away from zero; the calculation shows
  every period, the exact and rounded interest and the rounding
  difference. Repayments go to interest first. Never compounded.
- Lending transfers change balances and are never income or spending in
  analytics, budgets, rollups, insights or reports (ADR-052).
- Blocked people keep read-only shared history: no changes, no new shared
  records, no reminders (`iou_read_only`), and nothing on it counts as
  waiting for an answer (`waiting_for_me`). A deleted counterpart turns the
  record private for the one who stays, shown as "Deleted member".
- The other person is sent as `person.party_kind` (`named`, `deleted`,
  `montra_user`) with `person.name` only when named, and timeline entries
  as `actor_kind` / `actor_name` the same way: the server never sends
  display text such as "Deleted member" or "Montra user"; web and mobile
  translate the deleted and hidden-name cases (en, hi).
- A voided linked transaction leaves the IOU in place with the
  `linked_transaction_voided` warning; it can be recorded again.
- Reminders: one per 7 days per loan, to the second (`reminder_too_soon`),
  none when the borrower muted them (`reminders_muted`; the lender sees it
  is muted, never why). Self-reminders 3 days before and on the promise
  date go to each person about their own loan (a mute does not stop
  them); none between people who blocked each other.
- Fair use is checked for both people: confirming a loan answers
  `record_limit_reached` when the person confirming has 500 other open
  IOUs. Sending a draft re-checks the friendship.
- Reminders, mutes, proposals (made, accepted, rejected, withdrawn),
  account and transaction links and declined-transfer choices are
  audited.
- The calendar's promise dates carry `party_kind`; the title is the name
  only when named, and the clients translate the rest.
- Notifications use the §2.7 texts only: no amounts, item names or notes.
- The other person's own links stay theirs in the API and in data
  exports: transaction IDs, the forgiver's `gift_record_id`, the lender's
  `owned_item_id`, and a declined loan creator's void-or-keep choice.
- Private records are the owner's only; everything anyone may not see
  answers 404. Fair use: 500 open IOUs and 500 open item loans.

#### Web

`/lend-borrow` (Money, Things, Settled), `/lend-borrow/new`,
`/lend-borrow/ious/:iouId`, `/lend-borrow/items/:itemId`,
`/lend-borrow/person`. Files: `web/src/features/lend-borrow/*`,
`web/src/features/dashboard/widgets/LendBorrowWidget.tsx`,
`web/src/features/group-money/components/MoveToLendBorrowDialog.tsx`.

#### Mobile

The same screens. Files: `mobile/lib/features/lend_borrow/*`,
`mobile/lib/app/router/routes/lend_borrow_routes.dart`.

#### Data

`ious`, `iou_repayments`, `iou_change_proposals`, `iou_forgivenesses`,
`iou_reminders`, `item_loans`, `lend_borrow_events`, `lend_borrow_notes`,
`settlements.converted_iou_id`, transaction type `lending_transfer`,
file purpose `item_loan_photo` (migration 000043);
`item_loan_change_proposals`, `ious.declined_transfer_kept_at`, one link
per transaction (unique indexes) and the transaction history action
`linked_to_loan` (migration 000052).

#### Background work

`lend_borrow.notify` (one safe notification per change, re-checked at
send time), `lend_borrow.promise_reminders` (hourly); `lend_borrow`
notifications. Dashboard widget `lend_borrow`, calendar kinds
`iou_promise` and `item_due_back`, search section `ious`.

#### Limits and not yet available

Both cross-feature links are wired: lending a thing with
`item_loans.owned_item_id` puts that Things I Own item in `lent` and the
loan's end moves it on (§3.38), and forgiving records the forgiven amount
as a gift given in the Gift Register, linked both ways through
`iou_forgivenesses.gift_record_id` and `gifts.iou_forgiveness_id` (§3.37).

### 3.34 Think Twice: cooling-off wishlist

#### What a person can do

Park a purchase they want (name, price, currency, an https link Montra
never opens, shop, category, why they want it, a photo), wait the
cooling-off period their own rules give it, and then decide with their
category budget, the bills due before their next income and their own
regret history in view: buy, skip (the price is counted as Kept, and can
be planned into a goal) or wait longer. They can update the price while
waiting, ask one friend for a 👍/👎, buy now anyway (marked impulse),
link the real purchase, answer a regret check after buying, and see Kept,
decisions and regret rate by category. Sharing a link from another app on
Android opens Add with the link filled in.

#### How it works end to end

1. `GET /think-twice/settings` returns the rules, created on first use in
   the base currency: under 1,000 → 24 hours, 1,000–9,999 → 72 hours,
   10,000–49,999 → 7 days, 50,000 and above → 30 days, regret check after
   30 days. `PUT /think-twice/settings` edits the tiers and the delay;
   `PUT /think-twice/settings/category-waits/{categoryId}` adds a category
   minimum ("Gadgets: at least 7 days").
2. `GET /think-twice/wait-preview` shows the wait a price gets ("You'll
   decide on Fri 21 Nov"); an item in another currency is compared with a
   disclosed rate from the exchange-rate service, and without a rate the
   person picks the wait.
3. `POST /think-twice/items` (with `Idempotency-Key`) adds the item as
   `waiting`; a longer wait is free, a shorter one needs confirmation. The
   price when added starts the price history; `PATCH /think-twice/items/{id}`
   records later prices with their dates.
4. `POST /think-twice/items/{id}/buddy` asks one friend; the
   `think_twice.notify_buddy` job tells them. The friend opens
   `GET /think-twice/buddy-requests/{id}`, which shows only the item's
   name, price, link and (when shared) the why, and answers with
   `POST /think-twice/buddy-requests/{id}/answer`; `think_twice.notify_owner`
   tells the owner, who alone sees the answer. "Share my decision with
   {buddy}" is the owner's opt-in per request (`share_decision` when
   asking, or `PUT /think-twice/items/{id}/buddy/share-decision` at any
   time): the buddy then sees only `decision` (waiting, bought or
   skipped), through `montra.wishlist_shared_decision`, and nothing else.
   Once the buddy deleted their account sharing ends (`share_decision`
   reads false; turning it on answers 422 `buddy_account_deleted`, and the
   clients show a note instead of the switch).
   The owner sees the buddy as `party_kind` (`named` with the name,
   `deleted` after the buddy deleted their account, `montra_user` when the
   name is hidden), translated by the clients as in Lend & Borrow.
5. When the wait ends the item is `ready_to_decide`; `think_twice.scan`
   stores it and sends "An item on your Think Twice list is ready for a
   decision." The decision date is also on the calendar
   (`think_twice_decision`).
6. `GET /think-twice/items/{id}/decision` shows the price now and when
   added, the buddy's answer, the category budget's remaining amount and
   its pace after the purchase (the Budgets calculation), the bills,
   recurring expenses and renewals due before the next recurring income
   (the Calendar's items) and, from 3 answers, the regret history.
7. The person decides: `POST /think-twice/items/{id}/buy`,
   `POST /think-twice/items/{id}/skip` (Kept; with a goal, a planned
   contribution) or `POST /think-twice/items/{id}/wait`. Buying while still
   waiting needs confirmation and marks the item impulse.
8. After buying, `GET /think-twice/items/{id}/purchase-matches` offers
   "Link this purchase" (±10 %, matching category or merchant, within 14
   days); `POST /think-twice/items/{id}/link` links one by hand and
   `POST /think-twice/items/{id}/purchase` records the expense (audited
   as `purchase_recorded`). Matching is not left to the item page: the
   `think_twice.match_purchases` job applies the same rule whenever the
   person's expenses change (`transaction.*` outbox events) or an item is
   bought or unlinked, and stores what it finds in
   `wishlist_purchase_matches`. The list and the widget show "Possible
   purchase found" from those stored matches (`possible_purchases`); reads
   never match. A new match sends "A purchase on your Think Twice list may
   have been made." once, never again for that match; the person can turn
   it off (`purchase_match_alerts` in the settings).
9. After 7, 30 or 90 days `think_twice.scan` asks "How's that purchase
   working out?"; `POST /think-twice/items/{id}/review` stores Worth it,
   Meh or Regret with an optional note.
10. `GET /think-twice/stats` shows Kept per currency, counts, average
    wait, the share of items whose price dropped and regret rate by
    category; from 5 answers it offers "Make waits longer for {category}",
    applied only when tapped. `GET /think-twice/summary` feeds the
    `think_twice` dashboard widget (ready to decide, Kept this month and
    possible purchases found).

#### Rules and safeguards

- Kept is "Money you decided not to spend on items you listed." It changes
  only on skip and reopen (`POST /think-twice/items/{id}/reopen`), is kept
  per currency and is never counted as income or savings anywhere else. A
  skipped item cannot be removed without reopening it.
- Skipping never records a goal contribution: "Plan it into a goal" adds a
  planned one in the same currency; reopening voids it while it is still
  planned.
- Links must be https and are never fetched; photos refuse location
  metadata. Notifications carry no amounts, item names or notes.
- The buddy is a friend, one per item, and sees nothing else of the owner
  (404 everywhere else); withdrawing or removing the item ends access. The
  decision reaches them only while the owner shares it, and only as
  waiting, bought or skipped (never the price paid, impulse flag, review
  or Kept).
- Every item route is owner-only (404 for anyone else); edits and
  decisions carry a version; the API never deletes items (removed is a
  status). Fair use: 300 items waiting or ready to decide.

#### Web

`/think-twice`, `/think-twice/new`, `/think-twice/items/:id`,
`/think-twice/items/:id/edit`, `/think-twice/items/:id/decide`,
`/think-twice/stats`, `/think-twice/settings`, `/think-twice/buddy`,
`/think-twice/buddy/:requestId`. Files: `web/src/features/think-twice/*`,
`web/src/features/dashboard/widgets/ThinkTwiceWidget.tsx`.

#### Mobile

The same routes. Files: `mobile/lib/features/think_twice/*`; the Android
share target is `mobile/lib/core/share/*`, `mobile/lib/app/share_handlers.dart`
and `MainActivity.kt` (iOS needs a Share Extension, not added).

#### Data

`wishlist_settings`, `wishlist_wait_tiers`, `wishlist_category_waits`,
`wishlist_items`, `wishlist_price_points`, `wishlist_buddy_requests`
(migration 000044); `wishlist_buddy_requests.share_decision` and
`.buddy_deleted`, `wishlist_settings.purchase_match_alerts`,
`wishlist_purchase_matches` and `montra.wishlist_shared_decision`
(migration 000056, ADR-067).

#### Background work

`think_twice.scan` (every 15 minutes), `think_twice.notify_buddy`,
`think_twice.notify_owner`, `think_twice.match_purchases` (outbox: expense
changes and `think_twice.match_requested`; per person, debounced, at most
100 items bought in the last 60 days per run); `think_twice` notifications.

#### Limits and not yet available

The Things I Own link is wired: "Track this item" on a bought item
creates an owned item and sets `wishlist_items.owned_item_id`, and the
regret check shows on both (§3.38). iOS has no share target yet.

### 3.35 Cash Drawer: count cash, resolve the gap, envelopes

#### What a person can do

On any cash account: count the notes and coins with a denomination
counter (INR defaults: notes 500, 200, 100, 50, 20, 10; coins 20, 10, 5,
2, 1; add or hide denominations, for example an old note still held;
currencies without a default set start empty and take the denominations
the person adds), compare the count with the tracked balance and resolve
any difference: add the expenses (or income) they forgot while the
remaining difference updates live, record the rest as an *unexplained*
balance adjustment, or leave it. They see when the account was last
counted, the count history (flagged "balance changed since this count"
when back-dated entries arrive later) and their cash leak: the
unexplained amount per month and its share of cash spending. Withdrew
from ATM and Deposited cash record a transfer in one step (only the ATM
fee is spending). Envelopes split the cash into named parts with a
colour, an optional monthly target, an optional linked category and an
optional monthly reset; Unassigned holds the rest. A count reminder can
come weekly, every two weeks or monthly.

#### How it works end to end

1. `POST /cash-drawer/accounts/{id}/counts` (Idempotency-Key) takes the
   lines (kind, value, quantity), computes the total exactly
   (`domain/cashcount`: sum of value × quantity, int64 with overflow
   checks), compares it with the ledger balance as of today (or the
   envelope's balance for an envelope count) and stores `matched` or
   `open` with the difference.
2. `POST /cash-drawer/counts/{id}/resolve` (Idempotency-Key, `version`)
   records the forgotten items through the finance service (normal
   transactions dated the count's day or earlier), then works out what is
   still unexplained from the records as they are now; `remainder:
   unexplained` posts a balance adjustment through the existing adjustment
   path (`finance.AdjustmentInTx`, the same transaction, ledger entry and
   `balance_adjusted` audit as `POST /accounts/{id}/adjustments`) with
   reason `cash_count_unexplained`, after which the balance equals the
   count; `leave` stores the open difference and changes nothing. A
   forgotten **ATM withdrawal** (`type: atm_withdrawal`, `bank_account_id`,
   optional `fee`) goes through the same path as the ATM shortcut: a
   transfer from the bank account into the cash (fee as an expense on the
   bank account), never income; its cash-side leg is listed on the count
   as `type: transfer` with `transfer_id`. An open count can be resolved
   later from its detail page (history rows open it; `GET
   /cash-drawer/counts/{id}`).
3. Envelopes: `GET /cash-drawer/accounts/{id}/envelopes` returns each
   envelope's balance (moves in − moves out + transactions paid from or
   into it) and Unassigned = balance − every envelope, so they always add
   up. `POST .../envelopes/split` (fill) sets every envelope's amount and
   Unassigned; anything that does not add up exactly is refused
   (`envelope_sum_mismatch`), and so is a split made from a balance that
   has since changed (409 `envelope_balance_changed`). Moves are not
   transactions. `POST .../expenses` records a cash expense paid from an
   envelope (default: the envelope linked to its category, else
   Unassigned); if it would go below zero the answer is
   `envelope_would_go_negative` and the person takes the shortfall from
   another envelope (`cover`) or allows it. The general transaction form
   does the same through `POST /transactions` with `cash_envelope`
   (`envelope`, `cover`, `allow_negative`): the finance service calls Cash
   Drawer's hook inside the same database transaction (wired in
   `app/cashdrawer_wiring.go`), the choice is stored explicitly and the
   answer's `cash_envelope` names the envelope that paid. Moving a
   transaction to another envelope (`PUT /cash-drawer/transactions/{id}/envelope`)
   gives the same warning.
4. `POST .../atm-withdrawals` and `.../deposits` create a transfer through
   the finance service (fee as an expense on the bank account).
   Transactions Cash Drawer records for the person store no English text:
   both legs of an ATM withdrawal or cash deposit, the ATM fee and a
   count's unexplained adjustment carry `description_code`
   (`atm_withdrawal`, `cash_deposit`, `atm_fee`,
   `cash_count_unexplained`; migration 000075), and `description` holds
   only a note the person typed. Clients name such a transaction by its
   code in the person's language when it has no merchant or description
   (web `transactionTitle`, mobile `transactionTitle` and
   `core/finance/description_code.dart`).
5. `cash_drawer.reminders` (hourly) sends "Time to count your cash" once
   per period after the last count; `cash_drawer.envelope_resets`
   (hourly) runs each envelope's monthly reset once per month, least
   recently reset accounts first, one account per transaction (a failing
   account never holds back the others), audited as `envelopes_reset` with
   the system as the actor. Within an account every leftover returns to
   Unassigned before any envelope is filled, so the board order never
   decides which envelope gets the money.

#### Rules and safeguards

- Cash accounts only (`not_cash_account`); another person's account,
  count or envelope answers 404 (owner-only RLS on every table).
- Integer minor units only; currencies are never mixed (ATM shortcuts
  require the same currency: `atm_currency_mismatch`).
- A count's total equals the sum of its lines (check constraint per line
  and a deferred constraint trigger on the count).
- Unexplained adjustments never enter spending or a category: analytics
  shows them as their own line (`unexplained_cash` on cash-flow totals and
  series, and on `/analytics/categories`), in the live figures and the
  daily rollups alike.
- Envelopes never change balances or categories. Archiving returns what an
  envelope holds to Unassigned and freezes its past spending; it needs the
  envelope's current `version` (409 when stale), and every stale envelope
  edit, archive or resolve reloads the fresh record on web and mobile.
- Generated reports (cash flow, expense, monthly and yearly summaries,
  category) carry unexplained cash as its own line in CSV, XLSX and PDF:
  an "Unexplained cash" totals and series column and an "Unexplained
  cash" section next to (never inside) the categories, only when there is
  any. It is never converted.
- Reminder text carries no amounts or names; the deep link carries the
  account id only.

#### Web

`/accounts/{id}/cash` (drawer: summary, ATM/deposit dialogs, envelope
board with add/edit/archive/fill/move/cash expense, recent transactions
with their envelopes, count history, cash-leak chart with a table,
reminder) and `/accounts/{id}/cash/count` (counter, result and resolve
sheet; `?envelope=` counts one envelope), and
`/accounts/{id}/cash/counts/{countId}` (one count: lines, transactions,
"balance changed since", resolve an open count). The account page links
"Count cash" directly. The analytics cash-flow and category views show
unexplained cash as its own line. The transaction form offers the
envelope picker for new cash expenses. The count reminder notification
opens the drawer. After an ATM withdrawal a drawer with envelopes
prompts to fill them. The counter is the shared
`DenominationCounter` with `shared/finance/cashCount.ts` (BigInt exact
arithmetic) for reuse by Kitty and the Gift Register. Dashboard widget
`cash_drawer`. The account page shows "Last counted" and links the drawer.

#### Mobile

`lib/features/cash_drawer/` mirrors the web screens; the counter is
`lib/core/widgets/denomination_counter.dart` with
`lib/core/finance/cash_count.dart` (56dp buttons, haptics, live total
announced). Routes `/accounts/:id/cash`, `/accounts/:id/cash/count` and the count
detail; dashboard card `cash_drawer`. Same additions as the web
(unexplained cash in analytics, envelope picker in the transaction form,
ATM withdrawal in the resolve panel, below-zero warning on moves, one-tap
Count cash on the account screen).

#### Data

`cash_counts`, `cash_count_lines`, `cash_count_transactions`,
`cash_envelopes`, `cash_envelope_moves`, `cash_envelope_assignments`,
`cash_drawer_settings`, `cash_denomination_prefs`, and
`analytics_daily.unexplained_minor` (migration 000042). All are in the
data export as their own sections and deleted with the account.

#### Background work

`cash_drawer.reminders` and `cash_drawer.envelope_resets` (hourly).
Reminders use the existing `recurring` notification category (event
`cash_count_due`).

#### Limits and not yet available

30 active envelopes per drawer. Expenses created through the API without
`cash_envelope` (imports, recurring, receipts) use the default envelope
(category link, else Unassigned) and can be moved from the drawer. Holder counts for a kitty
(feature 1) and envelope checks in the Gift Register (feature 3) will
reuse the counter.

### 3.36 Kitty: group pool

#### What a person can do

Inside any group, start a kitty: a pool of money in one currency that one
member (the holder) keeps, in cash or in their own bank account. Choose
the holder (default: yourself; anyone else must accept before collecting
starts), the currency (default: the group's), who is in it (default: every
active member) and what each should put in (equal, custom amounts or
shares), an optional low-balance alert, the close rule and an optional
monthly repeat. Members report what they put in ("I've paid", part
payments and payments in another currency with a disclosed rate are
fine); the holder confirms it (or marks it not received), records money
received directly, and can void a confirmed contribution with a reason.
Anyone in the kitty records group expenses "paid by kitty" with the usual
splits; when the kitty is short, the holder can cover the difference from
their own pocket (an advance the kitty owes them), anyone else is refused
with a "Request top-up" shortcut. Members request top-ups (split by the
pledge method or by spend so far, previewed before sending). The holder
counts the cash (the Cash Drawer denomination counter, or a total) and
records any difference; hands the kitty over to another member, who
accepts and confirms what they received; and chooses the account where
they keep the money, which then shows "Held for others" in Accounts.
Closing builds a close plan (refunds and top-ups between the holder and
each member, every number expandable to its arithmetic); a member can
move their position into ordinary group balances (and from there into a
Lend & Borrow IOU) instead of paying. Several kitties can run in one
group; a monthly kitty closes each period on its own.

#### How it works end to end

1. `POST /groups/{id}/kitties` (Idempotency-Key; admins, or any member when
   the group allows member invites) creates a `draft`. With `start` (or
   `POST /kitties/{id}/start`) it moves to `collecting` once the holder
   has accepted (`POST /kitties/{id}/accept-holding`); until then the
   draft shows "Waiting for {holder} to accept". Members hear "You've been
   added to a kitty in {group}."
2. `POST /kitties/{id}/contributions` (Idempotency-Key) stores a
   `reported` contribution (it never changes cash on hand) or, from the
   holder, a `confirmed` one. The holder confirms, disputes or voids
   through `/contributions/{cid}/{confirm|dispute|void}` (versioned). An
   optional `account_id` records the person's own `kitty_transfer`
   (never income or spending).
3. A group expense with `payer_kitty_id` (and no payers) is kitty-paid
   (ADR-055): the kitty hook converts it into the kitty currency, checks it
   against cash on hand (`kitty_insufficient_funds` with `can_advance`;
   `kitty_advance: true` from the holder records the advance), moves a
   collecting kitty to `active`, and checks the low-balance alert. Group
   balances leave it out; members' kitty positions take their shares.
4. Top-ups (`/top-ups/preview`, `/top-ups`) add top-up pledges and tell
   the members. Cash counts (`/cash-counts`) compare the count with cash on
   hand: a match is recorded as such; a difference needs a reason
   (`kitty_count_differs`): missed expense or contribution (add it), or
   unexplained, recorded as a discrepancy (holder absorbs: an advance when
   over, a debt of the holder when short; or split equally), visible to
   every member.
5. Handover (`/handovers`, then `/handovers/{hid}/accept` with the amount
   received): any difference is a discrepancy attributed to the outgoing
   holder, who absorbs it (spec §1.6 G3); the history keeps every holder
   with their dates. When the holder deleted their account, a group admin
   (only then, `can_replace_holder`, also while closing) asks another
   member to take over (`replacement: true`, history
   `holder_replacement_requested`); the new holder accepts as with any
   handover but receives nothing, so the cash on hand at that moment is a
   discrepancy the deleted holder absorbs (`holder_replaced`). While
   closing (ADR-056): a treat waiting for approvals goes back to rule
   selection as soon as the holder's account is deleted (history
   `treat_cancelled`, admins asked to choose a rule), and no treat can be
   chosen until the holder is replaced (422 `kitty_holder_deleted`); once
   settlements exist nothing is expected and they stay with the deleted
   holder. Any group admin may cancel a pending
   replacement (`can_cancel_handover`).
6. `POST /kitties/{id}/close` (holder or admins; no contributions waiting,
   no pending handover) freezes the close plan (`domain/kitty.MakePlan`)
   and creates kitty settlements (refund: holder → member; top-up: member
   → holder) that follow `proposed → user_reported_paid → confirmed`; the
   receiver may waive, the member may move it into group balances
   (`move-position` moves all of theirs, so the kitty can close). The
   kitty is `closed` when none is open, with a summary card in the group
   feed. Roll over closes at once into another kitty of the group (same
   holder, `kitty_rollover_holder`, and currency, `kitty_rollover_currency`:
   roll-over moves no money) or, for a repeating kitty, into its next
   period, which starts collecting at once. Donate/treat waits until every
   member approves, then records the treat as a kitty-paid expense split
   per the plan (from a kitty in another currency, in the group currency
   at the rate the closer entered and members saw, `treat_fx`). Any member
   may decline it instead (`decline-treat`): the plan goes back to rule
   selection (`close_awaiting_rule`, still closing) and the holder and
   admins are asked to choose a rule; they may also change the rule while
   it waits. Each frozen plan is a `close_round`. On account deletion
   (ADR-056) a settlement only the deleted person could confirm is
   resolved by Montra (a reported payment confirmed, anything
   else waived; `resolution: counterparty_deleted`, audited as a system
   action, the other party notified). A deleted payer changes nothing:
   the payee confirms or waives.
7. `kitty.sweep` (hourly) closes monthly periods that ended: the next
   period starts collecting with the same members, pledges and holder;
   waiting contributions move on; the leftover is carried over (positions
   become carry-in) or returned (a by-usage close plan). It also keeps the
   low-balance alert in step.

#### Rules and safeguards

- Exact money: cash on hand = confirmed contributions − kitty expenses +
  advances − confirmed refunds + confirmed top-ups ± discrepancies ±
  carry-over, and Σ positions + Σ advances = cash on hand at all times
  (each ledger entry keeps cash = position + advance, a check constraint).
  A close plan always sums to zero; remainder minor units go to the
  holder, and the order members are listed in never changes it.
- One currency per kitty; contributions in another currency keep the
  original amount and the disclosed rate. A kitty in another currency than
  the group moves positions into group balances and donates at a rate the
  person confirms (`fx_rate`, 422 `kitty_fx_rate_required`), kept with the
  move or the treat and disclosed in the history.
- A closing kitty always finishes (ADR-056): someone still here can act on
  every open settlement, or Montra resolved it.
- Notices: the low-balance alert reaches the holder and admins at any group
  notification level; editing or deleting a kitty-paid expense notifies
  every kitty member at their own level.
- Privacy: members see their own pledge, contributions and history, "3 of
  6 have paid" and everyone's positions; the holder and admins see who has
  not paid and every contribution. Discrepancies and voids are visible to
  all members. Personal account links are owner-only.
- Guards: leaving the group with an open kitty position
  (`kitty_position_open`) or while holding a kitty (`hand_over_first`),
  archiving or deleting the group with an active kitty (`kitty_active`).
  A closing kitty takes no expenses, contributions or counts; cancelling
  is allowed only while nothing was confirmed or spent (`kitty_in_use`).
- Kitty money is never the holder's income and a contribution is never
  spending (live figures and rollups); a holder who records a kitty
  expense they paid counts only their own share (ADR-023).
- Notifications (category `kitty`) carry the §1.9 texts only; kitty and
  group names are cleaned with the text-safety rules; deep links carry
  IDs only. Retries are idempotent and every edit is versioned.

#### Web

`web/src/features/kitty/`: kitty cards and "New kitty" in the group,
the kitty page (Overview, Contributions, Expenses, Members, History tabs
and every action dialog), the close plan page with the expandable
arithmetic, "Paid by: Kitty — {name}" in the group expense form with the
advance and top-up flows, a kitty badge on kitty-paid expenses,
`kitty_moved` in balances, kitty events in the group feed, the `kitty`
dashboard widget and "Held for others" under accounts. The close page
offers decline, rule choice while closing and the treat rate; moves from a
kitty in another currency ask for the rate (prefilled from Montra's rate);
a "missed expense" count opens add-expense paid from the kitty; the
shortfall dialog's "Request top-up" opens the top-up request directly
(`?open=top-up`).

#### Mobile

`lib/features/kitty/` mirrors the web screens (including decline, rule
choice while closing, the rate for moves and treats, and the "missed
expense" shortcut to add-expense paid from the kitty); kitty screens have
a separate permission-denied state. The add-expense screen has a quick
"Paid from kitty" switch. Routes under `/groups/:id/kitties`; dashboard
card `kitty`; "Held for others" on the Accounts screen.

#### Data

`kitties`, `kitty_members`, `kitty_pledges`, `kitty_top_up_requests`,
`kitty_contributions`, `kitty_expenses`, `kitty_expense_shares`,
`kitty_entries`, `kitty_cash_counts`, `kitty_discrepancies`,
`kitty_handovers`, `kitty_settlements`, `kitty_position_moves`,
`kitty_close_approvals`, `kitty_events`, `kitty_holder_accounts`,
`kitty_transaction_links`, `group_expenses.payer_kitty_id` and the
`kitty_transfer` transaction type (migration 000045; close rounds, treat
and move rates and settlement resolutions in 000051). The data export has
a section per record kind (including your treat answers,
`kitty_close_approvals`); account deletion keeps the shared kitty
history for the other members ("Deleted member") and removes the personal
links.

#### Background work

`kitty.notify` (outbox) and `kitty.sweep` (hourly).

#### Limits and not yet available

20 open kitties per group, 100 members per kitty. Montra never holds,
collects or moves money and offers no payment links; no interest; one
holder at a time. A kitty in another currency moves positions into group
balances and donates only at a rate the person confirms (Montra's rate is
a prefill, never applied silently).

### 3.37 Shagun & Gift Register

#### What a person can do

Keep a private record of gifts given and received at weddings,
engagements, housewarmings, birthdays, festivals, naming ceremonies,
condolences and other events, by family, so they can give back properly.
The address book of families and people (name, relation, city label,
notes, members listed under one card) is typed by the person: it is never
matched to Montra users, nobody is contacted and no contacts are uploaded.
An event is "ours" (the person hosts it) or "theirs" (another family's,
with an optional host family). A gift is given or received, cash or an
item (an estimated value, always labelled "estimated"), one currency per
gift, with an optional photo (`gift_photo`, location metadata refused), a
note and an optional linked transaction (or a new one in "Gifts given" /
"Gifts received"). Before attending, the event page shows the
Reciprocity card — every gift both ways with the host family, totals per
currency and "This is a record, not money owed." — and a suggested amount
from the person's own rule with "Why this number". A planned amount counts
towards a season budget until "Mark given" (pre-filled with it) records
the gift. At their own event, envelope counting mode enters dozens of
envelopes quickly, then checks the total against the cash counted and
optionally deposits it. The whole register can be shared with exactly one
co-editor (a friend who accepts an invitation), and exported as CSV or
PDF (the register or one event). A gift entered by mistake is voided, not
deleted: it stays in the history, marked voided, and can be restored.

#### How it works end to end

1. The register is created on first use (`GET /gift-register/registers`
   or any write): default currency = base currency; an INR register is
   offered the spec's relation table (close family ₹5,001, relative
   ₹2,101, friend ₹1,101, colleague ₹501) and shagun rounding.
2. Families (`/gift-register/families`), events (`/gift-register/events`)
   and gifts (`/gift-register/gifts`) are created with an
   `Idempotency-Key`; edits carry `version` (a stale edit is refused and
   reloaded). A typed family name uses the one active card with that name
   or creates a card on the fly; Add gift can also create the event inline.
   A gift links an existing transaction of the person's own (an expense for
   a gift given, an income for a gift received, same currency, not linked
   to another gift that counts — the clients' picker filters to these) or
   records a new one.
3. Suggestion (`domain/giftcalc`, `GET /gift-register/suggestion`, and on
   the event page): match last received (default), last received + X %
   (0–100), fixed by relation, or the average of what they gave — only cash
   gifts they gave in the same currency count; never converted. With no
   such history it falls back to the relation table, else no suggestion
   (`reason_code`). Optional shagun rounding: to the nearest hundred (ten
   below 100), then + 1 so it ends in 1 (₹500 → ₹501, ₹1,100 → ₹1,101,
   ₹2,311.10 → ₹2,301). Every step is returned with its code, amounts and
   an English line. An event can override the rule (`rule_override` on
   the event create and edit forms; the event page then shows "This
   event's rule" with its working); condolence events have suggestions off
   by default and a quiet style.
4. Mark given (`POST …/events/{id}/mark-given`) records the gift given to
   the host family, defaulting to the planned amount, optionally paid from
   an account.
5. Envelope mode (`GET|POST …/events/{id}/envelopes`): each entry returns
   the running totals per currency, the count and the next envelope
   number (unique per event). Finish (`…/envelopes/count`) takes the
   counted total or the denominations from the shared denomination counter
   (`domain/cashcount`), stores entries, counted and difference per
   currency (a recount sends the saved count's `version`, so two people
   counting at once never overwrite each other silently; allowed until
   deposited). Deposit (`…/deposit`)
   records income in "Gifts received" into one account or split across
   accounts; the splits must add up to the cash counted; once per
   currency.
6. Seasons (`/gift-register/seasons`): a date range (≤ 2 years) and a
   budget per currency; gifts given dated in it plus planned amounts of
   their events with no gift given yet count against it. The worker
   raises the 80 % and 100 % alerts as budget alerts (ADR-057): one per
   season, currency, level and person who can open the register (owner
   and co-editor), listed in `GET /budget-alerts`, the Budgets alert list
   and the dashboard alerts card (`source: gift_season`, opening the
   season), snoozed and dismissed with `PATCH /budget-alerts/{id}` like
   any budget alert, and shown with their status on the season page. Only
   the owner is notified. Alerts no longer reached are cleared.
7. Co-editor (owner only): `PUT /gift-register/co-editor` invites one
   friend (a pending invitation, `register.invitation`; one at a time,
   409 `co_editor_invitation_pending`); the friend is notified without
   names and answers from their inbox (`GET /gift-register/invitations`,
   `POST …/invitations/{id}/accept|decline`, web and mobile
   `/gifts/invitations`, an entry on Gifts home); the owner can cancel
   while it is pending (`DELETE /gift-register/co-editor/invitation`) and
   is told the answer. Only after accepting does the friend see and edit
   the whole register (not who the co-editor is). Entries show who added
   them (you, the owner, the co-editor or "a former editor"). Removal
   (`DELETE /gift-register/co-editor`) and leaving (`POST
   /gift-register/registers/{id}/leave`) end access in that request.
8. Void (`POST /gift-register/gifts/{id}/void` with an optional reason;
   `DELETE` voids too) and restore (`…/restore`): a voided gift is listed,
   marked voided with its reason and who voided it, but counts nowhere —
   totals, reciprocity, suggestions, seasons, envelope totals and the
   planned-amount rule. Its envelope number is free again; restoring
   refuses a number or transaction taken meanwhile, and cash already
   counted and deposited (`count_deposited`, as a new entry would; an
   edit moving an entry there is refused the same way). Both clients edit
   (with `version`), void and restore gifts from every gift row.
9. Lend & Borrow: forgiving an amount records a gift given on the lender's
   register (card named after the other person unless `gift_family_id` is
   sent; `record_as_gift: false` skips it), linked both ways
   (`iou_forgivenesses.gift_record_id`, `gifts.iou_forgiveness_id`). Things
   I Own: an item given away can be recorded as a gift given (an item, the
   estimated value), linked both ways (`owned_item_disposals.gift_id`,
   `gifts.owned_item_id`, source `things_i_own`); see §3.38. These links,
   like a linked transaction, are shown only to the person whose record it
   is; the co-editor sees the gift without them, and the owner's data
   export leaves out the co-editor's.

#### Rules and safeguards

- Private: only the owner and the co-editor (while they have not blocked
  each other) can read or change any part of a register; everyone else
  gets 404 (RLS through `montra.can_access_gift_register`).
- Reciprocity is history, never a debt: no response uses the words owe,
  due or debt (tested); totals stay per currency; items are estimates.
- History is kept: gifts are voided, not deleted. A card with gifts
  (voided ones included) cannot be deleted (409 `family_has_gifts`):
  archive it; an event with gifts cannot be deleted (409
  `event_has_gifts`).
- Access starts only when the invited friend accepts
  (`montra.accept_gift_register_invitation`, SECURITY DEFINER: still
  friends, not blocked, no co-editor yet); a block hides a pending
  invitation.
- Notifications (category `gift_register`, no names or amounts): "An event
  in your gift register is in 3 days." (owner only), "Your gift season
  budget is 80 % used." / "…is fully used." (owner only), "You're invited
  to co-edit a gift register." (the invitee), "Your gift register
  invitation was accepted." / "…declined." (the owner).
- Payments and deposits are the actor's own transactions, visible to them
  only; editing a gift never edits its transaction.

#### Web

`web/src/features/gift-register/`: Gifts home, families and family card,
events and event page (Reciprocity card, suggestion with "Why this
number", Mark given), add gift, envelope counting mode (full screen,
keyboard-first, Enter to the next envelope, denomination counter on
Finish), seasons (with each alert's status, snooze and dismiss),
settings (rule, relation table, co-editor invitation, cancel, remove,
leave), the invitations inbox, edit / void / restore on every gift row,
the transaction picker (link existing), the per-event rule and inline
event creation in Add gift, and export; the `gift_events` dashboard
widget, season alerts in the Budgets alert list and dashboard alerts card,
calendar kind `gift_event`, search sections and notification links.

#### Mobile

`lib/features/gift_register/` mirrors the web screens with large tap
targets in envelope mode (the keyboard action saves and returns to the
family field); routes under `/gifts` (including `/gifts/invitations`);
dashboard card `gift_events`; the same invitation, void / restore / edit,
transaction picker, per-event rule, inline event and season alert flows
as web; gift rows link back to the owned item (Things I Own) when the gift
records one.

#### Data

`gift_registers`, `gift_relation_amounts`, `gift_families`, `gift_events`,
`gifts`, `gift_event_counts`, `gift_seasons`, `gift_season_budgets`,
`gift_register_invitations` (migration 000046; 000050 adds the foreign key
on `gifts.owned_item_id`; 000053 adds the invitations, `gifts.voided_at` /
`voided_by` / `void_reason`, the accept and leave functions, and moves the
season alerts into `budget_alerts.gift_season_id` / `currency`, dropping
`gift_season_alerts`).
The data export has a section per
record kind for the owner's register; account deletion deletes the
owner's register and removes them as co-editor elsewhere (their entries
stay with that register's owner, shown as added by a former editor).

#### Background work

`gift_register.reminders` (hourly), `gift_register.evaluate_seasons`,
`gift_register.notify_invite` and `gift_register.notify_invite_answer`
(outbox). Leaving no longer goes through the worker.

#### Limits and not yet available

5,000 gifts and 2,000 family cards per register (`GET /limits`), 50
seasons. One co-editor. No conversion between currencies, no contact
matching, no reminders to the families themselves.

### 3.38 Things I Own: warranty, service and cost of ownership

#### What a person can do

Turn a purchase into an item with a life: from an expense ("Track this
item", or the "Track warranty?" prompt on large expenses), from a receipt
(its pages become the invoice), from a bought Think Twice item, or by hand.
Keep the model, serial number, seller, room, category, photos, invoice and
warranty card; the return window (7, 10, 15 or 30 days), the warranty
(months from purchase or installation), extended warranties and insurance
(provider, end date, the last 4 characters of the policy reference, cost
optionally linked to its expense). Set service schedules (every N months,
every N km or hours, or whichever comes first) and log services and
repairs (cost typed, linked or recorded as a new expense, under warranty
yes/no, job card). Log readings and "Used it" check-ins. See coverage
badges (Returnable, In warranty, Extended warranty, Insured, Out of
warranty), the total cost of ownership per currency with every part
itemized, cost per use as a falling curve, and a "Check it now" checklist
before a warranty ends. When something breaks, tick what goes into a claim
pack (invoice, warranty card, photos, serial number, service history, the
issue) and download or share the PDF; log the claim and, when it ends with
a replacement, the new item carries the warranty over. End the item's
life: sold (sale price, buyer label, optional income in "Sale of personal
items"; the cost of ownership becomes net), given away (optionally recorded
as a gift given in the Gift Register: a family card, the estimated value
pre-filled from the purchase price and labelled "estimated", linked both
ways), discarded, lost or stolen. The home inventory groups items by room or category, valued at the
purchase price, a value you enter, or straight-line depreciation (always
"estimated"), and exports as PDF or CSV.

#### How it works end to end

1. `GET /owned-items/prefill` shows what a transaction, receipt or
   wishlist item fills in; `POST /owned-items` (Idempotency-Key) creates
   the item. Several items can share one transaction, each with its own
   price share; shares never exceed the transaction amount
   (`price_share_exceeded`, checked under a lock on the transaction).
2. `GET /owned-items/track-prompt` evaluates the prompt rule (an expense
   at or above the threshold, default 5,000 in the base currency, same
   currency only, in categories named Electronics, Appliances, Furniture
   or Vehicles or the ones chosen in `PUT /owned-items/settings`), with the
   reason; `POST /owned-items/track-prompt/dismissals` hides it for good.
3. Coverages, documents (purposes `owned_item_photo` and
   `owned_item_document`, location metadata refused), schedules, services,
   readings, check-ins and claims are sub-resources of the item; every
   change bumps the item's version.
4. `ownership.reminders` (hourly) sends the §5.4 B reminders (return
   window 2 days before it closes, warranty 30 and 7 days before it ends,
   service due, cover renewal 30 days before insurance ends) exactly once
   per threshold: a row in `owned_item_reminders` is the sent-marker and
   the notification is sent only when it is inserted. Ended items are
   never candidates, so reminders stop with the item's life.
5. `POST /owned-items/{id}/claim-packs` renders the PDF with
   `reports/render` (pictures as pages, PDF documents attached inside),
   stores it privately (file purpose `claim_pack`, expiring like other
   exports) and answers no URL; `.../claim-packs/{pack}/access` issues a
   short-lived signed link for the owner only.
6. `POST /owned-items/{id}/end` (Idempotency-Key) records the end of
   life; `/repair` and `/back` move it in and out of repair. Given away
   with `record_gift` (`family_id`, or `family_name` for the one active
   card with that name or a new card; `estimated_value`, default the
   purchase price; `currency`; `note`) also records a gift given (an item)
   on the person's own Gift Register through
   `giftregister.RecordFromFeature`, wired in `internal/app`; the gift caps
   apply and the whole end of life is refused if the gift is.
7. Lend & Borrow: lending a thing with `owned_item_id` puts the owned item
   in `lent`; returned puts it back to `owned`; lost or damaged sets
   `lost`; given away sets `given_away`. Think Twice: `wishlist_item_id`
   tracks a bought item ("Track this item"); the item shows the same
   regret check, answered through Think Twice.
8. Accessories: `parent_item_id` on create, or on `PATCH /owned-items/{id}`
   later, links an item as an accessory of another (a case to a phone);
   `clear: ["parent_item_id"]` unlinks it. Both clients offer an "Accessory
   of" picker on the edit form and an Accessories card on the parent
   (link, unlink; `accessory_count` on list items and `version` on item
   references make this possible without reloading every item). A
   vehicle measured in km links to its fuel page in My Price Book.
9. Services and repairs take job cards (`documents` of kind `job_card`)
   on both clients.

#### Rules and safeguards

- Accessories are one level deep: the parent must be one of your items
  still in its life, not the item itself, not an accessory, and an item
  with accessories cannot become one (422 on `body.parent_item_id`:
  `accessory_parent_invalid`, `accessory_of_itself`,
  `accessory_parent_is_accessory`, `accessory_has_accessories`,
  `accessory_parent_ended`), so no cycle can form and an ended item's
  cost of ownership never gains accessories. A per-person transaction
  lock, taken before the item's row lock, makes two concurrent links
  queue (one succeeds, the other gets the 422) instead of nesting items
  or deadlocking. Links are audited on the item.
- Exact money: cost of ownership = purchase + extended warranty and
  insurance costs + services and repairs + accessories (items linked with
  `parent_item_id`) − sale price, per currency, each total exactly the sum
  of its parts. Cost per use divides the item-currency total (rounded half
  away from zero) by check-ins, estimated uses (flagged `estimated`) or
  distance from readings (per km or hour); other currencies are listed as
  excluded, never converted.
- Serial and model numbers are allowed (an IMEI is fine); card, account
  and policy numbers are refused (`contains_secret`), and policy
  references keep 4 characters at most (`masked_only`).
- A voided linked transaction leaves the item in place with the warning
  `linked_transaction_voided`.
- A lent item changes only through Lend & Borrow (`item_on_loan`); an
  ended item cannot change (`item_ended`) and keeps its history.
- Private: owner-only RLS; anyone else gets 404. Notifications (category
  `ownership`) carry no item names or amounts; deep links carry IDs only.
- Documents count toward the storage allowance; at most 1,000 items.

#### Web

`web/src/features/things-i-own/`: list with filters, item detail
(badges, Check it now, cost of ownership, cost-per-use curve, timeline),
item form, claim flow, inventory and settings; the `ownership` dashboard
widget, calendar kinds, the search section, the prompt on the transaction
page, "Track this item" on receipts and bought wishlist items, and the
owned-item picker when lending a thing.

#### Mobile

`lib/features/things_i_own/` mirrors the web screens; the claim pack is
shared through the share sheet.

#### Data

`ownership_settings`, `owned_items`, `owned_item_events`,
`owned_item_coverages`, `owned_item_documents`,
`owned_item_service_schedules`, `owned_item_services`, `owned_item_usage`,
`owned_item_claims`, `owned_item_claim_packs`, `owned_item_disposals`
(`gift_id`: the Gift Register gift recording a given-away item, foreign key
added by migration 000050), `owned_item_reminders` and
`owned_item_prompt_dismissals` (migration 000047), plus foreign keys on
`item_loans.owned_item_id` and `wishlist_items.owned_item_id`. The data
export has a section per table; account deletion deletes them all.

#### Background work

`ownership.reminders` (hourly).

#### Limits and not yet available

1,000 items per person, 60 documents per item, 10 schedules per item,
claim packs up to 40 MB of documents. No warranty data is fetched from
anywhere. Fuel fill-ups in My Price Book (§3.39) add odometer readings
through `AddUsageReadingInTx` (once per fill-up) and remove them through
`RemoveUsageReadingInTx`, so km-based service schedules move with them.

### 3.39 My Price Book: prices paid and personal inflation

#### What a person can do

Track the things they buy again and again (milk, rice, petrol, a haircut,
the maid's salary) as products with a name, a group to compare brands
("Milk"), a unit (kg, g, L, ml, piece, pack, km, hour, visit, month) and a
default pack size. Add prices three ways: from a reviewed receipt (lines
matching a product's auto-capture rules are suggested: "3 tracked products
found on this receipt. Add prices?", with the pack size and quantity to
confirm or edit; unmatched lines offer "Track this product"), from an
expense ("Add to Price Book": enter the quantity and unit; the price is the
transaction amount), or by hand, including a quick price check "seen, not
bought". See per-unit price history per store, the cheapest store in the
last 90 days, pack-size changes, a "you usually pay" hint when entering a
price, a shrinkflation flag, My inflation (their own basket, weighted by
what they spend, per currency, next to an official figure they type in)
and, in fuel mode, mileage and cost per km for a vehicle in Things I Own.

#### How it works end to end

1. `POST /price-book/products` (Idempotency-Key) creates a product, with up
   to 10 auto-capture rules (`contains`, `starts_with`, `equals`,
   case-insensitive as category rules, optionally limited to chosen
   merchants). `PUT /price-book/products/{id}` replaces it (version); the
   unit cannot change once the product has points (`unit_locked`). Products
   are archived and restored, never deleted.
2. `POST /price-book/products/{id}/points` (Idempotency-Key) adds a price
   by hand (`kind` bought or seen) or from an expense (`transaction_id`:
   amount, date, currency and merchant come from it; once per product,
   `price_already_added`). The answer carries the point's usual-price hint.
3. Receipts: once a receipt's values are reviewed (its current extraction
   is the person's review, `method` manual; status reviewed or matched),
   `GET /price-book/receipts/{id}/suggestions` matches each reviewed line
   item against the auto-capture rules and the receipt's store, and
   `POST /price-book/receipts/{id}/points` (Idempotency-Key) adds the
   confirmed lines (paid = the line amount; date, store and currency from
   the receipt; once per line and product). Machine-read values that were
   never reviewed are never used (`receipt_not_reviewed`).
4. Fuel: a product in fuel mode (unit L) links to a vehicle in Things I Own
   measured in km. `POST /price-book/products/{id}/fuel-fills` records
   litres, the price per litre or the total, the odometer reading and
   whether the tank was filled to full; the reading is added to the
   vehicle's usage once (idempotent by the fill-up), moved when corrected
   and removed with the fill-up. `GET /price-book/vehicles/{id}/fuel` is
   the vehicle fuel page. A fuel product linked to a vehicle takes bought
   prices only as fill-ups (ADR-067): a plain bought point by hand, from a
   transaction or from a receipt answers 422 `fuel_fill_required`, so
   mileage and the fuel page cannot silently miss a purchase; price checks
   (seen) stay allowed, and fuel without a vehicle still takes plain
   points. "Add to Price Book" on an expense therefore asks a fuel
   product for litres, the odometer reading and whether the tank was full
   and records a fill-up with the transaction (web and mobile), and a
   receipt match for such a product is shown with `fill_up_required` (not
   addable there, not counted in `found_count`). On web and mobile the
   receipt's Price Book panel and the receipt prices page link such a line
   straight to the product's fill-up form (`/price-book/products/{id}?fill=1`,
   IDs only), and adding a price by hand to such a product offers only a
   price check, with "Record a fill-up instead".
5. `GET /price-book/inflation` computes My inflation; the person may enter
   an official figure per currency (`PUT /price-book/inflation/benchmarks/{currency}`)
   and save the day's figure (`POST /price-book/inflation/snapshots`).
6. Insights: rule `price_above_usual` (kind anomaly) records a recent
   bought point that triggered the hint, with the same "Why am I seeing
   this" (the threshold and the points used); it is muted per product like
   other insights and turned off with `hint_insights`.

#### Rules and safeguards

- Exact numbers: per-unit price = paid ÷ (quantity × pack size × unit
  factor), kept as an exact fraction and shown rounded half away from zero
  with the exact decimal, so the rounding is visible. Units convert only
  within a dimension (g↔kg, ml↔L; `unit_dimension`).
- Usual-price hint: at least the threshold (default 15 %, settable 5–50 %)
  above the median per-unit price of the last 5 bought points before it
  (all stores, same currency); it needs 3 earlier bought points and lists
  the points it used.
- Shrinkflation: the pack got smaller while the price per pack stayed within
  ±2 % of the last point at the same store; the per-unit increase is shown
  with both points.
- My inflation, per currency: the basket is every product with a bought
  point in both the last 12 months and the 12 months before; weights are
  each product's share of the basket's spending in the earlier period;
  change = average per-unit price now ÷ before − 1; the rate is the
  weighted average. Every row returns its spend, weight, averages, change
  and contribution, so the rate is reproducible from the table. Coverage =
  the basket's spending in the last 12 months ÷ all spending in that
  currency; under 10 % the figure carries a note. Montra never fetches an
  official figure.
- "Seen, not bought" points are shown hollow and never count in My
  inflation, its weights or the usual price.
- Mileage is computed only between two full-tank fills; partial fills are
  carried into the next full-to-full segment; readings must increase with
  the date (`odometer_out_of_order`). A fill-up's litres are quantity ×
  pack size in L, the same figure its per-unit price and the monthly
  litres use (also after a correction).
- Cheapest store: bought points with a store observed after today − 90
  days (a point 89 days old counts, one 90 or 91 days old does not; price
  checks never do), per currency, with how many points and stores were
  compared.
- Currencies are never mixed: a product's history, hint, chart, cheapest
  store and inflation are per currency. The chart is one chart per
  currency with a line per store on a date axis (web and mobile), price
  checks drawn hollow, with a text summary and a table alternative.
- Private: owner-only RLS; anyone else gets 404. No outside price, product
  or CPI feed and no AI.

#### Web

`web/src/features/price-book/`: products list (latest per-unit price,
12-month change chip, flags), product form, product page (per-store chart
with hollow price checks, the points table with each formula, hints,
cheapest store, pack changes), My inflation, vehicle fuel page and
settings; the receipt panel and page, "Add to Price Book" on expenses, the
search section and the `price_above_usual` insight.

#### Mobile

`lib/features/price_book/` mirrors the web screens and entry points.
"Track this product" from a receipt line opens
`/price-book/new?receipt_id=…&line_item_id=…` (IDs only; the form reads
the line's prefill from the suggestions), on web and mobile.

#### Data

`price_book_settings`, `price_book_products`, `price_book_capture_rules`,
`price_book_points`, `price_book_fuel_fills`, `price_book_benchmarks` and
`price_book_inflation_snapshots` (migration 000048); search history scope
`tracked_products`. The data export has a section per table; account
deletion deletes them all.

#### Background work

None of its own; the daily `insights.generate_all` runs the
`price_above_usual` rule.

#### Limits and not yet available

500 tracked products (archived ones included) and 20,000 price points per
person; the product page carries the newest 200 points
(`GET /price-book/products/{id}/points` pages through the rest). No outside
prices or CPI figures, ever.

### 3.40 Money Map & Trusted Contact

#### What a person can do

Keep a structured "if something happens to me" map of their financial life,
without passwords or numbers, in nine optional sections: accounts (pulled
live from Montra accounts, plus accounts not tracked here), insurance
(type, insurer, the last 4 of the policy reference, sum assured as a label,
nominee, renewal date, where the document is kept), investments (FD, PPF,
EPF, mutual funds, stocks, gold, real estate, NPS, …, typed in, and,
included automatically, their active Investments & Net Worth holdings as
labels with the latest value, "at cost" or a deposit's maturity), loans and
liabilities (credit-card and loan accounts from Montra, home and car loans
typed in, and, included automatically, their open Loans & EMI Planner loans
and what they owe in Lend & Borrow), money owed
to them (open Lend & Borrow IOUs, included automatically), recurring
commitments (bills, subscriptions and recurring rules, each marked
Continue, Cancel or Decide later with a note), valuables and documents
(locker with bank and branch, property papers, items from Things I Own),
people to contact (CA, insurance agent, lawyer, employer HR … with a phone
or email) and a letter. See completeness (sections filled out of sections
marked relevant), get "Review your Money Map." every six months (the
review date is also on the planning calendar, kind `money_map_review`), and
preview exactly what each contact would see. Name 1–3 Montra friends as
trusted contacts with the sections each may see; they accept or decline
and see only the person's name until release. Set release rules
(inactivity 30/60/90/180 days, waiting period 3/7/14 days, any one contact
or two must both ask, optionally tell contacts when they can ask), share
now with a contact (revocable), deny a request, see the access log and
revoke a release. On the contact side, "People who trust you" shows each
person's state (nothing visible, can request, waiting, released), lets
them request access with a note, and opens the read-only copy ("Snapshot
as of {date}") with a watermarked PDF download. Every screen says: "This
is not a will or a legal nomination. Update nominations with your bank and
insurer too."

#### How it works end to end

1. `POST /money-map/start` creates the map; `GET /money-map` is the home
   (sections, completeness, review dates, rules, consent, release state,
   contacts, pending requests). `GET /money-map/sections/{section}` lists
   entries (pulled ones with their live record) and the records included
   automatically: open IOUs, and in liabilities the open loans of Loans &
   EMI Planner (`kind` `loan`: lender label, loan type, what the schedule
   says is owed and the next EMI date, never a loan reference or account
   number; read through `Loans.OpenLoansInTx`, masked in every copy like
   any pulled record), and in investments the active holdings of
   Investments & Net Worth (`kind` `holding`: label, institution label as
   `detail`, `holding_type`, `amount` with `value_basis` `recorded` and
   `value_as_of` and `value_stale`, or `cost` (net invested, "at cost")
   when no value is entered, and `matures_on` for FD, RD and PPF; never
   `ref_last4` or any account or folio number, notes or the linked account;
   read through `Investments.OpenHoldingsInTx`, wired in
   `internal/app/investments_wiring.go`; archived, matured, closed and
   renewed holdings drop out; masked in every copy like any pulled record;
   the holding model has no nominee, so a nominee is added as a typed
   entry); `GET /money-map/sources?section=` lists what a section
   can pull ("Include these 4 accounts?").
2. `POST /money-map/entries` (Idempotency-Key) adds typed fields or a
   pulled record; `PATCH`/`DELETE` carry the version. `PUT
   /money-map/letter` writes the letter. Pulled records stay live (a
   renamed account or a new IOU shows at once) until a copy is taken.
3. `POST /money-map/contacts` names a friend (re-auth); the friend is told
   "{name} has named you as a trusted contact." and answers with
   `POST /money-map/trusted/{id}/accept|decline`.
4. `PUT /money-map/release-settings` (re-auth) saves the rules; the first
   save records the `money_map_release` consent (`consent_version`).
5. `money_map.scan` (hourly) runs the state machine: after the inactivity
   period (no sign-in, session use or check-in answer) it sends check-in 1
   ("Are you okay? Tap to confirm it's you.", in-app, email and push),
   then 2 and 3 five and ten days later; 14 days after the first the map
   becomes `contact_may_request`. Any sign-in (an auth hook) or `POST
   /money-map/check-in` returns it to `active_owner` and cancels a pending
   release; contacts who asked are told "Access to {name}'s Money Map was
   not released."
6. A contact taps Request access (`POST /money-map/trusted/{id}/request`,
   optional note): the person gets "Someone requested access to your Money
   Map." on every channel, ignoring quiet hours. With two required, the
   waiting period starts once both asked. If fewer than two contacts who
   can ask remain (the owner removes one, one declines, deletes their
   account or is blocked), who can ask switches to any one contact and the
   person is told "Who can ask for your Money Map changed."; a request
   already made then starts the waiting period. `POST
   /money-map/requests/{id}/deny` (re-auth, two-step when on) cancels it and
   blocks that contact for 30 days.
7. When the waiting period ends with no answer and the person did nothing
   (no session use, sign-in or check-in) in the last 24 hours, the scan takes one encrypted copy per accepted
   contact (their sections only) and tells them "{name}'s Money Map is now
   available to you." `GET /money-map/snapshots/{id}` and `…/pdf` (streamed,
   watermarked with the contact's name and date) are logged as a view or
   download in the person's access log. `POST /money-map/revoke` wipes every
   copy at once and tells contacts access was withdrawn.

#### Rules and safeguards

- Never stored: passwords, PINs, OTPs, CVVs, net-banking IDs, full
  account, card or policy numbers, Aadhaar or PAN. Every text field, the
  letter and request notes are checked (`contains_secret`, with the
  field): any run of 9 or more digits is refused unless it is a phone
  number with + and the country code, a date or an amount grouped like one
  (`5,00,000`, `1,000,000.50`). Digits in another script (Devanagari,
  fullwidth), no-break spaces, other dashes, underscores, dot- or
  slash-separated groups and invisible characters hide nothing, and Hindi
  labels (पिन, ओटीपी, पासवर्ड, खाता संख्या …) count like English ones. The phone field takes + and the country code, exactly 10 digits
  or a short local number (`invalid_phone` otherwise). References keep the
  last 4 characters (`masked_only`; the web and mobile fields keep the
  last 4 of a pasted number).
- Records pulled from Montra are not checked where they are saved, so
  every preview, snapshot and PDF masks text that matches the check
  (`SBI 30012345678901` shows as `SBI ••••8901`); the owner's preview says
  something was masked.
- Everything typed, the letter, request notes and copies are encrypted at
  rest under the `money_map` key purpose (ADR-054); content never reaches
  logs, audit changes, idempotency records, notifications or staff.
- Before release a contact sees the person's name only; nothing they can
  read depends on the map's content (an empty and a full map answer
  identically on every endpoint, and check-ins under way are not shown).
  Contacts reach only their own row and copy through narrow database
  functions, which enforce the request rules themselves.
- One request per contact per cycle; a denied contact waits 30 days. No
  release within 24 hours of any activity of the person.
- Re-authentication for adding, changing or removing contacts, release
  rules, sharing now and denying. Removing a contact revokes any copy and
  tells them "You're no longer a trusted contact for {name}."
- Downloads already made cannot be recalled; the screens say so before
  release and before sharing.
- No legal claim: this is not a will or a nomination.

#### Web

`web/src/features/money-map`: home (`/money-map`: explainer and Start,
completeness and review, release banner with I'm here / Deny / Revoke,
trusted contacts with preview and share now, release rules with the
consent, access log), section editor (`/money-map/sections/:section`, typed
entries, "pull from Montra" picker, decisions, automatic IOUs, loans and
holdings (the holding type, value with its date or "at cost", stale and
maturity in `format.ts`), letter editor), preview (`/money-map/contacts/:contactId/preview`), People who
trust you (`/money-map/trusted`) and the copy viewer
(`/money-map/trusted/snapshots/:snapshotId`, PDF download as a blob).
Sensitive actions use the shared re-authentication prompt. Notification
category `money_map` and the `money_map_release` consent are labelled in
settings. Tests: vitest + MSW + jest-axe in the folder; Playwright
`web/e2e/money-map.spec.ts` (owner and contact: build, nominate, accept,
share now, view, stop sharing; and preview as a contact with a masked
account name, then remove the contact). Section, preview, copy and People
who trust you have permission-denied views; the contact side carries the
disclaimer and never says whether the person is active.

#### Mobile

`mobile/lib/features/money_map`: the same screens (`/money-map`,
`/money-map/sections/:section` with entry forms, letter, release settings,
access log, preview, `/money-map/trusted`, `/money-map/snapshots/:id` with
the PDF handed to the share sheet), Settings entry, deep links for the
`money_map` notifications, re-authentication through `runWithReauth`,
English and Hindi. A stale edit (409 `VERSION_CONFLICT`) reloads the fresh
record and says so; the letter can be marked not relevant; the preview
explains masked text. Holdings included automatically read with their
type, value and date or "at cost", stale mark and maturity
(`moneyMapHoldingLine`). Widget and provider tests in
`mobile/test/features/money_map` (`money_map_holding_line_test.dart` for
holdings).

#### Data

`money_maps`, `money_map_entries`, `money_map_contacts`,
`money_map_requests`, `money_map_snapshots` and `money_map_access_log`
(migration 000049), consent type `money_map_release`, notification
category `money_map`. The person's data export has a `money_map` section
(decrypted: map, entries, contacts, requests with notes, access log, which
copies exist; never a copy's content; as a contact: the requests you made
with your own note and your views and downloads). Account deletion deletes the map;
if it was released, the release copies stay with their contacts for 90
days and are then purged.

#### Background work

`money_map.scan` (hourly, every map in batches with a keyset cursor),
`money_map.review` (daily, due maps selected in SQL batch after batch),
`money_map.purge` (daily), `money_map.notify` (outbox) and
`money_map.recheck` (outbox `money_map.contacts_changed`, after a contact
declines).

#### Limits and not yet available

500 entries per map, 3 trusted contacts, letter up to 8,000 characters.
Pulled IOUs are all open IOUs, and the same holds for open loans and
active holdings (they cannot be excluded one by one). The
check-in grace period is fixed at 14 days with 3 attempts. Not a will or
a legal nomination; nothing is filed anywhere.

### 3.41 Automation Rules

#### What a person can do

Write rules of the form "when a transaction looks like this, do that"
(docs/WAVE3_FEATURES.md §5): conditions combined with ALL or ANY (up to
10: description contains, starts with or equals, case-insensitive and
literal; merchant is or is not; amount between, equals, above or below in
one currency; type; account; category or uncategorized; tag has or lacks;
payment method; day of week or month; currency; source) and up to 10
actions run in order (set category or merchant, add or remove tags, append
a note, mark reimbursable with a payer, assign a Cash Drawer envelope,
propose adding it to a group, notify me, stop processing). They choose the
sources a rule runs for, whether it also runs on edits, and whether it may
overwrite values they set by hand (off by default). They create, edit,
reorder (drag or keyboard), enable or disable, duplicate and delete rules,
preview a rule against the last 90 days, apply it to past transactions
with progress and undo, see on each transaction "Changed by rule {name}: …"
with undo per rule, see per-rule stats, and confirm or dismiss group
proposals in an inbox.

#### How it works end to end

1. `POST /automation/rules` (Idempotency-Key) validates the rule
   (`domain/automation`) and checks every reference is the person's own;
   the rule goes last in the order and its definition is saved as version
   1 in `automation_rule_versions`. `PATCH /automation/rules/{id}` saves a
   new version; `POST /automation/rules/reorder` sets the order.
2. A new expense, income, refund or reimbursement (`POST /transactions`
   or any feature through `finance.CreateInTx`) runs the person's enabled
   rules for its source inside the same database transaction, after
   category rules and the Cash Drawer envelope choice: each rule sees the
   state the earlier ones left, `stop_processing` ends the run, and
   changes go through `finance.ApplyAutomationInTx`, which never runs the
   rules again. Fields the person set by hand are recorded in
   `automation_manual_fields` and kept unless the rule overwrites manual
   values. Each match is an `automation_applications` row and each changed
   field an `automation_changes` row with its old and new value.
3. `PATCH /transactions/{id}` marks the edited fields as set by hand and
   runs the rules with `run_on_edit`.
4. `POST /automation/preview` plans a saved or draft rule over a range
   with the same loader and planner the run uses, so it lists exactly what
   applying would change, with skipped actions and their reasons.
5. `POST /automation/rules/{id}/runs` (Idempotency-Key, the previewed
   version) queues `automation.apply`, which applies that rule version in
   batches with a saved cursor; `GET /automation/runs/{id}` shows
   progress; `POST /automation/runs/{id}/undo` queues `automation.undo`.
6. `GET /automation/transactions/{id}/history` shows what rules did;
   `POST /automation/transactions/{id}/undo` restores one rule's changes or
   all of them, newest first, leaving fields edited by hand or changed
   since.
7. A group proposal is an `automation_suggestions` row and an `automation`
   notification; `POST /automation/suggestions/{id}/confirm` records the
   group expense through the groups service, and only then is anything
   shared.

#### Rules and safeguards

- Order: category rules first, then Automation Rules in the person's
  order; rules never retrigger themselves (ADR-058).
- A field set by hand is never overwritten unless the rule says so; undo
  never touches a field edited by hand after the change.
- No regular expressions; up to 10 conditions and 10 actions; 100 rules
  per person; an apply-to-past run covers at most 50,000 transactions
  (`apply_range_too_large`); one run or undo at a time.
- Notifications use safe text only ("A rule flagged a transaction for
  you."), never for past transactions; deep links carry IDs only.
- Mark reimbursable goes through Reimbursement Claims (the expense is
  marked for the payer label, `source` rule, and can go into a claim; an
  expense already in a claim is skipped) and assign envelope through Cash
  Drawer (cash accounts only); a feature that is not wired in skips the
  action as `action_unavailable`.
- Every source of new expenses, incomes, refunds and reimbursements goes
  through the rules: by hand, refunds, statement imports, recurring
  posts, receipts, integrations, and features that record a transaction
  (Cash Drawer spends and count fixes, Gift Register payments, Think
  Twice, Things I Own, card fees). Transfers, group and settlement
  records, lending, kitty, adjustments, claim payments and Splitwise
  imports (group records) are owned by their workflows and never match.
  A feature that records something with the new transaction (a Cash
  Drawer envelope) does it before the rules run (`finance.CreateInTxThen`),
  so the rules keep it as the person's choice.
- Cost: a create reads the enabled rules (one indexed query) and nothing
  more when none applies to its source; a rule's change on a new
  transaction rides on its `transaction.created` event; imports and bulk
  edits read the records the rules refer to once per batch.
- Apply-to-past runs, their undo and bulk edits lock transactions in one
  (uuid) order, and starting or undoing a run is serialized per person,
  so they cannot deadlock or overlap.
- Group records are created only when the person confirms a proposal; the
  person's own transaction does not change.

#### Web

`/automation` (rules list with reorder handles, stats and recent runs),
`/automation/new` and `/automation/:ruleId` (editor with condition and
action builders, live preview and apply to past), `/automation/runs/:runId`
(progress, cancel, undo) and `/automation/suggestions` (proposal inbox).
The transaction detail page shows the rule history with undo.

#### Mobile

`lib/features/automation/` mirrors the web screens (rules list, editor
with live preview, apply to past and run screen, suggestions inbox); the
transaction detail screen shows the rule history with undo.

#### Data

`automation_rules`, `automation_rule_versions`, `automation_runs`,
`automation_applications`, `automation_changes`, `automation_suggestions`,
`automation_manual_fields` (migration 000057). All are in the data export
as their own sections and deleted with the account.

#### Background work

`automation.apply` and `automation.undo` (on demand). Notifications use
the `automation` category (events `automation_flagged`,
`automation_suggestion`, `automation_run_finished`).

#### Limits and not yet available

Proposals split equally between the group's active members. A
reimbursable mark that the person re-entered by hand with the same payer
after a rule set it is treated as the rule's (undo removes it). Tags are
one field for "set by hand": after the person edits any tag, undo leaves
every earlier rule tag change on that transaction (`edited_by_hand`).

### 3.42 Loans & EMI Planner

#### What a person can do

Add a loan (home, car, two-wheeler, education, personal, gold, consumer
durable EMI, no-cost EMI, loan against property, other) on one of their
liability accounts: lender label, a reference of at most 4 characters,
principal, annual rate, start date, EMI day, first EMI date, tenure (or
tenure from the EMI they pay), processing fee and, for a no-cost EMI, the
GST from their statement. A live preview shows the EMI, total interest,
end date and every row before saving. See the full amortization schedule
(opening, EMI, interest, principal, closing) with each installment
upcoming, due (within 5 days), paid, partially paid, overdue or skipped.
Link EMI payments to real transactions, from suggestions or by hand, in
part or in full. Record a part-prepayment (reduce tenure or reduce EMI), a
floating-rate change (keep the EMI or change it), a moratorium (interest
capitalized or paid) or a foreclosure with its charge, each previewed old
versus new first. Run what-ifs that are never saved unless applied ("pay
50,000 extra in March", "pay 5,000 more every month"). Switch a loan to
the lender's own schedule (typed or pasted as CSV) and see how it differs
from Montra's formula. See interest and principal per financial year. Plan
the way out of debt across loans and credit cards with avalanche, snowball
or a custom order and an extra monthly amount. Every figure expands to its
formula, inputs, unrounded value and rounding.

#### How it works end to end

1. `POST /loans/preview` computes the schedule of the terms (nothing is
   saved); `POST /loans` (Idempotency-Key) validates them, checks the cap
   and stores the loan in `loans` with its schedule materialized in
   `loan_installments` by `domain/loancalc`: EMI = P·r·(1+r)ⁿ ÷ ((1+r)ⁿ − 1)
   rounded up, interest = round(opening × r) half away from zero, the last
   installment pays what remains so the schedule ends at exactly zero. The
   liability account's balance is not touched.
2. `GET /loans/{id}` returns the terms, totals, events, explanations and
   the schedule-versus-account check; when they differ the client offers
   the existing `POST /accounts/{id}/adjustments` with
   `adjust_target_balance`. `GET /loans/{id}/schedule` adds each
   installment's status and linked payments.
3. `GET /loans/{id}/suggestions` matches transactions paid into the loan's
   account or naming the lender, within ±1 % of the amount and ±5 days of
   the due date; `POST /loans/{id}/links` (Idempotency-Key) records "This
   is EMI #14" in `loan_installment_links` and `DELETE
   /loans/{id}/links/{link_id}` removes one (kept as history). A link never
   changes a balance. When every installment is paid the loan closes as
   repaid.
4. `POST /loans/{id}/what-if` compares the schedule with hypothetical
   events side by side (interest saved = the difference of the two
   schedules, exactly). `POST /loans/{id}/events` (Idempotency-Key)
   records the same event in `loan_events` and the stored schedule becomes
   exactly the previewed one; `POST /loans/{id}/events/{event_id}/confirm`
   and `…/void` follow up planned and mistaken ones. A foreclosure closes
   the loan; voiding it reopens.
5. `POST /loans/lender-schedule/parse` reads a pasted table, `PUT
   /loans/{id}/lender-schedule` stores it as a new revision in
   `loan_lender_rows` and uses it as the schedule, and `POST
   /loans/{id}/use-formula` switches back. On the web the import dialog shows
   each pasted row next to Montra's current schedule before saving.
6. `GET /loans/{id}/financial-years` sums interest and principal
   scheduled and paid per April–March year; the Tax Saver reads the same
   figures through `Loans.FinancialYearInTx`.
7. `GET /loans/planner` lists the debts the planner can include and the
   saved settings; `POST /loans/planner/simulate` runs every strategy
   month by month (at most 600 months; total interest = Σ monthly interest
   rows); `PUT /loans/planner/preset` saves the settings in
   `loan_planner_presets`. Cards managed in Credit Card Manager bring
   their APR and minimum-due rule (`source` `card_manager`); every other
   credit-card account is listed as before (`source` `account`), each
   once. A card's balance leaves out what the open loans on its account
   (its card EMIs) still owe (`in_loans`), because each card EMI is
   planned as its own loan: total debt equals what the accounts owe.
   A loan created from a card purchase (Credit Card Manager's card EMI,
   through `CreateInTx`) shows "From card purchase" (`card_purchase`) and
   is not compared with the card's balance.
8. `loans.reminders` sends `loans` notifications: "An EMI is due in 3
   days.", "An EMI is overdue." and "Your loan schedule changed.", once
   each through `loan_reminders`. `GET /loans/summary` feeds the `loans`
   dashboard widget; the calendar shows kind `emi_due`; search has a
   `loans` section by lender label; Money Map includes open loans in
   "Loans and liabilities" (§3.40).

#### Rules and safeguards

- A loan is a plan beside the ledger (ADR-059): the liability account's
  ledger balance stays the truth, linking and recording events never post
  a transaction, and differences are shown, never fixed silently.
- One currency per loan (its account's); amounts are integer minor units;
  rates are parts per million of 1; every intermediate value is exact.
- Keeping an EMI that never repays answers `emi_below_interest`; past 600
  installments `tenure_limit_exceeded`; prepaying everything
  `prepayment_exceeds_balance`.
- A lender schedule decides its loan's schedule: recorded prepayments are
  kept as payments, rate changes and moratoriums are not recorded on it
  (`event_not_supported`); what-ifs on it are labelled estimates.
- A closed loan keeps its terms, events and lender table (`loan_closed`):
  voiding its foreclosure (or removing a payment of a repaid loan) reopens
  it first. An archived loan answers `loan_archived` until restored.
- Edits carry the version (409 `VERSION_CONFLICT` when stale); creates,
  events and links are idempotent; voided events and removed links stay as
  history; every change is audited and on the timeline.
- Private: owner-only RLS, 404 for anyone else. Lender references keep at
  most 4 characters (`masked_only`); card, account and loan numbers in text
  are refused. Notifications carry no amounts or lender names; deep links
  carry the loan ID only.

#### Web

`/loans` (list with outstanding per currency, next EMI and debt-free
date), `/loans/new` (form with live preview), `/loans/:id` (summary,
schedule table, payments, events, what-if panel, timeline, financial
years, lender schedule), `/loans/:id/edit` and `/loans/planner` (strategy
comparison, month-by-month table, per-debt balance chart with a table
fallback); the `loans` dashboard widget, calendar kind `emi_due` and the
`loans` search section.

#### Mobile

`lib/features/loans/` mirrors the web screens: list, add with live
preview, detail with schedule, payments, events and what-if, lender
schedule, financial years and the planner.

#### Data

`loans`, `loan_events`, `loan_installments`, `loan_lender_rows`,
`loan_installment_links`, `loan_timeline`, `loan_reminders` and
`loan_planner_presets` (migration 000058). The data export has a section
per table; account deletion deletes them all.

#### Background work

`loans.reminders` (hourly).

#### Limits and not yet available

50 active loans per person (closed and archived ones do not count).
Credit-card APR and minimum due come from Credit Card Manager for managed
cards and are entered in the planner for the others; broken-period and daily-reducing interest come
only from a lender schedule.

### 3.43 Reimbursement Claims: work expenses claimed back

#### What a person can do

Mark work expenses reimbursable for a payer label ("Acme Corp", "Client
X"): one at a time, in bulk from the transactions list, or with an
Automation Rule. Filter transactions by reimbursable. Build a claim for one
payer in one currency from the reimbursable expenses not yet claimed, by
hand or by date range; an expense in another currency carries the exchange
rate entered when it was added (stored and shown, with the rounding). Export
a claim pack: a PDF with the summary table plus only the ticked parts
(receipts as pages or attached PDFs, categories, descriptions, notes) and a
CSV when ticked, downloaded through a short-lived signed link. Track draft →
submitted → approved (an approved amount per item; rejected items go back to
"not claimed" or are written off) → paid (one or more payments, partial
ones allowed) → closed, or cancel. See "Owed by employers" per payer and
currency (approved and unpaid, plus submitted), also in net worth as a
recorded receivable. Show spending net of reimbursements (on by default) or
gross. Get "A claim has been waiting for {n} days" 30 days after submission,
or turn it off.

#### How it works end to end

1. `POST /claims/reimbursables` marks expenses for a payer (`payer_id`, or
   `payer_name` found or created) all or nothing; `POST
   /claims/reimbursables/remove` removes marks. `GET
   /transactions?reimbursable=true|false|unclaimed` filters the list and
   each transaction carries its `reimbursable` mark.
2. `POST /claims` (Idempotency-Key) starts a draft with `items` chosen by
   hand and/or a `range`; `POST /claims/{id}/items` and `DELETE
   /claims/{id}/items/{item_id}` change a draft. A live item holds its
   expense: an expense is in only one open claim (`expense_in_claim`,
   unique index on `reimbursement_claim_items`).
3. `POST /claims/{id}/submit`, then `POST /claims/{id}/approve` with
   per-item decisions (unlisted items approved in full; an approved amount
   is at most the item's claim amount).
4. `POST /claims/{id}/payments` (Idempotency-Key) records money received
   into an account (a `reimbursement` transaction Montra records) or links
   an incoming transaction from `GET /claims/{id}/payment-candidates` (an
   income becomes a reimbursement). More than what is still owed answers
   `claim_overpaid` unless the extra is marked other income. Payments are
   shared between the approved items; the claim is paid when they reach the
   approved total. `DELETE /claims/{id}/payments/{payment_id}` removes one.
5. `POST /claims/{id}/close` (writing off the rest when needed) or `POST
   /claims/{id}/cancel` (no payments; the expenses go back to not claimed).
6. `POST /claims/{id}/packs` (Idempotency-Key) renders the pack with
   `reports/render` (file purpose `claim_pack`, no URL); `POST
   /claims/{id}/packs/{pack_id}/access` answers the signed link.
7. `GET /claims/summary` feeds the claims list card and the `claims`
   dashboard widget; `/analytics/accounts` adds `owed_by_employers` to the
   recorded figures; `PATCH /claims/settings` sets the default view and
   the reminder, and every analytics, dashboard and report request accepts
   `reimbursements=net|gross`.

#### Rules and safeguards

- Counted once (ADR-060): the part of a payment that settles claims is
  never income or spending (`transactions.claim_settled_minor`); what it
  paid back leaves spending at each expense's own date, category and
  merchant in the net view (`transactions.claim_reimbursed_minor`); the
  rest of a payment is other income. Net = gross − reimbursed, per currency,
  identical on Dashboard, Analytics, Reports and in the rollups
  (`analytics_daily.claim_reimbursed_minor`).
- Outstanding = approved − paid, exactly; rejected items never count.
- A claimed expense and a claim payment keep their amount, type and status
  (`claim_linked` on PATCH, void, bulk delete, refunds, transfer conversion,
  lending links and confirming a rule's group proposal; a database guard on
  `transactions` enforces it on every other path). Category, merchant,
  account, date, notes and tags stay editable, by hand, in bulk or by an
  Automation Rule; the net view follows the expense.
- Budgets, insights, My Price Book, the cash leak report and merchant
  spending use the same rule (`finance.SQLNetSpending`): a claim payment
  never reduces spending; in the net view the reimbursed part leaves at the
  expense. A budget with refunds restoring (the default) is net of
  reimbursements in the net view, so its spent matches Analytics; with
  refunds not restoring, or in the gross view, a reimbursed expense keeps
  counting. An unpaid claimed expense always counts.
- Private: owner-only RLS, 404 for anyone else. The reminder (category
  `claims`) has no amounts, payers or titles; its deep link carries the
  claim ID only.

#### Web

`/claims` (tabs Open, Submitted, Paid; the Owed by employers card),
`/claims/new` (builder), `/claims/:id` (items, status timeline, payments,
pack export; "Edit details" and, on a draft, "Add expenses" dialogs in
`components/ClaimEditDialogs.tsx`, tested in `pages/ClaimEdit.test.tsx`),
the reimbursable filter and bulk marking on `/transactions`,
the net-of-reimbursements toggle on Analytics, the `claims` dashboard
widget and search section.

#### Mobile

`lib/features/claims/` mirrors the web screens, including
`/claims/:id/edit` and `/claims/:id/add` (`claim_edit_screens.dart`,
tested in `test/features/claims/claim_edit_test.dart`); packs open through
the share sheet.

#### Data

`reimbursement_settings`, `reimbursement_payers`, `reimbursable_expenses`,
`reimbursement_claims`, `reimbursement_claim_items`,
`reimbursement_claim_payments`, `reimbursement_claim_events`,
`reimbursement_claim_packs`, `reimbursement_claim_reminders` and the
`transactions` and `analytics_daily` claim columns (migration 000059). The
data export has a section per table; account deletion deletes them all.

#### Background work

`claims.reminders` (hourly).

#### Limits and not yet available

200 open claims and 200 payer labels per person, 500 expenses per claim,
claim packs up to 40 MB of receipts. Transfer suggestions may still pair a
claimed expense (converting it answers `claim_linked`). Expenses can be
added only while a claim is a draft, and a claim's payer and currency are
locked once it has expenses; a cancelled claim cannot be edited.

### 3.44 Credit Card Manager

#### What a person can do

Manage each credit-card account as a card: the statement day, due day,
credit limit and last 4 digits (a label; the full number is never stored)
live on the account, and card settings add the APR, a minimum-due rule
for the debt-free planner and reminder preferences. See the current
(unbilled) cycle with its transactions, the last statement (billed) with
its due date, minimum due, payments since the statement and a status (paid
in full, minimum paid, partially paid, unpaid, overdue or paid late), the
last 12
cycles. Record the statement from the bank's PDF or SMS (amount, minimum
due, due date, optional reward points); edits keep every revision and a
void keeps the record (voided statements are listed with their history). Compare any cycle with Montra's own total: the
difference is shown with the transactions on each side. See utilization
(outstanding ÷ limit) with a gentle note above 30 %, and "Spend today, pay
by {date} — {n} days". Record a payment with the existing transfer from a
bank account to the card. Tag charges as finance charges, late fees, GST,
annual fees or other fees, or record a new fee, and see them per cycle.
Turn a purchase into a card EMI, which creates one linked loan in Loans &
EMI Planner (the loan shows the purchase it came from, and the debt-free
planner counts the card's balance without it). Get reminders when a payment is due in 3 days, a statement is
ready to record, or a payment is overdue.

#### How it works end to end

1. `GET /cards` lists the managed cards with utilization, the next due
   date and interest-free days, archived cards, the credit-card accounts
   not managed yet and whether card EMIs are available. `POST /cards`
   (Idempotency-Key) starts managing one of the person's credit-card
   accounts (`credit_cards`, keyed by the account), saving a missing
   statement day, due day, limit or last 4 digits on the account.
2. `GET /cards/{id}` computes cycles with `domain/cardcycle` in the
   person's time zone: cycle n runs from the day after the previous
   statement date through this one, the statement day clamped to the
   month's last day. Montra's cycle total is spends − refunds and credits;
   payments (transfers into the card), opening balances and adjustments are
   never counted. Without a recorded statement the closed cycle shows
   Montra's total as an estimate ("estimate — record your statement for
   exact figures"), never a minimum due or a status.
3. `POST /cards/{id}/statements` (Idempotency-Key) records a statement for
   one of the card's statement dates in `card_statements` with its first
   revision in `card_statement_revisions`; `PATCH
   /cards/{id}/statements/{statement_id}` (version) adds a revision, `POST
   .../void` voids it and `GET .../history` lists every revision.
4. The status uses the payments after the statement date through the due
   date: ≥ statement amount paid in full, ≥ minimum due minimum paid, > 0
   partially paid, 0 unpaid; after the due date anything below the minimum
   is overdue. Late payments (after the due date through the next
   statement date) are shown apart (`paid_after_due`) and never make a
   statement paid in full or minimum paid; once on-time and late payments
   together reach the minimum due an overdue statement becomes `paid_late`
   ("Paid late": a late fee and interest may still apply) instead of
   staying overdue forever.
5. `GET /cards/{id}/cycles/{statement_date}` puts the statement next to
   Montra's total: Montra's side (every counted transaction, adding up to
   the total exactly), the payments (not counted), the counted
   transactions within 5 days before the cycle start and after the
   statement date (flagged when one alone explains the difference) and
   what was left of the previous statement.
6. A payment is `POST /transactions/transfers` from a bank account to the
   card. `POST /cards/{id}/fees` (Idempotency-Key) tags a charge on the card
   in `card_fees` or records a new fee as an expense on the card;
   `DELETE /cards/{id}/fees/{fee_id}` removes the tag (kept as history).
7. `POST /cards/{id}/emis` (Idempotency-Key) checks the purchase (a posted
   expense on the card, not already an EMI) and calls the card EMI hook
   inside the same transaction. `internal/app` wires the hook to
   `(*loans.Service).CreateInTx`, which creates exactly one loan
   (`no_cost_emi` or `consumer_durable`) on the card's account starting on
   the purchase date, with its first EMI on `first_due_on`: the forms
   prefill the due date of the statement that includes the purchase (the
   server's default too), and any date must be after the purchase and
   within a year (`card_emi_first_due_invalid`). No-cost EMIs run for at
   most 60 months, standard ones 120 (`card_emi_tenure_too_long`); Loans'
   cap and rules come back as `card_emi_loan_limit`,
   `card_emi_terms_invalid` or Loans' own code, translated on web and
   mobile. `card_emis` links the purchase and the loan; loan detail shows
   it as "From card purchase" and offers no balance adjustment. No balance
   changes. Without the hook the endpoint answers 503
   `FEATURE_NOT_CONFIGURED` and clients hide the button.
8. `PATCH /cards/{id}` (version) changes settings; `POST
   /cards/{id}/archive` and `/unarchive` stop and restart managing a card.
   `GET /cards/summary` feeds the `cards` dashboard widget; the planning
   calendar shows `card_statement` and `card_due` dates; search finds cards
   by label (section `cards`).

#### Rules and safeguards

Private: owner-only RLS on every table, 404 for anyone else on every route,
and only the owner's own credit-card accounts can be managed. Montra never
moves money and never stores card numbers, CVVs or PINs (`last4` is
exactly 4 digits, 422 `masked_only` otherwise; fee text with a card number
is refused with `contains_secret`). Money is integer minor units in the
card's currency. Creates are idempotent and edits versioned (409
`VERSION_CONFLICT`). The APR and minimum-due rule are used only by the
debt-free planner; a statement's minimum due is never estimated.
Utilization's note compares outstanding × 100 with limit × 30 exactly, so a
card just above 30 % gets it even when the percent rounds to 30.

#### Web

`/cards` (overview with accessible utilization meters), `/cards/:id`
(current cycle, statements, fees, EMIs; record-statement, payment, fee and
EMI dialogs), `/cards/:id/cycles/:statementDate` (comparison) and
`/cards/:id/settings`, in `web/src/features/credit-cards/`; the `cards`
dashboard widget, calendar kinds, search section, notification category
and the `max_cards` limit.

#### Mobile

`lib/features/credit_cards/` mirrors the web screens (overview, detail,
cycle comparison, statement record/edit/void and history, settings,
payment, fee and EMI forms, the dashboard card).

#### Data

`credit_cards`, `card_statements`, `card_statement_revisions`, `card_fees`,
`card_emis` and `card_reminders` (migration 000060), all keyed by the
credit-card account. The data export has a section per table; account
deletion deletes them all.

#### Background work

`cards.reminders` (hourly).

#### Limits and not yet available

30 managed cards that are not archived per person; a card EMI also counts
toward the 50 active loans. Year in Review's card interest is the finance
charges tagged as card fees. Statements are matched to cycles by the card's current statement
day; a bank that moves the statement day needs the day changed in settings.

### 3.45 Investments & Net Worth

#### What a person can do

Keep holdings beyond accounts: fixed and recurring deposits, PPF, EPF, NPS,
mutual funds, stocks, gold (physical, digital or sovereign gold bonds; grams
× the price per gram entered), real estate and other. Each has a label, an
institution label, at most the last 4 characters of an account or folio
number, a currency and an optional linked account. Record cash flows
(invest, SIP installment, redeem/sell, dividend/interest payout, fee), each
optionally backed by one of the person's transactions, and values (an
amount, or units × NAV/price with units to 4 decimals). See the maturity of
an FD (quarterly compounding by default; monthly, half-yearly, yearly or
simple) or RD (monthly installments, quarterly compounding) "as per these
terms" with the calculation and rounding, or the bank's figure "as per
bank"; a PPF/EPF "estimate at {rate} %". Get reminders 30 and 7 days before
a deposit matures; record the payout or a renewal (the next deposit, linked
to the old one). A SIP (and an RD's installments) suggests matching
transactions each month. See gain, XIRR (or "not enough data"), allocation
by type and by currency, stale values (older than 90 days), and the
net-worth timeline per currency with a breakdown per date and an optional
converted total with its rates. Opt in to a monthly "update your values"
reminder.

#### How it works end to end

1. `POST /investments/holdings` (Idempotency-Key) adds a holding; an FD
   opens with an invest flow of its principal; other types may give an
   opening amount. `POST /investments/calculate` previews a deposit.
2. `GET /investments/holdings/{id}` answers the holding with its maturity
   calculation, schedule, estimate, flows, values, value series, XIRR (with
   every flow it used) and renewal chain. `PATCH` edits (versioned);
   `archive`, `restore`, `close` and `mature` change its state (versioned).
3. `POST .../flows` and `POST .../values` (Idempotency-Key) record flows and
   values; `.../void` voids them (kept as history). `GET
   .../link-candidates` and `GET .../sip-suggestions` list matching
   transactions (exact amount and currency, right direction, closest date,
   the linked account's first).
4. `GET /investments/portfolio` (optional `display_currency`) is the
   overview; `GET /net-worth` the timeline (stored daily snapshots plus
   today live); `GET /net-worth/breakdown?date=` one date's parts and
   holdings.
5. Jobs: `investments.reminders` (hourly; maturity 30 and 7 days before,
   monthly value reminder, each sent once through `investment_reminders`);
   `investments.net_worth_snapshots` (hourly; one snapshot per person per
   local day, dated by the person's local date, computed as the person,
   idempotent, in bounded batches of 500 with a keyset cursor so one
   failure never blocks the rest).
6. Shared surfaces: dashboard widget `net_worth`, calendar kind
   `deposit_maturity` (entity `holding`), search section `holdings`,
   notification category `investments`, `/limits` `max_holdings`. Money
   Map (§3.40) includes active holdings automatically in its Investments
   section (`kind` `holding`, through `OpenHoldingsInTx`): type, label,
   institution label, the value with its date and stale flag or "at
   cost", and a deposit's maturity date; labels only, never `ref_last4`,
   notes or the linked account; live until release, copied into
   snapshots, masked in every copy.

#### Rules and safeguards

- No double counting (ADR-062): net worth = accounts (assets − liabilities,
  the `/analytics/accounts` logic) + holdings not already counted in an
  account + Lend & Borrow recorded + outstanding claims (recorded). A
  holding linked to an investment account adds its value as the invested
  part while the account's balance is the cash part; one marked
  `counted_in_account` adds nothing (unless its account is closed: then
  the account no longer counts and the holding does). A holding with no
  recorded value counts at cost (net invested). Archived and ended
  holdings count nothing. Every snapshot equals its parts (check
  constraint), and past snapshots are history the API role cannot
  rewrite, backdate or delete.
- Exact money: deposit maths in exact rationals (the RD cube root to 256
  bits), rounded once half away from zero with the exact value shown;
  currencies are never added silently.
- Labels only: 8 or more digits in a label answer 422 `masked_only`;
  `ref_last4` keeps at most 4 characters; card numbers, PINs and OTPs
  answer `contains_secret`.
- Private: owner-only RLS; anyone else gets 404. Fair use: 500 holdings
  not archived; 2,000 flows and 2,000 values per holding.
- Safe notifications: "A deposit matures in 30 days." / "A deposit matures
  in 7 days." / "Time to update your investment values."; deep links carry
  IDs only.
- No feeds, no advice: values are entered by the person; screens say what
  the numbers are and never what to buy or sell.
- Export and deletion: every investment table is in the data export and
  removed with the account.

#### Where it lives

Backend `internal/investments`, `internal/domain/invcalc`,
`internal/app/investments_wiring.go`; migrations
`20261118000061_investments.sql`, `20261119000061_investments_2.sql`; web
`web/src/features/investments`; mobile `mobile/lib/features/investments`.
Tests: `backend/internal/domain/invcalc`, `backend/tests/api/investments_test.go`,
`backend/tests/api/investments_money_map_test.go` (holdings in Money Map),
`backend/tests/rls/investments_test.go`,
`web/src/features/investments/pages/Investments.test.tsx`,
`web/e2e/investments.spec.ts`, `mobile/test/features/investments`.

### 3.46 Import from Splitwise

#### What a person can do

A group admin brings a Splitwise group's history into an existing Montra
group: upload the group export (CSV) from **Group → Import from
Splitwise**, map each Splitwise name to a current member (exact display-name
matches are suggested; names that can't be mapped stop the import with a
list of who to invite first), enter one rate per other currency if the file
has any, check the preview and confirm. The preview shows the number of
expenses, balance-preserving entries and payments, the date range and
currencies, every member's rebuilt balance next to the file's Total balance
row (they must be equal to continue), each member's change to their group
balance and the skipped rows with a reason. The import history lists every
batch; an admin can undo a batch until any member changes one of its
records. Members see the history and the imported records, marked
"Imported from Splitwise" (and "imported (net)" for balance-preserving
entries).

#### How it works end to end

1. Upload with `POST /files/upload-intent` (purpose `splitwise_import`, CSV,
   10 MB, private; the malware scan applies), then `POST
   /groups/{id}/splitwise-imports` (Idempotency-Key, `file_id`) parses the
   file with `domain/splitwise` (versioned parser) into a draft with the
   suggested mapping.
2. `PATCH /groups/{id}/splitwise-imports/{batchId}` (versioned) sets
   `members` (name → user ID, "" clears) and `rates` (currency → rate).
   `GET` returns the live preview and `blockers`.
3. `POST .../confirm` writes every row through `groups.ImportRecordsInTx`
   in one transaction: one payer for the full cost, or a balance-preserving
   entry for several payers (each pays their net, the full cost in the
   notes), payments as `confirmed` settlements, dated as in the file, with
   the category mapped where a match exists and other currencies converted
   at the rate entered (original amount kept). One activity entry
   `splitwise_imported` ("Imported {n} records from Splitwise") and one
   batch notification; none per row. The balances are re-read in the same
   transaction and must have moved by exactly the planned amounts.
4. `POST .../undo` deletes the batch's expenses and voids its settlements
   (history kept) while nothing was changed; `POST .../discard` drops a
   draft; `GET /groups/{id}/splitwise-imports` is the history.

#### Rules and safeguards

- Exact: every member's group balance from the imported records equals the
  Total balance row to the paisa (ADR-063); a mismatch blocks the import
  (`splitwise_totals_mismatch`).
- Idempotent: the file's SHA-256 (once per group while imported) and a
  fingerprint per row (once per group while active). Re-uploading the same
  file imports nothing; a later export imports only its new rows.
- Undo until changed: an edit (attachments included), deletion, dispute
  (even withdrawn), comment, settlement void, correction or dispute, or a
  linked personal record on any imported record ends it (409
  `splitwise_import_changed` with the reason). A comment racing an undo
  waits for it and is refused once the record is removed (409
  `expense_deleted`). An import creates no personal records, so after an
  undo every member's own accounts, transactions and analytics are exactly
  as before.
- Refunds: an expense row with a negative cost is imported as a
  balance-preserving entry (parser `splitwise-csv-2`).
- Members who left the Splitwise group keep their column; they must be
  mapped to a current member like everyone else (invite them first).
- Permissions: owners and admins change imports (403 for members, as for
  the group's other admin-only actions); members read; non-members get 404.
  No connection to Splitwise: file upload only.
- Notifications carry no amounts or names; the deep link
  `/groups/{id}/splitwise-import` carries IDs only.

#### Web

`/groups/:id/splitwise-import` (history with undo, the upload → mapping →
rates → preview → confirm → result wizard), the entry on the group page,
the badges on group expenses and settlements, and the activity entries.

#### Mobile

`lib/features/splitwise_import/` mirrors the web screens (route
`/groups/:id/splitwise-import`), with the entry on the group screen.

#### Data

`splitwise_import_batches`, `splitwise_import_rows`, the function
`montra.splitwise_batch_change` and file purpose `splitwise_import`
(migrations 000062 and its follow-up). The data export has a
`splitwise_imports` section for imports you started, confirmed or undid;
account deletion deletes your drafts and removes your name and the file
name from imported batches, whose records follow the group rules.

#### Background work

None (the import runs in the confirm request; the activity entry notifies
through `groups.notify_activity`).

#### Limits and not yet available

5,000 rows per export and 30 exports read per person in 24 hours (shown in
`/limits`). The original payer of a several-payer row is not in the export,
so it is imported as a balance-preserving entry.

### 3.47 Tax Saver Tracker (India)

#### What a person can do

Under **Plan → Tax Saver** a person picks an Indian financial year
(April–March) and sees each deduction category's tracked total against the
limit Montra recorded for that year: the bar stops at the limit, any excess
is shown separately, and the remaining room is never negative. Each figure
expands to its formula and inputs. They can:

- add entries by hand (category, description, amount, date in the year,
  optional proofs), or from one of their transactions (an insurance premium,
  an ELSS SIP; interest received for savings interest);
- confirm (or ignore) each pulled source the first time it appears: home
  loans (principal paid → counted in investments and insurance; interest
  paid → self-occupied home-loan interest) and education loans (interest
  paid) from Loans, and PPF, NPS and possible-ELSS mutual-fund contributions
  from Investments;
- say whether they or a parent are senior citizens this year (the 50,000
  health insurance and savings-interest variants);
- lock the year (the pulled amounts are kept as a snapshot; entries cannot
  change) and unlock it after confirming;
- attach proofs (receipts, certificates, rent agreements);
- generate rent receipts (one per month or per quarter) with a blank
  "Landlord PAN" line to fill in by hand;
- export a proof pack (PDF with the proofs, and CSV) for an employer's
  investment declaration;
- turn off the December/January reminder and pin the dashboard widget
  `tax_saver` (otherwise shown January–March).

It is a **tracker, not tax advice**: it never computes tax, an HRA
exemption or a qualifying donation amount, and never recommends a regime.

#### How it works end to end

1. `GET /tax-saver/years` lists the years with a limits table;
   `GET /tax-saver/years/{year}` is the overview (`year` is the start year:
   2026 = FY 2026-27). Every response carries `limits` (FY, Act, disclaimer,
   `table_status`, `pending_review`, review note, source).
2. Entries: `POST /tax-saver/years/{year}/entries` (Idempotency-Key),
   `GET/PATCH /tax-saver/entries/{id}` (versioned), `POST .../remove` (kept
   as history), `POST .../proofs` / `DELETE .../proofs/{file_id}`. Proofs are
   uploaded first with file purpose `tax_proof`.
3. Pulled sources: `PUT /tax-saver/years/{year}/sources/{kind}/{id}`
   (`confirm` / `ignore`, NPS category choice). Live until
   `POST /tax-saver/years/{year}/lock`; `POST .../unlock` with
   `confirm: true`.
4. Documents: `POST /tax-saver/years/{year}/rent-receipts` and
   `POST .../proof-pack` (Idempotency-Key) store private PDFs (and the pack's
   CSV) of purpose `tax_saver_export`; `POST /tax-saver/documents/{id}/access`
   issues a short-lived signed link. There is no public URL.
5. `GET /tax-saver/summary` feeds the dashboard widget (`show` is true
   January–March or when pinned); `GET/PUT /tax-saver/settings`.

#### Rules and safeguards

- Limits are versioned data per financial year
  (`backend/internal/taxsaver/limits/*.json`, docs/TAX_SAVER_LIMITS.md),
  keyed on stable categories, never on section numbers (ADR-064). FY 2025-26
  uses the Income-tax Act, 1961 labels; FY 2026-27 is labelled "Income-tax
  Act, 2025 — section reference pending review" with "formerly 80C" hints.
  Both are `pending_review` ("verify before release") until the owner signs
  them off (steps in docs/TAX_SAVER_LIMITS.md; while a 2025 Act table is
  unreviewed the loader refuses any section number in it); every screen and document shows a "Pending review" badge, the
  FY, the Act and the disclaimer "Limits for FY {year} as recorded by
  Montra. These deductions apply only under the old tax regime. Check with a
  tax professional."
- Totals: a category's total = Σ entries + Σ confirmed pulled figures +
  amounts counted inside it; counted = min(total, limit); excess = total −
  counted; remaining = max(limit − total, 0). Preventive check-ups have
  their own 5,000 limit inside the health limits (self and family first).
  Donations show the 50 % / 100 % totals chosen; rent is tracked only.
- Pulled loan figures are exactly Loans' paid interest and principal per
  financial year (`loans.Service.FinancialYearInTx`); Investments
  contributions are live invest and SIP flows dated in the year
  (`investments.Service.ContributionsInTx`). Investments has no ELSS marker,
  so mutual funds are offered with the hint `confirm_only_if_elss` and count
  only once confirmed. Non-INR sources never count (even when confirmed)
  and are not counted as waiting. A confirmed loan or holding that is
  archived later keeps counting what was paid in the year (archiving hides
  it, it does not undo payments).
- INR only; entries are dated inside their year (31 March belongs to the
  year that started the April before). A transaction backs one live entry
  (409 `transaction_already_used`). A locked year refuses entry changes
  (422 `tax_year_locked`); proofs may still be attached.
- No identity numbers: PAN, Aadhaar, card, account and policy numbers in any
  text are refused (422 `contains_secret`); references keep at most 4
  letters or digits (422 `masked_only`). Rent receipts never carry a PAN.
- Proofs are private, counted in the storage allowance, and photos that
  record a location are refused (as for other photo purposes).
- Everything is private: anyone else gets 404. Idempotent creates,
  versioned edits (409 `VERSION_CONFLICT`), audit events.

#### Web

`/tax-saver` (overview with the year picker, sources, senior choices, lock,
settings), `/tax-saver/years/:year/categories/:category` (entries and
proofs), `/tax-saver/years/:year/entries/new`, `/tax-saver/entries/:entryId`
(and `/edit`), `/tax-saver/years/:year/rent-receipts`,
`/tax-saver/years/:year/proof-pack`; the dashboard widget `tax_saver`, the
search section `tax_entries`, the notification category `tax_saver`
(`web/src/features/tax-saver/`, e2e `web/e2e/tax-saver.spec.ts`).

#### Mobile

`lib/features/tax_saver/` mirrors the web screens (routes under
`/tax-saver`), with the dashboard card, the search section and the
notification deep link.

#### Data

`tax_saver_settings`, `tax_saver_years`, `tax_saver_entries`,
`tax_saver_entry_proofs`, `tax_saver_sources`, `tax_saver_documents`,
`tax_saver_reminders`; file purposes `tax_proof` and `tax_saver_export`
(migration 000063). Each table is its own section of the data export; all
are deleted with the account.

#### Background work

`tax_saver.reminders` (hourly): "Time to gather your investment proofs."
once in December and once in January per financial year (from 9:00 in the
person's time zone), for people who used the Tax Saver and did not turn it
off. Durable sent-markers in `tax_saver_reminders`; no amounts or names; the
deep link is `/tax-saver`.

#### Limits and not yet available

2,000 live entries per financial year (`/limits`
`max_tax_saver_entries_per_year`), 10 proofs per entry, 12 rent receipts per
document, 40 MB of proofs per proof pack. Not available: tax or HRA
exemption computation, regime advice, filing returns, the Income-tax Act,
2025 section numbers (pending owner review), and an ELSS marker on mutual
funds.

### 3.48 Year in Review

#### What a person can do

Under **Insights → Year in Review** (and from a dashboard card between
1 December and 31 January) a person opens a recap of a calendar year, a
financial year (April–March) or any month, made only from their own
records. They can:

- step through story screens (swipe, Next/Previous or the arrow keys), or
  read everything on one summary page — with reduced motion only the
  summary is offered;
- open "How we counted" next to every figure to read its rule;
- make a share card: an image drawn on their own device (web canvas;
  Flutter `RepaintBoundary` → PNG through the share sheet). It shows counts
  and percentages only ("Saved 23 % of income", "41 no-spend days");
  amounts appear only when they turn them on for that card. Nothing is
  uploaded;
- turn off the 1 January notification, opt in to the monthly one, and pin
  the dashboard card all year.

What a recap shows (each currency on its own, never added together):
money in, money out and the savings rate; the top 5 categories and
merchants; the biggest and quietest month (years); no-spend days and the
longest streak; what subscriptions cost and how many were cancelled; goals
reached; Think Twice Kept; group expenses split and settle-ups done; the
Cash Drawer's unexplained cash; interest paid on loans and on credit cards;
the net-worth change; reimbursements recovered. A section with no data is
hidden — never shown as zero, never filled with sample data.

#### How it works end to end

1. `GET /year-in-review` lists the recaps that are open from the person's
   first recorded transaction (calendar years, financial years, the last 24
   months), the one to lead with (`featured`: this year in December, last
   year in January, otherwise last month), `dashboard_card` and the
   settings.
2. `GET /year-in-review/recaps/{period}` (`2026`, `FY2026`, `2026-10`)
   computes the recap now. `sections` lists the sections with data in story
   order; `how_we_counted` explains each figure shown.
3. `PUT /year-in-review/settings` (versioned; 0 before the first save).

#### Rules and safeguards

- Deterministic (ADR-065): money in (= `income`), money out
  (= `net_expense`), net, the savings rate (= `savings_rate_bp`), unexplained
  cash and the monthly series are `/analytics/cash-flow` for the same dates
  and the person's reimbursement view; the top categories and merchants are
  `/analytics/categories` (rolled up) and `/analytics/merchants`, cut to 5
  per currency. Year in Review calls the same service functions, so the
  figures cannot drift; `tests/api/year_in_review_test.go` compares them.
- No-spend days: days in the person's time zone with no expense or share of
  a group expense in any currency (`analytics.SpendDays`, the cash-flow
  scope), from the period's first day or the first recorded transaction up
  to its last day or today. Transfers, refunds, adjustments and settlements
  are never spending. The longest streak is the earliest longest run.
- Biggest and quietest month: among months with spending (net expense above
  zero), at least two; the earlier month wins a tie.
- Other figures are the owning feature's own: subscription payments linked
  and dated in the period and subscriptions with a cancellation date in it;
  goals reached in it; Think Twice Kept of items skipped in it; group
  expenses with a share or payment, confirmed settle-ups; loan interest of
  installments due in it that is paid (`loans.InterestPaidInTx`, equal to
  `/loans/{id}/financial-years` for a financial year); card interest from
  Credit Card Manager through `yearreview.CardInterestSource` (hidden when
  there is none); net worth at the first daily snapshot in the period and
  at its end (today, live, while it runs; `/net-worth/breakdown`); claim
  payments received in it.
- Availability: a calendar year opens on 1 December, a financial year on
  1 March (its last month), a month on the 1st of the next one (422
  `recap_not_available` with `available_from` before that). A running
  period says "so far".
- Recaps are never stored or cached; only settings and notification
  sent-markers are. Everything is private to its owner.

#### Web

`/year-in-review` (overview, period picker, settings) and
`/year-in-review/:period` (story or `?view=summary`, share card); the
dashboard card; the notification category `year_in_review`
(`web/src/features/year-in-review/`, e2e `web/e2e/year-in-review.spec.ts`).

#### Mobile

`lib/features/year_in_review/` mirrors the web screens (routes under
`/year-in-review`), with the Home card, the share sheet and the
notification deep link.

#### Data

`year_review_settings` and `year_review_notifications` (migration 000064),
each its own section of the data export and deleted with the account. The
recap figures are derived from the records already exported.

#### Background work

`year_review.notify` (hourly): "Your year in review is ready." from 9:00 on
1 January (catching up until 7 January) unless turned off, and "Your monthly
recap is ready." from 9:00 on the 1st (until the 3rd) for people who opted
in — only for periods with a transaction the recap shows (income,
spending, a refund, a reimbursement, a settle-up or unexplained cash; a
period with only transfers, lending or kitty transfers, opening balances or
other adjustments is not "ready"), once each (durable sent-markers). No amounts or names; the deep link is
`/year-in-review/{period}`.

#### Limits and not yet available

Months are calendar months (the month start day preference does not
apply). Not available: comparisons with other people, converted totals
across currencies, uploading or hosting a share card.

### 3.49 Cash-flow Forecast & Safe to Spend

#### What a person can do

Under **Plan → Forecast** a person sees the projected balance of every
active account for every day of the next 30, 60 or 90 days, built only from
what Montra already knows, and one figure per currency that answers "how
much can I spend before money next comes in?". They can:

- see a chart of each account's projected balance with its buffer line and,
  as its accessible equivalent, a day-by-day table (date, balance, the day's
  change, "Low" in text); the lowest point; the low days and each low
  stretch; the counted items grouped by week, each linking to its source
  (bill, recurring rule, subscription, loan, card, holding or planned item);
  and the excluded items with their reason and how many there are;
- read **Safe to spend** with its formula, window and every counted item
  (expandable): today's balances of the spending accounts − scheduled and
  planned outflows from them up to (not including) the next income into
  them − their buffers. With no income in the horizon the window is the
  horizon and the screen says so; a negative result reads "Short by X
  before <date>", never a negative allowance;
- run a **what-if**: switch any counted item off, or add hypothetical items,
  and see the effect. Nothing is saved and a banner says so;
- keep **planned items**: a one-off expected income or expense with a
  label, date, amount and account ("bonus", "school fees"). A planned item
  is not a transaction and never changes a balance. When the real
  transaction is recorded the person marks the item done (optionally
  linking the transaction from suggestions), and it leaves the forecast; an
  item whose date has passed stays listed as "Did this happen?" and counts
  today until marked done or removed; a done item can be reopened;
- choose in **Forecast settings**: the horizon, whether pending
  transactions are part of today's balances (on by default, as in the
  tracked balance), the spending accounts, a **buffer** per asset account (a
  balance they do not want to go below; default 0), a default account per
  currency for items that name none (loan EMIs, card dues, bills without a
  payment account), and the two alerts (both off by default);
- see a **Safe to spend** dashboard card (widget `safe_to_spend`) and a
  "Low balance ahead" row on the planning calendar on the first day of each
  low stretch.

The screen says plainly: "Only scheduled and planned items are counted;
everyday spending is not predicted." Nothing is advice.

#### How it works end to end

1. `GET /forecast` (optional `horizon_days`, `include_pending`) computes the
   forecast on request (R7); it is never stored. It reads, inside the
   person's RLS transaction: today's tracked balance of each active account
   (the ledger, from which pending transactions are taken out when
   `include_pending` is off), the planned items, and the items of every
   `forecast.Source` wired in `internal/app/forecast_wiring.go`:
   - bills and recurring rules (`recurring.ForecastInTx`): unpaid
     occurrences, materialized or projected beyond the generated horizon;
     an overdue one counts today; a rule stops on its end date or
     occurrence limit; a bill and its schedule are one item (kind `bill`);
     a transfer rule is a `transfer` between two forecast lines;
   - subscription renewals (`subscriptions.ForecastInTx`);
   - loan EMIs of open loans only (what is still due, overdue ones today);
     an EMI of a loan on a credit card is listed as `billed_to_card` and
     counted once, in that card's due;
   - credit card dues as recorded (what is left of the statement); a cycle
     with no statement recorded is "amount unknown";
   - SIP and RD installments not recorded yet, and FD, RD and PPF
     maturities (the bank's figure, else as per the terms)
     (`investments.ForecastInTx`).
   Each item carries a stable key (source kind, record and occurrence), a
   label, its account and a link. The pure engine
   `internal/domain/cashflow` projects the daily series, the low days and
   stretches and safe to spend.
2. A varying amount uses the last amount paid (`amount_basis`
   `estimate_last_amount`, shown "estimate, last amount"), else the expected
   amount entered; with neither it is excluded as `amount_unknown` (R2).
   Other exclusions: `no_account` (no account and no default for the
   currency), `account_inactive` (archived or closed), `currency_mismatch`,
   `billed_to_card`; `switched_off` in a what-if. `excluded_counts.total`
   says how many were left out.
3. `POST /forecast/what-if` takes `off` (item keys) and `add` (hypothetical
   items, dated within the horizon, on an active account) and answers the
   same shape with `what_if: true`; it writes nothing.
4. `GET /forecast/safe-to-spend` feeds the dashboard card.
5. Planned items: `POST /forecast/planned` (Idempotency-Key),
   `GET /forecast/planned?status=open|done|all`, `GET`/`PATCH
   /forecast/planned/{id}` (versioned), `POST .../done` (optional
   `transaction_id`: the person's posted or pending transaction in the
   item's currency and direction, one item per transaction),
   `POST .../reopen`, `DELETE /forecast/planned/{id}?version=` (removed,
   kept as history), `GET .../link-candidates` (same currency and direction,
   within 30 days, the same amount first). Dates run from today to two
   years ahead.
6. `GET`/`PUT /forecast/settings` (versioned; `accounts` replaces the whole
   list). Until the person saves, their active cash, bank, debit, prepaid,
   wallet and UPI accounts are the spending accounts (`spending_source`
   `default`).
7. `forecast.alerts` (hourly) processes each person who turned an alert on
   once per local day: "A balance may run low in the coming days." when a
   low stretch begins within 14 days, at most once per account per low
   stretch (`forecast_low_alerts` keeps the announced spans); "A planned
   item's date has passed." once per item. Neither carries an amount or a
   name.
8. Shared surfaces: dashboard widget `safe_to_spend`; calendar kind
   `low_balance` (entity `account`, the account's name, no amount);
   notification category `forecast`; `/limits` `max_open_planned_items`.

#### Rules and safeguards

- Deterministic (R1): the same records give the same forecast; no trend
  guessing, no AI. The balance on any day equals today's balance plus the
  counted items up to that day, to the paisa; every item is counted once
  (keys are unique; a bill is never also counted as its rule; a card EMI
  that is also a loan is counted once); switching an item off changes
  exactly the days from its date on (ADR-069).
- Currencies and accounts stay separate (R3); the per-currency total adds
  asset accounts only. Cards and loans are shown with no buffer and are
  never low (R4).
- Days are the person's local days. An account archived or closed drops
  out with its items.
- Private: owner-only RLS on every table; another person's planned item
  answers 404. A planned item or account option can only point at the
  person's own account, and a link only at their own transaction.
- Labels are cleaned (`contains_secret` for card numbers, PINs and OTPs).
  Fair use: 200 open planned items (`record_limit_reached`).
- Export and deletion: settings, account options, planned items and alert
  markers are in the data export and removed with the account.

#### Where it lives

Backend `internal/forecast`, `internal/domain/cashflow`,
`internal/app/forecast_wiring.go`, the readers
`internal/recurring/forecast_source.go`,
`internal/subscriptions/forecast_source.go`,
`internal/investments/forecast_source.go`; migration
`20261119000077_forecast.sql`; web `web/src/features/forecast` and
`web/src/features/dashboard/widgets/SafeToSpendWidget.tsx`; mobile
`mobile/lib/features/forecast`. Extension points for later features:
`forecast.Service.ExtraSources` (append a `forecast.Source`; the Insurance
Tracker's premiums are appended there with kind `insurance_premium` by
`internal/app/insurance_forecast_wiring.go`), and
`forecast.Service.LowDaysInTx` / `SummaryInTx` for the Weekly Review and the
Money Health Check. Tests: `backend/internal/domain/cashflow` (unit, random
invariants and `FuzzProject`), `backend/tests/api/forecast_test.go`,
`backend/tests/rls/forecast_test.go`, `web/src/features/forecast/pages/*.test.tsx`,
`web/src/features/dashboard/widgets/SafeToSpendWidget.test.tsx`,
`web/e2e/forecast.spec.ts`, `mobile/test/features/forecast`.

### 3.50 Insurance Tracker

#### What a person can do

Under **Plan → Insurance** a person keeps every policy in one place: term
life, savings-linked life, health, personal accident, critical illness,
motor, home, travel or other. Each policy has a label, the insurer (a
label), at most the last 4 characters of the policy number (never the
number), who is covered and the nominees (labels), the cover amount (sum
insured) and currency, the premium with its frequency (once, monthly,
quarterly, half-yearly, yearly), the start and end dates (or no end date:
the policy never ends), the first premium date, grace days, an agent or
helpline (a label and one phone number), notes, documents, and for a motor
policy the vehicle in Things I Own, for a health policy a top-up and a
room-rent note as text. They can:

- see the premium schedule with each due date's state (upcoming, due
  today, in grace, overdue, paid, missed) and pay a premium by linking one
  of their transactions (suggested: posted expenses in the policy's
  currency within 45 days of the due date, exact amounts first) or by
  recording the expense from the due row, prefilled; take a payment back;
- see the policy's status computed for today: active, **in grace** (unpaid
  past the due date until the grace days pass) or **lapsed (as recorded)**,
  and reinstate a lapsed policy; record that it matured, was surrendered,
  was claimed out or was closed, and reopen it;
- renew a health, motor, home or travel policy for a new term (new dates,
  premium and cover; every earlier term and its payments stay as history);
- see **cover on record** per currency (life = term + savings-linked life,
  health = health policies, each active or in grace and in its term) with
  the parts and the formula, set their **own target** for each ("Target
  met" or "Below your target by X"; with no target nothing is judged), and
  **premiums per year** per currency (premium × premiums per year, every
  part listed; single premiums left out);
- keep a **claims log** per policy (date, what for, amount claimed and
  settled, status filed / in review / settled / partly settled / rejected /
  withdrawn, documents), linking a settled claim to the income transaction
  that received the money;
- on a paid INR premium of a life, health or critical-illness policy, tap
  **Add to Tax Saver**: it opens Tax Saver's own add-entry form for the
  financial year and category that match, with the linked transaction.
  Nothing is added automatically and Tax Saver's rules decide;
- turn each reminder off; delete a policy after confirming (linked
  transactions are not touched).

Montra never contacts an insurer and never recommends a product or an
amount of cover; every screen says so.

#### How it works end to end

1. `POST /insurance/policies` (Idempotency-Key) validates the policy and
   its first term and stores them in `insurance_policies` and
   `insurance_policy_terms` (term 1). `GET /insurance/policies?status=open|ended|all`
   lists them (lapsed first, then in grace, then by next premium);
   `GET /insurance/policies/{id}` answers the schedule (every due date up to
   today and the next 12), payments of every term, the terms, claims,
   documents, `renewal_defaults` and `actions`. `PATCH` edits (versioned).
2. The schedule is pure maths in `domain/inscalc`: due date *n* = the first
   due date + *n* × the frequency in months, computed from the first one
   (never chained), keeping its day and clamping to a shorter month's last
   day (31 January monthly → 28 or 29 February → 31 March; 29 February
   yearly → 28 February in common years, 29 February in leap years); dates
   stop before the end date. The oldest unpaid due date drives the status:
   due after today or today → active; past due and today ≤ due + grace days
   → in grace; later → lapsed. Status is computed on every read in the
   person's time zone, so no job is needed to keep it right.
3. `POST /insurance/policies/{id}/premiums` (Idempotency-Key) pays one due
   date of the current term with `transaction_id` (the person's posted
   expense in the policy's currency) or `expense` (creates the expense
   through `finance.CreateInTx` and links it). A row in
   `insurance_premium_payments` records the due date and the transaction's
   amount and date. A transaction pays at most one premium (unique index on
   live links, 409 `transaction_already_linked`); a due date has one live
   payment (409 `premium_already_paid`). A payment counts only while its
   transaction is posted and not deleted: voiding the transaction un-pays
   the premium (the row stays as history and steps aside when another
   transaction pays that date); restoring it pays it again. `DELETE
   .../premiums/{paymentId}` takes a payment back (kept as history).
   `GET .../premium-candidates?due_on=` lists matching transactions.
4. Changing the frequency (or giving `next_due_on`) moves the term's first
   due date to the next unpaid premium: payments already made stay and the
   dues after them are rebuilt (422 `next_due_required` when nothing is
   waiting and no date is given). Removing the premium removes the schedule
   and keeps the payments.
5. `POST .../reinstate` (only while lapsed) records today as
   `reinstated_on`: premiums left unpaid until then become "missed" (they
   can still be paid) and the next one drives the status. `POST .../end`
   records matured, surrendered, claimed out or closed with a date;
   `POST .../reopen` undoes it. `POST .../renew` (Idempotency-Key, versioned)
   adds the next term (it must start on or after the current term's end:
   `renewal_overlaps_term`; only health, motor, home and travel:
   `renewal_not_supported`) and clears the reinstatement. `DELETE
   /insurance/policies/{id}?version=` removes the policy with its terms,
   payments, claims and document links; transactions and files stay.
6. `GET /insurance/overview` answers cover on record, premiums per year,
   premiums coming up (within 60 days or past due) and policies ending
   within 60 days; `PUT /insurance/cover-targets` sets or removes a target
   (`insurance_cover_targets`). `GET /insurance/summary` feeds the
   dashboard widget `insurance` ("Premiums coming up": due within 30 days
   or past due, at most 5 and a count of more).
7. Claims: `POST /insurance/policies/{id}/claims` (Idempotency-Key),
   `PATCH` and `DELETE /insurance/claims/{claimId}` (versioned), with
   documents under `.../documents`. A settled or partly settled claim needs
   the amount settled (less than claimed when partly settled) and may link
   the person's posted income transaction in the policy's currency (one
   claim per transaction).
8. Documents: files of purpose `insurance_document` (images or PDF, 15 MB,
   location metadata refused, counted in the storage allowance) attached
   with `POST .../documents` and detached with `DELETE .../documents/{fileId}`
   (the file stays in the person's files).
9. `insurance.reminders` (hourly) sends "A premium is due in 30 days.",
   "… in 7 days.", "A premium is due tomorrow.", "A policy is in its grace
   period." and "A policy ends in 30 days." once each (see Background work).
   `GET/PUT /insurance/settings` turns each kind off.
10. Shared surfaces: calendar kinds `premium_due` (status expected, paid or
    overdue, with the amount) and `policy_ends`, entity `insurance_policy`;
    search section `policies` (label or insurer label, never a number);
    notification category `insurance`; `/limits` `max_policies`; Money Map
    (§3.40) includes policies that have not ended in its Insurance section
    automatically (`kind` `policy`: label, `policy_kind`, the insurer label
    as `detail`, status; never `ref_last4`, nominees, the agent or notes;
    read through `Insurance.OpenPoliciesInTx`, masked in every copy like any
    pulled record).

#### Rules and safeguards

- Never a policy number: `ref_last4` keeps at most 4 letters or digits and
  anything longer is refused with 422 `masked_only` (never truncated
  silently); 8 or more digits in a label, an insurer, a person's name or
  the agent answer `masked_only`; card, account or policy numbers, PINs,
  OTPs and passwords in notes answer `contains_secret`. The agent phone is
  the only contact detail (+ and the country code, 10 digits, a short
  helpline or a toll-free 1800/1860 number; otherwise `invalid_phone`).
- Exact money: integer minor units in the policy's currency; cover and
  premium totals are per currency and never added across currencies; every
  total equals the sum of its listed parts.
- Policies whose term has ended, lapsed ones and ended ones are not cover
  on record; a policy without a cover amount adds nothing.
- Creates are idempotent, edits versioned (409 `VERSION_CONFLICT`), status
  changes are actions (422 `invalid_status_transition`), every write is
  audited without personal values. An ended policy keeps its history and
  refuses premiums and term changes (409 `policy_ended`).
- Private: owner-only RLS on every table; anyone else gets 404. A payment or
  claim can point only at the person's own transaction, a document only at
  their own `insurance_document` file (checked by the service and by RLS).
- Fair use: 200 policies, 2,000 payments, 200 claims, 20 documents per
  policy and 10 per claim.
- Not advice: no product, insurer or cover amount is ever suggested.

#### Hooks for other features

Read inside the caller's RLS transaction (`backend/internal/insurance/hooks.go`):

- `(*insurance.Service).UpcomingPremiumsInTx(ctx, tx, uid, from, to) ([]insurance.PremiumOutflow, error)`:
  every unpaid due date from `from` to `to` on policies active or in grace
  (`PolicyID`, `Date`, `AmountMinor`, `Currency`, `AccountID` of the latest
  counted payment or nil, `InGrace`), for the cash-flow forecast.
- `(*insurance.Service).CoverOnRecordInTx(ctx, tx, uid) (*insurance.CoverOnRecord, error)`:
  `HasActiveHealth`, `HasActiveLife`, `LifeMinor`, `HealthMinor`,
  `LifeTargetMinor`, `HealthTargetMinor` (maps per currency), for the
  Money Health Check.
- `(*insurance.Service).OpenPoliciesInTx` (Money Map) and `CalendarInTx`
  (planning calendar), wired in `internal/app/insurance_wiring.go`.

#### Web

`/insurance` (Plan navigation: the premiums-coming-up headline, premiums
coming up, cover on record per currency with the person's own target,
premiums per year with the formula, the policies list with open / ended /
all, policies ending soon, reminder settings), `/insurance/new` and
`/insurance/policies/:id/edit` (one form; the reference field keeps 4
characters and says why), and `/insurance/policies/:id` (schedule, pay by
linking or recording, payments with "Add to Tax Saver", reinstate, renew,
end and reopen, claims, documents, terms, delete). Shared surfaces: the
`insurance` dashboard widget, calendar kinds `premium_due` and
`policy_ends`, the `policies` search section, the `insurance` notification
category and deep link, the Money Map `policy` line, the upload purpose
`insurance_document`, and `transaction_id` on Tax Saver's new-entry page
(`web/src/features/insurance/`, e2e `web/e2e/insurance.spec.ts`).

#### Mobile

`lib/features/insurance/` mirrors the web screens (routes under
`/insurance`, reached from Home's Plan shortcuts), with the dashboard card,
calendar, search, notification deep links, the Money Map line and the
Tax Saver add-entry route opened with the paid transaction.

#### Where it lives

Backend `internal/insurance`, `internal/domain/inscalc`,
`internal/app/insurance_wiring.go`; migration
`20261119000078_insurance.sql`; web `web/src/features/insurance`; mobile
`mobile/lib/features/insurance`. Tests: `backend/internal/domain/inscalc`,
`backend/tests/api/insurance_test.go`, `backend/tests/rls/insurance_test.go`,
`web/src/features/insurance`, `web/e2e/insurance.spec.ts`,
`mobile/test/features/insurance`.

#### Data

`insurance_policies`, `insurance_policy_terms`,
`insurance_premium_payments`, `insurance_policy_documents`,
`insurance_claims`, `insurance_claim_documents`, `insurance_cover_targets`,
`insurance_settings`, `insurance_reminders`; notification category
`insurance`, search scope `policies`, file purpose `insurance_document`.
Each table is its own section of the data export; all are deleted with the
account.

#### Background work

`insurance.reminders` (hourly).

#### Limits and not yet available

200 policies per person. Premium outflows and cover on record are exposed
as hooks; the cash-flow forecast and the Money Health Check connect to them
in a later wiring step. No insurer data is fetched from anywhere and no
premium is ever paid by Montra.

### 3.51 Quick Add

#### What a person can do

Keep templates of the transactions they record again and again: an
expense, an income or a transfer, with its account (two accounts for a
transfer), category, merchant, payment method, tags, description, notes and
an **optional** amount. Save any of their own expenses, incomes or
transfers as a template from its page ("Save as template": name, keep the
amount or not, pin), or make one from scratch on `/quick-add`. Pin up to 8
as favourites and put them in order. Favourites appear as one row of pills
on Home and at the top of the add-transaction page (web and mobile).
Tapping a favourite that has an amount records the transaction dated today
at once and shows "Recorded …" with **Undo** (the existing void) and
**Edit** for 8 seconds (paused while hovered or focused). A template
without an amount, or a transfer between accounts in different currencies,
opens a small dialog that asks only for the amount (and the amount
received). "Open in the full form" is always offered. When the same
merchant, category and amount was recorded at least 3 times in the last 60
days and no template covers it, the row offers "Save … as a favourite?";
dismissing it hides that suggestion for good. Templates sort by favourites
first, most used, recently used or name, and show their usage count and
last-used date.

#### How it works end to end

1. `POST /quick-add/templates` (Idempotency-Key) saves a template. Every
   reference must be the person's own and usable today (an active account,
   an active category that fits the type, an active merchant, a payment
   method and tags that are not archived); `merchant_name` resolves or
   creates the merchant exactly as a transaction's `merchant_name` does
   (through `finance.ResolveMerchantName`). The amount is stored in minor
   units in the (source) account's currency. `pin: true` appends it to the
   favourites. `POST /quick-add/templates/from-transaction`
   (Idempotency-Key) copies one of the person's transactions: an expense
   or income keeps its references, either side of a transfer gives both
   accounts and the amount that left the source account; refunds,
   adjustments and group records answer `template_type_unsupported`.
2. Reading (`GET /quick-add/templates`, `/{id}`, `/quick-add/favourites`)
   resolves every reference in one statement and returns
   `state: ready | needs_fixing` with `problems[]` (`field` and `code`:
   `account_inactive`, `currency_changed`, `category_unavailable`,
   `category_mismatch`, `merchant_unavailable`,
   `payment_method_unavailable`, `tag_unavailable`), `needs_input[]`
   (`amount`, `to_amount`) and `one_tap`. Only usable references are
   present in the answer, so a client opening the full form from it keeps
   the valid parts. A merged category or merchant resolves to what it was
   merged into (merging is not deleting).
3. `POST /quick-add/templates/{id}/use` (Idempotency-Key, body `amount`
   and `to_amount` only) locks the template, refuses one that needs fixing
   (422 `template_needs_fixing`, `params.problems` and `params.fields`) or
   lacks an input (422 `template_amount_required`, `params.field`), then
   records the transaction **through the hooks wired in
   `internal/app/quickadd_wiring.go`**: `finance.CreateManualInTx` for an
   expense or income, the exact body of `POST /transactions` (category
   rules, Cash Drawer envelope, Automation Rules, ledger, history, outbox
   events that drive budgets and analytics, duplicate hints), and
   `finance.CreateTransferInTx` for a transfer (`POST
   /transactions/transfers`). The answer carries the transaction (or
   transfer) exactly as those endpoints return it, its
   `possible_duplicates`, and the template with `usage_count` + 1 and
   `last_used_at`. A double tap with the same key replays the first
   answer. Undo is `DELETE /transactions/{id}` or
   `DELETE /transactions/transfers/{id}`.
4. `PATCH /quick-add/templates/{id}` (version) changes only the fields
   sent (`clear` empties category, merchant, payment method or amount;
   `tag_ids` replaces the list). An edit must leave every reference
   usable: that is how a template that needs fixing is fixed. Changing to
   an account in another currency requires the amount again
   (`amount_currency_changed`). The type never changes.
5. Pins are one list with its own version (`quick_add_settings.pins_version`).
   `PUT /quick-add/pins` (the whole ordered list), `POST
   /quick-add/templates/{id}/pin` and `/unpin` send the version they read;
   each takes a row lock on the person's list, compares the version, applies
   the change and bumps it, so of two competing edits exactly one wins and
   the other answers 409 `VERSION_CONFLICT`. Unpin and delete close gaps.
   Creating a template and deleting one take the same lock, so the 100-
   template cap and the 8-pin limit (`pin_limit_reached`) hold under
   concurrent requests; the database also refuses a position outside 1–8
   and two favourites in one position.
6. Suggestions are one deterministic SQL statement (`suggestionsSQL`): the
   person's own posted or pending, not voided, expenses and incomes with a
   merchant and a category and not made by a recurring rule, dated from
   today − 60 days to today in the person's time zone, grouped by type,
   merchant, category, amount and currency, kept at 3 or more, with the
   merchant and category still active and an active account used (the most
   used, then the most recent); minus those covered by a template of the
   same type, merchant and category with that amount or no amount, minus
   dismissals. Ordered by count, then most recent date, merchant name,
   amount and merchant ID; at most 3. `POST
   /quick-add/suggestions/dismissals` stores a dismissal for good.

| Endpoint | Purpose |
|---|---|
| `GET /quick-add/favourites` | The row: pinned templates in order, `pins_version`, suggestions |
| `GET /quick-add/templates?sort=pinned\|most_used\|recent\|name`, `GET /quick-add/templates/{id}` | List (with `pins_version`, `max_pins`, `max_templates`) and read |
| `POST /quick-add/templates`, `POST /quick-add/templates/from-transaction` | Create (idempotent) |
| `PATCH /quick-add/templates/{id}`, `DELETE /quick-add/templates/{id}` | Edit (versioned), delete |
| `POST /quick-add/templates/{id}/use` | Record the transaction dated today (idempotent) |
| `PUT /quick-add/pins`, `POST /quick-add/templates/{id}/pin`, `POST /quick-add/templates/{id}/unpin` | Favourites and their order (versioned list) |
| `POST /quick-add/suggestions/dismissals` | Dismiss a suggestion for good |

#### Rules and safeguards

- R1 One tap is an ordinary transaction: the same service function as a
  hand-made one (no copy of its logic), so rules, automation, budgets,
  duplicate hints, the ledger and the history behave identically; the
  Idempotency-Key makes a double tap record once.
- R2 A reference that is archived, closed, deleted, removed or no longer
  fits makes the template "needs fixing": it cannot be used, it still
  opens the full form with its valid parts, and editing it fixes it.
  References carry no foreign keys for this reason (a deleted category or
  tag must not silently disappear from the template); accounts do (they are
  archived or closed, never deleted while their owner exists).
- R3 Fair use: 100 templates per person and 8 favourites, the same for
  everyone, in `GET /limits` (`max_quick_add_templates`,
  `max_quick_add_pins`); beyond them `record_limit_reached` and
  `pin_limit_reached`.
- R4 Private: owner-only RLS; a template can point only at the person's own
  accounts (RLS check on insert and update); anyone else gets 404 on every
  endpoint. A template stores nothing a transaction could not: the name,
  description and notes refuse card numbers, CVVs, PINs, OTPs and
  passwords (`contains_secret`). In the data export
  (`quick_add_templates`, `quick_add_settings`,
  `quick_add_suggestion_dismissals`) and deleted with the account.
- Audit: `audit_events` records template created (with its source),
  updated, deleted and used (with the transaction or transfer ID), and pin
  list changes. No notifications.

#### Where it lives

Backend `internal/quickadd`, `internal/app/quickadd_wiring.go`, the hook
`finance.CreateManualInTx` (the body of `POST /transactions`, now shared),
`platform/caps` (`QuickAddTemplates`, `QuickAddPins`); migration
`20261119000079_quick_add.sql`; ADR-071. Web `web/src/features/quick-add`
(`/quick-add`; the favourites row is mounted on the dashboard and the
add-transaction page, "Save as template" on the transaction page, and
`?template=<id>` on `/transactions/new` and `/transfers/new` opens the full
form from a template). Mobile `mobile/lib/features/quick_add` (row on Home
and the add-transaction screen, manage screen from Profile → Organize and
from the row, "Save as template" on the transaction detail screen; in-app
only, no launcher shortcuts). Tests: `backend/tests/api/quick_add_test.go`,
`backend/tests/rls/quick_add_test.go`,
`web/src/features/quick-add/pages/QuickAdd.test.tsx`,
`web/e2e/quick-add.spec.ts`, `mobile/test/features/quick_add`.

### 3.52 Shopping Lists

#### What a person can do

Plan a shop, see roughly what it will cost, tick things off in the store
alone or with others, and finish with the purchase recorded once
(WAVE4 §4). A list has a name, an optional store, an optional planned
date, one currency, an optional linked budget and an optional category for
the purchase; it is open, being shopped, done or archived. An item has a
name, a quantity and unit, an optional note and an optional link to one of
the person's own Price Book products. A linked item's estimate is "estimate,
last price" with its date: the product's latest bought price in the list's
currency, per unit × the item's quantity by the Price Book's own unit and
pack rules (g ↔ kg, ml ↔ L, a pack is the size last bought), rounded once,
with the per-unit price, the units and the exact value shown ("Why this
number"). A typed estimate overrides it. Typing a name offers matching
Price Book products and items from earlier lists. The totals are the
estimated total (with how many items have no estimate), the ticked total
and what is still to get, and, with a linked budget, "left in <budget> this
period" beside them. A list is shared with friends one by one or with one
group; everyone on it adds, edits and ticks items, and each tick shows who
made it. "Record the purchase" opens the usual add-expense form (or the
group's add-expense form) started with the store as merchant and the list's
category; the amount is typed from the bill. Prices paid for items linked to
the person's own products become Price Book points. Unticked items can be
carried to a new list; a list can be duplicated, and a list marked "usuals"
starts new lists.

#### How it works end to end

1. `POST /shopping/lists` (Idempotency-Key) creates a list, empty or from
   another list the caller can open (`from_mode` `duplicate`, `usuals` or
   `carry_over`, once per done list). Copied items are unticked and carry
   no prices paid; a link to someone else's product is not copied (its last
   price stays as a plain estimate).
2. `GET /shopping/lists/{id}` answers the list, its items, everyone who can
   open it and what the caller may do (`can`). Before answering it brings
   the reader's own linked items up to date from their Price Book
   (`pricebook.LastPricesInTx` through the wiring hook), so a newer price
   shows as soon as its owner opens the list. The estimate stores the exact
   per-unit fraction, so anyone on the list can change the quantity or unit
   and the estimate follows exactly without reading anyone's Price Book.
3. Items: `POST …/items` (Idempotency-Key), `PATCH …/items/{itemId}` and
   `DELETE …/items/{itemId}?version=` (versioned: the later editor gets 409
   `VERSION_CONFLICT`, reloads and re-applies).
4. Ticks: `POST …/items/{itemId}/tick {ticked}` is a small idempotent update
   of one row with the ticker's ID, the time and a kept name label; ticking
   a ticked item changes nothing (the first tick keeps its name), so two
   people ticking different items lose nothing and two ticking the same
   item converge. Ticks never change an item's version. The first tick moves
   an open list to shopping.
5. Sharing (the owner): `PUT|DELETE …/members/{userId}` (friends only; a
   member leaves with their own ID), `PUT|DELETE …/group`. Clients refetch
   the open list on focus and every 10 seconds while it is open (web:
   TanStack Query `refetchInterval`, paused while the tab is hidden;
   mobile: a timer cancelled on dispose and paused in the background). No
   websockets.
6. Finish: the client records the expense with `POST /transactions` (or
   `POST /groups/{id}/expenses`) and then sends its ID to `POST
   …/finish`. Finishing is idempotent by state: the same purchase again
   answers the list unchanged and adds nothing; another purchase answers 409
   `purchase_already_recorded`; a purchase that finished another list 409
   `purchase_already_linked` (unique indexes). `prices` adds a Price Book
   point per item linked to the caller's own product through
   `pricebook.AddShoppingPointInTx` (the same checks and insert as a price
   by hand, source `shopping_list`, the purchase date and the list's store).
   Without a purchase the list is simply marked done (and can be reopened).
7. The linked budget is read through `budgets.Service.Get` (the Budgets
   screen's own figure) for a budget the caller can see; nothing is written
   to it.

| Endpoint | Purpose |
|---|---|
| `GET /shopping/lists?status=active\|done\|archived\|all&usuals=` | Yours and the lists shared with you, with totals |
| `POST /shopping/lists` | Create, duplicate, from usuals, carry over (idempotent) |
| `GET /shopping/lists/{id}`, `PATCH /shopping/lists/{id}`, `DELETE /shopping/lists/{id}` | Read; settings and delete (the owner; versioned) |
| `POST /shopping/lists/{id}/start\|reopen\|archive\|restore` | Lifecycle (versioned) |
| `POST /shopping/lists/{id}/finish` | Mark done and link the recorded purchase and prices (idempotent) |
| `POST /shopping/lists/{id}/items`, `PATCH\|DELETE /shopping/lists/{id}/items/{itemId}` | Items (create idempotent; edits versioned) |
| `POST /shopping/lists/{id}/items/{itemId}/tick` | Tick or untick (idempotent) |
| `PUT\|DELETE /shopping/lists/{id}/members/{userId}`, `PUT\|DELETE /shopping/lists/{id}/group` | Sharing (the owner; a member leaves) |
| `GET /shopping/suggestions?q=` | Your Price Book products and items from earlier lists |

#### Rules and safeguards

- R1 A list never changes a balance: estimates are plans, never sent to a
  budget; only the purchase recorded through the usual form does.
- R2 Fair use: 50 lists a person owns that are open or being shopped and
  200 items per list (`GET /limits` `max_open_shopping_lists`,
  `max_shopping_list_items`), 50 friends per list; beyond them
  `record_limit_reached`.
- R3 Access: the owner, friends added (still friends, not blocked) and the
  current members of the group the list is shared with (while the owner is
  in it). Enforced by RLS (`montra.shopping_list_access`, security definer,
  read on every query); anyone else gets 404 on every route. Unfriending
  or blocking deletes the membership (triggers on `user_connections` and
  `user_blocks`), so access does not come back silently; leaving the group
  ends group access at once. Past ticks and additions keep the name label
  ("<name> (no longer on this list)"). A link to someone's Price Book
  product is dropped when they lose access (its last price stays as a
  plain estimate); nobody but its owner sees the product.
- R4 Notifications (outbox, safe text, no list, item, store or person
  names): "A shopping list was shared with you." (category `shopping`,
  once per list and person) and "A shared shopping list changed."
  (category `shopping_changes`, at most once per list and person in 30
  minutes, durable marker `shopping_list_change_notices`). Both can be
  turned off in notification settings.
- R5 Exported and deleted with the account: the owner's export has
  `shopping_lists` (with items and members), a member's has
  `shopping_lists_shared_with_me`; account deletion removes the owner's
  lists for everyone and removes the person from other people's lists
  (their ticks keep no name).
- Currencies never mix: a product bought only in another currency gives no
  estimate (`other_currency`); a list's currency changes only while it is
  empty (`currency_locked`).
- Audit: created, updated, start/reopen/archive/restore, finished (with
  the number of price points), member added/removed/left, shared with or
  unshared from a group, deleted.

#### Web

`web/src/features/shopping/`: lists (active, done, archived), the list page
(large tick targets, who ticked what, estimates with their label, "Why this
number", quick add with suggestions, people and sharing, sticky totals with
the budget), the finish page; Plan navigation entry next to Price book;
`/transactions/new?shopping_list=…` and `/groups/{id}/expenses/new?shopping_list=…`
return to the finish step with the recorded ID; Price Book shows the source
"From a shopping list"; `/limits` lists both caps.

#### Mobile

`lib/features/shopping/` mirrors the web screens, built for the store:
rows at least 56 dp with a 48 × 48 dp tick target over the whole row, the
totals pinned to the bottom (scrolling inside a bounded height at 200 %
text), the poll timer cancelled on dispose and paused in the background;
"Record the purchase" pushes the add-expense form with a prefill (the
store as a new merchant name) and receives the saved expense; Home's Plan
shortcuts, notification deep links `/shopping/{id}`, notification
categories, `/limits` rows.

#### Data

`shopping_lists`, `shopping_list_members`, `shopping_list_items`,
`shopping_list_change_notices` (migration
`20261119000080_shopping_lists.sql`; `notifications.category` gains
`shopping` and `shopping_changes`, `price_book_points.source` gains
`shopping_list`).

#### Background work

`shopping.notify_shared` and `shopping.notify_changed` (outbox; the latter
coalesced while queued and batched to 30 minutes per list and person).

#### Where it lives

Backend `internal/shopping`, `internal/app/shopping_wiring.go`,
`internal/pricebook/shopping.go` (the Price Book side of the hooks),
`platform/caps/shopping.go`; ADR-072. Tests:
`backend/internal/shopping/estimates_test.go`,
`backend/tests/api/shopping_test.go`, `backend/tests/rls/shopping_test.go`,
`web/src/features/shopping/pages/Shopping.test.tsx`,
`web/e2e/shopping.spec.ts`, `mobile/test/features/shopping`.

### 3.53 Money Health Check

#### What a person can do

Under **Plan → Health check** (web `/health`; mobile from Home's "Review
your money" shortcuts) a person sees a short checklist of measures of their
own money, each with its number, how it was worked out, the thresholds in
use and how it has moved, and decides for themselves what matters. The
headline is "x of y in the good band": there is no hidden score. They can:

- read each measure's figure, its band in words (good, watch, attention,
  not enough data, hidden; never colour alone), the thresholds in use
  (marked "the common rule of thumb" or "your own threshold"), and on
  demand the formula, the rounding, the period, every input with its exact
  figure and a link to where it lives, the records behind them (liquid
  accounts, loans, cards) and the currencies left out;
- change every threshold, choose which accounts are liquid (until they do,
  active cash, bank, savings and wallet accounts count, and the screen says
  so), choose which spending categories are essential (none is chosen for
  them: the Cushion says "choose essential categories" with a link instead
  of guessing), hide a measure, and turn on "Your monthly health check is
  ready." (off by default) in **Settings** (`/health/settings`);
- save a snapshot on demand, at most once a day, and open any measure's
  history (`/health/measures/:key`): a line with its table equivalent
  (date, monthly or by you, figure, band, the thresholds then) and the list
  newest first;
- see the `health_check` dashboard card ("x of y in the good band" and the
  measures in the attention band by name).

| Measure | Formula (base currency only) | Rounding | Default bands |
|---|---|---|---|
| Cushion | balances of liquid accounts today ÷ (net essential spending over the last 3 full months ÷ 3) | down, 0.01 month | ≥ 6 good · 3 to 6 watch · < 3 attention |
| Savings rate | (income − spending) ÷ income, last 3 full months (analytics figures: transfers excluded, refunds reduce spending, the person's reimbursement view) | down, 0.01 % | ≥ 20 % · 10 to 20 % · < 10 % |
| Debt load | (current EMIs of open loans not on a card and not in a moratorium + the minimum due of each owing card's latest recorded statement) ÷ (income ÷ 3) | up, 0.01 % | ≤ 30 % · 30 to 40 % · > 40 % |
| Card utilization | outstanding of managed cards with a limit ÷ their limits (cards without one are listed, left out) | up, 0.01 % | ≤ 30 % · 30 to 50 % · > 50 % |
| Budgets kept | budget periods within limit ÷ budget periods, the last 3 closed periods of each active personal budget | down, 0.01 % | ≥ 80 % · 50 to 80 % · < 50 % |
| Bills on time | bill occurrences paid on or before their due date ÷ occurrences due, last 3 full months (skipped ones were never due; paid ones whose payment is no longer linked are listed and left out) | down, 0.01 % | ≥ 95 % · 80 to 95 % · < 80 % |
| Cover on record | required kinds (health, life) with an active policy on record | none | all · some · none |
| Records up to date | days since the latest transaction; share of the last 30 days' income, expense and refund transactions without a category | share up, 0.01 % | ≤ 7 days and ≤ 5 % · > 30 days attention · otherwise watch |

"Full months" follow the person's month start day. Rounding is never in the
person's favour (higher-is-better figures down, lower-is-better up), so the
band of the figure shown is exactly the band of the exact fraction.

#### How it works end to end

1. `GET /health-check` computes every measure on request inside the
   person's RLS transaction (a write transaction: budget figures refresh
   their own cache) and records that they opened it
   (`health_check_activity`). The inputs arrive only through
   `healthcheck.Sources`, wired in `internal/app/healthcheck_wiring.go`
   after every feature it reads: `finance.AccountBalancesInTx`,
   `finance.SpendingCategoriesInTx`, `analytics.CashFlowInTx` (one window
   per month, plus the essential categories over the three),
   `budgets.RecentOutcomes`, `recurring.BillDuesInTx`,
   `loans.OpenLoansInTx` with `forecast.CardAccountsInTx` (a loan on a
   credit card account is a card EMI: billed on the card, counted once in
   its minimum due, exactly as the forecast and the loans planner do),
   `cards.HealthCardsInTx` and `insurance.CoverOnRecordInTx`, plus
   `finance.RecordsActivityInTx`. The maths is pure
   (`internal/domain/healthcalc`).
2. Each measure answers `key`, `band`, `reason` (when not enough data: the
   missing input, such as `essential_categories_not_chosen`,
   `months_not_recorded`, `card_statement_missing`, `no_cards`), its figure
   (`value_bp`, `value_months`, `value_days` + `uncategorized_bp`,
   `value_count` / `value_of`), `rounding`, `thresholds` (unit, direction,
   boundaries, `is_default`), `formula_code` and `formula`, `inputs` (label
   code, exact amount / count / date, link), `parts` (live only), `period`
   (code and dates), `not_included` currencies and `link`. The headline
   counts the bands; hidden measures are not shown.
3. Not enough data appears exactly when an input is missing: no essential
   categories, no liquid account in the base currency, no essential
   spending, fewer than 3 of the 3 months with a counted transaction in the
   base currency, no income, a card that owes money with no statement, no
   managed card, no card limit, no closed budget period, no bill due, no
   transaction. A zero that is known (no loans, no cards owing) is a figure.
4. `GET`/`PUT /health-check/settings` (versioned; 0 before the first save;
   lists replace the stored ones). Only changed thresholds are stored
   (`thresholds` jsonb); a measure left out returns to the rule of thumb.
   Validation (`healthcalc.Validate`): ratios 0 to 100 % (savings −100 to
   100 %), the Cushion 0 to 120 months with two decimals, days 0 to 365,
   good on the good side of attention (`threshold_order`),
   `threshold_out_of_range`, `cover_required_invalid`; a card or loan as
   liquid answers 422 `liability_not_liquid`; someone else's account or
   category answers 422 on its field.
5. `POST /health-check/snapshots` (Idempotency-Key) stores the figures,
   bands, thresholds, formulas, aggregate inputs and periods of every
   measure (never the parts) in `health_check_snapshots`; a second one the
   same local day answers 409 `health_snapshot_saved_today` (params
   `next_on`). `GET /health-check/snapshots`, `GET
   /health-check/snapshots/{id}` (404 for anyone else's) and `GET
   /health-check/measures/{key}/history` (current figure + the newest 200
   snapshots, oldest first) read them. `GET /health-check/summary` feeds the
   widget and does not count as opening.
6. `health_check.snapshots` (hourly) saves one monthly snapshot per person
   for their local month on or after the 1st, for people who opened the
   health check before that month began (ADR-073), computed as the person
   through the RLS pool, and sends "Your monthly health check is ready."
   (category `health_check`, deep link `/health`, once per month) only
   when they turned it on.

#### Rules and safeguards

- No hidden score, no advice; the bands are stated as rules of thumb and
  every measure only links to where its inputs live (R1, R2).
- Base currency only; other currencies are listed in `not_included` and
  never converted. Exact integer arithmetic (`math/big`), never floats.
- Changing a threshold changes only the band: the figure is computed the
  same way (unit and API tests).
- Snapshots are immutable: a trigger refuses every update (even the
  worker's); the API role may only insert manual ones for itself and can
  neither change nor delete one; unique indexes enforce one monthly
  snapshot per local month and one manual snapshot per local day.
- Private: owner-only RLS on every table; a liquid account must be the
  person's own asset account and an essential category their own (checked
  by the service and by RLS); another person's records are never counted.
- Fair use: no separate cap; the once-a-day rule bounds manual snapshots
  and the monthly job adds one a month (ADR-073).
- Export and deletion: settings, liquid accounts, essential categories, the
  opened marker and every snapshot are in the data export and removed with
  the account.

#### Web

`/health` (headline, snapshot status and "Save snapshot", the notes, one
card per measure with "How this is worked out", hidden measures),
`/health/settings`, `/health/measures/:key` (chart with its table, list
newest first), the `health_check` dashboard widget, the `health_check`
notification category and deep link (`web/src/features/health-check`,
e2e `web/e2e/health-check.spec.ts`).

#### Mobile

`lib/features/health_check/` mirrors the web screens (routes under
`/health`, reached from Home's "Review your money" shortcuts), with the
Home card (`health_check`), the notification category and the deep links
`/health`, `/health/settings` and `/health/measures/{key}`.

#### Where it lives

Backend `internal/healthcheck`, `internal/domain/healthcalc`,
`internal/app/healthcheck_wiring.go`, the readers
`internal/analytics/health_readers.go`, `internal/finance/health_readers.go`,
`internal/recurring/health_source.go`, `internal/cards/health_source.go`;
migration `20261119000081_health_check.sql`; ADR-073. Tests:
`backend/internal/domain/healthcalc`, `backend/tests/api/health_check_test.go`,
`backend/tests/rls/health_check_test.go`,
`web/src/features/health-check/pages/*.test.tsx`,
`web/src/features/dashboard/widgets/HealthCheckWidget.test.tsx`,
`web/src/features/notifications/links.healthCheck.test.ts`,
`web/e2e/health-check.spec.ts`, `mobile/test/features/health_check`.

#### Data

`health_check_settings`, `health_check_liquid_accounts`,
`health_check_essential_categories`, `health_check_activity`,
`health_check_snapshots`; notification category `health_check`.

#### Background work

`health_check.snapshots` (hourly).

#### Limits and not yet available

Snapshot lists and histories show the newest 200 (no cursor paging yet).
Card utilization and the card minimum dues read managed cards (Credit Card
Manager) only. The monthly snapshot is saved on the first hourly run on or
after the 1st in the person's time zone (a later run in the same month
catches up), dated the day it ran.

### 3.54 Weekly Review

#### What a person can do

Under **Money → Weekly review** (and from Home: a card while this week has
tasks with something to do, the "Review your money" shortcut and the
`weekly_review` dashboard widget) a person spends a few minutes a week
bringing their records up to date. They can:

- see **this week's tasks**, computed live from their own records, each with
  a count and a link to the exact screen and filter that count comes from:
  transactions without a category; pending transactions dated 7 or more
  days ago; receipts waiting to be reviewed; possible transfers to confirm;
  possible duplicates; bills due in the next 7 days or overdue; budgets over
  or close to their limit (80 % or more); subscriptions renewing this week;
  goals behind their pace; Lend & Borrow records waiting for their answer;
  draft reimbursement claims; planned items whose date has passed; and low
  days in the forecast. A feature they do not use adds no task;
- watch a task **tick itself** ("Done") once its count reaches zero, and mark
  any task **"not this week"** (and undo it); a skipped task keeps its live
  count but is not counted as open;
- read **the week in numbers** (in the app only, never in a notification):
  per currency, spending and income this week against the week before, the
  three largest spending categories and the largest transaction, each
  linking to the transactions behind it;
- **finish the review** with an optional private note (at most 1000
  characters): it keeps a snapshot of the task counts. Weeks finished in a
  row make a **streak**; a missed week resets it to 0 without comment;
- list **past reviews** (`/review/history`), open one (`/review/:id`) to see
  its snapshot, that week's numbers and edit its note (the only part that
  can change);
- turn on an optional **weekly reminder** on a chosen weekday and
  quarter-hour local time: "Your weekly review is ready", with no counts or
  names (off by default, not sent for a week already finished).

The tone is neutral: counts and links, no praise or blame.

#### How it works end to end

1. `GET /weekly-review` builds this week's review inside the person's RLS
   transaction. The week is the one containing today in the person's time
   zone and week start (`internal/domain/reviewcalc`). Every task is a
   `weeklyreview.TaskProvider` wired in
   `internal/app/weeklyreview_wiring.go` that reuses the read path of the
   screen its link opens, with the same filter:

   | Task code | Link (web; mobile maps the same filter) | Count from |
   |---|---|---|
   | `uncategorized_transactions` | `/transactions?type=expense,income&uncategorized=true` | `finance.CountTransactionsInTx` (the `GET /transactions` filter) |
   | `old_pending_transactions` | `/transactions?status=pending&to=<today − 7>` | the same |
   | `receipts_to_review` | `/receipts?status=needs_review` | `receipts.CountInTx` |
   | `possible_transfers` | `/transactions/transfer-suggestions` | `finance.TransferSuggestionCountInTx` |
   | `possible_duplicates` | `/insights?subtype=possible_duplicate` | `insights.CountInTx` |
   | `bills_due` | `/planning/bills?due_within_days=7` | `Recurring.BillCountInTx` |
   | `budgets_near_limit` | `/budgets?near_limit=true` | `Budgets.CountInTx` |
   | `subscriptions_renewing` | `/subscriptions?renews_from=<week start>&renews_to=<week end>` | `Subs.CountInTx` |
   | `goals_behind` | `/goals?pace=behind` | `Goals.CountInTx` |
   | `ious_waiting` | `/lend-borrow` | `LendBorrow.WaitingForMeInTx` (the summary's `waiting_for_me`) |
   | `claim_drafts` | `/claims` (default view: drafts) | `claims.CountInTx` |
   | `planned_past_due` | `/forecast/planned` ("Did this happen?") | `Forecast.SummaryInTx` (`OpenPlannedPastDue`) |
   | `forecast_low_days` | `/forecast` | `Forecast.SummaryInTx` (`LowDays`), computed once per review |

   A task is listed while its count is above zero (`open`, or `skipped`
   when marked "not this week") and as `done` (count 0) once it had
   something to do earlier that week (`weekly_review_task_marks.seen_at`).
   The week in numbers comes from `analytics.WeekNumbersInTx` (the
   cash-flow and category rules of the analytics screens).
2. `POST /weekly-review/tasks/{code}/skip` and `/unskip` (body
   `week_start`) keep "not this week" per week and task (409
   `task_nothing_to_do` when there is nothing to do; an unknown code
   answers 404).
3. `POST /weekly-review/finish` (Idempotency-Key, body `week_start` and an
   optional `note`) stores one review per week with the snapshot of the
   tasks shown (`[{code, count, status}]`) and how many were still open.
   A request for another week answers 409 `review_week_changed`; a week
   already finished 409 `week_already_reviewed`.
4. `GET /weekly-review/history` (cursor-paged, newest week first),
   `GET /weekly-review/history/{id}` (snapshot, note and that week's
   numbers computed now), `PATCH /weekly-review/history/{id}` (the note,
   versioned; `""` removes it).
5. `GET /weekly-review/summary` feeds the dashboard widget and the Home card
   (`open_tasks` and the streak).
6. `GET`/`PUT /weekly-review/settings` (versioned): reminder on or off,
   weekday, `HH:MM` on a quarter hour. `weekly_review.reminders` (every 15
   minutes) sends "Your weekly review is ready" on the chosen weekday at or
   after the chosen local time, at most once per person per week
   (`last_reminded_week` and the dedupe key), never for a finished week,
   and removes task marks older than ten weeks.

#### Rules and safeguards

- R1: tasks are computed live from the person's own records; nothing is
  invented; a feature not used adds no task. Every count equals what its
  linked screen shows with the linked filter (proved per task in
  `backend/tests/api/weekly_review_test.go`).
- R2: neutral wording; the reminder carries no counts, amounts or names.
- R3: one review per week (unique week plus a per-person lock and the
  "counts for" check below); finishing is idempotent; a finished review is
  immutable except its note — a database trigger refuses any other change.
- Streak (ADR-074): weeks are seven local calendar days from the person's
  week start. A finished review counts for the current-setting week that
  shares at least four of its days with it (the week containing its fourth
  day), so a week-start change never breaks a run and never lets a week be
  finished twice. The streak is the run of finished weeks ending with this
  week, or with last week while this one is open.
- R4 and privacy: owner-only RLS; another person's review answers 404;
  reviews, notes, task marks and settings are in the data export and
  removed with the account. Notes are cleaned (`contains_secret`, at most
  1000 characters).

#### Where it lives

Backend `internal/weeklyreview`, `internal/domain/reviewcalc`,
`internal/app/weeklyreview_wiring.go`, the additive readers listed in
ADR-074 (`finance`, `receipts`, `insights`, `recurring`, `budgets`,
`subscriptions`, `goals`, `lendborrow`, `claims`, `analytics`); migration
`20261119000082_weekly_review.sql`; web `web/src/features/weekly-review`,
`web/src/features/dashboard/widgets/WeeklyReviewWidget.tsx`, the linked
filters on the bills, budgets, subscriptions, goals and insights pages
(`web/src/shared/components/FilterNotice.tsx`); mobile
`mobile/lib/features/weekly_review` and the same filters on the mobile
screens (`mobile/lib/core/widgets/filter_notice.dart`). Tests:
`backend/internal/domain/reviewcalc` (unit), `backend/tests/api/weekly_review_test.go`,
`backend/tests/rls/weekly_review_test.go`,
`web/src/features/weekly-review/pages/*.test.tsx`,
`web/src/features/dashboard/widgets/WeeklyReviewWidget.test.tsx`,
`web/e2e/weekly-review.spec.ts`, `mobile/test/features/weekly_review`.

### 3.55 Renewals and Documents

#### What a person can do

Under **Money → Renewals** (`/renewals`) a person keeps the expiry dates of
the documents and memberships they must renew, and gets a reminder in time.
They can:

- add a document: kind (passport, driving licence, vehicle registration,
  PUC, rent agreement, membership, visa, ID card, other), a label ("Car
  PUC"), an optional holder ("Me", "Dad"), an optional **last four**
  characters of its number, issue date, expiry date, how early to be
  reminded (7, 15, 30, 60, 90 or 180 days; 30 by default), reminders on or
  off, where or how to renew it and private notes;
- see the list sorted by expiry with each document's state — **valid**,
  **due soon** (inside its reminder window), **expired** or **archived** —
  and the days left, plus a count of documents that need attention;
- **renew** a document: enter the new expiry date (after the current one);
  the old reminders stop and `last_renewed_on` becomes today;
- edit, **archive** (no reminders, out of the current list), restore and
  delete a document;
- see expiries on the **planning calendar** (kind `document_expires`), find
  documents in **search** (scope `documents`, by label or holder) and open
  them from the reminder notification.

Montra never stores the document itself or its full number: no file upload,
and at most the last four characters of the number.

#### How it works end to end

| Method | Path | What it does |
|---|---|---|
| GET | `/renewals?show=current\|archived\|all` | List, soonest expiry first, with `days_left` and `state` |
| POST | `/renewals` | Create (Idempotency-Key) |
| GET | `/renewals/{id}` | One document |
| PATCH | `/renewals/{id}` | Edit (versioned; `""` clears an optional field) |
| DELETE | `/renewals/{id}?version=` | Delete (versioned) |
| POST | `/renewals/{id}/renew` | New expiry date (versioned) |
| POST | `/renewals/{id}/archive` | Archive (versioned) |
| POST | `/renewals/{id}/restore` | Restore (versioned) |

1. Days left and state are computed per request from today in the person's
   time zone (`internal/renewals/rules.go`).
2. `renewals.reminders` (hourly) sends at most one notification per window
   and expiry date: when the reminder window opens, 7 days before, and on
   or after the expiry date (up to 7 days late). Markers in
   `renewal_reminders` (one row per document, window and expiry date) make
   each window fire once; renewing moves the expiry date and so starts
   fresh windows.
3. The calendar source in `internal/app/renewals_wiring.go` adds one entry
   per current document (`expected`, or `overdue` once past).

#### Rules and safeguards

- Labels and holder names that look like a full document number (a
  passport-style number, a grouped 12-digit number or any word with six or
  more digits) are refused with `masked_only`; the number field takes at
  most four letters or digits (`masked_only` otherwise). Notes and the
  renewal note are cleaned like every free text (`contains_secret`).
- Notifications never name the document: "A document expires in N days.",
  "A document expires tomorrow.", "A document expires today." or "A
  document has expired.", linking to `/renewals/{id}` (category
  `renewals`, which the person can mute).
- The issue date must not be after the expiry date; a renewal date must be
  after the current expiry; an archived document cannot be renewed
  (`document_archived`). Edits and deletes are versioned
  (`version_conflict`).
- At most 300 documents per person (`record_limit_reached`, shown on
  **Settings → Limits**).
- Owner-only RLS; another person's document answers 404. Documents and
  reminder markers are in the data export and removed with the account.

#### Web

`web/src/features/renewals`: list (current and archived), new, detail
(renew, archive or restore, delete) and edit pages; search results,
calendar entries and notification links open the detail page.

#### Mobile

Not yet available (planned).

#### Data

`renewal_documents`, `renewal_reminders` (migration
`20261222000084_renewal_documents.sql`).

#### Where it lives

Backend `internal/renewals`, `internal/app/renewals_wiring.go`; web
`web/src/features/renewals`. Tests: `backend/internal/renewals`
(unit), `backend/tests/api/renewals_test.go`,
`backend/tests/rls/renewals_test.go`,
`web/src/features/renewals/**/*.test.ts(x)`.

#### Limits and not yet available

No file or photo storage, no full document numbers, no sharing a document
with family members, no mobile screens yet.

### 3.56 Household Help and Daily Hisaab

#### What a person can do

Under **Money → Household hisaab** (`/hisaab`) a person keeps the everyday
accounts of their home. They can:

- add a **helper** (maid, cook, driver, nanny, cleaner, gardener, security
  guard, elder care, other) paid a **monthly salary** or **per day**, with
  their working days (Monday to Saturday by default), and optionally deduct
  absences beyond a number of **paid leaves** a month (off by default);
- add a **daily supply** (milk, newspaper, tiffin, water cans, flowers,
  ironing, other) with its unit, usual daily quantity, delivery days (every
  day by default) and price per unit;
- mark **only the days that were different**: absent, half day, paid leave
  or an extra day on a day off for a helper; skipped or a different quantity
  for a supply. Every other working or delivery day counts as usual. Today
  can be marked in one tap from the list;
- see each **month** as a calendar and as a **sum, line by line** — "26
  days × ₹6,000 ÷ 27 working days", "unpaid absences", "46 L × ₹60" — then
  bonuses and deductions, what was paid, the advance adjusted and the
  **balance** (to pay, settled or paid more). A month that is not over
  counts the days ahead as usual and says so;
- record a **payment** for a month, give an **advance**, add a **bonus**
  (such as a festival bonus) or a **deduction**. A payment can adjust part
  of the outstanding advance. A payment or advance can stay a note, be
  **recorded as an expense** from an account now, or **link a transaction**
  already recorded (posted expenses in the same currency within 15 days,
  exact amounts first);
- set a **new rate from a date** (a raise, a new milk price): earlier days
  keep the rate they had;
- edit, archive (read-only, out of the list), restore and delete.

#### How it works end to end

| Method | Path | What it does |
|---|---|---|
| GET | `/hisaab?show=current\|archived\|all` | Helpers then supplies, with today and this month's due, settled and balance |
| POST | `/hisaab` | Add (Idempotency-Key), with its first rate from the start date |
| GET | `/hisaab/{id}` | One item with its rates and the advance outstanding |
| PATCH | `/hisaab/{id}` | Edit (versioned); kind, currency and pay basis never change |
| DELETE | `/hisaab/{id}?version=` | Delete with its days, rates and money (versioned) |
| POST | `/hisaab/{id}/rates` | Set the rate from a date (versioned on the item) |
| DELETE | `/hisaab/{id}/rates/{rate_id}?version=` | Remove a rate; the last one stays |
| GET | `/hisaab/{id}/months/{YYYY-MM}` | The month: every day, the lines, the money and the balance |
| PUT | `/hisaab/{id}/days/{date}` | Mark a day, or `usual` to clear it; returns the month |
| POST | `/hisaab/{id}/entries` | Add an advance, bonus, deduction or payment (Idempotency-Key) |
| GET | `/hisaab/{id}/entries` | Money entries, newest first (cursor-paged) |
| DELETE | `/hisaab/{id}/entries/{entry_id}` | Remove a money entry |
| GET | `/hisaab/{id}/payment-candidates` | Transactions that could be linked |
| POST | `/hisaab/{id}/archive`, `/restore` | Archive or restore (versioned) |

1. The month is computed on every request by `internal/domain/hisaabcalc`
   from the item, its rates and the stored marks; nothing derived is stored.
2. **Monthly salary**: each working day within the item's dates is worth
   the salary in force that day ÷ the month's working days (so a full
   month pays exactly the salary, a part month and a raise are prorated).
   An extra day on a day off adds one such day. With deductions on,
   absences (a half day counts ½) beyond the paid leaves, taken in date
   order, are taken off at the same day value. Paid leave is never deducted.
3. **Per day**: days worked × the day rate (a half day ½, paid leave 1).
4. **Supply**: the quantity delivered each day × the price in force that
   day.
5. Each line is rounded once (half up, in minor units) and the total is the
   sum of the lines, so the sum shown always adds up. Due = lines + bonuses
   − deductions; balance = due − paid − advance adjusted.

#### Rules and safeguards

- A day can be marked within the item's dates (`outside_dates`) and up to
  62 days ahead (`too_far_ahead`); absent and paid leave only on a working
  day (`status_not_allowed`). A mark equal to the usual is not stored. Marks
  that stop fitting after the working days change are ignored.
- Entries are never edited (delete and add again). An advance cannot be
  adjusted beyond what is outstanding (`advance_exceeds_outstanding`), and
  an advance that a payment adjusted cannot be removed first
  (`advance_in_use`). A linked transaction must be the person's own posted
  expense in the item's currency, for the entry's amount
  (`transaction_mismatch`), and links at most one entry
  (`transaction_already_linked`). Removing an entry or an item never
  changes a transaction.
- An archived item is read-only (`item_archived`); every month stays
  readable.
- Months from a year before the start date to next month
  (`month_out_of_range`).
- Labels and notes are cleaned (`contains_secret`). At most 50 items per
  person (`record_limit_reached`, shown on **Settings → Limits**), 120
  rates and 5,000 money entries per item.
- Owner-only RLS; anyone else gets 404. Items, rates, day marks and money
  entries are in the data export and removed with the account.

#### Web

`web/src/features/hisaab`: the list (helpers and supplies, still to pay
this month per currency, today's one-tap marks), new and edit pages, and
the item page (month picker, calendar with a dialog per day, the sum, the
money with its dialogs, rates).

#### Mobile

Not yet available (planned).

#### Data

`hisaab_items`, `hisaab_rates`, `hisaab_days`, `hisaab_entries` (migration
`20261223000085_household_hisaab.sql`).

#### Where it lives

Backend `internal/hisaab`, `internal/domain/hisaabcalc`; web
`web/src/features/hisaab`. Tests: `backend/internal/domain/hisaabcalc`
(unit), `backend/tests/api/hisaab_test.go`,
`backend/tests/rls/hisaab_test.go`, `web/src/features/hisaab/**/*.test.ts(x)`.

#### Limits and not yet available

No reminders, no shared household view, no salary slips, no mobile screens
yet.

### 3.57 Split Transactions

#### What a person can do

On a transaction's page, under **Categories**, a person can divide one
expense or income across several categories: a ₹3,000 supermarket bill
becomes groceries ₹2,000, clothes ₹700 and medicine ₹300. They can:

- split an own expense or income into **2 to 20 parts**, each with its own
  category, amount and an optional note. The editor starts with the whole
  amount on the current category and shows what is **left to assign** (or
  how much the parts are over) as they type;
- **edit** the parts later, or **remove the split**: the whole amount goes
  back to the category of the largest part;
- see split transactions in lists as "Groceries and more (split)" and on
  the details as "Split across 3 categories";
- **duplicate** a split transaction: the copy has the same parts.

#### How it works end to end

| Method | Path | What it does |
|---|---|---|
| PUT | `/transactions/{id}/splits` | Set (or replace) the parts; body `{version, lines: [{category_id, amount, note?}]}`; returns the transaction |
| DELETE | `/transactions/{id}/splits?version=` | Remove the split; returns the transaction |
| GET | `/transactions/{id}` | `is_split` and `splits` (the parts in order) |
| GET | `/transactions` | `is_split` on each row; `category_id=` matches any part |

1. The parts are stored in `transaction_splits`. The transaction keeps one
   `category_id`, set to the **largest part's category** (the first part on
   a tie), and `is_split = true`. Readers that need one category per
   transaction (rules, display, the Cash Drawer envelope, ownership
   prompts) keep working unchanged.
2. **Category totals expand the parts** through `finance.SQLCategoryLines`,
   a FROM item with the columns of `transactions` in which a split
   transaction appears once per part, with that part's category and amount
   (claim and foreign amounts in proportion). It is used by
   `/analytics/categories` and the dashboard, compare, weekly numbers, year
   in review and report category sections; budgets (spend and drill-down);
   and insights (category spikes, unusual amounts, seasonality, savings
   rules).
3. With a **category filter**, analytics (cash flow, series, merchants,
   payment methods, spend days) read the parts, so a split transaction
   counts only its parts in the chosen categories; transaction counts count
   distinct transactions. Without a filter, totals are unchanged (the parts
   add up to the amount).
4. **Lists and exports stay one row per transaction**: a category filter
   matches when any part matches, and the CSV/report export lists every
   part's category ("Groceries; Shopping; Healthcare").
5. A refund of a split expense takes the largest part's category like any
   other refund.

#### Rules and safeguards

- Only the owner's expenses and income, not voided (`split_not_allowed`,
  `transaction_voided`); versioned on the transaction (409 on a stale
  version).
- 2 to 20 parts (`split_line_count`), each a different active category of
  the right kind (`duplicate_category`), positive amounts that add up to
  the transaction amount exactly (`split_total_mismatch`, params `total`,
  `lines_total`). Notes up to 200 characters.
- While split, the amount and category cannot be edited directly
  (`transaction_split`); bulk category changes and Automation Rules leave a
  split transaction's categories alone; category rules skip it; and it
  cannot be converted into a transfer (`transaction_split`) or suggested as
  one. Removing a split that does not exist answers `not_split`.
- A **deferred constraint trigger** checks at commit that a split
  transaction is an expense or income with 2-20 parts adding up to its
  amount, and that an unsplit one has no parts, whoever writes.
- Merging categories moves parts too; a category used by a part cannot be
  deleted (it counts as used).
- RLS: parts are readable with their transaction (owner, and members of a
  group the account is shared with) and written only by the owner, with a
  composite foreign key to the owner's transaction. Included in the data
  export (`transaction_splits`) and removed with the account.

#### Web

`web/src/features/transactions`: `SplitCard` on the transaction page,
`SplitDialog` (the editor, exact minor-unit arithmetic in `split.ts`), the
edit form locks amount and category for a split transaction, and the list
row shows "(split)".

#### Mobile

Not yet available (planned).

#### Data

`transaction_splits` and `transactions.is_split` (migration
`20261223000086_transaction_splits.sql`).

#### Where it lives

Backend `internal/finance/splits.go` (service, `SQLCategoryLines`,
`SQLCategoryMatch`) and the readers named above. Tests:
`backend/tests/api/transaction_splits_test.go`,
`backend/tests/rls/transaction_splits_test.go`,
`web/src/features/transactions/split.test.ts`,
`web/src/features/transactions/pages/TransactionSplit.test.tsx`.

#### Limits and not yet available

No splitting while adding a transaction (split after saving), no split
of receipt line items yet (planned next), no mobile screens yet.

## 4. Quality and operations

### Test layers

Last verified on 2026-11-13 (round 7), after the last code change:

| Layer | Tooling and location | Result |
|---|---|---|
| Backend unit, fuzz, integration, RLS and API | `go test ./...` in `backend/` (domain and platform unit tests, fuzz targets, `tests/api` and `tests/rls` against local PostgreSQL `montra_test` with migrations applied from empty) | All passing |
| Web unit and component | Vitest + Testing Library + MSW (`web/src/**/*.test.ts(x)`; unmocked requests fail) | 1,294 tests passing (134 files) |
| Web end to end | Playwright (`web/e2e`, 11 specs) against the live local API and worker, on three projects: desktop Chromium, phone (Pixel 7) and tablet (768 px, touch) | 111 tests (37 per project) |
| Mobile unit and widget | `flutter test` (`mobile/test`, mocked APIs; generated models checked against the contract) | 2,098 tests passing |
| Mobile on device | `mobile/integration_test/app_journeys_test.dart` on the Android emulator against the live API: sign up, sign in, skip onboarding, add an account, an expense and an income, create a group with a shared expense, sign out | Passed 7 of 8 runs on 2026-11-13 (one unreproduced 422) |
| Accessibility | jest-axe page checks (`web/src/tests/a11y`), Playwright `accessibility.spec.ts` (axe WCAG A/AA in light and dark at three widths, no horizontal scroll, reduced motion), Flutter `meetsGuideline` on 11 screens | Passing |
| Contract and docs | `go run ./cmd/openapi -check`, `pnpm check:api`, `dart run tool/gen_api.dart --check`, `scripts/docs/gen_error_codes.py --check` | Up to date |

Cross-cutting test guards: every API test checks that notification text
has no amounts or currencies; `TestLogsNeverContainPersonalValues` runs
the production logger across flows; `TestAuthorizationInventory` keeps
the public-operation list explicit; `TestJobInventory` checks periodic
jobs. No test ever contacts a real provider: storage, email, push, AI,
FX and bank adapters are tested against local doubles. A local load test
(`make load-test`) checks read p95 under 500 ms and write p95 under
800 ms.

### Continuous integration

- `.github/workflows/ci.yml` (pull requests and pushes to `main`;
  validation only, never deploys): change detection, secret scanning
  (gitleaks), the `no-paywall` check, backend (gofmt, vet, golangci-lint,
  sqlc freshness, contract drift, error-code tables, unit tests with
  `-race`, integration, RLS and API tests, short fuzz, govulncheck,
  binaries, a local container build), web (generated types, typecheck,
  lint, tests, build, `pnpm audit`) and mobile (generated models,
  analyze, tests).
- `.github/workflows/e2e.yml`: `web-e2e` (PostgreSQL service, throwaway
  API and worker from `scripts/ci/e2e-stack.sh`, Playwright on all three
  projects) and `mobile-e2e` (Android API 34 emulator running the
  integration journey). It uses no repository secrets. **It is configured
  and its steps were reproduced locally, but it has not yet run on
  GitHub.**

### Observability

- **Logs:** structured JSON with request, user and job IDs and redaction
  of sensitive keys. The access log records method, route, status, bytes,
  duration, client kind and, for errors, `error_code`, `detail_code` and
  `detail_field` (never messages or values).
- **Metrics:** Prometheus at the `/metrics` route of the API process
  (outside `/api/v1`, so not in the contract; requires `METRICS_TOKEN`):
  HTTP requests and latency by route, jobs processed, duration, retries
  and queue depth, auth events, RLS denials, provider calls, AI cost,
  notification outcomes, storage bytes, import rows and the deletion
  backlog. Alert rules are in `ops/prometheus/alerts.yml`, each linked to
  a runbook.
- **Health:** the `/health/live` and `/health/ready` probes (readiness
  checks the database and adapters), also outside `/api/v1` and the
  contract.
- **Traces:** not implemented; request IDs join API and worker logs.
- **Runbooks:** `docs/RUNBOOKS.md` covers API or database outage,
  connection exhaustion, storage outage, queue backlog, AI and bank
  provider outages, webhook incidents, data corruption, account takeover,
  privacy incidents, failed deletion, backup restore, deployment rollback
  and secret rotation. Planning SLOs: 99.5 % monthly availability, read
  p95 under 500 ms, write p95 under 800 ms (ADR-025).

---

## 5. What needs the owner

These items cannot be done in the repository. They come from
`docs/FEATURE_COVERAGE.md` ("Owner actions needed").

| Area | What is needed | What it unblocks |
|---|---|---|
| Credentials | Appwrite project, the five buckets, a scoped API key | Hosted file storage and a live adapter check |
| Credentials | SMTP credentials | Real email (verification, reset, digests) |
| Credentials | VAPID key pair | Browser push delivery |
| Credentials | Firebase project, FCM service account, `google-services.json`, `GoogleService-Info.plist`, an APNs key | Mobile push (not built until these exist) |
| Credentials | `ANTHROPIC_API_KEY`, then a live-model evaluation | Any AI feature, if the owner decides to ship AI |
| Credentials | `TURNSTILE_SECRET_KEY` | Bot protection on sign-up, sign-in and reset |
| Credentials | `GITLEAKS_LICENSE` if the repository belongs to an organization | Secret scanning in CI |
| Hosting | Supabase project with `montra_owner`, `montra_app`, `montra_worker`, point-in-time recovery and daily backups | Production database |
| Hosting | An always-on host for the API and worker; a Vercel project for the web | Running the service |
| Hosting | `DATA_ENCRYPTION_KEYS`, `URL_SIGNING_KEY`, `METRICS_TOKEN` and role passwords in a secret store | Production start-up |
| DNS and domain | Domain and brand clearance; API and web origins, `CORS_ALLOWED_ORIGINS`, the CSP `connect-src` in `web/vercel.json`, the App Links host | Public URLs and deep links |
| DNS and domain | `SUPPORT_EMAIL`, `SECURITY_EMAIL`, `STATUS_PAGE_URL` | Contact addresses and the help status link |
| App stores | Apple Developer and Google Play accounts, signing keys, the final bundle identifier (`app.montra.mobile` today), store listings stating that Montra reads no SMS and asks for no bank credentials | Store releases |
| Legal | Privacy policy, terms, cookie consent, age policy, cross-border processing (DPDP Act 2023; GDPR if EU users are served), final retention periods, the subprocessor list | Published legal texts and retention |
| Legal | Review before any bank or Account Aggregator integration (FIU registration, provider agreement) | Integrations |
| iOS toolchain | Install Xcode and CocoaPods (and Android command-line tools and licences) | Any iOS build or test |
| Operations | SLO, RPO and RTO targets; moderation response targets and appeal ownership; a staging load test, DAST or pentest and a backup-restore drill before launch | Launch readiness |
| Accessibility | A screen-reader review (TalkBack, VoiceOver and a desktop reader) | Confidence beyond automated checks |

---

## 6. Glossary

| Term | Meaning |
|---|---|
| Minor units | The smallest unit of a currency (paise for INR, cents for USD); amounts are stored as integers of these. |
| Ledger entry | A row in `account_ledger_entries`. A balance is the opening balance plus all entries; edits add reversing entries rather than changing old ones. |
| Void | Montra's soft delete for transactions: `status = voided` with reversing ledger entries; it can be restored. |
| Transfer | Money moved between one person's own accounts: two linked legs (and an optional fee), never income or spending. |
| Refund, reimbursement | Money back against an earlier expense, capped at what remains of it. |
| Occurrence | One dated instance of a recurring rule or bill. |
| Detection | A subscription candidate found from repeated charges, waiting for the person to confirm or dismiss. |
| Insight | A rule-based observation about one's own records, with evidence. |
| Linked personal record | A transaction in a person's own account that mirrors their payment for a group expense or settlement; it changes only through the group. |
| Settlement | A user-reported payment between group members; it counts in balances only after the payee confirms it. |
| Simplified debts | The smallest set of payments that settles a group; the original debts are always shown too. |
| RLS | PostgreSQL row-level security; every table has policies keyed on `montra.user_id`. |
| Outbox | Events written in the same transaction as a change and turned into jobs by the worker. |
| Idempotency key | A client-generated header that makes a retried create return the first result instead of a duplicate. |
| `version` | A counter on editable records used for optimistic concurrency (`VERSION_CONFLICT`). |
| Re-authentication | Confirming the password (and code) before a sensitive action; valid for 10 minutes. |
| Fair use | Limits that are the same for everyone and exist only to keep the service fast and affordable. |
| Platform role | `user`, `support` or `admin`; staff roles unlock staff screens, never private financial data. |
| Deep link | A web path with IDs only, used by notifications on both clients. |
| Basis points (`_bp`) | Hundredths of a percent; 10000 = 100 %. |

---

## 7. Related documents

- Spec: [`../Montra_Full_Feature_Production_Spec.md`](../Montra_Full_Feature_Production_Spec.md)
- Knowledge graph: [`KNOWLEDGE_GRAPH.md`](KNOWLEDGE_GRAPH.md)
- API conventions and every coded error: [`API.md`](API.md); the contract:
  [`../contracts/openapi/montra.v1.json`](../contracts/openapi/montra.v1.json)
- Architecture: [`ARCHITECTURE.md`](ARCHITECTURE.md); decisions:
  [`DECISIONS.md`](DECISIONS.md)
- Data model: [`DATA_MODEL.md`](DATA_MODEL.md); RLS:
  [`RLS_POLICY_MATRIX.md`](RLS_POLICY_MATRIX.md); authorization:
  [`AUTHORIZATION_MATRIX.md`](AUTHORIZATION_MATRIX.md)
- Jobs: [`BACKGROUND_JOBS.md`](BACKGROUND_JOBS.md)
- Security: [`SECURITY.md`](SECURITY.md); threat model:
  [`THREAT_MODEL.md`](THREAT_MODEL.md); privacy: [`PRIVACY.md`](PRIVACY.md)
- Integrations: [`INTEGRATIONS.md`](INTEGRATIONS.md)
- Testing: [`TESTING.md`](TESTING.md); deployment:
  [`DEPLOYMENT.md`](DEPLOYMENT.md); operations:
  [`OPERATIONS.md`](OPERATIONS.md); runbooks: [`RUNBOOKS.md`](RUNBOOKS.md);
  metrics: [`METRICS.md`](METRICS.md)
- Status: [`FEATURE_COVERAGE.md`](FEATURE_COVERAGE.md),
  [`REQUIREMENTS_TRACEABILITY.md`](REQUIREMENTS_TRACEABILITY.md),
  [`IMPLEMENTATION_STATUS.md`](IMPLEMENTATION_STATUS.md)
- Mobile client: [`../mobile/README.md`](../mobile/README.md)

---

## 8. Notes for maintainers

Places where the documents and the code disagreed when this file was
written. This document follows the code.

- **Dashboard widgets.** `docs/FEATURE_COVERAGE.md` (2026-11-12 roll-up)
  still lists a missing web Home alerts card and missing recurring and
  renewal widgets on both clients. The code has all 15 widget keys in the
  contract enum, the backend registry, `web/src/features/dashboard/registry.ts`
  and `mobile/lib/features/dashboard/domain/widget_info.dart`, with
  `AlertsWidget`, `RenewalsWidget` and `RecurringWidget` on the web and
  matching planning cards on mobile.
- **Mobile widget count.** `mobile/README.md` (round 6 section and contract
  notes) says the layout knows "twelve widgets"; `DashboardWidgetKind` has
  15.
- **Onboarding.** `docs/FEATURE_COVERAGE.md` says neither client has the
  goals step and mobile has no week/month start or notifications step;
  `mobile/README.md` (finance screens table) lists the old mobile steps.
  Both clients now have a goals step (`web/src/features/onboarding/components/GoalStep.tsx`,
  `mobile/lib/features/onboarding/presentation/onboarding_goal_step.dart`),
  and the mobile region step saves week and month start and has an email
  summaries step.
- **Test counts and contract size.** `docs/FEATURE_COVERAGE.md` records
  web 1,279 and mobile 2,037 tests and "328 paths"; the round-7 counts are
  1,294 and 2,098, and the contract has 330 paths (420 operations). The
  same page says E2E is not in CI; `.github/workflows/e2e.yml` now exists
  but has not run on GitHub.
- **Table count.** `docs/DATA_MODEL.md` says 111 tables; the migrations
  create 113. `support_messages` and `subscription_payments` are described
  in its invariants but missing from its domain table.
- **Architecture.** `docs/ARCHITECTURE.md` §3 mentions optional
  OpenTelemetry traces, but tracing is not implemented
  (`docs/OPERATIONS.md` agrees with the code). Its §4 diagram shows
  anomaly jobs after each transaction write; in the code, transaction
  events route only to `budgets.evaluate`, and insights run daily or on
  demand. Its §2 comment "fx and forecast arrive with their phases" is
  stale (the `fx` package exists; there is no forecast domain package).
  Its §7 periodic list omits `fx.refresh`, `reports.schedules`,
  `support.notify_staff` and `groups.trip_reminders`, which `app.go` and
  `docs/BACKGROUND_JOBS.md` include.
- **Challenge visibility.** `docs/API.md` describes challenge scopes as
  private, group or community. The code also accepts `public`, but only
  for staff (`support` or `admin`); others get a field error on
  `body.visibility`.
- **Rate-limit scope.** `docs/SECURITY.md` describes per-IP and per-user
  token buckets without saying where they live. They are in memory in
  each API process (`backend/internal/platform/ratelimit`), so with
  several API instances each instance keeps its own buckets. Sign-in
  throttling is the exception: its counters are in PostgreSQL.
- **Status header.** `docs/IMPLEMENTATION_STATUS.md` still says "Last
  updated: 2026-11-04" and lists P13 as NOT_STARTED, although its test log
  records the P13 passes and round 7 (2026-11-13).
- **Playwright run detail.** The 111-test figure is the full suite across
  three projects. The round-7 full run in `docs/IMPLEMENTATION_STATUS.md`
  recorded 108 passed, 1 failed and 2 skipped because of a harness fault
  (C-61), after which the affected spec passed 24/24 with
  `--repeat-each=2` on all three projects.
