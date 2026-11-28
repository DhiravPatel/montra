# Montra — New Feature Specification (Wave 4)

Status: In progress (started 2026-11-21) · Owner: Product
Scope: 6 new non-AI features that turn the records Montra already holds
into foresight and routine: a cash-flow forecast, an insurance register, a
transparent health check, a weekly review, one-tap entry and shopping lists.

This document describes **product behaviour only**: what a person can do,
flows, states, rules, edge cases, notifications, privacy and acceptance
criteria. Architecture, endpoints and schema are left to engineering.

---

## 0. Rules that apply to every feature

Every rule in `PENDING_FEATURE.md` §0 and `WAVE3_FEATURES.md` §0 applies
unchanged: free with no paid tier; private by default (404, never 403); no
bank linking, and never a password, PIN, OTP, CVV or a full card, account or
policy number; exact money in integer minor units, currencies never added
together; **no AI**; notifications carry no amounts, merchants, item or
person names; honest loading, empty, error, success and permission-denied
states; history is kept; idempotent creates and versioned edits; every new
record is in the data export and removed on account deletion; English and
Hindi; 200 % text, high contrast, reduced motion and screen readers;
calculations are shown; estimates are labelled; nothing is advice.

All screens follow `docs/DESIGN_SYSTEM.md` (design system v2).

### Feature list and build order

| # | Feature | One line | Size | Depends on |
|---|---|---|---|---|
| 1 | **Cash-flow Forecast & Safe to Spend** | Day-by-day projected balances from what is already scheduled, low-balance warnings, and a "safe to spend" figure. | L | Accounts, Bills, Recurring, Subscriptions, Loans, Cards, Investments |
| 2 | **Insurance Tracker** | Policies, premiums and renewals, cover totals against the person's own targets, and a claims log. | M | Transactions, Calendar, Tax Saver, Money Map |
| 3 | **Quick Add** | Templates and pinned favourites that record a frequent transaction in one tap. | S | Transactions |
| 4 | **Shopping Lists** | Lists with estimated totals from the Price Book, shared with friends or a group, that end as one recorded purchase. | M | Price Book, Friends, Groups |
| 5 | **Money Health Check** | A transparent checklist of measures computed from the person's own records, each with its formula and history. | M | 1, 2, Budgets, Bills, Loans, Cards |
| 6 | **Weekly Review** | A guided weekly tidy-up that lists what needs attention, links to it, and keeps a streak. | M | 1, every feature it lists |

Order: **1, 2, 3, 4 in parallel → cross-feature wiring → 5, 6.**

Requirement prefixes: `FCST`, `INS`, `QADD`, `SHOP`, `HLTH`, `REV`.

---

## 1. Cash-flow Forecast & Safe to Spend

**What a person can do.** See, for each account and each currency, the
projected balance for every day of the next 30, 60 or 90 days, built only
from what Montra already knows, and one figure that answers "how much can I
spend before money next comes in?".

**What the forecast is built from** (each line names its source and links to
it):
- today's tracked balance (pending transactions included or not: a toggle);
- unpaid bills and recurring rules (income and expense) on their due dates;
  an overdue unpaid bill counts today;
- subscription renewals; loan EMIs; credit card statement dues as recorded;
  SIP instalments and deposit maturities; insurance premiums (once the
  Insurance Tracker exists);
- **planned items** the person adds by hand: a one-off expected income or
  expense with a date, an amount, an account and a label ("bonus", "school
  fees"). A planned item is not a transaction and never changes a balance;
  when the real transaction is recorded the person marks the item done (or
  links it), and it leaves the forecast. Planned items past their date stay
  listed as "did this happen?" until marked done or removed.

**Rules.**
- R1 Deterministic: the same records give the same forecast. No trend
  guessing, no AI, no "typical spending" added on top. The screen says
  plainly: "Only scheduled and planned items are counted; everyday spending
  is not predicted."
- R2 An item whose amount varies (a bill with no fixed amount) uses the last
  paid amount and is labelled "estimate, last amount"; with no history it is
  listed as "amount unknown" and excluded from the totals, and the screen
  says how many were excluded.
- R3 Currencies and accounts stay separate. A transfer rule moves money
  between two forecast lines on the same day.
- R4 Each account can have a **buffer** (a balance the person does not want
  to go below; default 0). A **low day** is a day the projected balance is
  under the buffer. Liability accounts (cards, loans) are shown but have no
  buffer.
- R5 **Safe to spend** per currency = sum of today's balances of the
  accounts the person chose as "spending accounts" − scheduled and planned
  outflows from those accounts up to (not including) the next scheduled or
  planned income into them, − their buffers. With no income scheduled in the
  horizon, the window is the horizon and the screen says so. A negative
  result is shown as "Short by X before <date>", never as a negative
  allowance. The formula, the window and every counted item are expandable.
- R6 What-if: any line can be switched off, and a hypothetical item added,
  to see the effect; nothing is saved by a what-if.
- R7 The forecast is computed on request and also once a day for alerts.

**Screens.** Forecast (chart of projected balance per account with the
buffer line, a day-by-day table that is the chart's accessible equivalent,
the lowest point, low days, the list of counted items grouped by week, the
list of excluded items); Planned items (list, add, edit, mark done, link to
a transaction, remove); Forecast settings (horizon, spending accounts,
buffers, include pending, alerts). Dashboard widget "Safe to spend" on web
and mobile. A "Low balance ahead" row on the planning calendar.

**Notifications.** Optional (off by default): "A balance may run low in the
coming days" at most once per account per low stretch; and "A planned item's
date has passed" once per item. No amounts or names.

**Edge cases.** No accounts → empty state that links to Accounts. An account
archived mid-horizon drops out with its items. A rule ending inside the
horizon stops on its end date. An EMI on a closed loan is not counted. A
card due with no statement recorded is "amount unknown". Time zone: days are
the person's local days.

**Acceptance.** The projected balance on any day equals today's balance plus
the counted items up to that day, to the paisa; every counted item appears
once (a bill generated by a recurring rule is not counted twice; a card EMI
that is also a loan is counted once); switching an item off changes exactly
the days from its date on; safe to spend matches R5 on worked examples;
planned items are exported and deleted with the account; another person's
planned item answers 404.

---

## 2. Insurance Tracker

**What a person can do.** Keep every policy in one place, know what is due
and what expires, see how much cover is on record, and log claims.

**A policy has:** kind (term life, savings-linked life, health, personal
accident, critical illness, motor, home, travel, other), a label, the insurer
(a label), the last 4 characters of the policy number only, who is covered
(labels), the cover amount (sum insured) and currency, premium amount and
frequency (once, monthly, quarterly, half-yearly, yearly), start and end
dates, the next premium date, grace days, the nominees (labels), an agent or
helpline contact (label and phone), notes, attached documents (existing
files), and a status: active, in grace, lapsed, matured, surrendered,
claimed out, closed. Motor policies can link to a vehicle in Things I Own;
health policies can record a top-up and a room-rent note as text.

**Rules.**
- R1 Montra never stores a full policy number, never contacts an insurer and
  never recommends a product or an amount of cover.
- R2 Premium schedule: due dates follow the frequency from the first due
  date to the end date. A premium is **paid** when the person links a
  transaction (or records the expense from the due row, prefilled). Paying
  advances the next due date. Unpaid past the due date → "in grace" until
  grace days pass → "lapsed (as recorded)"; the person can reinstate it.
- R3 Renewal: yearly-renewed policies (health, motor, home, travel) roll to
  a new term with "Renew": new dates, new premium and cover, history kept.
- R4 **Cover on record** per currency: total life cover (term + savings-
  linked, active or in grace) and total health cover, never added across
  currencies. The person may set their **own target** for each; the screen
  then says "target met" or "below your target by X". With no target, no
  judgement is shown.
- R5 Claims log per policy: date, what for (text), amount claimed, amount
  settled, status (filed, in review, settled, partly settled, rejected,
  withdrawn), documents. A settled claim can link to the income transaction.
- R6 Total premiums per year per currency are shown with their formula.

**Connections.** Planning calendar (premium due, policy ends); the cash-flow
forecast (premium outflows); Tax Saver (a paid premium offers "add to Tax
Saver" under the matching section; never added automatically); Money Map
(policies listed by label, kind and insurer, never the number); search;
dashboard widget "Premiums coming up"; export and deletion.

**Notifications.** Premium due in 30, 7 and 1 days, in grace, policy ends in
30 days: each once, each can be turned off, none names the insurer or
amount.

**Edge cases.** Single-premium policy has no schedule after payment. A
policy with no end date (whole life) never "ends". Changing frequency keeps
paid history and rebuilds future dues. Deleting a policy asks for
confirmation and keeps linked transactions untouched. A linked transaction
that is voided un-pays the premium.

**Acceptance.** Due dates match the frequency on month-end and leap-day
cases; status transitions follow R2 exactly; cover totals match R4; a
premium cannot be paid twice by the same transaction; documents respect file
ownership; another person's policy answers 404; everything is exported and
deleted with the account.

---

## 3. Quick Add

**What a person can do.** Record the things they add again and again with
one tap.

- **Templates.** Save any transaction as a template from its detail page, or
  create one from scratch: type (expense, income, transfer), account(s),
  category, merchant, payment method, tags, note and an **optional** amount.
- **Favourites.** Pin up to 8 templates; reorder them. They appear as a row
  on Home (web and mobile) and at the top of the add-transaction screen.
- **Use.** Tapping a favourite with an amount records the transaction dated
  today immediately, and shows a confirmation with **Undo** (which voids
  it) for a few seconds and a link to edit. A template without an amount
  opens a small sheet asking only for the amount. "Open in the full form"
  is always available.
- **Suggestions.** When the same merchant, category and amount were recorded
  at least 3 times in the last 60 days and no template matches, Montra
  offers "Save as a favourite?". Deterministic; dismissing hides that
  suggestion for good.

**Rules.**
- R1 A one-tap add is an ordinary transaction: it runs rules and automation,
  counts in budgets, and is idempotent (a double tap records once).
- R2 A template that points at an archived account, a deleted category or a
  removed payment method is marked "needs fixing" and cannot one-tap until
  fixed; it still opens the full form with the valid parts.
- R3 Fair use: 100 templates per person. Usage count and last-used date are
  kept; the list can sort by most used.
- R4 Templates are private to the person, exported and deleted with the
  account. A template never stores anything a transaction could not.

**Acceptance.** One tap creates exactly one transaction equal to creating it
by hand with the same fields; Undo voids it and budgets return to their
previous figures; reorder and pin limits hold under concurrent edits
(versions); suggestions follow the stated rule; another person's template
answers 404.

---

## 4. Shopping Lists

**What a person can do.** Plan a shop, see roughly what it will cost, tick
things off in the store alone or with others, and finish with the purchase
recorded once.

- **Lists.** A name, optional store, optional planned date, a currency, an
  optional linked budget. States: open, shopping, done, archived.
- **Items.** Name, quantity and unit, optional note, optional link to a
  Price Book product. The **estimate** for a linked item is its last price
  paid (per unit × quantity), labelled "estimate, last price" with the date;
  the person can type their own estimate instead. Unlinked items have an
  estimate only if typed. Typing a name offers matching Price Book products
  and items from earlier lists.
- **Totals.** Estimated total (how many items have no estimate is stated),
  ticked total, and, with a linked budget, "left in <budget> this period"
  beside it. Estimates are never sent to a budget.
- **Sharing.** Share a list with friends or with a group: members can add,
  edit and tick items; the owner manages members; each tick shows who made
  it. Changes by others appear on refresh and on a short poll while the list
  is open. Conflicting edits are resolved by version (the later editor sees
  the newer state and re-applies).
- **Finish.** "Record the purchase" opens a prefilled expense (store as
  merchant, the amount typed from the bill, the list's category), or a
  group expense when the list is shared with a group. For items linked to
  the Price Book the person can enter the price paid, which adds a price
  point. The list becomes done and links to the transaction; unticked items
  can be carried to a new list.
- **Reuse.** Duplicate a list; mark a list as "usuals" to start new lists
  from it.

**Rules.** R1 A list never changes a balance until a purchase is recorded.
R2 Fair use: 200 open items per list, 50 open lists. R3 A member who leaves
(or is removed, unfriended, blocked or leaves the group) loses access at
once; their past ticks keep the name label. R4 Notifications: "A shopping
list was shared with you" and, optionally, "A shared list changed": no item
or store names. R5 Exported and deleted with the owner's account; a member's
export contains the lists shared with them as "shared with me".

**Acceptance.** Estimates follow the rule and update when a newer price is
recorded; totals are exact; two people ticking at once lose no tick;
non-members get 404; recording the purchase creates exactly one transaction
even on retry; price points created at finish match the entered prices.

---

## 5. Money Health Check

**What a person can do.** See a short checklist of measures of their own
money, each with its number, how it was worked out, and how it has moved,
and decide for themselves what matters.

**Measures** (base currency only; other currencies are listed as "not
included", and each measure says "not enough data" rather than guessing):

| Measure | Formula | Default bands |
|---|---|---|
| Cushion | balances of accounts marked liquid ÷ average monthly essential spending over the last 3 full months | ≥ 6 months good · 3 to 6 watch · < 3 attention |
| Savings rate | (income − spending) ÷ income, last 3 full months | ≥ 20 % · 10 to 20 % · < 10 % |
| Debt load | monthly EMIs + card minimum dues ÷ average monthly income | ≤ 30 % · 30 to 40 % · > 40 % |
| Card utilization | total outstanding ÷ total limits | ≤ 30 % · 30 to 50 % · > 50 % |
| Budgets kept | budgets within limit ÷ budgets, last 3 closed periods | ≥ 80 % · 50 to 80 % · < 50 % |
| Bills on time | bills paid on or before the due date ÷ bills due, last 3 months | ≥ 95 % · 80 to 95 % · < 80 % |
| Cover on record | an active health policy and an active life policy are recorded | both · one · none |
| Records up to date | days since the last transaction, share of uncategorized transactions in 30 days | ≤ 7 days and ≤ 5 % · otherwise watch · > 30 days attention |

**Rules.**
- R1 No hidden score. The headline is "x of y measures in the good band",
  and every measure shows its formula, its inputs with links, and the band
  thresholds.
- R2 The bands are common rules of thumb, stated as such, and the person can
  change every threshold, choose which accounts are liquid and which
  categories are essential, and hide a measure. Nothing tells the person
  what to do; each measure only links to the place where its inputs live.
- R3 A snapshot is saved on the 1st of each month (and on demand, at most
  once a day), so each measure has a history line. Snapshots store the
  figures, not the underlying records.
- R4 Optional notification: "Your monthly health check is ready" (off by
  default).

**Acceptance.** Each measure equals its formula on worked examples, to the
stated rounding; "not enough data" appears exactly when an input is missing;
changing a threshold changes only the band; snapshots are immutable,
exported and deleted with the account.

---

## 6. Weekly Review

**What a person can do.** Spend five minutes a week bringing their records
up to date, guided by a list of what actually needs attention.

- **The review.** Each week (the person's week start) a review opens with
  tasks computed from their records, each with a count and a link straight
  to the right place with the right filter: transactions without a category;
  pending transactions older than 7 days; receipts waiting to be reviewed;
  possible transfers to confirm; possible duplicates; bills due in the next
  7 days and overdue bills; budgets over or close to the limit;
  subscriptions renewing this week; goals behind their pace; IOUs waiting
  for confirmation; draft claims; planned items whose date has passed; low
  days in the forecast. A task with nothing to do is not shown.
- **Doing it.** A task ticks itself when its count reaches zero; the person
  can also mark it "not this week". The review shows the week in numbers
  (spending and income against the week before, the three largest
  categories, the largest transaction) inside the app only.
- **Finishing.** "Finish review" records it with a snapshot of the counts
  and an optional private note. Weeks finished in a row make a **streak**;
  a missed week resets it without comment. Past reviews are listed.
- **Reminder.** Optional, on a chosen weekday and time: "Your weekly review
  is ready". No counts or names.

**Rules.** R1 Tasks are computed live from the person's own records; nothing
is invented, and a feature the person does not use adds no task. R2 The tone
is neutral: counts and links, no praise or blame. R3 One review per week;
finishing is idempotent; a finished review is immutable except its note. R4
Reviews and notes are exported and deleted with the account.

**Acceptance.** Every task count equals the count on the screen it links to;
tasks appear and disappear exactly with their counts; the streak follows the
week boundaries in the person's time zone, including a week-start change;
another person's review answers 404.
