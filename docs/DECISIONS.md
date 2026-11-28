# Montra — Architecture Decision Records

This file is the decision log required by spec §22 (`DECISIONS/`) and §23
(open decisions). Each record lists the selected option, alternatives,
rationale, security/privacy implications, cost, reversibility, owner and
date. Decisions marked **OWNER** need confirmation or action by the product
owner; the selected option is the implementation default until changed.

Date format: ISO-8601. Author of initial records: implementation agent.

| ID | Title | Status |
|---|---|---|
| ADR-001 | Monorepo layout | Accepted |
| ADR-002 | Identity authority and session model | Accepted |
| ADR-003 | Database access, schema and RLS identity propagation | Accepted |
| ADR-004 | Forward-only SQL migrations and runner | Accepted |
| ADR-005 | Code-first OpenAPI 3.1 contract via Huma | Accepted |
| ADR-006 | Money representation and rounding | Accepted |
| ADR-007 | Append-only ledger balance model | Accepted |
| ADR-008 | PostgreSQL-backed durable job queue, outbox and scheduler | Accepted |
| ADR-009 | Appwrite storage via official Go SDK, backend-proxied transfer | Accepted |
| ADR-010 | Development-only local-disk storage adapter | Accepted (flagged to owner) |
| ADR-011 | Split runtime deployment topology | Accepted, OWNER picks host |
| ADR-012 | AI provider: Anthropic Claude, consent-gated, provider-off fallback | Accepted |
| ADR-013 | Receipt OCR approach | Accepted |
| ADR-014 | Email and push providers | Accepted, OWNER configures |
| ADR-015 | FX rate source | Accepted |
| ADR-016 | Bank / Account Aggregator integrations | Accepted (framework only) |
| ADR-017 | Web client stack | Accepted |
| ADR-018 | Mobile client stack | Accepted |
| ADR-019 | Supported statement import formats | Accepted |
| ADR-020 | Launch country, age policy, data residency | Proposed, OWNER |
| ADR-021 | Retention periods | Proposed, OWNER |
| ADR-022 | Group data after member deletion | Accepted |
| ADR-023 | Personal vs group spending attribution | Accepted |
| ADR-024 | Support/security contacts, brand, moderation ownership | Proposed, OWNER |
| ADR-025 | SLOs and capacity assumptions | Proposed, OWNER |
| ADR-026 | Recurring schedules, occurrences and bills | Accepted |
| ADR-027 | Subscriptions and explainable detection | Accepted |
| ADR-028 | Goal contributions and cross-user notifications | Accepted |
| ADR-029 | Statement imports | Accepted |
| ADR-030 | Receipt extraction and review | Accepted |
| ADR-031 | Reconciliation effects | Accepted |
| ADR-032 | Contract conventions (from client feedback) | Accepted |
| ADR-033 | Exchange rates and conversion policy | Accepted |
| ADR-034 | Report generation and user-scoped worker reads | Accepted |
| ADR-035 | Group balances and the settlement lifecycle | Accepted |
| ADR-036 | Linked personal records for group activity | Accepted |
| ADR-037 | Social discovery and minimal profiles | Accepted |
| ADR-038 | Invitation tokens never appear in URLs | Accepted |
| ADR-039 | Group activity notifications | Accepted |
| ADR-040 | Recurring shared bills | Accepted |
| ADR-041 | Community content safety and spam controls | Accepted |
| ADR-042 | Moderation model, sanctions and appeals | Accepted |
| ADR-043 | Challenge privacy and leaderboards | Accepted |
| ADR-044 | Guard triggers behind permissive update policies | Accepted |
| ADR-045 | AI integration design | Accepted |
| ADR-046 | Insight rules and thresholds | Accepted |
| ADR-047 | Notification channel delivery, digests and unsubscribe | Accepted |
| ADR-048 | Integration framework mechanics | Accepted |
| ADR-049 | Development-only email verification bypass | Accepted |
| ADR-050 | Fair-use limits, storage allowance and operator dashboard | Accepted |
| ADR-051 | Convert to transfer re-links the existing rows | Accepted |
| ADR-054 | Money Map: a derived key purpose, contact access only through narrow functions | Accepted |
| ADR-055 | Kitty: "paid by kitty" sits beside the group ledger, not in it | Accepted |
| ADR-058 | Automation Rules run inside the transaction that creates a transaction | Accepted |
| ADR-059 | Loans: a materialized schedule beside the ledger, and lender schedules as the whole truth | Accepted |
| ADR-061 | Credit Card Manager: cards are the existing accounts, cycles are computed, and card EMIs go through a hook | Accepted |
| ADR-064 | Tax Saver: a tracker keyed on stable categories, with versioned per-year limits tables pending owner review | Accepted (table review pending: owner) |
| ADR-065 | Year in Review: recaps derived on request from the Analytics service functions, never stored or cached; share cards rendered on the device | Accepted |
| ADR-069 | Cash-flow Forecast: computed on request by a pure engine over items collected through one Source hook list; one key per occurrence; safe to spend up to the next income | Accepted |
| ADR-070 | Insurance Tracker: premium status computed from a pure schedule on every read; a payment counts only while its transaction is posted; renewals are numbered terms | Accepted |
| ADR-072 | Shopping Lists: access decided by one database function over live friendships and group membership; ticks are row-level idempotent updates; estimates store the Price Book's exact per-unit fraction; the purchase is recorded by the existing forms and linked idempotently | Accepted |
| ADR-073 | Money Health Check: measures computed on read through hooks with never-in-your-favour rounding; snapshots for people who opened it, immutable and figures only | Accepted |

---

## ADR-001 Monorepo layout

- **Decision:** single Git repository with top-level areas:
  `backend/` (Go API, worker, migrator, domain packages), `web/` (React +
  TypeScript portal), `mobile/` (Flutter app), `contracts/` (generated
  OpenAPI contract + generated client artifacts), `supabase/` (SQL
  migrations, RLS, seeds, database tests), `storage/` (Appwrite bucket and
  permission definitions), `infra/` (container build, deployment templates),
  `scripts/` (bootstrap, dev, test), `docs/`, `.github/workflows/` (CI).
- **Alternatives:** `apps/*` + `packages/*` workspace layout; separate repos.
- **Rationale:** mirrors spec §1.2 and §7/§8 suggested structures with clear
  ownership per toolchain; each area keeps its native tooling (Go modules,
  pnpm, pub) without a polyglot build system.
- **Boundaries:** web and mobile depend only on `contracts/`; backend domain
  packages never import transport/UI code (enforced by package layout and
  `depguard` lint rules).
- **Reversibility:** high. **Owner:** engineering. **Date:** 2026-11-04.

## ADR-002 Identity authority and session model

- **Decision:** the **Go backend is the single identity authority**. It
  owns registration, credential verification (Argon2id), email
  verification, password reset, TOTP MFA with recovery codes, session
  issuance, refresh-token rotation with reuse detection, and revocation.
  - Access tokens: opaque 256-bit random tokens, stored only as SHA-256
    hashes in `user_sessions`, 15-minute lifetime. Every request validates
    the session row, so revocation is immediate.
  - Refresh tokens: opaque 256-bit, rotated on every refresh, 30-day
    sliding / 90-day absolute lifetime; presenting a superseded refresh
    token revokes the whole session (theft detection).
  - **Web:** tokens are delivered only as `HttpOnly; Secure; SameSite=Lax`
    cookies (`montra_at` scoped to `/api`, `montra_rt` scoped to the refresh
    path). Unsafe methods authenticated by cookie require a double-submit
    CSRF token (`montra_csrf` cookie + `X-CSRF-Token` header). Tokens are
    never placed in `localStorage`.
  - **Mobile:** tokens returned in the response body; the refresh token is
    stored in Keychain/Keystore via `flutter_secure_storage`; the access
    token lives in memory only.
  - **Supabase RLS identity propagation:** the backend sets the
    transaction-local setting `montra.user_id` (see ADR-003). Clients never
    talk to Supabase directly, so no Supabase Auth JWTs are minted.
  - **Appwrite mapping:** no Appwrite end-user identities are created. All
    objects are owned by the backend's server key; access is mediated by
    the backend (ADR-009).
  - **Account deletion:** revokes all sessions, consents, integration
    tokens and file access tokens before the durable deletion job runs.
- **Alternatives:** Supabase Auth (GoTrue) as authority — rejected because
  local development may not run a Supabase stack (spec §1.3A.1) and two
  identity code paths would diverge; Appwrite Auth — rejected for the same
  reason plus dual-identity risk.
- **Security:** single place for brute-force controls and audit; opaque
  tokens avoid JWT key-management and algorithm-confusion classes of bugs.
- **Optional OAuth/passkeys (§4.1):** not provided by a third-party IdP
  under this decision; may be added later as backend features
  (WebAuthn via `go-webauthn`). Tracked as REQ-AUTH-014 (optional).
- **Reversibility:** medium (migrating identities later is possible via the
  stable internal `users.id`). **Owner:** engineering. **Date:** 2026-11-04.

## ADR-003 Database access, schema and RLS identity propagation

- **Decision:** `pgx/v5` + `pgxpool`, hand-written parameterized SQL in
  repository packages. All tables live in schema **`montra`** (not `public`),
  so Supabase's PostgREST does not expose them by default.
- **Roles:** `montra_owner` (migrations; owns objects), `montra_app` (API
  runtime, DML only, RLS enforced), `montra_worker` (background worker, DML
  only; RLS policies grant it system scope because jobs span users — worker
  code still performs explicit authorization). No runtime role is a
  superuser or has `BYPASSRLS`.
- **RLS identity:** every API database transaction starts with
  `select set_config('montra.user_id', $1, true)` (transaction-local, safe
  with transaction-mode poolers). Policies call `montra.current_user_id()`.
  Group/community policies use `SECURITY DEFINER` helper functions
  (`montra.is_group_member(...)`) with a pinned `search_path`.
- **Query layer (revised 2026-11-04 after owner asked about Drizzle):**
  Drizzle ORM was evaluated and rejected because it runs only in
  TypeScript and the backend is fixed to Go; the owner asked for the best
  Go-native option instead. Selected: **sqlc** (type-safe Go generated from
  plain SQL, checked against the migration schema at generate time) for
  static queries, plus hand-written parameterized pgx for dynamic filters
  (search, reports). No ORM: financial queries need explicit SQL, locking
  (`FOR UPDATE`) and RLS context control. Integration tests against real
  PostgreSQL verify every query.
- **Supabase notes:** use the session-mode pooler or direct connection for
  the long-lived Go service; if the transaction pooler is used, configure
  pgx `QueryExecModeExec`/simple protocol. Avoid PostgreSQL ≥16-only
  features; migrations target PostgreSQL 15+ (local server is 18.3).
- **Reversibility:** medium. **Owner:** engineering. **Date:** 2026-11-04.

## ADR-004 Forward-only SQL migrations and runner

- **Decision:** plain SQL files in `supabase/migrations/` named
  `YYYYMMDDHHMMSS_description.sql` (Supabase CLI convention). Applied by
  `backend/cmd/migrate`, which: prints target host/database first, takes a
  PostgreSQL advisory lock, applies each pending file in its own
  transaction, records version + SHA-256 checksum in
  `montra.schema_migrations`, and refuses to run if an applied file's
  checksum changed. No down migrations (forward-only, spec §20B.24).
- **Reset safety:** `migrate reset` only works on databases whose name ends
  in `_test` or `_dev` **and** requires `--confirm <dbname>`.
- **Alternatives:** goose/golang-migrate (down sections risk being executed
  by Supabase CLI), Supabase CLI (not installed; requires Docker for local).
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-005 Code-first OpenAPI 3.1 contract via Huma

- **Decision:** HTTP handlers use **Huma v2** on a **chi** router. Huma
  derives OpenAPI 3.1 from typed Go input/output structs and validates every
  request against that schema before the handler runs. The generated
  contract is exported by `backend/cmd/openapi` to
  `contracts/openapi/montra.v1.json`, committed, and CI fails on drift.
  Web types are generated with `openapi-typescript` (`web`: `pnpm gen:api`,
  drift check `pnpm check:api`); Dart models are generated by the pure-Dart
  generator `mobile/tool/gen_api.dart` (`--check` fails on drift) from the
  same file. (Corrected 2026-11-04: an earlier draft named a non-existent
  `backend/cmd/contractgen`.)
- **Schema names:** Huma registers every Go type by its bare name, so
  types exposed in the contract must be unique across packages (for
  example `RecurringRuleDTO`, `SubscriptionDTO`, `GoalDTO`); a collision
  fails at startup and in tests.
- **Envelope:** success `{"data": …, "meta": {"request_id", "timestamp",
  "next_cursor?"}}`; error `{"error": {"code", "message", "details",
  "request_id"}}` (spec §6). Error codes are a closed enum documented in
  `docs/API.md`.
- **Compatibility:** `/api/v1` is stable; breaking changes require
  `/api/v2` or additive evolution; CI runs a breaking-change diff against
  the last release tag of the contract.
- **Alternatives:** hand-written YAML + kin-openapi validation (high drift
  and duplication), swaggo (OpenAPI 2.0).
- **Date:** 2026-11-04.

## ADR-006 Money representation and rounding

- **Decision:** money is `int64` minor units plus ISO 4217 code. The
  currency registry stores exponent (0, 2, 3 — e.g. JPY, INR, KWD). API
  responses carry `amount_minor` (integer), `amount` (exact decimal string)
  and `currency`; requests carry `amount` as a decimal string that the
  server parses exactly, rejecting excess precision, NaN/Inf, signs where
  not allowed and values above 10^15 minor units.
- **Rounding:** currency conversion rounds half away from zero at the
  target exponent; the rounding delta is stored. Split allocation uses
  deterministic largest-remainder distribution ordered by participant
  position, then user ID.
- **Never** `float32/float64` for money in Go, TypeScript or Dart.
- **Date:** 2026-11-04.

## ADR-007 Append-only ledger balance model

- **Decision:** `account_ledger_entries` is the authoritative balance
  source. Every posted transaction writes signed entries (expense −,
  income +, transfer −source/+destination, fee −, refund +, adjustment ±,
  opening balance ±). Edits never update entries: they append reversing
  entries and new entries in the same database transaction. Balance =
  `SUM(amount_minor)` per account; balance history = running sum by
  effective date. Credit-card and loan accounts carry liabilities as
  negative balances; card payments are transfers, so expenses are counted
  once at purchase.
- **Derived aggregates** (rollups/caches) are disposable and never
  override ledger truth.
- **Date:** 2026-11-04.

## ADR-008 PostgreSQL-backed durable job queue, outbox and scheduler

- **Decision:** `jobs` / `job_attempts` tables with
  `FOR UPDATE SKIP LOCKED` claiming, lease expiry (visibility timeout),
  exponential backoff with full jitter, max attempts → `dead` status,
  manual retry, priorities, per-type concurrency limits, unique
  `dedupe_key` for idempotent enqueue, cancellation. Domain writes insert
  `outbox_events` in the same transaction; the worker relays them to jobs.
  The scheduler runs in the worker under a PostgreSQL advisory-lock leader
  election and enqueues periodic jobs with time-bucketed dedupe keys, so a
  restart or duplicate scheduler never double-runs and missed runs are
  recovered on start.
- **Alternatives:** Redis/asynq, SQS, Cloud Tasks — extra infrastructure,
  cost and failure modes; can be swapped behind the `jobs` interface later.
- **Date:** 2026-11-04.

## ADR-009 Appwrite storage via official Go SDK, backend-proxied transfer

- **Decision:** production adapter uses `github.com/appwrite/sdk-for-go`
  v1.0.0 (Appwrite response format 1.8.0) with a server API key held only
  by the backend. Buckets: `private-user-docs`, `group-docs`,
  `public-media`, `temp-processing`, `exports` (see
  `docs/DEPLOYMENT.md` §2; names in `backend/internal/platform/config/config.go`). All buckets: file security on, no
  client permissions, encryption on, antivirus on where available.
- **Upload:** client requests an upload intent → backend authorizes and
  returns a single-use upload URL on the **backend** → backend validates
  size, magic bytes, extension, checksum and image limits, then writes to
  Appwrite → metadata committed → processing job enqueued.
- **Download:** `GET /files/{id}/access` re-authorizes and returns a
  short-lived (≤5 min) backend-signed URL that streams the object; no
  permanent public links. Appwrite file tokens (`Tokens.CreateFileToken`)
  are supported by the adapter for direct short-lived access where the
  owner enables it.
- **Local development:** the adapter is never called locally (ADR-010);
  its logic is unit-tested with a deterministic HTTP test double. Live
  verification is an owner-controlled hosted activity.
- **Date:** 2026-11-04.

## ADR-010 Development-only local-disk storage adapter

- **Context:** spec §1.3A.8 requires local development without Appwrite,
  and forbids presenting an in-memory fake as Appwrite. Receipt, import and
  export workflows still need bytes to exist locally to be developed and
  end-to-end tested.
- **Decision:** `STORAGE_PROVIDER=local_disk` stores objects under an
  ignored directory (`.data/storage`). The server **refuses to start** with
  this provider unless `APP_ENV` is `development` or `test`. `/health/ready`
  and the integrations status page label it "Local development disk — not
  Appwrite". It is not in-memory, not used in hosted environments, and
  never reported as Appwrite connectivity.
- **Flag for owner:** if you prefer storage features to be disabled
  locally instead, set `STORAGE_PROVIDER=disabled` (uploads return
  `STORAGE_UNAVAILABLE`).
- **Date:** 2026-11-04.

## ADR-011 Split runtime deployment topology

- **Decision:** React portal on **Vercel** (static build + SPA rewrites).
  Go API and Go worker as two processes from one container image on a
  Go-compatible always-on runtime (candidates documented in
  `docs/DEPLOYMENT.md`: Fly.io, Render, Google Cloud Run + always-on worker
  instance, AWS ECS/Fargate). Supabase and Appwrite remain managed
  services. Vercel serverless is not used for workers or schedulers.
- **OWNER:** choose the Go host and region (recommend the same region as
  the Supabase project, e.g. `ap-south-1` Mumbai for India launch).
- **Date:** 2026-11-04.

## ADR-012 AI provider

- **Decision:** Anthropic Claude via the Messages API, model configurable
  (`AI_MODEL`, default `claude-opus-5-5` — changed from Sonnet on
  2026-11-04; the owner may set a cheaper model). AI is off until the
  user grants `ai_processing` consent; the provider can also be disabled
  globally (`AI_PROVIDER=disabled`). Deterministic services compute every
  number; the model only phrases explanations over a minimal, aggregated,
  redacted context and returns schema-validated JSON. Provider-off mode
  returns deterministic summaries with `source: "deterministic"`. The
  provider is never silently switched; changing it requires a new consent
  version.
- **Date:** 2026-11-04.

## ADR-013 Receipt OCR approach

- **Decision:** layered extraction: (1) deterministic local parser for
  text-layer PDFs and plain text (no external call); (2) Claude vision
  extraction for images/scanned PDFs **only** with explicit
  `ai_receipt_processing` consent; (3) manual entry fallback always
  available. All candidates are stored separately with per-field confidence
  and require user review before any transaction is created.
- **Date:** 2026-11-04.

## ADR-014 Email and push providers

- **Decision:** email via a generic SMTP adapter (works with SES, Postmark,
  Resend, SendGrid SMTP relays; STARTTLS required). In development,
  `EMAIL_PROVIDER=dev_mailbox` writes `.eml` files to `.data/mail/` (never to
  logs). Web push via VAPID (RFC 8030/8292). Native push via FCM HTTP v1
  adapter. **OWNER** supplies SMTP credentials, VAPID keys and Firebase
  project configuration; until then those channels report `not_configured`
  and in-app notifications remain fully functional.
- **Date:** 2026-11-04.

## ADR-015 FX rate source

- **Decision:** manual rates (user-entered, with provenance) are always
  available. Optional ECB euro reference-rate adapter (`FX_PROVIDER=ecb`)
  fetches daily rates via the durable scheduler. Every conversion stores
  rate, source, timestamp and direction; historical rates are never
  rewritten.
- **Date:** 2026-11-04.

## ADR-016 Bank / Account Aggregator integrations

- **Decision:** implement the provider-agnostic integration framework
  (registry, consent records, encrypted token storage, refresh/revoke,
  webhook HMAC signature + timestamp + replay verification, dedupe, sync
  cursors, normalization, health). **No bank, UPI or Account Aggregator
  provider is enabled**: each requires legal/compliance review, provider
  agreements and credentials (spec §4.18, §20B.19). The registry lists
  candidate providers with status `unavailable` and the reason (amended
  2026-11-04, ADR-048; the earlier `requires_review` label was never
  implemented).
- **Never** collect bank passwords, UPI PINs, OTPs or CVVs; no SMS reading;
  no payment initiation.
- **Date:** 2026-11-04.

## ADR-017 Web client stack

- Vite, React, strict TypeScript, React Router, TanStack Query,
  React Hook Form + Zod, Tailwind CSS, Radix primitives for accessible
  dialogs/menus, Recharts (with data-table equivalents), `openapi-fetch`
  with types generated by `openapi-typescript`, Vitest + Testing Library,
  Playwright for E2E, ESLint (typescript-eslint, jsx-a11y) + Prettier.
- **Date:** 2026-11-04.

## ADR-018 Mobile client stack

- Flutter with Riverpod (state), go_router (navigation/deep links), dio
  (HTTP, auth refresh interceptor, upload progress, cancellation),
  flutter_secure_storage (refresh token), intl + ARB (localization),
  fl_chart (charts with semantic summaries), image_picker/file_picker
  (receipts), Dart models generated from the OpenAPI contract.
- **Date:** 2026-11-04.

## ADR-019 Supported statement import formats

- **Decision:** CSV (UTF-8/UTF-8 BOM/UTF-16/Windows-1252), XLSX (cached
  values only — formulas and macros are never executed; `.xlsm` rejected),
  OFX/QFX 1.x (SGML) and 2.x (XML), text-layer PDF statements with
  mandatory row review. Parser versions are recorded per batch.
- **Date:** 2026-11-04.

## ADR-020 Launch country, age policy, data residency (OWNER)

- **Proposed:** India-first launch, multi-currency from day one (INR
  default for IN locale, never assumed). Minimum age **18**, because
  India's DPDP Act 2023 requires verifiable parental consent for minors'
  data and the product processes financial data. Data residency: Supabase
  and Appwrite projects in an India region where available; document
  cross-border transfer for the AI provider (consent-gated).
- **OWNER:** confirm launch countries, age policy and residency.

## ADR-021 Retention periods (OWNER)

- **Proposed defaults:** deleted-account data purged within 30 days
  (grace period 7 days, cancellable); soft-deleted transactions purged
  after 90 days; temporary processing files 24 h; export files 7 days;
  import raw rows 180 days; security events 1 year; audit events 7 years
  for financial records (anonymized after deletion); AI conversation
  history 90 days or until the user clears it. Configurable via env.
- **Amendment (2026-11-04, P12):**
  - Enforced by `platform.retention_cleanup` and `files.cleanup`, and
    tested (`TestRetentionCleanupEnforcesConfiguredWindows`):
    - AI history (`RETENTION_AI_HISTORY`, conversations deleted);
    - raw statement cells of finished imports (`RETENTION_IMPORT_RAW_ROWS`,
      cells cleared; parsed values, links and fingerprints kept);
    - abandoned uploads (`RETENTION_TEMP_FILES`);
    - security events;
    - export/report files (`RETENTION_EXPORT_FILES`);
    - the deletion grace period.
  - **Soft-deleted transactions are not purged after 90 days.** Purging
    would also delete their audit trail (which cascades), contradicting
    the 7-year financial audit default above, and would break restore.
    Voided transactions carry no balance effect and are removed with the
    account. The unused `RETENTION_SOFT_DELETED_TX` setting was removed.
    **OWNER** decides whether a purge with a separately retained,
    anonymized audit record is wanted.

## ADR-022 Group data after member deletion

- **Decision:** a deleted user's group expense shares and settlements are
  retained so other members' balances stay correct, but the identity is
  replaced by an anonymized "Deleted member" placeholder. Deletion is
  blocked (with explanation) only for sole owners of groups with other
  members until ownership is transferred or the group is archived; the
  deletion workflow offers automatic transfer to the longest-standing
  admin/member.

## ADR-023 Personal vs group spending attribution

- **Decision:** a personal `group_expense` reference transaction moves the
  full paid amount through the payer's ledger but counts only the payer's
  own share as personal spending; the remainder is a group receivable.
  `settlement` transactions move money but are excluded from income and
  expense. Analytics scope `personal` uses personal transactions; scope
  `group` uses group shares; scope `all` adds group shares not already
  linked to a personal transaction, so nothing is double counted.
  Documented in `docs/METRICS.md`.

## ADR-024 Support/security contacts, brand, moderation ownership (OWNER)

- Contacts are configuration (`SUPPORT_EMAIL`, `SECURITY_EMAIL`) with
  placeholder example values. Domain/trademark clearance and community
  moderation staffing/response targets require owner decisions before
  public communities open.

## ADR-025 SLOs and capacity (OWNER)

- Planning targets from spec §13: 99.5 % monthly API availability, read p95
  < 500 ms, write p95 < 800 ms; job classes documented in
  `docs/BACKGROUND_JOBS.md`. Capacity assumption for initial sizing: 10k
  monthly active users, 2M transactions.

## ADR-026 Recurring schedules, occurrences and bills

- **Decision:** a rule stores the recurrence (domain `recurrence`, derived
  from the start date so month ends never drift); the scheduler
  (`recurring.generate`, every 15 min, advisory-lock elected) materializes
  occurrences **35 days ahead**, unique per (rule, date). Creating, resuming
  or editing ("this and future") a rule generates from the later of the
  start date and today, so the past is never back-posted; open future
  occurrences are regenerated, while posted, paid, skipped and linked ones
  are history.
- **Posting:** auto-post rules (fixed amount + account; expense, income or
  same-currency transfer) post when due. The occurrence row is locked
  (`FOR UPDATE SKIP LOCKED`) and stores the transaction ID, and a
  transaction can satisfy one occurrence (unique index), so retries,
  repeated deliveries and concurrent schedulers never duplicate. A missed
  run is recovered by the next run regardless of age. A domain failure
  (e.g. archived account) is recorded on the occurrence, the owner is told
  once, and posting is retried for 7 days before the occurrence becomes
  overdue for the user.
- **Bills** are a bill row plus a rule of kind `bill`. Bills are never
  auto-posted and never marked paid because a date passed: the user links
  the recorded payment (suggested candidates) or records a new one; an
  unpaid occurrence becomes overdue after its due day. Reminders and
  overdue notices are sent once per occurrence (dedupe keys).
- **Alternatives:** generating transactions directly from the rule (no
  occurrence rows) loses skip/postpone/edit-this and duplicate protection;
  an RRULE library adds DST ambiguity the domain package handles
  explicitly.
- **Reversibility:** medium. **Date:** 2026-11-04.

## ADR-027 Subscriptions and explainable detection

- **Decision:** subscriptions are their own records (not recurring rules)
  so they work with no bank data. Renewal dates are expectations, advanced
  by `subscriptions.renewals` (anchored at the next renewal date, keeping
  the original month-end billing day). Costs are normalized exactly
  (`money.MulRatio`, rounding half away from zero).
- **Detection** (`domain/subdetect`): per merchant (or normalized
  description) and currency over 400 days; median interval must fall in a
  cadence band (weekly 6–8, monthly 27–33, quarterly 84–98, semiannual
  174–190, yearly 352–378 days); ≥ 3 charges (yearly ≥ 2); ≥ 75 % of
  intervals in band; ≥ 60 % of amounts within 5 % of the median; last
  charge within 1.5 cycles. Confidence = 0.45·interval + 0.35·amount +
  0.20·count scores, reported when ≥ 0.6, with human-readable reasons and
  the evidence transaction IDs. A stable fingerprint (merchant, currency,
  cadence) means dismissed and confirmed candidates are never suggested
  again. Confirming creates the subscription and records the evidence as
  payment history; detection never edits transactions.
- **Cancellation:** recorded only with explicit `confirm=true`; Montra
  never claims to cancel. "Unused" hints are BLOCKED until an authorized
  integration provides usage evidence.
- **Reversibility:** high (thresholds are constants). **Date:** 2026-11-04.

## ADR-028 Goal contributions and cross-user notifications

- **Decision:** goal progress = starting amount + recorded and verified
  contributions − withdrawals, computed exactly from contribution events.
  A contribution is `verified` only when it links the caller's ledger
  transaction, and a transaction can back one active contribution (no
  double counting). Planned contributions are not counted. Targets can
  change without touching contributions; withdrawals cannot exceed the
  saved amount (serialized per goal with an advisory transaction lock).
- **Sharing:** owners add friends or group co-members as contributor or
  viewer; each member chooses how others see their contributions (amounts,
  percent only, hidden — always counted in totals); others never see a
  member's ledger references; leaving keeps past contributions.
- **Notifications to other users** are written only by the worker:
  `notifications` has owner-only RLS, so API transactions emit outbox
  events (`goal.changed`, `goal.member_added`) and worker jobs notify the
  owner and members once per milestone. The same rule applies to every
  module (budget alerts, reminders).
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-029 Statement imports

- **Decision:** parsing is a worker job over a pure package
  (`domain/statement`): CSV (UTF-8/BOM/UTF-16/Windows-1252 detection,
  delimiter sniffing), XLSX (first sheet, cached cell values only — formulas
  are never evaluated — 64 MiB expansion cap against zip bombs), OFX/QFX
  (SGML and XML). Limits: 20 000 rows, 64 columns, 1 000 characters per cell,
  10 MiB files. PDF statements are refused until a reviewed extraction path
  exists (P9).
- **Rows:** every source row is stored with its original line number and
  status (`skipped` header/preamble, `invalid` with a reason, `ready`,
  `duplicate`, `imported`, `failed`); nothing is dropped silently. Rows are
  re-derived when the mapping changes (decisions reset).
- **Duplicates:** fingerprint = SHA-256 of account, date, direction,
  amount, bank ID / reference / normalized description and an occurrence
  index within the file (identical genuine rows stay distinct; re-importing
  the same file reproduces the same fingerprints). A unique
  `(account_id, source_fingerprint)` index makes double import impossible
  even across concurrent batches. Exact matches (fingerprint or bank
  transaction ID) cannot be forced; possible duplicates (same amount and
  direction, close date, similar text) default to skip and can be imported
  explicitly.
- **Processing:** confirmation is idempotent (Idempotency-Key); each row is
  imported in its own transaction with the row locked; failures are
  recorded per row and retried on request; cancellation is checked between
  rows; rollback voids only transactions unchanged since import.
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-030 Receipt extraction and review

- **Decision:** extraction runs behind an `Extractor` interface (method,
  provider, model, version recorded on every extraction). Until a provider
  is configured (P9: AI vision with consent), receipts go straight to manual
  review and `process` returns `FEATURE_NOT_CONFIGURED` — no fake values.
- Candidates (with per-field confidence, line items and warnings) are never
  used as financial data. The user's review is stored as a new extraction
  version (`manual`), so the machine reading is preserved; only reviewed
  values can create a transaction. Long digit runs in payment hints are
  masked to the last four digits. Duplicates (same file checksum, or same
  date/total/currency/merchant) are flagged, never merged.
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-031 Reconciliation effects

- **Decision:** matches are always user-confirmed. Each match item records
  its effect (`none`, `voided`, `row_skipped`) and the previous row and
  reconciliation states, so unmatching restores exactly what was there
  (voided pending/duplicate transactions are restored through the ledger).
  Partial unique indexes keep a transaction or statement row in at most one
  active match. One-to-many and many-to-one matches require exactly equal
  sums. Balance reconciliation compares a statement balance (or amount owed
  for liabilities) with the ledger as of the date and marks transactions
  reconciled only when balanced.
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-032 Contract conventions (from client feedback)

- List `data` is never null (`httpx.OK` normalizes nil slices); error
  `code` is a closed enum; every operation declares its error statuses
  (including 503) and references shared header components
  (`X-Montra-Client`, `X-Client-Version`, `X-CSRF-Token`, `X-Request-ID`,
  `Retry-After`). Schema names are unique across packages. Breaking
  changes to these conventions require a contract version bump.
- **Date:** 2026-11-04.

## ADR-033 Exchange rates and conversion policy

- **Decision:** `fx_rates` stores observations; nothing is updated in
  place except a user re-entering a manual rate for the same timestamp.
  Lookup order: the user's manual rate, then provider rates (ECB reference
  rates, EUR base, fetched by `fx.refresh` only when `FX_PROVIDER=ecb`),
  then the inverse pair. Policies: `historical` (latest rate on or before the
  amount's date) and `current` (latest rate). Analytics converted views use
  the latest rate on or before the window end and disclose every rate.
  Conversions use exact rationals with half-away-from-zero rounding and
  report the rounding delta. No cross rates through a third currency yet.
- **Alternatives:** storing converted amounts on transactions (rewrites
  history when rates change); paid FX APIs (cost).
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-034 Report generation and user-scoped worker reads

- **Decision:** reports store a filter snapshot and are generated by the
  `reports.generate` job from the same analytics layer as the dashboard.
  Because the worker role bypasses RLS, the worker opens a second, small
  pool with the application role (`DATABASE_URL`) and reads report data as
  the report owner (`identity.With` + `WithUserReadTx`), exactly like the
  API. Without that pool the worker refuses to generate reports (fail
  closed). Files are private (`exports` area), downloaded through 5-minute
  signed links, and expire after `RETENTION_EXPORT_FILES` (7 days);
  `retention.cleanup` marks them expired and file cleanup removes the
  objects. Limits: 100 000 transaction rows; PDF up to 5 000 rows (larger:
  CSV/XLSX). PDF uses the standard Helvetica font (characters outside
  Latin-1 are replaced; ₹ becomes "Rs") until a Unicode font is embedded.
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-035 Group balances and the settlement lifecycle

- **Decision:** balances are recomputed on every read from expense payers
  and shares (all non-deleted expenses, including disputed ones, which stay
  counted until resolved, edited or deleted) plus **confirmed** settlements
  only. Payments reported by the payer (`user_reported_paid`) are shown as
  `pending_in`/`pending_out` and count once the payee confirms; a payee who
  records a receipt confirms it in the same step. Lifecycle: `proposed` →
  `mark_paid` (payer) → `user_reported_paid` → `confirm` (payee) →
  `confirmed`; either party disputes a reported or confirmed settlement
  (`disputed`, not counted; the payee's confirmation resolves it); either
  party or an admin voids with a mandatory reason; a correction voids the
  original (reason "Corrected") and links the new record through
  `corrects_settlement_id`. Partial amounts and overpayments are allowed
  (user-reported records). `verification` is always `user_reported`; no
  payment is ever initiated. Suggestions (`/settlement-suggestions`) are
  read-only: simplified (greedy, deterministic) when the group simplifies
  debts, otherwise pairwise original debts; `/balances` returns both.
  Former members keep their shares, appear by snapshot name and can be
  settled with; leaving requires a zero balance and deleting a group
  requires all balances settled.
- **Amendment (2026-11-05, removed members):** an admin may remove a member
  with an open balance. The removed member's records stay, so their
  balance stays in balances, both debt views, suggestions and reports
  (`member_status: removed`), and any member can record a settlement with
  them; because they can no longer confirm, a payment to them is confirmed
  by an admin on their behalf (`confirmed_by` the admin, still
  `user_reported`). Pairwise original debts round each proportional part
  with a controlled rounding (rows add up to shares, columns to what each
  payer paid), so the original and simplified views add up to the same
  totals as the net balances.
- **Reversibility:** medium (counting rule is a product decision).
  **Date:** 2026-11-04.

## ADR-036 Linked personal records for group activity

- **Decision:** a payer may record their payment of a group expense in one
  of their own accounts (`payer_account_id` on create, or
  `POST /groups/{id}/expenses/{expenseId}/my-record` later). The record is a
  `group_expense` transaction: the full paid amount moves through the
  ledger, `personal_share` is the payer's own share (ADR-023). Settlement
  parties may record theirs (`settlement` type; payer outflow once paid,
  payee inflow once confirmed). These records can only be changed through
  the group workflows. When another member edits or deletes the expense,
  or voids the settlement, the worker (`groups.sync_expense`,
  `groups.sync_settlement`) updates the record in place (reversing and
  re-posting ledger entries, version + 1, audit actor `system`, reason in
  the change set) or voids it, and notifies the owner; the transaction
  keeps its ID so attachments and reconciliation links survive. The caller's
  own record is voided inside the request; other members' records are
  invisible to the caller (RLS), which is why the worker does it. Other
  members never see anyone's linked record (`my_transaction_id` is the
  caller's only).
- **Reversibility:** medium. **Date:** 2026-11-04.

## ADR-037 Social discovery and minimal profiles

- **Decision:** RLS keeps other users' `users` rows invisible and hides
  profiles by visibility, so discovery uses narrow SECURITY DEFINER helpers
  that require an identity and honour blocks in both directions:
  `search_discoverable` (prefix search on usernames with LIKE wildcards
  escaped; opted-in, active users only), `discoverable_user_id` (exact
  username for friend requests and group invitations), `user_is_active`,
  `friend_request_allowed` (the addressee's everyone / friends of friends /
  nobody control) and `minimal_profile` (display name, username and avatar
  only — never bio, finance data or balances — for friends, pending
  requests, current or former co-members, join requesters seen by the
  group's admins, pending invitations, or opted-in users). The full profile
  row (bio) stays governed by `can_view_profile`. Blocks look like a missing
  user (404) to both sides; muting suppresses that person's notifications.
  Social endpoints use the `social` rate-limit policy (burst 15, ~30/min).
- **Amendment (2026-11-05, migration 000022):**
  - `search_discoverable` matches the exact username only
    (case-insensitive, a leading `@` ignored), never a prefix, for both
    `GET /users/search` and the users section of `GET /search`.
  - Discovery is opt-in: `profiles.discoverable_by_username` defaults to
    false for new accounts; existing settings are unchanged.
  - `blocked_user_profile` lets a blocker see the display name and username
    (only) of the people they blocked, for `GET /blocks`; everything else
    stays hidden both ways and the blocked person learns nothing.
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-038 Invitation tokens never appear in URLs

- **Decision:** group invitation link tokens are secrets (stored hashed,
  shown once), so clients send them in request bodies:
  `POST /group-invitations/preview` and `POST /group-invitations/accept`
  with `{token}`. Username invitations are addressed by ID
  (`/group-invitations/{invitationId}/accept|decline`). This deviates from
  the spec's suggested `/group-invitations/{token}/accept` path to keep
  tokens out of access logs and proxies; shareable links should carry the
  token in the URL fragment (`#token=…`), which browsers do not send to
  servers. `POST /groups/{id}/members` adds by username by creating an
  invitation (membership always needs the person's acceptance).
- **Amendment (2026-11-05, join approval and friends):**
  `require_join_approval` (default now false; migration 000023 sets
  existing groups to false because it was never enforced) applies to
  invitation links: accepting one creates a join request for the admins
  (202) instead of joining, and the request remembers its
  `invitation_id`. Username invitations name the person and always join
  directly. People are invited by username only when they opted into
  username discovery, or by `user_id` when they are the inviter's friend
  (discovery off or not); anyone else answers 404. The link preview shows
  the group (ID, name, type, member count), who created the link and
  whether approval is needed; a link between people who blocked each other
  is invalid (410).
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-039 Group activity notifications

- **Decision:** every group change appends to the append-only activity log
  and emits `group.activity`; the worker fans each event out by audience
  (all members, admins, the affected member, people involved in the
  expense, or the settlement's parties), never to the actor, honouring each
  member's level (`all`, `important` = settlements, disputes, role and
  membership changes, `none`). Removal reaches the removed member and
  invitations reach the invitee regardless of level. Titles name the group
  and people but never amounts or descriptions. Join requests from
  non-members are logged by the worker (the requester cannot write to the
  group), and a member's departure is logged before their membership ends.
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-040 Recurring shared bills

- **Decision:** household bills reuse the recurring engine: a
  `group_expense` rule with `group_id` stores the schedule and amount, and
  its `group_split` holds the split template (equal, exact, percentage or
  shares; itemized is refused because items change every time). Rules are
  managed only through `/groups/{id}/recurring-expenses` (creator or admins
  change, pause, resume, stop or skip; any member adds a due occurrence);
  the personal `/recurring-rules` and occurrence endpoints never return or
  act on them. With `auto_add`, the scheduler (`recurring.generate`, step
  2b through `recurring.Service.GroupPoster`) adds each due occurrence once,
  as the rule's creator, under a row lock (`skip locked`) with the
  occurrence → expense link recorded; missed runs are recovered. A domain
  failure (e.g. a participant left) is recorded once
  (`first_failed_at`), the creator is notified, and the occurrence becomes
  overdue for a member to fix and add. Without `payers` in the template,
  whoever adds the expense pays (the creator when added automatically).
  Group occurrences appear on members' calendars and are excluded from the
  creator's personal recurring commitments.
- **Reversibility:** medium. **Date:** 2026-11-04.

## ADR-041 Community content safety and spam controls

- **Decision:** community text is plain text, never HTML. `domain/textsafe`
  normalizes it (line endings; control, bidi-override, zero-width and soft
  hyphen characters removed; blank-line runs capped), enforces rune
  limits, refuses payment secrets (Luhn-valid card numbers; labelled CVV,
  PIN, OTP; assigned passwords) and accepts resource links only as https
  URLs with public DNS host names (no IP literals, localhost, `.local`,
  credentials, or non-ASCII hosts — punycode only). Clients must render
  community text escaped. Spam controls: the `social` rate-limit policy;
  20 posts / 300 comments per day (3 / 30 and no links for accounts younger
  than a day); duplicate post titles per community per day and identical
  comments within 10 minutes are refused; at most 3 links per text;
  3 communities and 10 challenges created per day; content from blocked
  users is hidden both ways. Verified-guidance labels are moderator-only.
- **Reversibility:** high (limits are constants). **Date:** 2026-11-04.

## ADR-042 Moderation model, sanctions and appeals

- **Decision:** reports (post, comment, profile, group, community) are
  deduplicated per reporter and target (20 per day). Post/comment reports
  go to the community's moderators; profile, group and community reports,
  and escalations, go to Montra staff (`platform_role` support/admin). Once
  three different people report published content it is hidden pending
  review (automatic action, author notified). Every decision is a
  `moderation_actions` row plus an audit event: hide/remove/restore,
  pin/lock, warn, timed restriction, ban/unban, dismiss, escalate. Only the
  owner (or staff) acts on moderators; nobody bans the owner; reasons are
  required for anything that affects a person and are shown to them, the
  moderator's identity is not. Account-wide sanctions are staff actions with
  no community (`montra.my_community_sanction`). Actions are reversible
  (record kept with `reversed_at`); the affected person may appeal within
  30 days once per action; another moderator or staff decides, and
  overturning reverses the action. Restoring content dismisses its reports.
  Moderators only ever act on community content and membership.
  Response-time targets and staffing remain owner decisions (ADR-024).
- **Reversibility:** medium. **Date:** 2026-11-04.

## ADR-043 Challenge privacy and leaderboards

- **Decision:** challenges measure days, streaks, milestone counts or a
  self-reported percentage — never money. Scopes: private, group,
  community (members join) and public (curated by staff only). Progress is
  private by default; `share_progress` lets other participants see it and
  `show_on_leaderboard` (which requires sharing) adds the person to the
  leaderboard, which ranks by percentage of the target and shows only name,
  percentage, current streak and completion. Check-in notes stay private.
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-044 Guard triggers behind permissive update policies

- **Decision:** several P8 update policies allow a user to update their own
  row (`with check (true)` or own-row checks). BEFORE UPDATE triggers
  (SECURITY DEFINER) now restrict what non-moderators/non-admins may
  change: community and group memberships (no self-promotion, no
  self-unbanning, no clearing restrictions, rejoining only with approval or
  a validated invitation), community posts and comments (only deleting
  one's own; no re-publishing, pinning, locking or verified labels) and
  invitations (only status/use progress; never the target group,
  community, invitee or token). The worker (no identity), moderators,
  admins and staff are governed by the policies. A wrong column reference
  in the original community membership insert policy was fixed in
  migration 000014. Tests: `tests/rls` TestCommunityAndGroupGuards.
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-045 AI integration design

- **Decision:** a small `llm.Provider` boundary with one implementation on
  the official Anthropic Go SDK (`anthropic-sdk-go/v2`, v2.5.0). Calls use
  the Messages API beta surface so every request carries the default
  server-side refusal fallback (`server-side-fallback-2026-07-01`,
  `fallbacks: "default"`); the answering model is recorded. Thinking is
  left at the model default (adaptive on Claude Opus 5.5) and depth is set
  with `output_config.effort` per feature (medium for questions, low for
  classification, receipts, statements and narratives). Final answers use
  structured outputs (strict object schemas with sorted required keys so
  request bytes and schema caches stay stable); grounding tools are strict,
  read-only functions over deterministic services executed as the caller;
  the tool loop is append-only (assistant turns replayed unchanged, all
  tool results in one user turn, at most 4 rounds). Conversations are
  replayed as quoted text, never as raw model turns, so no thinking blocks
  are carried across requests. The stable system prompt is cached; per-user
  data is in the user turn, with untrusted text fenced. Answers are
  verified: facts must match the named tool's output, significant numbers
  in prose must occur in tool output, and product/credit/tax advice or
  promises are removed; failures fall back to deterministic answers.
  `metadata.user_id` is an HMAC of the user ID. Usage (tokens, estimated
  cost from list prices, latency, outcome) is recorded without payloads.
  AI operations complete within the request (45 s timeout); there is no
  `/ai/jobs` endpoint — long-running AI work (receipts, PDF statements)
  is tracked on its own resource. Tests use a scripted fake model and an
  `httptest` fake of the API; no network call is made in tests.
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-046 Insight rules and thresholds

- **Decision:** insights are deterministic rules over the user's own
  history, recorded once per fingerprint and suppressible: unusual amount
  (≥ 3× the category median and above its 95th percentile, ≥ 8 prior
  transactions in 180 days), category spike (this month so far above the
  average of the previous 3 months, with 3 months of history), first
  purchase at a merchant ≥ 2× the median expense (≥ 10 prior expenses),
  possible duplicate (same account and amount within 2 days, same merchant
  or text), subscription price increase (recorded change), missing
  recurring payment (overdue occurrence), cash-flow change (early in the
  month: spending +25 % or income −20 % vs the previous 3 months) and
  subscription cost visibility (≥ 3 subscriptions, normalized monthly and
  yearly). Rules compare within one currency, net refunds out of spending,
  and never call anything fraud or act on it. Budget pace is covered by
  budget alerts. A daily job runs the rules and notifies up to three new
  notable insights per user.
- **Added (2026-11-05):**
  - **Unusual frequency:** at least 4 purchases at one merchant in 7 days,
    and at least 3× that merchant's weekly average over the previous 12
    weeks, with at least 6 prior purchases. Fires at most once per merchant
    per ISO week.
  - **Recurring amount change:** the latest payment of a fixed-amount
    recurring rule differs by 10 % or more from the median of up to 6
    earlier payments (at least 2). Subscriptions are excluded because they
    have their own price-change insight.
  - **Repeated budget overspend (savings):** spending above the limit in
    at least 2 of the last 3 closed periods. Spend is computed by the
    canonical budget calculation (`budgets.RecentOutcomes`). The insight
    shows average spend and overspend, two options with their trade-offs,
    and the assumption "past periods only".
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-047 Notification channel delivery, digests and unsubscribe

- **Context:** spec §4.17 and §20B.18 need in-app, web push, email and
  native push with preferences, digests, unsubscribe, durable delivery and
  no sensitive previews, using only free standards-based channels.
- **Decision:**
  - **Web Push** follows RFC 8291 (aes128gcm, a fresh ECDH key and salt
    per message) and RFC 8292 (ES256 VAPID JWT, 12 h expiry, `aud` = push
    service origin). TTL is 24 h; `Urgency` is `high` for high/critical
    notifications. Endpoints must be HTTPS on an allowlist of browser push
    services (FCM, Mozilla, Apple, Windows), so Montra never posts to an
    arbitrary URL (SSRF). Subscriptions are encrypted at rest. 404/410
    disable the endpoint (`endpoint_gone`); 429/5xx retry through the job;
    other 4xx count failures and disable the endpoint after 5.
  - **FCM** uses the HTTP v1 API with a service-account JWT bearer grant
    (cached access token, refreshed on 401). `UNREGISTERED` disables the
    token.
  - **Payloads** carry only the title, body, app path, notification ID and
    category. Emitters write titles and bodies as safe summaries without
    amounts, merchants or descriptions.
  - **Email digest:** optional categories wait for the digest when the
    user chose a daily/weekly digest (or the category digest is set) and
    the notification is not high/critical. An hourly scan sends at 08:00
    local time (weekly: Mondays), once per user-hour (dedupe key), listing
    titles only (15 shown).
  - **Unsubscribe:** optional emails carry a link whose HMAC-signed token
    (user, category, 60-day expiry) travels in the URL fragment, so it
    never reaches servers or logs. `POST /notifications/unsubscribe` needs
    no sign-in. Security/account categories cannot be turned off, and
    invalid or expired tokens get 410.
  - **Security alerts** (password and two-step changes) keep their
    dedicated email and also appear in the notification center as
    in-app-only notifications, so they are not emailed twice.
  - Channels without owner credentials report `skipped/not_configured`;
    in-app always works.
- **Consequences:** live delivery needs owner-provided SMTP, VAPID and
  Firebase credentials. Locally, channels are tested against local
  stand-ins (an `httptest` TLS push service that decrypts payloads as a
  browser would).
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-048 Integration framework mechanics

- **Context:** ADR-016 requires a provider-agnostic framework with no
  provider enabled. This records how it behaves.
- **Decision:**
  - **Adapters** implement `Info`, `AuthorizeURL`, `Exchange`, `Refresh`,
    `Revoke`, `Fetch` (cursor pages) and `VerifyWebhook`. An adapter is
    registered only with real credentials. Known providers without one
    are listed `unavailable` with the reason.
  - **Connect** needs explicit consent (purpose, scope, duration), recorded
    in `user_consents` (`integration`, scope `<provider>:<connection>`),
    and creates a pending connection bound to a one-time OAuth state. Only
    the state's hash is stored, it is valid for 30 minutes, and it is
    bound to the signed-in user. The callback claims the state atomically
    before the code exchange, so it is single-use even under replay or
    concurrency.
  - **Tokens** are sealed with the keyring (AES-GCM, AAD
    `integration:<connection>`) and never returned.
  - **Sync**
    - Runs as durable jobs, one at a time per connection, up to 20 pages
      per run with a stored cursor.
    - Items are keyed `<provider>:<connection>:<provider id>`, unique per
      account among live rows. Voided rows count as seen, so a
      transaction the user deleted is never re-created.
    - Pending→posted keeps the ledger as it is (pending already counts)
      and is audited with actor `integration`. Reversed items are voided,
      except linked transfers and items with refunds. Unseen reversals and
      currency mismatches are skipped.
    - Provider errors end a run as `partial` or `failed` with counts.
    - Connections are synced every 6 h. Lapsed consent stops syncing and
      notifies the owner once. Runs abandoned for more than 2 h are failed
      so they stop blocking.
  - **Webhooks**
    - `POST /webhooks/{provider}` (public, ≤ 256 KiB, rate limited).
      Signature and timestamp checks belong to the adapter;
      `VerifyHMAC` implements `t=<unix>,v1=<hex>` over `<t>.<body>` with
      a ±5 min window.
    - Events go into an inbox (encrypted payload, SHA-256), deduplicated
      on (provider, event ID). Invalid ones are quarantined and answered
      401.
    - The API role can insert into the inbox but not read it, and queues
      processing only through `montra.enqueue_webhook_event`, which
      accepts verified, waiting events only (the API role cannot queue
      jobs without a user).
    - The worker routes events by the stored provider connection
      reference. Events for revoked or unknown connections are `ignored`.
      Events still waiting after 5 minutes are re-queued.
  - **Disconnect** needs `confirm=true`. It revokes at the provider (best
    effort), deletes tokens and the cursor, revokes the consent and, with
    `delete_data=true`, voids the transactions the connection imported.
- **Consequences:** a real provider needs an adapter, credentials, legal
  and security review (ADR-016) and a webhook secret in the secret store.
  Until then every flow is exercised by a test-only sandbox adapter.
- **Reversibility:** high. **Date:** 2026-11-04.

## ADR-049 Development-only email verification bypass

- **Context:** local development has no real email. Verification emails
  land in the dev mailbox (`backend/.data/mail`), which slows down manual
  testing of sign-up and sign-in.
- **Decision:**
  - `AUTH_DEV_AUTO_VERIFY_EMAIL=true` marks a new account verified at
    sign-up (no email is sent) and verifies an existing unverified account
    at sign-in.
  - Each use records an `email_verified` security event with
    `method: development_bypass`, and the API logs a warning at start-up.
  - Configuration refuses the setting unless `APP_ENV=development`, and
    refuses `AUTH_REQUIRE_EMAIL_VERIFIED=false` outside development and
    test, so neither can reach staging or production.
  - Local setups enable it by default (`scripts/db/bootstrap.sh`
    template); `backend/.env.example` documents it as `false`.
- **Consequences:** sign-up responses are unchanged (still
  enumeration-safe). Verification flows stay covered by tests that run
  with the bypass off (`APP_ENV=test`).
- **Evidence:** `TestDevelopmentEmailVerificationBypass` and
  `TestEmailVerificationBypassIsDevelopmentOnly`.
- **Reversibility:** high. **Date:** 2026-11-05.

## ADR-050 Fair-use limits, storage allowance and operator dashboard

- **Context:** spec §17 requires every feature to be free, with
  transparent fair-use controls and an operator cost dashboard.
- **Decision:**
  - The same limits apply to everyone, with no tiers or upgrade paths.
    `GET /limits` shows them alongside the caller's usage.
  - Storage cost is bounded by a per-user allowance
    (`STORAGE_USER_QUOTA_BYTES`, default 2 GiB). It counts uploads in
    flight at their declared size; exceeding it returns
    `storage_quota_exceeded` with the used and allowed bytes.
  - Operators see aggregate usage through `GET /admin/usage`, for platform
    admins only. It runs as a SECURITY DEFINER function that returns
    counts only, never rows, identifiers or personal values.
  - Spend alerts live in `ops/prometheus/alerts.yml`.
- **Consequences:** the default allowance is an owner decision (OWNER may
  raise or remove it; `0` disables the cap).
- **Reversibility:** high. **Date:** 2026-11-05.

## ADR-051 Convert to transfer re-links the existing rows

- **Context:** when a person imports statements from two of their own
  accounts, a transfer between them arrives as an expense in one and an
  income in the other. Analytics then count it as spending and income
  (spec §20B.11, transfers and reconciliation). The fix must keep the
  ledger exact and the import links intact, and it must be reversible.
- **Options considered:**
  1. Void both rows and create a new transfer with fresh legs. Simple, but
     it writes reversing and new ledger entries, loses the rows' import
     links and fingerprints (a re-import would then match nothing and
     recreate them) and makes undo a second rewrite.
  2. Re-link the two existing rows as the legs of a new `transfers` row.
- **Decision:** option 2.
  - `POST /transactions/transfers/convert` (with `Idempotency-Key`,
    `from_version` and `to_version`) inserts a `transfers` row (same
    currency, same amount, no fee, no rate) and updates the two rows in
    place: `type = 'transfer'`, `transfer_id`, category cleared (transfers
    are uncategorized), version + 1. Ids, accounts, amounts, dates,
    statuses, ledger entries, `import_row_id`, `external_id` and
    `source_fingerprint` stay, so both balances are unchanged to the
    minor unit and re-importing either statement still recognizes the
    rows (fingerprints are per account).
  - `transfer_conversions` records each leg's previous type and category.
    `POST /transactions/transfers/{id}/undo-conversion` restores them
    (following a category merge; none if the category was deleted, noted
    in the audit) and marks the transfer `unconverted`. The transfers row
    is kept as history because the API role cannot delete transfers. Undo
    keeps later edits to description, notes, merchant and tags, and is
    idempotent. A deleted (voided) transfer must be restored first.
  - Pairing rules live in `domain/transfer` (`convert.go`): one expense
    (outflow) and one income (inflow) on two different accounts, same
    currency, same amount, at most 3 days apart for suggestions and 7 for
    a pair picked by hand. Neither may be voided, pending or a draft,
    already a transfer leg or fee, group-linked, refunded, a subscription
    payment, a goal contribution or recurring-generated, or in an archived
    or closed account. Cross-currency pairs are not offered: a transfer
    between currencies needs a rate the two rows do not carry.
  - Suggestions are explainable (`reason_codes`, confidence 0–1), ordered
    best first, and assigned greedily so each transaction appears in at
    most one suggestion. Dismissals are durable
    (`transfer_pair_dismissals`).
  - Both legs get `converted_to_transfer` and `conversion_undone` audit
    events; the transfer gets `converted` and `conversion_undone` in
    `audit_events`. Each leg emits `transaction.updated`, so analytics
    rollups, budget evaluation and the other ledger followers recompute.
    The search document (description, notes, merchant) is unchanged and
    search reads the type live.
- **Consequences:** a conversion moves no money and initiates no payment.
  Coded errors: `transfer_pair_ineligible` (`params.reason`,
  `params.side`), `transfer_pair_currency_mismatch`,
  `transfer_pair_amount_mismatch`, `same_account`, `VERSION_CONFLICT`,
  `transfer_not_converted`, `transfer_voided`, `transfer_unconverted`.
- **Evidence:** `backend/internal/domain/transfer/convert_test.go`,
  `backend/tests/api/transfer_conversion_test.go`,
  `backend/tests/rls/transfer_conversion_test.go`; migration
  `20261117000040_transfer_conversion.sql`.
- **Reversibility:** high (per conversion, by undo). **Date:** 2026-11-17.

## ADR-052 Lend & Borrow: a lending_transfer type and IOUs derived on read

- **Context:** Lend & Borrow (docs/PENDING_FEATURE.md §2) records money lent
  and borrowed between two people. Money given out of an account, received
  into one, or repaid must change account balances exactly, but it is
  neither spending nor income: lending ₹10,000 is a receivable, not an
  expense. The figures every screen shows (remaining amount with optional
  interest, totals per currency, net worth) must agree with each other and
  with both people's view of a shared record.
- **Options considered:**
  1. Reuse `transfer` legs. Transfers need two of the user's own accounts
     (`transfers` row, `from`/`to` account); a loan has one account and
     another person, and transfers are owned by the transfer workflow.
  2. Reuse `expense`/`income` with a flag. Every analytics, budget,
     insight, report and rollup query that whitelists `expense` or
     `income` would need a new exclusion; one missed query counts loans as
     spending.
  3. A new transaction type `lending_transfer`, either direction, linked
     from the IOU side.
- **Decision:** option 3.
  - `transactions.type` gains `lending_transfer` (direction free, like a
    transfer leg). Classification (`domain/ledger.Classify`) excludes it,
    and so does analytics' counted-row filter. Every income and spending
    query in analytics, budgets, insights, reports and the rollups selects
    explicit types (`income`; `expense`, `group_expense`, `refund`,
    `reimbursement`), so the new type is excluded everywhere by
    construction and `analytics_daily` (rollups) equals the live queries.
    It is metadata-only in transaction edits (the amount belongs to the
    IOU) and can be voided like any transaction: the IOU stays and warns
    (`linked_transaction_voided`).
  - Each person links their own transactions: `ious.lender_transaction_id`
    / `borrower_transaction_id` and the same on `iou_repayments`; the API
    shows a person only their own link.
  - The remaining amount is never stored. `domain/iou.Compute` replays the
    principal, the confirmed repayments and the forgiven amounts in date
    order: simple interest (basis points a year, on the remaining
    principal, actual/365) accrues exactly as a rational number, is
    rounded half away from zero when used, and each repayment or
    forgiveness goes to interest first, then principal. The record closes
    (settled or forgiven) on the day nothing remains and interest stops.
    So remaining = principal + rounded accrued interest − repayments −
    forgiven holds at every point of the timeline, for both people.
  - Shared records are one row visible to both parties (RLS); terms change
    only through accepted proposals; notes are a separate author-only
    table. A group balance moved to an IOU is a confirmed group settlement
    with `converted_iou_id`, so group balances need no new rule.
  - Net worth adds "Owed to me" (asset) and "I owe" (liability) per
    currency beside tracked balances in `/analytics/accounts`, labelled
    "recorded, not guaranteed", without changing tracked net worth.
  - An existing transaction can stand for a person's side instead of a
    new lending transfer (for example a bank transfer already imported
    from a statement, which a new transfer would duplicate). It must be
    that person's posted expense (money out) or income (money in) of
    exactly the amount, eligible like a transfer-conversion leg (not part
    of a transfer, a group record, refunded, a subscription, goal or
    recurring payment, an active account), and no other feature may use it
    (a loan EMI or loan event, a reimbursable expense, claim item or claim
    payment, a kitty link, an investment flow, a gift, an owned item's
    purchase, cover, service or sale, a cash envelope: `linked_elsewhere`),
    since re-typing it would silently change that feature's figures. It is
    re-typed in place to `lending_transfer` and uncategorized (history
    action `linked_to_loan`), so it keeps its ledger entries and balance and
    leaves income, spending, budgets and the rollups exactly like a
    lending transfer Montra records. A transaction that is already a
    lending transfer is refused (`transaction_already_linked`), and
    unique indexes on the four link columns keep one transaction to one
    loan or repayment side.
  - A declined loan never counts as owed. If its creator recorded a
    lending transfer while it waited, Montra does not void the creator's
    transaction on the other person's answer: the creator is warned
    (`declined_transfer_open`) and voids it (the money never moved; the
    balance goes back) or keeps it (it moved; it stays a lending transfer,
    `ious.declined_transfer_kept_at`). Either way net worth shows the
    account exactly as it is, with no receivable beside it.
  - A group-balance move becomes a settlement only on confirmation, so a
    move still waiting for someone who deletes their account is declined
    (`conversion_cancelled`), never opened: the group balance keeps the
    debt and Lend & Borrow does not count it a second time.
- **Consequences:** clients label `lending_transfer`; reports list it as a
  transaction but never in income or spending totals. Forgiven amounts are
  recorded as gifts given (`iou_forgivenesses.gift_record_id` waits for
  the Gift Register); `item_loans.owned_item_id` waits for Things I Own.
- **Evidence:** `backend/internal/domain/iou/iou_test.go`,
  `backend/internal/domain/ledger/ledger_test.go`,
  `backend/tests/api/lend_borrow_test.go` (income and spending unchanged
  live and in the rollups; remaining invariant at every step),
  `backend/tests/api/lend_borrow_fixes_test.go` (linked existing
  transactions: balance unchanged, out of income, spending, budgets and
  the rollups, never linked twice; declined-loan transfers voided or
  kept; deletion during a group move; exact remaining after every step),
  `backend/tests/rls/lend_borrow_test.go`; migrations
  `20261118000043_lend_borrow.sql`, `20261118000052_lend_borrow_fixes.sql`.
- **Reversibility:** medium (the type is in stored rows). **Date:** 2026-11-17.

## ADR-055 Kitty: "paid by kitty" sits beside the group ledger, not in it

- **Context:** Kitty — Group Pool (docs/PENDING_FEATURE.md §1) lets a group
  put money into a pool held by one member and pay group expenses from it.
  A group expense has always had people as payers, and group balances
  ("who owes whom", simplified debts, Lend & Borrow conversions) are
  derived from payers, shares and confirmed settlements. A kitty-paid
  expense must change the kitty's cash on hand and each member's kitty
  position exactly, must never move group balances on its own (the pool,
  not a person, paid), and a member must still be able to turn an open
  kitty position into an ordinary group debt and from there into an IOU.
  The holder's personal records must never show kitty money as income or
  spending.
- **Options considered:**
  1. Record the holder as the payer. Group balances would say every member
     owes the holder their share, double counting the money they already
     put in, and contributions would have to be group settlements.
  2. A pseudo-member "kitty" in `group_members`. Every balance, report,
     suggestion and leave rule would see a person who isn't one, and the
     users foreign keys would need a fake user.
  3. Mark the expense as kitty-paid and keep the kitty's own ledger beside
     the group ledger, joined only where a member explicitly moves a
     position into group balances.
- **Decision:** option 3.
  - `group_expenses.payer_kitty_id` marks a kitty-paid expense. It has no
    `group_expense_payers` rows; its shares stay in `group_expense_shares`
    (the split works exactly like any group expense) and are re-allocated
    exactly into the kitty currency in `kitty_expense_shares`
    (`kitty_expenses` holds the kitty amount and the holder's advance).
    Group balances, `my_net` and the pairwise and simplified debts leave
    kitty-paid expenses out (`payer_kitty_id is null`). Who paid cannot
    change between a kitty and people on edit (`kitty_payer_fixed`).
  - Groups never import the kitty package: `groups.KittyHooks` (wired in
    `internal/app/kitty_wiring.go`) validates a kitty-paid expense against
    cash on hand (`kitty_insufficient_funds`, or the holder's advance),
    and guards leaving (`hand_over_first`, `kitty_position_open`) and
    archiving (`kitty_active`).
  - The kitty ledger is derived on read from confirmed contributions,
    kitty expense shares and advances, and `kitty_entries`
    (discrepancies, confirmed refunds and top-ups, waivers, moved
    positions, carry-over). Every entry keeps `cash_delta =
    position_delta + advance_delta` (a check constraint), so Σ positions +
    Σ advances = cash on hand holds by construction; `domain/kitty` and the
    API cross-check it against the breakdown (confirmed contributions −
    expenses + advances − refunds + top-ups ± discrepancies ± carry).
  - A moved position is a row in `kitty_position_moves` (signed, group
    currency only): group balances read it as a confirmed payment between
    the member and the holder, reported separately as `kitty_moved`, so
    "who owes whom", simplified debts and the Lend & Borrow conversion
    (a confirmed settlement with `converted_iou_id`) work unchanged. The
    matching kitty entries take it out of the member's position and give
    it to the holder, who keeps the cash.
  - The close plan (`domain/kitty.MakePlan`) turns each net (position +
    advances) into an entitlement by the rule (by usage; equally or by
    contribution after advances are paid back; donate/treat; roll over),
    truncating toward zero with the remainder on the holder, so Σ settle
    = 0 exactly and the result does not depend on member order. The plan
    is frozen when closing starts; its transfers are `kitty_settlements`
    with the settlement statuses.
  - Personal records: a contribution or close transfer a person records in
    their account is a new transaction type `kitty_transfer` (either
    direction, excluded from income and spending like `lending_transfer`,
    ADR-052), linked through owner-only `kitty_transaction_links`. A holder
    may record a kitty expense they paid as an ordinary `group_expense`
    with `personal_share_minor` = their share (ADR-023), so only their own
    share is their spending. Members' shares of kitty expenses appear in
    the kitty and group views, as non-payers' shares always have.
- **Consequences:** clients label `kitty_transfer`, show `paid_by_kitty`
  and `kitty_moved`, and treat an expense with no payers but a kitty as
  kitty-paid. A kitty in another currency cannot move positions into group
  balances (`kitty_move_currency`) or donate (the treat is a group-currency
  expense); its expenses are entered with the kitty currency as the
  original currency and a disclosed rate. *(Both limits were lifted by
  ADR-056: moves and treats convert at a rate the person confirms.)*
- **Evidence:** `backend/internal/domain/kitty/kitty_test.go` (every rule,
  remainder determinism, randomized zero-sum), `backend/tests/api/kitty_test.go`
  (cash identity on every read, group balances unchanged by kitty
  expenses, position → group balances → IOU, income and spending
  unchanged live and in the rollups), `backend/tests/rls/kitty_test.go`;
  migration `20261118000045_kitty.sql`.
- **Reversibility:** medium (the marker and type are in stored rows).
  **Date:** 2026-11-17.


## ADR-054 Money Map: a derived key purpose, contact access only through narrow functions

- **Context:** Money Map & Trusted Contact (docs/PENDING_FEATURE.md §8,
  docs/FEATURES.md §3.40) holds the most sensitive text in Montra: where a
  person's accounts, policies, lockers and papers are, who to call, and a
  letter. It must never hold secrets (passwords, PINs, OTPs, CVVs,
  net-banking IDs, full account, card or policy numbers, Aadhaar, PAN),
  must be encrypted at rest under its own key purpose, must never reach
  logs or staff, and must reach 1–3 trusted contacts (other users) only
  after a release the person controls. Before release a contact must not
  even be able to tell whether the map has entries. Release must never
  happen while the person is active, and any sign-in must cancel it.
- **Options considered:**
  1. A new environment key (like `SOCIAL_CONTACT_HASH_KEY`). One more
     secret to provision and rotate, and a failure mode when it is
     missing.
  2. Reuse `DATA_ENCRYPTION_KEYS` directly with a distinguishing AAD. A
     single key would then open integration tokens and map content alike.
  3. Derive a purpose keyring from `DATA_ENCRYPTION_KEYS` with HKDF
     (`crypto.Keyring.Derive("money_map")`): same key IDs and rotation,
     different keys; the row kind and ID are the associated data.
  For contact access: (a) RLS policies giving contacts select on the
  contact row and snapshot; (b) the worker role in the API; (c) narrow
  SECURITY DEFINER functions that check the caller and return or change
  only the caller's own row.
- **Decision:** option 3 and (c).
  - Entries (everything typed, as one JSON object), the letter, request
    notes and snapshots are AES-256-GCM under the derived keyring with
    AAD `money_map:<kind>:<row id>`; only the section, the link to a live
    record (`source_type`, `source_id`) and state columns are clear.
    Idempotency records keep a keyed fingerprint
    (`crypto.Keyring.Fingerprint`) and the new row's ID only, never the
    request; audit changes carry names of what changed, never values.
  - Text is checked by `domain/moneymap.Secret` (textsafe card numbers and
    labelled secrets, the new `textsafe.Aadhaar` with its Verhoeff check
    and `textsafe.PAN`, labelled account, policy and customer numbers,
    net-banking login IDs, and any run of 9+ digits — Indian account
    numbers have 9 to 18 — except a +-prefixed phone number, dates and
    amounts grouped with commas or dots); references keep 4 characters
    (`masked_only`). The People phone field alone also takes exactly 10
    digits (or a 6–8 digit local number); 9 or 11+ digits without a + answer
    `invalid_phone` (an SBI account number has 11).
  - Contacts have no table access at all. `money_map_contact_rows`,
    `_contact_lock`, `_contact_respond`, `_contact_request`,
    `_contact_begin_waiting`, `_snapshot_read` and `_snapshot_log` check
    `montra.current_user_id()` and touch only the caller's contact row,
    request and copy; the waiting period (the owner's setting) is applied
    inside the function. Nothing a contact can read is derived from map
    content.
  - The state machine lives in `domain/moneymap.Advance` (one step per
    scan; a late scan never sends several check-ins). Activity is the
    latest sign-in, session use (`user_sessions.last_seen_at`), check-in
    answer or first save of the rules; activity after the cycle started
    cancels it, an auth sign-in hook cancels it at once, and no release
    happens with a session used in the last 24 hours. The release re-reads
    the live records as the owner (RLS app role) and commits only if the
    state machine still says release.
  - On account deletion a released map's release copies stay for their
    contacts for 90 days (`purge_after`, purged by `money_map.purge`);
    everything else, including copies shared now, is deleted.
- **Consequences:** no new secret to provision; rotating the data keys
  rotates the map keys. A contact's view is identical for an empty and a
  full map (tested by comparing bodies). The owner's own export decrypts
  the map (it is their data); copies are never in anyone's export.
  Downloads already made cannot be recalled, and the screens say so before
  release. Tests: `backend/tests/api/money_map_test.go`,
  `backend/tests/rls/money_map_test.go`, `internal/domain/moneymap`;
  migration `20261118000049_money_map.sql`.
- **Reversibility:** low for the key derivation (ciphertext depends on it);
  medium for the rest. **Date:** 2026-11-17.
- **Amendment (2026-11-18, audit fixes):**
  - *Copies are masked, not only input.* Records pulled from Montra
    (account names and institution labels, bill, subscription, rule and
    item names, IOU names) are not secret-checked where they are saved, so
    every preview, snapshot and PDF runs `domain/moneymap.Mask` over all
    its text: numbers keep their last 4 (`SBI 30012345678901` → `SBI
    ••••8901`), passwords, PINs, OTPs, CVVs and login IDs go whole, and
    anything still matching becomes `••••`. Stored snapshots are masked
    again when read (copies taken before a rule was tightened). The
    document carries `masked` (and per section) so the owner's preview
    says so; the owner's own screens show their records unmasked. We chose
    masking over refusing to pull such a record because the record is
    legitimate Montra data and the contact still needs to know the account
    exists.
  - *"Two contacts must both ask" falls back to any one.* Contacts can
    leave without the owner (decline, account deletion, a block), so
    blocking only the owner's removal could not prevent a map stuck in
    `contact_may_request`. Whenever fewer than two invited or accepted,
    unblocked contacts remain, `request_mode` switches to `any_one`, the
    change is audited (`request_mode_changed`) and the owner is told
    ("Who can ask for your Money Map changed.", `money_map_mode_changed`).
    Removal re-checks inline; a decline emits `money_map.contacts_changed`
    (job `money_map.recheck`); the hourly scan re-checks as a safety net.
    When the owner is not active and a contact already asked in this
    cycle, that request starts the waiting period, as under any one. The
    owner keeps every other protection (inactivity, three check-ins, the
    waiting period with deny) and can name a second contact and switch
    back.
  - *Jobs scale.* The scan reads maps in batches with a keyset cursor
    (owner ID) until all are done; review reminders select due,
    not-yet-reminded maps in SQL and mark them in the same statement, batch
    after batch, so reminded maps never fill a batch. `NextReview` clamps
    month ends exactly like Postgres `+ interval '6 months'` in UTC.
  - *Export as a contact:* the requests you made (with your own note) and
    your views and downloads; never the owner's content.
- **Amendment (2026-11-19, security review):**
  - *Nothing hides a number from the secret check.* `domain/moneymap.Secret`
    and `Mask` fold the text first: digits of any script (Devanagari ०-९,
    fullwidth, Bengali, Arabic-Indic …) become ASCII digits, every kind of
    space (no-break, thin, figure) a plain space and every dash a hyphen,
    invisible formatting characters and combining marks on digits are
    dropped. A run of 9+ digits joined by spaces, hyphens or underscores
    is a number; joined by commas, dots or slashes it is an amount only
    when grouped like one (`5,00,000`, `1,000,000.50`, `12.345.678,90`, a
    range `50,000-60,000`) and below one lakh crore (13 digits), so
    `3001.2345.6789`, `3001/2345/6789` and `4111,1111,1111,1111` are
    refused. Hindi labels count like English ones (पिन / ओटीपी / सीवीवी
    with digits, पासवर्ड, नेट बैंकिंग / लॉगिन आईडी, खाता / पॉलिसी /
    कार्ड / ग्राहक संख्या with 8+ digits). Masked copies are folded text.
    Tax Saver's free text uses the same check and is stricter with it.
  - *No release within 24 hours of any owner activity.* The guard in
    `Advance` now uses the latest sign-in, check-in answer or rules save as
    well as session use, not only `user_sessions.last_seen_at`.
  - *The narrow functions enforce the rules themselves* (migration
    `20261119000074_money_map_review_fixes.sql`): `money_map_contact_rows`
    returns a contact-safe state (only `contact_may_request` and
    `waiting_period`; `check_in_pending`, `released` and everything for an
    invited contact read `active_owner`, and the cycle reads 0 unless
    accepted), so a contact cannot learn that check-ins are under way;
    `_contact_request` refuses within 30 days of a denial;
    `_contact_begin_waiting` needs the caller's own pending request in the
    cycle and rules that are on; `_contact_respond` refuses across a
    block; `_snapshot_read` opens a copy only through its own accepted
    contact row (same owner and contact) or, without one, only after the
    owner's account deletion (`purge_after`); `_snapshot_log` logs exactly
    what `_snapshot_read` returns. The API role's snapshot policies allow a
    manual copy only for one of the owner's accepted contacts and keep a
    live copy bound to that contact.
  - *Rotation, AAD and indistinguishability are tested end to end*: a
    second server with `DATA_ENCRYPTION_KEYS=t2:…,t1:…` opens old content
    and writes new content under `t2`; a server without `t1` cannot open
    it; ciphertext swapped between two rows (entries of one owner, entries
    of two owners, two letters, an entry put in a letter) never decrypts;
    two contacts of an empty and a full map get identical statuses, codes
    and bodies on every contact-facing endpoint at every state
    (`backend/tests/api/money_map_review_test.go`,
    `TestMoneyMapNarrowFunctionsDoNotOverReturn`, `TestKeyringDeriveRotation`).
  - *Deliberate:* stopping a share now and revoking a release need no
    re-authentication (they only remove access, and must work at once).
    An idempotent retry that spans a key rotation answers 409
    `IDEMPOTENCY_CONFLICT` (the fingerprint is keyed with the primary key)
    rather than replaying; it never creates a duplicate. A `+`-prefixed
    run of up to 15 digits in free text is read as a phone number.
- **Amendment (2026-11-20, Wave 3 integrations):** records owned by other
  features reach Money Map only through `moneymap.Sources` hooks set in
  `internal/app` (the packages never import each other, enforced by
  depguard), are included automatically (never pulled as entries), stay
  live until release, are copied into snapshots and are masked in every
  copy like any pulled record. `OpenLoans` (Loans & EMI Planner, ADR-059)
  fills "Loans and liabilities" (`kind` `loan`); `OpenHoldings`
  (Investments & Net Worth, ADR-062; W3 §9) fills "Investments" (`kind`
  `holding`) with each active holding's type, label, institution label,
  the latest value with its date and stale flag or the net invested amount
  "at cost", and an FD's, RD's or PPF's maturity date. Neither hook reads a
  loan reference, `ref_last4`, notes, a linked account or any account or
  folio number; holdings have no nominee field, so none is sent. Archived
  and ended holdings drop out (`backend/tests/api/investments_money_map_test.go`
  `TestHoldingsInMoneyMapInvestments`; `backend/internal/moneymap`
  `TestMoneyMapPDFHoldings`).


## ADR-056 Kitty: a closing kitty always finishes

- **Context:** an audit of Kitty (docs/PENDING_FEATURE.md §1) found ways a
  kitty in `closing` could stay there forever: only the payee confirms or
  waives a settlement, and account deletion never touched
  `kitty_settlements`, so a settlement whose payee deleted their account
  could not finish; holder replacement (ADR-055 wave-2 fix) needed an open
  kitty; a donate/treat close waited for every member's approval with no
  way to say no or change the rule; and "move position" answered 409 while
  closing although the spec (§1.6 F6) says moving lets the kitty close.
  Separately, a handover difference used the kitty's unexplained rule
  instead of the spec's "attributed to the outgoing holder", and a kitty in
  another currency could neither move positions nor donate (§1.8 supports
  foreign trips).
- **Options considered (deleted counterparty):**
  1. A group admin waives or cancels a settlement whose counterparty is a
     deleted member. Needs someone to notice and act; until then the kitty
     stays closing, and an admin deciding for two other people invites
     disputes.
  2. Montra resolves it automatically by a fixed rule, at deletion and
     whenever a settlement is created with a deleted payee.
- **Decision:** option 2, with these rules.
  - Only the payee (the person who confirms) can block a settlement. When
    the payee deleted their account, Montra resolves it: a payment the
    payer already reported (`user_reported_paid`) is **confirmed** (the
    only person who could dispute it is gone), anything else (`proposed`,
    `disputed`) is **waived**, exactly as that person waiving it would (the
    claim moves to the holder's side; cash does not move).
    `kitty_settlements.resolution = 'counterparty_deleted'` marks it; the
    history gets `settlement_resolved`, the audit log a system
    `resolved_counterparty_deleted`, and the other party a safe notice
    ("A settle-up in {kitty} was resolved."). It runs as an account
    deletion step (`privacy.Service.DeletionSteps`, after group memberships
    end) and inside `finish` (settlements created later, for example after
    a treat is approved). A deleted *payer* changes nothing: the payee
    still here confirms what they received or waives it.
  - A settlement belongs to the two people it was made for. A holder
    replacement never re-points it; its holder side (a refund's payer, a
    top-up's payee) stays the holder at the time, and waivers and moves
    use that side. Such a settlement cannot become a group balance with a
    deleted holder (`kitty_counterparty_deleted`).
  - Holder replacement is allowed while closing. Before settlements exist
    (a treat waiting, or rule selection) it works as when open: the new
    holder receives nothing, the cash on hand is a discrepancy the deleted
    holder absorbs, and a waiting treat goes back to rule selection (the
    cash it would spend went with the deleted holder). That happens as
    soon as the holder's account is deleted (an account deletion step;
    history `treat_cancelled`, admins asked to choose a rule), so nobody
    records a treat nobody holds the money for, and a treat cannot be
    chosen again until the holder is replaced (422
    `kitty_holder_deleted`). Once settlements exist, nothing is expected:
    what is left of the cash is the deleted holder's own share and the
    refunds they still owe, which stay theirs.
  - Donate/treat: each frozen plan is a **close round**
    (`kitties.close_round`); `kitty_close_approvals` keeps every answer of
    every round (`decision` approved/declined, still append-only). Any
    member may decline: the plan goes back to rule selection
    (`close_awaiting_rule`; the kitty stays `closing`, so nothing new is
    spent), members are told the treat was declined and the holder and
    admins are asked to choose a rule. The holder or an admin may choose
    another rule while a treat waits (`can_change_close_rule`). If the last
    member who had not answered leaves, anyone may record the approved
    treat.
  - Move position while closing: before settlements exist, the whole
    position moves as when open; once they exist, the member's open
    settlements move (`moved_to_group`) and the kitty may close. Not while a
    treat waits for answers (`kitty_treat_pending`): the frozen treat
    shares would no longer match.
  - Handover differences are attributed to the outgoing holder, who
    absorbs them (spec §1.6 G3), whatever the kitty's unexplained rule
    (which still governs cash counts).
  - Foreign currency (§1.8): a move into group balances and a donate/treat
    from a kitty in another currency convert at a rate the person
    confirms (`fx_rate`, source manual, 422 `kitty_fx_rate_required`
    without it; clients prefill Montra's rate from `GET /fx/convert`). The
    move keeps the kitty amount and the rate (`kitty_position_moves.
    original_*`, `fx_rate*`) and group balances read the converted amount;
    the treat's rate is shown to every member before they approve
    (`treat_fx`) and the treat is a group expense in the group currency
    with the kitty amount as its original amount, its kitty shares taken
    from the frozen plan exactly.
  - A repeating kitty closed by hand with roll-over rolls into its next
    period, which starts collecting at once.
  - **Roll-over keeps two limits**, each with its own reason code. Roll
    over moves no money: the leftover stays physically where it is. So the
    target must have the **same holder** (`kitty_rollover_holder`: the
    leftover would otherwise be counted as held by someone who never got
    it; hand a kitty over first, or return the leftover) and the **same
    currency** (`kitty_rollover_currency`: the leftover is cash in this
    kitty's currency, and a kitty never holds two currencies; converting it
    on paper would count money in a currency it is not held in; return it
    instead).
- **Consequences:** every closing kitty can finish without the people who
  left: there is always someone still here who can act, or nothing left to
  do. The low-balance alert is direct and high priority (it reaches the
  holder and admins at any group notification level), and editing or
  deleting a kitty expense notifies every kitty member at their own level
  (group activity `audInvolved` includes the kitty's members). Clients
  show the decline, the rule choice while closing, the rate step for moves
  and treats, and resolved settlements. `kitty_move_currency` is no longer
  returned.
- **Evidence:** `backend/tests/api/kitty_fixes_test.go` (decline and rule
  change, move while closing, foreign move and treat, roll-over limits,
  manual period roll-over, low balance at "important" and "none", expense
  edit/delete notices, decline holding, start spending, late member, void,
  count reasons, deleted counterparties, replacement while closing),
  `backend/tests/api/kitty_test.go` (handover discrepancy attributed to the
  outgoing holder); migration `20261118000051_kitty_fixes.sql`.
- **Reversibility:** medium (resolutions and close rounds are stored).
  **Date:** 2026-11-18.

## ADR-057 Gift Register: season alerts are budget alerts, gifts are voided, co-editors are invited

- **Context:** an audit of the Shagun & Gift Register (docs/PENDING_FEATURE.md
  §3) found three structural gaps. Season budget alerts (§3.4 D: "alerts
  at 80 % and 100 % using the existing budget-alert behaviour") lived in a
  separate `gift_season_alerts` table with its own evaluator, so they never
  appeared in `GET /budget-alerts` or the dashboard alerts card and could
  not be snoozed or dismissed. Deleting a gift removed it, against §0
  "History is kept: records are archived or voided, not deleted". And
  `PUT /gift-register/co-editor` gave a friend access at once (§3.4 E says
  "Invite one friend"), while leaving was applied later by a worker job.
- **Options considered (alerts):**
  1. Keep `gift_season_alerts` and merge it into the alert list and the
     dashboard in the API (a union in `ListAlerts`), with separate snooze
     and dismiss endpoints. Two stores and two status models for one
     concept.
  2. **Chosen:** make `budget_alerts` the one store. `budget_id` becomes
     nullable; a row points at a budget or at a gift season
     (`gift_season_id`, plus the season budget's `currency`; check
     `budget_alerts_source` keeps exactly one), with its own dedupe index
     (season, person, currency, level). The worker writes one row per
     person who can open the register (owner and co-editor), so status,
     snooze, dismiss, the alert list and the dashboard card work unchanged
     per person. Existing `gift_season_alerts` rows were moved over
     (owner and current co-editor) and the table was dropped.
- **Season semantics kept:** only the owner and the co-editor see season
  alerts. Besides each row being the person's own (owner-scoped RLS), the
  restrictive policy `app_gift_season_access` hides a season alert from
  anyone who can no longer open the register, so a removed co-editor stops
  seeing theirs at once; the next evaluation deletes those rows. Push
  notifications stay owner-only (§3.8 "Only for the person themselves"),
  and a snoozed season stays quiet like a snoozed budget. Levels no longer
  reached are still cleared so they can be raised again. `AlertDTO` gained
  `source` (`budget` | `gift_season`), `gift_season_id` and `currency`;
  `budget_id` is now optional and `budget_name` carries the season's name.
- **Void:** gifts get `voided_at`, `voided_by` and an optional
  `void_reason`. `POST /gift-register/gifts/{id}/void` and `…/restore`;
  `DELETE` now voids too (like `DELETE /transactions/{id}`). A voided gift
  stays in every list, marked voided, but every total, the reciprocity,
  suggestions, season use, envelope totals, the planned-amount rule and
  the calendar's "paid" leave it out. Envelope numbers are unique among
  gifts that count (`gifts_event_envelope_live_key`), so a mistaken entry
  frees its number; restoring checks the number and the linked transaction
  again. A card or event with only voided gifts keeps them (no delete).
  The fair-use cap still counts stored gifts, voided ones included.
- **Invitations:** `gift_register_invitations` (one pending per register,
  history kept). Access still comes only from
  `gift_registers.co_editor_user_id`; the invitee can set it only through
  `montra.accept_gift_register_invitation` (SECURITY DEFINER: pending,
  still friends, not blocked, no co-editor yet), and leaving goes through
  `montra.leave_gift_register` in the request itself. The 000046 guard
  trigger now allows exactly those two changes (the co-editor clearing
  themselves; an invitee with a pending invitation becoming co-editor of a
  register without one). Co-editors added before 000053 stay; leave
  requests still queued for the old worker job were applied by the
  migration.
- **Consequences:** clients render season alerts in the Budgets alert list
  and the dashboard alerts card (opening `/gifts/seasons/{id}`) and show
  each alert's status on the season page; both clients edit, void and
  restore gifts and have an invitations inbox (`/gifts/invitations`).
  Anything reading `budget_alerts.budget_id` must allow null.
- **Evidence:** `backend/tests/api/gift_register_test.go`
  (`TestGiftRegisterSeasonBudgetAlerts`: alert list, dashboard, per-person
  snooze and dismiss, clearing, removed co-editor),
  `backend/tests/api/gift_register_fixes_test.go` (invitation flow, void
  and restore, link transaction and rule override, fair-use caps and photo
  location), `backend/tests/rls/gift_register_test.go`
  (`TestGiftRegisterInvitationsAndLeave`); migration
  `20261118000053_gift_register_fixes.sql`.
- **Reversibility:** medium (season alerts can be moved back by
  `gift_season_id`; voids are reversible per gift). **Date:** 2026-11-18.

## ADR-058 Automation Rules run inside the transaction that creates a transaction

- **Context:** Automation Rules (docs/WAVE3_FEATURES.md §5) generalize
  category rules into "when a transaction looks like this, do that": set
  the category or merchant, add or remove tags, append a note, mark it
  reimbursable, assign a Cash Drawer envelope, propose a group split,
  notify, stop processing. They must run on every new transaction from
  whichever source the person picks (by hand, import, recurring, receipt,
  integration, and every feature that records an expense), after the
  existing category rules and in the person's order; changes made by
  automation must never trigger automation again; a field the person set
  by hand is kept unless the rule says "overwrite manual values"; a preview
  must show exactly what applying would change; and undo must be exact and
  leave later manual edits alone.
- **Options considered:**
  1. An outbox consumer that runs the rules after `transaction.created`.
     Rules would act seconds later in a separate transaction: the create
     response, budgets and the dashboard would briefly show the old values,
     a retry could apply twice, and the edit trigger could not tell the
     rules' own changes from the person's.
  2. Calling the rules from each feature that creates transactions
     (imports, recurring, receipts, Cash Drawer, Think Twice, …). Every
     new feature would have to remember to call them.
  3. One hook in the ledger: `finance.CreateInTx` (used by every feature)
     and `POST /transactions` run `Service.Automation.TransactionCreated`
     inside the creating database transaction, after `createTx` (category
     rules and merchant defaults have already chosen a category) and after
     the Cash Drawer envelope choice of a cash expense; the person's own
     edits (`PATCH /transactions/{id}`, bulk edits) run
     `TransactionEdited`. The rules change fields only through
     `finance.ApplyAutomationInTx`, which never calls the hook.
- **Decision:** option 3.
  - Scope: expenses, incomes, refunds and reimbursements. Transfers and
    group, settlement, lending, kitty and adjustment records are owned by
    their workflows and never match.
  - Order and loops: enabled rules run in `position` order; each sees the
    state the earlier ones left (so a later rule's change to a single
    value wins), `stop_processing` ends the run, and one create or edit
    runs each rule at most once. `ApplyAutomationInTx` writes an
    `automation_applied` audit event as the system and a
    `transaction.updated` outbox event but never re-enters the hook, so
    automation never retriggers itself.
  - Set by hand: finance reports the fields the person typed or chose on
    a manual or receipt create, and every field they edit;
    `automation_manual_fields` stores them with the time. Values from a
    statement, a recurring rule, a provider, a merchant default or a
    category rule are not "by hand". A reimbursement mark or an explicit
    envelope choice counts as by hand unless the latest rule change set
    it. Adding a tag or appending a note never removes the person's text,
    so they are allowed on manual fields.
  - Literal matching only (contains, starts with, equals; case and runs of
    white space folded). No regular expressions are accepted.
  - Pure planning (`domain/automation.Plan`) returns the exact changes
    with old and new values, effects and skipped actions with a reason;
    the service applies exactly that. Previews and apply-to-past runs
    share the loader and `planOne`, so a preview of the same rule version
    over the same range is what the run does (the API test compares them).
  - History and undo: each match is an `automation_applications` row
    (rule version, trigger, run); each changed field is an
    `automation_changes` row with old and new values (one row per tag).
    Undo goes newest first and restores the old value only when the field
    still holds the rule's value, no later rule change to it is in effect,
    and the person has not set it by hand since (`edited_by_hand`,
    `changed_since`, `unavailable` otherwise). Pending proposals of undone
    rules are withdrawn. Undoing an envelope choice that found none
    removes it through `montra.automation_clear_cash_envelope()`, a
    SECURITY DEFINER function that only clears the caller's own choice
    while a rule's change that found no choice is in effect (the API role
    still cannot delete Cash Drawer choices otherwise).
  - Apply to past: a background job (`automation.apply`) applies the rule
    version the person previewed (409 on a newer version) in batches of
    200 with a saved cursor; at most 50,000 transactions per run
    (`apply_range_too_large`); one run or undo per person at a time.
    Notifications are never sent for past transactions (`not_for_past`).
  - Features stay independent: automation reaches Reimbursement Claims
    through `automation.ReimbursementMarker` (implemented by
    `claims.Service`, wired at the end of `wireClaims`; nil means
    `action_unavailable`), Cash Drawer through `EnvelopeAssigner` and
    Groups through `GroupExpenses`, adapted in
    `internal/app/automation_wiring.go`. A feature that records something
    with the transaction it creates (a Cash Drawer spend's envelope, a
    count's envelope) does it in `finance.CreateInTxThen`'s step, before
    the rules run, so the rules see the person's choice and never collide
    with it. A hook that refuses a change (for
    example an expense already in a claim) is reported as skipped inside a
    savepoint and never fails the create.
  - Shared records only after confirmation: "propose a group split"
    creates an `automation_suggestions` row (once per transaction and
    group; a dismissed one is not made again). Confirming records the group
    expense through the groups service (the person paid, split equally
    between the active members, the transaction's description or
    merchant, amount and date; another currency is converted at Montra's
    rate for the date). The person's transaction is not re-typed or linked
    as the group's payer record: a payer record follows its group expense,
    so another member deleting the expense would void the person's own
    bank transaction.
  - Cost and locking (review, 2026-11-19): rules that cannot run for the
    source or trigger are dropped before the transaction is read; a
    rule's change to a transaction created in the same database
    transaction emits no `transaction.updated` event (its
    `transaction.created` event is handled after commit and every
    consumer reads the final state); within a batch
    (`finance.AutomationBatch`: statement imports, bulk edits) the
    records rules refer to are read once per rule-version set while the
    rules themselves are read per transaction. Measured on a 1,000-row
    import with 11 rules (one matching every row): 14.2 extra statements
    per row before, 7.0 after; `POST /transactions` 26 → 25 statements
    against 16 without rules (`tests/api/automation_review_test.go`).
    Apply-to-past batches, run undo and bulk edits and deletes lock
    transactions in uuid order (`finance.LockTransactionsInTx`), so they
    cannot deadlock with each other; starting or undoing a run takes a
    per-person advisory lock, and creating or duplicating a rule takes
    the rules lock before the 100-rule check.
- **Consequences:** a create or edit now loads the person's enabled rules
  (one indexed query; nothing more when none applies) inside the same
  transaction. A rule's change bumps the transaction version, so the
  create response already shows it. Notification texts are fixed and safe
  ("A rule flagged a transaction for you.", "A rule suggested adding a
  transaction to a group.", "A rule finished applying to past
  transactions.") in the new `automation` category. Confirmed proposals
  count the full amount as the person's spending until they record it
  differently.
- **Evidence:** `backend/internal/domain/automation` (unit tests:
  matching, ALL/ANY, planning, order, stop, manual precedence),
  `backend/tests/api/automation_test.go` (preview equals result, exact
  undo that leaves later manual edits, no loops, order, proposals only
  after confirmation, each source filter, caps, 404 for other people,
  export and deletion), `backend/tests/api/automation_review_test.go`
  (statement cost, claims marks, serialized runs, progress and cancel,
  rollups equal live, Cash Drawer envelopes), `backend/tests/rls/automation_test.go`; migration
  `20261118000057_automation_rules.sql`.
- **Reversibility:** medium (the hook is one field on `finance.Service`;
  rules, history and proposals are additive tables). **Date:** 2026-11-18.

## ADR-059 Loans: a materialized schedule beside the ledger, and lender schedules as the whole truth

- **Context:** Loans & EMI Planner (docs/WAVE3_FEATURES.md §1) shows a
  loan's amortization schedule, which EMI paid what, what a prepayment or a
  rate change does, and a debt-free plan. A loan belongs to a liability
  account whose ledger balance is already the truth for net worth and
  every balance; banks round differently or use daily reducing balance;
  and reminders, the calendar, the dashboard and the Tax Saver all need
  the schedule's dates and figures.
- **Options considered:**
  1. Post the schedule into the ledger (an interest charge and a principal
     payment per installment on the liability account). The ledger would
     then hold Montra's estimate instead of what the person recorded, a
     prepayment preview would have to post and reverse entries, and a
     lender's different rounding would leave the account permanently off.
  2. Compute the schedule on every read and store only the terms and
     events. Reminders and the calendar would recompute every loan of
     every person each hour; the export would not contain the schedule.
  3. Keep the loan beside the ledger: store terms and events, compute the
     schedule with `domain/loancalc` (exact integer and rational
     arithmetic) whenever they change, and materialize it in
     `loan_installments` in the same transaction (`schedule_version`
     grows). EMI payments are links (`loan_installment_links`) to
     transactions the person already has; they never post anything.
- **Decision:** option 3.
  - The ledger is never written. Linking, recording events and
    foreclosing change no balance. When "schedule says ₹X" and "account
    says ₹Y" differ, both are shown and the existing balance-adjustment
    flow is offered with the target balance; Montra never adjusts by
    itself.
  - One engine for everything: previews, what-ifs and recorded events run
    the same `loancalc.Build` over the same events, so a recorded event's
    schedule equals its preview exactly and interest saved is the exact
    difference of two schedules. Event dates become "after installment k"
    (`DueBy`), because due dates depend only on the first due date and the
    EMI day, never on events.
  - Rounding is fixed: EMI rounded up, interest half away from zero, the
    last installment absorbs the remainder (shown as the rounding
    difference); at 0 % the EMI rounds down and the remainder goes last. A
    no-cost EMI's installments add up to the price; the amount financed is
    their present value and the last row's interest absorbs the rounding.
  - Lender schedule mode: the lender's table (entered or pasted as CSV,
    each replacement a new revision in `loan_lender_rows`) is the whole
    schedule. It must add up row by row and opens with the principal its
    rows repay (a difference from the loan's principal is shown, not
    refused, because a revised table may already include a prepayment).
    Montra's formula schedule on the same terms is shown row by row next
    to it. Only a foreclosure changes it; recorded prepayments stay as
    payments; rate changes and moratoriums are the lender's to reflect.
    What-ifs on it use the formula from the lender's balance and are
    labelled `formula_from_lender_balance`.
  - Interfaces for later features: `RevolvingSource` lets Credit Card
    Manager supply card balances, APRs and minimum-due rules to the
    planner (until then `AccountCards` reads credit-card liability
    accounts and the person enters the terms); `FinancialYearInTx` gives
    the Tax Saver interest and principal per April–March year;
    `OpenLoansInTx` gives Money Map labels and figures (wired in
    `internal/app/loans_wiring.go`: open loans appear automatically in
    "Loans and liabilities" as `kind` `loan` with the lender label, type,
    outstanding and next EMI date, never the reference; Money Map masks
    them in every copy). Credit Card Manager is wired in
    `internal/app/cards_wiring.go` (ADR-061): its card EMI creates the loan
    through `CreateInTx` (Create without the idempotency wrapper, so both
    paths validate, cap, materialize, record the timeline and audit the
    same way); `CardPurchaseSource` shows a card EMI loan's purchase
    (`card_purchase`, from the `card_emis` link, no loans column); and
    `cardRevolving` lists managed cards with their terms and every other
    credit-card account through `AccountCards`.
  - **No double count in the planner.** A credit card's ledger balance
    includes the purchases turned into card EMIs, and each card EMI is
    also a loan on that card's account. Banks report an EMI'd purchase
    outside the revolving balance and bill its installments monthly, so
    the planner keeps the loan (its rate and EMI) and subtracts what the
    open loans on a card's account still owe from that card's balance
    (`LoanPlannerDebt.in_loans`); a card whose balance is all EMIs drops
    out. Total planned debt therefore equals what the accounts owe.
  - A closed loan is history: its terms, events (other than voiding the
    foreclosure) and lender table answer `loan_closed`.
- **Consequences:** `loan_installments` is derived data that the owner's
  API role may replace (it is regenerated, never edited); everything else
  keeps history (voided events, removed links, lender revisions, an
  append-only timeline). A change that would drop an installment with
  linked payments is refused (`linked_installments_removed`). Reminders
  read the stored schedule in SQL and fire once each through
  `loan_reminders`.
- **Status:** Accepted

## ADR-060 Reimbursement Claims: the employer's money settles a receivable and nets out at the expense

- **Context:** Reimbursement Claims (docs/WAVE3_FEATURES.md §4) bundles work
  expenses into a claim the employer pays back, often in one transfer for
  many expenses, sometimes in parts, sometimes with more than was owed.
  Montra already had a `reimbursement` transaction type: an inflow linked to
  one original expense (`POST /transactions/{id}/refunds`), classified as a
  contra-expense that reduces spending on the day it arrives. The spec asks
  that a payment links to the claim and never double-counts as income, that
  spending can be shown "net of reimbursements" (on by default for money
  actually paid back), that Dashboard, Analytics and Reports agree exactly,
  and that outstanding = approved − paid with rejected items never counting.
- **Options considered:**
  1. Keep the existing semantics: the claim payment is a contra-expense on
     its own date and category. One deposit for several expenses would show
     as one negative line in "Uncategorized" in the month it arrived while
     the expenses stay in their categories and months; "net of
     reimbursements" could not exclude the reimbursed expenses themselves.
  2. A new transaction type `claim_payment`, excluded everywhere like
     `lending_transfer`. Clean, but the spec prefers the existing type, and
     every client type switch and label would change.
  3. Reuse `reimbursement` for the payment, but treat the part that settles
     claims as the settlement of a receivable (never income or spending),
     and net what it paid back at each expense.
- **Decision:** option 3.
  - The payment is a `reimbursement` inflow, recorded by Montra into an
    account or an existing incoming transaction linked to the claim (an
    `income` is re-typed in place, history `linked_to_claim`; removing the
    payment makes it an `income` again, history `unlinked_from_claim`). Its
    `claim_settled_minor` is the part applied to claims: never income or
    spending. The rest of the transaction is other income (an extra above
    what was owed must be marked so, otherwise `claim_overpaid`). The
    constraint "a reimbursement links its original expense" now also
    accepts a reimbursement that settles claims.
  - Payments are shared between a claim's approved items in proportion to
    their approved amounts (largest remainder, never above an item's
    approved amount; exactly the approved amounts when fully paid;
    `domain/claimcalc.Allocate`). Each item's share, converted back to the
    expense's currency at the item's stored rate (the whole expense when
    all of it came back), is written to the expense as
    `claim_reimbursed_minor`. In the net view analytics subtracts it at the
    expense's own date, category, merchant and payment method; the gross
    view leaves it in. Net = gross − reimbursed per currency by
    construction.
  - Both figures live on `transactions`, maintained by the claims service in
    the same database transaction (`finance/claimlinks.go`), so the
    analytics SQL needs no join (`sqlIncome`, `sqlRefund`,
    `sqlClaimReimbursed`, `sqlType` in `internal/analytics`, mirrored by
    `ledger.ClassifyClaims`). Every change moves `updated_at`, so the rollups
    recompute those days; `analytics_daily.claim_reimbursed_minor` lets the
    rollups serve both views and still equal the live figures.
  - The view is `reimbursements=net|gross` on every analytics, dashboard and
    report request; without it the person's setting applies (net unless
    turned off), so the three surfaces agree; reports state the view in a
    note.
  - A claimed expense and a claim payment keep their amount, currency, type
    and status: the API answers `claim_linked` (PATCH, void, bulk delete,
    refunds, transfer conversion, lending links, confirming an Automation
    Rules group proposal) and a database guard trigger on `transactions`
    enforces it on every other path (`database.MapError` turns the trigger's
    `transactions_claim_link` violation into the same 422, never a 500).
    Category, merchant, account, date, notes and tags stay editable, by hand,
    in bulk or by a rule: the net view follows the expense to its new
    category or merchant.
  - Every spending figure outside Analytics reads one SQL definition,
    `finance.SQLNetSpending` / `SQLSpendingContra`: budgets, insights, My
    Price Book, the Cash Drawer leak report, label (merchant) spending and
    the assist summary. A claim settlement never reduces spending there, and
    the owner's net view takes the reimbursed part out at the expense, as
    Analytics does.
  - **Budgets** follow the same rule as refunds: with `refunds_restore` on
    (the default) and the person's view net, what employers paid back of an
    expense leaves the budget at that expense's date and category, so a
    budget's spent equals Analytics' net spending for the same categories
    and period; in the gross view, or with `refunds_restore` off, a
    reimbursed expense keeps counting. The claim payment itself never
    restores a budget (it would count the employer's money twice, and its
    remainder is other income). An unpaid claimed expense counts in full:
    the money is out of pocket until the payer pays.
  - What payers owe (approved − paid of approved claims plus submitted
    claims) is a recorded receivable in `/analytics/accounts`
    (`owed_by_employers`, labelled like Lend & Borrow's recorded figures and
    included in `net_worth_with_recorded`).
- **Consequences:** a plain reimbursement linked to one expense behaves as
  before. Budgets, insights and the other spending views agree with
  Dashboard, Analytics and Reports in both views (review 2026-11-19; until
  then a claim payment's settled part reduced their spending when it
  arrived). A past budget period's spent can fall when a claim is paid
  later, exactly as with a late refund. Only `expense` transactions can be
  claimed (group expense shares change with the group).
- **Evidence:** `backend/internal/domain/claimcalc/claimcalc_test.go`,
  `backend/internal/domain/ledger/ledger_test.go`,
  `backend/tests/api/reimbursement_claims_test.go` (outstanding at every
  step, net = gross − reimbursed on Dashboard, Analytics, categories,
  Reports and the rollups, SQL equal to `ledger.ClassifyClaims`, income only
  for the marked extra, guards, 404s, packs, reminder once, caps, export and
  deletion), `backend/tests/api/reimbursement_claims_review_test.go` (one
  realistic scenario checked on cash flow, dashboard, categories, payment
  methods, five report types in JSON/CSV/XLSX/PDF, budgets, the shared
  spending SQL and the rollups in both views and after toggling the
  setting; every refused transition; two claims racing for one expense;
  every edit path; pack CSV formula safety and link expiry),
  `backend/tests/rls/reimbursement_claims_test.go`; migration
  `20261118000059_reimbursement_claims.sql`.
- **Reversibility:** medium (two columns on `transactions` and one on
  `analytics_daily`; the claim tables are additive). **Date:** 2026-11-18.

## ADR-063 Import from Splitwise: rebuilt group records, undo until anyone changes one

- **Context:** Import from Splitwise (docs/WAVE3_FEATURES.md §7) brings a
  Splitwise group export (CSV: one row per expense or payment, each member
  column holding that member's net for the row, and a Total balance row per
  currency) into an existing Montra group. The imported balances must equal
  the file's Total balance row to the paisa, the same file or the same rows
  must never be imported twice, nobody may be notified per row, and the
  admin must be able to undo the whole batch "until any member changes an
  imported record", restoring the group exactly. Group balances, simplified
  debts, reports and personal links are derived from `group_expenses`
  (payers and shares) and confirmed `settlements`.
- **Options considered:**
  1. A separate "opening balance" record per member pair. Exact, but the
     history (dates, descriptions, categories) would be lost, and the
     group's expense list, reports and categories would not show it.
  2. Rebuild each row as an ordinary group expense or settlement, written
     through the groups package in one transaction, with an import batch
     and one import row per record beside them.
- **Decision:** option 2.
  - A versioned pure parser (`domain/splitwise`, `ParserVersion`
    `splitwise-csv-2`; `-1` skipped refunds) reads the file (BOM, CRLF, quotes, blank lines,
    thousands separators, negative zero), keeps unusable rows with a reason
    code, and rebuilds each row: one positive member (whose net is at most
    the cost) paid the full cost, each negative member owes −net and the
    payer's share is cost − Σ others; any other expense row is a
    balance-preserving entry (each positive member pays their net, each
    negative member owes −net, total Σ positive nets, labelled "imported
    (net)" with the full cost in the notes; this includes refunds, which
    Splitwise exports with a negative cost); a payment is a confirmed
    settlement from the positive to the negative member. Every member's
    paid − owed therefore equals their net in the file, so the preview's
    rebuilt balances equal the Total balance row exactly or the import is
    refused (`splitwise_totals_mismatch`).
  - Rows in another currency keep their original amount with the one rate
    the admin entered for that currency (`group_expenses.original_*`,
    `fx_rate_source manual`); the converted total is rounded half away from
    zero and payers and shares are allocated from it by largest remainder,
    so each record still adds up exactly. Settlements state the original
    amount and rate in the note.
  - `groups.ImportRecordsInTx` writes the same rows as `CreateExpense` for
    an exact split (expense, payers, shares, first revision) and confirmed
    settlements, batched, with **one** activity entry
    (`splitwise_imported`, summary count) and one audit event, so members
    get one batch notification and none per row. In the same transaction
    the importer re-reads every member's group balance and refuses (rolls
    back) unless each moved by exactly the planned amount.
  - Idempotency: `splitwise_import_batches.file_sha256` is unique per group
    while imported, and each written record has a `splitwise_import_rows`
    fingerprint (SHA-256 of date, description, category, cost, currency and
    every non-zero net by normalized name, plus the occurrence among
    identical rows) unique per group while active. A re-upload of the same
    file imports nothing (`splitwise_file_already_imported`); a later export
    of the same group imports only its new rows, and the comparison still
    counts the earlier rows. Confirms in one group are serialized by an
    advisory lock.
  - Undo marks the records as removed the way members remove records
    (expenses `deleted`, settlements `voided`, history kept), deactivates
    the import rows (freeing the fingerprints and the file) and posts one
    `splitwise_import_undone` entry. Deleted expenses and voided settlements
    never count, so balances, simplified debts and lists return exactly to
    the state before the import (records added since stay).
  - "Changed" is detected by `montra.splitwise_batch_change(batch)`, a
    security definer function (an admin cannot see other members' personal
    records through RLS) that answers only admins of the batch's group: an
    imported expense with version ≠ 1 or status ≠ active
    (`expense_changed`: edited, deleted or disputed); an imported settlement
    with version ≠ 1, status ≠ confirmed, or a correction
    (`settlement_changed`); any comment (`commented`); any dispute, even
    resolved (`disputed`); any non-voided personal transaction linked to an
    imported record (`personal_record`). Undo locks the records first, so a
    racing edit either lands first (undo refused, 409
    `splitwise_import_changed`) or finds them removed. Every path that
    changes an imported record takes a conflicting row lock and re-checks
    the record after it: edits, deletes, disputes and personal links lock
    the expense `for update`, settlement actions and corrections lock the
    settlement and check its version or status, and comments lock the
    expense `for share` and answer 409 `expense_deleted` when an undo
    removed it (the undo check runs as its own statement so it reads what
    the undo committed). An import writes no personal records, so an undo
    leaves every member's accounts, transactions and analytics exactly as
    they were; nothing is hard-deleted (the app role has no delete right
    on these tables).
  - Only group owners and admins create, map, confirm, undo or discard
    (403 for other members, 404 for non-members, matching group settings
    edits and member-role changes: a member already sees the group, so a
    refused change is not a disclosure); members read the history.
    `montra.splitwise_batch_change` is `security definer` with `search_path
    = montra, pg_temp` and returns the same null for non-admins,
    non-members and unknown batches.
  - A member who left the Splitwise group keeps a column (with a zero
    Total); like every name it must map to a current member, so the admin
    invites them first.
- **Consequences:** imported records behave like every other group record
  (edit, dispute, personal links, reports). The original Splitwise payer of
  a balance-preserving entry is not reconstructed (Splitwise does not
  export it); the note keeps the full cost. A batch is limited to 5,000
  rows (one transaction). An undone batch's records stay visible with
  `include_deleted` / voided settlements.
- **Evidence:** `backend/internal/domain/splitwise/splitwise_test.go`
  (fixtures, edge cases, single and several payers, payments, currency, a
  randomized property that rebuilt nets equal the file's, `FuzzParse`),
  `backend/tests/api/splitwise_import_test.go` (balances equal the Total
  balance row, re-upload imports nothing, later export, undo restores the
  group exactly, undo refused after an edit or a comment, unmapped names
  block, no per-row notifications, 404/403, export and deletion),
  `backend/internal/domain/splitwise/fixtures_test.go` with
  `testdata/*.csv` (payer-only, unequal, several payers, payments both
  ways, refunds, other currencies, zero rows, a member who left, quoted
  names, a payer's net above the cost: each reproduces its Total balance
  row), `backend/tests/api/splitwise_import_review_test.go` (the fixtures
  end to end, every change that blocks undo, the comment/undo race,
  personal state after undo, overlapping exports, the 5,000-row and
  30-a-day caps, a timed 5,000-row confirm),
  `backend/tests/rls/splitwise_import_test.go`; migrations
  `20261118000062_splitwise_import.sql`, `20261119000062_splitwise_import_2.sql`.
- **Reversibility:** high (two additive tables, one function, one file
  purpose; imported records are ordinary group records). **Date:** 2026-11-19.

## ADR-066 Cash Drawer fixes: the transaction create request carries the envelope, a forgotten ATM withdrawal is a transfer

- **Context:** An audit of Cash Drawer (docs/PENDING_FEATURE.md §7) found
  that a cash expense entered through the general transaction form fell
  back to the category's envelope (else Unassigned) without the person
  seeing it or being warned before an envelope went below zero, and that a
  forgotten ATM withdrawal found at a count could only be recorded as
  income.
- **Options considered:**
  1. Envelope on the general form: (a) create the expense, then call
     `PUT /cash-drawer/transactions/{id}/envelope` (two requests; the
     warning comes after the money is recorded and a failure leaves the
     default); (b) route cash expenses through `POST
     /cash-drawer/accounts/{id}/expenses` (loses merchant, tags, payment
     method, status and foreign amounts); (c) an optional `cash_envelope`
     on `POST /transactions`, applied in the same database transaction.
  2. Forgotten ATM withdrawal: (a) income with a note; (b) a new resolve
     item that goes through the ATM shortcut's transfer path.
- **Decision:** 1(c), 2(b). `finance.TransactionInput.cash_envelope`
  (`envelope`, `cover`, `allow_negative`; the choice types moved to
  finance and are aliased in cashdrawer, so schema names are unchanged) is
  applied by `finance.Service.CashEnvelope`, a hook the app wires to
  `cashdrawer.Service.PayNewExpenseInTx` (`app/cashdrawer_wiring.go`), so
  finance never imports Cash Drawer. A refused envelope rolls back the
  whole create (nothing stored; the same Idempotency-Key can be re-sent).
  The choice is stored explicitly. Resolve items accept `type:
  atm_withdrawal` with `bank_account_id` and optional `fee`, recorded by
  the same `withdrawInTx` as `POST .../atm-withdrawals`; the cash-side leg
  is linked to the count.
- **Consequences:** Backwards compatible: requests without `cash_envelope`
  behave as before, `CreateResult.cash_envelope` and the new enum values
  are additive. Imports, recurring and receipts still use the default
  envelope. The archive endpoint now requires `version`, which every
  client already sent.
- **Review addendum (2026-11-19), system-created text:** the ATM
  shortcut, a count's forgotten ATM withdrawal and the unexplained
  adjustment stored English descriptions ("ATM withdrawal", "Cash
  deposit", "Transfer fee", "Unexplained cash difference", and the reason
  code as notes) that Hindi users saw untranslated; Montra had no
  description code (clients fall back merchant → description → type
  label). Options: (a) translate on the server by the reader's language
  (stored text would still be one language, and every reader of
  `description` would need it); (b) a client label by type and source
  (cannot tell an ATM withdrawal from any other transfer); (c) a nullable
  `transactions.description_code` with the description keeping only text
  the person typed. Chose (c): `finance.TransferInput.DescriptionCode` /
  `FeeDescriptionCode` (internal, never from the body) and
  `AdjustmentInTx(code, reason)` set it; `TransactionDTO`, `TransferDTO`
  and Cash Drawer's count and envelope transaction DTOs return it; web and
  mobile `transactionTitle` show its label after merchant and description.
  Ordinary transfers, manual adjustments and opening balances are
  unchanged (still English; a later change can extend the code list).
  Rows recorded before migration 000075 keep their stored text. Coded
  transactions without a note no longer match a text search for "ATM".

## ADR-067 Think Twice and My Price Book wave 2 fixes: shared decisions, stored possible purchases, fill-ups only for vehicle fuel

- **Context:** An audit of Think Twice (docs/PENDING_FEATURE.md §4), Things
  I Own (§5) and My Price Book (§6) found three behaviours that needed a
  decision rather than a plain fix. (1) §4.6 lets the owner share their
  decision with the buddy, but the buddy's only path to the item is
  `montra.wishlist_shared_item` and nothing could carry a decision.
  (2) Purchase matching ran only when a bought item was opened, so the list
  and the `think_twice` widget could not say a purchase may have been made.
  (3) A fuel product linked to a vehicle accepted plain bought points (the
  web "Add to Price Book" made them), which mileage (full-to-full fills)
  and the vehicle fuel page silently missed.
- **Options considered:**
  1. Decision sharing: (a) add the status to `wishlist_shared_item`
     (changing its return type means dropping a function the running API
     uses); (b) a new per-request opt-in column and a separate security
     definer function returning only a coarse decision.
  2. Possible purchases: (a) match every bought item on each list read;
     (b) a periodic sweep over all recent bought items; (c) a per-person job
     triggered by the events that can change the answer, storing results
     that reads only count.
  3. Fuel: (a) leave plain points allowed and document the gap; (b) refuse
     plain bought points on every fuel product; (c) refuse them only when
     the fuel product is linked to a vehicle.
- **Decision:** 1(b), 2(c), 3(c).
  - `wishlist_buddy_requests.share_decision` (default off) is set when
    asking or with `PUT /think-twice/items/{id}/buddy/share-decision`;
    `montra.wishlist_shared_decision(request)` answers `waiting` (waiting or
    ready to decide), `bought` (bought or reviewed) or `skipped`, only for
    an open, unblocked request addressed to the caller while sharing is on.
    The buddy guard trigger keeps `share_decision` and the new
    `buddy_deleted` (set by account deletion, so the owner sees
    `party_kind` `deleted`) the owner's. Account deletion also turns
    sharing off; sharing with a deleted buddy answers 422
    `buddy_account_deleted`.
  - `think_twice.match_purchases` runs per person, debounced and coalesced,
    after `transaction.created` (expenses only), `transaction.updated`,
    `.voided`, `.restored`, `transactions.bulk_updated` and
    `think_twice.match_requested` (an item bought or unlinked). It applies
    `wishlist.Match` (the rule `GET .../purchase-matches` uses) to at most
    100 unlinked items bought in the last 60 days and records the result in
    `wishlist_purchase_matches` (worker writes, owner reads). Reads count
    stored matches of the items shown, filtering voided, deleted and
    elsewhere-linked expenses at read time. A match never found before may
    send one safe-text alert; rows are kept (`still_matches` false) rather
    than deleted, so an alert is never repeated, and
    `wishlist_settings.purchase_match_alerts` opts out.
  - A fuel product with a vehicle takes bought prices only through
    `POST .../fuel-fills`; plain bought points by hand, from a transaction
    or a receipt, and turning a price check into a bought point, answer 422
    `fuel_fill_required`. Price checks stay allowed (they are never
    purchases); fuel without a vehicle keeps plain points (there is no
    mileage to miss); points recorded before a vehicle was linked stay as
    they were. Receipt suggestions mark such matches `fill_up_required`
    and leave them out of `found_count`; web and mobile link them to the
    product's fill-up form (`?fill=1`, IDs only), and adding a price by
    hand to such a product offers only a price check.
- **Consequences:** the buddy can never see more than three words of the
  decision, and only while the owner chooses; possible purchases appear
  within the debounce of an expense change instead of only on the item
  page, at the cost of one bounded job per person per burst of changes;
  items bought more than 60 days ago stop showing a badge. Every bought
  fuel price for a vehicle has litres and an odometer reading.
- **Evidence:** `backend/internal/thinktwice/{buddy,matches,decide}.go`,
  `backend/internal/pricebook/{points,receipts}.go`,
  `backend/tests/api/{think_twice,price_book}_test.go`,
  `backend/tests/rls/think_twice_test.go`; migration
  `20261118000056_wave2_misc_fixes.sql`.
- **Reversibility:** high (additive columns, one table, one function; the
  fuel refusal is a service rule). **Date:** 2026-11-19.

## ADR-061 Credit Card Manager: cards are the existing accounts, cycles are computed, and card EMIs go through a hook

- **Context:** Credit Card Manager (docs/WAVE3_FEATURES.md §2) adds
  billing cycles, recorded statements versus Montra's totals, a payment
  status, utilization, card fees and card EMIs. Credit cards already exist
  as liability accounts with a statement day, a due day and a credit
  limit, whose ledger balance is the truth for every balance and net
  worth. Card EMIs create loans in Loans & EMI Planner, which was built at
  the same time in another package, and the debt-free planner there wants
  card balances with an APR and a minimum-due rule.
- **Options considered:**
  1. A separate card entity with its own balance, limit and days. Two
     sources of truth for the same card, and every existing account flow
     (transfers, reconciliation, net worth) would have to learn about it.
  2. Store cycles (open and closed) as rows, with their totals. They would
     go stale on every edit, void or date change of a transaction and on a
     change of the statement day.
  3. Build on the account: a `credit_cards` row keyed by the account holds
     only card-manager settings; statements, fee tags, EMIs and reminder
     markers are keyed by the account; cycles and totals are computed on
     read by `domain/cardcycle` from the account's transactions; the EMI
     goes through an interface the app wires to Loans.
- **Decision:** option 3.
  - **Accounts stay the truth.** The limit, statement day, due day and
    last 4 digits are the account's columns (card settings write them
    there). Payments are the existing bank-to-card transfer; a new card fee
    is an ordinary expense on the card. Nothing else writes the ledger.
  - **Cycle rules.** Cycle n runs from the day after the statement date of
    month n−1 through the statement date of month n, the statement day
    clamped to the month's last day, as calendar dates in the person's time
    zone (transactions already carry their local date). A due date is the
    first day after the statement date that is the due day (clamped), so a
    due day on or before the statement day falls in the next month; a
    recorded statement's own due date wins. Montra's cycle total is the
    sum of spends (every outflow except opening balances and adjustments)
    minus refunds and credits (every inflow except transfers in); transfers
    into the card are payments and never count. Interest-free days are the
    days from a purchase to the due date of the cycle that contains it.
  - **Status rules.** With payments P after the statement date through the
    due date, statement amount A and minimum due M: P ≥ A paid in full;
    else P ≥ M minimum paid; else, after the due date, overdue; else P > 0
    partially paid; else unpaid. Payments L after the due date (through
    the next statement date) are shown apart and never make a statement
    paid in full or minimum paid (the bank treats them as late). But a
    statement does not stay overdue forever once it is paid: after the
    due date, when P < M and P + L ≥ M, the status is `paid_late` (the
    payment arrived late; a late fee and interest may still be charged).
    This matches how banks treat a late payment: the account stops being
    delinquent once the minimum arrives, and the late fee appears on the
    next statement. `remaining` is A − P − L, at least 0. Without a
    recorded statement there is no status and no minimum due: the cycle
    total is shown as an estimate.
  - **Statements are versioned.** `card_statements` holds the current
    values and `card_statement_revisions` every recorded, edited and voided
    version; one live statement per card and statement date.
  - **"Each side" of a difference** is Montra's counted transactions in the
    cycle on one side, and on the other the counted transactions within 5
    days outside each boundary (a bank bills by its own posting date), plus
    what was left of the previous recorded statement. A boundary
    transaction whose counted amount alone equals the difference is
    flagged.
  - **The EMI hook.** `cards.CardEMICreator.CreateCardEMIInTx(ctx, tx,
    CardEMIRequest)` creates the loan inside the card endpoint's
    transaction and returns its ID; `card_emis` (unique per transaction)
    links purchase and loan, so retries and a second request can never
    create a second loan. `internal/cards` never imports `internal/loans`;
    with no hook the endpoint answers 503 `FEATURE_NOT_CONFIGURED` and
    `emi_available` is false. `internal/app` wires it (`cardEMI`) to
    `(*loans.Service).CreateInTx`, which is `Create` without the
    idempotency wrapper (same validation, 50-active-loans cap, schedule,
    timeline and audit): a no-cost card EMI is a `no_cost_emi` loan and a
    standard one a `consumer_durable` loan, on the card's account, from the
    purchase date, with the card's name as lender label (`Card EMI` when
    Loans would refuse the name). Mismatches are settled on the card side:
    a no-cost EMI runs for at most 60 months (`loancalc.MaxNoCostTenure`),
    a standard one for at most 120 (Loans allows 600 for
    `consumer_durable`), 422 `card_emi_tenure_too_long`; the first EMI
    defaults to the due date of the statement that includes the purchase
    (the recorded statement's when there is one) and any date sent must
    fall after the purchase and within a year (422
    `card_emi_first_due_invalid`, Loans' own rule); Loans' cap answers 422
    `card_emi_loan_limit`, a field Loans refuses 422
    `card_emi_terms_invalid` (params `field`), and Loans' rule codes pass
    through unchanged. The purchase link stays in `card_emis.loan_id` (no
    new loans column): loan detail reads it through
    `loans.CardPurchaseSource` (`cardPurchases`) as `card_purchase`, and a
    card EMI loan is not compared with the card's balance (no
    `account_differs`, no balance adjustment offered).
  - **Planner cards, counted once.** The planner's card source
    (`cardRevolving`) lists every active credit-card account with money
    owed once: managed cards with the APR and minimum-due rule from card
    settings (`source` `card_manager`), the others (including archived
    cards) from `loans.AccountCards` with terms entered in the planner.
    A card's account balance still holds the purchases turned into card
    EMIs, while each EMI loan is planned on its own. Banks move an EMI'd
    purchase out of the revolving balance and bill its installments
    monthly, so the planner subtracts what the open loans on the card's
    account still owe from the card's balance (`in_loans`), and leaves the
    card out when nothing revolving remains (ADR-059).
  - **Year in Review** reads the finance charges tagged as card fees
    (`cards.InterestChargedInTx`, kind `finance_charge`; late fees, GST
    and other fees are not interest) through `cardInterest` as its
    card-interest section.
  - **Opt-in.** A credit-card account is managed only after `POST /cards`,
    so existing users get no new reminders until they choose a card; the
    fair-use cap (30) counts managed cards that are not archived.
- **Consequences:** totals are always consistent with the transactions as
  they are now, at the cost of computing a few cycles per read (bounded:
  12 cycles on the detail, 2 per card in the hourly job). A statement
  recorded under an old statement day keeps its stored cycle. Changing
  the statement day changes how future cycles are cut.
- **Evidence:** `backend/internal/domain/cardcycle/`, `backend/internal/cards/`,
  `backend/internal/app/cards_wiring.go`, `backend/tests/api/credit_cards_test.go`,
  `backend/tests/api/cards_loans_integration_test.go`,
  `backend/tests/rls/credit_cards_test.go`; migration
  `20261118000060_credit_cards.sql`.
- **Reversibility:** high (new tables keyed by the account; the hook and
  the planner source are one assignment each in `internal/app`).
  **Date:** 2026-11-19.

## ADR-062 Investments & Net Worth: holdings beside the ledger, and a net worth that counts every asset once

- **Context:** Investments & Net Worth (docs/WAVE3_FEATURES.md §3) adds
  holdings (FD, RD, PPF, EPF, NPS, mutual funds, stocks, gold, real
  estate, other) with values the person enters, deposit maturity maths,
  XIRR and a daily net-worth timeline. Accounts already carry ledger
  balances (`/analytics/accounts`), Lend & Borrow already feeds recorded
  positions, and reimbursement claims are being added as a recorded
  receivable. People already keep "investment" accounts whose balance is
  either uninvested cash at a broker or, for some, the value of a PPF or
  EPF they track as an account. Adding holdings naively would count the
  same rupee twice.
- **Options considered:**
  1. Post holdings into the ledger (an "investment" account per holding,
     values as balance adjustments). Every value update would be a fake
     transaction, XIRR would mix cash and value, and existing investment
     accounts would still double count.
  2. Leave accounts out of net worth whenever a holding links to them.
     Uninvested cash at the broker would disappear.
  3. Keep holdings beside the ledger and make the link explicit: a
     linked account's ledger balance is the cash part and the holding's
     value the invested part, unless the person says the account already
     stands for the holding (`counted_in_account`), in which case only the
     account counts.
- **Decision:** option 3. The exact model, per user, per currency, per day
  `d` (`investments.computeInTx`, `invcalc.NetWorth.Total`):
  - `accounts_assets − accounts_liabilities` = the `/analytics/accounts`
    logic over every account that is not closed (wired through
    `analytics.BalancesInTx`; asset balances may be negative when
    overdrawn, liabilities negative when a card is in credit).
  - `holdings` = Σ value(h, d) over holdings that are not archived, have
    started (`started_on ≤ d`), have not ended (`closed_on > d` or none),
    and are **not** counted in an open linked account. value(h, d) is the
    latest live value on or before `d`; with none, the net invested amount
    (put in − taken out, not below 0), labelled "at cost". A holding with
    `counted_in_account` whose account is closed counts again (its account
    no longer does).
  - `recorded_owed_to_me − recorded_i_owe` = Lend & Borrow open positions
    (through the analytics `Recorded` hook), labelled recorded.
  - `claims_receivable` = outstanding reimbursement claims, from the input
    hook `investments.Service.ClaimsReceivable` (`ReceivablesFunc`: minor
    units per currency inside the person's RLS transaction; nil adds 0).
    The investments package never imports claims.
  - `total` = the sum of those parts exactly; the table's check constraint
    `net_worth_snapshots_sum` refuses anything else.
  - A linked account must be an asset account, open, in the holding's
    currency. Flows can link a transaction (exact amount and currency,
    money out for invest/SIP/fee, money in for redeem/payout, at most one
    live flow per transaction); linking changes nothing in the ledger, so
    buying units with money from the linked account moves value from the
    cash part to the invested part without creating any.
  - Snapshots: the hourly job takes one per person per local day, computed
    as that person through the RLS pool (the hooks rely on RLS) and
    replacing that day's rows, so re-running is idempotent. It walks
    people in id order in batches of 500 (a keyset cursor, so a person
    whose snapshot fails is passed over and retried next run, never
    blocking the rest), up to 20,000 a run, and stops near its deadline.
    A snapshot is dated by the person's local calendar date. Past
    snapshots are history: the API role may write only the current day
    (±1 day for time zones, RLS), never rewrite, backdate or delete an
    older one. Net worth, lists and the portfolio read a bounded number
    of rows per holding (the latest live value on or before the date, and
    for net worth the flow totals up to it), so a long history does not
    slow them. The timeline
    is the stored days plus today computed live; per currency, never added
    together; an optional converted total discloses every rate (latest on
    or before the date, the person's manual rates first).
  - Deposit maths (`domain/invcalc`): FD = P × (1 + r/n)^q × (1 + r × (m/12
    + d/365)) (simple interest for the part period; simple: P × (1 + r ×
    (months/12 + days/365))), exact rationals, rounded once half away
    from zero; RD = Σ R × (1 + r/4)^(k/3) (the standard Indian formula; the
    cube root is the one irrational step, computed to 256 bits). The bank's
    figure overrides, labelled "as per bank". PPF/EPF projections are
    labelled "estimate at {rate} %". XIRR: Newton–Raphson from 10 %,
    bisection fallback, tolerance far below 0.01 %, "not enough data" with
    a reason; the API lists every flow used, with the recorded value as the
    final inflow (flows after the value date are left out and counted).
- **Consequences:** the rule is shown on the net-worth screen; a person who
  keeps a PPF as an account marks the holding as counted in it; values are
  manual (no feeds), stale after 90 days; Money Map reads active holdings
  through `OpenHoldingsInTx` (wired in `internal/app/investments_wiring.go`,
  so neither package imports the other): type, label, institution label,
  the value as of today with its date and stale flag or the net invested
  amount "at cost", and an FD's, RD's or PPF's maturity date, in the
  Investments section as `kind` `holding`; the query never selects
  `ref_last4`, notes or the linked account (Money Map masks the labels in
  every copy; `TestHoldingsInMoneyMapInvestments`). Tests: `backend/internal/domain/invcalc`,
  `backend/tests/api/investments_test.go`
  (`TestNetWorthNoDoubleCountingAndSnapshots`), `investments_review_test.go`
  (`TestNetWorthCountsEachAssetOnce`: at cost, linked, counted in an account
  that is later closed, archived and ended; `TestNetWorthSnapshotLocalDates`),
  `investments_claims_test.go` (outstanding claims through the real
  services), `backend/tests/rls/investments_test.go`; migrations
  `20261118000061_investments.sql`, `20261119000061_investments_2.sql`,
  `20261119000076_investments_review_fixes.sql` (snapshot history is
  write-protected for the API role).
- **Reversibility:** medium (additive tables; the model is a computation
  over existing data, so changing it re-derives every new snapshot; stored
  snapshots keep the parts they were taken with). **Date:** 2026-11-19.

## ADR-064 Tax Saver: a tracker keyed on stable categories, with versioned per-year limits tables pending owner review

- **Context:** The Tax Saver Tracker (India) (docs/WAVE3_FEATURES.md §6,
  docs/FEATURES.md §3.47) records deductions per financial year (April–March)
  against their limits, pulls amounts Montra already knows (Loans,
  Investments), keeps proofs and generates rent receipts and a proof pack.
  Two facts shape it:
  1. It must never be tax advice: no tax computation, no regime
     recommendation, no HRA exemption, no qualifying-limit computation for
     donations (spec §6.1, §10; "Not advice" in §0).
  2. The law changes inside the window Montra supports. The Income-tax Act,
     1961 applies up to FY 2025-26 (April 2025 – March 2026); the
     Income-tax Act, 2025 applies from 1 April 2026, with different section
     numbers. Montra's team has not verified the new numbering, so naming
     sections like "80C" for FY 2026-27, or inventing new ones, would be
     wrong.
- **Options considered:**
  1. Key everything on section numbers ("80C", "80D") with limits in code.
     Breaks at the Act change; a limit change needs a code change; nothing
     tells the person the figures are unreviewed.
  2. Key everything on stable deduction categories and ship a versioned,
     validated limits table per financial year as data, with the Act, the
     section label to show, the limits (with senior-citizen variants), a
     review status and a source note; every response and document carries
     the year, the Act, the disclaimer and the review status.
- **Decision:** option 2.
  - **Categories** (`domain/taxcalc`): `investments_and_insurance` (old 80C),
    `home_loan_principal` (counted inside investments_and_insurance),
    `nps_additional` (old 80CCD(1B)), `health_insurance_self_family` and
    `health_insurance_parents` (old 80D), `preventive_health_checkup` (old
    80D, inside those limits), `education_loan_interest` (old 80E),
    `home_loan_interest_self_occupied` (old 24(b)), `savings_interest` (old
    80TTA / 80TTB), `donations` (old 80G) and `rent_paid` (HRA tracking).
    Entries, sources and the database store categories only.
  - **Limits tables** are embedded JSON files
    (`backend/internal/taxsaver/limits/fy2025_26.json`,
    `fy2026_27.json`), documented in docs/TAX_SAVER_LIMITS.md. Each names the
    Act (`income_tax_act_1961` / `income_tax_act_2025`) and its label, a
    `status` (`reviewed` or `pending_review`, which needs a `review_note`),
    a `source`, and per category the section label to show, the old section
    as a hint (`former_section`), the limit in whole rupees (absent: no cap),
    the senior-citizen limit and what picks it (`self` or `parents`), and
    whether it counts inside another limit. `taxcalc.ParseTable` refuses a
    table that misses a category, lists one twice, has an unknown Act or
    status, a non-positive limit, a senior limit without its basis, the
    wrong "within" roles, an Act that is not the one in force that year
    (1961 up to FY 2025-26, 2025 from FY 2026-27), a 2025 Act table
    without its `former_section` hints, or an unreviewed 2025 Act table
    whose `section_label` is anything but the pending placeholder (so a
    section number can only appear once the owner has reviewed it); the
    tests load every shipped table. A year without
    a table answers 422 `tax_year_not_supported`.
  - **FY 2025-26** uses the 1961 Act labels and the widely published limits
    (80C 1,50,000; 80CCD(1B) 50,000; 80D 25,000 each for self/family and
    parents, 50,000 for senior citizens, preventive check-up 5,000 within
    them; 80E no cap; 24(b) 2,00,000; 80TTA 10,000 / 80TTB 50,000 for
    senior citizens; 80G tracked with the eligibility the person chooses).
    **FY 2026-27** carries the same categories and limits, labelled
    "Income-tax Act, 2025 — section reference pending review", with the old
    section shown as "formerly 80C". **Both tables ship as
    `pending_review` with the note "verify before release"** until the owner
    signs them off (owner action below).
  - **Every screen and document shows** the FY, the Act, the disclaimer
    "Limits for FY {year} as recorded by Montra. These deductions apply only
    under the old tax regime. Check with a tax professional." (stable code
    `limits_as_recorded_old_regime_check_professional`) and a "Pending
    review" badge while the table is not reviewed. Every year response
    carries a `limits` object for this; the PDFs carry it in a full-width,
    wrapped "About these limits" section so it is never cut off.
  - **Tracker arithmetic only** (`taxcalc.Compute`): a category's total is
    Σ its entries + Σ confirmed pulled figures + the amounts counted inside
    it; counted = min(total, limit) (the bar), excess = total − counted
    (shown separately), remaining = max(limit − total, 0) (never negative).
    Preventive check-ups have their own 5,000 limit; inside it, check-ups for
    self and family count first in that health limit, then parents'; the
    rest stays in the check-up row's excess. Donations show the 50 % and
    100 % totals the person chose, never a qualifying amount; rent is
    tracked with receipts, never an exemption. Each figure carries its
    formula, inputs and rounding (none: exact paise).
  - **Pulled sources** come through hooks wired in `internal/app`
    (`taxsaver_wiring.go`): Loans' `FinancialYearInTx` (paid interest and
    principal per April–March year: a home loan's principal → home-loan
    principal, its interest → self-occupied home-loan interest, an
    education loan's interest → education-loan interest) and Investments'
    `ContributionsInTx` (live invest and SIP flows per holding: PPF →
    investments and insurance; NPS → additional NPS or, by choice,
    investments and insurance). Investments has no ELSS marker, so each
    mutual fund with contributions is offered as a possible ELSS source with
    the hint `confirm_only_if_elss`; Montra never guesses. A source counts
    only after the person confirms it the first time; non-INR sources never
    count. Pulled amounts stay live until the person locks the year, which
    stores a snapshot; unlocking (explicitly confirmed) drops it.
  - **No identity numbers.** Every free-text field refuses PAN, Aadhaar,
    card, account and policy numbers and labelled secrets (the Money Map
    secret check, `contains_secret`); references keep at most 4 letters or
    digits (`masked_only`, also a check constraint). Rent receipts print a
    blank "Landlord PAN" line for the person to fill in by hand.
- **Consequences:** a new year needs a new JSON file (and a review); the
  API test suite skips (with a message naming the file) when the current
  financial year has no table. Limits never change behaviour silently: a
  table edit is a reviewed diff of data. The 2025 Act's section numbers can
  be added later by editing `section_label` and setting `status: reviewed`,
  with no schema or client change.
- **Owner action:** review both tables against the Act and official
  guidance: every limit and senior-citizen variant for FY 2025-26, and for
  FY 2026-27 whether each category and limit carries over under the
  Income-tax Act, 2025 and which section references to show. Then set
  `status: reviewed` (removing the review note) in the JSON files. Until
  then every screen shows "Pending review".
- **Reversibility:** high (data files and additive tables; the categories
  are the stable contract). **Date:** 2026-11-19.

## ADR-065 Year in Review: recaps derived on request from the Analytics service functions, never stored or cached; share cards rendered on the device

- **Context:** Year in Review (docs/WAVE3_FEATURES.md §8, docs/FEATURES.md
  §3.48) summarizes a calendar year, a financial year or a month across
  every feature. Its acceptance criterion is that every figure matches
  Analytics for the same period and currency, and that the share card shows
  no amounts unless the person turns them on and is generated on the
  device. A recap that disagreed with Analytics, or a second implementation
  of the classification rules, would break the "deterministic" promise.
- **Decision:**
  - Recaps are computed on every request and never stored or cached. The
    Analytics figures come from the same service functions as the
    endpoints (`analytics.Service.CashFlow` with monthly buckets,
    `CategoryBreakdown` rolled up, `Merchants`), with a custom from/to in
    the person's calendar and their reimbursement view, through the
    `yearreview.Ledger` adapter in `internal/app/yearreview_wiring.go`. The
    only new Analytics function, `SpendDays` (no-spend days), uses the same
    scope and the same expense SQL as cash flow. Other figures are small
    read functions added to the owning packages (`loans.InterestPaidInTx`,
    `investments.NetWorthChangeInTx`, `thinktwice.KeptBetweenInTx`,
    `subscriptions.PeriodCostInTx`, `goals.ReachedBetweenInTx`,
    `groups.RecapCountsInTx`, `claims.RecoveredBetweenInTx`), wired in
    `internal/app`; `internal/yearreview` imports no feature package
    (depguard). Card interest is the `yearreview.CardInterestSource`
    interface (nil hides the section), implemented in
    `internal/app/cards_wiring.go`.
  - Pure rules live in `internal/domain/recap`: period keys and bounds,
    availability (calendar year 1 December, financial year 1 March, month
    the 1st of the next), no-spend days counted in the person's local
    dates from the first recorded transaction up to today, biggest and
    quietest month, visible sections, notification timing.
  - A section with no data is hidden (absent from `sections` and its field),
    never shown as zero; zero no-spend days, an unchanged net worth and
    periods without expenses count as no data.
  - Share cards are drawn on the client (web canvas, Flutter
    `RepaintBoundary`) from counts and percentages already in the recap;
    amounts are drawn only when the person turns them on for that card, and
    that choice is not saved. No endpoint accepts or stores an image.
  - Only settings (`year_review_settings`) and notification sent-markers
    (`year_review_notifications`) are stored; `year_review.notify` (hourly)
    sends the 1 January and opt-in monthly notifications once each, only for
    periods with a transaction a recap shows (income, spending, a refund,
    a reimbursement, a settle-up or unexplained cash; transfers, lending and
    kitty transfers, opening balances and other adjustments alone are not
    "ready").
- **Consequences:** a recap costs about ten indexed queries per request
  (no cache to invalidate, so it can never be stale). Measured on
  2026-11-19 for a heavy user (about 4,000 transactions in a year across
  two currencies, four loans, a managed card, subscriptions, claims and
  365 net-worth snapshots; `TestYearReviewHeavyUserTiming`, run with
  `YR_PERF=1`): a calendar-year recap takes about 50–75 ms (p50–p90) in
  the API, a month about 10–25 ms; the four Analytics calls are most of
  it (merchants about 19 ms, cash flow 10, categories 7, spending days 4)
  and every other feature's figures together about 3 ms. That is about the
  cost of opening the three Analytics screens for the same year, and a
  recap is opened rarely, so no cache is added;
  `backend/tests/api/year_in_review_test.go` compares every figure with
  the Analytics (and Loans, Subscriptions, Think Twice, Claims, Net worth)
  endpoints for calendar years, financial years and months, and
  `year_in_review_review_test.go` does the same for real managed cards,
  claims and Think Twice in two currencies and for the edge cases (income
  only, transfers only including lending and kitty transfers, voided
  transactions, refunds, reimbursements in the net and gross views,
  time-zone boundaries, notification windows). Months are
  calendar months (the month-start-day preference does not apply). A cache
  can be added later only with invalidation on every ledger write and a
  test that it never disagrees with Analytics.
- **Reversibility:** high (two additive tables; recaps are derived).
  **Date:** 2026-11-19.

## ADR-068 PDF text: embedded Noto fonts, shaped with go-text/typesetting

- **Context:** every PDF Montra generates (reports, Things I Own claim packs
  and inventory, Reimbursement Claims packs, Tax Saver rent receipts and
  proof packs, Money Map copies, Gift Register exports) goes
  through the hand-written writer in `backend/internal/reports/render`.
  It used the standard Helvetica fonts with WinAnsiEncoding, so any
  character outside Latin-1 printed as `?` (Hindi names, descriptions and
  notes, the Money Map watermark with a Hindi name) and ₹ printed as `Rs`.
  The apps are bilingual (en/hi) and the users are in India. Devanagari
  also needs shaping: the short i matra is drawn before its consonant,
  conjuncts (क्ष, स्त) and the reph are ligatures, and marks are positioned
  on their base; glyph-by-glyph output is wrong even with a Unicode font.
- **Options considered:**
  1. Fonts: (a) a system font found at run time (absent in containers,
     unlicensed for embedding); (b) one pan-Unicode font; (c) Noto Sans and
     Noto Sans Devanagari, regular and bold (SIL OFL 1.1, embeddable),
     compiled in with `go:embed`.
  2. Shaping: (a) switch to a PDF library: `go-pdf/fpdf` and
     `signintech/gopdf` embed TrueType but do not shape complex scripts,
     `pdfcpu` writes text without shaping, `unipdf` is commercial/AGPL;
     (b) cgo HarfBuzz (cgo in the build and the container); (c) keep the
     writer and shape with `github.com/go-text/typesetting` (a pure Go port
     of HarfBuzz used by Gio and Fyne; BSD-3-Clause OR Unlicense; releases
     through 2026, fuzz tests); (d) glyph-by-glyph output with the Unicode
     fonts and known shaping errors.
  3. Text extraction (copy-paste, search, the API tests) after shaping
     reorders glyphs: (a) `/ActualText` spans (ignored by
     `github.com/ledongthuc/pdf`, the extractor the tests and the
     statement importer use); (b) per-document CIDs whose ToUnicode entries
     hand each cluster's characters to its glyphs in order.
- **Decision:** 1(c), 2(c), 3(b).
  - `render/fonts/` holds the four unhinted TTFs (Noto Sans 2.015, Noto
    Sans Devanagari 2.007) with their OFL texts and a README naming the
    release URLs and SHA-256 checksums. Nothing is fetched at run time.
  - Each text run is segmented by script (`shaping.Segmenter`): Devanagari
    uses Noto Sans Devanagari, everything else Noto Sans, falling back to
    whichever font has the character; the HarfBuzz shaper applies GSUB and
    GPOS (conjuncts, matra reordering, marks, kerning).
  - Glyphs are written as Type0/CIDFontType2 fonts with Identity-H. The
    writer allocates one CID per (glyph, advance, text) in each document:
    the CID's `/W` width carries the shaped advance and mark offset, so a
    run is a single `Tj`; a vertical mark offset starts a new run with
    `Ts`. Each run is placed with `Tm`, so extractors see real positions.
    ToUnicode gives each glyph its share of its cluster's characters in
    logical order, so कि extracts as कि although its matra is drawn first.
  - Each PDF embeds a subset (`render/subset.go`): only the drawn glyphs
    and their composite components, renumbered, with `glyf`, `loca`,
    `hmtx`, `head`, `hhea`, `maxp`, `OS/2`, `name` and a version 3 `post`;
    `cmap`, `GSUB`, `GPOS` and `GDEF` are dropped. Font and content streams
    are Flate-compressed. Fonts are parsed once; each PDF gets its own
    faces and shaper (faces are not safe for concurrent use).
  - Truncation measures the shaped width and cuts at a cluster boundary
    with an ellipsis (never inside a conjunct); right-aligned columns use
    the measured width.
  - Strings that are not drawn (attachment names in the name tree) stay
    WinAnsi; the file specification also carries `/UF` as UTF-16.
- **Consequences:** Hindi, ₹, € and Latin/Greek/Cyrillic text print and
  extract as typed in every PDF (tests: `render/unicode_test.go`,
  `moneymap/document_pdf_test.go`, `tests/api/pdf_unicode_test.go`;
  checked visually and with macOS PDFKit extraction). The binaries grow by
  about 1.2 MB; a Latin-only one-page report grows from about 2 KB to
  about 11 KB and a Hindi one is about 18 KB. Latin text now uses Noto
  Sans metrics instead of a 0.52 em estimate, so a cell is cut only when
  it really overflows; callers that wrap by character count (Tax Saver)
  keep fitting for ordinary text, but a line of all capitals can now end
  in an ellipsis where it used to run past its column. Scripts neither
  font covers (Tamil, Bengali, Gujarati, CJK, emoji) draw as the missing
  glyph box but still extract as text; adding a script means adding its
  Noto font to `fonts.go` and the face choice in `text.go`. Right-to-left
  scripts are not reordered. The statement test-fixture generator
  (`domain/statement/pdfgen`) stays ASCII Courier by design. New
  dependency `github.com/go-text/typesetting v0.3.5` (pinned in
  `go.mod`; `govulncheck` reports nothing for it).
- **Reversibility:** high (one package; the PDF API is unchanged).
  **Date:** 2026-11-19.

## ADR-069 Cash-flow Forecast: computed on request by a pure engine over items collected through one Source hook list; one key per occurrence; safe to spend up to the next income

- **Context:** the Cash-flow Forecast (docs/WAVE4_FEATURES.md §1) projects
  every account's balance day by day from what is already scheduled in six
  other features (bills and recurring rules, subscriptions, loans, cards,
  investments, later insurance), and must prove "to the paisa" that a day's
  balance is today's balance plus the counted items, that nothing is counted
  twice (a bill and its own rule; a card EMI that is also a loan), that a
  what-if changes only the days from the switched-off item on, and that the
  safe-to-spend figure follows R5. It must not make the forecast package
  depend on those features, and later features (Insurance, Weekly Review,
  Money Health Check) must be able to plug in or read it.
- **Options considered:**
  1. Storage: (a) a nightly materialized projection per person and day;
     (b) computed on every request (and once a day for alerts), nothing
     stored but what the person enters.
  2. Arithmetic: (a) SQL over a union of the source tables; (b) a pure Go
     engine (`internal/domain/cashflow`) over a list of dated items.
  3. Sources: (a) the forecast package queries each feature's tables;
     (b) each feature exposes a reader inside the caller's RLS transaction
     and `internal/app/forecast_wiring.go` adapts it into a
     `forecast.Source`.
  4. Double counting: (a) heuristics (same amount and date); (b) a stable
     key per occurrence (source kind, record, scheduled date) and explicit
     rules where two features describe the same money.
  5. Safe to spend window: (a) a fixed period (to month end); (b) up to the
     next scheduled or planned income into the spending accounts, else the
     horizon.
- **Decision:** 1(b), 2(b), 3(b), 4(b), 5(b).
  - The engine reads no clock and imports no platform or feature package;
    its unit tests, 500 random forecasts and `FuzzProject` check the
    acceptance invariants directly (every item counted or excluded once;
    every day = opening + effects; all items off = flat lines). Money uses
    `domain/money` with overflow errors.
  - A bill is read from its recurring rule's occurrences and reported once
    with kind `bill` and the bill's ID, never also as `recurring`. A loan on
    a credit card account is billed on that card, so its EMIs are listed as
    `billed_to_card` (excluded, counted) and the money is counted once in
    the card's due. A repeated key is counted once.
  - Loans and cards record no paying account, so their items name none; the
    person's default account per currency is used (forecast settings, else
    the profile's default account) and the item says so; without one it is
    excluded as `no_account` rather than guessed.
  - Opening balances are the tracked ledger balances, which already include
    pending transactions; the include-pending setting (on by default) takes
    them out when off, so the forecast's today matches the account screen
    by default.
  - Money expected today or overdue is not in the balance yet: safe to
    spend counts neither as spendable nor as "the next income". A transfer
    between two spending accounts is neutral; one from savings into them is
    income.
  - Alerts run hourly but process each person once per local day; a low
    stretch that overlaps or touches one already announced is the same
    stretch (its span is widened), so each account gets one notice per
    stretch however the stretch shifts as days pass.
  - Extension points: `forecast.Service.ExtraSources` (append-only,
    nil-guarded) for the Insurance Tracker's premiums; `LowDaysInTx` and
    `SummaryInTx` for the Weekly Review and the Money Health Check.
- **Consequences:** every request recomputes up to 90 days for every
  account and source (bounded: 500 accounts, 5,000 recurring entries, 500
  subscriptions or holdings, 1,000 planned items); the calendar's
  `low_balance` rows compute a 90-day forecast on each calendar read. A
  future-dated archive or loan closure cannot be modelled because none is
  recorded. Adding a feature to the forecast is one adapter in the wiring
  file and no change to the forecast package.

## ADR-070 Insurance Tracker: premium status computed from a pure schedule on every read; a payment counts only while its transaction is posted; renewals are numbered terms

- **Context:** the Insurance Tracker (docs/WAVE4_FEATURES.md §2) needs a
  premium schedule by frequency with month-end and leap-day cases, a status
  that moves active → in grace → lapsed as days pass (R2), payment by
  linking an existing transaction where voiding that transaction un-pays
  the premium, yearly renewals that keep history (R3), and cover totals that
  count only policies in force (R4). It also feeds the cash-flow forecast
  and the Money Health Check built later, which must not import it.
- **Options considered:**
  1. Status: (a) a stored status flipped by an hourly job; (b) computed on
     every read from the schedule, the payments that count and the person's
     today.
  2. Due dates: (a) a materialized row per due date (like
     `loan_installments`); (b) computed from the term (first due date,
     frequency, end date), with only payments stored.
  3. Voided transactions: (a) a hook in `finance.VoidTransaction` that
     removes the payment; (b) a payment counts only while its transaction is
     posted and not deleted, checked when reading.
  4. Renewals: (a) a new policy row linked to the old one (like a renewed
     investment holding); (b) numbered terms of one policy.
- **Decision:** 1(b), 2(b), 3(b), 4(b).
  - `domain/inscalc` computes due date *n* from the first due date (never
    from the previous one, so a clamped February does not shift March),
    clamps to the month's last day, stops before the end date (a premium
    due on the day cover ends would pay for nothing) and bounds a schedule
    at 1,200 dates. `Build` returns every row's state and the status from
    the oldest unpaid due date that is not before a reinstatement. It reads
    no clock: today is passed in, so each rule is unit tested.
  - A recorded end (matured, surrendered, claimed out, closed) is stored;
    in grace and lapsed never are. Lists, the overview, the hooks, the
    calendar and the reminder job all call the same function, so they
    cannot disagree, and a person's time zone decides "today".
  - Changing the frequency moves the term's first due date to the next
    unpaid premium, so paid rows stay and only future dues change.
  - A payment stores the due date, the transaction and its amount and date
    when linked. Unique partial indexes give one live payment per due date
    and one per transaction. Voiding the transaction makes the payment stop
    counting without touching either row, restoring it makes it count again,
    and paying that date with another transaction retires the stale row
    (kept as history). Finance needs no knowledge of insurance.
  - Reinstating records `reinstated_on`: earlier unpaid premiums become
    "missed" (still payable) and stop lapsing the policy.
  - A renewal adds term *n*+1 and moves `current_term`; payments carry
    their term number, so the old term's history stays and the new term's
    schedule starts clean.
  - Other features read through `UpcomingPremiumsInTx`, `CoverOnRecordInTx`,
    `OpenPoliciesInTx` and `CalendarInTx` inside the caller's RLS
    transaction; `internal/app/insurance_wiring.go` connects Money Map and
    the calendar with nil guards, and depguard keeps `internal/insurance`
    from importing other features.
  - Montra never stores a policy number: `ref_last4` is checked in the
    service (422 `masked_only`, never truncated) and in the database.
- **Consequences:** status can never be stale and there is no status job.
  Reading a list builds each policy's schedule in memory (at most 200
  policies, and at most 12 future rows per schedule). A voided transaction
  shows as "unpaid again" with its history. Reminders evaluate the same
  schedule hourly and record a sent-marker per kind and due date, so each
  fires once. Tests: `domain/inscalc/inscalc_test.go`,
  `tests/api/insurance_test.go`, `tests/rls/insurance_test.go`.
- **Reversibility:** medium (materializing due dates later would be a
  migration plus a backfill computed by the same function).
  **Date:** 2026-11-21.

## ADR-071 Quick Add: one tap goes through the hand-made create, references are checked when read, and the pinned list has one version

- **Context:** Quick Add (docs/WAVE4_FEATURES.md §3) records a frequent
  transaction in one tap. R1 requires that it is an ordinary transaction
  (rules, automation, budgets, idempotency); R2 that a template pointing at
  an archived or deleted record is "needs fixing" and still opens the full
  form with its valid parts; the acceptance criteria require the 8-pin
  limit and the order to hold under concurrent edits, and a deterministic
  suggestion rule.
- **Options considered:**
  1. Recording: (a) Quick Add builds and inserts the transaction itself;
     (b) Quick Add calls the function behind `POST /transactions` (and
     `POST /transactions/transfers`) through a hook wired in
     `internal/app`.
  2. References: (a) foreign keys with `on delete set null`; (b) foreign
     keys that block deleting a category, tag or payment method; (c) plain
     IDs checked whenever the template is read or used.
  3. Pin concurrency: (a) a version per template; (b) one version for the
     person's whole pinned list, held under a row lock.
  4. Suggestions: (a) a job that stores suggestions; (b) one SQL statement
     on read.
- **Decision:** 1(b), 2(c) for category, merchant, payment method and tags
  (accounts keep foreign keys: they are archived or closed, never deleted
  while their owner exists), 3(b), 4(b).
  - The body of `finance.CreateTransaction` was extracted, unchanged, into
    `finance.CreateManualInTx` (create with source `manual`, Cash Drawer
    envelope, Automation Rules, read back with duplicate hints);
    `CreateTransaction` runs it inside its idempotency wrapper and Quick
    Add's use runs it inside its own. The wiring
    (`quickadd_wiring.go`) passes that function and
    `CreateTransferInTx(…, "manual", nil)`; an unset hook answers 503
    `FEATURE_NOT_CONFIGURED`, so wiring order never matters.
  - Use refuses a template that needs fixing with
    `template_needs_fixing` and the problem codes; the read answers include
    only usable references, which is what the clients prefill.
  - `quick_add_settings.pins_version` is the list's version. Pin, unpin,
    reorder, creating a template (with or without `pin`) and deleting one
    lock that row; pin changes compare and bump it. A deferred unique
    constraint on (user, position) and a 1–8 check back this up.
  - Suggestions: posted or pending, not voided, not recurring, with merchant
    and category, `local_date` from today − 60 to today in the person's
    time zone, grouped by type, merchant, category, amount and currency,
    3 or more; minus a template of the same type, merchant and category
    with that amount or none; minus dismissals; total order; at most 3.
- **Consequences:** a one-tap transaction equals a hand-made one field for
  field (an API test compares every field except ID and instants, the
  automation history and the audit actions), and any future change to the
  create path applies to Quick Add automatically. A deleted category no
  longer silently vanishes from a template: the person is told and fixes
  it. Two competing pin edits cannot both win, so the limit and the order
  are always the last accepted edit. Suggestions cost one indexed query per
  favourites read (bounded by the `(user_id, local_date)` index); nothing
  is stored but dismissals. An Undo does not lower `usage_count` (it counts
  uses, not kept transactions).
- **Tests:** `tests/api/quick_add_test.go` (one tap equals hand-made, double
  tap, Undo restores the budget, needs fixing, competing pins and
  reorders, suggestion boundaries 2 vs 3 times, 60 vs 61 days, templates
  and dismissals, transfers and cross-currency, privacy, cap, export and
  deletion), `tests/rls/quick_add_test.go`.
- **Reversibility:** high (one package and one migration; the extracted
  finance function is the same code as before).
  **Date:** 2026-11-28.

## ADR-072 Shopping Lists: access decided by one database function over live friendships and group membership; ticks are row-level idempotent updates; estimates store the Price Book's exact per-unit fraction; the purchase is recorded by the existing forms and linked idempotently

- **Context:** Shopping Lists (docs/WAVE4_FEATURES.md §4) are the first
  personal record shared with an open set of people: friends added one by
  one and the current members of a group. R3 requires that someone who is
  removed, leaves, is unfriended, blocked or leaves the group loses access
  at once while their ticks keep their name; the acceptance criteria
  require that two people ticking at once lose no tick, that estimates
  follow the Price Book's rule and update with a newer price, and that
  recording the purchase creates exactly one transaction even on retry.
  The list must not read anyone else's Price Book, and shopping must not
  import pricebook or budgets (ARCH-004).
- **Options considered:**
  1. Access: (a) a membership table maintained by the API, cleaned up by
     jobs when friendships or groups change; (b) one security-definer
     function that decides on every read from the owner, the member rows,
     `are_connected`, `is_blocked_between` and live `group_members`, plus
     triggers that delete friend memberships on unfriend and block.
  2. Ticks: (a) a versioned item edit; (b) a conditional one-row update
     (`… and ticked_at is null` / `is not null`) with the ticker's ID.
  3. Estimates: (a) computed on every read for every linked item by
     reading each linker's Price Book; (b) stored on the item, refreshed
     from the reader's own Price Book when they read the list, holding the
     exact per-unit fraction so a quantity or unit change by anyone
     recomputes it exactly.
  4. Finish: (a) Shopping Lists creates the transaction itself; (b) the
     client records it with the existing add-expense (or group
     add-expense) flow, prefilled, then links its ID; the link is
     idempotent by state with unique indexes on the linked IDs.
- **Decision:** 1(b), 2(b), 3(b), 4(b).
  - `montra.shopping_list_access(list, user)` is the only definition of
    access; RLS on lists, members and items uses it, so the API cannot
    drift from the database. Group access follows live membership of both
    the person and the owner. A friend membership is deleted by the
    unfriend and block triggers, so becoming friends again never restores
    access silently. `shopping_list_people` names everyone who can open a
    list right now (people on a shared list see each other's names).
  - A guard trigger keeps the list's settings, sharing and owner columns
    the owner's; another keeps a tick in the ticker's own name and a
    product link to the linker's own Price Book.
  - Ticks carry a kept name label (`ticked_by_name`), as do additions and
    who finished the list, so history stays readable after access ends.
  - Estimates: `pricebook.LastPricesInTx` answers the latest bought point
    in the list's currency with its exact per-unit price; the item stores
    numerator and denominator, the product unit and the pack size last
    bought; the total is computed with `domain/pricecalc` rules and rounded
    once. A link whose owner lost access is dropped and its last price kept
    as a typed estimate so totals do not jump.
  - Price points at finish go through `pricebook.AddShoppingPointInTx`, the
    same checks and insert as a price by hand, marked `shopping_list`.
  - Notifications: the outbox emits "changed" only when someone else could
    be told and has not been in 30 minutes; the worker writes a durable
    marker per list and person in the same transaction as the notification.
- **Consequences:** removing, unfriending, blocking and leaving a group take
  effect on the very next request with no job; access checks cost one
  function call per row (bounded by the owner and member indexes and the
  `shopping_lists_shared_with` candidate set). Concurrent ticks on
  different items never conflict; on the same item they converge and the
  first tick keeps its name. Another person's estimate can be at most as
  old as that person's last read of the list (stated: the estimate carries
  its price date). A retried finish never links twice and never adds a
  second price point; the add-expense form's own Idempotency-Key keeps the
  expense single.
- **Tests:** `tests/api/shopping_test.go` (estimates by unit and pack rules,
  typed override, other currency, newer price; access and 404 on every
  route; removed, left, unfriended, blocked and left-the-group; concurrent
  ticks and versions; finish idempotency and price points; caps; budget;
  notifications; export and deletion), `tests/rls/shopping_test.go`,
  `internal/shopping/estimates_test.go`.
- **Reversibility:** medium (one package, one migration; the triggers on
  `user_connections` and `user_blocks` are additive and drop with it).

## ADR-073 Money Health Check: measures computed on read through hooks with never-in-your-favour rounding; snapshots for people who opened it, immutable and figures only

- **Context:** The Money Health Check (docs/WAVE4_FEATURES.md §5) shows
  eight measures of the person's own money, each with its formula, inputs
  and band, with no hidden score (R1), thresholds the person can change
  (R2), a snapshot on the 1st of each month and on demand at most once a
  day (R3) and an optional monthly notice (R4). The acceptance criteria
  require each measure to equal its formula to the stated rounding, "not
  enough data" exactly when an input is missing, a threshold change to
  change only the band, and immutable snapshots that are exported and
  deleted with the account.
- **Options considered:**
  1. Inputs: (a) the package queries the other features' tables itself;
     (b) every input arrives through `healthcheck.Sources` hooks wired in
     `internal/app`, adapting each feature's own read-only reader.
  2. Rounding: (a) half-up to the places shown; (b) always round so the
     figure never looks better than it is (higher-is-better down,
     lower-is-better up), and band on the rounded figure.
  3. Who gets monthly snapshots: (a) everyone; (b) people who enabled a
     setting; (c) people who opened the health check at least once (before
     the month began).
  4. Snapshot content: (a) the full live answer including the records
     behind it; (b) figures, bands, thresholds, formulas, aggregate inputs
     and periods only.
  5. Months: (a) calendar months; (b) the person's month start day, as
     analytics' named months use.
- **Decision:** 1(b), 2(b), 3(c), 4(b), 5(b).
  - Readers added (additive, read-only): `analytics.CashFlowInTx` (the
    `/analytics/cash-flow` totals for a window, so transfers, refunds and
    the reimbursement view match analytics exactly),
    `finance.AccountBalancesInTx`, `finance.SpendingCategoriesInTx`,
    `finance.RecordsActivityInTx`, `recurring.BillDuesInTx`,
    `cards.HealthCardsInTx`. Existing readers reused:
    `budgets.RecentOutcomes`, `loans.OpenLoansInTx`,
    `forecast.CardAccountsInTx` (a loan on a credit card account is a card
    EMI, counted once in the card's minimum due, the same rule as the
    forecast and the loans planner), `insurance.CoverOnRecordInTx`. A nil
    hook makes its measures "not enough data" (`source_unavailable`).
  - With integer thresholds, ⌊x⌋ ≥ T ⇔ x ≥ T and ⌈x⌉ ≤ T ⇔ x ≤ T, so the
    band of the shown figure is the band of the exact fraction (proved by a
    random test against `big.Rat`); all arithmetic is integer (`math/big`).
  - Opening (`GET /health-check`, a measure's history, saving a snapshot)
    upserts `health_check_activity`; the hourly `health_check.snapshots`
    job saves the month's snapshot for people whose first open was before
    the local month began, from the 1st (a missed run catches up later in
    the month). Someone who never opened it gets nothing stored. The notice
    is a separate opt-in (`notify_monthly`, off by default) with its own
    notification category.
  - Snapshots: one row per snapshot with `measures` and `headline` jsonb;
    unique per (person, local month) for monthly and per (person, local
    day) for manual (409 `health_snapshot_saved_today`); an update trigger
    refuses every change, even the worker's; the API role inserts only
    manual snapshots for itself and cannot delete.
  - Thresholds are stored as overrides only, so `is_default` is exact and a
    measure returns to the rule of thumb by being left out. Settings are
    versioned like every other settings row.
  - No separate fair-use cap: the once-a-day rule bounds manual snapshots
    (≤ 366 a year) and the job adds 12; settings rows are bounded by
    accounts and categories.
- **Consequences:** the health check never disagrees with analytics,
  budgets, bills, loans, cards or insurance, because it uses their own
  code; any change there applies here. A figure shown at a band edge can
  look surprising (29.995 % debt load shows 30.00 % and is good; 30.001 %
  shows 30.01 % and is watch) but is never optimistic. Computing on read
  costs a handful of indexed queries per open (four cash-flow windows, the
  budget outcomes of active budgets, three months of bill occurrences).
  History is bounded to the newest 200 snapshots per list.
- **Tests:** `internal/domain/healthcalc/healthcalc_test.go` (every
  formula's worked examples, every band boundary, each "not enough data"
  reason, threshold validation, rounding against `big.Rat`),
  `tests/api/health_check_test.go` (a worked example of all eight measures
  end to end, thresholds changing only bands, liquid choices, refusals,
  another person's records never counted, once-a-day and monthly snapshots
  with the opt-in notice, export and deletion), `tests/rls/health_check_test.go`
  (owner-only, choices pointing only at own records, immutability).
- **Reversibility:** high (one package, one migration, additive readers).

## ADR-074 Weekly Review: tasks are providers that reuse the linked screen's own read path; a finished week counts for the week sharing four of its days; reviews are immutable except the note

- **Context:** The Weekly Review (docs/WAVE4_FEATURES.md §6) lists what needs
  attention in the person's records, each task with a count and a link to
  the right screen and filter; tasks appear and disappear exactly with their
  counts and tick themselves at zero; "not this week" is kept per week; one
  review per week, finished idempotently with a snapshot and an optional
  private note, immutable except the note (R3); a streak of weeks finished
  in a row that follows the week boundaries in the person's time zone,
  including a week-start change; an optional reminder with no counts.
  Acceptance: every task count equals the count on the screen it links to.
- **Options considered:**
  1. Task counts: (a) the package counts the other features' tables itself
     (approximations drift from the screens); (b) every task is a
     `weeklyreview.TaskProvider` wired in `internal/app` that calls the same
     service query the linked screen's API uses, with the same filter, via a
     small additive read-only `…CountInTx` / `…InTx` in that feature.
  2. Screens that had no matching filter: (a) link to the unfiltered screen
     and accept a different count; (b) add a small additive query filter to
     that screen's list API and pass it through on web and mobile, with a
     "Filtered: … · Show all" notice.
  3. Week identity after a week-start change: (a) the stored week start
     only (Monday reviews never match Sunday weeks: the streak breaks); (b)
     the date the review was finished (consecutive weeks can skip a week
     after a change); (c) the current-setting week that shares at least four
     of the stored week's seven days, i.e. the week containing its fourth
     day.
  4. Ticking: (a) only tasks with a count are listed (a task vanishes when
     done); (b) a per-week "seen" mark so a task that had something to do
     earlier this week is listed as done with count 0.
- **Decision:** 1b, 2b, 3c, 4b.
  - Providers (`internal/app/weeklyreview_wiring.go`):
    `finance.CountTransactionsInTx` (the `GET /transactions` filter and
    joins) for `uncategorized_transactions` (`uncategorized=true&type=expense,income`)
    and `old_pending_transactions` (`status=pending&to=today−7`);
    `finance.TransferSuggestionCountInTx` (the suggestion list, extracted
    into `transferSuggestionsInTx`); `receipts.CountInTx` (the list
    predicate shared as `listWhere`); `insights.CountInTx` with the new
    `subtype` filter of `GET /insights`; `recurring.Service.BillCountInTx`
    with the new `due_within_days` filter of `GET /bills`;
    `budgets.Service.CountInTx` with the new `near_limit` filter of
    `GET /budgets` (active, 80 % or more of the period's limit);
    `subscriptions.Service.CountInTx` with the new `renews_from`/`renews_to`
    filter of `GET /subscriptions` (trial and active, next renewal in the
    review week); `goals.Service.CountInTx` with the new `pace=behind`
    filter of `GET /goals` (active, target date, forecast `on_track` false,
    via the extracted `forecastInTx`); `lendborrow.Service.WaitingForMeInTx`
    (the summary's `waiting_for_me`, extracted into `summaryInTx`);
    `claims.CountInTx` (view `open`, the Claims screen's default);
    `forecast.Service.SummaryInTx` (`OpenPlannedPastDue`, `LowDays`),
    computed once per review through `weeklyreview.Memo`. The week in
    numbers is `analytics.WeekNumbersInTx` (the analytics scope, cash-flow
    and category code). Every provider is nil-guarded; a feature not used
    answers 0 and adds no task.
  - Week maths is pure (`internal/domain/reviewcalc`): local calendar dates
    (UTC-midnight values) from `now.In(tz)`, so a DST change never makes a
    week other than seven days. `CountsFor(start, weekStart)` = the week
    containing `start + 3`. Overlap ≥ 4 days ⇔ |Δstart| ≤ 3 ⇔ the fourth day
    is inside, so each finished week counts for exactly one week, and
    consecutive finished weeks land on consecutive weeks under any week
    start. The streak is the run ending with the current week, or with the
    previous week while the current one is open. Finishing is refused when
    a stored review already counts for the current week (also after a
    change), backed by the unique (person, week start) index and a
    per-person advisory lock. An edge: changing the week start mid-week to
    one that puts the finished week's fourth day in the coming week makes
    that review count for the coming week, so the current one can be
    finished; documented and tested.
  - Finishing is idempotent through `Idempotency-Key`
    (`idempotency.Run`, op `weekly_review.finish`); a second finish with a
    new key answers 409 `week_already_reviewed`; a stale `week_start` 409
    `review_week_changed`. The snapshot is the listed tasks
    `[{code, count, status}]`. A trigger refuses any update except the note,
    `note_updated_at`, `version` and `updated_at`; the API role cannot
    delete reviews, marks or settings.
  - "Seen" and "not this week" marks are per (person, week start, task)
    and are written by the review reads; marks older than ten weeks are
    removed by the reminder job. A week-start change mid-week starts a new
    week key, so that week's skips and ticks start over.
  - Reminder: `weekly_review.reminders` every 15 minutes, on the chosen
    weekday at or after the chosen quarter-hour local time until that day
    ends; at most once per person per week (`last_reminded_week` under a
    row lock plus the notification dedupe key); never for a finished week;
    category `weekly_review`; text "Your weekly review is ready".
- **Consequences:** every count agrees with its screen by construction,
  and a change to a screen's rules changes the task with it; the review
  costs one read per provider (the forecast once). The five new list
  filters are additive query parameters (omitted, the lists behave as
  before) and are shown on both clients with a way back to the whole list.
  Reads write marks (the review runs in a read-write RLS transaction).
- **Tests:** `internal/domain/reviewcalc/reviewcalc_test.go` (every week
  start, IST and New York/London around DST, missed weeks, a week-start
  change both ways and mid-week, reminder due times),
  `tests/api/weekly_review_test.go` (data for every task and each count
  equal to its linked screen's API with the same filter; appear, tick and
  skip; idempotent and once-a-week finishing; the streak across a missed
  week and a week-start change; the note versioned; the week in numbers
  equal to `/analytics/cash-flow`; the reminder once a week with no counts;
  privacy, export and deletion), `tests/rls/weekly_review_test.go`
  (owner-only, immutability, one per week).
- **Reversibility:** high (one package, one migration, additive readers and
  filters).
