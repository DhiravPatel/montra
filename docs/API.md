# Montra — API Conventions

The contract is generated from the Go handlers (ADR-005) and committed at
`contracts/openapi/montra.v1.json`. Regenerate with
`cd backend && go run ./cmd/openapi -out ../contracts/openapi/montra.v1.json`;
CI and `go run ./cmd/openapi -check` fail on drift. Web types
(`web: pnpm gen:api`) and Dart models (`mobile: dart run tool/gen_api.dart`)
are generated from that file and have their own drift checks.

## Base path, versioning, clients

- Base path `/api/v1`. Breaking changes require `/api/v2`; v1 evolves only
  additively.
- Every request should send `X-Montra-Client: web | android | ios` and
  `X-Client-Version`. Web sessions use HttpOnly cookies; mobile clients
  receive tokens in the response body and send `Authorization: Bearer`.
- Cookie-authenticated unsafe requests (POST/PUT/PATCH/DELETE) must send
  `X-CSRF-Token` (value from `csrf_token` in auth responses or the readable
  `montra_csrf` cookie).
- Every response carries `X-Request-ID`; the same value appears in
  `meta.request_id` or `error.request_id`.

## Envelopes

Success: `{"data": …, "meta": {"request_id", "timestamp", "next_cursor?"}}`.
Lists that paginate return `meta.next_cursor`; pass it back as `cursor`.

Error: `{"error": {"code", "message", "details": [{"field", "message"}], "request_id"}}`.
`message` is safe to show; `details[].field` uses `body.<field>`,
`query.<field>` or `path.<field>`. Clients branch on `code`, never on
`message` text or on the status alone.

## Money, dates, numbers

- Amounts in requests are exact decimal strings (`"1234.50"`) in the
  currency's minor-unit precision; responses return
  `{"amount_minor": 123450, "amount": "1234.50", "currency": "INR"}`.
  Floats are never accepted or returned for money.
- `GET /currencies` lists supported ISO 4217 codes with their exponent.
  Retired currencies (e.g. BGN, replaced by EUR on 2026-01-01) stay valid
  for history but have `selectable: false` and are rejected for new
  accounts, budgets, goals, subscriptions, recurring rules and preferences.
- Calendar dates are `YYYY-MM-DD` in the user's (or the record's) IANA time
  zone; instants are RFC 3339 UTC.
- Percentages are basis points (`percent_bp`, 10000 = 100 %).

## Idempotency and concurrency

- Financial writes require `Idempotency-Key` (8–128 chars, client
  generated). Retrying with the same key and body returns the original
  result with `Idempotent-Replayed: true`; the same key with a different
  body returns `IDEMPOTENCY_CONFLICT`; a retry while the first request is
  still running returns `IDEMPOTENCY_IN_PROGRESS`.
- Creates that a retry could duplicate take the key too: accounts,
  transactions (including transfers, refunds, duplicates and balance
  adjustments), bills, recurring rules, group expenses and settlements,
  receipts, statement imports, and payment-style actions (bill
  mark-paid, recurring occurrence actions, subscription payments, goal
  contributions, import confirm, receipt to transaction). The contract
  marks each of these with a required `Idempotency-Key` header parameter.
- Editable records carry `version`; updates must send it and get
  `VERSION_CONFLICT` when it is stale (reload and reapply).
- `PATCH` changes only the fields sent (budgets, bills, recurring rules,
  subscriptions, goals). A list sent replaces the whole list (`[]` empties
  it). Text fields are cleared with an empty string; other optional
  fields (references, numbers) are removed by naming them in `clear`
  (for example `"clear": ["payment_account_id"]`). Sending a value and
  clearing the same field is rejected.
- Lifecycle changes use explicit actions (`POST /bills/{id}/pause`,
  `resume`, `archive`, `restore`; the same for budgets, with `DELETE`
  archiving). An action that does not apply to the current status returns
  `DOMAIN_RULE_VIOLATION` with code `invalid_status_transition` and
  params `from` / `to`.

## Rate limits

`RATE_LIMITED` (429) and `LOGIN_THROTTLED` (429) include `Retry-After`
(seconds). Limits are fair-use protections, never paid tiers.

## Error codes

The `code` field is a closed enum in the contract (`ErrorObject.code`).

| Code | HTTP | Meaning / client action |
|---|---|---|
| `VALIDATION_ERROR` | 422 | Input invalid; show `details` per field |
| `BAD_REQUEST` | 400 | Malformed request |
| `UNAUTHENTICATED` | 401 | Access token missing/expired: refresh once (single shared refresh), retry once; if refresh fails, sign in |
| `MFA_REQUIRED` | 401 | Sign-in needs the second step (`mfa_token`), or re-auth needs a code / recovery code. Do not refresh |
| `MFA_CODE_INVALID` | 401 | Wrong code for a still-valid sign-in attempt; let the user retry |
| `MFA_CHALLENGE_EXPIRED` | 401 | Sign-in attempt expired or used up; start sign-in again |
| `REAUTH_REQUIRED` | 401 | Sensitive action needs recent re-authentication (`POST /auth/reauthenticate`), then retry. Do not refresh |
| `EMAIL_NOT_VERIFIED` | 403 | Offer to resend verification |
| `ACCOUNT_LOCKED` | 403 | Account locked; contact support / reset password |
| `FORBIDDEN` | 403 | Authenticated but not allowed |
| `CSRF_FAILED` | 403 | Missing/invalid CSRF token; re-read it from the session and retry once |
| `CONSENT_REQUIRED` | 403 | Feature needs a consent (e.g. location, AI) |
| `NOT_FOUND` | 404 | Missing or not visible to the caller (no existence leaks) |
| `CONFLICT` | 409 | State conflict (e.g. occurrence already handled) |
| `VERSION_CONFLICT` | 409 | Stale `version` |
| `IDEMPOTENCY_CONFLICT` | 409 | Key reused with a different request |
| `IDEMPOTENCY_IN_PROGRESS` | 409 | Same key still processing; retry later |
| `DUPLICATE` | 409 | Would duplicate a record or double-count a payment/contribution |
| `GONE` | 410 | Link/token expired or already used |
| `PAYLOAD_TOO_LARGE` | 413 | Body or file too large |
| `UNSUPPORTED_MEDIA_TYPE` | 415 / 422 | File type not allowed (422 when detected content differs from the declared type) |
| `DOMAIN_RULE_VIOLATION` | 422 | Business rule (e.g. refund above original, withdrawal above saved) |
| `RATE_LIMITED` | 429 | Wait `Retry-After` seconds |
| `LOGIN_THROTTLED` | 429 | Too many failed sign-ins; wait `Retry-After` or reset the password |
| `TIMEOUT` | 504 (499 if the client cancelled) | Retry later |
| `INTERNAL_ERROR` | 500 | Unexpected; report `request_id` |
| `SERVICE_UNAVAILABLE` | 503 | Dependency down; retry later |
| `STORAGE_UNAVAILABLE` | 503 | File storage not configured/unavailable (also while its circuit breaker is open) |
| `PROVIDER_UNAVAILABLE` | 503 | External provider (captcha, AI, FX, integrations) unavailable, including while its circuit breaker is open; retry later |
| `FEATURE_NOT_CONFIGURED` | 503 | Optional integration not configured in this environment |

Three different codes share HTTP 401 on purpose (`UNAUTHENTICATED`,
`MFA_*`, `REAUTH_REQUIRED`): only `UNAUTHENTICATED` triggers a token
refresh.

## Auth endpoints notes

- Passwords: 10–128 characters (servers may be configured stricter), not a
  common password, not containing the email's local part, at least four
  distinct characters. Policy errors name the submitted field
  (`body.password` on register, `body.new_password` on reset/change).
- `POST /auth/refresh` accepts an empty body for web (cookie) sessions;
  mobile sends `{"refresh_token": …}`.
- `POST /auth/reauthenticate` accepts `password` plus `code` or a single-use
  `recovery_code` when two-step verification is on.
- A fresh sign-in counts as a re-authentication for the re-auth window.
- Captcha (`TURNSTILE_SECRET_KEY`) must stay disabled until the clients
  ship the widget.
- `GET /auth/providers` says which optional sign-in methods are on
  (`google`, `passkeys`); clients hide the Google button when it is false.
- Passkeys (AUTH-014): `POST /auth/passkey/options` returns
  `{challenge_id, options}` (WebAuthn request options in JSON form, binary
  fields base64url). Without a session the challenge is anonymous and
  discoverable (no email needed; an optional `email` hint narrows
  `allowCredentials`); with a session it is bound to the account and used
  for re-authentication. `POST /auth/passkey` takes `{challenge_id,
  credential}` (the `PublicKeyCredential.toJSON()` form) and answers like
  `/auth/login`; the session is `mfa_verified` (no TOTP step). Challenges
  are single use and expire after 5 minutes; a used or expired one answers
  401 `MFA_CHALLENGE_EXPIRED`; an unknown, foreign-origin or
  counter-regressed passkey answers a generic 401 `UNAUTHENTICATED`
  (the regression is recorded as `passkey_sign_count_regression`). Failures
  count against the per-network sign-in throttle (`LOGIN_THROTTLED`).
- Passkey management: `POST /me/passkeys/registration-options` then
  `POST /me/passkeys {challenge_id, credential, nickname}` (both need recent
  re-authentication; 409 `passkey_limit` at 10, `passkey_exists`),
  `GET /me/passkeys`, `PATCH /me/passkeys/{id} {nickname}`,
  `DELETE /me/passkeys/{id}` (re-auth; 409 `last_sign_in_method` when it is
  the account's only way in). Another user's passkey answers 404.
- `POST /auth/reauthenticate` also accepts `{passkey: {challenge_id,
  credential}}` instead of a password (options from
  `POST /auth/passkey/options` with the session); accounts without a
  password get 401 `REAUTH_REQUIRED` for a password attempt.
- Google (AUTH-014, off unless configured; endpoints answer 404 then):
  `POST /auth/google/start {intent: sign_in|sign_up, …}` returns
  `{authorization_url, state, expires_at}` (web also gets an HttpOnly
  `montra_oauth` cookie binding the browser to the flow); `sign_up` needs
  the same consents as `/auth/register`. The browser returns to
  `<WEB_APP_URL>/auth/google/callback?code=…&state=…`, whose page (or the
  app) posts `POST /auth/google/callback {code, state}`. Answers:
  `authenticated` / `mfa_required` (like sign-in), `link_required` (an
  account with that verified email exists and is not linked: never merged
  silently; sign in with the password and link from Security),
  `registration_required` (unknown email on the sign-in intent), `linked`.
  Errors: 410 `GONE` (state expired, used or not this browser's), 401
  `UNAUTHENTICATED` (code, PKCE, nonce or audience rejected), 422
  `provider_email_unverified`, 409 `oauth_client_mismatch` (started in the
  app, finished in a browser or the reverse), 503 `PROVIDER_UNAVAILABLE`.
- Linking: `POST /me/identities/google/start` (re-auth) then the same
  callback; `GET /me/identities`; `DELETE /me/identities/google` (re-auth;
  409 `last_sign_in_method` without a password or passkey; 409
  `identity_already_linked` when the Google account belongs to another
  Montra account). `UserDTO` carries `has_password` and `passkey_count`.

## Social and groups notes

- **Discovery:** `GET /users/search?q=` finds a person only by their exact
  username (case-insensitive, a leading `@` ignored, 3+ characters);
  partial usernames find nobody. Only people who opted into username
  discovery are found: `discoverable_by_username` is off for new accounts
  (existing accounts keep their setting). The users section of
  `GET /search` follows the same rule. Results carry only display name,
  username, avatar and the caller's relationship. Blocked users look
  absent (404) to both sides. `PATCH /me {"username"}` also ignores a
  leading `@`. Social actions share the `social` rate limit (burst 15,
  ~30/min per user).
- **Friend requests:** `POST /friend-requests` answers 409 `CONFLICT` with
  `already_friends` or `request_pending` (you already asked them). If they
  already asked you, their request is accepted instead (201, `status:
  accepted`). The addressee's `allow_friend_requests` applies
  (`requests_closed`). The notification opens `/friends?tab=requests`.
- **Contact discovery (FRND-003):** `GET /social/contacts/discovery`
  reports whether the deployment has it on (`available`), whether you hold
  the `contacts_discovery` consent at its current version
  (`consented`, `consent_version` = `2026-11-16`), your profile
  `phone_number` and which of your identifiers can match (`findable_by`:
  `email`, `phone`), plus the limits (`max_hashes` 500, `daily_limit` 5,
  `remaining_today`). Reading it also refreshes your own stored hashes.
  `POST /social/contacts/match {"hashes": [...]}` takes 1–500 SHA-256
  hashes (64 hex characters each) of normalized contacts (lowercase email;
  E.164 phone number with the account country's code, India by default)
  and returns the minimal profile of every consenting, active, non-blocked
  person who matched, each with `matched_by` (`email` | `phone`) and your
  `connection` state, so clients can show "Add friend", "Request sent" or
  "Friends". Contacts themselves must never be sent; the server re-hashes
  every hash with a secret key (`SOCIAL_CONTACT_HASH_KEY`) before
  comparing, stores none of them, and records only the counts (sent,
  matched) in the audit log. Errors: 403 `CONSENT_REQUIRED` without the
  consent (both to search and to be found; withdrawing it deletes your
  hashes at once), 503 `FEATURE_NOT_CONFIGURED` where
  `SOCIAL_CONTACT_DISCOVERY_ENABLED` is false, 422 `hash_invalid` on
  `body.hashes[i]`, 429 `RATE_LIMITED` with `Retry-After` after five
  requests in 24 hours; the `social` rate limit applies too. Matched
  people are not told unless you send a request.
  `PATCH /me {"phone_number"}` stores an optional number as E.164 (422
  `phone_invalid` when it cannot be read; `""` removes it); it is not
  verified and is shown only to its owner.
- **Blocks and mutes:** `GET /blocks` and `GET /mutes` list your own
  blocks and mutes, newest first, with `created_at` and a cursor
  (`cursor`, `limit` ≤ 200, `meta.next_cursor`/`has_more`). People you
  blocked show their display name and username only. Profiles returned
  for a person (search, friends, requests, these lists) carry `muted` and
  `blocked_by_me` (your own actions; being blocked is never disclosed).
  Muting an unknown user answers 404.
- **Invitation links:** the token is returned once on creation and must be
  sent in a body (`POST /group-invitations/preview` / `accept` with
  `{"token": …}`), never in a URL path or query. Put it in the link's
  fragment (`https://…/join#token=…`). The preview returns `group_id`,
  `group_name`, `group_type`, `member_count`, `invited_by` (display name;
  username only when that person is discoverable or connected to you),
  `already_member` and `requires_approval`. Accepting a link answers 200
  with the group, or 202 with a pending join request when the group has
  `require_join_approval` (off by default; the admins approve it, and the
  request carries `invitation_id`). Username invitations are addressed to
  one person and always join directly; they are accepted or declined by
  ID. `POST /groups/{id}/members` and `kind: username` invitations take a
  `username` (people who opted into username discovery) or a `user_id`
  (your friends, even with discovery off); anyone else answers 404.
  Invitations carry `invitee` and `invited_by` minimal profiles. Links
  between people who blocked each other answer 410.
- **Group settings:** `PATCH /groups/{id}` changes only the fields sent
  (`""` clears text and dates); `version` is required. Every group in
  `GET /groups` carries `my_net`, the caller's balance (the same value as
  `my_net` in `GET /groups/{id}/balances`).
- **Non-members** get `404` for every group resource (existence is not
  disclosed).
- **Expenses:** `POST /groups/{id}/expenses` is idempotent. `split_method`
  values: `equal`, `exact` (participant `value` = amount), `percentage`
  (`value` = percent, up to 2 decimals, total exactly 100), `shares`
  (`value` = whole-number weight), `itemized` (`items[].shared_by`; total −
  item sum is shared in proportion to item subtotals). Payers default to the
  caller paying everything and must sum to the amount. Omitted members are
  excluded. Updates (`PATCH`) send the full expense with `version`; history
  is kept (`revisions`). Splits are exact in minor units with deterministic
  remainders. `GET /groups/{id}/expenses` pages newest first (`cursor`,
  `limit` ≤ 200, `meta.next_cursor` / `has_more`) with the filters
  `status`, `from` / `to`, `payer_user_id` and `category_key`
  (`uncategorized` for none).
- **Foreign currency:** send `original_amount`, `original_currency` and
  either `fx_rate` (`fx_rate_source: manual`, the default) or
  `fx_rate_source: lookup` (Montra's rate for the expense date, as
  `GET /fx/convert?policy=historical`; 422 `fx_rate_unavailable` without
  one). `amount` may be left out: it is original × rate rounded half away
  from zero and returned. Expenses carry the rate's real `fx_rate_source`
  (`manual`, `ecb`, `provider`) and `fx_rate_at`.
- **Balances:** `GET /groups/{id}/balances` returns per-member paid, share,
  confirmed settlements, `net` (positive = is owed), pending reported
  payments, `original_debts` and `simplified`. Only confirmed settlements
  count. Both debt views add up to the same totals as the balances.
- **Removed members:** an admin may remove a member with an open balance
  (leaving needs a zero balance, `balance_open`). Their records stay: the
  balance remains in balances, debts, suggestions and reports
  (`member_status: removed`), anyone can record a settlement with them,
  and a payment to them is confirmed by an admin on their behalf.
- **Settlements:** `POST /groups/{id}/settlements` (idempotent; `state`
  `paid` by default or `proposed`) and the actions `mark-paid` (payer),
  `confirm` (payee), `dispute`, `void` (reason required), `record` /
  `unlink` (your own account record) and `correct` (idempotent; voids the
  original and links the new one). Every action sends the settlement's
  `version`. Montra never initiates payments; `verification` is
  `user_reported`.
- **Coded conflicts (409 `CONFLICT`):** `already_member`,
  `join_request_pending`, `invitation_used`, `group_archived`,
  `group_not_archived`, `expense_deleted`, `expense_already_recorded`,
  `settlement_voided`, `settlement_not_proposed`,
  `settlement_not_confirmable`, `settlement_not_disputable`
  (`params.status`), `settlement_already_recorded` and
  `occurrence_already_handled` (`params.status`).
- **Personal records:** `payer_account_id` (create) or
  `POST …/expenses/{expenseId}/my-record` records your payment in your own
  account; only your share counts as your spending. Linked records change
  only through the group and follow later edits automatically.
- **Recurring shared bills:** `/groups/{id}/recurring-expenses` (create
  with `Idempotency-Key`, a schedule, amount, split template and
  `auto_add`; edit name/amount/split with `version`; `pause`/`resume`/
  `stop`; per occurrence `add` (any active member; idempotent) and `skip`
  (creator or admins)). Calendar items for them have `kind: group_expense`
  and `group_id`.
- **Activity:** `GET /groups/{id}/activity` events have an enumerated
  `kind` and a `summary` of parameters (codes, IDs and names members
  typed; never amounts or sentences).
- **Export:** `GET /groups/{id}/export` returns `text/csv` named
  `<group>-expenses-YYYY-MM-DD.csv`.
- **Notification links:** group notifications open `/groups`,
  `/groups/{id}`, `/groups/{id}/settings` (join requests),
  `/groups/{id}/recurring`, `/groups/{id}/expenses/{expenseId}` or
  `/groups/{id}/settlements/{settlementId}` (IDs only).
- **Destructive actions:** `DELETE /groups/{id}` requires `confirm=true` and
  settled balances; it also revokes open invitations.
- **Payers:** a single payer may leave `amount` out; the server makes it
  the whole amount (for a foreign-currency expense, the derived
  `original_amount × fx_rate`), so clients never convert money. Several
  payers each send an amount. A rate that converts to less than the group
  currency's smallest unit is 422 `converted_too_small` on
  `body.original_amount` with `params.currency`.
- **Dispute activity:** `dispute_resolved` / `dispute_withdrawn` summaries
  carry `target` and `target_type` (`expense` | `settlement`; absent on
  older events, which were always expenses).

## Communities, moderation and challenges notes

- Community text is plain text (render escaped). Fields are cleaned of
  control and invisible formatting characters; card numbers, CVVs, PINs,
  OTPs and passwords are refused (`VALIDATION_ERROR`). Resource links must
  be public `https` URLs.
- **Field detail codes (422 `VALIDATION_ERROR`):** every `details[]` item
  carries a stable `code` next to its English `message`, so clients can
  localize by code and fall back to the message. Text fields: `required`,
  `too_short` (`params.min`), `too_long` (`params.max`),
  `invalid_characters`, `contains_secret`; links: `too_many_links`
  (`params.max`), `insecure_link`, `link_required`; posts: `moderators_only`
  (verified guidance), `poll_mismatch`, `duplicate_option`, `too_few`
  (`params.min`), `must_be_future`, `invalid_parent`, `invalid_option`,
  `too_many`; communities: `invalid_topic` (`params.index`),
  `invalid_choice`, `self_not_allowed`; moderation: `reason_required`;
  challenges: `share_required`. Request-schema failures (the framework's
  "expected length >= 3", "expected required property version to be
  present", …) carry the same codes: `too_short`, `too_long`, `too_few`,
  `too_many`, `too_small`, `too_large`, `required` (`params.property`),
  `invalid_choice` (`params.allowed`), `invalid_format`, `invalid_type`,
  `unexpected_property`. The taken-URL-name conflict (409 `CONFLICT` on
  `body.slug`) carries `slug_taken`.
- `GET /communities/{ref}` accepts the ID or the URL name (slug).
  Invite-only communities are invisible to non-members (404).
  `CommunityDTO` carries `can_moderate` (the owner, moderators and Montra
  staff, who moderate everywhere while `my_role` stays `none`) and
  `version`.
- **Editing a community:** `PATCH /communities/{id}` changes only the
  fields sent (`name`, `description`, `rules`, `topics`, `visibility`
  (owner)) and must send the current `version` (409 `VERSION_CONFLICT`
  when stale). `description` and `rules` are cleared with `""`; `topics`
  replaces the list (`[]` empties it). Archiving, restoring and staff
  suspension also move the version.
- **Invitations:** link tokens are sent in bodies, never in URLs:
  `POST /community-invitations/preview` `{"token"}` shows the community
  (`community_id`, `community_name`, `slug`, `member_count`), who created
  the link (`invited_by`, minimal profile), the link's `status` (`active`,
  `used`, `declined`, `revoked`, `expired`), `expires_at`,
  `already_member` and `requires_approval` (always false: an invitation
  admits directly); `POST /community-invitations/accept` joins. Unknown,
  revoked, used or expired links answer 410 `GONE`; accepting as a member
  answers 409 `already_member` (also for a link that is already used or
  expired). Username invitations are accepted or
  declined by ID (`POST /community-invitations/{id}/{accept,decline}`;
  declining twice answers 409 `invitation_used`). Moderators list them
  (`GET /communities/{id}/invitations`, active ones unless
  `include_inactive=true`; tokens are never shown again) and revoke them
  (`DELETE /communities/{id}/invitations/{invitationId}`; 409
  `invitation_inactive` once used, declined, revoked or expired). Inviting
  a member answers 409 `already_member`. Invitation DTOs carry `kind`
  (`link` / `username`), `status`, `invitee`, `invited_by` and
  `created_at`.
- Posts: `POST /communities/{id}/posts` (kind `discussion`, `question`,
  `resource` with `link_url`, `poll` with `poll`). The feed
  (`GET /communities/{id}/posts`) sorts `new` / `top` / `active` with `q`
  and pages with a cursor: `limit` (≤ 50, default 20), `cursor`
  (`meta.next_cursor` of the previous page, for the same sort and query;
  another sort rejects it) and `meta.has_more`; `offset` (≤ 1000) is kept
  for older clients and ignored with a cursor. Poll votes
  (`POST /posts/{id}/poll/votes`) replace your previous vote; results are
  aggregate only. Posts and comments carry `my_reactions`; reacting
  (`POST /{posts,comments}/{id}/reactions`, `DELETE …/reactions/{kind}`)
  answers the counts plus `my_reactions`.
- **Post images (STOR-010):** upload each image with
  `POST /files/upload-intent` purpose `community_media` (JPEG, PNG or
  WebP by content, 15 MiB, private), then send `images: [{file_id,
  alt_text?}]` (≤ 4, in order; `alt_text` ≤ 300 characters of plain
  text, optional but encouraged) with `POST /communities/{id}/posts` or
  `PATCH /posts/{id}` (published posts only; a list replaces the images,
  `[]` removes them, leaving `images` out keeps them; images taken off
  are deleted). Deleting a post deletes its images (`files.delete`).
  Posts carry `images` (`file_id`, `position`, `alt_text`,
  `content_type`, `width`, `height`) and `image_count`; read each with
  `GET /files/{file_id}/access`. Visibility follows the post: published
  — whoever sees the community's content (not across blocks); hidden —
  the author and moderators/staff; removed — moderators and staff (the
  author receives `images: []` with `image_count`); deleted — nobody.
  `image_count > len(images)` means moderators withheld them.
  Moderator and staff report DTOs carry the reported post's `images`
  (`file_id`, `position`, `alt_text`). Codes: 422 `media_file_invalid`
  (not your `community_media` upload) `{file_id}`, 409 `media_not_ready`
  `{file_id, status}`, 409 `media_in_use` `{file_id, post_id?}`, 409
  `file_scan_pending` / `file_infected` / `file_scan_failed` while
  malware scanning has not passed the file; validation `too_many`
  (`params.max` 4) on `body.images`, `duplicate_image` on
  `body.images[i].file_id`, the text codes on `body.images[i].alt_text`.
  An upload whose Exif GPS or XMP still records a location is refused:
  422 `UNSUPPORTED_MEDIA_TYPE` with `details[0].code`
  `location_metadata` (clients strip metadata before uploading; the
  server refuses rather than rewrites).
- **Hidden content:** moderators and staff see the text of hidden
  comments in `GET /posts/{id}` (as its author does); other members never
  receive hidden comments. Removed and deleted content has no text for
  anyone.
- **Daily caps** (posts 20, or 3 in an account's first day; comments 300 /
  30; reports 20; communities 3; challenges 10; rolling 24 hours) answer
  429 `RATE_LIMITED` with `Retry-After` (seconds until the oldest counted
  action leaves the window) and `details[0].code` `daily_cap` with
  `params.resource`, `params.limit` and `params.retry_at` (RFC 3339).
  Duplicates answer `CONFLICT`.
- Reports: `POST /posts/{id}/reports` or `POST /content-reports` (any
  target; `/reports` is the report-export API); your reports:
  `GET /content-reports`. Moderators and staff also get `preview`,
  `open_reports`, `post_id` (comment reports) and `target_user_id` (the
  author of reported content, or the reported profile); reporters do not.
  Moderators: `/communities/{id}/moderation/{reports,actions,appeals}`;
  staff: `/moderation/{reports,appeals}` and `POST /moderation/actions`.
- **Staff action list:** `GET /moderation/actions` (support/admin) pages
  platform actions (those with no community: account sanctions, community
  suspensions, report dismissals) newest first with `cursor`, `limit`
  (≤ 200, default 50), `meta.next_cursor` / `has_more`, and filters
  `status` (`active`, `reversed`, `expired`), `action`, `target_type`,
  `target_id` and `target_user_id`.
- **Group reports** are resolved by staff with
  `POST /moderation/actions` `{"action": "dismiss_report", "target_type":
  "group", "target_id": …, "report_id": …}`; `dismiss_report` is the only
  action a group takes and the report is required.
- **Actions, appeals and outcomes:** action DTOs carry `appealable`,
  `appeal_until` (30 days after the action; absent when the action cannot
  be appealed or was reversed) and `appeal` (`{id, status, decision_note,
  decided_at, created_at}` of the latest appeal the caller may see).
  Reverse with `POST /moderation/actions/{id}/reverse`; appeal with
  `POST /moderation/actions/{id}/appeals`; decide with
  `POST /moderation/appeals/{id}/decide`. Appeal DTOs embed the action
  appealed against (`action`: `id`, `action`, `target_type`, `target_id`,
  `target_user_id`, `reason`, `expires_at`, `reversed_at`, `created_at`;
  `moderator_id` only in the moderator and staff views, never to the
  appellant). A second open appeal answers 409 `appeal_pending`; deciding
  a decided appeal answers 409 `appeal_already_decided`.
  What affected you: `GET /me/moderation` (with your appeal's state) and
  `GET /me/moderation/appeals`; the appellant is notified when an appeal
  is decided (`moderation_appeal_upheld` / `moderation_appeal_overturned`;
  `upheld` means the action stands, `overturned` that it was reversed).
- Challenges: `POST /challenges` (scope private / group / community; `public` only for staff),
  `join` with `share_progress` / `show_on_leaderboard`, daily
  `POST /challenges/{id}/progress` (re-sending a date corrects it).
  `ChallengeDTO` carries `group {id, name}` / `community {id, name}` (the
  name shows only to people who may see that group or community) and
  `version`. `GET /challenges` pages with `cursor`, `limit` (≤ 200,
  default 50) and `meta.next_cursor` / `has_more`, active challenges
  first, then by end date and title. `PATCH /challenges/{id}` (creator)
  changes only the fields sent (`title`, `description`, `rules`,
  `ends_on`, `leaderboard_enabled`; `""` clears a text) and must send the
  current `version` (409 `VERSION_CONFLICT`).
  `GET /challenges/{id}/leaderboard` (opted-in participants, percentages
  only) is mutual: a participant who has not chosen to appear on it
  answers 422 `leaderboard_opt_in_required`.

## AI and insights notes

- AI is optional. With the provider off, AI consent missing, AI turned off
  or the fair-use cap reached, `/ai/ask` and `/ai/report-summary` answer
  deterministically (`source: "deterministic"` with a `notice`).
- `PATCH /ai/preferences {"enabled": true}` needs the `ai_processing`
  consent (`POST /me/consents`); otherwise `CONSENT_REQUIRED` (403).
  Revoking the consent turns AI off.
- `/ai/ask` answers carry `facts` (value, source report, period),
  `estimates` (with basis), `suggestions` (always `requires_confirmation`
  unless the action is `none`), `limitations` and `safety_flags`
  (`unverified_fact_removed`, `unverified_number`, `advice_boundary`,
  `advice_removed`).
- Category suggestions are never applied; apply one with the normal
  transaction update. Duplicate checks never merge.
- Receipts are read by AI only when the client asks
  (`read_automatically: true` on create, or `POST /receipts/{id}/process`)
  and only with AI on plus `ai_processing` and `ai_receipt_processing`
  consents; PDF statements only with AI on, the consent and
  `allow_ai_extraction: true` on the import.
- There is no `/ai/jobs` endpoint (ADR-045). Insights:
  `GET /insights`, `POST /ai/insights/generate`,
  `POST /insights/{id}/actions`, `POST /insights/{id}/feedback`,
  `GET /insights/mutes`, `DELETE /insights/mutes`.
- **`GET /insights`** is a cursor page (`limit` 1–200, default 50;
  `meta.next_cursor` / `meta.has_more`): warnings first, then newest
  first. `all=true` includes dismissed, expected, resolved and muted.
- **Localization:** every insight carries `message_code` (the subtype, or
  a variant: `cash_flow_change_spending`, `cash_flow_change_income`,
  `cash_flow_change_both`, `recurring_amount_change_higher`,
  `recurring_amount_change_lower`), `message_params` (amounts as Money
  objects `{amount_minor, amount, currency}`; counts and `percent_bp` as
  numbers; names, dates `YYYY-MM-DD`, months `YYYY-MM` and IDs as strings)
  and `rule_code` for `evidence.rule`: `unusual_amount` →
  `amount_3x_median_above_p95`, `category_spike` →
  `month_to_date_above_3_month_average`, `new_merchant_large` →
  `first_at_merchant_2x_median_expense`, `possible_duplicate` →
  `same_account_amount_within_2_days`, `subscription_price_increase` →
  `recorded_price_change`, `missing_recurring_payment` →
  `overdue_recurring_occurrence`, `cash_flow_change` →
  `spending_up_25_or_income_down_20_vs_3_months`, `subscription_costs` →
  `active_subscriptions_normalized_monthly`, `unusual_frequency` →
  `4_in_7_days_and_3x_weekly_average`, `recurring_amount_change` →
  `latest_differs_10_from_median_of_6`, `repeated_budget_overspend` →
  `over_limit_2_of_last_3_periods`, `overlapping_subscriptions` →
  `2_renewing_subscriptions_same_category`, `category_above_median` →
  `last_month_30_above_3_month_median`, `recurring_bill_increase` →
  `latest_payment_5_above_previous`, `fees_paid` →
  `fees_category_last_3_months`. `title` and `body` stay English.
  Insights recorded before codes existed have no `message_code`.
- **Evidence amounts:** `evidence.amounts` holds every amount as a Money
  object under its evidence key (list entries such as `periods` carry
  their own `amounts`). The top-level `"1100.00 INR"` strings are
  deprecated and kept for compatibility.
- **Savings suggestions** (`kind: savings`; SAV-001) carry `savings`
  (absent on other kinds and on suggestions recorded before it existed):
  `projection` (`saving`; `saving_up_to`, an upper bound because only part
  may be avoidable; `cost`, cost visibility with no saving claimed),
  `monthly`, `horizon` (`[{months: 1|6|12, amount}]`) and `calculation`
  `{inputs, steps, rates, result, rounding}`. Every amount is a Money
  object in the suggestion's one currency. `inputs[]` is `{code, amount,
  ref?, params?}` with codes `subscription_price`, `period_overspend`,
  `month_total`, `usual_month_total`, `payment`, `previous_payment`;
  `steps[]` is `{code, op, operands, numerator?, denominator?, result,
  params?}` with ops `sum`, `subtract` (first − second), `multiply_ratio`
  (operand × numerator ÷ denominator, rounded half away from zero to the
  minor unit), `median` (odd count; an even count takes the lower middle
  value) and `minimum`, and codes `monthly_equivalent`, `total`,
  `monthly_total`, `saving`, `total_overspend`, `per_period_average`,
  `usual_month`, `increase`, `monthly_average`. The horizon for N months
  is the sum over `rates[]` (`{base, numerator, denominator, ref?}`) of
  base × N × numerator ÷ denominator, each rounded half away from zero, so
  a yearly price over 12 months is exactly that price. `assumptions[]` and
  `trade_offs[]` are `{code, params?}`. Assumption codes:
  `past_records_only`, `not_guaranteed` and `same_currency_only
  {currency}` (on every suggestion), `monthly_equivalent_from_billing_frequency`,
  `prices_as_recorded`, `no_price_changes`,
  `trial_counted_at_post_trial_price`, `future_periods_like_average
  {periods}`, `monthly_equivalent_from_budget_period {budget_period}`,
  `spending_kept_within_limit`, `overlap_by_category_only
  {category_name, category_id}`, `cancel_cheapest_only {name,
  subscription_id}`, `usual_is_median_of_months {months}`,
  `spending_returns_to_usual`, `earlier_amount_obtainable`,
  `increase_continues`, `monthly_equivalent_from_frequency {frequency,
  interval_count?, interval_unit?}`, `fees_continue_at_average {months}`,
  `fees_avoidable_unknown`. Trade-off codes: `stops_future_renewals_only`,
  `lose_access_to_service {name?}`, `cancellation_fees_unknown`,
  `spending_less_means_doing_without`,
  `raising_limit_instead_removes_prompt`, `services_may_differ`,
  `shared_plan_unknown`, `one_off_costs_may_explain {month}`,
  `switching_provider_effort`, `lower_plan_fewer_features`,
  `some_fees_unavoidable`, `may_need_balance_or_plan_change`. Suggestions
  never mention investments and are built only from the caller's records.
  The four opportunities added in round 9, with their `message_params`:
  `overlapping_subscriptions` (2+ renewing subscriptions in one category and
  currency; the saving is only the cheapest one's monthly equivalent;
  `count, category_name, monthly_total, cheapest_name, monthly, six_months,
  twelve_months`), `category_above_median` (last full month ≥ 30% and
  ≥ 1000 minor units above the median of the 3 months before, each with
  spending; skipped when normal for the time of year; `category_name,
  month, month_total, usual_month, months_compared, percent, percent_bp,
  monthly, …`), `recurring_bill_increase` (fixed-amount bill or recurring
  expense whose latest payment, within 35 days, is ≥ 5% above the one
  before; `name, amount, previous_amount, local_date, previous_date,
  increase, percent, monthly, …`) and `fees_paid` (2+ payments over the
  last 3 full months in an expense category named for fees, charges or
  penalties, never taxes; projection `saving_up_to`; `category_name, count,
  total, months_compared, from_month, to_month, monthly, …`).
  `subscription_costs` (projection `cost`) and `repeated_budget_overspend`
  (the amount over the limit averaged over every period compared, as a
  monthly figure from the budget period) carry the same block; the
  `subscription_costs` `yearly` param is now the exact 12-month horizon.
- **Seasonality** (ANOM-005): `unusual_amount`, `category_spike`,
  `cash_flow_change` (spending) and `category_above_median` compare with the
  same period in up to 3 earlier years once the caller has 12 months of
  history in that currency (counted from the first posted transaction in
  the currency). A candidate at most 25% above the same period earlier
  (an expense in the same category within 30 days of the same date; a
  category month or the month's spending) is normal for the time of year
  and is not recorded. Recorded insights that went through the check carry
  `seasonality {code, params}`: `no_seasonal_pattern`,
  `above_seasonal_pattern` (earlier years were also more than 25% above
  usual at this time, and this is more than 25% above that),
  `seasonal_history_insufficient` (`history_months`, `required_months`
  12; the rule behaves as before) and, on a cash-flow change reported for
  income only, `seasonal_pattern` (the spending rise was seasonal). Params:
  `years_compared`, `tolerance_percent`, `window_days`, `compared` and
  `reference` (Money), `reference_month`, `reference_months`,
  `reference_transaction_ids`. Currencies are always judged separately.
  `category_spike` fingerprints now include the currency.
- **Evidence references:** `evidence_refs` lists every record an insight
  cites as `{type, id}` (`transaction`, `subscription`,
  `subscription_event`, `recurring_rule`, `recurring_occurrence`, `budget`,
  `category`, `merchant`, `account`), each once, derived from the evidence,
  `message_params`, savings inputs and seasonal references. All are the
  caller's own. `savings` and `seasonality` are served as these typed
  fields, not inside `evidence`.
- **Feedback** is one answer per person per insight: sending
  `POST /insights/{id}/feedback` again updates it (and its `note`; an
  empty note clears it). The response is the insight, whose
  `my_feedback {feedback, note?, updated_at}` shows the current answer.
  The `expected` action records `expected` feedback the same way.
- **Mutes:** `GET /insights/mutes` lists `[{subtype, scope, created_at}]`
  (`scope` is the record ID the rule applies to, or `*`).
  `DELETE /insights/mutes?subtype=…[&scope=…]` requires `subtype` (422
  `query.subtype` when missing; 404 when no such rule), removes the rule
  and reopens the muted insights of that subtype that no remaining rule
  covers, returning `{subtype, scope, reopened, insights}`. The `reopen`
  action on a muted insight does the same for the rules that match it
  (its subtype with its scope or `*`), so that kind is detected again.

## Notifications and integrations notes

- **`GET /notifications/push-config`** → `{web_push: {available,
  vapid_public_key?}, fcm: {available}}`. `web_push.available` is false
  when the server has no VAPID keys (do not offer browser notifications);
  the key is the `applicationServerKey` to subscribe with. Only the public
  key is ever served. `fcm.available` is false when the server has no FCM
  credentials: the mobile app then says phone notifications are not
  available on this server instead of registering a token whose
  deliveries would only be recorded as `not_configured`.
- Push registration: `POST /me/push-endpoints` with `kind: "webpush"` and
  the browser's subscription JSON (HTTPS endpoint on a known push service,
  `p256dh` 65-byte point, 16-byte `auth`) or `kind: "fcm"` with a token
  (20–4096 characters) and a `device_label` (the mobile app sends the
  device model and app version, e.g. `Google Pixel 8 · Montra 1.0.0+1`).
  Other hosts get 422. FCM messages carry `data: {notification_id,
  deep_link, category}` only (the app re-reads the notification before
  showing or opening it), the Android channel `montra_default` and a
  per-category collapse key; an `UNREGISTERED` token disables the endpoint
  (`disabled_at`) and the person gets an in-app `system` notification
  (`push.device_unregistered`, deep link `/settings/notifications`). `DELETE /me/push-endpoints/{id}` removes one.
  `GET /me/push-endpoints` lists `[{id, kind, device_label?, created_at,
  last_used_at?, disabled_at?, current_session}]`, never the endpoint URL
  or keys.
- **Push endpoints belong to the session that registered them.** Signing
  out (`POST /auth/logout`), signing out everywhere, revoking a session
  (`DELETE /me/sessions/{id}`), a password change, refresh-token reuse
  and account deletion delete that session's endpoints, and expired
  sessions stop receiving. A shared browser therefore never keeps getting
  the previous person's notifications; after signing in again the client
  registers the browser again.
- **`PATCH /notifications/preferences`** changes only the fields an item
  sends: `enabled` and `digest` are both optional (an item with neither is
  422 detail code `required` on `body.items[i]`); a new group override starts from the
  category's saved preference. `digest` applies to the email channel.
- Digests: `PATCH /me/preferences {"email_digest": "daily" | "weekly" |
  "off"}` sets the account cadence; a per-category `digest` of `daily` or
  `weekly` overrides it for that category (`immediate` follows the
  account). Digests go out at 08:00 local time: daily ones every day,
  weekly ones on Mondays (a Monday digest carries both). High/critical and
  security/account emails are never held for a digest.
- `GET /notifications/unread-count` → `{unread}` (typed `UnreadCount`;
  the JSON is unchanged).
- **Deep links** (`deep_link`) are web routes carrying IDs only:
  `/planning/bills/{id}`, `/planning/recurring/{id}`,
  `/groups/{id}/recurring`, `/insights/{id}`, `/settings/moderation`,
  `/communities/{id}/settings` (join requests),
  `/communities/{id}/moderation` (reports), `/posts/{id}`,
  `/settings/privacy?export={id}` (export ready), `/help/requests/{id}`
  (support replies). The web keeps redirects for the old paths.
- `account/support_reply` is sent when Montra support replies on a request
  (title carries the reference only, never the message).
- Unsubscribe: optional emails link to `<web>/unsubscribe#token=...`. The
  page posts the token to `POST /notifications/unsubscribe` (no sign-in)
  and gets `{category, channel}`, or 410 for an invalid or expired link.
- Integrations (no provider is enabled; ADR-016/048):
  - `GET /integrations` returns providers with honest `status`
    (`available` / `not_configured` / `unavailable` + reason) and your
    connections.
  - `POST /integrations/{provider}/connect {"account_id", "consent_confirm":
    true}` returns `authorize_url`. Open it so the user approves at the
    provider; Montra never asks for bank credentials.
  - The provider redirects to `<web>/integrations/{provider}/callback`. The
    web page then calls `GET /integrations/{provider}/callback?state&code`
    signed in as the same user. 410 means the state is wrong, expired or
    already used.
  - `POST /integrations/{id}/sync` returns 202, or 409 while a sync runs
    and 422 when consent expired or the connection is revoked.
  - `GET /integrations/{id}/status` returns the connection plus its last 20
    runs (fetched/created/updated/skipped counts, error codes).
  - `DELETE /integrations/{id}?confirm=true[&delete_data=true]` revokes the
    connection; with `delete_data=true` it also voids imported
    transactions.
- Webhooks: `POST /webhooks/{provider}` takes the provider's signed raw
  body (≤ 256 KiB). It returns `202 {"status": "accepted" | "duplicate"}`,
  401 for an invalid/stale signature (the event is quarantined), and 404
  for an unknown provider.

## Search and support notes

- **`GET /search`**
  - Parameters: `q` (2–100 characters), `scope` (`all` or one section),
    `limit` (1–20 per section), `save` (default `false`: send
    `save=true` when the person submits the search, never while typing)
    and `sort` (`relevance`, default: names starting with the query
    first, then by name, transactions and posts newest first; `name`:
    alphabetical; `recent`: newest first).
  - Returns `transactions`, `merchants`, `accounts`, `groups`, `posts`,
    `users`, `goals`, `categories` (active), `bills` (not archived; name
    or provider), `subscriptions` (not cancelled; name or plan),
    `recurring_rules` (income, expenses and transfers that have not
    ended) and `budgets` (not archived). The planning sections are the
    caller's own records; every section contains only records the caller
    may see. Named hits are `{id, name, kind}` (`kind`: account type,
    group type, goal status, category kind, bill/subscription status,
    recurring rule kind or budget type).
  - `%` and `_` match literally.
  - Transactions match on **word prefixes** through the stored
    `transactions.search_document` (`tsvector`, `simple` configuration:
    description, notes and merchant name): `dinn` finds "Dinner with
    friends" and `tokai` finds a transaction at "Blue Tokai"; `inner`
    does not. The document is filled by a trigger on insert and on
    changes to those columns, and the hourly `search.index` job backfills
    rows without one (they match with `ILIKE` meanwhile) and follows
    merchant renames. The other sections use `ILIKE`.
  - Recent searches: `GET /search/recent` (last 20, each with its
    `scope`; every section can be remembered, the newer ones
    `wishlist_items`, `ious`, `gift_families`, `gift_events` and
    `owned_items` included) and `DELETE /search/recent`.
- **`POST /support/requests`** (signed in)
  - Body: `kind` (`support`, `bug`, `security`, `privacy` or `feedback`),
    `subject` and `body`.
  - Returns an 8-character `reference`, plus `message_count` and
    `last_message_at` for the thread.
  - Text that contains card numbers, PINs, OTPs or passwords is refused:
    422 `VALIDATION_ERROR` with `details[0]` `{field: "body.body", code:
    "contains_secret"}`. The limit is 10 requests per day: beyond it, 429
    `RATE_LIMITED` with `details[0].code: "daily_cap"`, `params` `{limit,
    window_hours, kind}` and a `Retry-After` header (seconds until the
    oldest counted request leaves the 24-hour window).
  - `GET /support/requests` lists your requests; `GET /support/requests/{id}`
    returns one.
- **Message thread:** `GET /support/requests/{id}/messages` lists
  `[{id, request_id, author_role: requester | staff, mine, body,
  created_at}]` oldest first; `POST /support/requests/{id}/messages
  {"body"}` adds one (201). The requester and Montra staff can read and
  post; anyone else gets 404. The same `contains_secret` refusal applies;
  requesters get 10 messages a day (`daily_cap`, `kind: "support
  messages"`); a closed request answers 422 `request_closed`. Staff
  replies notify the requester (`account/support_reply`, deep link
  `/help/requests/{id}`) without the text; every post is audited
  (`support_request` / `message_posted`) without the text.
- **`POST /support/contact`** (signed out) takes the same fields plus
  `contact_email` and an optional `captcha_token`. It uses the auth rate
  limit, refuses secrets with the same `contains_secret` code, caps each
  contact address at 10 requests a day (`daily_cap` with `Retry-After`)
  and returns `202 {reference}`.
- **Staff (`support` role):** `GET /support/queue` (security and privacy
  first) and `PATCH /support/queue/{id} {"status"}` (audited).

## Fair use, admin and comparison notes

- **`GET /limits`:** the fair-use limits, which are the same for everyone,
  plus your usage: storage allowance and used bytes, max upload size,
  import rows, support requests per day, rate limits per policy, deletion
  grace and download window. `note` is English; `note_code`
  (`fair_use_same_for_everyone`) localizes it. Uploads beyond the
  allowance return 422 `storage_quota_exceeded` with `params.used_bytes`
  and `params.quota_bytes`.
- **Privacy and legal:**
  - `GET /legal` (public) returns `terms_version`, `privacy_version` and
    `consents: [{type, version, required}]`, the current wording version
    of every consent type `POST /me/consents` accepts (`terms` and
    `privacy_policy` are `required`: accepted at sign-up, not revocable).
    Sending another version is 422 `consent_version_outdated` on
    `body.version` with `params.version` (the current one).
  - `GET /me/exports` lists your data exports newest first (`status`
    `queued | running | completed | failed | expired`, `file_id`,
    `expires_at`); a completed export whose download window passed reads
    as `expired` here and in `GET /me/export/{id}`.
  - `GET /me/deletion-request` keeps its English `consequences`,
    `retained` and `group_impact` and adds `consequence_codes` and
    `retained_codes` (same order) plus `group_impact_details:
    [{code: ownership_transfer | group_deleted, params: {group_id,
    group_name, outcome: ownership_transfer | deleted}, text}]`.
- **`GET /admin/usage?days=30`:** platform admins only. Aggregate counts
  and a daily series, never personal data.
- **Operator jobs (JOB-007), platform admins only** (`staff: admin`;
  users and support staff get 403 `FORBIDDEN`):
  - `GET /admin/jobs` (`admin-jobs-list`) pages jobs newest first
    (`cursor`, `limit` 1–200, default 50; `meta.next_cursor` /
    `has_more`). Filters: `status` (`queued`, `running`, `succeeded`,
    `failed`, `dead`, `cancelled`), `type` (exact, e.g.
    `notifications.deliver`), `from` / `to` (UTC creation dates,
    inclusive; `to` before `from` is 422 on `query.to`). Each job:
    `id, type, queue, status, priority, attempts, max_attempts,
    last_error_code?, user_scoped, cancel_requested, retryable,
    run_after, created_at, updated_at, started_at?, finished_at?`.
  - `GET /admin/jobs/{id}` (`admin-jobs-get`) → `{job, attempts:
    [{attempt, worker_id, outcome?, error_code?, started_at,
    finished_at?, duration_ms?}]}`, oldest attempt first; unknown → 404.
  - `POST /admin/jobs/{id}/retry` (`admin-jobs-retry`, `Idempotency-Key`
    required, `write` rate policy) re-queues a `failed` or `dead` job
    with at least one more attempt and returns the job (`status:
    queued`). Same key → the original result with `Idempotent-Replayed:
    true`. Any other status → 422 `DOMAIN_RULE_VIOLATION`
    `job_not_retryable` with params `status`, `from`, `to`. Audited.
  - Never returned: payloads, results, error messages, dedupe keys or
    the person a job acts for (`user_scoped` says only whether there is
    one). Error codes include `provider_circuit_open` (an open circuit
    breaker refused the provider call; see OPERATIONS.md).
- **Product analytics (PA-001): first-party, consent-gated, aggregate
  only.**
  - The opt-in is one setting: the `product_analytics` consent (current
    version `2026-11-13`, from `GET /legal`) and the `analytics_opt_in`
    preference mirror each other. `PATCH /me/preferences
    {analytics_opt_in: true}` grants the consent at its current version
    and `false` withdraws it; `POST /me/consents` / `DELETE
    /me/consents/product_analytics` set the preference. Consents to the
    earlier wording ("recorded only") were withdrawn by migration
    `20261113000034` and do not count.
  - `POST /analytics/events` (`analytics-events-record`, session
    required, `write` rate policy plus a per-person limit of a burst of
    20 batches then one per 3 s, 16 KiB body) takes
    `{app_version, events: [...]}` with 1–50 events. `app_version` is
    `MAJOR.MINOR.PATCH` (no build number). Each event has a `name` from
    a closed enum and exactly its own field:
    - `screen_view` + `route`: a route template from the client router,
      such as `/budgets/:budgetId`: `/` or at most 8 segments that are
      lowercase words with hyphens (at most 32 characters, no digits) or
      `:param` placeholders, at most 120 characters;
    - `feature_used` + `feature` (enum, for example
      `transaction_created`, `search_used`, `dashboard_layout_saved`);
    - `onboarding_step` + `step` (`welcome`, `privacy`, `region`,
      `income`, `goals`, `accounts`, `categories`, `notifications`) and
      `outcome` (`completed`, `skipped`);
    - `error_shown` + `code` (an `ErrorObject` code or `NETWORK_ERROR`,
      `UNKNOWN_ERROR`, `COOKIES_BLOCKED`).
    There is no field for a user ID, amounts, merchants, names, free text
    or timestamps, and unknown fields are refused. The client kind comes
    from the session, never the body.
  - A valid batch always answers **204 No Content**, whether it was
    counted or dropped (not opted in, or over the per-person cap of 300
    events per UTC day), so the answer never reveals the setting. Any
    invalid event refuses the whole batch with 422 `VALIDATION_ERROR` on
    `body.events[i].<field>`: `invalid_choice` (not in an enum),
    `required` (the event's field is missing), `unexpected_property` (a
    field of another event or an unknown field), `route_not_template`
    (IDs, digits, emails, query strings, fragments, URLs) or
    `invalid_format` (`body.app_version`). Bursting answers 429
    `RATE_LIMITED` with `Retry-After`.
  - Counted events add to daily counters keyed by (UTC day, event,
    dimension, client kind, app version). Nothing per person is stored.
- **`GET /admin/product-analytics?days=30&event=&split=false`**
  (`admin-product-analytics`, platform admins only; others 403):
  `{window_days, from, to, threshold, suppressed_buckets, truncated,
  rows: [{day, event, dimension, client_kind?, app_version?, count}]}`.
  `days` is 1–400 (UTC days ending today), `event` filters one event and
  `split=true` adds client kind and app version. Buckets with fewer than
  `threshold` (10) events are never returned; `suppressed_buckets` says
  how many were hidden, never their sum. At most 5000 rows (`truncated`).
- **`GET /analytics/compare`:** takes `from`, `to`, `compare_from`,
  `compare_to` and the usual analytics filters. It returns per-currency
  totals for both periods, the change of each total (`change`), and
  category changes with the largest change first. See "Reports,
  analytics and exchange rates notes" for `change_bp` and `note_codes`.
- **New notification event types:**
  - `community/mention`;
  - `trip/trip_starting` and `trip/trip_ended_unsettled` (local daytime
    only);
  - `challenge/challenge_milestone` (sent once at halfway).
- **Coded domain rules:** every `DOMAIN_RULE_VIOLATION` carries
  `error.details[0].code`, plus `params` where values matter. The table
  below lists the codes.

## Reports, analytics and exchange rates notes

- **Reports:**
  - `DELETE /reports/{id}` deletes one of your reports in any status
    (others get 404). A queued or running generation is cancelled; the
    stored file is deleted durably, so earlier download links stop
    working. Both deletions are audited.
  - `window` `{from, to, days, timezone}` holds the dates a report covers,
    resolved in your time zone when you requested it: `last_month` stays
    the month it meant then, however late the report is generated.
    `filters` keeps the request as sent. To generate a report again, post
    the same `report_type`, `format`, `title` and `filters`: a named range
    is resolved from the new request date (send `window.from`/`to` as
    `filters.from`/`to` to get the same dates). Reports of current state
    (`account`, `budget`, `subscription`, `goal`, `recurring`) have no
    `window`.
  - `income` and `expense` reports use the type sets of
    `/analytics/income` (`income`) and `/analytics/expenses` (`expense`,
    `group_expense`, `refund`, `reimbursement`) and show only their own
    figures: an income report has no expense columns and an expense
    report no income. `filters.types` may narrow them inside the set;
    other types answer 422 on `body.filters.types` (also for schedules).
    An income report adds "Income by category".
  - `status` is `expired` as soon as `expires_at` has passed (list, get
    and download agree; the download answers 410 `GONE`).
  - A failed report has `error_code`: `reports_unavailable`,
    `report_invalid`, `too_many_rows`, `pdf_too_large`,
    `storage_unavailable` or `generation_failed` (every attempt failed).
    A report never stays `running` after its last attempt.
  - Invalid custom ranges are rejected when you request the report (422
    on `body.filters.from` / `body.filters.to`), not when it is generated.
  - The `report_ready` notification opens `/reports`; the report is in
    `entity_id`.
- **Scheduled reports:** `PATCH /reports/schedules/{id}` changes only the
  fields sent: `title` (empty restores the default), `format`, `cadence`,
  `filters` (replaced as a whole; the cadence sets the dates) and
  `enabled`. `enabled: false` pauses a schedule; `enabled: true` resumes
  it from the next start of a week or month (missed periods are not
  back-filled), as does a new cadence. Send `version`: a concurrent change
  answers 409 `VERSION_CONFLICT`. Schedules now return `filters` and
  `version`; `format` and `report_type` are enums.
- **`GET /analytics/compare`:** each currency has `change` with `income`,
  `gross_expense`, `refunds`, `net_expense` and `net_cash_flow` (each
  `{change, change_bp?}`) and `transaction_count`. Currencies are never
  combined. `change_bp` is the change in basis points of the comparison
  amount's magnitude, so it is positive for an increase even from a
  negative base (category changes follow the same rule); it is absent
  when the comparison amount is zero. `notes` (English) come with
  `note_codes` in the same order: `same_filters_and_rules`,
  `compared_as_totals`, `currencies_separate`.
- **`GET /analytics/cash-flow`** (and `/analytics/income`,
  `/analytics/expenses`):
  - `previous_window` gives the dates of `previous_period` (as many days
    as `window`, ending the day before it).
  - `converted` has `rate_policy_code` (`latest_on_or_before`) and
    `rate_policy_params` (`date`, the last day of the window) next to the
    English `rate_policy`.
  - `coverage.pending_count` counts all your pending transactions of any
    date and account; it is not limited to the window or filters.
- **`GET /analytics/merchants`** ranks merchants separately in each
  currency: `limit` (default 10, at most 100) applies per currency, and
  the list is grouped by currency (alphabetical), largest first.
  Categories (and the dashboard's top merchants and categories) are
  ranked per currency the same way.
- **`GET /analytics/payment-methods`** (`analytics-payment-methods`,
  ANL-002) is net spending per payment method with the same range,
  `from`/`to` and filters as `/analytics/categories` and the
  `/analytics/expenses` types (refunds and reimbursements reduce it; a
  refund without its own payment method reduces the payment method of
  the purchase it refunds). `{window, payment_methods: [{payment_method_id?,
  key, label, kind, network?, masked_hint?, archived, currency,
  net_expense, count, share_bp, drill_down_path}]}`, grouped by currency
  (alphabetical), largest first, up to 100 per currency; currencies are
  never added together. Spending without a payment method is the bucket
  with `key` and `kind` `unspecified` (no `payment_method_id`; localize
  its `label` by key). Archived payment methods keep their spending.
  `GET /transactions?payment_method_id=none` lists transactions without
  a payment method (the bucket's drill-down).
- **`GET /analytics/categories?kind=income`** gives income per category
  with the `/analytics/income` types (`kind=expense`, the default, is net
  spending). Each category has `amount` (net expense or income, by
  `kind`) and `share_bp` of its currency's total; `net_expense` is `0`
  for `kind=income`. The response repeats `kind`.
- **Exchange rates:**
  - `POST /fx/rates` takes `as_of` as an RFC 3339 instant, or a
    `YYYY-MM-DD` date meaning the start of that day in your time zone:
    the rate applies to conversions dated that day. A date after your
    today, or an instant more than an hour ahead, answers 422 on
    `body.as_of`.
  - `rate` is a plain decimal without padding zeros (`83.1234`, `83`,
    `0.5`) in rate lists and responses. The FX rate column of
    transaction exports is written the same way.
  - Historical conversions use the latest rate on or before the end of
    the date in your time zone, also on 23- and 25-hour days.

## Planning and organizing notes

- **Bills and recurring rules:**
  - Lifecycle uses `POST /bills/{id}/pause|resume|archive|restore`
    (pause from active, resume from paused, archive from active or
    paused, restore from archived) and the existing rule actions.
  - Editing keeps postponed or own-amount occurrences when the dates do
    not change. Changing the dates regenerates open future occurrences
    from today; a new frequency starts from the anchors sent with it.
  - A moved occurrence keeps its status and has `postponed_to`.
  - `GET /bills/{id}/payment-candidates` returns existing transactions
    with `reason_codes` (`same_provider`, `same_amount`, `amount_close`,
    `on_due_date`, `near_due_date`) and `days_from_due`. It returns an
    empty list when nothing is unpaid.
  - Rules carry `merchant {id,name}` and, for bills, `bill_id`.
- **Budgets:**
  - `GET /budgets/{id}/transactions` pages through exactly the
    transactions the total counts. Only the owner can call it;
    collaborators see totals only.
  - Group budgets count all of the group's expenses. They can be split
    between current members, with no account, category or merchant
    filters (`group_budget_*` codes).
  - Editors may save budgets that reference the owner's categories,
    merchants and accounts.
  - `alert_thresholds` uses the published values; `[]` turns threshold
    alerts off.
  - `progress.explanation_items` explains the figures with codes and
    params.
- **Merges:**
  - Category and merchant merges move every reference: transactions,
    rules, allocations, budget filters, recurring rules, bills,
    subscriptions and pending detections.
  - The preview returns typed counts (`budget_filters` counts budgets
    whose filter will follow).
  - Transaction filters that name a merged category or merchant find the
    moved transactions.
  - `GET /merchants` lists active merchants unless `status` says
    otherwise.
- **Category rules:** amount bounds carry their `currency` and match
  only transactions in that currency.
- **Subscriptions:**
  - A transaction backs at most one subscription payment
    (`payment_linked_elsewhere`).
  - `GET /subscriptions/{id}/payment-candidates` suggests recorded
    charges; `DELETE /subscriptions/{id}/payments/{transactionId}`
    unlinks one and records the change in the history.
  - Detections expose `confidence_bp` (0–10000) and evidence
    `reason_codes`.
- **Goals:**
  - The owner is listed in `members` with role `owner`.
  - A planned contribution is recorded with
    `POST /goals/{id}/contributions/{contributionId}/record`
    (Idempotency-Key; optionally linked to a transaction, which verifies
    it).
  - `GET /goals/{id}/export` returns `text/csv`.
- **Fair-use caps** (the same for everyone, in `GET /limits`): 500 open
  recurring rules, 200 open bills, 500 open subscriptions and 200 open
  goals. Creating or reopening beyond a cap answers `record_limit_reached`
  {resource, limit}. Goal contributions, budget transactions, budget
  alerts and merchants page with a cursor instead (`meta.next_cursor`,
  `meta.has_more`); exports are always complete.

## Receipts notes

- **Create:** `POST /receipts` needs `Idempotency-Key`; a retry returns
  the first receipt with `Idempotent-Replayed: true`. Receipts are entered
  manually by default (`status: needs_review`, no reading and no failed
  reading stored). `read_automatically: true` reads in the background
  (`status: processing`) when reading is configured and allowed (see AI
  notes); otherwise the receipt also starts in `needs_review`.
  `skip_extraction` is deprecated and ignored, and cannot be combined
  with `read_automatically: true` (422).
- **Pages:** a file is a page of only one receipt that is not discarded:
  409 `file_in_use` {`file_id`, `receipt_id`}. A page whose upload is not
  finished answers 409 `page_not_ready` {`file_id`, `status`}.
- **Inbox:** `GET /receipts` pages newest first with `cursor` and `limit`
  (default and maximum 200), `meta.next_cursor` and `meta.has_more`;
  `status` filters every page (default: all but discarded).
- **State conflicts** answer 409 `CONFLICT` with the same code whatever the
  action: `receipt_linked` {`transaction_id`} (unlink first),
  `receipt_discarded` (restore first; also for discarding twice),
  `receipt_processing` (reading under way), `receipt_not_linked`
  (unlink), `receipt_not_discarded` {`status`} (restore). Linking a
  transaction that has another receipt answers 409 `DUPLICATE` with code
  `transaction_has_receipt`. `create-transaction` keeps 422
  `receipt_not_reviewed` for receipts not reviewed yet.
- **Discard and restore:** `POST /receipts/{id}/discard` unlinks a linked
  transaction and drops reading under way. `POST /receipts/{id}/restore`
  returns a discarded receipt to `reviewed` when its current values are
  your reviewed version, otherwise to `needs_review` (also after unlink or
  a failed reading). Both take an optional `?version=`
  (`VERSION_CONFLICT` when stale), bump `version` and are audited.
- **Codes next to English:** extraction and review `warnings` come with
  `warning_codes` and `warning_params` in the same order
  (`totals_mismatch`, `line_items_mismatch` {`line_items_total`,
  `subtotal`, `currency`}, `amount_unreadable` {`value`},
  `date_unreadable`, `currency_unrecognized`, `reader_note`, and a failed
  reading's error code). Match candidates carry `reason_codes`
  (`same_amount` or `amount_close`, `same_date` or `near_date`,
  `same_merchant`).
- **Payment hints:** digits joined by spaces, dashes or dots form one
  number; a number with five or more digits is stored and returned as its
  last four (`•••• 1111`).

## Imports and reconciliation notes

- **Create:** `POST /imports` needs `Idempotency-Key`; a retry returns the
  first batch with `Idempotent-Replayed: true` and parses nothing again.
- **Pages:** `GET /imports` (newest first, default 100),
  `GET /reconciliation/matches` (newest first, default 200),
  `GET /accounts/{id}/reconciliations` (latest statement first, default
  100) and `GET /accounts/{id}/statement-lines` (oldest first, default 100)
  take `cursor` and `limit` (at most 200) and return `meta.next_cursor` and
  `meta.has_more`. Without a cursor the first page is what the list
  returned before.
- **Batches:**
  - `to_import_rows` counts the rows confirm (or retry-failed) would
    import now: ready rows the user did not skip, plus duplicates marked
    `import`. While processing it is the rows still to import.
  - `totals` amounts are Money: `inflow`, `outflow`, `net`,
    `opening_balance`, `closing_balance`. The `*_minor` fields are
    deprecated.
  - `mapping_note_codes` follow `mapping_notes` in order:
    `no_header_row`, `ambiguous_date_order`, `unknown_date_format`,
    `decimal_comma`, `mapping_incomplete`, `check_sign_convention`,
    `mapping_remembered` (columns reused from the last completed CSV or XLSX
    import into the account with the same headings), and for
    PDFs `pdf_text_layer` (read from the PDF's own text, no AI),
    `pdf_table_detected_by_header`, `pdf_rows_joined`,
    `pdf_balance_column_used_for_sign`, `pdf_credit_suffix_used_for_sign`
    or `pdf_read_by_ai` (the AI fallback). `mapping_note_params` has
    `assumed_date_format` and `alternative_date_format`
    (`ambiguous_date_order`), `header_page`
    (`pdf_table_detected_by_header`), `joined_lines` (`pdf_rows_joined`)
    and `unsigned_rows` (`pdf_balance_column_used_for_sign`).
  - `error_params` holds the values of `error_code`:
    - `currency_mismatch`: `statement_currency`, `account_currency`;
    - `rolled_back`: `voided`, `kept`.
    - Other batch codes: `unsupported_format`, `file_unavailable`, `empty`,
      `malformed`, `too_large`, `too_many_rows`, `too_many_columns`, and
      for PDFs `pdf_no_text_layer`, `pdf_encrypted`, `pdf_table_not_found`,
      `pdf_too_many_pages`, `pdf_needs_ai`, `pdf_unreadable`.
- **PDF statements (IMP-001):** a PDF uploaded with purpose
  `statement_import` is read from its text layer by the parser itself
  (`parser_version` `pdf-text-1`, library `github.com/ledongthuc/pdf`, pure
  Go, no OCR, nothing leaves the server). The parser finds the transaction
  table by its column headings (date, narration/description/particulars,
  withdrawal/debit, deposit/credit, balance, cheque/ref), clusters the
  positioned text into rows and columns, joins wrapped narrations, and
  reads Dr/Cr suffixes, bracketed negatives, Indian digit grouping
  (`1,23,456.78`) and dates such as `dd/mm/yyyy`, `dd-MM-yy` and `01 Jan
  2026`. The result is the same table a CSV gives, so mapping, review,
  duplicate detection and processing are unchanged. Limits: 60 pages, the
  10 MB upload limit, 64 MB of inflated stream data (decompression bombs),
  1.5 million glyphs and 20 s of parsing. A scanned PDF (no text layer)
  fails with `pdf_no_text_layer`, a password-protected one is refused at
  upload (422 `UNSUPPORTED_MEDIA_TYPE`) or with `pdf_encrypted`, a PDF
  without a recognizable table with `pdf_table_not_found`, and a longer
  one with `pdf_too_many_pages`. `allow_ai_extraction: true` on
  `POST /imports` lets the AI reader take over only when the text path
  fails with `pdf_no_text_layer`, `pdf_table_not_found`, `malformed` or
  `empty`, and only with AI on and the `ai_processing` consent (re-checked
  when the job runs; otherwise `pdf_needs_ai`); the batch then carries
  `parser_version` `pdf-ai-1` and the note `pdf_read_by_ai`. Encrypted,
  oversized or too long PDFs are never sent to AI.
- **Rows:** a row that is not imported as is has an `error_code`.
  `error_message` is the specific English reason. `error_field` names the
  value to correct with `PATCH /imports/{id}/rows/{rowId}` (`posted_date`,
  `amount`, `category_id`, `description`). `error_params` holds the values:
  - reading: `preamble`, `header`, `missing_date`, `bad_date` {`format`},
    `bad_amount` {`currency`}, `zero_amount`, `both_debit_credit`,
    `currency_mismatch` {`currency`, `account_currency`};
  - duplicates: `already_imported` {`matched_by`: `fingerprint` or
    `external_id`}, `possible_duplicate` {`days_apart`} with
    `duplicate_reason_codes` (the reason codes below);
  - processing (status `failed`): `invalid_date` (for example "Date is too
    far in the future."), `invalid_amount`, `invalid_category`,
    `invalid_description`, `invalid_reference`, `invalid_row`, `rejected`,
    or a domain-rule code such as `account_inactive` with its params;
  - after processing: `reconciled`, `rolled_back`.
- **Reasons:** candidates and matches carry `reason_codes` in the order of
  the English `reasons`, plus `reason_params`:
  - matcher codes: `same_amount_direction`, `same_date`, `one_day_apart`,
    `within_3_days`, `within_a_week`, `same_reference`,
    `similar_description`, `amounts_add_up`, `all_within_a_week`;
  - match-only codes: `dates_far_apart` (matched by hand),
    `pending_replaced_by_posted`, `pending_amount_differs`
    {`pending_amount`, `posted_amount`, `currency`},
    `entered_manually_and_imported`;
  - `days_apart` is the largest date distance between the two sides.
- **Stored candidates:** `GET /reconciliation/candidates` answers from the
  candidates the `reconciliation.candidates` job stored when they were
  computed from the account's current statement lines and transactions,
  and computes them on request otherwise; the data is identical either way.
  The `Candidates-Source` response header says which path answered:
  `stored`, `live`, or `mixed` (kinds answered differently). The body is
  unchanged.
- **Items:**
  - Candidate and match items have `record_status` (the row's or the
    transaction's status) and `source` (the transaction's source). The
    packed candidate `status` (`"posted/manual"`) is deprecated.
  - Match items also have `date`, `direction` and `description`.
  - Matches have `total`: the ledger amount kept.
- **Matching by hand:**
  - `GET /accounts/{id}/statement-lines` lists the lines that were
    neither imported nor matched, including lines with no suggestion.
    It takes `status=unmatched` (default) or `matched` (with `match_id`)
    and `batch_id`.
  - Send a line with transactions of the account to
    `POST /reconciliation/matches` (`statement_to_ledger`); the amounts
    must add up. Find the ledger side with
    `GET /transactions?account_id=…&reconciliation_state=unreconciled`.
  - A pair more than a week apart gets `dates_far_apart` and no
    `confidence`. Owner only; audited.
  - Unmatch restores each line's status, reason and decision.
- **History and accounts:**
  - A reconciliation stores `reconciled_count`,
    `unmatched_statement_rows` (the import's unmatched lines) and
    `unreconciled_transactions`. The last two read 0 for reconciliations
    recorded before they were stored.
  - A balanced reconciliation sets the account's `last_reconciled_at`
    and `last_reconciled_balance`, unless a later statement date is
    already reconciled.
  - An import that finishes with imported rows sets `last_import_at`.
  - These system fields do not change the account's `version`.

## Dashboard, profile and shared-link notes

- **`GET /dashboard/planning`** (the planning side of the dashboard): `today`
  and `upcoming_through` (today + 14 days, your time zone); `budgets`
  (active, fullest first, up to 5) with `budget_count` and
  `over_budget_count`; `upcoming` (overdue items oldest first, then items
  due through `upcoming_through`, up to 8: bills, recurring transactions,
  shared recurring expenses, subscription renewals, trial ends, goal target
  dates) with `upcoming_count` and `overdue_count`; `goals` (active, nearest
  target date first, up to 4) with `goal_count`; `group_balances` (active
  groups where you are owed or owe, largest first per currency, up to 5)
  with `group_count`; `alerts` (active budget alerts, newest first, up to
  5) with `alert_count`; `renewals` (subscription renewals and trial ends
  from today through `renewals_through`, today + 30 days, soonest first,
  up to 6) with `renewal_count`; `recurring` (monthly equivalents per kind
  and currency, as `GET /analytics/recurring`) with `recurring_note_code`.
  `GET /dashboard/widgets` offers `alerts`, `budgets`, `upcoming`,
  `renewals`, `recurring`, `goals` and `group_balances` next to the earlier
  widgets (15 in all, in the enum's order); a saved layout gets new widgets
  at the end, visible.
- **Profile visibility** is enforced by the database: `private` shows your
  profile (and avatar) only to you, people in an active group with you and
  people in a pending friend request with you; `connections` adds your
  friends; `public` shows it to anyone signed in. Blocks hide it both ways.
  `show_achievements` is stored for a future achievements display; nothing
  shows achievements today.
- **Recurring commitments** include active subscriptions (kind
  `subscription`: monthly equivalent and renewals due in the next 30 days);
  trials count once they convert. A trial whose first charge falls on its
  end date appears once in the calendar, as `trial_end` with that charge's
  amount.
- **Achieved goals:** a goal that reaches its target becomes `achieved` and
  reopens (`active`) if a withdrawal takes it below target; a goal marked
  achieved by hand (`POST /goals/{id}/achieve`) stays achieved, and
  withdrawals are still accepted.
- **Weekly analytics buckets** (`series_granularity`/`trend_granularity`
  `week`) start on your `week_start` preference.
- **Series source:** `GET /analytics/cash-flow`, `/analytics/income`,
  `/analytics/expenses` (`series_source`) and `GET /dashboard/summary`
  (`trend_source`) say whether the series came `live` from your
  transactions or from the daily `rollup` tables the `analytics.rollup`
  job recomputes from the ledger. Rollups answer only windows longer than
  62 days, only filters they cover (account, currency, overview; no
  `include_pending`, category, merchant or tag filter; type set empty,
  income or the spending types) and only while nothing of yours changed
  since the last sweep; the figures are the same either way.
- **File variants:** `GET /files/{id}/access?variant=thumb|preview`
  returns a signed link to a rendered image variant (`thumb`: longest edge
  256 px; `preview`: 1024 px; JPEG, or PNG when the source has
  transparency; no metadata) for JPEG, PNG and WebP uploads with purpose
  `receipt`, `transaction_attachment`, `group_attachment`,
  `trip_document`, `community_media` or `avatar`. The response carries
  `variant` (what the link serves), `width` and `height` for a variant,
  and `note` when it fell back to the original: `variant_pending` (the
  `files.preview` job has not rendered it yet; ask again later) or
  `variant_unavailable` (the file never gets one). The link points at
  `GET /files/{id}/variants/{variant}` with the same signature scheme,
  authorization and scan gate as `/content`. Use `thumb` for avatars.
- **Avatar:** `PATCH /me {"avatar_file_id"}` takes a ready file you uploaded
  with purpose `avatar` (anything else: 422 `avatar_file_invalid`); `""`
  removes it (the file itself is kept). Read it with
  `GET /files/{id}/access`.
- **Single reads:** `GET /insights/{id}` (any status, your own) and
  `GET /reports/schedules/{id}`.
- **Transactions** linked to a group expense or settlement carry `group_id`
  while you can still see that group.
- **Invitation links:** creating a group or community link returns
  `share_url` (the web join link with the token in the URL fragment) next
  to `token`, once.
- **Group budgets:** a member who can only view a members-visible group
  budget sees it in `GET /budgets` and `GET /budgets/{id}` with the
  owner's figures; viewers never write the budget's cached snapshots.
- **Community invitations by username** notify the invitee
  (`community_invitation`, category `community`, link `/communities`), and
  while the invitation is open, inviter and invitee see each other's
  minimal profile (name, username, avatar).
- **Local end-to-end runs:** `AUTH_DEV_RATE_PER_MINUTE` relaxes the per-IP
  sign-in/sign-up limit (default about 10 per minute); the API refuses to
  start with it outside development and test. `TEST_HOOKS_ENABLED=true`
  (likewise development and test only) mounts the end-to-end test hooks,
  which are not part of the contract: `POST
  /test-hooks/think-twice/items/{id}/end-wait` ends one of your waiting
  Think Twice items' wait now (404 for anyone else's item, 422
  `invalid_status_transition` when it is not waiting).
- **Codes added:** `required` on a blank `body.display_name`; `too_long`
  {max: 40} on `body.interests[i]` (characters, not bytes); `username_invalid`, `username_reserved` (422) and
  `username_taken` (409) on `body.username`; `query_too_short` {min} on
  `query.q`; `username_or_user_id` on group invitations;
  `confirm_word_mismatch` {word}, 409 `deletion_already_scheduled` /
  `no_deletion_scheduled`; `duplicate_item` and 409
  `transaction_already_matched` in reconciliation; 409 `sync_running`;
  409 `already_reported`. Pausing a paused (or resuming an active) shared
  recurring expense is 422 `invalid_status_transition` {from, to}, as for
  personal rules.

## Convert to transfer notes

Bookkeeping only: nothing here moves money or initiates a payment
(ADR-051).

- **`GET /transactions/transfer-suggestions`** (`account_id`, `cursor`,
  `limit` ≤ 200, default 50) lists expense + income pairs that look like
  one transfer: two of your accounts, same currency, same amount (minor
  units), at most 3 days apart. Each item has `from` (the expense, the
  future source leg) and `to` (the income), each with `version`;
  `days_apart`; `confidence` (`"0.000"`–`"0.990"`); `reason_codes`
  (`same_amount_and_currency`, `same_date`, `one_day_apart`,
  `within_3_days`, `within_a_week`, `transfer_wording`,
  `counterpart_account_named`, `both_imported`, `only_candidate`) and
  English `reasons` in the same order. Best first; each transaction
  appears in at most one suggestion (its strongest pair); dismissed pairs
  are left out. Paging follows `meta.next_cursor` / `meta.has_more`.
- **`POST /transactions/transfer-suggestions/dismissals`**
  (`from_transaction_id`, `to_transaction_id`) hides a pair for good.
  Idempotent; 404 unless both transactions are yours.
- **`GET /transactions/{id}/transfer-counterparts`** lists the pairs one
  expense or income can form when picked by hand: same currency and
  amount, another account, at most 7 days apart, dismissed pairs
  included, best first (same item shape). An ineligible transaction
  answers 422 `transfer_pair_ineligible`.
- **`POST /transactions/transfers/convert`** (`Idempotency-Key`
  required; `from_transaction_id`, `from_version`, `to_transaction_id`,
  `to_version`, `origin`: `suggestion` | `manual`) answers 201 with the
  conversion (`id`, `status: active`, `transfer`). The two rows keep their
  ids, accounts, amounts, dates, ledger entries and import links; they
  become `type: transfer` legs without a category. Balances do not change;
  income and spending (live and rolled up) stop counting the pair;
  `GET /transactions?type=transfer` lists the legs and
  `GET /transactions/transfers/{id}` has `conversion_id`. Errors:
  - `VERSION_CONFLICT` (409) when either version is stale.
  - `transfer_pair_ineligible` with `params.reason` (`voided`,
    `not_posted`, `already_transfer`, `type_not_convertible`,
    `wrong_direction`, `group_linked`, `has_linked_refunds`,
    `subscription_linked`, `goal_linked`, `recurring_linked`,
    `account_inactive`, `dates_too_far_apart` with
    `params.max_days_apart`) and `params.side` (`from` | `to`) when one
    leg is the cause.
  - `transfer_pair_currency_mismatch` (`params.from_currency`,
    `to_currency`), `transfer_pair_amount_mismatch` (`params.from_amount`,
    `to_amount`, `currency`), `same_account`.
  - 404 when either transaction is not yours.
- **`POST /transactions/transfers/{id}/undo-conversion`** restores both
  transactions' type and category (edits made since to description,
  notes, merchant and tags are kept) and answers the conversion with
  `status: undone`; the transfer becomes `status: unconverted` and can no
  longer be deleted or restored (`transfer_unconverted`). Idempotent. A
  deleted transfer must be restored first (`transfer_voided`); a transfer
  that was not converted answers `transfer_not_converted`.
- Both transactions' history (`GET /transactions/{id}/audit`) gets
  `converted_to_transfer` and `conversion_undone` with
  `changes.type {from, to}`, `changes.category_id`, `transfer_id`,
  `conversion_id` and `counterpart_transaction_id`.

## Split transactions notes

- **`PUT /transactions/{id}/splits`** (`version`, `lines`: 2–20 of
  `{category_id, amount, note?}`) divides your own expense or income across
  categories, replacing any parts it has, and returns the transaction with
  `is_split: true`, `splits` (the parts in order) and `category` set to the
  largest part's category. Field codes on 422 `VALIDATION_ERROR`:
  `split_line_count` on `body.lines` (params `min`, `max`),
  `duplicate_category` on `body.lines[i].category_id`, and
  `split_total_mismatch` on `body.lines` (params `total`, `lines_total`)
  when the parts do not add up to the amount exactly. Other transaction
  types answer 422 `split_not_allowed`; a stale `version` 409
  `VERSION_CONFLICT`; someone else's transaction 404.
- **`DELETE /transactions/{id}/splits?version=`** removes the split (the
  transaction keeps the largest part's category); 422 `not_split` when it
  is not split.
- While split, `PATCH /transactions/{id}` refuses a new amount or category
  with 422 `transaction_split`, and so does converting it into a transfer;
  bulk category changes and rules leave it unchanged. Lists carry
  `is_split`; `category_id=` matches any part. Category analytics, budgets
  and insights count each part in its own category.

## Think Twice notes

The cooling-off wishlist (tag `Think Twice`, docs/FEATURES.md §3.32).
Montra never fetches links, never moves money and never applies a rule
change on its own. Every item route answers 404 for anyone but the owner;
state changes take the item `version` (409 `VERSION_CONFLICT` when
stale) and refuse actions the status does not allow with 422
`invalid_status_transition` (`params.from`, `params.action`).

- **Rules.** `GET /think-twice/settings` creates the defaults on first use
  in your base currency: under 1,000 → 24 h, 1,000–9,999 → 72 h,
  10,000–49,999 → 7 days, 50,000 and above → 30 days; regret check after
  30 days (7, 30 or 90). `PUT /think-twice/settings` replaces the tiers
  (`tiers_empty`, `tiers_too_many`, `tiers_must_start_at_zero`,
  `tiers_not_ascending`, `tier_wait_out_of_range`, `tiers_wait_decreases`
  as `VALIDATION_ERROR` detail codes). `PUT` / `DELETE
  /think-twice/settings/category-waits/{categoryId}` sets a category
  minimum (`source` `manual` or `regret_suggestion`).
- **Wait.** `GET /think-twice/wait-preview` and `POST /think-twice/items`
  compute the rule wait: the highest tier the price reaches in the rules
  currency, raised to the category minimum. An item in another currency is
  converted with the rate from `/fx` (your manual rates first) and the
  rate, source and date are returned in `wait.basis.rate`; without a rate
  `rule_hours` is omitted and `wait_hours` is required
  (`wait_required_no_rate`). Waiting less than the rule needs
  `confirm_shorter_wait` (`shorter_wait_needs_confirmation`), on create and
  on `POST /think-twice/items/{id}/wait` (a new wait counted from now).
  `POST /think-twice/items` requires `Idempotency-Key`; links must be
  https; photos are `wishlist_photo` files (location metadata refused).
  Fair use: 300 items waiting or ready to decide (`record_limit_reached`,
  `GET /limits` `max_open_wishlist_items`).
- **States.** `waiting` → `ready_to_decide` (when the wait ends; the API
  shows it right away, `think_twice.scan` stores it and notifies) →
  `bought` (`POST .../buy`; from `waiting` only with `confirm_impulse`,
  then `impulse: true`, else `impulse_needs_confirmation` with
  `wait_hours` and `wait_ends_at`) → `reviewed` (`POST .../review`,
  `worth_it` | `meh` | `regret`). `POST .../skip` → `skipped`: the price
  now is `kept` (per currency); `goal_id` adds a *planned* goal
  contribution in the same currency (`goal_currency_mismatch`), never a
  recorded one; `POST .../plan` does it later (`already_planned`).
  `POST .../reopen` takes a skipped item back to `ready_to_decide`, out of
  Kept, voiding a still-planned contribution. `DELETE .../{id}?version=`
  marks an open item `removed` (counts nowhere). Price updates
  (`PATCH`, `price`) add to `price_history`.
- **Decision screen.** `GET /think-twice/items/{id}/decision`:
  `budget_check` uses the same calculation as `GET /budgets/{id}` (the
  allocation on the item's category or its parent in your oldest active
  personal budget: `now` equals the Budgets screen's figures, `after` adds
  the price; `no_category`, `no_budget`, `different_currency`);
  `before_income` lists the `GET /calendar` items from today through the
  day before your next recurring income: bills, recurring expenses,
  subscription renewals and trial charges not yet paid, posted or skipped,
  totalled per currency (`no_recurring_income` when none is scheduled
  within 92 days); `history` appears from 3 regret-check answers in the
  category.
- **Purchase.** `GET .../purchase-matches` lists your expenses in the same
  currency within ±10 % of the decision price, with the same category (or
  parent) or merchant (the shop you entered or the link's site name), from
  the day you bought through 14 days later; `POST .../link`
  (`transaction_already_linked`), `POST .../unlink` (`not_linked`), or
  `POST .../purchase` (`Idempotency-Key`) records the expense and links it
  (`already_linked`; audited `purchase_recorded`). The
  `think_twice.match_purchases` job applies the same rule after expense
  changes and when an item is bought or unlinked, and stores the result:
  list items and the detail carry `possible_purchases` ("Possible purchase
  found"), `GET /think-twice/summary` carries `possible_purchases` (items
  with one). Reads never match. A new match may send the
  `think_twice_purchase_match` notification once (`purchase_match_alerts`
  in `PUT /think-twice/settings` turns it off; omitted keeps it).
- **Buddy.** `POST .../buddy` asks one friend (`buddy_must_be_friend`,
  `buddy_already_asked`); `DELETE .../buddy?version=` withdraws (an answer
  is cleared with it). The friend reads `GET /think-twice/buddy-requests`
  and `/{id}`, which show only the item's name, price, link and (when
  `share_reason`) the why, and answers `POST .../answer` (`yes` | `no`,
  comment); anything else answers 404. Only the owner sees the answer.
  `share_decision` (when asking) or `PUT .../buddy/share-decision`
  (`{version, share_decision}`; 404 when nobody was asked; 422
  `buddy_account_deleted` once the buddy deleted their account, when
  `share_decision` reads false) lets the buddy
  see `decision` (`waiting` | `bought` | `skipped`) on their request, and
  nothing else; the owner's `buddy` shows `share_decision` and
  `shared_decision`. People are sent as `party_kind` (`named` with
  `display_name`, `deleted`, `montra_user`; the buddy's view
  `owner_party_kind`), never as server display text.
- **Stats.** `GET /think-twice/stats`: Kept per currency (this month, this
  year, all time; skipped items only; `kept_note_code`
  `kept_is_not_income_or_savings`), counts, average wait, price-dropped
  share and regret rate by category; from 5 answers in a category
  `suggested_min_wait_hours` (14 days, or double the current minimum, at
  most 90 days) backs "Make waits longer". `GET /think-twice/summary` feeds
  the `think_twice` dashboard widget.
- **Elsewhere.** `GET /calendar` kind `think_twice_decision` (status
  `decision`, entity `wishlist_item`, no amount); `GET /search` section
  `wishlist_items`; notification category `think_twice`; export sections
  `wishlist_*`.

## Lend & Borrow notes

One-to-one IOUs for money and things (tag `Lend & Borrow`, docs/FEATURES.md
§3.33, ADR-052). Montra never moves money; every amount is user-reported.

- **Visibility.** A private record (a typed name, or `keep_private`) is the
  owner's only; a shared one (a friend, `counterpart_user_id`) is visible
  to both people once sent (a `draft` stays the owner's). Anything else
  answers 404, including `/lend-borrow/person` with someone you have
  nothing with. A friend you may not share with (not a friend, blocked,
  inactive) answers 404 `NOT_FOUND` for `user`.
- **Creates** (`POST /lend-borrow/ious`, `/lend-borrow/items`,
  `/lend-borrow/ious/{id}/repayments`, `/lend-borrow/group-conversions`)
  need `Idempotency-Key`. Every state change of an IOU or item carries the
  record's `version` (repayment answers carry the repayment's); a stale
  one answers 409 `VERSION_CONFLICT`. `actions` in each detail says what
  the caller may do now; the server re-checks.
- **Figures.** `remaining` and `calculation` are computed on every read as
  of the record's local date: principal + simple interest (`rate_bp` a
  year on the remaining principal, `day_count` `actual_365`, each period in
  `segments` with its exact interest to 6 decimals of a minor unit) −
  confirmed repayments − forgiven. `accrued_interest` is rounded half away
  from zero; `rounding_difference_minor` is exact − rounded. Repayments
  and forgiveness go to interest first (`to_interest`, `to_principal`,
  `remaining_after`). Interest never compounds.
- **Shared terms.** After confirmation the amount, dates, interest and
  shared terms change only through `POST …/proposals` and the other
  person's `…/accept` (422 `terms_need_acceptance` for a `PATCH`). While a
  loan waits for confirmation, only the person it was sent to can suggest
  a change; the creator accepting it opens the loan. Rejecting and
  withdrawing are audited like accepting.
- **Confirming.** Fair use applies to both people: confirming answers 422
  `record_limit_reached` when the person confirming already has 500 other
  open IOUs. `…/send` re-checks the friendship (404 when you are no longer
  friends or blocked).
- **Declined loans.** When the other person declines a loan whose creator
  recorded a lending transfer while it waited, the transfer stays in the
  creator's account (Montra never voids it on someone else's answer). The
  creator's detail warns `declined_transfer_open`, `waiting_for_me` holds
  `resolve_transfer` and `actions.resolve_declined_transfer` is true until
  they answer `POST …/declined-transfer` with `action` `void` (the money
  never moved: the transfer is voided and the balance goes back) or `keep`
  (it moved: it stays a lending transfer, never income or spending). 409
  `no_declined_transfer`, `iou_not_declined`. A declined loan never counts
  in owed to me or I owe.
- **Repayments.** The lender's are confirmed at once; the borrower's are
  `reported` (not counted) until the lender confirms or rejects. 422
  `repayment_exceeds_remaining` (params `remaining_minor`, `currency`) when
  larger than what remains on that date. `original_amount` +
  `original_currency` record a payment in another currency with the
  derived rate (`fx_rate`, `fx_rate_source` `manual`).
- **Reminders.** `POST …/reminders` (the lender of a shared open loan): one
  per 7 days per loan, exactly (allowed again at the second the 7 days
  end; 422 `reminder_too_soon`, `params.next_allowed_at`), 422
  `reminders_muted` after the borrower's `PUT …/reminder-mute`. Reminders
  sent, mutes and unmutes are audited. The promise-date reminders (3 days
  before and on the day) go to each person about their own loan, so a
  mute does not stop them; between people who blocked each other nobody
  is reminded.
- **Blocks and deletion.** Shared records between people who blocked each
  other are read-only (`read_only`, 422 `iou_read_only`) and never count
  in `waiting_for_me`. After the other
  person deletes their account the record is private for the one who
  stays, with `person.deleted`. A group-balance move still waiting for the
  deleted person is declined instead (timeline `conversion_cancelled`; the
  group balance stays as it was, so the debt is never counted twice).
- **People.** `person` (lists, details, `/lend-borrow/person`, the next
  promise) has `party_kind`: `named` (with `name`: their display name or
  the name typed), `deleted` (a deleted member) or `montra_user` (a member
  whose name you may not see); `name` is sent only when named. Timeline
  entries have `actor_kind` and `actor_name` the same way. The server
  never sends display text for these; clients translate them.
- **Accounts.** `account_id` (create, confirm, repayments) and
  `…/link-account` record a `lending_transfer` in one of the caller's
  accounts (same currency): balances change, income and spending never
  do. Each person sees only their own `my_transaction_id`; a voided one
  shows the `linked_transaction_voided` warning and can be recorded again.
  `transaction_id` (in the same places, never with `account_id`) links one
  of the caller's existing transactions instead, for example a bank
  transfer imported from a statement: a posted expense for money out
  (lent, repaid) or income for money in (borrowed, received back) of
  exactly the amount (a repayment's `original_amount` counts too). It is
  re-typed to `lending_transfer` (uncategorized; transaction history
  `linked_to_loan`), so the balance is unchanged and it leaves income,
  spending and budgets. `GET …/link-candidates` (`repayment_id` for a
  repayment) lists the eligible ones within 30 days, closest first. 422
  `lending_link_ineligible` (`params.reason` as for transfer conversions,
  e.g. `already_transfer`, `group_linked`, `wrong_direction`, or
  `linked_elsewhere`: another feature already uses it, such as a loan EMI,
  a reimbursable expense or claim, a kitty, an investment flow, a gift, an
  owned item's purchase, cover, service or sale, or a cash envelope; such
  transactions are not suggested either),
  `lending_link_amount_mismatch`; 409 `transaction_already_linked` (a
  transaction stands for one loan or repayment side only),
  `account_already_linked`. Linking is audited. The other person's own
  links never reach you, in the API or in your data export: their
  transaction IDs, their forgiveness's `gift_record_id`, an item loan's
  `owned_item_id`, and what the creator of a declined loan did with their
  transfer (timeline `declined_transfer_voided` / `declined_transfer_kept`
  and `declined_transfer_kept_at` are theirs only).
- **Item loans.** A shared item loan is confirmed by the person who did
  not record it (`…/acknowledge`): the borrower confirms they have it; when
  the borrower recorded it, the lender confirms they lent it. Until then
  the person who recorded it edits it directly (`PATCH`); afterwards its
  name, photo, condition note and due-back date change only through
  `POST /lend-borrow/items/{id}/proposals` and the other person's
  `…/proposals/{proposalId}/accept` (or `reject`; the proposer may
  `withdraw`): 422 `terms_need_acceptance` for a `PATCH`,
  `edit_pending_directly` before confirmation, `item_loan_not_shared` for
  a private record; 409 `proposal_pending`. A photo in a pending proposal
  is readable by both people. Notes stay private and free to edit; the
  give-away and lost-or-damaged notes are shared.
- **Group balances.** `POST /lend-borrow/group-conversions` (either member
  of a pair; amount defaults to the group's suggestion, at most what either
  owes or is owed: 422 `no_balance_to_move`, `amount_exceeds_group_balance`;
  409 `conversion_pending`). When the other member confirms, a confirmed
  settlement with `converted_to_iou: true` and `iou_id` is recorded (409
  `group_balance_changed` if the balance no longer covers it). Such
  settlements cannot be voided, disputed, corrected or linked (422
  `settlement_converted_to_iou`).
- **Elsewhere.** `/analytics/accounts` returns `recorded` (owed to me, I
  owe, net worth with them, per currency; `recorded_label_code`
  `recorded_not_guaranteed`); `/dashboard/widgets` has `lend_borrow`;
  `/calendar` has `iou_promise` (with `party_kind`; `title` is the name
  only when named, otherwise empty for the client to translate) and
  `item_due_back`; `/search` has the
  `ious` section (by the other person's name; `party_kind` named, deleted or montra_user and `name` only when named, never display text); `/limits` has
  `max_open_ious` and `max_open_item_loans` (500 each, 422
  `record_limit_reached`); transactions have the type `lending_transfer`;
  uploads have the purpose `item_loan_photo` (location metadata refused).
- **Notifications** (category `lend_borrow`) carry the §2.7 texts only, never
  amounts, item names or notes.

## Kitty notes

A group pool held by one member (tag `Kitty`, docs/FEATURES.md §3.36,
ADR-055). Montra never holds, collects or moves money; every amount is
reported by the people involved.

- **Visibility.** Active members of the group read its kitties; a `draft`
  only its creator and its holder. Everyone else (non-members, former
  members, someone else's draft) gets 404. `my_role` is `holder`,
  `member` or `viewer` (in the group, not in the kitty). The holder and
  group admins see every contribution, each member's pledge and payments
  and `not_yet_paid`; a plain member sees their own, `paid_count` /
  `pledged_count` ("3 of 6 have paid") and everyone's positions, and the
  history omits other members' contribution events. Discrepancies and
  voids are visible to every member.
- **Creates** (`POST /groups/{id}/kitties`, `/kitties/{id}/contributions`,
  `/top-ups`, `/cash-counts`, `/handovers`) need `Idempotency-Key`. Every
  state change carries the kitty's `version` (contribution, handover and
  settlement actions carry that record's); a stale one answers 409
  `VERSION_CONFLICT`. `permissions` in the detail says what the caller may
  do now; the server re-checks.
- **States.** `draft → collecting → active → closing → closed`, or
  `cancelled` (only while nothing was confirmed or spent: 422
  `kitty_in_use`). Collecting starts only after the holder accepted
  (`accept-holding`; with `start_requested` it starts on acceptance). The
  first kitty expense or `start-spending` makes it `active`. Actions in the
  wrong state answer 409 `kitty_state` (params `state`).
- **Figures.** `cash_on_hand` and `cash` (contributions − expenses +
  advances − refunds + top-ups ± discrepancies ± carry, `total` equal to
  `cash_on_hand`) and each member's `position` (contributed − shares +
  adjustments), `advances` and `net` are derived on every read; Σ
  positions + Σ advances = cash on hand. Reported contributions never
  count. Contributions in another currency keep `original_amount` and the
  disclosed `fx_rate` (kitty units per original unit; half away from
  zero).
- **Kitty-paid expenses.** `POST /groups/{id}/expenses` (and `PATCH`) take
  `payer_kitty_id` instead of `payers` (only kitty members pay from a
  kitty; participants must be in the kitty: field code
  `kitty_member_required`). The expense has `paid_by_kitty` and no
  payers, and group balances leave it out. More than the cash on hand
  answers 422 `kitty_insufficient_funds` (params `available`, `shortfall`,
  `currency`, `can_advance`, `kitty_id`); the holder resends with
  `kitty_advance: true`. A kitty in another currency takes its amount as
  `original_amount` in the kitty currency (field code `kitty_currency`).
  Who paid cannot change on edit (422 `kitty_payer_fixed`); a closing or
  closed kitty takes no expenses (409 `kitty_not_open`).
- **Counts and handovers.** A count that differs needs `reason` (422
  `kitty_count_differs`, params `expected`, `counted`, `difference`);
  `unexplained` records a discrepancy treated by `treatment`
  (`holder_absorbs` default, or `split_equally`). Accepting a handover
  takes the amount `received`; a difference is a discrepancy attributed to
  the outgoing holder, who absorbs it (`holder_absorbs`, spec §1.6 G3,
  whatever the kitty's `unexplained_treatment`). One pending handover at a
  time (409 `kitty_handover_pending`).
- **Holder replacement.** When the holder deleted their account,
  `permissions.can_replace_holder` is true for group admins (only), who
  send `POST /kitties/{id}/handovers` themselves (anyone else: 403). The
  handover has `replacement: true` and `requested_by`; the history kind is
  `holder_replacement_requested`. The new holder accepts as usual but
  without `received` (a non-zero amount answers 422): the cash on hand at
  that moment is recorded as a discrepancy (`source` `handover`)
  attributed to the deleted holder, who absorbs it; the history kind is
  `holder_replaced`. A replacement also works while the kitty is
  `closing` (ADR-056): before settlements exist it works as above; a
  donate/treat waiting for approvals already went back to rule selection
  when the holder's account was deleted (history `treat_cancelled`, the
  holder and admins asked to choose a rule), and `donate` answers 422
  `kitty_holder_deleted` until the holder is replaced; once
  settlements exist nothing is expected (no discrepancy) and the
  settlements stay with the deleted holder. Any group admin may cancel a
  pending replacement; `permissions.can_cancel_handover` says whether the
  caller may cancel the pending handover.
- **Close plan.** `GET /kitties/{id}/close-plan?rule=` previews a rule
  (frozen once closing starts). Each line has `contributed`, `shares`,
  `adjustments` (holder, admins and the person only), `position`,
  `advances`, `net`, `rule_adjustment`, `treat_share`, `remainder`,
  `entitlement` and `settle`; `sum` is always 0. `POST …/close` (holder or
  admins; 422 `kitty_contributions_pending`) creates kitty settlements;
  `…/settlements/{sid}/{report|confirm|dispute|waive|move}` follow
  `proposed → user_reported_paid → confirmed`. `roll_over` needs
  `rollover_target_kitty_id` (an open kitty of the group: 422
  `kitty_rollover_target`; with the same holder, 422
  `kitty_rollover_holder`, and currency, 422 `kitty_rollover_currency`:
  roll-over moves no money, ADR-056); a repeating kitty may leave it out
  and rolls into its next period, which starts collecting at once.
  `donate` needs `treat_description` and every member's `approve-treat`;
  a kitty in another currency also needs `fx_rate` (group-currency units
  per kitty unit, shown to members as `treat_fx`; 422
  `kitty_fx_rate_required`).
- **Closing rounds (ADR-056).** While a donate/treat waits, any member who
  has not answered may `POST …/decline-treat` (409 `kitty_treat_answered`
  after answering): the plan goes back to rule selection
  (`close_awaiting_rule: true`, no `close_plan`; the kitty stays
  `closing`). The holder or an admin then `POST …/close` again
  (`permissions.can_close`), or changes the rule while the treat still
  waits (`permissions.can_change_close_rule`). Each frozen plan is a new
  `close_round`; `treat_approvals` lists the current round's approvals.
- **Deleted counterparties (ADR-056).** A settlement whose payee deleted
  their account is resolved by Montra: a payment already reported is
  confirmed, anything else waived (`resolution: counterparty_deleted`,
  history `settlement_resolved`, audit `resolved_counterparty_deleted`,
  a notice to the other party). A deleted payer changes nothing: the payee
  confirms or waives as usual.
- **Group balances.** `move-position` (or a settlement's `move`) turns a
  member's kitty amount into a debt with the holder in group balances
  (`kitty_moved` per member; 422 `kitty_position_zero`,
  `kitty_holder_position`, `kitty_counterparty_deleted`). While closing,
  `move-position` moves the caller's open settlements so the kitty can
  close (422 `kitty_treat_pending` while a treat waits for answers). A
  kitty in another currency (`group_currency` differs,
  `permissions.move_needs_rate`) takes `fx_rate`, group-currency units per
  kitty unit that the member confirms (422 `kitty_fx_rate_required`); the
  move keeps the kitty amount and the rate, disclosed in the history
  (`position_moved` params `fx_rate`, `group_amount_minor`). From
  there `POST /lend-borrow/group-conversions` makes it an IOU. Leaving the
  group answers 422 `kitty_position_open` or `hand_over_first`; archiving
  or deleting it 422 `kitty_active`. Group activity has `kitty_started`,
  `kitty_closed` and `kitty_position_moved` (entity `kitty`, summary
  `kitty_name`, `close_rule`).
- **Elsewhere.** `GET /kitties` (my open kitties) feeds the `kitty`
  dashboard widget; `GET /kitties/held` gives "Held for others" per
  account the holder chose (`PUT /kitties/{id}/holder-account`);
  `account_id` on contributions, confirmations and settlements records a
  `kitty_transfer` (never income or spending); `/limits`-style caps: 20
  open kitties per group (422 `record_limit_reached`), 100 members.
- **Notifications** (category `kitty`) carry the §1.9 texts only, never
  amounts or notes; kitty and group names are cleaned. The low-balance
  alert reaches the holder and admins at any group notification level;
  also "The treat for {kitty} was declined.", "{kitty} needs a close
  rule." and "A settle-up in {kitty} was resolved.". Editing or deleting a
  kitty-paid expense notifies every kitty member (group activity, at their
  own level).

## Gift Register notes

The Shagun & Gift Register (tag `Gift Register`, docs/FEATURES.md §3.37):
a private record of gifts given and received, by family.

- **Visibility.** Each person has one register (created on first use).
  The owner and the one co-editor see and change every part of it; any ID
  outside a register you own or co-edit answers 404. Lists, settings,
  seasons and export take `register_id` (default: your own); records
  addressed by ID resolve their register themselves.
- **Co-editor invitations.** Only the owner invites (`PUT
  /gift-register/co-editor` with `version` and a friend's `user_id`: 422
  `co_editor_must_be_friend`; one co-editor: 409 `co_editor_exists`; one
  pending invitation: 409 `co_editor_invitation_pending`; re-inviting the
  same person answers the register unchanged), sees the pending one as
  `invitation` on `GET /gift-register`, and cancels it with `DELETE
  /gift-register/co-editor/invitation?version=`. The invitee lists
  `GET /gift-register/invitations` and answers `POST
  /gift-register/invitations/{id}/accept` (answers the register; 409
  `invitation_not_pending`, 422 `co_editor_must_be_friend`) or `…/decline`;
  anyone else gets 404. Nothing is visible before accepting. `DELETE
  /gift-register/co-editor` (owner) and `POST
  /gift-register/registers/{id}/leave` (co-editor) end access in that
  request.
- **Creates** (`POST` families, events, gifts, seasons, envelopes,
  `mark-given`, `envelopes/count`, `envelopes/deposit`) need
  `Idempotency-Key`; edits, voids, restores, deletes and envelope
  recounts carry `version` (409 `VERSION_CONFLICT` when stale; a recount
  sends the saved count's version, a first count none).
- **Void, not delete.** `POST /gift-register/gifts/{id}/void` (`version`,
  optional `reason` ≤ 200) and `…/restore` (`version`); `DELETE
  /gift-register/gifts/{id}` voids too. A gift has `voided`, `voided_at`,
  `voided_by` and `void_reason`; lists return voided gifts (`status=all`
  by default; `active` or `voided` filter) but every total, the
  reciprocity, suggestions, seasons and envelope totals leave them out.
  409 `gift_voided` (edit or void a voided gift), `gift_not_voided`,
  `envelope_number_taken` / `transaction_already_linked` on restore.
  Restoring an entry, or editing one into an event's cash already counted
  and deposited in that currency, answers 409 `count_deposited` (as a new
  entry would); a linked gift's currency cannot move away from its
  transaction's (422 `gift_currency_mismatch`).
- **Your own links stay yours.** `linked_transaction_id`,
  `iou_forgiveness_id` and `owned_item_id` are returned only to the person
  whose transaction, forgiveness or item it is (the adder for the last
  two); the owner's data export leaves out the co-editor's.
- **Rule override.** Events take `rule_override` (`kind`, `percent`,
  `shagun_rounding`) on create and edit (`clear: ["rule_override"]`
  removes it); the suggestion then has `rule_source: event`.
- **Families are private contacts**, never Montra users. A typed
  `family_name` (gifts, envelopes, `host_family_name`) uses the one active
  card with that name or creates one (`family_created` in the envelope
  result). Delete only without gifts (409 `family_has_gifts`), else
  archive.
- **Reciprocity** (`reciprocity` on the family card and their events):
  `received` (they gave you), `given` (you gave them), `totals` per
  currency (cash and items' estimated value kept apart) and `notice` "This
  is a record, not money owed." No response uses the words owe, due or
  debt.
- **Suggestion** (`suggestion` on their events, `GET
  /gift-register/suggestion`): `available`, `amount`, `rule`,
  `rule_source` (register, event, request), `basis`, `fallback`,
  `rounded`, `reason_code` when there is none (`no_history_no_relation`,
  `no_relation`, `no_relation_amount`, `suggestions_off`, `no_family`) and
  `steps` (`last_received`, `percent_added`, `average`, `relation_amount`,
  `no_history`, `shagun_rounding`, `result`) with their amounts and an
  English `text`; clients localize by code.
- **Envelopes.** Each entry answers the running `totals` per currency,
  `count` and `next_envelope_number` (409 `envelope_number_taken`). Count:
  `counted` or `lines` (note/coin denominations, exact sum); difference =
  counted − entries. Deposit: `splits` must add up to the counted cash
  (422 `deposit_total_mismatch`; 422 `count_first`; 409 `count_deposited`,
  also for new cash entries in a deposited currency).
- **Money.** Payments (`payment`) and deposits are the caller's own
  transactions in "Gifts given" / "Gifts received" (created when missing);
  `linked_transaction_id` is shown only to the person who can see that
  transaction (422 `gift_transaction_type`, `gift_currency_mismatch`; 409
  `transaction_already_linked`).
- **Elsewhere.** `GET /calendar` kind `gift_event` (amount: the planned
  amount, status `paid` once a gift given is recorded), so their events
  also appear in Upcoming; `GET /gift-register/upcoming` feeds the
  `gift_events` dashboard widget; search sections `gift_families` and
  `gift_events`; notification category `gift_register`; file purpose
  `gift_photo`; `GET /limits` `max_gifts` (5,000) and `max_gift_families`
  (2,000); export sections `gift_register`, `gift_families`,
  `gift_events`, `gifts`, `gift_envelope_counts`, `gift_seasons`,
  `gift_register_invitations`. Season budget alerts are budget alerts
  (ADR-057): `GET /budget-alerts` and `/dashboard/planning` items have
  `source` (`budget` or `gift_season`), `budget_id` only for budgets,
  `gift_season_id` and `currency` for seasons (`budget_name` holds the
  season's name), and are snoozed or dismissed with `PATCH
  /budget-alerts/{id}`; a season's `alerts` carry the same `id`, `status`
  and `snoozed_until`. Lend &
  Borrow's forgive takes `record_as_gift` (default true) and
  `gift_family_id`, and returns `gift_record_id`. Things I Own's `…/end`
  with `record_gift` records a given-away item (source `things_i_own`,
  `owned_item_id` on the gift; voiding the gift keeps both links).
- **Export** (`GET /gift-register/export?format=csv|pdf[&event_id=]`, rate
  policy `export`): CSV with formula-safe cells or PDF (up to 5,000 rows,
  422 `pdf_too_large`).

## Things I Own notes

Items with a life (tag `Things I Own`, docs/FEATURES.md §3.38). Everything is
private to its owner: anyone else gets 404 on every route.

- **Creates** (`POST /owned-items`, `…/services`, `…/readings`,
  `…/check-ins`, `…/end`, `…/claims/{id}/replacement`, `…/claim-packs`,
  `/owned-items/inventory/exports`) need `Idempotency-Key`. Every other
  change carries the item's `version` (claims carry the claim's); a stale
  one answers 409 `VERSION_CONFLICT`. An item whose life has ended answers
  422 `item_ended`; a lent item changes only through Lend & Borrow (422
  `item_on_loan`).
- **Sources.** `GET /owned-items/prefill` shows what a `transaction_id`,
  `receipt_id` (its pages become the invoice) or `wishlist_item_id` (a
  bought Think Twice item: 409 `already_tracked` once tracked) fills in.
  Several items can share one transaction; their `price` shares add up to
  no more than its amount (422 `price_share_exceeded`, params `remaining`,
  `currency`, `transaction_amount`). The item uses the transaction's
  currency. A voided linked transaction leaves the item with the warning
  `linked_transaction_voided`.
- **Text.** Serial and model numbers are allowed; card, account and policy
  numbers are refused with field code `contains_secret`; a policy
  reference keeps at most 4 letters or digits (field code `masked_only`).
- **Badges and dates** are computed on every read in the person's time
  zone: `returnable` (to `return_closes_on`), `in_warranty`,
  `extended_warranty`, `insured`, `out_of_warranty` (only when a warranty
  was recorded); none once the item's life has ended. `check_it_now`
  appears within 30 days of a warranty end.
- **Money.** `cost_of_ownership` is per currency with itemized `parts`
  (purchase, extended warranty, insurance, service, accessory, and a
  negative sale) whose sum is exactly `total`; currencies are never added.
  Accessories are items linked with `parent_item_id` (on create, or
  `PATCH /owned-items/{id}`; `clear: ["parent_item_id"]` unlinks). One
  level only: 422 `VALIDATION_ERROR` on `body.parent_item_id` with code
  `accessory_parent_invalid`, `accessory_of_itself`,
  `accessory_parent_is_accessory`, `accessory_has_accessories` or
  `accessory_parent_ended` (the parent's life has ended). List
  items carry `accessory_count`; item references (`accessories`, `parent`,
  …) carry `version`.
  `cost_per_use` uses the item's currency only (`excluded_currencies`
  lists the others), rounds half away from zero, and sets `estimated:
  true` for estimated uses; `value.estimated` marks straight-line
  depreciation, and inventory totals carry `estimated` when any value is
  an estimate. Clients must label these "estimated".
- **Files.** Photos are uploads with purpose `owned_item_photo`; invoices,
  warranty cards and job cards `owned_item_document` (images or PDF);
  images with location metadata are refused (`location_metadata`). They
  count toward the storage allowance.
- **No public links.** A claim pack (`POST …/claim-packs`, only the ticked
  `parts`; 422 `claim_part_empty` with `params.part` when a ticked part has
  nothing) and an inventory export answer no URL. `…/claim-packs/{id}/access`
  and `/owned-items/inventory/exports/{file_id}/access` issue short-lived
  signed links for the owner only (410 once expired).
- **Prompt.** `GET /owned-items/track-prompt?transaction_id=` answers
  `show` with a `reason` (`eligible`, `disabled`, `not_expense`,
  `below_threshold`, `other_currency`, `category_not_included`,
  `dismissed`, `already_tracked`); `POST /owned-items/track-prompt/dismissals`
  hides it for good on one transaction.
- **Elsewhere.** `GET /calendar` kinds `warranty_end`,
  `return_window_end`, `service_due` (entity `owned_item`); `GET /search`
  section `owned_items` (name, model, serial); dashboard widget
  `ownership` reads `GET /owned-items/summary`; notification category
  `ownership`; `GET /limits` `max_owned_items` (1,000); export sections
  `owned_items`, `owned_item_*` and `ownership_settings`. Lend & Borrow
  `owned_item_id` on a lent thing moves the item through `lent`; Think
  Twice items show `owned_item_id`.
- **Given away as a gift.** `POST /owned-items/{id}/end` with `kind`
  `given_away` takes `record_gift` (`family_id` of your own register, or
  `family_name`: the one active card with that name or a new card;
  `estimated_value`, default the purchase price in the item's currency;
  `currency`; `note`). It records a gift given (an item, always shown as
  estimated) on your own Gift Register and links both ways
  (`disposal.gift_id`, the gift's `owned_item_id`). Field errors come under
  `body.record_gift.*` (another kind, a missing family, a value of zero, a
  missing estimate for a free item, `contains_secret` in the note); the
  gift caps apply (422 `record_limit_reached`); nothing is ended when the
  gift is refused.

## My Price Book notes

Prices actually paid (tag `Price Book`, docs/FEATURES.md §3.39). Everything
is private to its owner: anyone else gets 404 on every route.

- **Creates** (`POST /price-book/products`, `…/points`, `…/fuel-fills`,
  `/price-book/receipts/{id}/points`, `/price-book/inflation/snapshots`)
  need `Idempotency-Key`. Changes carry the record's `version` (deletes as
  `?version=`); a stale one answers 409 `VERSION_CONFLICT`. Settings and
  official figures use version 0 before their first save.
- **Exact numbers.** Every per-unit price (and average, cost per km,
  median) is a `PriceExactAmount`: `rounded` (Money, half away from zero),
  the exact `numerator`/`denominator` in minor units and `decimal` (major
  units, 6 places) so clients can show the rounding. Percentages are
  `PriceRatio` (`basis_points`, `percent`, exact fraction). A point returns
  `paid`, `quantity`, `pack`, `unit_factor` and `total_units`, so
  per-unit = paid ÷ total_units can be reproduced; never recompute money
  with floating point.
- **Units.** kg, g, L, ml, piece, pack, km, hour, visit, month. A pack unit
  must be in the product unit's dimension (field code `unit_dimension`);
  the unit is locked once the product has points (422 `unit_locked`, param
  `unit`). Fuel products use L (field code `fuel_unit`) and a vehicle in
  Things I Own measured in km (422 `vehicle_needs_km`; field code
  `vehicle_ended`). A fuel product linked to a vehicle takes bought prices
  only as fill-ups (`…/fuel-fills`, with `transaction_id` for "Add to
  Price Book"): a bought point by hand, from a transaction or a receipt,
  or a price check changed to bought, answers 422 `fuel_fill_required`
  (param `product_id`); price checks are fine; receipt suggestions mark
  such matches `fill_up_required` and leave them out of `found_count`
  (ADR-067).
- **Cheapest store.** `cheapest_90d`: bought points with a store observed
  after today − 90 days (89 days old counts, 90 or 91 does not), per
  currency, with `considered` and `stores`.
- **Hint.** `point.usual` (absent until 3 earlier bought points exist in
  the point's currency): `usual` (median of the last 5 earlier bought
  points, all stores), `change`, `triggered` (change ≥ `threshold_pct`,
  from `PUT /price-book/settings`, 5–50, default 15) and `basis` (the
  points used). Seen points are compared but never in the basis.
- **Shrinkflation.** `point.pack_change` / `product.pack_changes`: the pack
  size differs from the last point at the same store; `shrinkflation` when
  it got smaller and the pack price stayed within ±2 %; `per_unit_change`
  is the increase. Product `flags`: `shrinkflation` (last 12 months),
  `price_above_usual` (the latest point triggered the hint).
- **Sources.** `transaction_id` (an expense, or your share of a group
  expense; 422 `transaction_voided`; 409 `price_already_added` when already
  added to that product): amount, date, currency and merchant come from it
  and a later change of paid or date answers 422 `linked_to_transaction`.
  Receipts: only reviewed values (422 `receipt_not_reviewed`,
  `receipt_incomplete`); suggestions list each line's matching products,
  `already_added`, `preview_per_unit` for the suggested pack and quantity,
  and a `track` prefill for unmatched lines with a price.
- **Fuel.** `price_per_litre` (in the currency's precision) or `total`
  (exactly one; `total_exact` shows litres × price before rounding), or a
  `transaction_id`. 422 `not_fuel`, `fuel_vehicle_required`,
  `odometer_out_of_order`; a fuel product with fill-ups stays in fuel mode
  (422 `fuel_has_fills`). Each reading is added once to the vehicle's usage
  (`owned_item_usage` source `price_book`), moved when corrected and
  removed with the fill-up. `GET /price-book/vehicles/{id}/fuel` returns
  full-to-full `segments` (the fills counted, distance, litres,
  `km_per_litre`, `cost` and `cost_per_km` unless the fills mix currencies),
  `pending_point_ids`, totals and `monthly` spending.
- **My inflation.** `GET /price-book/inflation`: `currencies[]` (never
  mixed) with `rate` (absent for an empty basket), `rows[]` (spend, weight,
  old and new averages, change, contribution), `earlier_total`,
  `recent_total`, `spending`, `coverage` (absent without spending) and
  `low_coverage` (under 10 %); `not_in_basket[]` with a reason; the
  `benchmark` you typed in. Snapshots: one per currency per day (409
  `snapshot_exists`; 422 `basket_empty`).
- **Archive.** 409 `product_already_archived` / `product_not_archived`; a
  price for an archived product answers 422 `product_archived`. Names are
  unique per person (409 `product_name_taken`).
- **Paging.** The product page carries the newest 200 points (`point_count`
  is the total); `GET /price-book/products/{id}/points` pages through all of
  them (`meta.next_cursor`). The list is at most 500 products, not paged.
- **Elsewhere.** `GET /search` section `tracked_products` (name or group);
  insight subtype `price_above_usual` (kind `anomaly`, rule code
  `per_unit_above_median_of_last_5_by_threshold`, evidence refs
  `tracked_product` and `price_point`); `GET /limits` `max_tracked_products`
  (500) and `max_price_points` (20,000), 422 `record_limit_reached`; export
  sections `price_book_*`.

## Money Map notes

Money Map & Trusted Contact (tag `Money Map`, docs/FEATURES.md §3.40,
ADR-054). The owner's routes answer only for their own map (anyone else
gets 404, or 422 `money_map_not_started` before `POST /money-map/start`).

- **Never secrets.** Every text field (entries, the letter, request notes)
  is refused with 422 `VALIDATION_ERROR`, detail code `contains_secret`
  and the field (`body.fields.label`, `body.letter`, `body.note`, …) when
  it looks like a password, PIN, OTP, CVV, net-banking ID, full account,
  card or policy number, Aadhaar or PAN — including any run of 9 or more
  digits that is not a phone number with + and the country code, a date or
  an amount grouped like one (`5,00,000`, `1,000,000.50`, under 13
  digits). Digits of other scripts (Devanagari, fullwidth), no-break or
  thin spaces, other dashes, underscores, dot- or slash-separated groups
  (`3001.2345.6789`) and invisible characters are read as plain digits and
  separators, and Hindi labels (पिन, ओटीपी, पासवर्ड, खाता संख्या …) count
  like English ones; `last4` keeps at most 4 letters or digits
  (`masked_only`); `phone` takes + and the country code (8–15 digits),
  exactly 10 digits or a 6–8 digit local number (`invalid_phone`
  otherwise). A field the section does not use answers
  `field_not_allowed`. The value is never echoed in the error.
- **Masked copies.** Previews, snapshots and PDFs mask text that matches
  the same check, mostly names of records pulled from Montra (`SBI
  30012345678901` → `SBI ••••8901`); the document and each section carry
  `masked: true` when something was masked.
- **Entries.** `POST /money-map/entries` (Idempotency-Key) adds typed
  fields or pulls a record (`source_type` account, bill, subscription,
  recurring_rule or owned_item; 404 for anyone else's; 409
  `already_in_map`). Pulled records are read live (`live`) until release;
  open IOUs are included automatically (`automatic` in owed_to_me and
  liabilities), and so are open Loans & EMI Planner loans (`kind` `loan`
  in liabilities, labels and figures only) and active Investments & Net
  Worth holdings (`kind` `holding` in investments). Edits carry `version`
  (409 `VERSION_CONFLICT`).
- **Map changes** (sections, letter, review, rules, revoke) carry the
  map's `version`. Completeness is sections filled / sections marked
  relevant.
- **Re-authentication.** `PUT /money-map/release-settings`, contacts
  create/update/remove, `…/share` and `…/requests/{id}/deny` answer 401
  `REAUTH_REQUIRED` unless the session re-authenticated recently
  (`POST /auth/reauthenticate`, with the two-step code when it is on).
- **Consent.** The first save of the release rules needs `consent_version`
  equal to `consent.version` from `GET /money-map` (422
  `consent_version_outdated`); it records `money_map_release`, which
  `POST /me/consents` refuses and `/legal` lists.
- **Contacts** are friends only (404 otherwise), up to 3 (422
  `contact_limit_reached`). With `request_mode: two_required`, when fewer
  than two invited or accepted contacts remain (removed, declined, account
  deleted, blocked) the mode switches to `any_one` and the owner gets a
  `money_map_mode_changed` notification. `GET /money-map/trusted` is the contact's list;
  its items never depend on the map's content, and `state` stays
  `nothing_visible` while check-ins are under way. Accept/decline carry the
  row's `version` (409 `already_answered`). `…/request` (Idempotency-Key)
  answers 409 `already_requested` (once per cycle), 422 `request_blocked`
  (30 days after a denial) or 422 `not_requestable`.
- **Copies.** `GET /money-map/snapshots/{id}` (logged as a view) and
  `…/pdf` (logged as a download; `application/pdf` streamed in the
  response, watermarked, no public link) answer 404 once revoked, purged
  or for anyone else. Idempotent replays return the current state; the
  idempotency record never stores map content.

## Automation Rules notes

"When a transaction looks like this, do that" (tag `Automation`,
docs/FEATURES.md §3.41, ADR-058). Every route is owner-only (404 for
anyone else).

- **Rules.** `GET /automation/rules` lists the rules in order with stats
  (`matches_30d`, `last_matched_at`), `max_rules` (100) and
  `unavailable_actions`. `POST /automation/rules` (Idempotency-Key) takes a
  name, `match_mode` (`all`/`any`), 1–10 `conditions`, 1–10 `actions`,
  `sources` (default all), `run_on_edit` and `overwrite_manual` (default
  off). Text matching is literal and case-insensitive (`contains`,
  `starts_with`, `equals`); amounts are decimals with a `currency` (other
  currencies never match). Each action kind once, `stop_processing` last.
  Validation answers 422 `VALIDATION_ERROR` with one detail per problem
  (`unsupported_operator`, `out_of_range`, `range_order`,
  `stop_not_last`, `duplicate_action`, `contains_secret`, `not_found` for
  a reference that is not yours, …). `PATCH` is versioned and every save
  is a new rule version; `DELETE ?version=` hides the rule but keeps its
  history; `POST …/duplicate` copies it, switched off, right after the
  original; `POST /automation/rules/reorder` takes every rule id
  (409 `rules_changed` otherwise). 422 `record_limit_reached` at 100.
- **When rules run.** On every new expense, income, refund or
  reimbursement from the rule's sources (`manual`, `import`, `receipt`,
  `recurring`, `integration`), inside the create's database transaction,
  after category rules; on the person's edits when `run_on_edit`. The
  create response already shows the changes. Rule changes never run rules
  again. `mark_reimbursable` marks the expense in Reimbursement Claims
  (`GET /claims/reimbursables`, `source` `rule`).
- **Preview.** `POST /automation/preview` with `rule_id` or a draft
  `rule`, over `from`/`to` (default the last 90 days): counts and up to 200
  matched transactions with their `changes` (field, `from`, `to`),
  `effects` and `skipped` actions with a reason. 422
  `apply_range_too_large` over 50,000 transactions.
- **Apply to past.** `POST /automation/rules/{id}/runs` (Idempotency-Key,
  `from`, `to`, `version` = the version previewed) answers 202 with the
  run; poll `GET /automation/runs/{id}` (`processed`, `matched`,
  `changed`; during an undo `undone` and `undo_skipped` grow per batch).
  `POST …/cancel` (a queued run stops at once, a running one after its
  batch) and `POST …/undo` take the run's `version` (409
  `run_in_progress` — one run or undo per person at a time, also under
  concurrent requests — `run_finished`, `run_not_finished`,
  `run_already_undone`).
- **History and undo.** `GET /automation/transactions/{id}/history` lists
  what rules did (rule name and version, trigger, each change with undo
  state, proposals). `POST /automation/transactions/{id}/undo` undoes one
  rule's changes (`application_id`) or all; fields edited by hand since
  are left (`edited_by_hand`).
- **Proposals.** `GET /automation/suggestions?status=pending|all`;
  `POST …/{id}/confirm` records the group expense (you paid, split
  equally between the active members); `POST …/{id}/dismiss`. Both take
  `version` (409 `suggestion_not_pending`). Nothing is shared before a
  confirmation.
- **Elsewhere.** `GET /limits` has `max_automation_rules` and
  `max_automation_apply_transactions`; notifications use category
  `automation`; transaction audit events gain `automation_applied` and
  `automation_undone`.

## Cash Drawer notes

Counting cash accounts, resolving differences and envelopes (tag `Cash
Drawer`, docs/FEATURES.md §3.35). Every route is owner-only (404 for
anyone else) and works on cash accounts only (422 `not_cash_account`).

- **Denominations.** `GET /cash-denominations?currency=` returns the
  default set (none for currencies without one: `has_defaults: false`)
  merged with the caller's own; `PUT /cash-denominations/{currency}`
  replaces them (anything outside the default set is saved as an
  addition; `hidden` hides one).
- **Counts.** `POST /cash-drawer/accounts/{id}/counts` (Idempotency-Key,
  optional `envelope_id`): `total` is exactly Σ value × quantity,
  `expected` the ledger balance as of today (or the envelope's balance),
  `difference = total − expected`, status `matched` or `open`.
  `POST /cash-drawer/counts/{id}/resolve` (Idempotency-Key, `version`;
  409 `VERSION_CONFLICT`; 422 `count_not_open`) records `items` (expense,
  income or `atm_withdrawal` with `bank_account_id` and optional `fee`: a
  transfer from the bank account into the cash, never income, refused
  with a category; `bank_account_id`/`fee` are refused on expense and
  income), dated the count's day by default and never after it, then
  `remainder: unexplained` posts a balance adjustment with reason
  `cash_count_unexplained` for what is still unexplained (the balance then
  equals the count), or `leave` keeps `open_difference`.
  `GET /cash-drawer/accounts/{id}/counts` pages history and
  `GET /cash-drawer/counts/{id}` returns one count (its `transactions`
  include `type: transfer` with `transfer_id` for an ATM withdrawal);
  `balance_changed_since` and `changed_by` flag back-dated changes.
- **Envelopes.** Board `GET .../envelopes` (Unassigned = balance − every
  envelope). `POST .../envelopes/split` sets every active envelope and
  Unassigned: `envelope_sum_mismatch` (params `balance`, `total`) when it
  does not add up, 409 `envelope_balance_changed` when the balance moved.
  `POST .../envelope-moves` (`envelope_insufficient`). `POST .../expenses`
  (`envelope.mode` default | unassigned | envelope; 422
  `envelope_would_go_negative` with `available` and `shortfall` unless
  `cover` or `allow_negative`). `PUT /cash-drawer/transactions/{id}/envelope`
  moves a cash transaction (same warning). `POST /transactions` accepts
  optional `cash_envelope` `{envelope, cover?, allow_negative?}` for an
  expense on the caller's own cash account (otherwise 422 on
  `body.cash_envelope`), with the same warning; the response's
  `cash_envelope` names the envelope that paid. `POST
  /cash-drawer/envelopes/{id}/archive?version=` requires the current
  version (409 `VERSION_CONFLICT`). Moves are never transactions.
- **Shortcuts.** `POST .../atm-withdrawals` (bank → cash, optional `fee`
  as an expense on the bank account) and `POST .../deposits` (cash →
  bank) answer a `TransferDTO`; same currency only (`atm_currency_mismatch`).
- **Names in the person's language.** Transactions Cash Drawer records
  (both legs of an ATM withdrawal or cash deposit, the ATM fee, a count's
  unexplained adjustment) carry `description_code` (`atm_withdrawal`,
  `cash_deposit`, `atm_fee`, `cash_count_unexplained`) on
  `TransactionDTO`, `TransferDTO` and the count and envelope transaction
  lists, and no English `description` or notes: `description` is only a
  note the person typed. Show the code's label when there is no merchant
  or description.
- **Analytics.** Unexplained cash is its own line: `unexplained_cash` on
  `/analytics/cash-flow` totals and series (also from the rollups) and on
  `/analytics/categories` (kind expense), never in spending or a category;
  generated reports show it as its own "Unexplained cash" line (CSV,
  XLSX, PDF).
  `GET /cash-drawer/leak?months=` gives it per month and cash account with
  `unexplained_share_bp` of cash spending.
- **Elsewhere.** `GET /cash-drawer` feeds the `cash_drawer` dashboard
  widget; `AccountDTO.last_counted_at`; reminder notifications category
  `recurring`, event `cash_count_due`; export sections `cash_*`.

## Loans & EMI Planner notes

Amortization schedules beside the ledger (tag `Loans`, docs/FEATURES.md
§3.42, ADR-059). Everything is private to its owner: anyone else gets 404 on
every route.

- **Creates** (`POST /loans`, `/loans/{id}/events`, `/loans/{id}/links`)
  need `Idempotency-Key`. Every other change carries the loan's `version`; a
  stale one answers 409 `VERSION_CONFLICT`. An archived loan answers 422
  `loan_archived`; a closed one 422 `loan_closed` for new terms
  (`PATCH /loans/{id}`), new events, what-ifs and a lender table (void the
  foreclosure first).
- **Money and rates.** Amounts are decimal strings in, `Money` out. Rates
  are percent strings with up to 4 decimals (`"8.5"`), stored as parts per
  million of 1. Planner `*_minor` arrays are integer minor units of the
  plan's currency, aligned with `plan.debts`.
- **Calculations.** EMI = P·r·(1+r)ⁿ ÷ ((1+r)ⁿ − 1) rounded up; interest =
  round(opening × r) half away from zero; the last installment ends the
  schedule at zero (`totals.rounding_difference`). At 0 % the EMI rounds
  down and the remainder goes last. Every response with figures carries
  `explanations` (figure, formula, inputs, exact, result, rounding,
  estimate); rows carry `interest_exact`.
- **Never the ledger.** Creating a loan, linking payments and recording
  events change no balance. `account.adjust_target_balance` is what to send
  to `POST /accounts/{id}/adjustments` if the person chooses to make the
  account match the schedule.
- **Previews.** `POST /loans/preview` and `POST /loans/{id}/what-if` save
  nothing. Recording the same event with `POST /loans/{id}/events` gives
  exactly the `after` schedule. Prepayments and foreclosures take a date
  (`on`, on or after the first EMI; recorded ones today or earlier) and
  apply after the last installment due on or before it; rate changes and
  moratoriums take `from_installment`.
- **Matching.** `GET /loans/{id}/suggestions` uses one fixed rule: paid
  into the loan's account or naming the lender, within ±1 % of the amount
  and ±5 days of the due date (`rule_code`, `reasons`).
- **Rule codes:** `emi_below_interest`, `tenure_limit_exceeded`,
  `prepayment_exceeds_balance`, `before_first_installment`,
  `event_after_loan_end`, `moratorium_past_end`, `events_overlap`,
  `balance_too_large`, `event_not_supported`, `lender_row_invalid`,
  `account_not_liability`, `currency_mismatch`,
  `linked_installments_removed`, `installment_not_payable`,
  `installment_already_covered`, `link_exceeds_transaction`,
  `transaction_not_eligible`, `event_not_planned`, `event_already_voided`,
  `record_limit_reached` (50 active loans); 409 `installment_link_exists`;
  field codes `masked_only` and `contains_secret`.
- **Money Map.** Open loans (active or paused, not archived) appear in
  Money Map's liabilities `automatic` list as `kind` `loan`: `name` (the
  lender label), `loan_type`, `amount` (what the schedule says is owed
  today), `frequency` `monthly`, `next_date` (the next EMI still to pay)
  and `status`. The 4-character reference and the account are never sent;
  copies mask the label like any pulled record.

## Credit Card Manager notes

Billing cycles, statements and card EMIs on the existing credit-card
accounts (tag `Credit Cards`, docs/FEATURES.md §3.44, ADR-061). A card's
`id` is its account's ID. Everything is private to its owner: anyone else
gets 404 on every route.

- **Creates** (`POST /cards`, `/cards/{id}/statements`, `/cards/{id}/fees`,
  `/cards/{id}/emis`) need `Idempotency-Key`. Settings, archive, unarchive
  and removing a fee tag carry the card's `version`; editing or voiding a
  statement carries the statement's `version`. A stale one answers 409
  `VERSION_CONFLICT`; an archived card answers 422 `card_archived`.
- **Account fields.** `credit_limit` (more than 0), `statement_day`,
  `payment_due_day` and `last4` are saved on the account (they are the same
  columns `GET /accounts` shows). `last4` is exactly 4 digits (422 field
  code `masked_only`); the full card number is never stored.
- **Cycles.** Computed on read in the person's time zone: from the day
  after the previous statement date through this statement date (statement
  day clamped to the month's last day). `montra.total` = `spends` −
  `credits`; `payments` are shown and never counted. A cycle's `status` is
  `paid_in_full`, `minimum_paid`, `partially_paid`, `unpaid`, `overdue`,
  `paid_late` or `not_recorded` (then `estimated` is true,
  `estimate_amount` is Montra's total and there is no `minimum_due`).
  `paid_on_time` counts payments after the statement date through the due
  date and decides the status; `paid_after_due` (after the due date
  through the next statement date) never makes a statement paid in full
  or minimum paid, but turns `overdue` into `paid_late` once
  `paid_on_time` + `paid_after_due` reaches the minimum due. `remaining`
  is the statement amount less both, at least 0.
- **Comparison.** `GET /cards/{id}/cycles/{statement_date}`: `in_cycle`
  adds up to `cycle.montra.total` exactly (`counted` is +amount, −amount or
  0); `before_start` and `after_end` are counted transactions within 5 days
  outside the cycle (`explains_difference` when one alone equals
  `cycle.difference` = statement amount − Montra total);
  `carried_from_previous`; `explanation` codes `matches`,
  `difference_shown`, `carried_balance_possible`,
  `boundary_transaction_matches`, `not_recorded`.
- **Utilization.** `basis_points` = outstanding × 10000 ÷ limit rounded
  half up; `above_note` compares outstanding × 100 > limit × 30 exactly;
  `formula` explains it.
- **Payments** are `POST /transactions/transfers` from a bank account to
  the card. Montra never moves money.
- **Card EMIs.** `POST /cards/{id}/emis` creates exactly one Loans loan
  (`no_cost_emi` for a no-cost EMI, `consumer_durable` for a standard one)
  on the card's account and links it (`emis[].loan_id`); no balance
  changes. `first_due_on` defaults to the due date of the statement that
  includes the purchase (the recorded one's when recorded); a date sent
  must be after the purchase and within a year (422
  `card_emi_first_due_invalid`). `tenure_months` is at most 60 for
  `no_cost` and 120 for `standard` (422 `card_emi_tenure_too_long`, params
  `max`). Loans' refusals arrive coded: 422 `card_emi_loan_limit` (params
  `limit`: 50 active loans), `card_emi_terms_invalid` (params `field`), or
  Loans' own rule code (e.g. `balance_too_large`). `GET /loans/{id}` shows
  the purchase as `card_purchase` and raises no `account_differs` for it.
  When the server has no EMI hook it answers 503
  `FEATURE_NOT_CONFIGURED`, and `GET /cards` and `GET /cards/{id}` say
  `emi_available: false`.
- **Debt-free planner.** Managed cards come with their APR and
  minimum-due rule (`source` `card_manager`); other credit-card accounts
  as before (`source` `account`). A card's `balance` excludes `in_loans`,
  what its card EMI loans still owe, so nothing is counted twice.
- **Rule codes:** `card_account_not_credit_card`, `card_account_inactive`,
  `card_cycle_days_missing`, `card_archived`, `card_min_due_rule_incomplete`,
  `card_not_statement_date` (params `nearest`: the statement dates around
  it), `card_statement_in_future`, `card_minimum_above_amount`,
  `card_due_date_invalid`, `card_statement_voided`, `card_fee_not_spend`,
  `card_emi_not_purchase`, `card_emi_rate_not_allowed`,
  `card_emi_tenure_too_long`, `card_emi_first_due_invalid`,
  `card_emi_loan_limit`, `card_emi_terms_invalid`,
  `record_limit_reached` (30 cards); 409 `card_statement_exists`,
  `card_fee_exists`, `card_emi_exists`; field codes `masked_only` and
  `contains_secret`.

## Reimbursement Claims notes

Work expenses claimed back from a payer (tag `Reimbursement Claims`,
docs/FEATURES.md §3.43, ADR-060). Everything is private to its owner: anyone
else gets 404 on every route.

- **Creates** (`POST /claims`, `/claims/payers`, `/claims/{id}/payments`,
  `/claims/{id}/packs`) need `Idempotency-Key`. Every other change carries
  the claim's (or payer's, or settings') `version`; a stale one answers 409
  `VERSION_CONFLICT`. `actions` on a claim lists what may be done now.
- **Marks.** `POST /claims/reimbursables` marks up to 200 posted expenses
  for a payer (`payer_id`, or `payer_name` found case-insensitively or
  created), all or nothing (422 `not_reimbursable`, `expense_in_claim`);
  `POST /claims/reimbursables/remove` unmarks. `TransactionDTO.reimbursable`
  carries the mark (`status` unclaimed, in_claim, reimbursed, written_off);
  `GET /transactions` takes `reimbursable=true|false|unclaimed` and
  `reimbursable_payer_id`. Automation Rules mark through
  `claims.Service.SetReimbursableInTx`.
- **Claims.** One payer and one currency. An expense in another currency
  needs `fx_rate` (claim-currency units per one unit of the expense
  currency) or an `fx_rates` entry for its currency (422
  `fx_rate_required`); the item keeps the rate, the converted
  `claim_amount` (rounded half away from zero) and `rounding_delta`. An
  expense is in only one open claim (422 `expense_in_claim`). Items change
  only in a draft (422 `claim_not_draft`). Approval is per item:
  `approved_amount` at most the claim amount (422 `approved_above_claimed`),
  or rejected to `not_claimed` or `written_off`; unlisted items are approved
  in full. `totals.outstanding` = `approved` − `paid`, exactly.
- **Payments.** Record into an account (Montra records a `reimbursement`)
  or link an incoming transaction from `GET /claims/{id}/payment-candidates`
  (an `income` becomes a `reimbursement`, history `linked_to_claim`). Above
  what is still owed: 422 `claim_overpaid` (params `outstanding`,
  `currency`) unless `extra_as_other_income`. `TransactionDTO.claim_settled`
  is the part settling claims (never income or spending);
  `TransactionDTO.claim_reimbursed` is what came back of an expense.
  Removing a payment makes a linked transaction an income again
  (`unlinked_from_claim`); `void_transaction=true` voids one Montra
  recorded. A claimed expense or a claim payment cannot change amount,
  type or status, be voided (also in bulk), be refunded, become a transfer
  leg (`POST /transactions/transfers/convert`) or be added to a group from
  an Automation Rules proposal (422 `claim_linked`).
- **Net of reimbursements.** Every analytics, dashboard and report request
  takes `reimbursements=net|gross` (reports: `filters.reimbursements`);
  without it `GET /claims/settings` `net_of_reimbursements` applies (on by
  default). Budgets (`progress.spent`, with `refunds_restore` on) and
  insights follow the same setting; a claim payment never reduces their
  spending. Answers carry `reimbursement_view`; cash-flow totals carry
  `claims_reimbursed`. `/analytics/accounts` `recorded[].owed_by_employers`
  is approved-unpaid plus submitted claims, included in
  `net_worth_with_recorded`.
- **No public links.** `POST /claims/{id}/packs` answers no URL: the PDF
  holds the summary table plus only the ticked `parts` (`receipts`,
  `categories`, `descriptions`, `notes`, `csv`; 422 `claim_part_empty`);
  `POST /claims/{id}/packs/{pack_id}/access` (`file` pdf or csv) issues a
  short-lived signed link for the owner only (410 once expired).
- **Elsewhere.** `GET /claims/summary` feeds the "Owed by employers" card
  and the `claims` dashboard widget; `GET /search` section `claims`;
  notification category `claims` (event `claim_waiting`, deep link
  `/claims/{id}`); `GET /limits` `max_open_claims` (200) and
  `max_reimbursement_payers` (200); export sections `reimbursement_*` and
  `reimbursable_expenses`.

## Investments & Net Worth notes

Holdings with manual values, deposit maths, XIRR and the net-worth timeline
(tags `Investments` and `Net worth`, docs/FEATURES.md §3.45, ADR-062).

- **Privacy:** holdings are owner-only; anyone else's answer 404 on every
  route. Labels only: 8 or more digits in `label` or `institution_label`
  answer 422 `masked_only`; `ref_last4` keeps at most 4 letters or digits.
- **Creates** (`POST /investments/holdings`, `.../flows`, `.../values`)
  need an `Idempotency-Key`; edits and state changes (`PATCH`, `archive`,
  `restore`, `close`, `mature`) carry `version` (409 `VERSION_CONFLICT`).
  Voiding a flow or value keeps it as history (409 `already_voided`).
- **Exact figures:** maturity answers `value`, `basis` (`terms` or `bank`,
  localize with `label_code`), and `calculation` (formula, inputs,
  periods, `exact.decimal` before rounding and `exact.rounding_difference`).
  XIRR answers `rate_percent` (2 decimals) and `flows` (signed, with the
  value as the final inflow), or `available: false` with `reason`
  (`too_few_flows`, `no_sign_change`, `no_solution`, `no_value`).
- **Linking:** a flow's `transaction_id` must match exactly (422
  `transaction_mismatch` with `params.reason` amount, currency, direction
  or status; 409 `transaction_already_linked`). `GET .../link-candidates`
  and `GET .../sip-suggestions` list matches; accepting a SIP suggestion is
  a `sip` flow with `sip_due_on` (409 `sip_installment_recorded`).
- **Net worth:** `GET /net-worth?days=&display_currency=` answers stored
  daily snapshots plus today (`live: true`); each currency's `total` equals
  its parts. `converted` discloses `rates` and `unconverted` currencies.
  `GET /net-worth/breakdown?date=` answers 404 for a day without a snapshot.
- **Fair use:** 500 holdings that are not archived (`/limits`
  `max_holdings`; 422 `record_limit_reached`), 2,000 flows and 2,000 values
  per holding.
- **Money Map.** Active holdings (not archived, not matured, closed or
  renewed) appear in Money Map's investments `automatic` list (and in
  previews, snapshots and PDFs) as `kind` `holding`: `name` (the label),
  `detail` (the institution label), `holding_type`, `amount` (the latest
  value on or before today, or the net invested amount), `value_basis`
  (`recorded`, with `value_as_of` and `value_stale` after 90 days, or
  `cost`: shown "at cost"), `matures_on` (FD, RD and PPF) and `status`
  `active`. `ref_last4`, notes and the linked account are never sent;
  copies mask the label like any pulled record.

## Import from Splitwise notes

A Splitwise group export brought into an existing group (tag `Splitwise
import`, docs/FEATURES.md §3.46, ADR-063). File upload only; Montra never
connects to Splitwise.

- **Flow.** Upload the CSV with `POST /files/upload-intent` (purpose
  `splitwise_import`, 10 MB, the malware scan applies: 409
  `file_scan_pending` / `file_infected`), then `POST
  /groups/{id}/splitwise-imports` (`Idempotency-Key`, `file_id`) → a
  `draft` with the parsed members, suggested mapping (exact display name)
  and preview. `PATCH .../{batchId}` (versioned) sets `members` (name →
  user ID, `""` clears) and `rates` (currency → rate). `POST
  .../{batchId}/confirm`, `/undo` and `/discard` take `{version}`.
- **Who.** Group owners and admins change imports (members get 403);
  members read the history and batches; non-members get 404. This is the
  groups pattern for admin-only actions (member roles, group settings): a
  member can already see the group, so a refused change is 403; anyone
  else gets 404 and learns nothing.
- **Preview.** `preview.checks` compares, per currency, each member's
  rebuilt balance (every usable row, rows imported before included) with
  the Total balance row; `balanced` must be true. `blockers` lists why
  confirm would be refused now: `not_admin`, `group_archived`,
  `already_imported`, `members_unmapped`, `rate_required`,
  `totals_mismatch`, `nothing_to_import`. `skipped[].reason`: `zero_row`,
  `unknown_currency`, `invalid_date`, `invalid_amount`, `unbalanced`,
  `payment_shape`, `malformed_row`, `converted_too_small`.
- **Errors.** Create: 422 `splitwise_file_invalid` (`params.reason`:
  `empty`, `malformed`, `not_splitwise`, `too_large`, `too_many_rows`,
  `too_many_columns`, `cell_too_long`, `duplicate_member`, `no_total_row`),
  429 `daily_cap`. PATCH: 422 `VALIDATION_ERROR` with detail codes
  `splitwise_name_unknown`, `splitwise_member_not_active`,
  `splitwise_member_twice` (params `name`, `other`),
  `splitwise_rate_currency`, `splitwise_rate_invalid` (params `currency`).
  Confirm: 422 `splitwise_members_unmapped` (params `names`, comma and
  space separated, and `count`), `splitwise_rate_required` (params
  `currencies`, comma separated), `splitwise_totals_mismatch`,
  `splitwise_nothing_to_import`; 409 `splitwise_file_already_imported`,
  `splitwise_rows_already_imported`, `splitwise_import_not_draft`. Undo:
  409 `splitwise_import_changed` (params `reason`: `expense_changed`,
  `settlement_changed`, `commented`, `disputed`, `personal_record`),
  `splitwise_import_not_imported`.
- **Records.** Imported expenses and settlements carry `import: {source:
  "splitwise", batch_id, net}`; `net` marks a balance-preserving entry
  ("imported (net)", full cost in `notes`). An expense row with a negative
  cost (a Splitwise refund) is imported as a balance-preserving entry, not
  skipped (parser `splitwise-csv-2`). Rows in another currency keep
  `original_amount` and the entered `fx_rate` (`fx_rate_source` manual).
  One activity entry `splitwise_imported` (summary `count`, `expenses`,
  `payments`) per batch and `splitwise_import_undone` on undo, entity type
  `splitwise_import`; notifications link to `/groups/{id}/splitwise-import`.
- **Undo and comments.** Undo marks the expenses `deleted` and voids the
  settlements (nothing is hard-deleted). A comment posted while an undo runs
  waits for it; on an expense the undo removed it answers 409
  `expense_deleted`, so a comment either blocks the undo or is refused.
- **Limits.** 5,000 rows per export, 30 exports per person per 24 hours
  (`/limits`: `splitwise_import_max_rows`, `splitwise_uploads_per_day`).

## Tax Saver notes

The Tax Saver Tracker (India) (tag `Tax Saver`, §3.47, ADR-064) is a
tracker, not tax advice: no endpoint computes tax, an HRA exemption or a
qualifying donation amount, or recommends a regime.

- Years are start years in the path: `/tax-saver/years/2026` is FY 2026-27
  (1 April 2026 – 31 March 2027). A year without a limits table answers 422
  `tax_year_not_supported` (params `newest`, `oldest`).
- Every year response (`GET /tax-saver/years`, the overview, entry lists and
  details, documents, the summary) carries `limits`: `fy`, `start_year`,
  `from`, `to` (YYYY-MM-DD), `act` (`income_tax_act_1961` /
  `income_tax_act_2025`), `act_label`, `table_status` (`reviewed` /
  `pending_review`), `pending_review`, `review_note`, `source`, `disclaimer`
  and `disclaimer_code` (`limits_as_recorded_old_regime_check_professional`;
  localize with `fy`). Clients show the FY, the Act, the disclaimer and a
  "Pending review" badge on every screen.
- Overview rows (`TaxCategoryRow`): `entered` (Σ live entries), `pulled`
  (Σ confirmed sources), `included` (categories counted inside it), `total`,
  `counted` = min(total, limit), `excess` = total − counted, `remaining` =
  max(limit − total, 0) (absent without a limit), `explanation` (formula,
  inputs, rounding). `section_label` comes from the table; `former_section`
  is the 1961 section hint.
- Pulled sources (`sources[]`): kind `loan` (Loans' paid interest and
  principal per financial year) or `investment` (live invest and SIP flows
  per holding: PPF, NPS, and mutual funds as possible ELSS with `hint:
  confirm_only_if_elss`). `status` is `pending` until
  `PUT /tax-saver/years/{year}/sources/{kind}/{id}` (`version` 0 the first
  time, `decision` confirm|ignore, NPS `category`). Someone else's loan or
  holding answers 404. Non-INR sources carry `reason: currency_not_inr` and
  never count, even when confirmed. Archived loans and holdings stay
  sources (the year's payments still count).
- Lock: `POST .../lock` (`version`, 0 before the first save) stores a
  snapshot (`pulled_from: snapshot`); entry changes then answer 422
  `tax_year_locked`; `POST .../unlock` needs `confirm: true` (422
  `unlock_not_confirmed`; 422 `tax_year_not_locked`).
- Entries: Idempotency-Key on create; `version` on every change (409
  `VERSION_CONFLICT`). Rules: `date_outside_year` (params `from`, `to`),
  `entry_removed`, `transaction_not_usable` (reason `status` or
  `direction`), `currency_not_inr`, `amount_exceeds_transaction` (param
  `max`), 409 `transaction_already_used`, `proof_not_ready`, 409
  `proof_already_attached`, `record_limit_reached` (2,000 live entries per
  year; 10 proofs per entry). Field codes `contains_secret` (PAN, Aadhaar,
  card, account or policy numbers in text) and `masked_only` (references
  longer than 4 letters or digits).
- Proofs are files of purpose `tax_proof` (images or PDF, 15 MB, private,
  in the storage allowance; images recording a location answer 422
  `location_metadata`). Download them with `GET /files/{id}/access`.
- Documents: `POST /tax-saver/years/{year}/rent-receipts` (tenant, landlord,
  property label, monthly rent, `from_month`/`to_month` YYYY-MM in the year,
  `frequency` monthly|quarterly; the Landlord PAN line is printed blank) and
  `POST .../proof-pack` (`include_proofs`; 422 `tax_year_empty`,
  `tax_pack_no_proofs`, `tax_pack_too_large`) are Idempotency-Key creates
  under the export rate limit. Files are purpose `tax_saver_export`, private
  and expiring; `POST /tax-saver/documents/{id}/access` (`file` pdf|csv)
  returns a short-lived signed link (410 once expired). The proof pack CSV
  keeps each value in one cell (the disclaimer is never split across rows)
  and is formula-safe.
- `GET /tax-saver/summary` is the dashboard widget `tax_saver` (`show`:
  January–March in the person's time zone, or pinned). `GET/PUT
  /tax-saver/settings` (`reminders_enabled`, `widget_pinned`, `version`).
- Search scope `tax_entries`; notification category `tax_saver` (event
  `tax_saver_proofs_reminder`, deep link `/tax-saver`); `/limits`
  `max_tax_saver_entries_per_year`.

## Year in Review notes

Year in Review (tag `Year in Review`, §3.48, ADR-065) computes recaps on
request from the caller's own records; nothing is stored, cached or
estimated, and no endpoint accepts a share-card image.

- `GET /year-in-review`: the open periods (`years`, `financial_years`, the
  last 24 `months`, newest first, from the first recorded transaction),
  `featured`, `has_data`, `next_year_opens_on`, `in_season` (1 December –
  31 January), `dashboard_card` (in season or pinned, with a recap to open)
  and `settings`.
- `GET /year-in-review/recaps/{period}`: `period` is `2026` (calendar
  year), `FY2026` (April 2026 – March 2027) or `2026-10`. A period that has
  not opened answers 422 `recap_not_available` (param `available_from`: 1
  December, 1 March or the 1st of the next month); a malformed one answers
  422 `VALIDATION_ERROR` (field `path.period`).
- `sections` lists the sections with data in story order; every other
  section's field is absent (objects) or empty (lists). Never render a
  hidden section or a zero in its place.
- Equal to Analytics for the same `from`/`to` and the person's
  reimbursement view (`reimbursement_view`): `money[]` (`money_in` =
  `/analytics/cash-flow` `income`, `money_out` = `net_expense`, `net` =
  `net_cash_flow`, `savings_rate_bp`), `cash_drawer.unexplained` (=
  `unexplained_cash`, positive only), `months[]` (the `granularity=month`
  series), `top_categories[]` (`/analytics/categories`, 5 per currency,
  positive), `top_merchants[]` (`/analytics/merchants?limit=5`). Per
  currency, alphabetical; never added together.
- `no_spend`: days in the person's time zone without an expense or a share
  of a group expense, from `counted_from` (the period start or the first
  recorded transaction) to `counted_to` (the period end or today); hidden
  without spending or without a no-spend day.
- `loan_interest` equals `/loans/{id}/financial-years` `interest_paid` for a
  financial year; `card_interest` comes from Credit Card Manager;
  `net_worth` uses `/net-worth/breakdown` at `start_date` (the first daily
  snapshot in the period) and `end_date` (today, live, while the period
  runs); `subscriptions`, `goals`, `think_twice`, `groups`,
  `reimbursements` are counts and per-currency amounts from those features.
- `how_we_counted[]`: one entry per figure shown (`figure`, `section`,
  English `rule` to localize by `figure`, `source` path).
- `PUT /year-in-review/settings`: `yearly_notification`,
  `monthly_notification`, `dashboard_pinned`, `version` (0 before the first
  save; 409 `VERSION_CONFLICT`).
- Notification category `year_in_review` (events `year_review_ready`,
  `month_review_ready`, deep link `/year-in-review/{period}`), sent once per
  period and only when the period has a transaction a recap shows (income,
  spending, a refund, a reimbursement, a settle-up or unexplained cash); a
  period with only transfers (between accounts, lending or kitty), opening
  balances or other adjustments is not notified.
- `card_interest`: per card and currency, the finance charges tagged in
  Credit Card Manager (`GET /cards/{id}` `fees[]` of kind
  `finance_charge`, posted or pending, dated in the period); voided charges
  and removed tags do not count; archived cards' history does. A past
  period's `net_worth` ends at its last daily snapshot (`end_live` false).

## Domain rule codes

Localize `DOMAIN_RULE_VIOLATION` by `error.details[0].code`. When the code
has values, they are in `error.details[0].params` as strings (amounts are
decimal strings with a `currency`). The English message shown here is the
fallback.

<!-- BEGIN GENERATED: error codes (scripts/docs/gen_error_codes.py) -->

### 422 `DOMAIN_RULE_VIOLATION` (318 codes)

| Code | Example message |
|---|---|
| `account_inactive` | This account is archived or closed. Restore it to add transactions. |
| `account_not_eligible` | Choose an account in the item's currency that is not closed. |
| `account_not_liability` | Choose a loan or credit card account: a loan belongs to a liability account. |
| `account_restricted` | Your account cannot take part in communities right now. |
| `accounts_inactive` | Both accounts must be active. |
| `action_unavailable` | Group proposals are not available here. |
| `advance_exceeds_outstanding` | This is more than the advance still to recover. |
| `advance_in_use` | Payments already recovered this advance. Remove those payments first. |
| `already_deleted` | The author already deleted this. |
| `always_on_category` | Security and account emails cannot be turned off. |
| `amount_below_refunds` | The amount cannot be lower than the refunds already recorded … |
| `amount_exceeds_group_balance` | The amount is more than the balance between you two in this group. |
| `amount_exceeds_transaction` | The amount cannot be more than the transaction's. |
| `appeal_needs_other_moderator` | Another moderator must review an appeal against your action. |
| `appeal_window_passed` | Appeals must be made within 30 days. |
| `apply_range_too_large` | This date range has more than 50,000 transactions. Choose a shorter range. |
| `approved_above_claimed` | An approved amount cannot be more than the item's claim amount. |
| `atm_currency_mismatch` | The bank account and the cash account must use the same currency. |
| `auto_post_needs_amount_and_account` | Auto-posting needs a fixed amount and an account. |
| `balance_already_matches` | The balance already matches; no adjustment is needed. |
| `balance_not_zero` | Transfer or adjust the remaining balance to zero before closing this account. |
| `balance_open` | Settle your balance before leaving the group. |
| `balance_too_large` | The balance would grow beyond what Montra can record. |
| `balances_open` | Settle all balances before deleting the group. |
| `basket_empty` | There is no My inflation figure in this currency yet. |
| `before_first_installment` | This is before the first EMI. Change the loan's amount or dates instead. |
| `bill_inactive` | Restore the bill before recording payments. |
| `bills_not_auto_posted` | Bills are confirmed by linking or recording the actual payment, not auto-posted. |
| `buddy_account_deleted` | This person deleted their Montra account, so there is nobody to share your decision with. |
| `buddy_must_be_friend` | Choose one of your friends. |
| `cannot_duplicate` | Only your own expenses and income can be duplicated. |
| `cannot_move_transaction` | Transfers and system transactions cannot be moved between accounts. |
| `card_account_inactive` | This account is archived or closed. Restore it first. |
| `card_account_not_credit_card` | Only credit-card accounts can be managed as cards. |
| `card_archived` | This card is archived. Restore it first. |
| `card_cycle_days_missing` | Enter the card's statement day and payment due day. |
| `card_due_date_invalid` | The due date must be after the statement date and within 90 days of it. |
| `card_emi_first_due_invalid` | The first EMI must fall after the purchase date and within a year of it. |
| `card_emi_loan_limit` | You have as many active loans as Montra keeps. Close or archive one in Loans first. |
| `card_emi_not_purchase` | Only a posted purchase on this card can become a card EMI. |
| `card_emi_rate_not_allowed` | A no-cost EMI has no interest rate. Choose a standard EMI instead. |
| `card_emi_tenure_too_long` | A no-cost EMI runs for at most 60 months, a standard card EMI for at most 120. |
| `card_emi_terms_invalid` | Loans cannot use these EMI terms. Check the tenure, rate and amounts. |
| `card_fee_not_spend` | Only a charge on this card can be tagged as a fee. |
| `card_min_due_rule_incomplete` | Enter both the minimum-due percent and its floor, or clear both. |
| `card_minimum_above_amount` | The minimum due cannot be more than the statement amount. |
| `card_not_statement_date` | This is not one of the card's statement dates. Check the statement day in card settings. |
| `card_statement_in_future` | This statement has not been generated yet. |
| `card_statement_voided` | This statement was voided. Record the statement again instead. |
| `category_already_merged` | A source category was already merged. |
| `category_depth` | Categories support one level of subcategories. |
| `category_merged` | This category was merged and can no longer be edited. |
| `challenge_cancelled` | This challenge was cancelled. |
| `challenge_inactive` | This challenge is no longer active. |
| `challenge_not_open` | This challenge is not open. |
| `change_below_repaid` | Repayments and forgiven amounts already recorded would be more than this loan. |
| `claim_closed` | This claim ended with a replacement and cannot change. |
| `claim_empty` | Add at least one expense before submitting the claim. |
| `claim_has_items` | The payer and currency change only in a draft without expenses. |
| `claim_has_payments` | Remove this claim's payments before cancelling it. |
| `claim_linked` | This payment is linked to a reimbursement claim. Remove it from the claim first. |
| `claim_not_approved` | Record payments once the claim is approved. |
| `claim_not_draft` | Only a draft claim's expenses can change. Cancel this claim and build a new one to change them. |
| `claim_not_fully_paid` | This claim still has money owed. Record the payment, or close it and write off the rest. |
| `claim_nothing_to_add` | There are no unclaimed reimbursable expenses for this payer in that range. |
| `claim_overpaid` | This is more than the claim still has owed. Mark the extra as other income, or record less. |
| `claim_pack_too_large` | The receipts are too large for one claim pack (40 MB). Untick receipts or split the claim. |
| `claim_part_empty` | There is nothing to include for one of the ticked parts. Untick it or add it first. |
| `claim_payment_locked` | Payments of a closed or cancelled claim cannot change. |
| `claim_status_invalid` | This claim cannot move from … |
| `claim_too_many_items` | A claim can hold up to 500 expenses. |
| `claim_transaction_mismatch` | Choose your posted income transaction in the policy's currency. |
| `co_editor_must_be_friend` | Choose one of your friends. |
| `comment_locked` | This comment can no longer be changed. |
| `comments_closed` | Comments are closed on this post. |
| `community_suspended` | A suspended community can only be restored by Montra staff. |
| `consent_expired` | Your consent for this connection expired. Connect again to renew it. |
| `contact_limit_reached` | You can name up to 3 trusted contacts. |
| `contact_not_accepted` | They have not accepted yet. |
| `content_unavailable` | This content is not available. |
| `count_first` | Count the cash first, then deposit it. |
| `count_not_open` | This count has no open difference to resolve. |
| `cross_currency_transfer_not_auto_posted` | Cross-currency transfers need the received amount each time, so they cannot be auto-posted. |
| `currency_locked` | The currency cannot change after transactions exist. Create a new account instead. |
| `currency_mismatch` | The refund must be in the same currency as the original transaction. |
| `currency_not_inr` | The Tax Saver tracks Indian rupees only. |
| `date_before_given` | The date is before the money was given. |
| `date_outside_year` | Choose a date in this financial year. |
| `deposit_terms_invalid` | These deposit terms are out of range. |
| `deposit_total_mismatch` | The deposit must add up to the cash you counted. |
| `direction_mismatch` | Statement rows and transactions must have the same direction. |
| `document_archived` | Restore this document before renewing it. |
| `document_not_ready` | This file is not ready yet. Finish the upload, then attach it. |
| `edit_pending_directly` | Edit the loan directly until it is confirmed. |
| `emi_below_interest` | Keeping this EMI would never repay the loan: it does not cover the month's interest. Choose to change the EMI instead. |
| `entry_removed` | This entry was removed. It is kept as history and cannot change. |
| `envelope_archived` | This envelope is archived. |
| `envelope_choice_kept` | This envelope choice was not made by a rule, so it stays. |
| `envelope_insufficient` | The envelope does not hold that much. |
| `envelope_limit` | A drawer can hold at most … |
| `envelope_other_account` | Choose an envelope of this transaction's cash account. |
| `envelope_sum_mismatch` | The envelopes and Unassigned must add up exactly to the balance. |
| `envelope_would_go_negative` | This envelope does not hold enough. Take the rest from another envelope, or let it go below zero. |
| `event_after_loan_end` | The loan is already repaid by then. |
| `event_already_voided` | This change was already voided. |
| `event_is_ours` | Gifts at your own event are entered as received (count envelopes). |
| `event_not_ours` | Envelope counting is for your own events. |
| `event_not_planned` | Only a planned one-off prepayment can be confirmed. |
| `event_not_supported` | This change cannot be recorded on this loan: the lender's schedule or the no-cost offer decides it. |
| `events_overlap` | This overlaps another change on the loan. |
| `expense_in_claim` | This expense is already in a claim. An expense can be in only one open claim. |
| `expense_unavailable` | Recording the expense is not available right now. |
| `file_not_attachable` | This file cannot be attached to a transaction. |
| `file_not_ready` | Finish uploading the file before attaching it. |
| `fuel_fill_required` | This fuel is linked to a vehicle: record it as a fill-up with the litres and odometer reading so mileage counts it. |
| `fuel_has_fills` | This product has fuel fill-ups, so it stays in fuel mode. |
| `fuel_vehicle_required` | Link this fuel to a vehicle in Things I Own first. |
| `fx_rate_required` | An expense in another currency needs the exchange rate the claim uses. |
| `fx_rate_unavailable` | Montra has no … |
| `gift_currency_mismatch` | The transaction is in another currency than the gift. |
| `gift_transaction_type` | Link an expense to a gift given, or an income to a gift received. |
| `goal_currency_mismatch` | Choose a goal in … |
| `goal_inactive` | Contributions can be added to active goals only. |
| `group_budget` | Group budgets track group expenses; open the group to see them. |
| `group_budget_allocation_unsupported` | Group budgets are split between members, not categories, merchants or accounts. |
| `group_budget_filter_unsupported` | Group budgets count all of the group's expenses; account, category and merchant filters do not apply. |
| `group_budget_type_unsupported` | Group budgets track all of the group's expenses: use a total budget, or split it between members. |
| `group_linked` | This transaction is linked to a group record; update it from the group. |
| `group_unavailable` | You are no longer an active member of this group, or it is archived. |
| `hand_over_first` | Hand the kitty over to another member before leaving. |
| `has_linked_refunds` | This transaction has linked refunds; review it manually. |
| `impulse_needs_confirmation` | You set a … |
| `installment_already_covered` | This installment is already paid in full. |
| `installment_not_payable` | This installment does not ask for a payment (a skipped month or not in the schedule). |
| `invalid_match_shape` | Match one statement row to several transactions, or several rows to one transaction. |
| `invalid_pair` | Choose one pending and one posted transaction in the same direction. |
| `invalid_status_transition` | A budget cannot move from … |
| `inventory_too_large` | The inventory is too large for a PDF. Export CSV instead. |
| `invitation_only` | This community is invitation only. |
| `iou_not_shared` | Only shared loans take proposals; edit a private record directly. |
| `iou_read_only` | This record is read-only now; its history stays visible. |
| `item_archived` | Restore this first to change its days or money. |
| `item_ended` | This item's life has ended, so it cannot be changed. Its history is kept. |
| `item_loan_not_shared` | Only shared item loans take proposals; edit a private record directly. |
| `item_on_loan` | This item is lent through Lend & Borrow. Record it returned there first. |
| `items_exceed_total` | Items add up to more than the total. |
| `items_need_amount` | At least one item needs an amount. |
| `job_not_retryable` | Only failed or dead jobs can be retried. |
| `join_challenge_first` | Join the challenge first. |
| `join_community_first` | Join the community to take part. |
| `kitty_active` | Close the group's active kitties first. |
| `kitty_contributions_pending` | Confirm or dispute the contributions waiting for you before closing. |
| `kitty_count_differs` | The count differs from cash on hand; say why. |
| `kitty_counterparty_deleted` | The holder deleted their account, so this can't become a group balance; confirm what you received or waive it. |
| `kitty_fx_rate_required` | This kitty is in another currency than the group: enter the rate you use to convert it. |
| `kitty_holder_deleted` | The holder deleted their account: a group admin asks another member to take over before choosing a treat. |
| `kitty_holder_position` | The holder keeps the kitty's cash; only members can move their position. |
| `kitty_in_use` | A kitty with confirmed contributions or expenses can't be cancelled; close it instead. |
| `kitty_insufficient_funds` | The kitty doesn't have enough cash for this. |
| `kitty_no_members` | This kitty has no active members. |
| `kitty_payer_fixed` | Who paid cannot change between a kitty and people; delete the expense and add it again. |
| `kitty_position_open` | Settle your kitty position, or move it into group balances, before leaving. |
| `kitty_position_zero` | You have nothing to move. |
| `kitty_rollover_currency` | Roll over only into a kitty in the same currency: the leftover is held in this kitty's currency. Return it instead. |
| `kitty_rollover_holder` | Roll over only into a kitty with the same holder: the leftover stays with them. Hand one kitty over first, or return the leftover. |
| `kitty_rollover_target` | Roll over into another open kitty of this group. |
| `kitty_treat_pending` | Every member answers the treat first; you can move what you owe or are owed after that. |
| `last_rate` | Keep at least one rate. Change it instead. |
| `leaderboard_opt_in_required` | Join the challenge and choose to appear on the leaderboard to see it. |
| `lender_row_invalid` | A row of the lender's table does not add up: installment = interest + principal, numbers in order and dates increasing. |
| `lending_link_amount_mismatch` | The transaction must have exactly the loan's amount and currency. |
| `lending_link_ineligible` | This transaction cannot be linked to the loan: … |
| `liability_account_no_buffer` | Cards and loans are shown in the forecast but cannot be spending accounts and have no buffer. |
| `liability_not_liquid` | Cards and loans are never liquid. |
| `limited_edit` | Only the description, notes, merchant and tags of this transaction can be edited here. |
| `link_exceeds_transaction` | More than what is left of this transaction would be applied. |
| `linked_installments_removed` | This change removes installments that have linked payments. Unlink them first. |
| `linked_not_reversible` | Linked transactions are not changed by a provider reversal. |
| `linked_to_transaction` | This price comes from a transaction: change the transaction instead. |
| `list_not_done` | Finish the list before carrying its unticked items over. |
| `list_not_group_shared` | Only a list shared with a group is finished with a group expense. |
| `list_owner_only` | Only the list's owner can do this. |
| `loan_archived` | This loan is archived. Restore it to change it; its history is kept. |
| `loan_closed` | This loan is closed. Void its foreclosure or restore a payment to change it. |
| `media_file_invalid` | Attach images you uploaded for a community post. |
| `member_controls_visibility` | Members choose their own contribution visibility. |
| `member_must_be_friend` | Choose one of your friends. |
| `merge_target_inactive` | Merge into an active category. |
| `merge_target_must_be_top_level` | A category with subcategories can only be merged into a top-level category. |
| `money_map_not_started` | Start your Money Map first. |
| `moratorium_past_end` | Keeping the end date leaves no installment after this moratorium. Choose to extend the tenure instead. |
| `new_account_links` | New accounts can share links after their first day. |
| `no_balance_to_move` | There is no balance between you two to move. |
| `no_leaderboard` | This challenge has no leaderboard. |
| `no_maturity_date` | This holding has no maturity date. |
| `no_premium_schedule` | This policy has no premium schedule. Add the premium and its frequency first. |
| `no_rows` | There are no rows to import. |
| `not_a_usuals_list` | This list is not marked as usuals. |
| `not_accepting_members` | This community is not accepting members. |
| `not_accepting_posts` | This community is not accepting new posts. |
| `not_appealable` | This action cannot be appealed. |
| `not_cash_account` | Cash Drawer works on cash accounts only. |
| `not_fuel` | Turn on fuel mode for this product first. |
| `not_group_record` | Not a group-linked transaction. |
| `not_reimbursable` | Only your posted expenses can be marked reimbursable or claimed. |
| `not_released` | Your Money Map is not released. |
| `not_requestable` | You can't request access now. |
| `not_split` | This transaction is not split. |
| `nothing_shared` | Nothing is shared with this contact. |
| `nothing_to_deposit` | No cash was counted. |
| `odometer_out_of_order` | Odometer readings must increase with the date: check this reading against your other fill-ups. |
| `one_default_account_per_currency` | Choose one default account per currency. |
| `original_not_refundable` | Only active expenses can be refunded or reimbursed. |
| `original_voided` | Restore the original transaction first. |
| `own_content` | Ask another moderator to act on your own content or account. |
| `owned_item_not_available` | This item cannot be lent now (it is … |
| `owner_cannot_leave` | This is your own register. Remove your co-editor instead. |
| `owner_protected` | The owner cannot be banned from their own community. |
| `owner_role_fixed` | The owner's role cannot change. |
| `parent_category_archived` | The parent category is archived. |
| `payer_archived` | This payer is archived. Restore it or choose another one. |
| `payer_mismatch` | This expense is marked reimbursable for another payer. Change its payer first. |
| `payer_only` | Only a payer can record this expense in an account. |
| `payers_total_mismatch` | The payers' amounts must add up to the total. |
| `payment_currency_mismatch` | The payment must be in the claim's currency. |
| `payment_ineligible` | This transaction cannot pay a claim: choose a posted income (or a claim payment with something left) that is not part of a transfer, a group record, a refund, a subscription, goal or recurring payment. |
| `pdf_too_large` | Too many rows for a PDF. Choose CSV. |
| `percentages_must_total_100` | The percentages must add up to exactly 100. |
| `pin_limit_reached` | You can pin up to 8 favourites. Unpin one first. |
| `planned_transaction_mismatch` | This transaction does not match the planned item (currency, direction or status). |
| `poll_closed` | This poll is closed. |
| `post_locked` | This post can no longer be edited. |
| `posting_restricted` | A moderator limited your posting here until … |
| `postpone_needs_later_open_occurrence` | Postpone an open occurrence to a later date. |
| `prepayment_exceeds_balance` | This pays off everything that is left: record a foreclosure instead. |
| `price_book_unavailable` | The Price Book is not available right now. |
| `price_share_exceeded` | The items backed by this transaction would add up to more than its amount. At most … |
| `product_archived` | Restore this product before adding prices. |
| `proof_not_ready` | This file is not ready yet. Finish the upload, then attach it. |
| `provider_email_unverified` | Google has not verified the email address of this Google account. Verify it with Google or sign in another way. |
| `recap_not_available` | This recap is not available yet. |
| `receipt_incomplete` | The reviewed receipt needs a date and a currency. |
| `receipt_not_reviewed` | Review the receipt values before adding its prices. |
| `reconnect_required` | Connect again before syncing. |
| `record_limit_reached` | You can keep up to 50 of these. End, archive or delete ones you no longer need. |
| `recurring_member_inactive` | Someone who shares or pays this recurring expense is no longer a member. Edit who shares it, then add it. |
| `recurring_template_invalid` | This recurring expense cannot be added as it is set up: … |
| `refund_exceeds_remaining` | Refunds and reimbursements cannot exceed the original amount … |
| `reminder_too_soon` | You can send one reminder a week for each loan. |
| `reminders_muted` | They muted reminders for this loan. |
| `renewal_not_supported` | Only health, motor, home and travel policies are renewed for a new term. |
| `repayment_exceeds_remaining` | This is more than the remaining amount (including interest) on that date. |
| `report_too_large` | The report has too many transactions; narrow the date range or filters. |
| `request_blocked` | Your earlier request was denied. You can ask again later. |
| `request_closed` | This request is closed. |
| `requests_closed` | This person is not accepting friend requests. |
| `required_consent` | Terms and privacy consent are required to use Montra. To withdraw, request account deletion. |
| `restore_exceeds_original` | Restoring would exceed the original amount. |
| `row_invalid` | Correct the row (date, amount, direction) before importing it. |
| `rule_category_unavailable` | This rule's category is archived or no longer fits the rule. Restore the category or choose another one for the rule. |
| `same_account` | Choose an expense and an income in two different accounts. |
| `settlement_converted_to_iou` | This balance was moved to Lend & Borrow; change it there. |
| `settlement_dispute` | Settlement disputes end when the payee confirms the payment or someone voids it. |
| `settlement_not_confirmed` | Confirm the payment before recording it in your account. |
| `settlement_not_paid` | Mark it paid before recording it in your account. |
| `share_household_only` | Accounts can only be shared with a household. |
| `shorter_wait_needs_confirmation` | This is shorter than your cooling-off rule. Confirm to wait less. |
| `source_not_available` | This record is archived, closed, cancelled or ended, so it cannot be added. |
| `split_mismatch` | The split does not add up: … |
| `split_not_allowed` | Only expenses and income can be split across categories. |
| `splitwise_file_invalid` | This file can't be imported: … |
| `splitwise_members_unmapped` | Map every Splitwise name to a group member first; invite anyone who isn't a member yet. |
| `splitwise_nothing_to_import` | Every row of this file was already imported or skipped. |
| `splitwise_rate_required` | Enter a rate for each currency other than the group's. |
| `splitwise_totals_mismatch` | The rebuilt balances don't match the file's Total balance row, so nothing was imported. |
| `storage_quota_exceeded` | This upload would exceed your … MB storage allowance. Delete files you no longer need first. |
| `subscription_inactive` | Reactivate the subscription before recording new payments. |
| `subscription_not_cancelled` | Only a cancelled subscription has a cancellation date. |
| `sums_differ` | The statement side … |
| `tax_amount_too_large` | These amounts are too large to add up. |
| `tax_pack_no_proofs` | No entry has a proof yet. Attach proofs, or export without them. |
| `tax_pack_too_large` | The proofs are too large for one proof pack (40 MB). Export it without proofs. |
| `tax_year_empty` | Add an entry or confirm a source before exporting a proof pack. |
| `tax_year_locked` | This financial year is locked. Unlock it to change its entries. |
| `tax_year_not_locked` | This financial year is not locked. |
| `tax_year_not_supported` | Montra has no limits table for this financial year yet. |
| `template_amount_required` | Enter the amount to use this template. |
| `template_needs_fixing` | This template points at something that is archived or deleted. Edit it, or open the full form. |
| `template_type_unsupported` | Only an expense, an income or a transfer can be saved as a template. |
| `tenure_limit_exceeded` | At this EMI the loan would run past 600 installments. Choose to change the EMI instead. |
| `terms_need_acceptance` | The other person must accept changes to a confirmed loan; propose the change instead. |
| `too_many_claims` | An item can keep up to 50 claims. |
| `too_many_documents` | An item can keep up to 60 documents and photos. |
| `too_many_schedules` | An item can have up to 10 service schedules. |
| `transaction_mismatch` | This transaction cannot be linked (it must be your posted expense in the item's currency). |
| `transaction_not_active` | This transaction was deleted or is no longer an expense, so it cannot be added to a group. |
| `transaction_not_eligible` | Choose a posted transaction (not voided or deleted). |
| `transaction_not_usable` | This transaction cannot back a Tax Saver entry. |
| `transaction_split` | This transaction is split across categories. Change or remove the split first. |
| `transaction_voided` | Restore this transaction before editing it. |
| `transfer_missing_destination` | This transfer has no destination account. |
| `transfer_needs_two_accounts` | Recurring transfers need two different accounts. |
| `transfer_not_converted` | Only a transfer converted from an expense and an income can be undone; delete this transfer instead. |
| `transfer_ownership_first` | Transfer ownership before leaving. |
| `transfer_pair_amount_mismatch` | Both transactions must have exactly the same amount. |
| `transfer_pair_currency_mismatch` | Both transactions must be in the same currency. |
| `transfer_pair_ineligible` | These transactions cannot become a transfer: … |
| `transfer_unconverted` | This transfer's conversion was undone; its transactions are an expense and an income again. |
| `transfer_voided` | Restore the deleted transfer before undoing the conversion. |
| `two_contacts_needed` | Name at least two trusted contacts before requiring two of them to ask. |
| `unit_locked` | The unit cannot change once the product has price points. |
| `unlock_not_confirmed` | Confirm that the snapshot is dropped and the pulled amounts become live again. |
| `usage_unit_required` | Set how this item's usage is measured (km or hours) first. |
| `use_bill_screen` | Edit bills from the bill screen. |
| `vehicle_needs_km` | Set this vehicle's usage to readings in km in Things I Own first. |
| `wait_required_no_rate` | There is no exchange rate for this currency yet, so choose how long to wait. |
| `withdrawal_exceeds_saved` | A withdrawal cannot exceed the amount saved … |
| `zero_based_unallocated` | Zero-based budgets must allocate exactly the full limit. |

### 409 `CONFLICT` (144 codes)

Conflicts that depend on a record's current state carry a code too
(`VERSION_CONFLICT` and the idempotency conflicts have their own
top-level codes and no detail code).

| Code | Example message |
|---|---|
| `account_already_linked` | This loan is already recorded in one of your accounts. |
| `already_answered` | You already answered. |
| `already_carried_over` | This list's unticked items were already carried to a new list. |
| `already_contact` | This person is already one of your trusted contacts. |
| `already_friends` | You are already friends. |
| `already_in_map` | This record is already in this section. |
| `already_linked` | A purchase is already linked to this item. |
| `already_member` | This person is already a member. |
| `already_planned` | This amount is already planned into a goal. |
| `already_removed` | This payment was already removed. |
| `already_reported` | You already reported this; moderators will review it. |
| `already_requested` | You already asked. Each contact can ask once. |
| `already_tracked` | This purchase is already tracked in Things I Own. |
| `already_voided` | This was already voided. |
| `appeal_already_decided` | This appeal was already decided. |
| `appeal_pending` | You already appealed this action. |
| `buddy_already_asked` | You already asked someone about this item. Withdraw that request first. |
| `card_emi_exists` | This purchase is already a card EMI. |
| `card_fee_exists` | This transaction is already tagged as a card fee. |
| `card_statement_exists` | A statement is already recorded for this date. Edit it instead. |
| `category_in_use` | This category is used by existing records. Merge it into another category or archive it instead. |
| `claim_transaction_linked` | This transaction is already linked to another claim. |
| `co_editor_exists` | Your register already has a co-editor. Remove them first. |
| `co_editor_invitation_pending` | You have already invited someone. Cancel that invitation first. |
| `contribution_not_planned` | This contribution is already … |
| `contribution_voided` | This contribution was voided. |
| `conversion_pending` | A move of this balance is already waiting for confirmation. |
| `count_deposited` | The cash in this currency was already counted and deposited. |
| `deletion_already_scheduled` | A deletion request is already scheduled. |
| `detection_already_decided` | This detection was already … |
| `detection_evidence_missing` | The supporting transactions no longer exist; dismiss this detection. |
| `document_already_attached` | This file is already attached. |
| `envelope_balance_changed` | The drawer's balance changed since you opened this screen. Reload and split again. |
| `envelope_category_taken` | Another envelope in this drawer is already linked to this category. |
| `envelope_name_taken` | You already have an envelope with this name in this drawer. |
| `envelope_number_taken` | Envelope … is already entered at this event. |
| `event_has_gifts` | This event has gifts recorded (voided ones are kept in its history). |
| `expense_already_recorded` | This expense is already recorded in your account. |
| `expense_deleted` | This expense was deleted. |
| `family_has_gifts` | This family has gifts recorded. Archive the card instead. |
| `file_in_use` | This file is already a page of another receipt. |
| `file_infected` | This file was blocked because it contains malware. Delete it and upload a clean copy. |
| `file_scan_failed` | We couldn't check this file for malware. Delete it and upload it again. |
| `file_scan_pending` | We're still checking this file. Try again in a moment. |
| `gift_not_voided` | This gift is not voided. |
| `gift_voided` | This gift is voided. Restore it first. |
| `group_archived` | This group is archived; restore it to make changes. |
| `group_balance_changed` | The group balance changed; ask for a new move to Lend & Borrow. |
| `group_not_archived` | The group is not archived. |
| `health_snapshot_saved_today` | You already saved a snapshot today. You can save another tomorrow. |
| `holding_archived` | Restore this holding before changing it. |
| `holding_ended` | This holding has ended; its terms stay as they were. |
| `holding_not_archived` | This holding is not archived. |
| `identity_already_linked` | This Google account is already linked to another Montra account. |
| `installment_link_exists` | This transaction is already linked to this installment. |
| `invitation_inactive` | This invitation is no longer active. |
| `invitation_not_pending` | This invitation was already answered or withdrawn. |
| `invitation_used` | This invitation was already … |
| `iou_not_confirmed` | Confirm the loan before recording it in your account. |
| `iou_not_declined` | Only a declined loan's transfer is resolved here. |
| `iou_not_draft` | Only a draft can be sent. |
| `iou_not_open` | This loan is no longer open. |
| `iou_not_pending` | This loan is not waiting for confirmation. |
| `item_loan_acknowledged` | This was already answered. |
| `item_loan_closed` | This item loan is already closed. |
| `join_request_pending` | Your request to join is already waiting for the admins. |
| `kitty_contribution_state` | This contribution can't do that now. |
| `kitty_handover_pending` | A handover is already waiting for an answer. |
| `kitty_handover_state` | This handover was already answered. |
| `kitty_not_open` | This kitty no longer takes expenses. |
| `kitty_settlement_state` | This settlement can't do that now. |
| `kitty_state` | This kitty can't do that in its current state. |
| `kitty_treat_answered` | You already answered this treat. |
| `last_sign_in_method` | Google is the only way to sign in to this account. Set a password or add a passkey first. |
| `list_not_open` | This list is … |
| `media_in_use` | This image is already on another post. Upload it again to use it here. |
| `media_not_ready` | This image has not finished uploading. |
| `name_taken` | A category with this name already exists at this level. |
| `no_declined_transfer` | There is no transfer to resolve for this loan. |
| `no_deletion_scheduled` | There is no scheduled deletion to cancel. |
| `no_open_occurrence` | There is no unpaid occurrence. |
| `no_passkeys` | This account has no passkeys yet. |
| `not_linked` | No purchase is linked to this item. |
| `nothing_remaining` | Nothing remains to forgive. |
| `oauth_client_mismatch` | This sign-in was started in the Montra app. Finish it there by opening the link in the app. |
| `occurrence_already_handled` | This occurrence was already added or skipped. |
| `occurrence_not_open` | That occurrence is already paid, skipped or not part of this bill. |
| `occurrence_not_skipped` | Only skipped occurrences can be reopened. |
| `page_not_ready` | A receipt page upload is not complete yet. |
| `passkey_exists` | This passkey is already registered. |
| `passkey_limit` | You can register up to … passkeys. Remove one first. |
| `payer_exists` | You already have a payer with this name. |
| `planned_item_done` | This planned item is marked done. Reopen it to change it. |
| `planned_item_open` | This planned item is already open. |
| `planned_transaction_already_linked` | This transaction is already linked to another planned item. |
| `policy_ended` | This policy has ended. Reopen it before changing its terms or premiums. |
| `premium_already_paid` | This premium is already paid. |
| `price_already_added` | This purchase is already in this product's price history. |
| `product_already_archived` | This product is already archived. |
| `product_name_taken` | You already track a product with this name. |
| `product_not_archived` | This product is not archived. |
| `proof_already_attached` | This file is already attached to the entry. |
| `proposal_not_pending` | This proposal was already answered. |
| `proposal_pending` | A proposed change is already waiting for an answer. |
| `purchase_already_linked` | This expense already finished another shopping list. |
| `purchase_already_recorded` | This list is already done. |
| `purchase_recorded` | A purchase was recorded for this list. Duplicate it to shop again. |
| `receipt_discarded` | Restore the receipt before reading it again. |
| `receipt_linked` | Unlink the transaction before reading the receipt again. |
| `receipt_not_discarded` | Only a discarded receipt can be restored. |
| `receipt_not_linked` | This receipt is not linked to a transaction. |
| `receipt_processing` | This receipt is already being read. |
| `repayment_not_confirmed` | Confirm the repayment before recording it in your account. |
| `repayment_not_reported` | This repayment was already answered. |
| `repayment_rejected` | This repayment was rejected. |
| `request_answered` | This request was already answered. |
| `request_pending` | You already sent this person a friend request. |
| `review_week_changed` | This week's review has changed. Reload it and try again. |
| `rule_in_use` | This rule could not be deleted; stop it instead. |
| `rules_changed` | Your rules changed since you opened this list. Reload and try again. |
| `run_already_undone` | This run is already undone or being undone. |
| `run_finished` | This run has already finished. |
| `run_in_progress` | A run of this rule is in progress. Wait for it to finish, or cancel it. |
| `run_not_finished` | Wait for the run to finish, or cancel it, before undoing it. |
| `schedule_ended` | This schedule has ended; edit it to set new dates. |
| `settlement_already_recorded` | This settlement is already recorded in your account. |
| `settlement_not_confirmable` | Only a proposed, reported or disputed settlement can be confirmed. |
| `settlement_not_disputable` | Only a reported or confirmed settlement can be disputed. |
| `settlement_not_proposed` | Only a proposed settlement can be marked paid. |
| `settlement_voided` | This settlement was voided. |
| `sip_installment_recorded` | This installment is already recorded. |
| `snapshot_exists` | You already saved My inflation in this currency today. |
| `splitwise_file_already_imported` | This file was already imported into the group; nothing new to import. |
| `splitwise_import_changed` | A member changed an imported record, so this import can no longer be undone. Edit or delete the records one by one instead. |
| `splitwise_import_not_draft` | This import was already confirmed or discarded. |
| `splitwise_import_not_imported` | Only an imported batch can be undone. |
| `splitwise_rows_already_imported` | Some of these rows were imported meanwhile; open the import again. |
| `suggestion_not_pending` | This proposal was already confirmed, dismissed or undone. |
| `sync_running` | A sync is already running. |
| `task_nothing_to_do` | This task has nothing to do this week. |
| `transaction_already_linked` | This transaction is already recorded as money lent, borrowed or repaid. |
| `transaction_already_matched` | A transaction is already matched or reconciled. |
| `transaction_already_used` | This transaction already backs another Tax Saver entry. |
| `week_already_reviewed` | This week's review is already finished. |

<!-- END GENERATED: error codes -->
