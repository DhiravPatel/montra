# Montra — Data Model

PostgreSQL schema `montra`: 113 tables and `schema_migrations`, created by
`supabase/migrations/*.sql` (the only source of DDL, applied by
`cmd/migrate`). Row-level security covers every table
(`docs/RLS_POLICY_MATRIX.md`). This document explains the entities and
the invariants the code relies on. Typed queries live in
`backend/internal/store`.

Column-level detail (types, nullability, defaults, primary and foreign keys,
unique and check constraints, indexes, RLS helper and policies, runtime-role
privileges and the owning domain of every table) is generated from the
migrations into [DATA_DICTIONARY.md](DATA_DICTIONARY.md) by
`scripts/docs/gen_data_dictionary.py` (`make docs`; `make docs-check` and CI
fail when it is stale). The owning domain there comes from the Domains table
below, so a new table belongs in that table too.

## Conventions

- **IDs:** UUID primary keys (`gen_random_uuid()`), except append-only
  logs, which use identity bigints.
- **Money:**
  - Stored as `amount_minor bigint` plus an ISO 4217 `currency`
    referencing `currencies` (exponent 0–4). Totals are summed in minor
    units; there are no floats.
  - The API exchanges decimal strings and parses them exactly
    (`internal/domain/money`, fuzzed).
  - Foreign amounts keep `original_amount_minor`, `original_currency`,
    `fx_rate` (numeric), `fx_rate_source` and `fx_rate_at`.
- **Time:**
  - `timestamptz` for instants.
  - User-facing dates are `local_date` in the user's IANA timezone,
    stored with the record's `timezone`.
  - Periods (months, weeks, custom ranges) are computed in that timezone
    (`internal/domain/period`).
- **Versioning:** editable financial rows carry `version`. Edits check and
  increment it (`VERSION_CONFLICT` on mismatch), and every ledger effect
  records the version it belongs to.
- **Soft delete:** transactions are voided (`status = 'voided'`,
  `deleted_at`) with reversing ledger entries and can be restored. Other
  user data is deleted, or archived where history matters (accounts,
  categories, groups).
- **Append-only:**
  - `account_ledger_entries`, `transaction_audit_events`, `audit_events`,
    `security_events`, `group_activity_events`,
    `group_expense_revisions`, `subscription_events` and `ai_usage`
    cannot be updated or deleted by the API role.
  - The worker may delete them for retention or account deletion only.
- **Idempotency:**
  - `idempotency_keys` stores the request hash and response for financial
    creates (24 h).
  - Natural unique keys prevent duplicates: recurring
    `(rule_id, occurrence_date)`, integration
    `external_id (account, live rows)`, webhook `(provider, event_id)`,
    job `dedupe_key`, notification `(user_id, dedupe_key)`.
- **Encryption at rest (application level):** push subscriptions,
  integration tokens, webhook payloads, MFA secrets and stored provider
  credentials are sealed with the keyring (AES-256-GCM, key IDs for
  rotation, AAD bound to the row).

## Domains

| Domain | Tables | Notes |
|---|---|---|
| Platform | `currencies`, `jobs`, `job_attempts`, `outbox_events`, `idempotency_keys`, `audit_events`, `security_events` | Durable jobs and outbox (ADR-008); audit trail |
| Identity | `users`, `user_credentials`, `user_sessions`, `user_session_refresh_history`, `auth_tokens`, `mfa_factors`, `mfa_recovery_codes`, `login_attempts`, `profiles`, `user_preferences`, `dashboard_widgets`, `user_consents`, `data_exports`, `account_deletion_requests`, `push_endpoints`, `webauthn_credentials`, `webauthn_challenges`, `user_identities`, `oauth_states` | Argon2id hashes, hashed refresh/auth tokens, rotation history for reuse detection, versioned consents |
| Finance core | `financial_accounts`, `payment_methods`, `categories`, `merchants`, `merchant_aliases`, `tags`, `category_rules`, `transactions`, `transfers`, `transfer_conversions`, `transfer_pair_dismissals`, `account_ledger_entries`, `transaction_tags`, `transaction_audit_events`, `saved_filters`, `fx_rates` | Balances = opening balance + sum of ledger entries. Convert to transfer (000040, ADR-051) re-links an expense and an income as transfer legs; `transfer_conversions` keeps what they were so undo restores them; `transfer_pair_dismissals` hides dismissed suggestions (both owner-only reads, never deleted by the API role) |
| Files and imports | `files`, `file_variants`, `transaction_attachments`, `receipts`, `receipt_files`, `receipt_extractions`, `receipt_line_items`, `import_batches`, `import_rows`, `reconciliation_matches`, `reconciliation_match_items`, `account_reconciliations`, `reconciliation_candidate_sets`, `reconciliation_candidates` | Files are metadata only; bytes live in storage (Appwrite hosted, local disk in development). Reconciliation candidate sets are derived data written only by the worker (000041) |
| Social and groups | `groups`, `group_members`, `group_invitations`, `group_join_requests`, `group_expenses`, `group_expense_payers`, `group_expense_shares`, `group_expense_items`, `group_expense_item_shares`, `group_expense_comments`, `group_expense_revisions`, `settlements`, `group_disputes`, `group_activity_events`, `friend_requests`, `user_connections`, `user_blocks`, `user_mutes`, `user_contact_hashes` | Balances are derived per read from expenses and confirmed settlements; `user_contact_hashes` holds peppered hashes for contact discovery (FRND-003), matched only through a SECURITY DEFINER function |
| Communities | `communities`, `community_members`, `community_invitations`, `community_posts`, `community_post_media`, `community_comments`, `community_reactions`, `community_polls`, `community_poll_options`, `community_poll_votes`, `community_reports`, `moderation_actions`, `moderation_appeals`, `challenges`, `challenge_participants`, `challenge_progress_events` | Plain-text content; moderation actions reversible and audited |
| Planning | `budgets`, `budget_members`, `budget_allocations`, `budget_period_snapshots`, `budget_alerts`, `recurring_rules`, `recurring_occurrences`, `bills`, `subscription_detection_candidates`, `subscriptions`, `subscription_events`, `subscription_payments`, `goals`, `goal_members`, `goal_contributions`, `goal_milestones` | Budget spend computed from transactions; snapshots for closed periods |
| Think Twice | `wishlist_settings`, `wishlist_wait_tiers`, `wishlist_category_waits`, `wishlist_items`, `wishlist_price_points`, `wishlist_buddy_requests`, `wishlist_purchase_matches` | Cooling-off wishlist (000044; 000056). Private, owner-only RLS; items and price history are never deleted by the API role (removed is a status). `kept_minor` is set only while an item is `skipped` (check constraint), per currency. `rule_basis` stores how the wait was chosen, including the disclosed FX rate. The buddy reads only their request and, through the SECURITY DEFINER `montra.wishlist_shared_item`, the shared fields of that item; a trigger limits the buddy to the answer columns. `share_decision` (owner's opt-in per request) lets the buddy read only waiting, bought or skipped through the SECURITY DEFINER `montra.wishlist_shared_decision`; `buddy_deleted` marks a buddy who deleted their account (owner sees party_kind deleted). `wishlist_purchase_matches` (item, transaction, reason codes, `still_matches`, `notified_at`) stores the possible purchases found by `think_twice.match_purchases`: worker writes, owner reads; rows are kept so an alert is never repeated. `wishlist_settings.purchase_match_alerts` is the alert opt-out. `owned_item_id` links the Things I Own item tracking a bought item |
| Automation Rules | `automation_rules`, `automation_rule_versions`, `automation_runs`, `automation_applications`, `automation_changes`, `automation_suggestions`, `automation_manual_fields` | Rules that run on new (and, when asked, edited) transactions, their saved versions, apply-to-past runs, each match (application) with one change row per field (old and new value, undo state), group proposals waiting for the person, and the fields of a transaction set by hand (000057, ADR-058). Owner-only RLS; versions and applications are append-only and the API role deletes nothing. One queued or running run per person (partial unique index); one proposal per transaction and group unless withdrawn. `montra.automation_clear_cash_envelope()` lets an undo remove a Cash Drawer envelope choice a rule made, and nothing else |
| Cash Drawer | `cash_counts`, `cash_count_lines`, `cash_count_transactions`, `cash_envelopes`, `cash_envelope_moves`, `cash_envelope_assignments`, `cash_drawer_settings`, `cash_denomination_prefs` | Counts, envelopes and reminders of cash accounts (000042). Owner-only RLS; moves, count lines and count links are append-only, and the API role deletes nothing. A count's `total_minor` equals the sum of its lines (deferred constraint trigger) and each line's subtotal is value × quantity (check). Unassigned is derived (balance − envelopes), never stored, so envelopes always add up. `cash_count_transactions` role `unexplained` marks the adjustment analytics show as its own line (`analytics_daily.unexplained_minor` in the rollups) |
| Things I Own | `ownership_settings`, `owned_items`, `owned_item_events`, `owned_item_coverages`, `owned_item_documents`, `owned_item_service_schedules`, `owned_item_services`, `owned_item_usage`, `owned_item_claims`, `owned_item_claim_packs`, `owned_item_disposals`, `owned_item_reminders`, `owned_item_prompt_dismissals` | Items with a life (000047). Private, owner-only RLS; child rows carry the owner and a composite key to their item. The API role never deletes items, coverages, schedules, services, claims, claim packs, status history or reminder markers (ended items, removed coverages and voided services keep their rows). `purchase_price_minor` is the item's share of its `transaction_id`; the API keeps the shares of one transaction at or below its amount (under a row lock). `owned_item_reminders` is the worker-only sent-marker (one row per threshold). `owned_item_disposals.gift_id` is the nullable link point for the Gift Register; `item_loans.owned_item_id` and `wishlist_items.owned_item_id` now reference `owned_items` |
| My Price Book | `price_book_settings`, `price_book_products`, `price_book_capture_rules`, `price_book_points`, `price_book_fuel_fills`, `price_book_benchmarks`, `price_book_inflation_snapshots` | Prices actually paid (000048). Private, owner-only RLS; child rows carry the owner and a composite key to their product. The API role never deletes products (archived), settings or inflation snapshots (append-only). A point stores `paid_minor`, `currency`, `quantity`, `pack_size` and `pack_unit` (numeric with 3 decimals); per-unit prices are computed exactly by the API, never stored rounded. `kind` seen (price checks) is only allowed for hand-entered points. `receipt_line_item_id` and `transaction_id` are unique per product. Fuel fill-ups (`price_book_fuel_fills`, 1:1 with a fuel point) keep the odometer and full-tank flag and link the Things I Own vehicle, whose `owned_item_usage` gets the reading (source `price_book`, `source_ref` = the point). Search history scope `tracked_products` |
| Money Map | `money_maps`, `money_map_entries`, `money_map_contacts`, `money_map_requests`, `money_map_snapshots`, `money_map_access_log`; consent type `money_map_release`, notification category `money_map` | Money Map & Trusted Contact (000049, ADR-054). Owner-only RLS on every table: contacts have no table access and reach their own contact row and copy only through SECURITY DEFINER functions (`money_map_contact_rows`, `_contact_lock`, `_contact_respond`, `_contact_request`, `_contact_begin_waiting`, `_snapshot_read`, `_snapshot_log`, `_party_name`) that check the caller. Entry content, the letter, request notes and copies are AES-256-GCM ciphertext (`*_ciphertext`, `*_key_id`) under the `money_map` key purpose; only sections, live-record links (`source_type`, `source_id`) and state are clear. The release state machine lives on `money_maps` (`state`, `cycle`, check-in and waiting columns; check constraints tie them together); one request per contact per cycle (unique); revoked copies are wiped (check constraint); `purge_after` keeps a released copy 90 days after the owner's account deletion. The API role never deletes maps, contacts, copies or log rows, never inserts requests directly and only makes `manual` copies |
| Lend & Borrow | `ious`, `iou_repayments`, `iou_change_proposals`, `iou_forgivenesses`, `iou_reminders`, `item_loans`, `item_loan_change_proposals`, `lend_borrow_events`, `lend_borrow_notes` | One-to-one IOUs for money and things (000043, 000052, ADR-052). Private rows are the owner's only; shared rows are visible to the owner and the counterpart (drafts only to the owner); child rows follow their IOU; notes are author-only. Remaining amounts are derived on read (principal + simple interest − confirmed repayments − forgiven). Money moved in an account is a `lending_transfer` transaction (never income or spending); a group balance moved here is a confirmed settlement with `settlements.converted_iou_id`. An existing expense or income linked to a loan is re-typed to `lending_transfer`; each transaction links one loan or repayment side only. A confirmed shared item loan changes only through `item_loan_change_proposals` the other person accepts. History is never deleted by the API role |
| Kitty | `kitties`, `kitty_members`, `kitty_pledges`, `kitty_top_up_requests`, `kitty_contributions`, `kitty_expenses`, `kitty_expense_shares`, `kitty_entries`, `kitty_cash_counts`, `kitty_discrepancies`, `kitty_handovers`, `kitty_settlements`, `kitty_position_moves`, `kitty_close_approvals`, `kitty_events`, `kitty_holder_accounts`, `kitty_transaction_links`; `group_expenses.payer_kitty_id` | A group pool held by one member (000045, ADR-055). Active group members read the group's kitties (a draft only its creator and holder); child rows follow their kitty; personal links (holder account, transaction links) are owner-only. Cash on hand and positions are derived on read; every `kitty_entries` row keeps cash = position + advance (check constraint), so Σ positions + Σ advances = cash on hand. A kitty-paid group expense (`payer_kitty_id`) has no payer rows and is left out of group balances; a member's position moved into group balances is a `kitty_position_moves` row read by the balances as a debt with the holder. Money recorded in an account is a `kitty_transfer` transaction (never income or spending). Ledger and history are append-only for the API role |
| Gift Register | `gift_registers`, `gift_relation_amounts`, `gift_families`, `gift_events`, `gifts`, `gift_event_counts`, `gift_seasons`, `gift_season_budgets`, `gift_register_invitations`; `iou_forgivenesses.gift_record_id` (FK), `budget_alerts.gift_season_id` (FK) | Shagun & Gift Register (000046). One register per person; RLS lets the owner and the one co-editor (not blocked by each other) read and write every child row through the SECURITY DEFINER `montra.can_access_gift_register`; a trigger keeps the co-editor away from the owner and co-editor columns; the API role never deletes a register (account deletion does). Families are private contacts, never Montra users. Gifts are given or received, cash or an item (estimated value), one currency each, with `added_by_user_id` ("a former editor" once that person is neither owner nor co-editor), `linked_transaction_id`, `iou_forgiveness_id` (Lend & Borrow, linked both ways) and the nullable `owned_item_id` link point for Things I Own. Envelope numbers are unique per event among gifts that are not voided. Gifts are voided (`voided_at`, `voided_by`, `void_reason`), never deleted, and restorable; a voided gift counts nowhere but stays in the history (000053). The co-editor is invited (`gift_register_invitations`, one pending per register) and gets access only when they accept through the SECURITY DEFINER `montra.accept_gift_register_invitation`; they leave at once through `montra.leave_gift_register`. Season alerts (80 % / 100 %) are `budget_alerts` rows with `gift_season_id` and `currency` (000053; `gift_season_alerts` was moved over and dropped), one per person who can open the register, kept to them by the restrictive policy `app_gift_season_access`. Gift photos (`gift_photo`) are readable by the owner and co-editor (`montra.can_view_gift_photo`) |
| Loans & EMI Planner | `loans`, `loan_events`, `loan_installments`, `loan_lender_rows`, `loan_installment_links`, `loan_timeline`, `loan_reminders`, `loan_planner_presets` | Loans beside the ledger (000058, ADR-059). Private, owner-only RLS; child rows reference their loan with composite `(loan_id, user_id)` keys. `annual_rate_ppm` is the annual rate in parts per million of 1; amounts are minor units in the loan's (its liability account's) currency; `lender_ref` keeps at most 4 letters or digits. `loan_installments` is the current schedule, regenerated in the same transaction as every change to the terms or events (`schedule_version`) and the only loan table the API role may delete from. Events are voided, links removed (`removed_at`), lender tables kept per `revision`, the timeline append-only; `loan_reminders` is the worker-only sent-marker (one row per installment and kind, or per schedule version). Links never change a balance. `loan_planner_presets.card_terms` holds the APR and minimum-due rule entered per credit card. Notification category and search history scope `loans` |
| Credit Card Manager | `credit_cards`, `card_statements`, `card_statement_revisions`, `card_fees`, `card_emis`, `card_reminders` | Cards built on the existing credit-card accounts (000060, ADR-061): `credit_cards` is keyed by `financial_accounts.id` (the limit, statement day, due day and last 4 digits stay on the account) and every other table references it with a composite `(account_id, user_id)` key. Private, owner-only RLS; a card can only be created for the caller's own `credit_card` account. `apr_ppm` is the APR in parts per million of 1; the minimum-due rule (`min_due_percent_bp`, `min_due_floor_minor`) is for the debt-free planner only. Cycles and totals are computed on read, never stored. `card_statements` keeps the current values (one live statement per card and statement date, voided ones kept) and `card_statement_revisions` every version (append-only). `card_fees` tags a transaction (removed tags keep `removed_at`); `card_emis` links a purchase to its one loan (unique per transaction; `loan_id` references `loans`). `card_reminders` is the worker-only sent-marker (one row per card, kind and statement date). The API role never deletes. Notification category and search history scope `cards` |
| Reimbursement Claims | `reimbursement_settings`, `reimbursement_payers`, `reimbursable_expenses`, `reimbursement_claims`, `reimbursement_claim_items`, `reimbursement_claim_payments`, `reimbursement_claim_events`, `reimbursement_claim_packs`, `reimbursement_claim_reminders`; `transactions.claim_reimbursed_minor`, `transactions.claim_settled_minor`, `analytics_daily.claim_reimbursed_minor` | Work expenses claimed back (000059, ADR-060). Owner-only RLS; child rows reference their claim with composite `(claim_id, user_id)` keys. A live claim item (not released by a rejection or a cancelled claim) holds its expense: a unique partial index keeps an expense in one live item. Items store the claimable amount in the expense currency, the entered rate and the claim amount; approved and reimbursed amounts per item. A payment is a `reimbursement` transaction whose `claim_settled_minor` settles claims (never income or spending; the rest is other income); an expense's `claim_reimbursed_minor` is what employers paid back of it, subtracted from spending in the net view. A guard trigger keeps a claimed expense or a claim payment from changing amount, currency, type or status. The API role never deletes claims, payments, history, packs or reminder markers; only a draft's items. Packs are `claim_pack` files with signed downloads only |
| Investments & Net Worth | `investment_holdings`, `investment_flows`, `investment_values`, `investment_settings`, `investment_reminders`, `net_worth_snapshots`; notification category `investments`, search scope `holdings` | Holdings beside the ledger with manual values (000061, 000061_2, 000076, ADR-062). A renewal is a new holding with `renewed_from_id`; flows can link one transaction each (unique live link); values are amounts or quantity × unit price. `net_worth_snapshots` holds one row per user, date and currency whose `total_minor` equals its parts (check constraint); `counted_in_account` keeps a holding out of the holdings part when its linked account already stands for it. Owner-only RLS; the API role may write snapshots only for the current day (±1 day), so past days are history; deleted with the account. |
| Cash-flow Forecast | `forecast_settings`, `forecast_account_settings`, `forecast_planned_items`, `forecast_low_alerts`, `forecast_alert_runs`; notification category `forecast` | Only what the person enters and the alert markers (20261119000077, ADR-069): the forecast itself is computed on request and never stored. `forecast_settings` holds the horizon (30, 60 or 90, check constraint), include pending and the two opt-in alerts; `forecast_account_settings` the spending flag, buffer (≥ 0) and default-account flag per account (replaced as a whole on save). `forecast_planned_items` are one-off expected incomes or expenses (status open, done or removed; `done_at`/`removed_at` match the status; `transaction_id` only when done, unique). `forecast_low_alerts` stores announced low-stretch spans per account, `forecast_alert_runs` the last local day the daily pass ran. Owner-only RLS; a planned item or option may point only at the person's own account and a link only at their own transaction; the API role never deletes planned items or settings and only reads the markers. Deleted with the account. |
| Insurance Tracker | `insurance_policies`, `insurance_policy_terms`, `insurance_premium_payments`, `insurance_policy_documents`, `insurance_claims`, `insurance_claim_documents`, `insurance_cover_targets`, `insurance_settings`, `insurance_reminders`; notification category `insurance`, search scope `policies`, file purpose `insurance_document` | Policies with numbered terms (20261119000078, ADR-070). `ref_last4` keeps at most 4 letters or digits (check constraint), never the policy number. Due dates are computed from the current term (`first_due_on`, `frequency`, `end_on`); in grace and lapsed are computed, only a recorded end is stored. A payment links one of the person's transactions to one due date (one live payment per due date and per transaction, unique partial indexes) and counts only while that transaction is posted and not deleted. Renewals add a term; payments keep their term number. Owner-only RLS; the API role never deletes terms, payments or settings and only reads reminder markers; a payment or claim may point only at the person's own transaction and a document only at their own `insurance_document` file; deleting a policy cascades to its terms, payments, claims and document links. Deleted with the account. |
| Quick Add | `quick_add_templates`, `quick_add_settings`, `quick_add_suggestion_dismissals` | Templates of frequent transactions (20261119000079, ADR-071): type, account (and destination account of a transfer, both foreign keys and both the owner's own, checked by RLS), category, merchant, payment method and tag IDs (no foreign keys: checked whenever read or used, so a deleted or archived one marks the template "needs fixing"), description, notes and an optional amount in minor units of the account's currency; `pinned_position` 1-8, unique per person (deferred), `usage_count`, `last_used_at`, `version`. `quick_add_settings.pins_version` versions the whole pinned list (row-locked on every pin change). Dismissals (type, merchant, category, amount, currency) are permanent: the API role cannot update or delete them, nor delete the settings row. Owner-only RLS; in the data export and deleted with the account. |
| Shopping Lists | `shopping_lists`, `shopping_list_members`, `shopping_list_items`, `shopping_list_change_notices` | Shared shopping lists (20261119000080, ADR-072). A list has one owner and one currency; it is shared with friends (`shopping_list_members`, valid only while still friends and not blocked; deleted by triggers on unfriend and block) and optionally one group (`group_id`, live membership). RLS on lists, members and items is `montra.shopping_list_access(list, user)`; a guard trigger keeps settings, sharing and the owner the owner's, another keeps ticks in the ticker's name and product links to the linker's own Price Book (composite foreign key to `price_book_products (id, user_id)`). Items keep a typed estimate and the stored last-price estimate (`auto_estimate_minor`, `auto_price_on`, `auto_detail` with the exact per-unit fraction), the tick (`ticked_at`, `ticked_by`, kept `ticked_by_name`), the price paid and the Price Book point it created. `transaction_id` and `group_expense_id` are unique (one purchase per list and list per purchase). `shopping_list_change_notices` is the worker's 30-minute batching marker. In the data export (members' copy as "shared with me") and removed with the owner's account. |
| Money Health Check | `health_check_settings`, `health_check_liquid_accounts`, `health_check_essential_categories`, `health_check_activity`, `health_check_snapshots`; notification category `health_check` | The measures are computed on request and never stored (20261119000081, ADR-073); these tables keep the person's choices and the snapshots. `health_check_settings` holds only the thresholds the person changed (jsonb, validated by `domain/healthcalc`), the liquid-account source (default or chosen), hidden measures (subset of the eight keys, check constraint), the opt-in monthly notice and a version. `health_check_liquid_accounts` (own asset accounts only, by RLS) and `health_check_essential_categories` (own categories) are replaced as a whole on save. `health_check_activity` records the first and last open (the opt-in to monthly snapshots). `health_check_snapshots` are immutable (an update trigger refuses every change): one per person per local month (`kind` monthly, `period_month` the 1st, unique) and at most one manual per local day (unique `(user_id, taken_on)`), with the headline and every measure's figures, bands, thresholds, formulas, aggregate inputs and periods as jsonb, never the records. Owner-only RLS; the API role inserts only manual snapshots, never deletes settings or snapshots. In the data export and deleted with the account. |
| Weekly Review | `weekly_reviews`, `weekly_review_task_marks`, `weekly_review_settings`; notification category `weekly_review` | The tasks are computed on request from the person's records and never stored (20261119000082, ADR-074). `weekly_reviews` holds one finished review per person and week (unique `(user_id, week_start)`; `week_end = week_start + 6` and `week_starts_on` = its weekday, check constraints) with the time zone, the finish time, the snapshot of the tasks shown (`tasks` jsonb `[{code, count, status}]`), how many were still open and the optional private note (1–1000 characters); an update trigger refuses every change except the note, `note_updated_at`, `version` and `updated_at`. `weekly_review_task_marks` keeps, per person, week start and task code, when the task was first seen with something to do and whether it is marked "not this week" (rows older than ten weeks are removed by `weekly_review.reminders`). `weekly_review_settings` holds the opt-in reminder (weekday 0–6, minute of the day on a quarter hour), the week it was last sent for and a version. Owner-only RLS; the API role never deletes reviews, marks or settings. In the data export and deleted with the account. |
| Tax Saver Tracker (India) | `tax_saver_settings`, `tax_saver_years`, `tax_saver_entries`, `tax_saver_entry_proofs`, `tax_saver_sources`, `tax_saver_documents`, `tax_saver_reminders` | Deductions per Indian financial year (000063, ADR-064). Private, owner-only RLS. `fy_start` is the start year (2026 = FY 2026-27). Entries are INR minor units keyed on stable categories (never section numbers), dated inside their year (check constraint), with `checkup_for` only on preventive check-ups and `donation_eligibility` (50/100) only on donations; `reference_last4` keeps at most 4 letters or digits; removed entries keep their rows (`removed_at`); a transaction backs one live entry (partial unique index). Proofs link the owner's `tax_proof` files (the only table the API role deletes from). `tax_saver_sources` holds the first-time confirm/ignore decision per loan or holding; `tax_saver_years.locked_snapshot` keeps the pulled amounts of a locked year. `tax_saver_documents` (append-only) are rent receipts and proof packs (file purpose `tax_saver_export`). `tax_saver_reminders` is the worker-only sent-marker per year and month. The limits tables are versioned JSON in the backend, not rows. Notification category `tax_saver`, search history scope `tax_entries` |
| Import from Splitwise | `splitwise_import_batches`, `splitwise_import_rows`; function `montra.splitwise_batch_change` | A Splitwise group export (file purpose splitwise_import) brought into a group (000062 and its follow-up, ADR-063). A batch is `draft → imported → undone`, or `discarded`; the parsed file lives in `parsed` only while a draft (check constraint), `summary` freezes the preview at import time. The file's SHA-256 is unique per group while imported; each written record has an import row whose fingerprint is unique per group while active (undo deactivates it). The records themselves are ordinary `group_expenses` (exact split) and confirmed `settlements`; undo deletes / voids them. Members of the group read batches and rows; only group admins insert or update them; the API role deletes nothing. `splitwise_batch_change` (SECURITY DEFINER, admins only) says whether any record of a batch was changed since import |
| Platform features | `notifications`, `notification_preferences`, `notification_deliveries`, `integration_connections`, `integration_sync_runs`, `integration_webhook_events`, `ai_conversations`, `ai_messages`, `ai_usage`, `insights`, `insight_feedback`, `insight_mutes`, `reports`, `scheduled_reports`, `analytics_daily`, `analytics_rollup_state` (daily rollups recomputed from the ledger by `analytics.rollup`; worker-only writes), `search_history`, `search_index_state` (`search.index` watermark and health), `support_requests`, `support_messages`, `product_analytics_daily` (aggregate counters, no user column) | One delivery row per notification and channel; webhook inbox write-only for the API role |

## Core relationships

```mermaid
erDiagram
  users ||--|| profiles : has
  users ||--|| user_preferences : has
  users ||--o{ financial_accounts : owns
  financial_accounts ||--o{ transactions : holds
  transactions ||--o{ account_ledger_entries : "posts / reverses"
  transactions }o--o| categories : categorized
  transactions }o--o| merchants : at
  transactions }o--o{ tags : tagged
  transactions |o--o{ transactions : "refunds / reimbursements"
  transfers ||--|{ transactions : "two legs (+ fee)"
  transfers ||--o| transfer_conversions : "converted from"
  groups ||--o{ group_members : has
  groups ||--o{ group_expenses : records
  group_expenses ||--o{ group_expense_payers : paid_by
  group_expenses ||--o{ group_expense_shares : split_into
  groups ||--o{ settlements : settles
  group_expenses |o--o{ transactions : "linked personal records"
  settlements |o--o{ transactions : "linked personal records"
  recurring_rules ||--o{ recurring_occurrences : schedules
  recurring_occurrences |o--o| transactions : posted_as
  budgets ||--o{ budget_allocations : allocates
  goals ||--o{ goal_contributions : receives
  users ||--o{ wishlist_items : wishes
  wishlist_items ||--o{ wishlist_price_points : "price history"
  wishlist_items ||--o| wishlist_buddy_requests : "asks one buddy"
  wishlist_items ||--o{ wishlist_purchase_matches : "possible purchases"
  wishlist_items |o--o| transactions : "linked purchase"
  wishlist_items |o--o| goal_contributions : "planned from kept"
  import_batches ||--o{ import_rows : contains
  import_rows |o--o| transactions : creates
  receipts |o--o| transactions : linked
  integration_connections ||--o{ integration_sync_runs : syncs
  users ||--o{ ious : "owns / shares"
  ious ||--o{ iou_repayments : "repaid by"
  ious ||--o{ iou_forgivenesses : forgiven
  ious }o--o| transactions : "lending_transfer"
  settlements |o--o| ious : "converted_to_iou"
  users ||--o{ item_loans : "lends / borrows"
  users ||--o{ owned_items : owns
  owned_items |o--o| transactions : "price share of"
  owned_items ||--o{ owned_item_coverages : "covered by"
  owned_items ||--o{ owned_item_services : "serviced"
  owned_items ||--o{ owned_item_claims : "claims"
  owned_items ||--o| owned_item_disposals : "end of life"
  item_loans |o--o| owned_items : "lends"
  users ||--o{ price_book_products : tracks
  price_book_products ||--o{ price_book_points : "priced at"
  users ||--o{ shopping_lists : owns
  shopping_lists ||--o{ shopping_list_items : has
  shopping_lists ||--o{ shopping_list_members : "shared with"
  price_book_points |o--o| receipt_line_items : "from"
  price_book_points |o--o| transactions : "from"
  price_book_points ||--o| price_book_fuel_fills : "fill-up"
  price_book_products |o--o| owned_items : "fuels"
  wishlist_items |o--o| owned_items : "tracked as"
  financial_accounts ||--o{ cash_counts : counted
  cash_counts ||--o{ cash_count_lines : "notes and coins"
  cash_counts ||--o{ cash_count_transactions : "resolved by"
  financial_accounts ||--o{ cash_envelopes : "split into"
  cash_envelopes ||--o{ cash_envelope_moves : moves
  transactions ||--o| cash_envelope_assignments : "paid from"
```

## Invariants the code relies on

- **Ledger:**
  - Pending and posted transactions affect balances; drafts and voided
    ones do not (`ledger.AffectsBalance`).
  - An edit that changes the amount, date, account or the balance effect
    writes a reversing entry for the old version and a posting for the
    new one.
- **Transfers:** a transfer's legs (and fee) are voided and restored as a
  unit. Transfers never count as income or spending.
- **Converted transfers** (ADR-051, 000040): converting an expense and an
  income changes only their `type` (to `transfer`), `transfer_id`,
  category (cleared) and `version`; ledger entries, amounts, dates,
  accounts and import fingerprints never change, so balances are equal
  before and after. Each leg is in at most one active conversion (partial
  unique indexes). Undo restores the recorded type and category and sets
  `transfers.status = 'unconverted'`; an unconverted transfer can no
  longer be voided or restored (`transfer_unconverted`).
- **Automation Rules** (000057): every changed field has its old and new
  value and the rule version; undo restores the old value only while the
  field still holds the rule's value, no later rule change to it is in
  effect and the person has not set it by hand since. A rule run never
  covers more than 50,000 transactions.
- **Cash Drawer** (000042): a count's total equals Σ value × quantity of
  its lines; after resolving with `unexplained` the balance as of the
  count's day equals the total. Envelope balances plus Unassigned equal the
  account balance by construction (Unassigned is derived); moves are
  zero-sum, inside one account (composite foreign keys) and never
  transactions.
- **Refunds:** refunds and reimbursements cannot exceed the original's
  remaining amount, and a voided original rejects new ones.
- **Group records:**
  - A group expense or settlement creates linked personal records for the
    payer or parties.
  - Those records are changed only through the group (or by the worker
    as `system`) and are visible only to their owner (ADR-036; RLS
    narrowed in 000016).
- **Recurring:** one occurrence per rule and date, and at most one posted
  transaction per occurrence (ADR-026). An edit whose dates are unchanged
  keeps occurrences the user adjusted (`overrides`: postponed or own
  amount); a date change regenerates open future occurrences from today.
- **Jobs:** `dedupe_key` means "at most once ever" (unique across completed
  jobs too); `jobs.Spec.CoalesceQueued` instead skips an enqueue only
  while an equal job is still queued (debounced re-evaluations such as
  `budgets.evaluate`).
- **Stored reconciliation candidates** (`reconciliation_candidate_sets`,
  `reconciliation_candidates`, 000041) are never a source of truth: a set
  is served only while its `input_hash` (SHA-256 of every matcher input)
  and `algo_version` equal those of the current records, so a stale set is
  never read; the API role cannot write them.
- **Push endpoints** carry the session that registered them; revoking a
  session deletes them (trigger), so a shared browser never keeps a
  previous user's pushes.
- **Support threads:** `support_messages` (requester or staff; RLS checks
  the author's role).
- **Subscription payments:** `subscription_payments` holds the payment
  links in force (one subscription per transaction, unique
  `transaction_id`); `subscription_events` stays the append-only history
  (`payment_recorded` / `payment_unlinked`).
- **Merges:** merging categories or merchants re-points every reference,
  including budget filter arrays (`budgets.excluded_category_ids`,
  `budgets.merchant_ids`, which have no foreign keys) and pending
  subscription detections, and keeps `merged_into_id` one hop long.
  Transaction filters on a merged ID resolve to its target.
- **Category rules:** amount bounds are stored with their currency
  (`category_rules.amount_currency`) and match only transactions in that
  currency.
- **Optimistic concurrency:** `version` on accounts, payment methods,
  categories, category rules, tags, merchants, transactions, budgets,
  bills, recurring rules, subscriptions and goals; updates and
  lifecycle actions that receive a stale version answer
  `VERSION_CONFLICT`.
- **Integrations:** a provider item maps to at most one live transaction
  per account. Voided items are never re-created (ADR-048).
- **Deletion:** account deletion runs in the worker after the grace
  period. User-owned rows cascade from `users`; storage objects are
  deleted through file deletion jobs.
