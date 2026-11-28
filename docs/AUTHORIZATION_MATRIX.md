# Montra — Authorization Matrix

Authorization is enforced by the Go API on every request (never by
clients) and again by PostgreSQL RLS (`docs/RLS_POLICY_MATRIX.md`).

## Layers

1. **Session.**
   - Protected operations need a valid access token: a bearer token for
     mobile, or an HttpOnly cookie for web, which also needs the
     `X-CSRF-Token` header on unsafe methods.
   - Public operations are an explicit allowlist that
     `internal/app/authz_inventory_test.go` enforces: registration and
     sign-in flows (password, passkey and Google), the list of enabled
     sign-in providers, legal versions, currencies, signed file downloads,
     signed unsubscribe links and provider webhooks.
2. **Operation.**
   - Some operations need a recent re-authentication: two-step setup,
     disable and recovery codes, passkey registration and removal, linking
     and unlinking Google, data export, deactivation and deletion.
     Re-authentication is the password (plus a code when two-step is on)
     or a passkey assertion.
     A password change instead requires the current password in the
     request.
   - Platform-staff operations need a staff role (`support`, `admin`);
     `staffOps` in `internal/app/authz_inventory_test.go` lists each one
     with its role. `admin` admits admins only (usage dashboard, job
     visibility and job retry); `support` admits support staff and
     admins.
   - Each operation has a rate-limit policy.
3. **Object.** Services load the target as the caller (RLS-scoped
   transaction) and check ownership or membership before any change.
   Objects the caller cannot see answer 404, never 403, so existence is
   not disclosed.
4. **Database.** RLS policies and guard triggers make a missed check fail
   closed.

## Object rules by module

| Module | Who may read | Who may change | Notes |
|---|---|---|---|
| Accounts, transactions, categories, tags, merchants, payment methods | owner | owner | household members read accounts explicitly shared with the household, and their transactions (read-only); group-linked personal records stay owner-only (ADR-036) |
| Budgets, goals | owner; collaborators by role | owner/editor (budgets), owner (goals); contributors record contributions | collaborator visibility follows the share settings |
| Recurring, bills, subscriptions, planning calendar | owner | owner | group recurring rules: group members per group role |
| Receipts, imports, reconciliation, files | owner | owner | files open only through signed, expiring URLs after an ownership check; group files to group members |
| Reports, analytics, exports | owner | owner | the worker builds reports as the owner through the RLS-enforcing pool |
| Groups, expenses, settlements | active members | members (expenses, comments, disputes); admins (settings, members, invitations); parties (settlement confirm/dispute) | other members' personal records are changed only by the worker |
| Kitty | active group members (a draft: its creator and holder); who has not paid and every contribution: the holder and group admins | admins (or any member when the group allows member invites) create; creator/holder/admins edit, start, cancel; the holder accepts, confirms, counts, hands over; holder or admins close; kitty members contribute, pay expenses from it, request top-ups, move their position; settlement payer reports, payee confirms/waives | holder and account links are owner-only; non-members get 404 |
| Tax Saver | owner | owner | private: anyone else gets 404 (entries, documents, a source that is not theirs); proofs must be the owner's own `tax_proof` files; documents download only through signed, expiring links; reminder markers are the worker's |
| Import from Splitwise | active group members (batches, previews, history) | group owners and admins upload, map, confirm, undo and discard (other members get 403) | non-members get 404; the uploaded file is the uploader's; the undo check (`montra.splitwise_batch_change`) answers admins only |
| Social graph | you and the other party | you | discovery returns minimal profiles of opted-in users; blocks hide both ways |
| Communities, posts, challenges | per visibility (public, private members, invite-only) | authors (own content); moderators (community content and membership); staff (platform sanctions) | guard triggers stop self-promotion and self-unbanning |
| Moderation | moderators of the community; staff | moderators; staff | reporters see their own reports and appeals |
| AI, insights | owner | owner | AI tools run as the caller and are read-only |
| Notifications, preferences, push endpoints | owner | owner | security/account categories cannot be disabled |
| Integrations | owner | owner | OAuth state bound to the user; tokens never returned; webhooks verified by provider signature |
| Think Twice (items, price history, rules, possible purchases, buddy requests) | owner; the buddy reads only their own open request, the shared item fields through `montra.wishlist_shared_item` and, only while the owner shares it, the decision (waiting, bought or skipped) through `montra.wishlist_shared_decision` | owner; the buddy changes only their answer (guard trigger); possible purchases are written by the worker only | private (owner-only RLS; anyone else gets 404) |
| Things I Own (items, coverage, services, usage, claims, claim packs, inventory) | owner | owner | private (owner-only RLS; anyone else gets 404); a lent item changes only through its Lend & Borrow loan; claim packs and inventory exports download only through short-lived signed links for the owner |
| Loans & EMI Planner (loans, schedules, events, payment links, lender tables, planner settings) | owner | owner | private (owner-only RLS; anyone else gets 404); only your own liability accounts take a loan and only your own posted transactions can be linked; links and events never change a balance |
| Credit Card Manager (cards, statements and their revisions, fee tags, card EMIs) | owner | owner | private (owner-only RLS; anyone else gets 404); only your own credit-card accounts can be managed, only charges on that card tagged or turned into an EMI; payments are your own transfers; a card EMI creates one loan and never changes a balance |
| Investments & Net Worth (holdings, flows, values, settings, reminder markers, net-worth snapshots) | owner | owner | private (owner-only RLS; anyone else gets 404); only your own open asset accounts in the same currency can be linked and only your own posted transactions back flows; links never change a balance; holdings are archived, flows and values voided (the API role never deletes them) |
| Reimbursement Claims (payer labels, reimbursable marks, claims, items, payments, packs, settings) | owner | owner | private (owner-only RLS; anyone else gets 404); only your own posted expenses can be marked or claimed and only your own incoming transactions linked as payments; claim packs download only through short-lived signed links for the owner |
| My Price Book (products, prices, receipt suggestions, fuel fill-ups, My inflation, official figures, snapshots) | owner | owner | private (owner-only RLS; anyone else gets 404); receipt suggestions read only your own reviewed receipt values; fuel fill-ups add readings only to your own Things I Own vehicle |
| Money Map (map, entries, letter, contacts, rules, requests, access log) | owner; a trusted contact reads only their own contact state and, once released or shared, their own copy (through SECURITY DEFINER functions that check the caller) | owner, with recent re-auth for contacts, release rules, share now and deny; contacts only accept/decline and request access | private (owner-only RLS on every table; anyone else gets 404); content encrypted under the `money_map` key purpose; every contact view and download is logged; never in staff endpoints |
| Privacy (export, deletion, consents) | owner | owner, with recent re-auth for export and deletion | deletion has a grace period and is executed by the worker |
| Shopping Lists (lists, items, ticks, members, group share, finish) | the owner, friends added (still friends, not blocked) and current members of the group it is shared with (RLS `montra.shopping_list_access`) | everyone on the list adds, edits, ticks and finishes; only the owner changes settings, shares, removes people, archives and deletes; a member leaves | anyone else gets 404 on every route; a tick is in the ticker's own name; a product link only to the linker's own Price Book |

## Operations

Generated by `MONTRA_PRINT_AUTHZ=1 go test ./internal/app -run TestAuthorizationInventory -v`
(the same test fails on an unlisted public operation, and on a staff role
that differs from its `staffOps` list). "Session" is
`public` or `required`; "Extra" lists staff roles and recent re-authentication.

### AI

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| POST | `/ai/ask` | `ai-ask` | required |  | ai |
| DELETE | `/ai/conversations` | `ai-conversations-delete-all` | required |  | default |
| GET | `/ai/conversations` | `ai-conversations-list` | required |  | default |
| DELETE | `/ai/conversations/{id}` | `ai-conversations-delete` | required |  | default |
| GET | `/ai/conversations/{id}` | `ai-conversations-get` | required |  | default |
| POST | `/ai/forecast` | `ai-forecast` | required |  | ai |
| GET | `/ai/preferences` | `ai-preferences-get` | required |  | default |
| PATCH | `/ai/preferences` | `ai-preferences-update` | required |  | default |
| POST | `/ai/report-summary` | `ai-report-summary` | required |  | ai |
| POST | `/ai/subscriptions/detect` | `ai-subscriptions-detect` | required |  | ai |
| POST | `/ai/transactions/categorize` | `ai-transactions-categorize` | required |  | ai |
| POST | `/ai/transactions/duplicate-check` | `ai-transactions-duplicate-check` | required |  | ai |

### Account security

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/me/identities` | `me-identities-list` | required |  | default |
| POST | `/me/identities/google/start` | `me-identities-google-start` | required | recent re-auth | auth |
| DELETE | `/me/identities/{provider}` | `me-identities-unlink` | required | recent re-auth | default |
| POST | `/me/mfa/recovery-codes` | `me-mfa-recovery-codes` | required | recent re-auth | default |
| POST | `/me/mfa/totp/activate` | `me-mfa-totp-activate` | required |  | auth |
| POST | `/me/mfa/totp/disable` | `me-mfa-totp-disable` | required | recent re-auth | auth |
| POST | `/me/mfa/totp/setup` | `me-mfa-totp-setup` | required | recent re-auth | default |
| GET | `/me/passkeys` | `me-passkeys-list` | required |  | default |
| POST | `/me/passkeys` | `me-passkeys-register` | required | recent re-auth | default |
| POST | `/me/passkeys/registration-options` | `me-passkeys-registration-options` | required | recent re-auth | default |
| DELETE | `/me/passkeys/{id}` | `me-passkeys-delete` | required | recent re-auth | default |
| PATCH | `/me/passkeys/{id}` | `me-passkeys-rename` | required |  | default |
| POST | `/me/password` | `me-password-change` | required |  | auth |
| GET | `/me/sessions` | `me-sessions-list` | required |  | default |
| DELETE | `/me/sessions/{sessionId}` | `me-sessions-revoke` | required |  | default |

### Accounts

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/accounts` | `accounts-list` | required |  | default |
| POST | `/accounts` | `accounts-create` | required |  | write |
| GET | `/accounts/{id}` | `accounts-get` | required |  | default |
| PATCH | `/accounts/{id}` | `accounts-update` | required |  | write |
| POST | `/accounts/{id}/adjustments` | `accounts-adjust` | required |  | write |
| POST | `/accounts/{id}/archive` | `accounts-archive` | required |  | write |
| GET | `/accounts/{id}/balance` | `accounts-balance` | required |  | default |
| POST | `/accounts/{id}/close` | `accounts-close` | required |  | write |
| POST | `/accounts/{id}/restore` | `accounts-restore` | required |  | write |
| GET | `/accounts/{id}/transactions` | `accounts-transactions` | required |  | default |

### Admin

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/admin/jobs` | `admin-jobs-list` | required | staff: admin | default |
| GET | `/admin/jobs/{id}` | `admin-jobs-get` | required | staff: admin | default |
| POST | `/admin/jobs/{id}/retry` | `admin-jobs-retry` | required | staff: admin | write |
| GET | `/admin/product-analytics` | `admin-product-analytics` | required | staff: admin | default |
| GET | `/admin/usage` | `admin-usage` | required | staff: admin | default |

### Analytics

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/analytics/accounts` | `analytics-accounts` | required |  | default |
| GET | `/analytics/budgets` | `analytics-budgets` | required |  | default |
| GET | `/analytics/cash-flow` | `analytics-cash-flow` | required |  | default |
| GET | `/analytics/categories` | `analytics-categories` | required |  | default |
| GET | `/analytics/compare` | `analytics-compare` | required |  | default |
| GET | `/analytics/expenses` | `analytics-expenses` | required |  | default |
| GET | `/analytics/goals` | `analytics-goals` | required |  | default |
| GET | `/analytics/income` | `analytics-income` | required |  | default |
| GET | `/analytics/merchants` | `analytics-merchants` | required |  | default |
| GET | `/analytics/payment-methods` | `analytics-payment-methods` | required |  | default |
| GET | `/analytics/recurring` | `analytics-recurring` | required |  | default |
| GET | `/analytics/subscriptions` | `analytics-subscriptions` | required |  | default |

### Auth

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| POST | `/auth/email/resend` | `auth-email-resend` | public |  | auth |
| POST | `/auth/email/verify` | `auth-email-verify` | public |  | auth |
| POST | `/auth/google/callback` | `auth-google-callback` | public |  | auth |
| POST | `/auth/google/start` | `auth-google-start` | public |  | auth |
| POST | `/auth/login` | `auth-login` | public |  | auth |
| POST | `/auth/logout` | `auth-logout` | required |  | default |
| POST | `/auth/logout-all` | `auth-logout-all` | required |  | default |
| POST | `/auth/mfa/verify` | `auth-mfa-verify` | public |  | auth |
| POST | `/auth/passkey` | `auth-passkey-login` | public |  | auth |
| POST | `/auth/passkey/options` | `auth-passkey-options` | public |  | auth |
| POST | `/auth/password/forgot` | `auth-password-forgot` | public |  | auth |
| POST | `/auth/password/reset` | `auth-password-reset` | public |  | auth |
| GET | `/auth/providers` | `auth-providers` | public |  | default |
| POST | `/auth/reauthenticate` | `auth-reauthenticate` | required |  | auth |
| POST | `/auth/refresh` | `auth-refresh` | public |  | auth |
| POST | `/auth/register` | `auth-register` | public |  | auth |
| GET | `/auth/session` | `auth-session` | required |  | default |

### Automation

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| POST | `/automation/preview` | `automation-preview` | required |  | default |
| GET | `/automation/rules` | `automation-rules-list` | required |  | default |
| POST | `/automation/rules` | `automation-rules-create` | required |  | write |
| POST | `/automation/rules/reorder` | `automation-rules-reorder` | required |  | write |
| DELETE | `/automation/rules/{id}` | `automation-rules-delete` | required |  | write |
| GET | `/automation/rules/{id}` | `automation-rules-get` | required |  | default |
| PATCH | `/automation/rules/{id}` | `automation-rules-update` | required |  | write |
| POST | `/automation/rules/{id}/duplicate` | `automation-rules-duplicate` | required |  | write |
| POST | `/automation/rules/{id}/runs` | `automation-runs-create` | required |  | write |
| GET | `/automation/runs` | `automation-runs-list` | required |  | default |
| GET | `/automation/runs/{id}` | `automation-runs-get` | required |  | default |
| POST | `/automation/runs/{id}/cancel` | `automation-runs-cancel` | required |  | write |
| POST | `/automation/runs/{id}/undo` | `automation-runs-undo` | required |  | write |
| GET | `/automation/suggestions` | `automation-suggestions-list` | required |  | default |
| POST | `/automation/suggestions/{id}/confirm` | `automation-suggestions-confirm` | required |  | write |
| POST | `/automation/suggestions/{id}/dismiss` | `automation-suggestions-dismiss` | required |  | write |
| GET | `/automation/transactions/{id}/history` | `automation-history` | required |  | default |
| POST | `/automation/transactions/{id}/undo` | `automation-undo-transaction` | required |  | write |

### Budgets

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/budget-alerts` | `budget-alerts-list` | required |  | default |
| PATCH | `/budget-alerts/{id}` | `budget-alerts-update` | required |  | default |
| GET | `/budgets` | `budgets-list` | required |  | default |
| POST | `/budgets` | `budgets-create` | required |  | write |
| DELETE | `/budgets/{id}` | `budgets-delete` | required |  | write |
| GET | `/budgets/{id}` | `budgets-get` | required |  | default |
| PATCH | `/budgets/{id}` | `budgets-update` | required |  | write |
| POST | `/budgets/{id}/members` | `budgets-members-add` | required |  | write |
| DELETE | `/budgets/{id}/members/{userId}` | `budgets-members-remove` | required |  | write |
| PATCH | `/budgets/{id}/members/{userId}` | `budgets-members-update` | required |  | write |
| POST | `/budgets/{id}/pause` | `budgets-pause` | required |  | write |
| GET | `/budgets/{id}/progress` | `budgets-progress` | required |  | default |
| POST | `/budgets/{id}/restore` | `budgets-restore` | required |  | write |
| POST | `/budgets/{id}/resume` | `budgets-resume` | required |  | write |
| GET | `/budgets/{id}/transactions` | `budgets-transactions` | required |  | default |

### Cash Drawer

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/cash-denominations` | `cash-denominations-get` | required |  | default |
| PUT | `/cash-denominations/{currency}` | `cash-denominations-update` | required |  | write |
| GET | `/cash-drawer` | `cash-drawer-list` | required |  | default |
| GET | `/cash-drawer/accounts/{id}` | `cash-drawer-get` | required |  | default |
| POST | `/cash-drawer/accounts/{id}/atm-withdrawals` | `cash-drawer-withdraw` | required |  | write |
| GET | `/cash-drawer/accounts/{id}/counts` | `cash-counts-list` | required |  | default |
| POST | `/cash-drawer/accounts/{id}/counts` | `cash-counts-create` | required |  | write |
| POST | `/cash-drawer/accounts/{id}/deposits` | `cash-drawer-deposit` | required |  | write |
| POST | `/cash-drawer/accounts/{id}/envelope-moves` | `cash-envelope-moves-create` | required |  | write |
| GET | `/cash-drawer/accounts/{id}/envelope-transactions` | `cash-drawer-envelope-transactions` | required |  | default |
| GET | `/cash-drawer/accounts/{id}/envelopes` | `cash-envelopes-board` | required |  | default |
| POST | `/cash-drawer/accounts/{id}/envelopes` | `cash-envelopes-create` | required |  | write |
| POST | `/cash-drawer/accounts/{id}/envelopes/split` | `cash-envelopes-split` | required |  | write |
| POST | `/cash-drawer/accounts/{id}/expenses` | `cash-drawer-expenses-create` | required |  | write |
| PATCH | `/cash-drawer/accounts/{id}/settings` | `cash-drawer-settings-update` | required |  | write |
| GET | `/cash-drawer/counts/{id}` | `cash-counts-get` | required |  | default |
| POST | `/cash-drawer/counts/{id}/resolve` | `cash-counts-resolve` | required |  | write |
| PATCH | `/cash-drawer/envelopes/{id}` | `cash-envelopes-update` | required |  | write |
| POST | `/cash-drawer/envelopes/{id}/archive` | `cash-envelopes-archive` | required |  | write |
| GET | `/cash-drawer/leak` | `cash-drawer-leak` | required |  | default |
| PUT | `/cash-drawer/transactions/{id}/envelope` | `cash-drawer-transaction-envelope` | required |  | write |

### Categories

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/categories` | `categories-list` | required |  | default |
| POST | `/categories` | `categories-create` | required |  | write |
| POST | `/categories/merge` | `categories-merge` | required |  | write |
| DELETE | `/categories/{id}` | `categories-delete` | required |  | write |
| GET | `/categories/{id}` | `categories-get` | required |  | default |
| PATCH | `/categories/{id}` | `categories-update` | required |  | write |
| POST | `/categories/{id}/archive` | `categories-archive` | required |  | write |
| POST | `/categories/{id}/restore` | `categories-restore` | required |  | write |
| GET | `/category-rules` | `category-rules-list` | required |  | default |
| POST | `/category-rules` | `category-rules-create` | required |  | write |
| POST | `/category-rules/apply` | `category-rules-apply` | required |  | write |
| POST | `/category-rules/preview` | `category-rules-preview` | required |  | write |
| DELETE | `/category-rules/{id}` | `category-rules-delete` | required |  | write |
| GET | `/category-rules/{id}` | `category-rules-get` | required |  | default |
| PUT | `/category-rules/{id}` | `category-rules-update` | required |  | write |
| POST | `/category-rules/{id}/apply` | `category-rules-apply-saved` | required |  | write |

### Challenges

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/challenges` | `challenges-list` | required |  | default |
| POST | `/challenges` | `challenges-create` | required |  | social |
| GET | `/challenges/{id}` | `challenges-get` | required |  | default |
| PATCH | `/challenges/{id}` | `challenges-update` | required |  | social |
| POST | `/challenges/{id}/cancel` | `challenges-cancel` | required |  | social |
| POST | `/challenges/{id}/join` | `challenges-join` | required |  | social |
| GET | `/challenges/{id}/leaderboard` | `challenges-leaderboard` | required |  | default |
| POST | `/challenges/{id}/leave` | `challenges-leave` | required |  | social |
| PATCH | `/challenges/{id}/participation` | `challenges-participation` | required |  | social |
| POST | `/challenges/{id}/progress` | `challenges-progress` | required |  | social |

### Communities

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| DELETE | `/comments/{id}` | `comments-delete` | required |  | social |
| PATCH | `/comments/{id}` | `comments-update` | required |  | social |
| POST | `/comments/{id}/reactions` | `comments-reactions-add` | required |  | social |
| DELETE | `/comments/{id}/reactions/{kind}` | `comments-reactions-remove` | required |  | social |
| GET | `/communities` | `communities-list` | required |  | default |
| POST | `/communities` | `communities-create` | required |  | social |
| PATCH | `/communities/{id}` | `communities-update` | required |  | social |
| POST | `/communities/{id}/archive` | `communities-archive` | required |  | social |
| GET | `/communities/{id}/invitations` | `communities-invitations-list` | required |  | default |
| POST | `/communities/{id}/invitations` | `communities-invitations-create` | required |  | social |
| DELETE | `/communities/{id}/invitations/{invitationId}` | `communities-invitations-revoke` | required |  | social |
| POST | `/communities/{id}/join` | `communities-join` | required |  | social |
| POST | `/communities/{id}/leave` | `communities-leave` | required |  | social |
| GET | `/communities/{id}/members` | `communities-members` | required |  | default |
| PATCH | `/communities/{id}/members/{userId}` | `communities-members-role` | required |  | social |
| POST | `/communities/{id}/members/{userId}/approve` | `communities-members-approve` | required |  | social |
| POST | `/communities/{id}/members/{userId}/reject` | `communities-members-reject` | required |  | social |
| GET | `/communities/{id}/posts` | `communities-posts-list` | required |  | default |
| POST | `/communities/{id}/posts` | `communities-posts-create` | required |  | social |
| POST | `/communities/{id}/restore` | `communities-restore` | required |  | social |
| POST | `/communities/{id}/transfer-ownership` | `communities-transfer-ownership` | required |  | social |
| GET | `/communities/{ref}` | `communities-get` | required |  | default |
| GET | `/community-invitations` | `community-invitations-mine` | required |  | default |
| POST | `/community-invitations/accept` | `community-invitations-accept-link` | required |  | social |
| POST | `/community-invitations/preview` | `community-invitations-preview` | required |  | social |
| POST | `/community-invitations/{id}/accept` | `community-invitations-accept` | required |  | social |
| POST | `/community-invitations/{id}/decline` | `community-invitations-decline` | required |  | social |
| DELETE | `/posts/{id}` | `posts-delete` | required |  | social |
| GET | `/posts/{id}` | `posts-get` | required |  | default |
| PATCH | `/posts/{id}` | `posts-update` | required |  | social |
| POST | `/posts/{id}/comments` | `posts-comments-create` | required |  | social |
| POST | `/posts/{id}/poll/votes` | `posts-poll-vote` | required |  | social |
| POST | `/posts/{id}/reactions` | `posts-reactions-add` | required |  | social |
| DELETE | `/posts/{id}/reactions/{kind}` | `posts-reactions-remove` | required |  | social |

### Credit Cards

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/cards` | `cards-list` | required |  | default |
| POST | `/cards` | `cards-manage` | required |  | write |
| GET | `/cards/summary` | `cards-summary` | required |  | default |
| GET | `/cards/{id}` | `cards-get` | required |  | default |
| PATCH | `/cards/{id}` | `cards-update` | required |  | write |
| POST | `/cards/{id}/archive` | `cards-archive` | required |  | write |
| GET | `/cards/{id}/cycles/{statement_date}` | `cards-cycle` | required |  | default |
| POST | `/cards/{id}/emis` | `cards-emis-create` | required |  | write |
| POST | `/cards/{id}/fees` | `cards-fees-record` | required |  | write |
| DELETE | `/cards/{id}/fees/{fee_id}` | `cards-fees-remove` | required |  | write |
| POST | `/cards/{id}/statements` | `cards-statements-record` | required |  | write |
| PATCH | `/cards/{id}/statements/{statement_id}` | `cards-statements-update` | required |  | write |
| GET | `/cards/{id}/statements/{statement_id}/history` | `cards-statements-history` | required |  | default |
| POST | `/cards/{id}/statements/{statement_id}/void` | `cards-statements-void` | required |  | write |
| POST | `/cards/{id}/unarchive` | `cards-unarchive` | required |  | write |

### Dashboard

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/dashboard/planning` | `dashboard-planning` | required |  | default |
| GET | `/dashboard/summary` | `dashboard-summary` | required |  | default |
| GET | `/dashboard/widgets` | `dashboard-widgets-get` | required |  | default |
| PATCH | `/dashboard/widgets` | `dashboard-widgets-update` | required |  | default |

### Exchange rates

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/fx/convert` | `fx-convert` | required |  | default |
| GET | `/fx/rates` | `fx-rates-list` | required |  | default |
| POST | `/fx/rates` | `fx-rates-set` | required |  | write |
| DELETE | `/fx/rates/{id}` | `fx-rates-delete` | required |  | write |

### Files

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| POST | `/files/upload-intent` | `files-upload-intent` | required |  | upload |
| DELETE | `/files/{fileId}` | `files-delete` | required |  | default |
| GET | `/files/{fileId}` | `files-get` | required |  | default |
| GET | `/files/{fileId}/access` | `files-access` | required |  | default |
| POST | `/files/{fileId}/complete` | `files-complete` | required |  | default |
| GET | `/files/{fileId}/content` | `files-download` | public |  | default |
| PUT | `/files/{fileId}/content` | `files-upload-content` | required |  | upload |
| GET | `/files/{fileId}/variants/{variant}` | `files-download-variant` | public |  | default |

### Forecast

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/forecast` | `forecast-get` | required |  | default |
| GET | `/forecast/planned` | `forecast-planned-list` | required |  | default |
| POST | `/forecast/planned` | `forecast-planned-create` | required |  | write |
| DELETE | `/forecast/planned/{id}` | `forecast-planned-remove` | required |  | write |
| GET | `/forecast/planned/{id}` | `forecast-planned-get` | required |  | default |
| PATCH | `/forecast/planned/{id}` | `forecast-planned-update` | required |  | write |
| POST | `/forecast/planned/{id}/done` | `forecast-planned-done` | required |  | write |
| GET | `/forecast/planned/{id}/link-candidates` | `forecast-planned-link-candidates` | required |  | default |
| POST | `/forecast/planned/{id}/reopen` | `forecast-planned-reopen` | required |  | write |
| GET | `/forecast/safe-to-spend` | `forecast-safe-to-spend` | required |  | default |
| GET | `/forecast/settings` | `forecast-settings-get` | required |  | default |
| PUT | `/forecast/settings` | `forecast-settings-update` | required |  | write |
| POST | `/forecast/what-if` | `forecast-what-if` | required |  | write |

### Gift Register

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/gift-register` | `gift-register-get` | required |  | default |
| PATCH | `/gift-register` | `gift-register-update` | required |  | write |
| DELETE | `/gift-register/co-editor` | `gift-register-co-editor-remove` | required |  | write |
| PUT | `/gift-register/co-editor` | `gift-register-co-editor-set` | required |  | social |
| DELETE | `/gift-register/co-editor/invitation` | `gift-register-invitation-cancel` | required |  | write |
| GET | `/gift-register/events` | `gift-events-list` | required |  | default |
| POST | `/gift-register/events` | `gift-events-create` | required |  | write |
| DELETE | `/gift-register/events/{id}` | `gift-events-delete` | required |  | write |
| GET | `/gift-register/events/{id}` | `gift-events-get` | required |  | default |
| PATCH | `/gift-register/events/{id}` | `gift-events-update` | required |  | write |
| GET | `/gift-register/events/{id}/envelopes` | `gift-envelopes-get` | required |  | default |
| POST | `/gift-register/events/{id}/envelopes` | `gift-envelopes-add` | required |  | write |
| POST | `/gift-register/events/{id}/envelopes/count` | `gift-envelopes-count` | required |  | write |
| POST | `/gift-register/events/{id}/envelopes/deposit` | `gift-envelopes-deposit` | required |  | write |
| POST | `/gift-register/events/{id}/mark-given` | `gift-events-mark-given` | required |  | write |
| GET | `/gift-register/export` | `gift-register-export` | required |  | export |
| GET | `/gift-register/families` | `gift-families-list` | required |  | default |
| POST | `/gift-register/families` | `gift-families-create` | required |  | write |
| DELETE | `/gift-register/families/{id}` | `gift-families-delete` | required |  | write |
| GET | `/gift-register/families/{id}` | `gift-families-get` | required |  | default |
| PATCH | `/gift-register/families/{id}` | `gift-families-update` | required |  | write |
| POST | `/gift-register/families/{id}/archive` | `gift-families-archive` | required |  | write |
| POST | `/gift-register/families/{id}/unarchive` | `gift-families-unarchive` | required |  | write |
| GET | `/gift-register/gifts` | `gifts-list` | required |  | default |
| POST | `/gift-register/gifts` | `gifts-create` | required |  | write |
| DELETE | `/gift-register/gifts/{id}` | `gifts-delete` | required |  | write |
| GET | `/gift-register/gifts/{id}` | `gifts-get` | required |  | default |
| PATCH | `/gift-register/gifts/{id}` | `gifts-update` | required |  | write |
| POST | `/gift-register/gifts/{id}/restore` | `gifts-restore` | required |  | write |
| POST | `/gift-register/gifts/{id}/void` | `gifts-void` | required |  | write |
| GET | `/gift-register/invitations` | `gift-register-invitations-mine` | required |  | default |
| POST | `/gift-register/invitations/{id}/accept` | `gift-register-invitation-accept` | required |  | social |
| POST | `/gift-register/invitations/{id}/decline` | `gift-register-invitation-decline` | required |  | write |
| GET | `/gift-register/registers` | `gift-register-registers` | required |  | default |
| POST | `/gift-register/registers/{id}/leave` | `gift-register-leave` | required |  | write |
| GET | `/gift-register/seasons` | `gift-seasons-list` | required |  | default |
| POST | `/gift-register/seasons` | `gift-seasons-create` | required |  | write |
| DELETE | `/gift-register/seasons/{id}` | `gift-seasons-delete` | required |  | write |
| GET | `/gift-register/seasons/{id}` | `gift-seasons-get` | required |  | default |
| PATCH | `/gift-register/seasons/{id}` | `gift-seasons-update` | required |  | write |
| GET | `/gift-register/suggestion` | `gift-register-suggestion` | required |  | default |
| GET | `/gift-register/upcoming` | `gift-register-upcoming` | required |  | default |

### Goals

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/goals` | `goals-list` | required |  | default |
| POST | `/goals` | `goals-create` | required |  | write |
| DELETE | `/goals/{id}` | `goals-delete` | required |  | write |
| GET | `/goals/{id}` | `goals-get` | required |  | default |
| PATCH | `/goals/{id}` | `goals-update` | required |  | write |
| POST | `/goals/{id}/achieve` | `goals-achieve` | required |  | write |
| POST | `/goals/{id}/cancel` | `goals-cancel` | required |  | write |
| GET | `/goals/{id}/contributions` | `goals-contributions-list` | required |  | default |
| POST | `/goals/{id}/contributions` | `goals-contributions-add` | required |  | write |
| POST | `/goals/{id}/contributions/{contributionId}/record` | `goals-contributions-record` | required |  | write |
| POST | `/goals/{id}/contributions/{contributionId}/void` | `goals-contributions-void` | required |  | write |
| GET | `/goals/{id}/export` | `goals-export` | required |  | default |
| GET | `/goals/{id}/forecast` | `goals-forecast` | required |  | default |
| POST | `/goals/{id}/members` | `goals-members-add` | required |  | write |
| DELETE | `/goals/{id}/members/{userId}` | `goals-members-remove` | required |  | write |
| PATCH | `/goals/{id}/members/{userId}` | `goals-members-update` | required |  | write |
| POST | `/goals/{id}/pause` | `goals-pause` | required |  | write |
| POST | `/goals/{id}/resume` | `goals-resume` | required |  | write |

### Groups

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/group-invitations` | `group-invitations-mine` | required |  | default |
| POST | `/group-invitations/accept` | `group-invitations-accept-link` | required |  | social |
| POST | `/group-invitations/preview` | `group-invitations-preview` | required |  | social |
| POST | `/group-invitations/{invitationId}/accept` | `group-invitations-accept` | required |  | social |
| POST | `/group-invitations/{invitationId}/decline` | `group-invitations-decline` | required |  | social |
| GET | `/groups` | `groups-list` | required |  | default |
| POST | `/groups` | `groups-create` | required |  | write |
| DELETE | `/groups/{id}` | `groups-delete` | required |  | write |
| GET | `/groups/{id}` | `groups-get` | required |  | default |
| PATCH | `/groups/{id}` | `groups-update` | required |  | write |
| GET | `/groups/{id}/activity` | `groups-activity` | required |  | default |
| POST | `/groups/{id}/archive` | `groups-archive` | required |  | write |
| GET | `/groups/{id}/balances` | `groups-balances` | required |  | default |
| POST | `/groups/{id}/disputes/{disputeId}/resolve` | `groups-disputes-resolve` | required |  | write |
| GET | `/groups/{id}/expenses` | `groups-expenses-list` | required |  | default |
| POST | `/groups/{id}/expenses` | `groups-expenses-create` | required |  | write |
| DELETE | `/groups/{id}/expenses/{expenseId}` | `groups-expenses-delete` | required |  | write |
| GET | `/groups/{id}/expenses/{expenseId}` | `groups-expenses-get` | required |  | default |
| PATCH | `/groups/{id}/expenses/{expenseId}` | `groups-expenses-update` | required |  | write |
| POST | `/groups/{id}/expenses/{expenseId}/comments` | `groups-expenses-comment` | required |  | write |
| POST | `/groups/{id}/expenses/{expenseId}/disputes` | `groups-expenses-dispute` | required |  | write |
| POST | `/groups/{id}/expenses/{expenseId}/my-record` | `groups-expenses-my-record` | required |  | write |
| GET | `/groups/{id}/export` | `groups-export` | required |  | export |
| GET | `/groups/{id}/invitations` | `groups-invitations-list` | required |  | default |
| POST | `/groups/{id}/invitations` | `groups-invitations-create` | required |  | social |
| DELETE | `/groups/{id}/invitations/{invitationId}` | `groups-invitations-revoke` | required |  | write |
| GET | `/groups/{id}/join-requests` | `groups-join-requests-list` | required |  | default |
| POST | `/groups/{id}/join-requests` | `groups-join-requests-create` | required |  | social |
| POST | `/groups/{id}/join-requests/{requestId}/approve` | `groups-join-requests-approve` | required |  | write |
| POST | `/groups/{id}/join-requests/{requestId}/decline` | `groups-join-requests-decline` | required |  | write |
| POST | `/groups/{id}/members` | `groups-members-add` | required |  | social |
| DELETE | `/groups/{id}/members/{userId}` | `groups-members-remove` | required |  | write |
| PATCH | `/groups/{id}/members/{userId}` | `groups-members-update` | required |  | write |
| GET | `/groups/{id}/recurring-expenses` | `groups-recurring-list` | required |  | default |
| POST | `/groups/{id}/recurring-expenses` | `groups-recurring-create` | required |  | write |
| GET | `/groups/{id}/recurring-expenses/{ruleId}` | `groups-recurring-get` | required |  | default |
| PATCH | `/groups/{id}/recurring-expenses/{ruleId}` | `groups-recurring-update` | required |  | write |
| POST | `/groups/{id}/recurring-expenses/{ruleId}/occurrences/{occurrenceId}/add` | `groups-recurring-occurrence-add` | required |  | write |
| POST | `/groups/{id}/recurring-expenses/{ruleId}/occurrences/{occurrenceId}/skip` | `groups-recurring-occurrence-skip` | required |  | write |
| POST | `/groups/{id}/recurring-expenses/{ruleId}/pause` | `groups-recurring-pause` | required |  | write |
| POST | `/groups/{id}/recurring-expenses/{ruleId}/resume` | `groups-recurring-resume` | required |  | write |
| POST | `/groups/{id}/recurring-expenses/{ruleId}/stop` | `groups-recurring-stop` | required |  | write |
| GET | `/groups/{id}/reports` | `groups-reports` | required |  | default |
| POST | `/groups/{id}/restore` | `groups-restore` | required |  | write |
| GET | `/groups/{id}/settlement-suggestions` | `groups-settlement-suggestions` | required |  | default |
| GET | `/groups/{id}/settlements` | `groups-settlements-list` | required |  | default |
| POST | `/groups/{id}/settlements` | `groups-settlements-create` | required |  | write |
| GET | `/groups/{id}/settlements/{settlementId}` | `groups-settlements-get` | required |  | default |
| POST | `/groups/{id}/settlements/{settlementId}/confirm` | `groups-settlements-confirm` | required |  | write |
| POST | `/groups/{id}/settlements/{settlementId}/correct` | `groups-settlements-correct` | required |  | write |
| POST | `/groups/{id}/settlements/{settlementId}/dispute` | `groups-settlements-dispute` | required |  | write |
| POST | `/groups/{id}/settlements/{settlementId}/mark-paid` | `groups-settlements-mark-paid` | required |  | write |
| POST | `/groups/{id}/settlements/{settlementId}/record` | `groups-settlements-record` | required |  | write |
| POST | `/groups/{id}/settlements/{settlementId}/unlink` | `groups-settlements-unlink` | required |  | write |
| POST | `/groups/{id}/settlements/{settlementId}/void` | `groups-settlements-void` | required |  | write |
| POST | `/groups/{id}/transfer-ownership` | `groups-transfer-ownership` | required |  | write |

### Health check

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/health-check` | `health-check-get` | required |  | default |
| GET | `/health-check/measures/{key}/history` | `health-check-measure-history` | required |  | default |
| GET | `/health-check/settings` | `health-check-settings-get` | required |  | default |
| PUT | `/health-check/settings` | `health-check-settings-update` | required |  | write |
| GET | `/health-check/snapshots` | `health-check-snapshots-list` | required |  | default |
| POST | `/health-check/snapshots` | `health-check-snapshots-create` | required |  | write |
| GET | `/health-check/snapshots/{id}` | `health-check-snapshots-get` | required |  | default |
| GET | `/health-check/summary` | `health-check-summary` | required |  | default |

### Imports

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/imports` | `imports-list` | required |  | default |
| POST | `/imports` | `imports-create` | required |  | write |
| GET | `/imports/{id}` | `imports-get` | required |  | default |
| POST | `/imports/{id}/cancel` | `imports-cancel` | required |  | write |
| POST | `/imports/{id}/confirm` | `imports-confirm` | required |  | write |
| PATCH | `/imports/{id}/mapping` | `imports-mapping` | required |  | write |
| POST | `/imports/{id}/retry-failed` | `imports-retry-failed` | required |  | write |
| POST | `/imports/{id}/rollback` | `imports-rollback` | required |  | write |
| GET | `/imports/{id}/rows` | `imports-rows` | required |  | default |
| PATCH | `/imports/{id}/rows/{rowId}` | `imports-row-update` | required |  | write |

### Insights

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| POST | `/ai/insights/generate` | `ai-insights-generate` | required |  | ai |
| GET | `/insights` | `insights-list` | required |  | default |
| DELETE | `/insights/mutes` | `insights-unmute` | required |  | write |
| GET | `/insights/mutes` | `insights-mutes-list` | required |  | default |
| GET | `/insights/{id}` | `insights-get` | required |  | default |
| POST | `/insights/{id}/actions` | `insights-act` | required |  | write |
| POST | `/insights/{id}/feedback` | `insights-feedback` | required |  | write |

### Insurance

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| DELETE | `/insurance/claims/{claimId}` | `insurance-claims-delete` | required |  | write |
| PATCH | `/insurance/claims/{claimId}` | `insurance-claims-update` | required |  | write |
| POST | `/insurance/claims/{claimId}/documents` | `insurance-claim-documents-attach` | required |  | write |
| DELETE | `/insurance/claims/{claimId}/documents/{fileId}` | `insurance-claim-documents-detach` | required |  | write |
| PUT | `/insurance/cover-targets` | `insurance-cover-target-set` | required |  | write |
| GET | `/insurance/overview` | `insurance-overview` | required |  | default |
| GET | `/insurance/policies` | `insurance-policies-list` | required |  | default |
| POST | `/insurance/policies` | `insurance-policies-create` | required |  | write |
| DELETE | `/insurance/policies/{id}` | `insurance-policies-delete` | required |  | write |
| GET | `/insurance/policies/{id}` | `insurance-policies-get` | required |  | default |
| PATCH | `/insurance/policies/{id}` | `insurance-policies-update` | required |  | write |
| POST | `/insurance/policies/{id}/claims` | `insurance-claims-create` | required |  | write |
| POST | `/insurance/policies/{id}/documents` | `insurance-documents-attach` | required |  | write |
| DELETE | `/insurance/policies/{id}/documents/{fileId}` | `insurance-documents-detach` | required |  | write |
| POST | `/insurance/policies/{id}/end` | `insurance-policies-end` | required |  | write |
| GET | `/insurance/policies/{id}/premium-candidates` | `insurance-premium-candidates` | required |  | default |
| POST | `/insurance/policies/{id}/premiums` | `insurance-premiums-pay` | required |  | write |
| DELETE | `/insurance/policies/{id}/premiums/{paymentId}` | `insurance-premiums-remove` | required |  | write |
| POST | `/insurance/policies/{id}/reinstate` | `insurance-policies-reinstate` | required |  | write |
| POST | `/insurance/policies/{id}/renew` | `insurance-policies-renew` | required |  | write |
| POST | `/insurance/policies/{id}/reopen` | `insurance-policies-reopen` | required |  | write |
| GET | `/insurance/settings` | `insurance-settings-get` | required |  | default |
| PUT | `/insurance/settings` | `insurance-settings-update` | required |  | write |
| GET | `/insurance/summary` | `insurance-summary` | required |  | default |

### Integrations

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/integrations` | `integrations-list` | required |  | default |
| DELETE | `/integrations/{ref}` | `integrations-disconnect` | required |  | write |
| GET | `/integrations/{ref}/callback` | `integrations-callback` | required |  | write |
| POST | `/integrations/{ref}/connect` | `integrations-connect` | required |  | write |
| GET | `/integrations/{ref}/status` | `integrations-status` | required |  | default |
| POST | `/integrations/{ref}/sync` | `integrations-sync` | required |  | write |
| POST | `/webhooks/{provider}` | `webhooks-receive` | public |  | default |

### Investments

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| POST | `/investments/calculate` | `investments-calculate` | required |  | write |
| GET | `/investments/holdings` | `investments-holdings-list` | required |  | default |
| POST | `/investments/holdings` | `investments-holdings-create` | required |  | write |
| GET | `/investments/holdings/{id}` | `investments-holdings-get` | required |  | default |
| PATCH | `/investments/holdings/{id}` | `investments-holdings-update` | required |  | write |
| POST | `/investments/holdings/{id}/archive` | `investments-holdings-archive` | required |  | write |
| POST | `/investments/holdings/{id}/close` | `investments-holdings-close` | required |  | write |
| POST | `/investments/holdings/{id}/flows` | `investments-flows-create` | required |  | write |
| POST | `/investments/holdings/{id}/flows/{flowId}/void` | `investments-flows-void` | required |  | write |
| GET | `/investments/holdings/{id}/link-candidates` | `investments-link-candidates` | required |  | default |
| POST | `/investments/holdings/{id}/mature` | `investments-holdings-mature` | required |  | write |
| POST | `/investments/holdings/{id}/restore` | `investments-holdings-restore` | required |  | write |
| GET | `/investments/holdings/{id}/sip-suggestions` | `investments-sip-suggestions` | required |  | default |
| POST | `/investments/holdings/{id}/values` | `investments-values-create` | required |  | write |
| POST | `/investments/holdings/{id}/values/{valueId}/void` | `investments-values-void` | required |  | write |
| GET | `/investments/portfolio` | `investments-portfolio` | required |  | default |
| GET | `/investments/settings` | `investments-settings-get` | required |  | default |
| PUT | `/investments/settings` | `investments-settings-update` | required |  | write |

### Kitty

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/groups/{id}/kitties` | `group-kitties-list` | required |  | default |
| POST | `/groups/{id}/kitties` | `group-kitties-create` | required |  | write |
| GET | `/kitties` | `kitties-mine` | required |  | default |
| GET | `/kitties/held` | `kitties-held` | required |  | default |
| GET | `/kitties/{id}` | `kitties-get` | required |  | default |
| PATCH | `/kitties/{id}` | `kitties-update` | required |  | write |
| POST | `/kitties/{id}/accept-holding` | `kitties-accept-holding` | required |  | write |
| POST | `/kitties/{id}/approve-treat` | `kitties-approve-treat` | required |  | write |
| POST | `/kitties/{id}/cancel` | `kitties-cancel` | required |  | write |
| POST | `/kitties/{id}/cash-counts` | `kitties-cash-counts-create` | required |  | write |
| POST | `/kitties/{id}/close` | `kitties-close` | required |  | write |
| GET | `/kitties/{id}/close-plan` | `kitties-close-plan` | required |  | default |
| POST | `/kitties/{id}/contributions` | `kitties-contributions-create` | required |  | write |
| POST | `/kitties/{id}/contributions/{contributionId}/confirm` | `kitties-contributions-confirm` | required |  | write |
| POST | `/kitties/{id}/contributions/{contributionId}/dispute` | `kitties-contributions-dispute` | required |  | write |
| POST | `/kitties/{id}/contributions/{contributionId}/void` | `kitties-contributions-void` | required |  | write |
| POST | `/kitties/{id}/decline-holding` | `kitties-decline-holding` | required |  | write |
| POST | `/kitties/{id}/decline-treat` | `kitties-decline-treat` | required |  | write |
| POST | `/kitties/{id}/handovers` | `kitties-handovers-create` | required |  | write |
| POST | `/kitties/{id}/handovers/{handoverId}/accept` | `kitties-handovers-accept` | required |  | write |
| POST | `/kitties/{id}/handovers/{handoverId}/cancel` | `kitties-handovers-cancel` | required |  | write |
| POST | `/kitties/{id}/handovers/{handoverId}/decline` | `kitties-handovers-decline` | required |  | write |
| PUT | `/kitties/{id}/holder-account` | `kitties-holder-account` | required |  | write |
| POST | `/kitties/{id}/members` | `kitties-members-add` | required |  | write |
| POST | `/kitties/{id}/move-position` | `kitties-move-position` | required |  | write |
| POST | `/kitties/{id}/settlements/{settlementId}/confirm` | `kitties-settlements-confirm` | required |  | write |
| POST | `/kitties/{id}/settlements/{settlementId}/dispute` | `kitties-settlements-dispute` | required |  | write |
| POST | `/kitties/{id}/settlements/{settlementId}/move` | `kitties-settlements-move` | required |  | write |
| POST | `/kitties/{id}/settlements/{settlementId}/report` | `kitties-settlements-report` | required |  | write |
| POST | `/kitties/{id}/settlements/{settlementId}/waive` | `kitties-settlements-waive` | required |  | write |
| POST | `/kitties/{id}/start` | `kitties-start` | required |  | write |
| POST | `/kitties/{id}/start-spending` | `kitties-start-spending` | required |  | write |
| POST | `/kitties/{id}/top-ups` | `kitties-top-ups-create` | required |  | write |
| POST | `/kitties/{id}/top-ups/preview` | `kitties-top-ups-preview` | required |  | write |

### Lend & Borrow

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| POST | `/lend-borrow/group-conversions` | `lend-borrow-group-conversions-create` | required |  | write |
| GET | `/lend-borrow/ious` | `lend-borrow-ious-list` | required |  | default |
| POST | `/lend-borrow/ious` | `lend-borrow-ious-create` | required |  | write |
| GET | `/lend-borrow/ious/{id}` | `lend-borrow-ious-get` | required |  | default |
| PATCH | `/lend-borrow/ious/{id}` | `lend-borrow-ious-update` | required |  | write |
| POST | `/lend-borrow/ious/{id}/confirm` | `lend-borrow-ious-confirm` | required |  | write |
| POST | `/lend-borrow/ious/{id}/decline` | `lend-borrow-ious-decline` | required |  | write |
| POST | `/lend-borrow/ious/{id}/declined-transfer` | `lend-borrow-ious-declined-transfer` | required |  | write |
| POST | `/lend-borrow/ious/{id}/forgive` | `lend-borrow-ious-forgive` | required |  | write |
| POST | `/lend-borrow/ious/{id}/keep-private` | `lend-borrow-ious-keep-private` | required |  | write |
| POST | `/lend-borrow/ious/{id}/link-account` | `lend-borrow-ious-link-account` | required |  | write |
| GET | `/lend-borrow/ious/{id}/link-candidates` | `lend-borrow-ious-link-candidates` | required |  | default |
| PUT | `/lend-borrow/ious/{id}/note` | `lend-borrow-ious-note` | required |  | write |
| POST | `/lend-borrow/ious/{id}/proposals` | `lend-borrow-ious-proposals-create` | required |  | write |
| POST | `/lend-borrow/ious/{id}/proposals/{proposalId}/accept` | `lend-borrow-ious-proposals-accept` | required |  | write |
| POST | `/lend-borrow/ious/{id}/proposals/{proposalId}/reject` | `lend-borrow-ious-proposals-reject` | required |  | write |
| POST | `/lend-borrow/ious/{id}/proposals/{proposalId}/withdraw` | `lend-borrow-ious-proposals-withdraw` | required |  | write |
| PUT | `/lend-borrow/ious/{id}/reminder-mute` | `lend-borrow-ious-mute` | required |  | write |
| POST | `/lend-borrow/ious/{id}/reminders` | `lend-borrow-ious-remind` | required |  | social |
| POST | `/lend-borrow/ious/{id}/repayments` | `lend-borrow-repayments-create` | required |  | write |
| POST | `/lend-borrow/ious/{id}/repayments/{repaymentId}/confirm` | `lend-borrow-repayments-confirm` | required |  | write |
| POST | `/lend-borrow/ious/{id}/repayments/{repaymentId}/link-account` | `lend-borrow-repayments-link-account` | required |  | write |
| POST | `/lend-borrow/ious/{id}/repayments/{repaymentId}/reject` | `lend-borrow-repayments-reject` | required |  | write |
| POST | `/lend-borrow/ious/{id}/send` | `lend-borrow-ious-send` | required |  | write |
| GET | `/lend-borrow/items` | `lend-borrow-items-list` | required |  | default |
| POST | `/lend-borrow/items` | `lend-borrow-items-create` | required |  | write |
| GET | `/lend-borrow/items/{id}` | `lend-borrow-items-get` | required |  | default |
| PATCH | `/lend-borrow/items/{id}` | `lend-borrow-items-update` | required |  | write |
| POST | `/lend-borrow/items/{id}/acknowledge` | `lend-borrow-items-acknowledge` | required |  | write |
| POST | `/lend-borrow/items/{id}/close` | `lend-borrow-items-close` | required |  | write |
| POST | `/lend-borrow/items/{id}/give-away` | `lend-borrow-items-give-away` | required |  | write |
| PUT | `/lend-borrow/items/{id}/note` | `lend-borrow-items-note` | required |  | write |
| POST | `/lend-borrow/items/{id}/proposals` | `lend-borrow-items-proposals-create` | required |  | write |
| POST | `/lend-borrow/items/{id}/proposals/{proposalId}/accept` | `lend-borrow-items-proposals-accept` | required |  | write |
| POST | `/lend-borrow/items/{id}/proposals/{proposalId}/reject` | `lend-borrow-items-proposals-reject` | required |  | write |
| POST | `/lend-borrow/items/{id}/proposals/{proposalId}/withdraw` | `lend-borrow-items-proposals-withdraw` | required |  | write |
| POST | `/lend-borrow/items/{id}/return` | `lend-borrow-items-return` | required |  | write |
| GET | `/lend-borrow/person` | `lend-borrow-person` | required |  | default |
| GET | `/lend-borrow/summary` | `lend-borrow-summary` | required |  | default |

### Loans

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/loans` | `loans-list` | required |  | default |
| POST | `/loans` | `loans-create` | required |  | write |
| POST | `/loans/lender-schedule/parse` | `loans-lender-schedule-parse` | required |  | default |
| GET | `/loans/planner` | `loans-planner` | required |  | default |
| PUT | `/loans/planner/preset` | `loans-planner-preset-save` | required |  | write |
| POST | `/loans/planner/simulate` | `loans-planner-simulate` | required |  | default |
| POST | `/loans/preview` | `loans-preview` | required |  | default |
| GET | `/loans/summary` | `loans-summary` | required |  | default |
| GET | `/loans/{id}` | `loans-get` | required |  | default |
| PATCH | `/loans/{id}` | `loans-update` | required |  | write |
| POST | `/loans/{id}/archive` | `loans-archive` | required |  | write |
| POST | `/loans/{id}/events` | `loans-events-create` | required |  | write |
| POST | `/loans/{id}/events/{event_id}/confirm` | `loans-events-confirm` | required |  | write |
| POST | `/loans/{id}/events/{event_id}/void` | `loans-events-void` | required |  | write |
| GET | `/loans/{id}/financial-years` | `loans-financial-years` | required |  | default |
| PUT | `/loans/{id}/lender-schedule` | `loans-lender-schedule-replace` | required |  | write |
| POST | `/loans/{id}/links` | `loans-links-create` | required |  | write |
| DELETE | `/loans/{id}/links/{link_id}` | `loans-links-remove` | required |  | write |
| GET | `/loans/{id}/schedule` | `loans-schedule` | required |  | default |
| GET | `/loans/{id}/suggestions` | `loans-suggestions` | required |  | default |
| GET | `/loans/{id}/timeline` | `loans-timeline` | required |  | default |
| POST | `/loans/{id}/unarchive` | `loans-unarchive` | required |  | write |
| POST | `/loans/{id}/use-formula` | `loans-use-formula` | required |  | write |
| POST | `/loans/{id}/what-if` | `loans-what-if` | required |  | default |

### Merchants

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/merchants` | `merchants-list` | required |  | default |
| POST | `/merchants/aliases` | `merchants-aliases` | required |  | write |
| POST | `/merchants/aliases/remove` | `merchants-aliases-remove` | required |  | write |
| POST | `/merchants/merge` | `merchants-merge` | required |  | write |
| POST | `/merchants/merge/preview` | `merchants-merge-preview` | required |  | write |
| GET | `/merchants/{id}` | `merchants-get` | required |  | default |
| PATCH | `/merchants/{id}` | `merchants-update` | required |  | write |

### Moderation

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/communities/{id}/moderation/actions` | `communities-moderation-log` | required |  | default |
| POST | `/communities/{id}/moderation/actions` | `communities-moderation-act` | required |  | social |
| GET | `/communities/{id}/moderation/appeals` | `communities-moderation-appeals` | required |  | default |
| GET | `/communities/{id}/moderation/reports` | `communities-moderation-reports` | required |  | default |
| GET | `/content-reports` | `content-reports-mine` | required |  | default |
| POST | `/content-reports` | `content-reports-create` | required |  | social |
| GET | `/me/moderation` | `me-moderation` | required |  | default |
| GET | `/me/moderation/appeals` | `me-moderation-appeals` | required |  | default |
| GET | `/moderation/actions` | `moderation-platform-actions` | required | staff: support | default |
| POST | `/moderation/actions` | `moderation-platform-act` | required | staff: support | default |
| POST | `/moderation/actions/{id}/appeals` | `moderation-actions-appeal` | required |  | social |
| POST | `/moderation/actions/{id}/reverse` | `moderation-actions-reverse` | required |  | social |
| GET | `/moderation/appeals` | `moderation-platform-appeals` | required | staff: support | default |
| POST | `/moderation/appeals/{id}/decide` | `moderation-appeals-decide` | required |  | social |
| GET | `/moderation/reports` | `moderation-platform-reports` | required | staff: support | default |
| POST | `/posts/{id}/reports` | `posts-report` | required |  | social |

### Money Map

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/money-map` | `money-map-get` | required |  | default |
| GET | `/money-map/access-log` | `money-map-access-log` | required |  | default |
| POST | `/money-map/check-in` | `money-map-check-in` | required |  | write |
| POST | `/money-map/contacts` | `money-map-contacts-create` | required | recent re-auth | write |
| DELETE | `/money-map/contacts/{id}` | `money-map-contacts-remove` | required | recent re-auth | write |
| PATCH | `/money-map/contacts/{id}` | `money-map-contacts-update` | required | recent re-auth | write |
| GET | `/money-map/contacts/{id}/preview` | `money-map-contacts-preview` | required |  | default |
| DELETE | `/money-map/contacts/{id}/share` | `money-map-contacts-share-revoke` | required |  | write |
| POST | `/money-map/contacts/{id}/share` | `money-map-contacts-share` | required | recent re-auth | write |
| POST | `/money-map/entries` | `money-map-entries-create` | required |  | write |
| DELETE | `/money-map/entries/{id}` | `money-map-entries-delete` | required |  | write |
| PATCH | `/money-map/entries/{id}` | `money-map-entries-update` | required |  | write |
| GET | `/money-map/letter` | `money-map-letter-get` | required |  | default |
| PUT | `/money-map/letter` | `money-map-letter-update` | required |  | write |
| PUT | `/money-map/release-settings` | `money-map-release-settings-update` | required | recent re-auth | write |
| POST | `/money-map/requests/{id}/deny` | `money-map-requests-deny` | required | recent re-auth | write |
| POST | `/money-map/review` | `money-map-review` | required |  | write |
| POST | `/money-map/revoke` | `money-map-revoke` | required |  | write |
| GET | `/money-map/sections/{section}` | `money-map-section-get` | required |  | default |
| PATCH | `/money-map/sections/{section}` | `money-map-section-update` | required |  | write |
| GET | `/money-map/snapshots/{id}` | `money-map-snapshot-get` | required |  | default |
| GET | `/money-map/snapshots/{id}/pdf` | `money-map-snapshot-pdf` | required |  | export |
| GET | `/money-map/sources` | `money-map-sources` | required |  | default |
| POST | `/money-map/start` | `money-map-start` | required |  | write |
| GET | `/money-map/trusted` | `money-map-trusted-list` | required |  | default |
| POST | `/money-map/trusted/{id}/accept` | `money-map-trusted-accept` | required |  | write |
| POST | `/money-map/trusted/{id}/decline` | `money-map-trusted-decline` | required |  | write |
| POST | `/money-map/trusted/{id}/request` | `money-map-trusted-request` | required |  | write |

### Net worth

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/net-worth` | `net-worth-timeline` | required |  | default |
| GET | `/net-worth/breakdown` | `net-worth-breakdown` | required |  | default |

### Notifications

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/me/push-endpoints` | `push-endpoints-list` | required |  | default |
| POST | `/me/push-endpoints` | `push-endpoints-register` | required |  | default |
| DELETE | `/me/push-endpoints/{endpointId}` | `push-endpoints-delete` | required |  | default |
| GET | `/notifications` | `notifications-list` | required |  | default |
| GET | `/notifications/preferences` | `notifications-preferences-get` | required |  | default |
| PATCH | `/notifications/preferences` | `notifications-preferences-update` | required |  | default |
| GET | `/notifications/push-config` | `notifications-push-config` | required |  | default |
| POST | `/notifications/read-all` | `notifications-read-all` | required |  | default |
| GET | `/notifications/unread-count` | `notifications-unread-count` | required |  | default |
| POST | `/notifications/unsubscribe` | `notifications-unsubscribe` | public |  | auth |
| PATCH | `/notifications/{notificationId}` | `notifications-update` | required |  | default |

### Payment methods

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/payment-methods` | `payment-methods-list` | required |  | default |
| POST | `/payment-methods` | `payment-methods-create` | required |  | write |
| DELETE | `/payment-methods/{id}` | `payment-methods-delete` | required |  | write |
| GET | `/payment-methods/{id}` | `payment-methods-get` | required |  | default |
| PATCH | `/payment-methods/{id}` | `payment-methods-update` | required |  | write |
| POST | `/payment-methods/{id}/restore` | `payment-methods-restore` | required |  | write |

### Planning

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/calendar` | `calendar` | required |  | default |

### Price Book

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/price-book/inflation` | `price-book-inflation` | required |  | default |
| DELETE | `/price-book/inflation/benchmarks/{currency}` | `price-book-benchmark-delete` | required |  | write |
| PUT | `/price-book/inflation/benchmarks/{currency}` | `price-book-benchmark-set` | required |  | write |
| GET | `/price-book/inflation/snapshots` | `price-book-snapshots-list` | required |  | default |
| POST | `/price-book/inflation/snapshots` | `price-book-snapshots-create` | required |  | write |
| DELETE | `/price-book/points/{id}` | `price-book-points-delete` | required |  | write |
| PATCH | `/price-book/points/{id}` | `price-book-points-update` | required |  | write |
| GET | `/price-book/products` | `price-book-products-list` | required |  | default |
| POST | `/price-book/products` | `price-book-products-create` | required |  | write |
| GET | `/price-book/products/{id}` | `price-book-products-get` | required |  | default |
| PUT | `/price-book/products/{id}` | `price-book-products-update` | required |  | write |
| POST | `/price-book/products/{id}/archive` | `price-book-products-archive` | required |  | write |
| POST | `/price-book/products/{id}/fuel-fills` | `price-book-fuel-fills-create` | required |  | write |
| GET | `/price-book/products/{id}/points` | `price-book-points-list` | required |  | default |
| POST | `/price-book/products/{id}/points` | `price-book-points-create` | required |  | write |
| POST | `/price-book/products/{id}/restore` | `price-book-products-restore` | required |  | write |
| POST | `/price-book/receipts/{id}/points` | `price-book-receipt-points-create` | required |  | write |
| GET | `/price-book/receipts/{id}/suggestions` | `price-book-receipt-suggestions` | required |  | default |
| GET | `/price-book/settings` | `price-book-settings-get` | required |  | default |
| PUT | `/price-book/settings` | `price-book-settings-update` | required |  | write |
| GET | `/price-book/vehicles` | `price-book-vehicles` | required |  | default |
| GET | `/price-book/vehicles/{id}/fuel` | `price-book-vehicle-fuel` | required |  | default |

### Privacy

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/me/consents` | `me-consents-list` | required |  | default |
| POST | `/me/consents` | `me-consents-grant` | required |  | default |
| DELETE | `/me/consents/{consentType}` | `me-consents-revoke` | required |  | default |
| POST | `/me/deactivate` | `me-deactivate` | required | recent re-auth | default |
| DELETE | `/me/deletion-request` | `me-deletion-cancel` | required |  | default |
| GET | `/me/deletion-request` | `me-deletion-status` | required |  | default |
| POST | `/me/deletion-request` | `me-deletion-request` | required | recent re-auth | default |
| POST | `/me/export` | `me-export-request` | required | recent re-auth | export |
| GET | `/me/export/{exportId}` | `me-export-get` | required |  | default |
| GET | `/me/exports` | `me-exports-list` | required |  | default |

### Product analytics

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| POST | `/analytics/events` | `analytics-events-record` | required |  | write |

### Profile & preferences

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/me` | `me-get` | required |  | default |
| PATCH | `/me` | `me-update` | required |  | default |
| GET | `/me/onboarding` | `me-onboarding-get` | required |  | default |
| POST | `/me/onboarding` | `me-onboarding` | required |  | default |
| GET | `/me/preferences` | `me-preferences-get` | required |  | default |
| PATCH | `/me/preferences` | `me-preferences-update` | required |  | default |

### Quick Add

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/quick-add/favourites` | `quick-add-favourites` | required |  | default |
| PUT | `/quick-add/pins` | `quick-add-pins-set` | required |  | write |
| POST | `/quick-add/suggestions/dismissals` | `quick-add-suggestions-dismiss` | required |  | write |
| GET | `/quick-add/templates` | `quick-add-templates-list` | required |  | default |
| POST | `/quick-add/templates` | `quick-add-templates-create` | required |  | write |
| POST | `/quick-add/templates/from-transaction` | `quick-add-templates-from-transaction` | required |  | write |
| DELETE | `/quick-add/templates/{id}` | `quick-add-templates-delete` | required |  | write |
| GET | `/quick-add/templates/{id}` | `quick-add-templates-get` | required |  | default |
| PATCH | `/quick-add/templates/{id}` | `quick-add-templates-update` | required |  | write |
| POST | `/quick-add/templates/{id}/pin` | `quick-add-templates-pin` | required |  | write |
| POST | `/quick-add/templates/{id}/unpin` | `quick-add-templates-unpin` | required |  | write |
| POST | `/quick-add/templates/{id}/use` | `quick-add-templates-use` | required |  | write |

### Receipts

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/receipts` | `receipts-list` | required |  | default |
| POST | `/receipts` | `receipts-create` | required |  | write |
| GET | `/receipts/{id}` | `receipts-get` | required |  | default |
| POST | `/receipts/{id}/create-transaction` | `receipts-create-transaction` | required |  | write |
| POST | `/receipts/{id}/discard` | `receipts-discard` | required |  | write |
| GET | `/receipts/{id}/match-candidates` | `receipts-match-candidates` | required |  | default |
| POST | `/receipts/{id}/match-transaction` | `receipts-match` | required |  | write |
| POST | `/receipts/{id}/process` | `receipts-process` | required |  | write |
| POST | `/receipts/{id}/restore` | `receipts-restore` | required |  | write |
| PATCH | `/receipts/{id}/review` | `receipts-review` | required |  | write |
| POST | `/receipts/{id}/unlink` | `receipts-unlink` | required |  | write |

### Reconciliation

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/accounts/{id}/reconciliations` | `accounts-reconciliations` | required |  | default |
| POST | `/accounts/{id}/reconciliations` | `accounts-reconcile` | required |  | write |
| GET | `/accounts/{id}/statement-lines` | `accounts-statement-lines` | required |  | default |
| GET | `/reconciliation/candidates` | `reconciliation-candidates` | required |  | default |
| GET | `/reconciliation/matches` | `reconciliation-matches` | required |  | default |
| POST | `/reconciliation/matches` | `reconciliation-match-create` | required |  | write |
| DELETE | `/reconciliation/matches/{id}` | `reconciliation-match-delete` | required |  | write |

### Recurring & bills

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/bills` | `bills-list` | required |  | default |
| POST | `/bills` | `bills-create` | required |  | write |
| GET | `/bills/{id}` | `bills-get` | required |  | default |
| PATCH | `/bills/{id}` | `bills-update` | required |  | write |
| POST | `/bills/{id}/archive` | `bills-archive` | required |  | write |
| POST | `/bills/{id}/mark-paid` | `bills-mark-paid` | required |  | write |
| POST | `/bills/{id}/pause` | `bills-pause` | required |  | write |
| GET | `/bills/{id}/payment-candidates` | `bills-payment-candidates` | required |  | default |
| POST | `/bills/{id}/restore` | `bills-restore` | required |  | write |
| POST | `/bills/{id}/resume` | `bills-resume` | required |  | write |
| POST | `/bills/{id}/skip` | `bills-skip` | required |  | write |
| POST | `/recurring-occurrences/{id}/actions` | `recurring-occurrence-act` | required |  | write |
| GET | `/recurring-rules` | `recurring-list` | required |  | default |
| POST | `/recurring-rules` | `recurring-create` | required |  | write |
| DELETE | `/recurring-rules/{id}` | `recurring-delete` | required |  | write |
| GET | `/recurring-rules/{id}` | `recurring-get` | required |  | default |
| PATCH | `/recurring-rules/{id}` | `recurring-update` | required |  | write |
| POST | `/recurring-rules/{id}/pause` | `recurring-pause` | required |  | write |
| POST | `/recurring-rules/{id}/resume` | `recurring-resume` | required |  | write |
| POST | `/recurring-rules/{id}/skip-next` | `recurring-skip-next` | required |  | write |
| POST | `/recurring-rules/{id}/stop` | `recurring-stop` | required |  | write |

### Reference

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/currencies` | `currencies-list` | public |  | default |
| GET | `/legal` | `legal-versions` | public |  | default |
| GET | `/limits` | `limits-get` | required |  | default |

### Reimbursement Claims

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/claims` | `claims-list` | required |  | default |
| POST | `/claims` | `claims-create` | required |  | write |
| GET | `/claims/payers` | `claims-payers-list` | required |  | default |
| POST | `/claims/payers` | `claims-payers-create` | required |  | write |
| PATCH | `/claims/payers/{id}` | `claims-payers-update` | required |  | write |
| GET | `/claims/reimbursables` | `claims-reimbursables-list` | required |  | default |
| POST | `/claims/reimbursables` | `claims-reimbursables-mark` | required |  | write |
| POST | `/claims/reimbursables/remove` | `claims-reimbursables-unmark` | required |  | write |
| GET | `/claims/settings` | `claims-settings-get` | required |  | default |
| PATCH | `/claims/settings` | `claims-settings-update` | required |  | write |
| GET | `/claims/summary` | `claims-summary` | required |  | default |
| GET | `/claims/{id}` | `claims-get` | required |  | default |
| PATCH | `/claims/{id}` | `claims-update` | required |  | write |
| POST | `/claims/{id}/approve` | `claims-approve` | required |  | write |
| POST | `/claims/{id}/cancel` | `claims-cancel` | required |  | write |
| POST | `/claims/{id}/close` | `claims-close` | required |  | write |
| POST | `/claims/{id}/items` | `claims-items-add` | required |  | write |
| DELETE | `/claims/{id}/items/{item_id}` | `claims-items-remove` | required |  | write |
| POST | `/claims/{id}/packs` | `claims-packs-create` | required |  | export |
| POST | `/claims/{id}/packs/{pack_id}/access` | `claims-packs-access` | required |  | default |
| GET | `/claims/{id}/payment-candidates` | `claims-payment-candidates` | required |  | default |
| POST | `/claims/{id}/payments` | `claims-payments-create` | required |  | write |
| DELETE | `/claims/{id}/payments/{payment_id}` | `claims-payments-remove` | required |  | write |
| POST | `/claims/{id}/submit` | `claims-submit` | required |  | write |

### Reports

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/reports` | `reports-list` | required |  | default |
| POST | `/reports` | `reports-create` | required |  | write |
| GET | `/reports/schedules` | `reports-schedules-list` | required |  | default |
| POST | `/reports/schedules` | `reports-schedules-create` | required |  | write |
| DELETE | `/reports/schedules/{id}` | `reports-schedules-delete` | required |  | write |
| GET | `/reports/schedules/{id}` | `reports-schedules-get` | required |  | default |
| PATCH | `/reports/schedules/{id}` | `reports-schedules-update` | required |  | write |
| DELETE | `/reports/{id}` | `reports-delete` | required |  | write |
| GET | `/reports/{id}` | `reports-get` | required |  | default |
| GET | `/reports/{id}/download` | `reports-download` | required |  | default |

### Search

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/search` | `search` | required |  | default |
| DELETE | `/search/recent` | `search-recent-clear` | required |  | default |
| GET | `/search/recent` | `search-recent` | required |  | default |

### Shopping lists

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/shopping/lists` | `shopping-lists-list` | required |  | default |
| POST | `/shopping/lists` | `shopping-lists-create` | required |  | write |
| DELETE | `/shopping/lists/{id}` | `shopping-lists-delete` | required |  | write |
| GET | `/shopping/lists/{id}` | `shopping-lists-get` | required |  | default |
| PATCH | `/shopping/lists/{id}` | `shopping-lists-update` | required |  | write |
| POST | `/shopping/lists/{id}/archive` | `shopping-lists-archive` | required |  | write |
| POST | `/shopping/lists/{id}/finish` | `shopping-lists-finish` | required |  | write |
| DELETE | `/shopping/lists/{id}/group` | `shopping-group-unshare` | required |  | write |
| PUT | `/shopping/lists/{id}/group` | `shopping-group-share` | required |  | write |
| POST | `/shopping/lists/{id}/items` | `shopping-items-create` | required |  | write |
| DELETE | `/shopping/lists/{id}/items/{itemId}` | `shopping-items-delete` | required |  | write |
| PATCH | `/shopping/lists/{id}/items/{itemId}` | `shopping-items-update` | required |  | write |
| POST | `/shopping/lists/{id}/items/{itemId}/tick` | `shopping-items-tick` | required |  | write |
| DELETE | `/shopping/lists/{id}/members/{userId}` | `shopping-members-remove` | required |  | write |
| PUT | `/shopping/lists/{id}/members/{userId}` | `shopping-members-add` | required |  | write |
| POST | `/shopping/lists/{id}/reopen` | `shopping-lists-reopen` | required |  | write |
| POST | `/shopping/lists/{id}/restore` | `shopping-lists-restore` | required |  | write |
| POST | `/shopping/lists/{id}/start` | `shopping-lists-start` | required |  | write |
| GET | `/shopping/suggestions` | `shopping-suggestions` | required |  | default |

### Social

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/blocks` | `blocks-list` | required |  | default |
| GET | `/connections` | `friends-list` | required |  | default |
| DELETE | `/connections/{userId}` | `connections-remove` | required |  | social |
| GET | `/friend-requests` | `friend-requests-list` | required |  | default |
| POST | `/friend-requests` | `friend-requests-send` | required |  | social |
| POST | `/friend-requests/{id}/accept` | `friend-requests-accept` | required |  | social |
| POST | `/friend-requests/{id}/cancel` | `friend-requests-cancel` | required |  | social |
| POST | `/friend-requests/{id}/decline` | `friend-requests-decline` | required |  | social |
| GET | `/mutes` | `mutes-list` | required |  | default |
| GET | `/social/contacts/discovery` | `contacts-discovery-status` | required |  | default |
| POST | `/social/contacts/match` | `contacts-match` | required |  | social |
| GET | `/users/search` | `users-search` | required |  | social |
| DELETE | `/users/{userId}/block` | `users-unblock` | required |  | social |
| POST | `/users/{userId}/block` | `users-block` | required |  | social |
| POST | `/users/{userId}/mute` | `users-mute` | required |  | social |

### Splitwise import

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/groups/{id}/splitwise-imports` | `group-splitwise-imports-list` | required |  | default |
| POST | `/groups/{id}/splitwise-imports` | `group-splitwise-imports-create` | required |  | write |
| GET | `/groups/{id}/splitwise-imports/{batchId}` | `group-splitwise-imports-get` | required |  | default |
| PATCH | `/groups/{id}/splitwise-imports/{batchId}` | `group-splitwise-imports-update` | required |  | write |
| POST | `/groups/{id}/splitwise-imports/{batchId}/confirm` | `group-splitwise-imports-confirm` | required |  | write |
| POST | `/groups/{id}/splitwise-imports/{batchId}/discard` | `group-splitwise-imports-discard` | required |  | write |
| POST | `/groups/{id}/splitwise-imports/{batchId}/undo` | `group-splitwise-imports-undo` | required |  | write |

### Subscriptions

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/subscriptions` | `subscriptions-list` | required |  | default |
| POST | `/subscriptions` | `subscriptions-create` | required |  | write |
| GET | `/subscriptions/detections` | `subscriptions-detections` | required |  | default |
| POST | `/subscriptions/detections/refresh` | `subscriptions-detections-refresh` | required |  | write |
| POST | `/subscriptions/detections/{id}/confirm` | `subscriptions-detection-confirm` | required |  | write |
| POST | `/subscriptions/detections/{id}/dismiss` | `subscriptions-detection-dismiss` | required |  | write |
| GET | `/subscriptions/summary` | `subscriptions-summary` | required |  | default |
| GET | `/subscriptions/{id}` | `subscriptions-get` | required |  | default |
| PATCH | `/subscriptions/{id}` | `subscriptions-update` | required |  | write |
| PATCH | `/subscriptions/{id}/cancellation-checklist/{index}` | `subscriptions-checklist-item-update` | required |  | write |
| POST | `/subscriptions/{id}/cancellation-started` | `subscriptions-cancellation-started` | required |  | write |
| POST | `/subscriptions/{id}/cancelled` | `subscriptions-cancelled` | required |  | write |
| POST | `/subscriptions/{id}/pause` | `subscriptions-pause` | required |  | write |
| GET | `/subscriptions/{id}/payment-candidates` | `subscriptions-payment-candidates` | required |  | default |
| POST | `/subscriptions/{id}/payments` | `subscriptions-payments-record` | required |  | write |
| DELETE | `/subscriptions/{id}/payments/{transactionId}` | `subscriptions-payments-unlink` | required |  | write |
| POST | `/subscriptions/{id}/reactivate` | `subscriptions-reactivate` | required |  | write |
| POST | `/subscriptions/{id}/resume` | `subscriptions-resume` | required |  | write |
| POST | `/subscriptions/{id}/verify` | `subscriptions-verify` | required |  | write |

### Support

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| POST | `/support/contact` | `support-contact` | public |  | auth |
| GET | `/support/queue` | `support-queue` | required | staff: support | default |
| PATCH | `/support/queue/{id}` | `support-queue-update` | required | staff: support | default |
| GET | `/support/requests` | `support-requests-list` | required |  | default |
| POST | `/support/requests` | `support-requests-create` | required |  | write |
| GET | `/support/requests/{id}` | `support-requests-get` | required |  | default |
| GET | `/support/requests/{id}/messages` | `support-requests-messages` | required |  | default |
| POST | `/support/requests/{id}/messages` | `support-requests-messages-create` | required |  | write |

### Tags

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/tags` | `tags-list` | required |  | default |
| POST | `/tags` | `tags-create` | required |  | write |
| DELETE | `/tags/{id}` | `tags-delete` | required |  | write |
| GET | `/tags/{id}` | `tags-get` | required |  | default |
| PATCH | `/tags/{id}` | `tags-update` | required |  | write |

### Tax Saver

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| POST | `/tax-saver/documents/{id}/access` | `tax-saver-documents-access` | required |  | default |
| GET | `/tax-saver/entries/{id}` | `tax-saver-entries-get` | required |  | default |
| PATCH | `/tax-saver/entries/{id}` | `tax-saver-entries-update` | required |  | write |
| POST | `/tax-saver/entries/{id}/proofs` | `tax-saver-proofs-attach` | required |  | write |
| DELETE | `/tax-saver/entries/{id}/proofs/{file_id}` | `tax-saver-proofs-detach` | required |  | write |
| POST | `/tax-saver/entries/{id}/remove` | `tax-saver-entries-remove` | required |  | write |
| GET | `/tax-saver/settings` | `tax-saver-settings-get` | required |  | default |
| PUT | `/tax-saver/settings` | `tax-saver-settings-update` | required |  | write |
| GET | `/tax-saver/summary` | `tax-saver-summary` | required |  | default |
| GET | `/tax-saver/years` | `tax-saver-years-list` | required |  | default |
| GET | `/tax-saver/years/{year}` | `tax-saver-year-get` | required |  | default |
| PATCH | `/tax-saver/years/{year}` | `tax-saver-year-update` | required |  | write |
| GET | `/tax-saver/years/{year}/documents` | `tax-saver-documents-list` | required |  | default |
| GET | `/tax-saver/years/{year}/entries` | `tax-saver-entries-list` | required |  | default |
| POST | `/tax-saver/years/{year}/entries` | `tax-saver-entries-create` | required |  | write |
| POST | `/tax-saver/years/{year}/lock` | `tax-saver-year-lock` | required |  | write |
| POST | `/tax-saver/years/{year}/proof-pack` | `tax-saver-proof-pack-create` | required |  | export |
| POST | `/tax-saver/years/{year}/rent-receipts` | `tax-saver-rent-receipts-create` | required |  | export |
| PUT | `/tax-saver/years/{year}/sources/{kind}/{id}` | `tax-saver-source-decide` | required |  | write |
| POST | `/tax-saver/years/{year}/unlock` | `tax-saver-year-unlock` | required |  | write |

### Things I Own

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/owned-items` | `owned-items-list` | required |  | default |
| POST | `/owned-items` | `owned-items-create` | required |  | write |
| GET | `/owned-items/inventory` | `owned-items-inventory` | required |  | default |
| POST | `/owned-items/inventory/exports` | `owned-items-inventory-export` | required |  | export |
| POST | `/owned-items/inventory/exports/{file_id}/access` | `owned-items-inventory-export-access` | required |  | default |
| GET | `/owned-items/prefill` | `owned-items-prefill` | required |  | default |
| GET | `/owned-items/rooms` | `owned-items-rooms` | required |  | default |
| GET | `/owned-items/settings` | `owned-items-settings` | required |  | default |
| PUT | `/owned-items/settings` | `owned-items-settings-update` | required |  | write |
| GET | `/owned-items/summary` | `owned-items-summary` | required |  | default |
| GET | `/owned-items/track-prompt` | `owned-items-track-prompt` | required |  | default |
| POST | `/owned-items/track-prompt/dismissals` | `owned-items-track-prompt-dismiss` | required |  | write |
| GET | `/owned-items/{id}` | `owned-items-get` | required |  | default |
| PATCH | `/owned-items/{id}` | `owned-items-update` | required |  | write |
| POST | `/owned-items/{id}/back` | `owned-items-back` | required |  | write |
| POST | `/owned-items/{id}/check-ins` | `owned-items-check-in` | required |  | write |
| POST | `/owned-items/{id}/claim-packs` | `owned-items-claim-pack-create` | required |  | export |
| POST | `/owned-items/{id}/claim-packs/{pack_id}/access` | `owned-items-claim-pack-access` | required |  | default |
| POST | `/owned-items/{id}/claims` | `owned-items-claim-open` | required |  | write |
| PATCH | `/owned-items/{id}/claims/{claim_id}` | `owned-items-claim-update` | required |  | write |
| POST | `/owned-items/{id}/claims/{claim_id}/replacement` | `owned-items-claim-replace` | required |  | write |
| POST | `/owned-items/{id}/coverages` | `owned-items-coverage-add` | required |  | write |
| DELETE | `/owned-items/{id}/coverages/{coverage_id}` | `owned-items-coverage-remove` | required |  | write |
| PUT | `/owned-items/{id}/coverages/{coverage_id}` | `owned-items-coverage-update` | required |  | write |
| POST | `/owned-items/{id}/documents` | `owned-items-document-add` | required |  | write |
| DELETE | `/owned-items/{id}/documents/{file_id}` | `owned-items-document-remove` | required |  | write |
| POST | `/owned-items/{id}/end` | `owned-items-end` | required |  | write |
| POST | `/owned-items/{id}/readings` | `owned-items-reading-add` | required |  | write |
| POST | `/owned-items/{id}/repair` | `owned-items-repair` | required |  | write |
| POST | `/owned-items/{id}/schedules` | `owned-items-schedule-add` | required |  | write |
| DELETE | `/owned-items/{id}/schedules/{schedule_id}` | `owned-items-schedule-remove` | required |  | write |
| PUT | `/owned-items/{id}/schedules/{schedule_id}` | `owned-items-schedule-update` | required |  | write |
| POST | `/owned-items/{id}/services` | `owned-items-service-add` | required |  | write |
| POST | `/owned-items/{id}/services/{service_id}/void` | `owned-items-service-void` | required |  | write |
| DELETE | `/owned-items/{id}/usage/{usage_id}` | `owned-items-usage-remove` | required |  | write |

### Think Twice

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/think-twice/buddy-requests` | `think-twice-buddy-requests` | required |  | default |
| GET | `/think-twice/buddy-requests/{id}` | `think-twice-buddy-request` | required |  | default |
| POST | `/think-twice/buddy-requests/{id}/answer` | `think-twice-buddy-answer` | required |  | social |
| GET | `/think-twice/items` | `think-twice-list` | required |  | default |
| POST | `/think-twice/items` | `think-twice-create` | required |  | write |
| DELETE | `/think-twice/items/{id}` | `think-twice-remove` | required |  | write |
| GET | `/think-twice/items/{id}` | `think-twice-get` | required |  | default |
| PATCH | `/think-twice/items/{id}` | `think-twice-update` | required |  | write |
| DELETE | `/think-twice/items/{id}/buddy` | `think-twice-buddy-withdraw` | required |  | write |
| POST | `/think-twice/items/{id}/buddy` | `think-twice-buddy-ask` | required |  | social |
| PUT | `/think-twice/items/{id}/buddy/share-decision` | `think-twice-buddy-share-decision` | required |  | write |
| POST | `/think-twice/items/{id}/buy` | `think-twice-buy` | required |  | write |
| GET | `/think-twice/items/{id}/decision` | `think-twice-decision` | required |  | default |
| POST | `/think-twice/items/{id}/link` | `think-twice-link` | required |  | write |
| POST | `/think-twice/items/{id}/plan` | `think-twice-plan` | required |  | write |
| POST | `/think-twice/items/{id}/purchase` | `think-twice-purchase` | required |  | write |
| GET | `/think-twice/items/{id}/purchase-matches` | `think-twice-purchase-matches` | required |  | default |
| POST | `/think-twice/items/{id}/reopen` | `think-twice-reopen` | required |  | write |
| POST | `/think-twice/items/{id}/review` | `think-twice-review` | required |  | write |
| POST | `/think-twice/items/{id}/skip` | `think-twice-skip` | required |  | write |
| POST | `/think-twice/items/{id}/unlink` | `think-twice-unlink` | required |  | write |
| POST | `/think-twice/items/{id}/wait` | `think-twice-wait` | required |  | write |
| GET | `/think-twice/settings` | `think-twice-settings-get` | required |  | default |
| PUT | `/think-twice/settings` | `think-twice-settings-update` | required |  | write |
| DELETE | `/think-twice/settings/category-waits/{categoryId}` | `think-twice-category-wait-delete` | required |  | write |
| PUT | `/think-twice/settings/category-waits/{categoryId}` | `think-twice-category-wait-set` | required |  | write |
| GET | `/think-twice/stats` | `think-twice-stats` | required |  | default |
| GET | `/think-twice/summary` | `think-twice-summary` | required |  | default |
| GET | `/think-twice/wait-preview` | `think-twice-wait-preview` | required |  | default |

### Transactions

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/saved-filters` | `saved-filters-list` | required |  | default |
| POST | `/saved-filters` | `saved-filters-create` | required |  | default |
| DELETE | `/saved-filters/{id}` | `saved-filters-delete` | required |  | default |
| GET | `/transactions` | `transactions-list` | required |  | default |
| POST | `/transactions` | `transactions-create` | required |  | write |
| POST | `/transactions/bulk-delete` | `transactions-bulk-delete` | required |  | write |
| POST | `/transactions/bulk-update` | `transactions-bulk-update` | required |  | write |
| GET | `/transactions/search` | `transactions-search` | required |  | default |
| GET | `/transactions/transfer-suggestions` | `transfer-suggestions-list` | required |  | default |
| POST | `/transactions/transfer-suggestions/dismissals` | `transfer-suggestions-dismiss` | required |  | write |
| POST | `/transactions/transfers` | `transactions-transfer` | required |  | write |
| POST | `/transactions/transfers/convert` | `transfers-convert` | required |  | write |
| DELETE | `/transactions/transfers/{id}` | `transfers-delete` | required |  | write |
| GET | `/transactions/transfers/{id}` | `transfers-get` | required |  | default |
| POST | `/transactions/transfers/{id}/restore` | `transfers-restore` | required |  | write |
| POST | `/transactions/transfers/{id}/undo-conversion` | `transfers-undo-conversion` | required |  | write |
| DELETE | `/transactions/{id}` | `transactions-delete` | required |  | write |
| GET | `/transactions/{id}` | `transactions-get` | required |  | default |
| PATCH | `/transactions/{id}` | `transactions-update` | required |  | write |
| GET | `/transactions/{id}/attachments` | `transactions-attachments-list` | required |  | default |
| POST | `/transactions/{id}/attachments` | `transactions-attachments-add` | required |  | write |
| DELETE | `/transactions/{id}/attachments/{fileId}` | `transactions-attachments-remove` | required |  | write |
| GET | `/transactions/{id}/audit` | `transactions-audit` | required |  | default |
| POST | `/transactions/{id}/duplicate` | `transactions-duplicate` | required |  | write |
| POST | `/transactions/{id}/refunds` | `transactions-refund` | required |  | write |
| POST | `/transactions/{id}/restore` | `transactions-restore` | required |  | write |
| GET | `/transactions/{id}/transfer-counterparts` | `transactions-transfer-counterparts` | required |  | default |

### Year in Review

| Method | Path | Operation | Session | Extra | Rate policy |
|---|---|---|---|---|---|
| GET | `/year-in-review` | `year-review-overview` | required |  | default |
| GET | `/year-in-review/recaps/{period}` | `year-review-recap` | required |  | default |
| PUT | `/year-in-review/settings` | `year-review-settings-update` | required |  | write |
