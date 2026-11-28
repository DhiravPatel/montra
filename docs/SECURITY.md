# Montra — Security

Scope: controls implemented in code and the policies they enforce. The
threat model lives in `docs/THREAT_MODEL.md`; incident handling in
`docs/INCIDENT_RESPONSE.md`.

## Reporting a vulnerability

Email the address configured as `SECURITY_EMAIL` (placeholder
`security@montra.example` until the owner sets a real contact). Do not open
public issues for vulnerabilities.

## Identity and sessions (ADR-002)

- Passwords: Argon2id (m=64 MiB, t=3, p=2, 16-byte salt, 32-byte key);
  minimum 10 characters, maximum 128; checked against a small embedded
  list of common passwords; never logged.
- Access tokens: 256-bit opaque, SHA-256 hashed at rest, 15-minute TTL.
- Refresh tokens: 256-bit opaque, rotated on every use; reuse of a
  superseded token revokes the session and records a security event.
- Web: `HttpOnly; Secure; SameSite=Lax` cookies + double-submit CSRF token
  for unsafe methods. Mobile: bearer access token in memory; refresh token
  in Keychain/Keystore.
- MFA: TOTP (RFC 6238, SHA-1, 6 digits, 30 s, ±1 step) with secrets
  encrypted using AES-256-GCM under `DATA_ENCRYPTION_KEY`; 10 single-use
  recovery codes stored hashed.
- Login throttling: per-email-hash and per-IP failure counters in
  PostgreSQL (durable across instances); progressive delay and temporary
  lockout; generic error messages that never reveal whether an email
  exists.
- Email verification and password-reset tokens: 256-bit, hashed, single
  use, 24 h / 1 h expiry; reset revokes all sessions.
- Passkeys (WebAuthn, AUTH-014, `github.com/go-webauthn/webauthn` v0.18.2):
  relying party ID and origins from `AUTH_PASSKEY_RP_ID` /
  `AUTH_PASSKEY_ORIGINS` (default: the web app); Android app origins
  (`android:apk-key-hash:…`) are matched exactly. Discoverable credentials
  and user verification preferred, attestation `none`. Ceremony state is a
  single-use row (`webauthn_challenges`, 5-minute TTL, token hashed) bound
  to the account for registration and re-authentication. Only the public
  key, counter, AAGUID, transports and flags are stored
  (`webauthn_credentials`, owner-only RLS; no worker access). A counter
  that does not increase refuses the sign-in and records
  `passkey_sign_count_regression` (critical). A passkey sign-in is
  phishing-resistant and counts as two-step verified. Registration and
  removal need recent re-authentication and send a security alert; the last
  sign-in method cannot be removed.
- Google sign-in (OIDC code flow with PKCE S256, AUTH-014): off unless
  `AUTH_GOOGLE_CLIENT_ID/SECRET` are set. `state` and `nonce` are 256-bit,
  stored hashed (`oauth_states`, 10-minute TTL, single use); the PKCE
  verifier is encrypted with the data key. Web flows are bound to an
  HttpOnly `montra_oauth` cookie (login-CSRF protection); app flows keep the
  state in memory and only finish flows they started. ID tokens are
  verified against Google's JWKS (RS256; discovery and keys cached, fetched
  through the `auth.google` circuit breaker): issuer, audience, expiry,
  nonce, and `email_verified` must be true. A Google identity never
  merges silently into an existing account with the same email: the owner
  signs in with the password and links from Security (recent re-auth).
  The issuer can be replaced only in development and test (fake provider).

## Authorization

- Every handler resolves the authenticated user from the session; client
  supplied owner IDs are ignored.
- Services check resource ownership/role explicitly; PostgreSQL RLS
  policies (transaction-local `montra.user_id`) provide defense in depth.
- Group membership never grants access to personal records.
- Support/admin roles have no default access to private financial data.
- Shared budgets expose only aggregate snapshots to members; shared goals
  hide other members' ledger references and honor each member's
  contribution visibility (amounts, percent only, hidden).
- Rows addressed to another user (notifications, deliveries) are written
  only by the worker: the API role's RLS on `notifications` is owner-only,
  so a request can never plant a notification in someone else's inbox
  (ADR-028).
- Recurring occurrences can be deleted by the API role only while they are
  open and unlinked (`app_ro_delete`); posted, paid, skipped and linked
  occurrences are history. Bills, subscriptions and goals cannot be deleted
  by the API role (archive/cancel instead).
- Groups: non-members get 404 for every group resource; members read and
  write group rows through RLS (`is_group_member`), admins administer
  (`is_group_admin`); settlements, expense comments, revisions, disputes and
  activity cannot be deleted by the API role. Personal records linked to
  group activity are visible only to their owner, and other members' linked
  records are changed only by the worker (ADR-036).
- Social privacy (ADR-037): other users' `users` rows are never visible to
  the API role; discovery and relationship lookups go through SECURITY
  DEFINER helpers that require an identity, honour blocks both ways and
  return only the minimal profile (name, username, avatar). Blocks are not
  disclosed (missing-user 404). Invitation link tokens are stored hashed,
  shown once and accepted only from request bodies (ADR-038).
- Communities (ADR-041/042/044): content is plain text cleaned of
  invisible/bidi characters, payment secrets are refused, links are public
  https only; moderators act only on community content and membership;
  staff-only platform sanctions; guard triggers stop self-promotion,
  self-unbanning and undoing moderator decisions at the database level;
  challenge progress is private unless shared and never monetary.
- AI (ADR-012/045): off unless configured and consented; read-only tools
  executed as the caller (RLS), minimal redacted context, untrusted text
  fenced, structured outputs validated, numbers verified against tool
  output, no write tools; receipts and PDF statements need explicit
  consent and per-import opt-in; the provider key lives only in backend
  configuration and is never sent to clients.
- Notifications (ADR-047): Web Push posts only to HTTPS endpoints on an
  allowlist of browser push services (no arbitrary outbound URLs). Push
  payloads are end-to-end encrypted (RFC 8291) and carry no financial
  details. Subscriptions and tokens are encrypted at rest. Unsubscribe
  tokens are HMAC-signed, expire, travel in the URL fragment and cannot
  turn off security/account email.
- Integrations (ADR-016/048):
  - No provider is enabled, and Montra never collects bank passwords, UPI
    PINs, OTPs or CVVs.
  - The OAuth state is random, stored hashed, bound to the user and
    single-use. Provider tokens are encrypted with per-connection AAD and
    never returned.
  - Webhooks are verified by the adapter (HMAC and timestamp window),
    deduplicated, quarantined when invalid (401) and size and rate
    limited.
  - The API role can only insert into the webhook inbox. It queues work
    through a SECURITY DEFINER helper that accepts only verified, waiting
    events.
  - Disconnect revokes consent and tokens and can delete imported data.
- Matrix: `docs/AUTHORIZATION_MATRIX.md`; RLS: `docs/RLS_POLICY_MATRIX.md`.

## Transport and HTTP hardening

- HTTPS terminated by the hosting platform; HSTS header in production.
- Security headers on every response: `Content-Security-Policy` (API:
  `default-src 'none'`), `X-Content-Type-Options: nosniff`,
  `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`,
  `Permissions-Policy`, `Cache-Control: no-store` for API responses.
- Strict CORS allow-list from `CORS_ALLOWED_ORIGINS`; credentials only for
  listed origins.
- Request body limit (default 1 MiB JSON; uploads limited per file kind),
  read/write/idle timeouts, per-request context timeout.
- Rate limiting: per-IP and per-user token buckets; stricter limits on
  auth, AI, OCR, import and export endpoints. The buckets live in memory in
  each API process (separate instances do not share them); durable
  brute-force defenses (failed sign-in counters) are stored in PostgreSQL.
  `AUTH_DEV_RATE_PER_MINUTE` relaxes the auth bucket for local e2e runs and
  is refused outside development and test. `TEST_HOOKS_ENABLED` (end-to-end
  test hooks such as ending a Think Twice wait now, the caller's own items
  only) is likewise refused outside development and test, and the hooks are
  never in the contract.

## Data protection

- Money stored as integers; no secrets or financial payloads in logs
  (slog redaction of known sensitive keys).
- Provider tokens and MFA secrets encrypted with AES-256-GCM; key rotation
  supported via key IDs (`DATA_ENCRYPTION_KEYS` keyring).
- Never collected: bank passwords, UPI PINs, OTPs, card CVVs/PINs, full
  card numbers (validation rejects card-number-like and CVV fields).
  Receipt payment hints keep at most the last four digits of any number
  (spaces, dashes and dots between digits ignored), in the API and in a
  database trigger (migration 000022).
- Files: content-sniffed type allow-list, size limits, checksum
  verification, randomized internal names, no user-controlled paths,
  `Content-Disposition: attachment` downloads, short-lived signed URLs.
- Upload malware scanning (JOB-001, optional, `FILE_SCAN_CLAMD_ADDR`):
  completed uploads are streamed to ClamAV (clamd `INSTREAM` over TCP)
  by the `files.scan` job and are not served or accepted by any consumer
  until clean (409 `file_scan_pending`). Infected files are quarantined,
  never served (409 `file_infected`), audited and recorded as a
  `file_malware_detected` security event; files that cannot be scanned
  stay unservable (`file_scan_failed`). A database guard (migration
  000035, `files_scan_guard`) lets only the worker record verdicts: the
  API role cannot set `clean`/`infected`/`error`, make a file `ready` while
  its scan is required, or release a quarantined file. With scanning off
  files are marked `skipped`. Signature names are reduced to a safe
  character set before they are stored or logged.
- Contact discovery (FRND-003, migration 000038): clients send SHA-256
  hashes of normalized contacts, never contacts; the API re-hashes them
  with the `SOCIAL_CONTACT_HASH_KEY` pepper (HMAC-SHA256) before storing
  the user's own two hashes or comparing a submitted list, which is then
  discarded. Owner-only RLS on `user_contact_hashes` plus a SECURITY
  DEFINER match function (returns user ids and minimal profiles, never
  hashes) keep the API role from scanning the table. Residual risk: phone
  numbers have low entropy (a national numbering plan is enumerable), so
  unpeppered hashes would be reversible; the pepper is the protection and
  must be handled like the encryption keys. Rotating it invalidates every
  stored hash, which are re-derived when people next use the feature.
- Money Map (§3.40, ADR-054, migration 000049): every typed field, the
  letter, request notes and snapshots are AES-256-GCM encrypted under a
  separate **key purpose**, `money_map`: `crypto.Keyring.Derive` turns
  each `DATA_ENCRYPTION_KEYS` key into HKDF-SHA256(key, "montra/money_map/v1")
  under the same key ID, so rotation works as for the base keys and no
  other purpose (integration tokens, MFA secrets) can open map content,
  nor the reverse. The associated data is `money_map:<kind>:<row id>`, so
  ciphertext cannot be moved between rows. No new secret is provisioned.
  Idempotency records keep a keyed fingerprint (`Keyring.Fingerprint`)
  and the new row's ID only; audit changes name what changed, never
  values; notifications use fixed safe texts; logs carry routes and codes
  only (tested with the production logger at debug level). Map content is
  never served by staff or admin endpoints. Free text is refused when it
  looks like a password, PIN, OTP, CVV, net-banking ID, full account, card
  or policy number, Aadhaar (Verhoeff-checked) or PAN
  (`domain/moneymap.Secret`, `textsafe.Aadhaar`, `textsafe.PAN`; any run
  of 9 or more digits unless it is a +-prefixed phone number, a date or an
  amount grouped like one; the phone field alone also takes exactly 10
  digits); references keep 4 characters. The text is folded before the
  check, so digits of other scripts (Devanagari, fullwidth), no-break or
  thin spaces, other dashes, underscores, dot- or slash-separated groups,
  invisible characters and Hindi labels hide nothing (ADR-054 amendment
  2026-11-19). Records pulled from Montra are
  not checked where they are saved, so every preview, snapshot and PDF is
  masked with `domain/moneymap.Mask` (numbers keep their last 4, passwords
  and IDs go whole; stored copies again on read), and the owner's preview
  says so. Contacts have no table access: narrow
  SECURITY DEFINER functions return or change only the caller's own
  contact row and copy, and nothing they can read depends on map content;
  they enforce the 30-day block, the caller's own request before a waiting
  period, blocks, and a copy's own accepted contact row themselves
  (migration 20261119000074), and return a contact-safe state (no sign of
  check-ins under way).
  Adding, changing or removing contacts, saving release rules, sharing now
  and denying a request need a recent re-authentication (two-step
  verification when it is on). Threats: docs/THREAT_MODEL.md "Money Map".
- CSV/XLSX exports escape formula-leading characters (`= + - @ \t \r`).
- Subscription cancellation links must be `https://` URLs without
  whitespace or markup; Montra never follows them server-side.
- Imports never evaluate formulas or macros: XLSX cells are read from
  cached values only; statement files are parsed only by the worker under
  row/column/cell/size and zip-expansion limits; raw rows are never logged.
- Receipt payment hints keep at most the last four digits of any long digit
  run; extraction candidates never become financial data without review.

## Tracing redaction (OPS-004)

Tracing is off by default. When on, spans contain no personal data,
amounts, emails, tokens, SQL parameters or query strings:

- Only Montra's own instrumentation creates spans (no third-party
  auto-instrumentation): server spans use the route template
  (`/api/v1/files/{fileId}/content`), never the raw URL or query string
  where signed tokens live; database spans record the statement kind and
  table only (never SQL text or arguments); outbound HTTP, SMTP and clamd
  spans record the host only; job spans record type, attempt and outcome
  code, never payloads. Headers, bodies, user IDs, IPs and user agents are
  not recorded. Errors are recorded as stable codes (error code,
  SQLSTATE, `timeout`), never messages.
- An export-time filter (`backend/internal/platform/tracing/redact.go`)
  keeps only allowlisted attribute keys, replaces any string value that is
  not a plain identifier (anything with `@`, `?`, `=`, `&`, `%`, quotes) with
  `[redacted]`, and drops span events and link attributes. Adding a key to
  the allowlist is a security review decision.
- Baggage is not propagated; incoming `traceparent` is continued but a
  caller's sampled flag cannot force tracing (the configured ratio
  decides); trace context is not sent to third-party providers.
- Tests: `TestSpansNeverCarryTokensOrEmails` (in-memory exporter; a request
  with a token and an email in its query and body, an outbound call and a
  failing query) and `TestTracingRedactsRealRequests` (real API flows:
  registration, sign-in, queries, downloads, jobs and outbox).

## Secrets management

- No secrets in source control. `.env*` files are git-ignored except
  `*.example` templates containing placeholders only.
- Production secrets are injected by the hosting platform; the backend
  validates presence and format at startup and refuses to start in
  `production` with development adapters (`local_disk`, `dev_mailbox`).
- `SOCIAL_CONTACT_HASH_KEY` (contact discovery pepper, 32 bytes base64) is
  required whenever `SOCIAL_CONTACT_DISCOVERY_ENABLED=true` and must never
  be given to clients or logged; the development value in `.env.local` is
  a throwaway.

## Supply chain

- Go modules pinned via `go.sum`; `govulncheck` in CI; npm lockfile with
  `pnpm audit`; pub lockfile; secret scanning (gitleaks) in CI.
- PDF text shaping uses `github.com/go-text/typesetting` (pure Go port of
  HarfBuzz, BSD-3-Clause OR Unlicense, pinned v0.3.5; ADR-068). It only
  shapes person-entered text with Montra's own fonts; it never parses a
  font from outside. The fonts (Noto Sans, Noto Sans Devanagari, SIL OFL
  1.1) are compiled into the binary from files whose release URLs and
  SHA-256 checksums are recorded in
  `backend/internal/reports/render/fonts/README.md`; nothing is downloaded
  at run time.

## Security testing

- Static: gosec (golangci-lint), govulncheck, gitleaks, `pnpm audit` and
  the web bundle secret scan run in `.github/workflows/ci.yml`.
- Dynamic: OWASP ZAP (baseline scan of the web build and an API scan driven
  by the OpenAPI contract, authenticated as a throwaway user) runs in the
  `dast` job of `.github/workflows/e2e.yml` against the throwaway stack on
  the runner's loopback. High alerts fail the job, Medium alerts warn;
  `ops/zap/rules.tsv` lists the justified ignores.
- Manual: scope, methodology, rules of engagement, severity/SLA table and
  the retest process are in `docs/PENTEST_PLAN.md`.

## Status

See `docs/REQUIREMENTS_TRACEABILITY.md` (SEC-*, PRIV-*) for implementation
and verification status of each control.
