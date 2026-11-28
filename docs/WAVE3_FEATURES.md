# Montra — New Feature Specification (Wave 3)

Status: Implemented (2026-11-20; see `FEATURES.md` §3.41–§3.48) · Date: 2026-11-18 · Owner: Product
Scope: 8 new non-AI features, from everyday to advanced, that close the
biggest gaps left after Wave 2: debts, cards, investments, work claims,
automation, tax-saving proofs, switching from Splitwise, and a yearly recap.

This document describes **product behaviour only**: what a person can do,
every flow, states, rules, edge cases, notifications, privacy and acceptance
criteria. Architecture, endpoints and schema are left to engineering. "Data it
needs" lists are conceptual.

---

## 0. How these features fit Montra

Every rule in `PENDING_FEATURE.md` §0 applies unchanged:

- **Free, with no paywall.**
- **Private by default.** Records a person may not see answer 404, never 403.
- **No bank linking.** Montra never moves money. It never asks for passwords,
  PINs, OTPs, CVVs or full card or account numbers.
- **Exact money.** Integer minor units. Currencies are never added silently.
- **No AI.**
- **Safe notifications.** No amounts, merchants or item names in notification
  text.
- **Honest states.** Every screen has loading, empty, error, success and
  permission-denied states.
- **History is kept.**
- **Retries are safe.** Idempotent creates, versioned edits.
- **Privacy lifecycle.** Every new record is in the data export and is
  removed on account deletion.
- **English and Hindi.**
- **Accessibility.** 200 % text, high contrast, reduced motion and screen
  readers.

Three Wave 3 rules on top:

| Rule | Meaning |
|---|---|
| Calculations are shown | Every computed figure (EMI, interest, XIRR, maturity, utilization, tax-section totals) can be expanded to show its formula, inputs and rounding. |
| Estimates are labelled | Anything that depends on an assumption is labelled "estimate" and names the assumption. Examples: a projected rate, a lender's rounding, or tax rules. |
| Not advice | Planners and trackers say what the numbers are. They never tell a person what to buy or sell, and they never claim legal or tax correctness. |

### Feature list and build order

| # | Feature | One line | Size | Depends on |
|---|---|---|---|---|
| 1 | **Loans & EMI Planner** | Amortization, EMI tracking, prepayment what-ifs and a debt-free plan across every loan. | L | Accounts, Transactions |
| 2 | **Credit Card Manager** | Billing cycles, statement vs Montra totals, due dates, minimum due, utilization and card EMIs. | M | Accounts, Loans |
| 3 | **Investments & Net Worth** | Holdings with manual values, FD/RD/PPF maturity math, XIRR, allocation and a net-worth timeline. | L | Accounts, Lend & Borrow |
| 4 | **Reimbursement Claims** | Mark work expenses, bundle them into a claim, export a claim pack, and track what's paid back. | M | Transactions, Receipts |
| 5 | **Automation Rules** | "When a transaction looks like this, do that": categorize, tag, flag, envelope, notify, propose a split. | L | Transactions, Categories |
| 6 | **Tax Saver Tracker (India)** | Track deductions per financial year against limits, attach proofs, and generate rent receipts. | M | Loans, Investments |
| 7 | **Import from Splitwise** | Bring a Splitwise group's history into a Montra group, with balances matching exactly. | M | Groups, Group money |
| 8 | **Year in Review** | A deterministic monthly and yearly money recap, with a privacy-safe share card. | M | Analytics, every feature |

Suggested order: **5 → 1 → 2 → 4 → 3 → 6 → 7 → 8.**
- Automation runs on every new transaction, so it settles the transaction
  pipeline first.
- Tax Saver reads from Loans and Investments.
- Year in Review summarizes everything, so it comes last.

---

## 1. Loans & EMI Planner

### 1.1 Why it is unique

Indian households carry home, car, education, personal, gold and consumer-EMI
loans. Trackers only show a loan's balance. Montra shows the **amortization
schedule**, which EMI paid what interest, what a prepayment would save, what
a floating-rate change does, and a **debt-free plan** across every loan and
card.

### 1.2 What a person can do

- **Add a loan.** Fields:
  - lender label, type, principal, annual rate, start date, tenure (months),
    EMI day;
  - processing fee;
  - the liability account the loan belongs to.
- **Loan types:** home, car, two-wheeler, education, personal, gold, consumer
  durable EMI, no-cost EMI, loan against property, other.
- **See the full amortization schedule:** opening balance, EMI, interest,
  principal and closing balance per installment.
- **Link EMI payments** to real transactions (or let Montra suggest them). See
  installments as paid, due, overdue or upcoming.
- **Record a part-prepayment** (reduce tenure or reduce EMI), a
  **rate change** (floating rate), a **moratorium** or a **foreclosure**.
- **Run what-ifs without saving:** "pay ₹50,000 extra in March", or "pay
  ₹5,000 more every month". See interest saved and the new end date.
- **Use the debt-free planner** across all active loans and credit-card
  balances. Pick **avalanche** (highest rate first), **snowball** (smallest
  balance first) or a custom order, with an extra monthly amount. See the
  month-by-month plan, total interest and the debt-free date.
- **Get EMI reminders.**
- **See the interest and principal paid per financial year.** This feeds the
  Tax Saver.

### 1.3 Calculation rules (deterministic)

**Monthly reducing balance (default).**
- r = annual rate ÷ 12 ÷ 100
- EMI = P·r·(1+r)ⁿ ÷ ((1+r)ⁿ − 1), rounded **up** to the minor unit.
- Each installment:
  - interest = round(opening × r), half away from zero
  - principal = EMI − interest
  - closing = opening − principal
- The **last installment** pays exactly the remaining balance plus its
  interest, so the schedule ends at zero. The rounding difference is shown.
- A 0 % rate gives EMI = P ÷ n, with the remainder in the last installment.

**Lender schedule.** The person can switch a loan to "as per lender
schedule" and enter or import the lender's installment table. Montra then uses
those figures and shows any difference from its own formula. This handles
banks that round differently or use daily reducing balance.

**No-cost EMI.**
- The interest is offset by an upfront discount, so the installments add up
  to the item price.
- The real cost is shown separately: processing fee plus GST on the interest
  component. GST is entered by the person from the card statement, because
  the rate depends on the lender.

**Part-prepayment** reduces the principal on its date.
- **Reduce tenure:** keep the EMI and recompute n.
- **Reduce EMI:** keep the end date and recompute the EMI.
- In both cases the interest saved = old schedule's remaining interest − new
  schedule's remaining interest, shown exactly.

**Rate change** applies from an effective installment.
- The person picks "keep EMI, change tenure" (the Indian default) or "change
  EMI".
- If keeping the EMI would never repay the loan (EMI ≤ interest), Montra says
  so (`emi_below_interest`) and asks for the other option.

**Moratorium.**
- Installments are skipped for the chosen months.
- Interest accrues and is added to principal (capitalized) unless the person
  marks it as paid.

**Debt-free planner.**
- The simulation runs month by month: minimum payments on everything, then
  the extra amount goes to the target debt, then rolls over to the next once
  a debt is cleared.
- Card balances use the card's APR and minimum due (feature 2).
- There is a cap of 600 months. If the plan never finishes, Montra says so.

### 1.4 States

```
active ──foreclosed / last installment paid──▶ closed
  │──paused (moratorium) ──▶ active
  └──archived (record kept)
```

Installment status:
- `upcoming`
- `due`: within 5 days
- `paid`: a linked transaction covers it
- `partially_paid`
- `overdue`: past due and not covered
- `skipped`: moratorium

### 1.5 End-to-end flows

**A. Add a loan**
1. Go to **Loans → Add loan**.
2. Fill in type, lender label, principal, rate, start date and tenure (or
   tenure from EMI), EMI day and fees. Pick the liability account, or create
   one.
3. The schedule preview appears before saving, with EMI, total interest and
   end date.
4. Save. Reminders are scheduled. The liability account's balance is
   unchanged: Montra doesn't rewrite the ledger, and the loan is a plan
   beside it.
5. If the loan started in the past, Montra offers to match past EMI payments
   from transactions (same account or payee, amount within ±1 %, date within
   ±5 days).

**B. Pay an EMI**
- A transaction that matches the next due installment is **suggested**. The
  person confirms "This is EMI #14".
- A confirmed link marks the installment paid. Partial payments are allowed.
- An unpaid installment 1 day after its due date becomes `overdue`, with a
  reminder.

**C. Prepay, change rate, foreclose**
- Each is an event on the loan's timeline, with a preview showing old and new
  schedules side by side before confirming.
- Foreclosure records the foreclosure charge and closes the loan.

**D. What-ifs and the planner**
- What-ifs are never saved unless the person taps **Apply**, which records
  the prepayment as a planned event.
- The planner page lists debts, the strategy and the extra amount. It shows
  a table and a chart (balance per debt over time), the debt-free date and
  total interest, and compares strategies side by side.

### 1.6 Rules and edge cases

- One loan has one currency.
- A loan's figures never change the ledger. The liability account's balance
  is the ledger truth. Montra shows "schedule says ₹X, account says ₹Y" when
  they differ, and offers a balance adjustment through the existing flow.
- Lender account numbers aren't stored. A reference label of at most 4
  characters is allowed (`masked_only`).
- Fair use: 50 active loans.
- Interest paid per financial year (April–March) and principal paid per
  financial year are exposed to the Tax Saver.

### 1.7 Notifications

- "An EMI is due in 3 days."
- "An EMI is overdue."
- "Your loan schedule changed."

### 1.8 Screens

- Loans list: outstanding per currency, next EMI, debt-free date.
- Loan detail: summary, schedule table, timeline, what-if panel.
- Debt-free planner.
- Dashboard widget `loans`.
- Calendar kind `emi_due`.

### 1.9 Data it needs

- Loans: terms, method, account and status.
- Schedule rows: computed or lender-entered.
- Events: prepayment, rate change, moratorium, foreclosure.
- Installment links to transactions.
- Planner presets.

### 1.10 Acceptance criteria

- [ ] The schedule always ends at exactly zero. Σprincipal = principal, and
      Σinterest is shown exactly.
- [ ] A prepayment's interest saved equals the difference between the two
      schedules, exactly.
- [ ] Linking an EMI never changes any account balance.
- [ ] The planner's total interest equals the sum of its monthly interest
      rows.
- [ ] Every figure expands to show its formula and inputs.

---

## 2. Credit Card Manager

### 2.1 Why it is unique

Montra already has card accounts with a statement day and a due day. This
feature adds what card owners actually manage:
- **billing cycles**: billed vs unbilled;
- **the statement figure vs what Montra recorded**;
- **minimum due and due date**;
- **utilization**;
- **interest-free days**;
- **card EMIs**.

It is all manual, from the person's own statement.

### 2.2 What a person can do

- See each card's **current cycle**: unbilled spend, last statement amount,
  due date, minimum due, payments since the statement, and status.
- **Record the statement** from the bank's PDF or SMS: statement amount,
  minimum due, due date, optional reward points. Montra compares this with
  its own cycle total and shows any difference, with the transactions that
  explain it.
- Set the **credit limit** and see **utilization** (outstanding ÷ limit),
  with a gentle note above 30 %.
- See **interest-free days**: "Spend today, pay by {date} — {n} days".
- Record a **card payment**. This is a transfer from bank to card, using the
  existing transfer. Status is computed: paid in full, minimum paid,
  partially paid, unpaid, or overdue.
- Turn a purchase into a **card EMI**. This creates a Loan (feature 1) linked
  to that transaction.
- See **fees and interest** charged per cycle (finance charges, late fees,
  GST), tagged automatically when the person records them as card fees.
- Get **due reminders** and a "statement generated, record it" prompt.

### 2.3 Cycle rules

- Cycle n covers (statement day of month n−1, +1 day) through (statement day
  of month n), in the person's time zone. The statement day is clamped to the
  month's last day.
- **Montra's cycle total** = Σ card spends in the cycle − refunds/credits in
  the cycle. Payments are excluded.
- **Status**, once a statement is recorded:
  - payments between statement date and due date ≥ statement amount → paid in
    full;
  - ≥ minimum due → minimum paid;
  - > 0 → partially paid;
  - 0 → unpaid;
  - past the due date and below minimum → overdue.
- Without a recorded statement, Montra shows an **estimate** from its own
  cycle total, labelled "estimate — record your statement for exact figures".
  The minimum due is not estimated.
- **Interest-free days** = days from a purchase date to the due date of the
  statement that will include it.

### 2.4 Rules and edge cases

- One card has one currency. Foreign-currency spends keep their original
  amount and a disclosed rate, as transactions already do.
- Card numbers are never stored. Only the last 4 digits as a label.
- Statement figures are versioned. Editing one keeps history.
- Fair use: 30 cards.

### 2.5 Notifications

- "A card payment is due in 3 days."
- "A card statement is ready to record."
- "A card payment is overdue."

### 2.6 Screens

- Cards overview: utilization bars, next due dates.
- Card detail: current cycle, statements list, cycle comparison with
  differences, EMIs, fees.
- Dashboard widget `cards`.
- Calendar kinds `card_due` and `card_statement`.

### 2.7 Acceptance criteria

- [ ] A cycle's Montra total equals the sum of its listed transactions, and
      payments are never counted as spend.
- [ ] The status follows the rules above exactly at every boundary.
- [ ] A difference between statement and Montra total is always shown with
      the transactions on each side.
- [ ] A card EMI creates exactly one linked loan and never changes balances.

---

## 3. Investments & Net Worth

### 3.1 Why it is unique

Montra tracks accounts, but not what people actually own: FDs, RDs, PPF, EPF,
NPS, mutual funds, stocks, gold and property. This feature keeps
**holdings** with **manual values**, because there are no price feeds. It
does the **maturity math** for deposits, computes **XIRR** from the person's
own cash flows, and draws a **net-worth timeline** that never counts
anything twice.

### 3.2 What a person can do

- **Add holdings.** Types:
  - Fixed deposit
  - Recurring deposit
  - PPF
  - EPF
  - NPS
  - Mutual fund
  - Stock
  - Gold (physical, digital or sovereign gold bonds)
  - Real estate
  - Other
- Each holding has a label, an institution label, a currency, an optional
  linked account (cash flows come from it), and an optional maturity.
- **Record cash flows**: invest, SIP installment, redeem/sell, dividend or
  interest payout, fee. Each can link to a transaction.
- **Record a value** (date and value) whenever the person checks. Units ×
  NAV/price is supported for funds and stocks; units are exact decimals with
  up to 4 places.
- **Deposits:** Montra computes the maturity value and schedule.
  - FD: compounding quarterly by default; monthly, half-yearly, yearly or
    simple can be chosen.
  - RD: monthly installments with quarterly compounding.
  - It is labelled "as per these terms" and can be overridden with the bank's
    figure.
- **Get maturity reminders** 30 and 7 days before. On maturity, record payout
  or renewal: a renewal creates the next deposit linked to the old one.
- **SIPs:** a recurring schedule that suggests matching transactions each
  month.
- See **gain** (current value − net invested) and **XIRR** per holding and
  for the portfolio.
- See **allocation** by type and by currency.
- See the **net-worth timeline**:
  - Daily snapshots of: accounts (assets − liabilities), plus holdings not
    already counted as an account, plus Lend & Borrow "owed to me" − "I owe"
    (labelled recorded), plus outstanding reimbursement claims (feature 4,
    labelled recorded).
  - Shown per currency, with an optional converted total that discloses its
    rates.

### 3.3 Rules

- **XIRR.** Solve Σ CFᵢ ÷ (1+x)^((dᵢ−d₀)/365) = 0, with the current value as
  the final inflow on the value date.
  - Use Newton–Raphson with a bisection fallback, to 0.01 % precision.
  - If there is no solution, or fewer than 2 flows, show "not enough data".
- **No double counting.** If a holding is linked to an investment account,
  the account's ledger balance is treated as the cash part. The holding's
  value is the invested part. A holding can't also be counted as a separate
  account asset.
  - The rule is shown on the net-worth screen.
  - Engineering records the exact model in an ADR.
- **Estimates.**
  - A value older than 90 days is shown with its date and a "stale" badge.
  - PPF and EPF projections at a stated rate are labelled "estimate at
    {rate} %".
- Gold can be recorded in grams. The value is grams × the price per gram the
  person enters.
- Account and folio numbers are never stored; only labels (`masked_only`).
- Fair use: 500 holdings.

### 3.4 Notifications

- "A deposit matures in 7 days."
- "Time to update your investment values." (Monthly, if the person opts in.)

### 3.5 Screens

- Portfolio overview: value, gain, XIRR, allocation chart, stale values.
- Holding detail: flows, values chart, maturity schedule.
- Net-worth timeline with a breakdown per date.
- Dashboard widget `net_worth`.
- Calendar kind `deposit_maturity`.

### 3.6 Acceptance criteria

- [ ] FD and RD maturity values match the compound-interest formula exactly,
      with rounding shown.
- [ ] XIRR reproduces to 0.01 % from the listed flows.
- [ ] No asset is counted twice in net worth. A test covers linked holdings.
- [ ] A net-worth snapshot equals the sum of its listed parts per currency.

---

## 4. Reimbursement Claims

### 4.1 Why it is unique

Salaried people pay for travel, client meals and software out of pocket, then
claim it back. Today that lives in spreadsheets. Montra already has the
expenses and the receipts. This feature makes it a **claim**: pick the
expenses, export a **claim pack**, track **submitted → approved → paid**, and
see what the employer still owes.

### 4.2 What a person can do

- **Mark expenses reimbursable**, by hand, in bulk, or with an Automation Rule
  (feature 5). Pick a "payer" label, for example "Acme Corp" or "Client X".
- **Build a claim** from reimbursable expenses not yet claimed, by date range
  or by hand. A claim has a title, payer, currency, period and notes.
- **Export a claim pack**: a PDF with a summary table, the receipts (images
  and PDFs), each expense's category and description, and a CSV.
  - Only parts the person ticks are included.
  - No public URL.
- **Track status**: draft → submitted (date) → approved (with approved amount
  per item; rejected items are returned to "not claimed" or "written off")
  → paid (linked to the incoming reimbursement transaction) → closed. A claim
  can also be cancelled.
- **Partial payments**: several payments can be linked to one claim.
- See **"Owed by employers"**: outstanding approved but unpaid amounts, plus
  submitted ones, per payer and currency. This appears in net worth as a
  recorded receivable.
- **Analytics option**: show spending "net of reimbursements". Reimbursed
  expenses are excluded from personal spending totals. It is a toggle, and
  the default is **on** for paid claims.

### 4.3 Rules

- An expense can be in only one open claim.
- A claim has one currency. Expenses in other currencies need an exchange
  rate entered when they are added, which is stored and shown.
- The approved amount per item is ≤ the item's amount. The paid total can't
  exceed the approved total (`claim_overpaid`), unless the person marks the
  extra as "other income".
- The incoming payment uses the existing `reimbursement` transaction type
  where it fits. Engineering checks this in an ADR. A payment links to the
  claim and never double-counts as income.
- Reminders: "A claim has been waiting for {n} days" at 30 days after
  submission, if not paid. The person can turn it off.
- Fair use: 200 open claims.

### 4.4 Screens

- Claims list: open, submitted, paid.
- Claim builder.
- Claim detail: items, status timeline, payments.
- "Owed by employers" card.
- Reimbursable filter in transactions.
- Dashboard widget `claims`.

### 4.5 Acceptance criteria

- [ ] Outstanding = approved − paid per claim, exactly; rejected items never
      count.
- [ ] Net-of-reimbursement spending equals gross spending − reimbursed
      amounts, per currency, and matches across Dashboard, Analytics and
      Reports.
- [ ] The claim pack contains only what was ticked, and has no public URL.

---

## 5. Automation Rules

### 5.1 Why it is unique

Category rules already set a category. Automation Rules generalize this into
"**when** a transaction looks like this, **then** do these things". Each rule
has a **preview**, **history**, **undo** and **safety limits**. This is
YNAB-and-Monarch-level automation, with no AI and fully explainable.

### 5.2 Rule shape

**Trigger:** a transaction is created, by hand, import, recurring, receipt or
any other source. The person can choose which sources. A rule can optionally
also run on "transaction edited".

**Conditions**, combined with ALL or ANY. Up to 10 per rule:
- description contains, starts with or equals (case-insensitive);
- merchant is / is not;
- amount between, equals, above or below (per currency);
- type is (expense, income, …);
- account is;
- category is / is uncategorized;
- tag has / lacks;
- payment method is;
- day of week, day of month;
- currency is;
- source is (manual, import, recurring, …).

**Actions**, run in order. Up to 10 per rule:
- set category;
- set merchant;
- add tags, remove tags;
- append a note;
- mark reimbursable with a payer (feature 4);
- assign a Cash Drawer envelope (cash accounts only);
- **propose** adding it to a group with a default split. This creates a
  pending suggestion the person confirms. Montra never creates shared records
  silently;
- notify me, using safe text: "A rule flagged a transaction for you.";
- skip the remaining rules ("stop processing").

### 5.3 What a person can do

- Create, edit, reorder, enable or disable, and duplicate rules.
- **Preview** a rule against the last 90 days: which transactions would
  match, and what would change.
- **Apply to past transactions** (with a date range), after confirming. The
  apply runs as a background job with progress.
- See the **history** on each transaction: "Changed by rule {name}: category
  Food → Groceries". Undo per transaction, or undo a whole apply-to-past run.
- See per-rule stats: matches in the last 30 days, and the last time it
  matched.

### 5.4 Rules and safety

- **Order.** Existing category rules run first, then Automation Rules in the
  person's order.
- **No loops.** Changes made by automation never trigger automation again.
- **Precedence.** A field the person set by hand is never overwritten unless
  the rule says "overwrite manual values". The default is off.
- **Limits.** 100 rules per person. An apply-to-past run covers at most
  50,000 transactions; at that limit Montra asks the person to narrow the
  date range.
- **Auditability.** Every action is recorded with the rule version that did
  it, so undo is exact.
- **Text matching is literal.** No regular expressions are exposed, which
  avoids catastrophic patterns.

### 5.5 Screens

- Rules list, with order handles and stats.
- Rule editor: condition builder and action builder, with a live preview.
- The rule history on each transaction.
- An apply-to-past run with progress and undo.

### 5.6 Acceptance criteria

- [ ] The preview shows exactly what applying would change. A test compares
      the preview with the result.
- [ ] Undoing a run restores every changed field exactly, and leaves later
      manual edits alone.
- [ ] Automation never creates shared or group records without the person
      confirming.
- [ ] Rules never retrigger themselves, and rule order is respected.

---

## 6. Tax Saver Tracker (India)

### 6.1 Why it is unique

Every January, salaried Indians scramble for "investment proofs". The Tax
Saver keeps a **per-financial-year** record of deductions, compared with the
section limits:
- 80C
- 80CCD(1B)
- 80D
- 80E
- 24(b)
- 80G
- 80TTA / 80TTB
- HRA rent

It **pulls** amounts Montra already knows from Loans, Investments and
transactions, keeps **proof documents**, and generates **rent receipts**. It
is a tracker, not tax advice. It does not compute tax or choose a regime.

### 6.2 What a person can do

- Pick a financial year (April–March). See each section's tracked total, its
  limit, and the remaining room. The bar is capped at the limit; any excess is
  shown separately.
- **Add entries**:
  - by hand: section, description, amount, date, optional proof file;
  - from a transaction: for example an insurance premium or ELSS SIP;
  - pulled automatically, with the person confirming each source the first
    time:
    - home-loan principal → 80C, interest → 24(b);
    - education-loan interest → 80E;
    - PPF, ELSS and NPS contributions from Investments.
- **Attach proofs**: receipts, certificates, rent agreements. They are stored
  privately and count toward the storage allowance.
- **Generate rent receipts** (PDF): landlord name, property address label,
  monthly rent, period and tenant name.
  - A "Landlord PAN" line is printed **blank** for the person to fill by
    hand. Montra never stores PAN.
- **Export a proof pack** (PDF and CSV) for the employer's investment
  declaration.
- **Get a reminder** in December and January: "Time to gather your investment
  proofs."

### 6.3 Rules

- **Section limits are data.** They are versioned per financial year, shipped
  as a reviewed table, and documented with their source. Every screen shows:
  "Limits for FY {year} as per the Income-tax Act. Applies under the old tax
  regime. Check with a tax professional."
- **80D** has sub-limits: self/family and parents, each with the senior
  citizen variant. The person picks who the premium is for.
- **No sensitive identifiers.** PAN, Aadhaar, and policy or account numbers
  beyond 4 characters are refused (`contains_secret` / `masked_only`).
- **Pulled amounts stay live** until the person "locks" the year, which takes
  a snapshot.
- Fair use: 2,000 entries per year.

### 6.4 Screens

- Year overview: section bars.
- Section detail: entries and proofs.
- Rent receipt generator.
- Proof pack export.
- Dashboard widget `tax_saver`, shown in January–March only unless pinned.

### 6.5 Acceptance criteria

- [ ] Section totals equal the sum of their entries. Limits come from the
      year's table, and the remaining room is never negative.
- [ ] Pulled loan interest and principal per financial year equal the Loans
      feature's per-FY figures.
- [ ] Rent receipts never contain a stored PAN.
- [ ] Every screen shows the disclaimer and the year of the limits table.

---

## 7. Import from Splitwise

### 7.1 Why it is unique

The biggest barrier to switching split apps is history. This imports a
Splitwise **group export (CSV)** into a Montra group, maps each Splitwise
name to a Montra member, and guarantees the **imported balances equal the
"Total balance" row of the file**, to the paisa.

### 7.2 Format understood

The Splitwise group CSV has:
- a header: `Date, Description, Category, Cost, Currency, <member 1>, …,
  <member n>`;
- one row per expense or payment, where each member column is that member's
  **net** for the row (paid − owed);
- a final `Total balance` row.

Payments have Category "Payment". The parser is versioned and fixture-tested
with synthetic files.

### 7.3 Flow

1. **Group → Import from Splitwise.** Upload the CSV. The usual import limits
   and malware scan apply.
2. **Map members.** Each Splitwise name maps to a current group member. Names
   that can't be mapped stop the import, with a list of who to invite first.
   Montra suggests matches by exact display name.
3. **Preview.**
   - Number of expenses and payments.
   - Date range and currencies.
   - Per member: imported net vs the file's Total balance. These must be equal
     before continuing.
   - Rows that will be skipped, with reasons (zero rows, unknown currency).
4. **Confirm.**
   - Expenses become group expenses dated as in the file, with the category
     mapped where a match exists.
   - Payments become settlements in the `confirmed` state, marked "imported
     from Splitwise".
   - Activity shows one "Imported {n} records from Splitwise" entry, not one
     notification per row.
5. **Undo** is available until any member changes an imported record. It
   removes the import batch.

### 7.4 Reconstruction rules

- **Single positive member** (the usual case: one payer):
  - payer = that member, paying the full cost;
  - each negative member owes −net;
  - the payer's own share = cost − Σ(others' shares).
- **Several positive members**: imported as a **balance-preserving entry**.
  Each positive member pays their net, each negative member owes −net, and
  the total = Σ positive nets. These rows are labelled "imported (net)". The
  full cost is kept in the note.
- **Currency.** A row in a currency other than the group's keeps its original
  amount. It needs a rate the person enters once per currency, which is
  disclosed.
- **Idempotency.** The same file, or the same rows, can't be imported twice:
  a file hash plus a row fingerprint.

### 7.5 Acceptance criteria

- [ ] After import, every member's group balance from these records equals
      the file's Total balance row exactly.
- [ ] Re-uploading the same file imports nothing.
- [ ] Undo restores the group exactly.
- [ ] No member is notified per row.

---

## 8. Year in Review

### 8.1 Why it is unique

People love an annual recap. Montra's is **deterministic**: every number
comes from the person's own records, with a "how we counted" link. It is
**privacy-first**: the share card hides amounts unless the person turns them
on.

### 8.2 What it shows

For a calendar or financial year, and for any month:
- money in, money out and savings rate, per currency;
- top 5 categories and merchants, the biggest month and the quietest month;
- no-spend days and the longest streak;
- subscriptions' yearly cost and how many were cancelled;
- goals reached, and Think Twice "Kept";
- group expenses split and settle-ups done;
- Cash Drawer unexplained leak;
- interest paid on loans and cards (features 1–2);
- net-worth change (feature 3);
- reimbursements recovered (feature 4).

Sections with no data are hidden, never shown as zero, and never use sample
data.

### 8.3 Flow and rules

- Available from 1 December for the current year. On 1 January the person
  gets a notification: "Your year in review is ready."
- Monthly recaps are available on the 1st of each month for the previous
  month. The person can opt in to a monthly notification.
- **Story-style screens** (swipe or next) and a single-page summary. Reduced
  motion shows the summary only.
- **Share card**: an image rendered on the device, showing counts and
  percentages (for example "Saved 23 % of income", "41 no-spend days").
  Amounts appear only if the person turns them on for that card. Nothing is
  uploaded.
- Figures equal the Analytics endpoints for the same period. A test compares
  them.

### 8.4 Acceptance criteria

- [ ] Every figure matches Analytics for the same period and currency.
- [ ] The share card shows no amounts unless the person turned them on, and
      it is generated on the device.
- [ ] Empty sections are hidden.

---

## 9. Cross-feature connections

| From | To | Connection |
|---|---|---|
| Credit Card Manager | Loans | A card EMI is a loan linked to the purchase. Card balances feed the debt-free planner. |
| Loans | Tax Saver | Home-loan principal and interest, and education-loan interest, per financial year. |
| Investments | Tax Saver | PPF, ELSS and NPS contributions. |
| Reimbursement Claims | Net worth | Outstanding claims as a recorded receivable. |
| Automation Rules | Reimbursements, Cash Drawer, Groups | The "mark reimbursable", "assign envelope" and "propose group split" actions. |
| Loans, Cards, Investments, Claims | Year in Review | Interest paid, net-worth change, reimbursements recovered. |
| Import from Splitwise | Groups | Expenses and settlements in an existing group. |
| Investments | Money Map | Holdings can be pulled into the Investments section, as labels only. |
| Loans | Money Map | Loans pulled into "Loans and liabilities". |

**New dashboard widgets:** `loans`, `cards`, `net_worth`, `claims`,
`tax_saver`.

**New calendar kinds:** `emi_due`, `card_due`, `card_statement`,
`deposit_maturity`.

**New search sections:** loans, cards (by label), holdings, claims.

**Export and deletion:** every new record is in the export as its own
section. All of these records are private, and all are deleted with the
account. Splitwise-imported group records follow the group rules.

## 10. Out of scope for this wave

- AI.
- Live prices, NAVs or rates from outside sources.
- Bank or card linking.
- Tax computation or regime advice.
- Filing returns.
- Moving money.
- iOS-only native extensions (owner tooling).
