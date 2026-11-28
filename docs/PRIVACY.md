# Montra — Privacy

How Montra handles personal data (spec §3, §12, §20B). This is an
engineering description for the owner and reviewers, not the user-facing
privacy policy (the owner publishes that; `GET /legal` serves its
version). Retention periods are owner decisions (ADR-021).

## Principles

- **Free and minimal.** Every feature is free, and Montra collects only
  what a feature needs. There is no advertising, data sale or third-party
  tracking.
- **Owner-only by default.** Financial records are visible only to their
  owner. Sharing is explicit: household-shared accounts, group expenses
  and goal/budget collaborators. Enforcement is server-side plus RLS
  (docs/AUTHORIZATION_MATRIX.md, docs/RLS_POLICY_MATRIX.md).
- **No credential collection.** Montra never asks for bank passwords, UPI
  PINs, OTPs or CVVs, never reads SMS or notifications and never initiates
  payments. User content containing payment secrets is refused.
- **Consent before optional processing.** Consents are versioned rows in
  `user_consents` with grant and revocation times.

## Consents

| Consent | Enables | Default | Revocation effect |
|---|---|---|---|
| `terms`, `privacy_policy` | using the service (versioned) | required at sign-up | — (account deletion instead) |
| `ai_processing` | AI assistant, summaries, suggestions | off | AI turns off; history can be cleared |
| `ai_receipt_processing` | AI reading of receipt images | off | receipts stay manual |
| `marketing_email` | product news email | off | recorded only: Montra sends no marketing email today |
| `product_analytics` | anonymous usage counts (see "Product analytics" below); mirrored by the `analytics_opt_in` preference, one setting | off | the app stops sending immediately; nothing is stored per user, so there is nothing to delete |
| `location` | storing a location text on transactions | off | location can no longer be saved |
| `contacts_discovery` | being found by people who have your email or phone number, and searching your own contacts the same way (see "Contact discovery" below); version 2026-11-16 | off | your stored hashes are deleted at once; you can neither be found nor search (both ways) |
| `push_notifications` | push delivery | off | recorded only: push needs the OS/browser permission and a registered endpoint, which the user removes in settings |
| `integration` | one provider connection (purpose, scope, expiry) | per connection | sync stops; tokens deleted; optional data deletion |
| `money_map_release` | Money Map release rules: up to 3 trusted contacts may receive a read-only copy of the sections chosen for them after an inactivity period, three unanswered check-ins and a waiting period you can deny (docs/FEATURES.md §3.40); version 2026-11-18 | off; recorded when the release rules are first saved (`PUT /money-map/release-settings` with `consent_version`), never granted on its own | automatic release turns off at once; a pending release is cancelled by the next scan; copies already shared stay until you revoke them |

Discovery by username is a separate profile setting (off by default).
Blocks hide people both ways.

## Contact discovery

"Find friends from your contacts" (FRND-003) matches people who already
have each other's details without any address book reaching Montra.

- **Consent, both ways.** Only people who gave the `contacts_discovery`
  consent at version 2026-11-16 are stored, matched or allowed to search.
  Consents to the earlier wording ("recorded only") were withdrawn by
  migration 000038 and do not count. The consent text (web and mobile, en
  and hi) states what is hashed, what is stored, that matching is
  two-sided, how to withdraw, and that contacts are not uploaded or kept.
- **What leaves the device.** The app normalizes each contact in memory
  (lowercase email; E.164 phone number using the account country, India
  by default) and sends SHA-256 hashes only, at most 500 per call. The web
  portal uses the Contact Picker API where the browser has one (Chrome on
  Android), otherwise pasted text or a CSV read in the browser; the mobile
  app asks for read-only contacts permission only after consent and a tap
  on Find, and keeps nothing.
- **What is stored.** Per consenting user, at most two rows in
  `user_contact_hashes`: `HMAC-SHA256(pepper, SHA-256(identifier))` of
  their verified account email and of the phone number they entered in
  their profile (`profiles.phone_number`, E.164). The pepper is
  `SOCIAL_CONTACT_HASH_KEY`, held only by the API. Client hashes are never
  persisted; the submitted list is compared in one transaction and
  discarded. The only record of a search is an audit event with counts
  (hashes sent, people matched): never a hash, never who matched.
- **Phone numbers are unverified.** Montra sends no SMS; the number is
  "the number you entered". It is shown to its owner only, and used only
  through its hash. Removing it removes the hash.
- **Who is found.** A match returns the minimal profile (display name,
  avatar, and the username only if that person also opted into username
  discovery) of active, consenting people; blocks hide both ways and the
  searcher never matches themselves. Nobody is told that they matched
  unless a friend request is sent.
- **Keeping hashes current.** Hashes are (re)derived on consent grant, on
  phone number changes and whenever the person uses the feature; database
  triggers delete the email hash when the email changes or stops being
  verified, and every hash when the account stops being active. Consent
  withdrawal and account deletion delete them. Exports include the
  consent record, the phone number (profile) and which identifier kinds
  are stored (`contact_discovery.json`, without the hashes).
- **Access control.** The API role sees only its own rows (owner RLS) and
  matches through `montra.match_contact_hashes` (SECURITY DEFINER), which
  returns user ids and minimal profiles, never hashes.
- **Residual risk.** Phone numbers have low entropy: an attacker holding a
  copy of `user_contact_hashes` could enumerate all numbers of a country
  in hours if the hashes were plain SHA-256. The server-side pepper is
  what prevents that; it must be treated as a secret of the same class as
  the encryption keys (docs/SECURITY.md). A searcher who already knows an
  identifier can learn whether its owner is on Montra with the feature
  on, which is the agreed effect of the consent; the daily cap (5 calls of
  500) bounds probing.

## Product analytics

First-party and aggregate only (PA-001, spec §16). There is no third
party, no analytics SDK and no tracking across sites or apps.

- **Consent.** Nothing is sent unless the person turns on "Anonymous
  usage counts" (onboarding or Privacy & data). The `product_analytics`
  consent (version 2026-11-13) and the `analytics_opt_in` preference are
  one setting: changing either changes the other. Consents given to the
  earlier wording, which said nothing was collected, were withdrawn on
  upgrade and do not count.
- **What is collected.** Only these events, each from a fixed list:
  - `screen_view`: the kind of screen, as a route template such as
    `/budgets/:budgetId`, never which budget, never a URL or query;
  - `feature_used`: a feature key such as `transaction_created`;
  - `onboarding_step`: an onboarding page and whether it was completed
    or skipped;
  - `error_shown`: an error code such as `NETWORK_ERROR`, never the
    message.
  Each batch also names the app version; the device type (web, Android,
  iOS) comes from the session.
- **What is never collected.** User or account IDs, amounts, merchants,
  names, notes, receipt text, search terms, group balances, location, IP
  addresses or exact times. The API refuses any other field, and route
  values with digits, emails, query strings or fragments.
- **How it is stored.** Each event adds 1 to a daily counter keyed by
  (UTC day, event, value, device type, app version) in
  `product_analytics_daily`, which has no user column. The session is
  used only to check the opt-in, inside the database function that adds
  to the counter. A per-person daily cap (300 events) is held in the API
  process's memory under a keyed hash for the current UTC day only; it
  is never written to the database or logs.
- **Who sees it.** Platform admins only, as daily totals; any total
  under 10 events is hidden so that no one can be singled out.
- **Retention.** Counters are deleted after 400 days.
- **Opting out.** Turning the setting off stops sending immediately
  (the app drops anything queued before the server answers). Nothing is
  stored per user, so there is nothing to delete. Totals already counted
  stay, because they cannot be linked to anyone.

## Data inventory

| Category | Examples | Where | Purpose | Retention |
|---|---|---|---|---|
| Identity | email, password hash (Argon2id), display name, username | `users`, `user_credentials`, `profiles` | sign-in, profile | until account deletion |
| Security | sessions (user agent, hashed IP), login attempts, security events, MFA factors (encrypted) | identity tables | account protection | sessions 90 d after end; login attempts 2 d; security events 1 y (configurable) |
| Financial records | accounts, transactions, budgets, goals, bills, subscriptions | finance and planning tables | the product | until the user deletes them or the account; voided transactions kept for audit until account deletion (ADR-021 amendment) |
| Documents | receipts, statements, attachments | storage (Appwrite hosted, local disk in development); `files` metadata | evidence, imports | until deleted; abandoned uploads rejected after 24 h; raw statement cells cleared 180 d after an import finishes |
| Social | group expenses, settlements, comments, friend links, community posts | social tables | shared features | while the group/community exists; anonymized after the author's deletion |
| Contact discovery | optional profile phone number (E.164, unverified); peppered hashes of the verified email and phone number, with consent | `profiles.phone_number`, `user_contact_hashes` | being found by people who have your details (FRND-003) | until the consent is withdrawn, the identifier changes or the account is deleted; the lists people match against are never stored |
| AI | conversations, messages, usage counts (no prompts in `ai_usage`) | AI tables | assistant | 90 d (configurable) or until cleared |
| Notifications | in-app items, delivery state, push subscriptions (encrypted) | notification tables | alerts | until deleted; push endpoints removed when gone or on deletion |
| Integrations | consent, encrypted tokens, sync runs, webhook inbox (encrypted payloads) | integration tables | provider sync | tokens until disconnect; sync runs 180 d; webhook events 30 d |
| Exports and reports | generated files | storage + `data_exports`, `reports` | user downloads | 7 d (configurable) |
| Operations | request logs without bodies or personal values; metrics | logs, Prometheus | reliability | per hosting log retention (owner) |
| Product analytics | daily event counters (no user reference) | `product_analytics_daily` | product improvement, with consent | 400 d |
| Tax Saver | deduction entries per financial year (descriptions, INR amounts, dates, at most the last 4 characters of a reference; never PAN or Aadhaar: refused in every text field), proof files, decisions on pulled loans and holdings, a locked year's snapshot, generated rent receipts (tenant, landlord and property as typed; the landlord PAN line is blank) and proof packs, reminder markers | `tax_saver_*` tables, `files` (purposes `tax_proof`, `tax_saver_export`) | the tracker the person keeps (§3.47) | until the person removes them or deletes the account; generated documents expire like other exports (7 d, configurable); proofs follow the storage allowance |
| Money Map | sections, entries and the letter (encrypted, never passwords or full numbers), trusted contacts, release rules and state, requests (notes encrypted), copies for contacts (encrypted; text that looks like a full number or a password masked), access log | `money_map*` tables | the "if something happens to me" handover the person set up (§3.40) | until the person deletes them or the account; a copy revoked is wiped at once; after account deletion a **released** map's release copies stay with their contacts for **90 days**, then are purged (`money_map.purge`); a map that was not released (and any copy shared now) is deleted with the account |

## User rights

- **Access and export.** `POST /me/export` requires recent
  re-authentication. It builds a ZIP of JSON sections covering every
  personal table: profile, preferences, consents, sessions, security
  events, finance, files metadata, receipts, imports, reconciliation,
  planning, groups (own shares and payments), social, communities,
  challenges, notifications, AI history, insights, reports, search history,
  audit events and integration connections. It is downloadable through a
  signed, expiring link. The `money_map` section holds your own map
  (decrypted) and, as someone's trusted contact, the people who named you,
  the requests for access you made (with your own note) and your views and
  downloads of copies, never anything of their map.
- **Correction.** Every record is editable by its owner. Edits are
  versioned and audited.
- **Deletion.** `POST /me/deletion-request` requires confirmation and
  recent re-authentication, and discloses consequences and retained
  records before it is accepted. It can be cancelled during the 7-day
  grace period. The worker then:
  1. asks integration providers to revoke access;
  2. revokes sessions, push endpoints and integration tokens;
  3. purges stored files;
  4. transfers or archives groups (ADR-022);
  5. deletes personal records;
  6. deletes Money Map: a released map's release copies stay with the
     contacts it was released to for 90 days, then are purged; everything
     else of the map goes, and the person's own copies as someone's
     contact go too;
  7. anonymizes community content, group shares and settlements
     ("Deleted member"), security records and audit records;
  8. notifies the original address.
- **Objection and restriction.** Optional processing can be revoked at any
  time through consents and preferences. Security and account emails are
  the only notifications that cannot be turned off.

## Processing safeguards

- **Encryption.**
  - TLS in transit (HSTS in production).
  - Application-level AES-256-GCM, with key IDs for rotation, for MFA
    secrets, push subscriptions, integration tokens and webhook payloads.
  - Database and storage encryption at rest are provided by the hosts.
- **Logs** never contain request bodies, amounts, merchants, descriptions,
  tokens or email addresses. IPs are hashed with a salt. Client logging
  follows the same rule.
- **AI**
  - Off unless the owner configures a provider and the user consents.
  - Requests carry the minimum context, redacted.
  - The model's tools are read-only and run as the user.
  - Prompts and answers are not logged; usage is counted (ADR-012, ADR-045).
  - The provider is disclosed in the consent text.
- **Notifications** carry safe summaries only, without amounts or
  merchants. Web Push payloads are end-to-end encrypted, and unsubscribe
  links carry signed tokens in the URL fragment.
- **Files.**
  - Private by default, served only through signed, expiring URLs after
    an ownership check.
  - Uploads are checked for size and content type.
  - No public links to receipts.
- **Integrations.** No provider is enabled until legal and security review
  (ADR-016). The India Account Aggregator flow needs FIU registration and
  compliance review first.

## Subprocessors

This is the draft list for the published privacy policy. It is derived from
the configuration in `backend/.env.example`: a provider receives personal
data only when its setting is filled in. The owner still has to add each
provider's legal entity, hosting region and data processing agreement, and
publish the final list (PRIV-004).

| Provider | Purpose | Personal data it receives | Turned on by | Local default |
|---|---|---|---|---|
| Supabase (PostgreSQL) | Primary database | All account and financial records, protected by row-level security | `DATABASE_URL` | Local PostgreSQL |
| Appwrite | File storage | Uploaded receipts, statements, attachments, avatars, exports and their thumbnails | `APPWRITE_ENDPOINT`, `APPWRITE_PROJECT_ID` | Local disk adapter |
| Vercel | Hosts the web app's static files | IP address and request metadata in its access logs; no API data | Deployment choice | Not used |
| Email provider (any SMTP service) | Verification, security, reminder and digest emails | Email address, display name, email content | `EMAIL_PROVIDER=smtp`, `SMTP_*` | Dev mailbox, nothing sent |
| Google Firebase Cloud Messaging and Apple Push Notification service | Phone push notifications | Device token, notification id, deep link and category; no amounts or text from records | `FCM_PROJECT_ID`, `FCM_CREDENTIALS_FILE` | Off (`not_configured`) |
| Browser push services (Google, Mozilla, Apple, Microsoft) | Web push notifications | Push subscription endpoint and an end-to-end encrypted payload (RFC 8291) | `VAPID_*` | Off |
| Google (sign-in) | Optional "Sign in with Google" | Google returns the verified email and account id after the person chooses Google | `AUTH_GOOGLE_CLIENT_ID`, `AUTH_GOOGLE_CLIENT_SECRET` | Off |
| Anthropic | AI features | Only with explicit AI consent; AI features are deferred and off | `ANTHROPIC_API_KEY` | Off |
| European Central Bank | Reference exchange rates | None: Montra downloads public rates and sends no user data | `FX_PROVIDER=ecb` | Manual rates |
| Malware scanner (ClamAV `clamd`) | Scans uploads | Uploaded file contents. A subprocessor only if hosted by a third party; self-hosted by default | `FILE_SCAN_CLAMD_ADDR` | Off (files marked skipped) |
| Tracing collector (OpenTelemetry) | Performance tracing | Request timings and ids; spans carry no record contents | `OTEL_EXPORTER_OTLP_ENDPOINT` | Off |

Bank and Account Aggregator providers are not listed: no integration is
enabled until legal review (ADR-016, PRIV-006).

## Owner decisions still open

- Final retention periods (ADR-021), including whether voided
  transactions should be purged with a separately kept anonymized audit
  record.
- The hosting region, and each subprocessor's legal entity, region and
  data processing agreement (draft list under **Subprocessors**) for the
  published policy.
- Age limits and regional requirements (DPDP Act 2023 for India, and
  GDPR if EU users are targeted) — needs legal review.
