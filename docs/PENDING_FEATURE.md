# Montra — New Feature Specification (Wave 2)

Status: Implemented (all eight features, 2026-11-18; see `docs/FEATURES.md` §3.33–§3.40) · Date: 2026-11-17 · Owner: Product
Scope: 8 new non-AI features that typical expense trackers (Walnut, Money Manager, YNAB, Monarch) and split apps (Splitwise, Tricount) don't offer, or offer only in a much weaker form.

This document describes **product behaviour only**: what a person can do, every flow from start to finish, states, rules, edge cases, notifications, privacy and acceptance criteria. Architecture, endpoints and schema are left to engineering. The "Data it needs" lists are conceptual, not table designs.

---

## 0. How these features fit Montra

Every feature here follows the existing Montra principles and conventions. The table below lists them once so the feature sections don't repeat them.

| Montra rule | What it means for every feature below |
|---|---|
| Free, no paywall | No feature, limit or option is premium. Caps are fair-use and the same for everyone. |
| Private by default | Every new record is visible only to its owner unless it is explicitly shared. Anything a person may not see answers "not found", never "forbidden". |
| No bank linking | Everything works with manual entry, receipts and imports. Montra never moves money, never collects payments and never asks for passwords, PINs, OTPs, CVVs or full card or account numbers. |
| Exact money | Amounts are integer minor units plus a currency. Currencies are never added together silently. Any conversion shows its rate, source and date. |
| No AI | Every suggestion, number and alert comes from fixed rules the person can see ("Why am I seeing this"). |
| Safe notifications | Notification titles and bodies never contain amounts, merchants, item names or people's private notes. Deep links carry IDs only. |
| Honest states | Every screen has loading, empty, error, success and permission-denied states. Nothing shows sample data. |
| History is kept | Records with history are archived or voided, not deleted. Every important change is audited. |
| Retries are safe | Every create that a retry could duplicate is idempotent. Editable records carry a version, and a stale edit is rejected and reloaded. |
| Privacy lifecycle | Every new record is included in the data export, removed or anonymized by account deletion, and covered by the consents it needs. |
| Languages and accessibility | English and Hindi from day one. Text scale up to 200 %, high contrast, reduced motion and screen-reader labels on every new screen. |

### Feature list and suggested build order

| # | Feature | One line | Size | Depends on |
|---|---|---|---|---|
| 1 | **Kitty — Group Pool** | A group collects money up front into a pool held by one member, spends from it, and closes it fairly. | L | Groups, Group money |
| 2 | **Lend & Borrow** | One-to-one IOUs for money *and things*, confirmed by both people, with promise dates and partial repayments. | M | Friends, Transactions |
| 3 | **Shagun & Gift Register** | A private record of gifts given and received at weddings, festivals and events, by family, so you can reciprocate properly. | M | Contacts (new, private) |
| 4 | **Think Twice** | A cooling-off wishlist: park a purchase, wait, decide, and see how much you didn't spend. | M | Goals, Budgets, Transactions |
| 5 | **Things I Own** | Warranty, return window, service log, cost per use and resale for everything you buy. | L | Receipts, Transactions, Files |
| 6 | **My Price Book** | Track what you pay for the things you buy repeatedly and see your *personal* inflation rate. | M | Receipts (line items) |
| 7 | **Cash Drawer** | Count cash by notes and coins, reconcile your cash account and split physical cash into envelopes. | S | Accounts |
| 8 | **Money Map & Trusted Contact** | A structured "if something happens to me" handover of your financial map to people you trust, released only under rules you set. | L | Friends, Lend & Borrow, Things I Own |

Suggested order: **7 → 2 → 4 → 1 → 3 → 5 → 6 → 8.** Cash Drawer is small and checks the pattern. Lend & Borrow adds the "receivable" concept that Kitty and Money Map both reuse. Money Map comes last because it summarizes the others.

---

## 1. Kitty — Group Pool

### 1.1 Why it is unique

Splitwise and Tricount assume that *someone pays and everyone else owes*. Real Indian trips, flat-shares and office parties often work the other way: **everyone puts money into a pool first, one person holds it, and expenses are paid from the pool.** At the end, leftover money is returned, or people top up a shortfall. Today people track this on paper or in WhatsApp. No split app models the pool, its holder and its cash on hand properly.

### 1.2 Who it is for

- A trip: 6 friends each put ₹5,000 into a kitty that Riya holds. Fuel, tolls and food are paid from it.
- A flat: 3 roommates add ₹3,000 a month to a "house kitty" for groceries, cleaning supplies and the maid.
- An office: a team collects for birthdays and farewells all year.

### 1.3 What a person can do

- Start a kitty inside any group, choose the holder, the currency and how much each member should put in.
- Record contributions. The holder confirms each one.
- Record expenses "paid from kitty", split among the people who benefited.
- See the cash the holder should have, and what each member has put in and used.
- Ask for a top-up when the kitty runs low, with each person's share worked out automatically.
- Count the cash and record any difference.
- Hand the kitty over to another holder.
- Close the kitty: leftover money is returned, or shortfalls are collected, by a rule the group chooses.
- Run several kitties in one group (for example "Food" and "Travel") or a repeating monthly kitty.

### 1.4 Concepts

| Concept | Meaning |
|---|---|
| Kitty | A pool of money belonging to a group, in one currency, held by one member. |
| Holder | The member who physically holds the money (cash, or in their own bank account). Exactly one at a time. |
| Contribution | Money a member reports putting in. It counts only once the holder confirms it. |
| Kitty expense | A group expense whose payer is the kitty, not a person. |
| Cash on hand | Confirmed contributions − kitty expenses − refunds paid out ± recorded discrepancies. What the holder should have. |
| Member position | What a member put in − their share of kitty expenses. Positive: the kitty owes them. Negative: they owe the kitty. |
| Pledge | The amount a member is expected to put in (equal, custom or by shares). |
| Advance | A kitty expense larger than the cash on hand that the holder paid from their own pocket. The kitty owes the holder this amount. |

### 1.5 Kitty states

```
draft ──start──▶ collecting ──first expense or "start spending"──▶ active
  │                  │                                               │
  └─cancel─▶ cancelled ◀──cancel (only if nothing was confirmed)─────┤
                                                                     ▼
                                                 closing (settle-up proposed)
                                                                     │
                                       all refunds/top-ups confirmed ▼
                                                                  closed
```

- **draft:** being set up and visible only to the creator.
- **collecting:** members can see their pledges and report contributions.
- **active:** expenses can be recorded. Contributions are still allowed (top-ups).
- **closing:** no new expenses. The close plan is shown, and refunds and top-ups are being confirmed.
- **closed:** read-only, kept forever in group history.
- **cancelled:** allowed only while there is no confirmed contribution and no expense.

A repeating kitty (monthly) closes each period automatically. Any leftover is carried into the next period or returned, as the group chose.

### 1.6 End-to-end flows

**A. Create**
1. A group admin (or any member, if the group allows member invites) taps **Group → Kitty → New kitty**.
2. They fill in a name, a currency (defaults to the group currency), the holder (default: themselves), the pledge method (equal per member, custom amounts or shares), the pledge total or per-person amount, the members included (default: all active members), an optional low-balance alert level, and the close rule (see F). An optional repeat setting (monthly, with a pledge per period) can be added.
3. **Start collecting** moves the kitty to `collecting`. Every included member gets a notification: "You've been added to a kitty in {group name}."
4. If the holder isn't the creator, the holder must **accept holding** before collecting starts. Until then the kitty stays `draft`, with a "Waiting for {holder} to accept" banner. Nobody can be made to hold money without agreeing.

**B. Contribute**
1. A member opens the kitty and sees "Your pledge: ₹5,000 · Confirmed: ₹0".
2. They tap **I've paid**, enter the amount (part payments are allowed) and the method (cash, UPI or bank transfer, as a label only), and optionally link it to a transaction in one of their own accounts. That linked transaction is recorded as a **transfer to the kitty**, not as spending.
3. The contribution is `reported`. The holder gets a notification and sees it in **To confirm**.
4. The holder taps **Confirm received** (it becomes `confirmed` and counts) or **Not received** (it becomes `disputed`, with an optional note, and both people see it).
5. The holder can also record a contribution they received directly. It is confirmed at once and the member gets a notification.

**C. Spend from the kitty**
1. Anyone allowed to add group expenses taps **Add expense** and chooses **Paid by: Kitty — {name}**.
2. The split works exactly like any group expense (equal, exact, percentage, shares or itemized). Participants default to the kitty's members.
3. If the amount is more than the cash on hand:
   - If the person adding it is the holder: "The kitty only has ₹1,200. Did you pay the extra ₹800 yourself?" Choosing **Yes** records an **advance** from the holder. Choosing **No** asks them to record a contribution first.
   - If it's anyone else: the expense is refused (`kitty_insufficient_funds`), with a **Request top-up** shortcut.
4. The expense appears in the group feed with a kitty badge. Cash on hand and member positions update at once.

**D. Low balance and top-up**
1. When cash on hand drops below the alert level, the holder and admins get "{kitty} is running low."
2. **Request top-up** asks for a total amount. Montra splits it by the pledge method (or by each member's spend so far, if the group chose that) and shows each person's share before sending.
3. Each member gets a top-up pledge, and the contribution flow (B) repeats.

**E. Count the cash and record discrepancies**
1. The holder taps **Count cash**. If the money is physical cash, they can use the Cash Drawer denomination counter (feature 7).
2. Montra compares the count with the cash on hand.
   - If they match, it records "Counted, matches" with the date.
   - If they don't, the holder records the reason: a missed expense (they add it now), a missed contribution, or **Unexplained**.
3. How an unexplained difference is handled, chosen per kitty:
   - **Holder absorbs** (default): it becomes an advance (cash over) or a debt of the holder to the kitty (cash short).
   - **Split equally** among the members.
   - Every unexplained difference is visible to all members, with who recorded it and when. Nothing about it is hidden.

**F. Close**
1. A holder or admin taps **Close kitty**. New expenses stop.
2. Montra builds a **close plan**:
   - Each member's position = confirmed contributions − share of kitty expenses ± their share of unexplained differences.
   - The holder's advances are added to the holder's position.
   - The plan lists **refunds** (holder → member) and **top-ups** (member → holder), with zero-sum checked exactly in minor units. Remainder paise go to the holder, deterministically.
3. Close rules, chosen at creation and changeable until closing starts:
   - **Return by usage** (default): each person gets back exactly their positive position.
   - **Return equally**: leftover cash is split equally, whatever each person used.
   - **Return by contribution**: leftover cash is split in proportion to what each person put in.
   - **Roll over**: leftover stays in the kitty for the next period (repeating kitties) or moves into another kitty in the same group.
   - **Donate or treat**: leftover goes to one recorded group expense (for example a farewell dinner), which everyone must approve.
4. Each refund or top-up becomes a **kitty settlement** that follows the existing settlement statuses (`proposed → user_reported_paid → confirmed`). The receiving person confirms.
5. Once every settlement is confirmed (or someone with an advance waives theirs), the kitty becomes `closed`. A summary card is posted in the group feed.
6. Instead of paying in cash, a member can **move their position into normal group balances**. It then appears in "who owes whom" and the kitty can close straight away.

**G. Hand over**
1. The holder taps **Hand over** and picks a member. The new holder must accept.
2. Both see the cash on hand. The new holder confirms the amount actually received.
3. Any difference is recorded as a discrepancy (handled as in E) and attributed to the outgoing holder by default.
4. History shows every holder and their dates.

### 1.7 Holder's personal view

- In the holder's own Accounts, a line reads "Held for others: ₹X across 2 kitties" under the account where they keep the money (they choose which account). This stops the holder's balance looking like their own money.
- Contributions the holder receives and kitty expenses they pay are **not** their income or spending in analytics or budgets. Only their own share of kitty expenses counts as their spending.
- A member's contribution counts as their spending only through their share of kitty expenses. The contribution itself is money parked, not spent.

### 1.8 Rules and edge cases

| Situation | Behaviour |
|---|---|
| A member leaves the group while the kitty is active | Allowed only once their kitty position is zero, or after it is moved into group balances (`kitty_position_open`). |
| The holder leaves the group | Blocked until they hand the kitty over (`hand_over_first`). |
| A kitty expense is edited or deleted | Cash on hand and positions are recomputed, the change is shown in the expense history, and every member is notified at their notification level. |
| Foreign trip | The kitty has one currency. A contribution in another currency stores its original amount and a disclosed rate. The kitty never holds two currencies; make a second kitty instead. |
| A member pays more than their pledge | Allowed. The extra counts in their position. |
| A member never pays | Their position goes negative and the close plan asks them for a top-up. A "Not yet paid" list shows on the kitty for the holder only. Other members see "3 of 6 have paid", not who. |
| Two kitties in one group | Each kitty has its own holder, cash and positions. A group expense picks one kitty or one person as payer, never both. |
| A group is archived | Active kitties must be closed first (`kitty_active`). |
| Undo | A confirmed contribution can be voided by the holder with a reason. Voids are visible in the history. |

### 1.9 Notifications (safe text)

| Event | Who gets it | Text |
|---|---|---|
| Added to a kitty | Members | "You've been added to a kitty in {group}." |
| Asked to hold | Holder | "You've been asked to hold a kitty in {group}." |
| Contribution reported | Holder | "A contribution is waiting for your confirmation." |
| Contribution confirmed or disputed | Contributor | "Your kitty contribution was confirmed." / "…was marked not received." |
| Low balance | Holder, admins | "{kitty} is running low." |
| Top-up requested | Members | "A top-up was requested for {kitty}." |
| Close started | Members | "{kitty} is closing. Check your settle-up." |
| Closed | Members | "{kitty} is closed." |

Kitty and group names are entered by users, so they are cleaned with the same text-safety rules used for group names.

### 1.10 Screens

- **Kitty card** in the group: name, holder avatar, cash on hand, and a progress bar of confirmed contributions against pledges.
- **Kitty detail** tabs: Overview (cash on hand, my position, low-balance bar), Contributions (mine, plus everyone's confirmed totals), Expenses (kitty-paid only), Members (positions; only the holder and admins see who hasn't paid), History (handovers, counts, discrepancies, voids).
- **Close plan** screen: who returns what to whom, the rule used, and the arithmetic, expandable per person.
- **Mobile** adds a quick "Paid from kitty" toggle on the add-expense screen.

### 1.11 Data it needs (conceptual)

Kitty (group, name, currency, holder, state, pledge method, alert level, close rule, repeat rule, version); pledges per member per period; contributions (member, amount, status, linked personal transaction, confirmer); a "payer is kitty" marker on group expenses; advances; cash counts and discrepancies; handovers; close plan and kitty settlements; an audit trail.

### 1.12 Acceptance criteria

- [ ] Cash on hand always equals confirmed contributions − kitty expenses − confirmed refunds ± discrepancies, exactly, in minor units.
- [ ] The sum of all member positions plus the holder's advances equals cash on hand at all times.
- [ ] A close plan always sums to zero, and remainders are deterministic.
- [ ] A contribution that isn't confirmed never changes cash on hand.
- [ ] Holder-held money never appears as the holder's income. A member's contribution never appears as their spending.
- [ ] Nobody becomes a holder without accepting.
- [ ] Every number on the close plan can be expanded to show how it was worked out.

### 1.13 Not in this version

Montra holding money for the group, or payment collection links. Interest. More than one holder at a time.

---

## 2. Lend & Borrow

### 2.1 Why it is unique

Split apps only handle debts that come from shared expenses. Personal lending ("I gave Rohan ₹10,000 till Diwali") and lending *things* ("my drill is with Amit") live in people's heads. Lend & Borrow keeps **one-to-one records that both people confirm**, with promise dates, partial repayments, optional simple interest, and the same flow for physical items. A lent amount is shown as **money owed to you**, not as spending.

### 2.2 What a person can do

- Record money lent or borrowed with a friend on Montra (shared, both confirm) or with anyone else (a private note).
- Set a promise date, accept partial repayments, add optional simple interest, and forgive all or part.
- Lend or borrow **things**: name, photo, condition, due-back date, and returned or not.
- Send one polite reminder to the other person (rate-limited, and they can mute it).
- See totals: "Owed to me" and "I owe", per currency, in net worth.
- Turn an open group balance into a one-to-one IOU (for example when leaving a group).

### 2.3 Concepts and states

**Money IOU**
```
draft(private) ──send──▶ pending_confirmation ──accept──▶ open ──repaid in full──▶ settled
      │                         │ decline                     │ forgive (lender)
      │                         ▼                             ▼
      │                      declined                     forgiven (whole or remaining)
      └─ stays private if the other person is not on Montra ─▶ open (private)
```

- **Private IOU:** the other person isn't a Montra user, or the creator chose "keep private". It is visible only to the creator. It works the same way, but nothing is confirmed by the other side.
- **Shared IOU:** both people see the same record. Changes to the amount or terms need the other person to accept them.

**Item loan**
```
lent ──returned (lender confirms)──▶ returned
  │──marked lost/damaged──▶ closed_with_note (optional money IOU created for compensation)
  │──gifted──▶ given_away
```

### 2.4 End-to-end flows

**A. Lend money to a Montra friend**
1. **Lend & Borrow → New → I lent money.** Choose a friend (or type a name for a private record), the amount and currency, the date given, an optional promise date, an optional note (private to the creator), optional shared terms visible to both, and the account the money came from (optional).
2. If an account is chosen, Montra records a **lending transfer** out of that account. The account balance goes down, but it **does not count as spending** in analytics or budgets. It appears under "Owed to me".
3. The friend gets: "{name} recorded a loan with you. Please confirm."
4. The friend opens it and sees the amount, the date and the shared terms. They can **Confirm**, **Decline** (with an optional reason) or **Suggest a change** (a different amount or date; the lender then accepts or rejects).
5. Once confirmed, it is `open` for both. The borrower can optionally record the money received into one of their accounts as a **borrowing transfer** (shown as "I owe", not income).

**B. Borrow money:** the same flow from the borrower's side. The lender confirms.

**C. Repay (partial or full)**
1. Either person taps **Record repayment**, enters the amount, date and method label, and optionally links an account transaction.
2. If the borrower records it, it is `reported` until the lender confirms. If the lender records it, it is confirmed at once and the borrower is notified.
3. The remaining amount updates. When it reaches zero the IOU becomes `settled` and both people see "Settled on {date}".
4. A repayment can't be more than the remaining amount plus accrued interest (`repayment_exceeds_remaining`).

**D. Interest (optional)**
- Simple interest only, as an annual rate (basis points), on the remaining principal, with a day count of actual/365. It is shown as a running figure with the full calculation ("₹10,000 × 12 % × 45/365 = ₹147.95 → ₹147.95"). Rounding is half away from zero and the rounding difference is shown.
- Interest is part of the shared terms, so both people must agree to it. Montra never compounds interest and never adds fees.
- Repayments go to interest first, then principal (shown).

**E. Promise date and reminders**
- **Reminders to yourself:** 3 days before the promise date, and on the day.
- **Reminder to the other person:** the lender can tap **Send a reminder** at most once every 7 days for each IOU. The text is neutral: "{name} sent a reminder about a loan you share." The borrower can **Mute reminders for this loan**. The lender is told they're muted, not why.
- After the promise date passes, the IOU shows `overdue` to both people, with no penalties and no public labels.

**F. Forgive**
- The lender can forgive the remaining amount or a part of it. The forgiven part is recorded as a **gift given** (it optionally appears in the Gift Register, feature 3) and shown in the history. The borrower is notified: "{name} updated a loan you share."

**G. Lend a thing**
1. **New → I lent something.** Enter the item name, an optional photo (with location data removed), the condition when lent (Good / Fair / Worn plus a note), the person, and an optional due-back date. If the item is in **Things I Own** (feature 5), link it.
2. For a Montra friend it is shared, and the friend confirms they have it.
3. **Mark returned:** the lender confirms, and the borrower is notified.
4. **Lost or damaged:** the lender can record it and optionally create a money IOU for compensation, which the borrower confirms. In Things I Own the item becomes "lent" or "lost".

**H. Turn a group balance into an IOU**
1. In a group, where person A owes person B, either of them taps **Move to Lend & Borrow** on that pair's balance.
2. The other person accepts. A matching **group settlement** marked `converted_to_iou` is recorded (it counts as confirmed in group balances), and a shared IOU is opened for the same amount.
3. This lets someone leave a group with a zero balance while the debt remains on record.

### 2.5 Screens

- **Lend & Borrow home:** two big totals per currency (Owed to me / I owe), and tabs for Money, Things and Settled. Each row shows the person, the remaining amount, and the promise date with an overdue chip.
- **IOU detail:** a timeline (given, confirmed, repayments, reminders, changes) with Record repayment, Send reminder and Forgive buttons.
- **Person view:** everything with one person (money and things) on one page, with net per currency.
- **Dashboard widget:** `lend_borrow` (owed to me, I owe, next promise date).

### 2.6 Rules and edge cases

| Situation | Behaviour |
|---|---|
| The two people block each other | Shared IOUs stay visible to both as read-only history. No new shared records and no reminders. |
| The friend deletes their account | The IOU becomes private for the other person, and the counterpart shows as "Deleted member". |
| A change after confirmation | The amount, date, interest and terms change only with both people's acceptance. Notes are private and free to edit. |
| Different currencies | One IOU has one currency. A repayment in another currency stores its original amount and a disclosed rate. |
| A lending transfer is voided | The IOU stays. The person is warned that the linked transaction no longer exists. |
| Net worth | "Owed to me" is an asset and "I owe" is a liability, per currency, in Accounts analytics. They are labelled "recorded, not guaranteed". |
| Fair use | 500 open IOUs and 500 open item loans per person. |

### 2.7 Notifications (safe text)

"{name} recorded a loan with you." · "A loan you share was updated." · "{name} sent a reminder about a loan you share." · "A repayment is waiting for your confirmation." · "A loan you share is settled." · "Your loan's promise date is coming up." No amounts and no item names appear in any notification.

### 2.8 Data it needs

IOUs (parties, direction, currency, principal, interest terms, promise date, status, visibility, version); repayments (amount, reporter, status, links to personal transactions); item loans (item, condition when lent and when returned, due date, status, photo file, link to an owned item); reminder log; change proposals; audit trail. A new transaction kind **lending_transfer** that is excluded from income and spending.

### 2.9 Acceptance criteria

- [ ] Lending and borrowing never change income or spending figures, only balances and receivables.
- [ ] Remaining = principal + accrued interest − confirmed repayments − forgiven, exactly, at every point in the timeline.
- [ ] A shared IOU's amount and terms can't change without the counterpart accepting.
- [ ] Reminders to a counterpart are limited to 1 per 7 days per IOU and stop when muted.
- [ ] A private note is never shown to the counterpart.

---

## 3. Shagun & Gift Register

### 3.1 Why it is unique

In Indian families, gifts at weddings, housewarmings, mundan, naamkaran, Diwali and so on work on **reciprocity**. People keep handwritten diaries of "who gave how much at our wedding" so that they give back properly at the other family's event. No finance app has this. It is private, social and very common.

### 3.2 What a person can do

- Keep a private address book of **families and people** (not Montra users, never matched against anyone, and nobody is ever notified).
- Record **events**, their own or others' (wedding, engagement, housewarming, birthday, festival, naming ceremony, condolence, other).
- Record **gifts given** and **gifts received**: cash (shagun envelope), or an item with an estimated value, a photo and a note.
- Before attending an event, see the **reciprocity history** with that family: what they gave you, what you gave them, at which events and when.
- Get a **suggested amount** from their own rule (for example "what they last gave + 10 %, rounded to end in 1").
- Use **envelope-counting mode** at their own event to enter dozens of envelopes quickly, then check the total against the cash counted.
- Set a **gifting budget** for a season ("Wedding season Nov–Feb") and see what's planned against it.
- Share the register with **one household co-editor** (such as a spouse or parent).

### 3.3 Concepts

| Concept | Meaning |
|---|---|
| Family / person card | A private contact: name, optional relation, city label, notes, and family members listed under one card. |
| Event | An occasion with a date, a type and a host. "Our event" means the person is the host. |
| Gift | Given or received, cash or item, value, linked to an event and a family. |
| Reciprocity | Given vs received with a family, over time. **This is shown as history, never as a debt.** The screen says so plainly: "This is a record, not money owed." |
| Shagun rounding | An optional rule that rounds a suggested amount up to end in 1 (₹500 → ₹501, ₹1,100 → ₹1,101). |

### 3.4 End-to-end flows

**A. Record a gift you gave**
1. **Gifts → Add → I gave.** Pick or create the family, pick or create the event (type, date, host family), choose cash or item, and enter the amount or estimated value. Optionally add a photo of the gift and a note ("gave with Ma, from both of us").
2. Optionally **record the payment**: link an existing transaction or create one (category "Gifts given") from an account. This then shows in spending as usual.
3. It is saved to the family's timeline.

**B. Before attending an event (the core moment)**
1. The person adds an upcoming event: "Neha's wedding, 12 Dec, Sharma family". It appears in the planning calendar and in Upcoming on the dashboard.
2. The event page shows the **Reciprocity card**:
   - "Sharma family gave you ₹2,101 at your wedding (Feb 2021) and ₹1,101 at the housewarming (Aug 2023)."
   - "You gave them ₹1,001 at Ravi's mundan (2022)."
   - **Suggested: ₹2,301**, using their rule "last received + 10 %, shagun rounding". **Why this number** expands the calculation.
3. They set a **planned amount**. It counts towards the season budget.
4. After the event they tap **Mark given**. The amount is pre-filled and they can change it.

**C. Your own event: envelope counting mode**
1. On "Our event", tap **Count envelopes**.
2. A fast entry screen opens: type the family name (with autocomplete from the address book; a new name creates a card on the fly), the amount, and an optional envelope number. Press Enter for the next one. An item can be entered with a value and a photo.
3. A running total and count stay at the top.
4. **Finish:** enter the total cash actually counted (or use the Cash Drawer counter). Montra shows any difference ("Entries ₹1,24,503 · Counted ₹1,24,003 · ₹500 difference") and lists the entries so they can be checked.
5. Optionally **deposit it**: record income (category "Gifts received") into an account, as one transaction or split across accounts.
6. Each family's card now shows what they gave at this event.

**D. Season budget**
- Create a season with a date range and a budget amount per currency. Planned and given gifts in that range count against it. It works like a simple budget, with alerts at 80 % and 100 % using the existing budget-alert behaviour.

**E. Share with a co-editor**
- Invite one friend (a Montra user) as co-editor. They see and edit the whole register. Entries show who added them. Removing the co-editor stops their access at once. Their past entries stay and show as "added by a former editor".

### 3.5 Suggestion rule (deterministic)

The person picks one rule. They can change it anytime and override it on any event.
1. **Match last received** from this family (default).
2. **Last received + X %** (X from 0 to 100).
3. **Fixed by relation:** a table such as Close family ₹5,001, Relative ₹2,101, Friend ₹1,101, Colleague ₹501.
4. **Average of what they gave**, over all events.

Then optional shagun rounding. If there's no history with the family, the rule falls back to the relation table, or to "no suggestion". Every suggestion shows its working.

### 3.6 Rules and edge cases

- Families and people here are **never matched to Montra users** and never contacted. No contact upload is needed or used.
- Cash gifts can be in any currency, one currency per gift. Reciprocity totals stay separate per currency.
- An item's estimated value is labelled "estimated" everywhere.
- Condolence events use a quiet style: no celebratory icons, and suggestions are off by default.
- Deleting a family card is allowed only if it has no gifts; otherwise it can be archived.
- Fair use: 5,000 gifts and 2,000 family cards per person.

### 3.7 Screens

- **Gifts home:** upcoming events with planned amounts, season budget progress, recent entries, and search by family.
- **Family card:** a timeline of every event and gift both ways, totals per currency, and notes.
- **Event page:** the Reciprocity card, the planned amount, and given or received entries.
- **Envelope mode:** full-screen and keyboard-first, with large tap targets on mobile.
- **Export:** CSV or PDF of the register, or of one event (for example "Our wedding — gifts received").

### 3.8 Notifications

Only for the person themselves: "An event in your gift register is in 3 days." No names and no amounts.

### 3.9 Data it needs

Family/person cards; events (type, date, host, ours or theirs); gifts (direction, kind, amount or estimated value, currency, event, family, photo, linked transaction); suggestion rule; seasons; co-editor; audit trail.

### 3.10 Acceptance criteria

- [ ] Nobody outside the owner and co-editor can ever see any part of the register.
- [ ] The reciprocity view never uses the words "owe", "due" or "debt".
- [ ] Envelope mode supports entering 100 envelopes in under 10 minutes on mobile (tested with a keyboard-first flow).
- [ ] Every suggested amount can be expanded to show its calculation.

---

## 4. Think Twice — Cooling-Off Wishlist

### 4.1 Why it is unique

Budgets react **after** money is spent. Think Twice works **before**: the person parks a purchase, Montra makes them wait a cooling-off period they chose, then asks them to decide with their real budget and upcoming bills in view. Money they decide not to spend is counted as **kept**, and can be planned into a goal. After a purchase, a **regret check** builds a personal record of which kinds of purchases were worth it. Shopping apps have wishlists, but none is tied to the person's own budgets, bills and goals.

### 4.2 What a person can do

- Add a wanted item: name, price, currency, optional https link, category, "why I want it", and an optional photo.
- Have a cooling-off period applied by their own rules (by price or category), or choose one.
- Update the price while waiting and see the change.
- Ask **one friend** for a yes/no opinion (an accountability buddy).
- At the end of the wait, decide: **Buy**, **Skip** or **Wait longer**.
- Link the actual purchase when it happens.
- Plan skipped money into a goal.
- 30 days after buying, answer **Worth it?** (Yes / Meh / Regret).
- See their stats: money kept, average wait, buy vs skip, and regret rate by category.

### 4.3 States

```
waiting ──cool-off ends──▶ ready_to_decide ──buy──▶ bought ──regret check answered──▶ reviewed
   │                           │ skip ─▶ skipped (amount counted as kept)
   │                           │ wait longer ─▶ waiting (new end date)
   └── "buy now anyway" (confirm) ──▶ bought (flagged impulse)
   └── remove ──▶ removed (not counted anywhere)
```

### 4.4 Cooling-off rules

The person sets tiers once, in settings. Defaults:

| Price (in base currency) | Wait |
|---|---|
| Under ₹1,000 | 24 hours |
| ₹1,000 – ₹9,999 | 72 hours |
| ₹10,000 – ₹49,999 | 7 days |
| ₹50,000 and above | 30 days |

They can add category overrides (for example "Gadgets: always at least 7 days"). An item in another currency is compared using a disclosed rate. If there's no rate, the person picks the wait themselves.

### 4.5 End-to-end flows

**A. Add**
1. **Think Twice → Add** (also available as a share target on mobile: share a product link from any app into Montra, which pre-fills the link; Montra doesn't fetch the page).
2. Enter the name, price, category and "why". The wait is shown from the rules ("You'll decide on Fri 21 Nov"), and the person can lengthen it but not shorten it below their rule without confirming.
3. Saved as `waiting`. A countdown shows on the card.

**B. While waiting**
- **Update price:** a history of prices with dates is kept, and the card shows "↓ ₹1,200 since you added it".
- **Ask a buddy:** pick one friend. They get "{name} wants your opinion on a purchase." They see the name, price, "why" (if shared) and link, and answer 👍 / 👎 with an optional short comment. One buddy per item. The buddy can't see anything else about the person.
- **Buy now anyway:** asks for confirmation ("You set a 7-day wait. Buy now?"). If confirmed, the item becomes `bought` and is marked **impulse**.

**C. Decide (the core moment)**
1. When the wait ends: notification "An item on your Think Twice list is ready for a decision."
2. The **decision screen** shows:
   - The item, the price now vs when added, and the buddy's answer.
   - **Budget check:** the related category budget's remaining amount this period, and the budget pace after this purchase (using the existing budget calculation).
   - **Before next income:** bills, recurring payments and subscription renewals due before the person's next recurring income date, from existing planning data. "₹18,400 of bills are due before your next salary on 1 Dec."
   - **Your history:** "You marked 2 of 3 gadget purchases 'Regret'." (Shown only after there are 3 or more reviews in that category.)
3. They choose:
   - **Buy:** the item becomes `bought`. Montra watches for the matching transaction (same amount within ±10 % and a matching category or merchant, within 14 days) and offers **Link this purchase**. The person can also link one by hand, or create the transaction.
   - **Skip:** the item becomes `skipped`. The price at decision time is added to **Kept**. Optionally, **Plan it into a goal** creates a *planned* contribution on a chosen goal (Montra never moves money; the person records it when they actually move it).
   - **Wait longer:** pick a new period.

**D. Regret check**
- 30 days after `bought` (configurable to 7, 30 or 90 days): "How's that purchase working out?" with **Worth it / Meh / Regret** and an optional note. The item becomes `reviewed`.
- If the item is in Things I Own (feature 5), the check also appears there.

**E. Stats**
- Money kept per currency (this month, this year, all time).
- Buy / skip / impulse counts, average wait, and the share of items whose price dropped while waiting.
- Regret rate by category. After 5 or more reviews in a category, the person can tap **Make waits longer for {category}**, which adds a rule override. Montra never applies it on its own.

### 4.6 Rules and edge cases

- **Kept** is labelled honestly: "Money you decided not to spend on items you listed." It is not counted as income or savings anywhere else.
- A removed item counts nowhere. A skipped item can later be **reopened** (back to `ready_to_decide`), which takes its amount out of Kept.
- Links must be https and are never fetched by the server.
- The buddy's opinion is visible only to the owner. The buddy can't see the decision unless the owner chooses to share it.
- Fair use: 300 open items per person.

### 4.7 Screens

Think Twice list (tabs: Waiting, Decide, Bought, Skipped), item detail, decision screen, a stats page, and a dashboard widget `think_twice` (items ready to decide, money kept this month).

### 4.8 Notifications

"An item on your Think Twice list is ready for a decision." · "{name} wants your opinion on a purchase." · "{name} answered your Think Twice question." · "How's that purchase working out?"

### 4.9 Data it needs

Wishlist items (price history, wait end, status, impulse flag, linked transaction, linked goal contribution); wait rules; buddy request and answer; regret reviews; computed stats.

### 4.10 Acceptance criteria

- [ ] The decision screen's budget and bills figures match the Budgets and Calendar screens exactly.
- [ ] Kept totals change only on skip and reopen, and are kept separate per currency.
- [ ] Skipping never creates a recorded goal contribution, only a planned one, and only if the person asks.
- [ ] The buddy can't see anything beyond the shared item.

---

## 5. Things I Own

### 5.1 Why it is unique

Expense trackers forget a purchase once it is recorded. But a ₹60,000 phone, a ₹45,000 AC or a ₹1.2 lakh scooter keeps costing money and keeps rights: a **return window**, a **warranty**, **servicing**, repairs and finally **resale**. Things I Own turns a purchase into an item with a life: reminders before the return window and warranty end, a service log, total cost of ownership, cost per use, and a ready-made **claim pack** when something breaks. Separate warranty apps exist, but none is joined to the purchase, the receipt and the spending.

### 5.2 What a person can do

- Create an item from a transaction, from a receipt, or by hand.
- Store the invoice, warranty card, photos, model, serial number, seller, purchase price and where it is kept.
- Track the **return window**, **warranty** (manufacturer plus extended) and **insurance**.
- Set **service schedules** (AC every 6 months, car every 10,000 km or 1 year) and log services and repairs with costs.
- See **total cost of ownership** and **cost per use**.
- Generate a **claim pack** (a PDF with the invoice, warranty card, item details and service history) to download and send to a service centre.
- Record the end of the item's life: sold (with the sale price), given away, discarded, lost or stolen.
- See a **home inventory** with values by room and category, for insurance.

### 5.3 States

```
owned ──▶ lent (via Lend & Borrow) ──returned──▶ owned
  │──▶ in_repair ──back──▶ owned
  └──▶ sold | given_away | discarded | lost | stolen   (all terminal, history kept)
```

Coverage badges are computed on each item: **Returnable** (within the return window), **In warranty**, **Extended warranty**, **Insured**, **Out of warranty**.

### 5.4 End-to-end flows

**A. Create from a purchase**
1. On a transaction or receipt, tap **Track this item**. (For transactions over a threshold the person sets, default ₹5,000, in categories such as Electronics, Appliances, Furniture or Vehicles, the transaction page shows a gentle **Track warranty?** prompt that can be dismissed for good.)
2. The name, price, date, seller (merchant) and invoice (the receipt's pages) are pre-filled.
3. The person adds:
   - **Return window:** days from purchase (presets 7 / 10 / 15 / 30).
   - **Warranty:** months, and the start date (purchase date by default, or the installation date).
   - **Extended warranty or insurance:** provider, end date, an optional policy reference label (last 4 characters only), and its cost (optionally linked to its transaction, which adds to the cost of ownership).
   - Optional model, serial number, room or location, category, and photos.
4. Saved. Reminders are scheduled.

**B. Reminders**
| When | Text |
|---|---|
| 2 days before the return window closes | "Return window closing soon for an item you track." |
| 30 days and 7 days before warranty ends | "Warranty ending soon for an item you track." |
| Service due (by date) | "Service due for an item you track." |
| Insurance renewal (30 days before) | "Cover renewal coming up for an item you track." |

Each reminder links to the item. Before warranty ends the item page shows **Check it now**: a short checklist ("Any issues? Book a free check-up before cover ends").

**C. Service and repairs**
1. **Add service or repair:** date, kind (scheduled service, repair, part replacement, cleaning), provider, cost (link or create a transaction), under warranty yes/no, and notes and documents (job card).
2. If the item has a service schedule, the next due date moves forward. Schedules can be by time (every N months), by usage (every N km or hours, using readings the person enters) or both, whichever comes first.
3. **Usage readings** (odometer, hours) can be logged at any time. For vehicles, fuel entries in My Price Book (feature 6) add readings automatically.

**D. Cost of ownership and cost per use**
- **Total cost of ownership** = purchase price + extended warranty or insurance + services and repairs + accessories linked to the item − sale price (if sold). It is shown per currency, with each part itemized.
- **Cost per use:** the person picks a way to count uses:
  - **Check-ins:** tap "Used it" (good for gym memberships, a camera or a musical instrument).
  - **Estimated frequency:** "about 5 times a week" (Montra computes estimated uses since purchase and labels it estimated).
  - **Usage reading:** km or hours, giving cost per km.
- It is shown as a falling curve over time: "₹38 per use, down from ₹2,400 in month one."

**E. Claim pack**
1. **Warranty claim → Create claim pack.**
2. The person ticks what to include: invoice, warranty card, photos, serial number, service history, and a description of the issue they type.
3. Montra produces a PDF to download or share through the phone's share sheet. There is **no public link** (as with every Montra file).
4. They can log the claim: opened date, reference label, status (Open / Approved / Rejected / Repaired / Replaced), and the outcome. A replaced item can be linked to a new item record with the warranty carried over.

**F. End of life**
- **Sold:** sale price, date, buyer label, and an optional link to or creation of an income transaction (category "Sale of personal items"). Total cost of ownership becomes net.
- **Given away:** optionally record it as a gift in the Gift Register.
- **Lost or stolen:** optional notes, and a link to an insurance claim if there is one.
- In every case reminders stop and history is kept.

**G. Home inventory**
- Group by room or category. Totals use purchase price or a current value the person enters (there is no automatic depreciation unless they turn on straight-line depreciation over N years, which is shown as "estimated").
- Export as PDF or CSV for insurance, with photos and serial numbers.

### 5.5 Rules and edge cases

- Serial numbers and model numbers are allowed. Card numbers, account numbers and policy numbers longer than 4 characters are refused (`contains_secret` / `masked_only`).
- Photos have location metadata stripped or are refused, as for community images.
- One transaction can back several items (a phone + case + screen guard bill), each with its own share of the price. The shares must add up to no more than the transaction amount.
- A voided linked transaction leaves the item in place with a warning.
- Items count toward the storage allowance through their documents.
- Fair use: 1,000 items per person.

### 5.6 Screens

Things I Own list (filters: Returnable now, Warranty ending in 60 days, Service due, by room); item detail (coverage badges, cost of ownership, cost per use, timeline of purchase, services, claims and readings); claim flow; inventory view; dashboard widget `ownership` (coverage ending soon, service due).

### 5.7 Data it needs

Items (name, category, room, purchase link, price share, model, serial, coverage terms, status, version); documents; coverage records (warranty, extended warranty, insurance); service schedules; service and repair entries; usage readings and check-ins; claims; disposal record.

### 5.8 Acceptance criteria

- [ ] Return-window and warranty reminders fire exactly once per threshold and stop when the item ends its life.
- [ ] Total cost of ownership equals the sum of its itemized parts, per currency.
- [ ] A claim pack never includes anything the person didn't tick, and has no public URL.
- [ ] Estimated figures (uses, depreciation) are always labelled "estimated".

---

## 6. My Price Book

### 6.1 Why it is unique

Official inflation numbers rarely match what a household feels. My Price Book tracks **the prices the person actually paid** for the things they buy repeatedly (milk, rice, petrol, cooking gas, the maid's salary, a haircut), at the stores they actually use, and works out **their own inflation rate**. It also catches **shrinkflation** (same price, smaller pack) and shows **where they paid least**. Everything comes from their own records. There are no outside price feeds and no AI.

### 6.2 What a person can do

- Create **tracked products** with a unit (kg, g, L, ml, piece, pack, km, hour, visit, month).
- Add prices from **receipt line items** (reviewed values), from transactions, or by hand (a quick "price check" with the store name and price, even without buying).
- See per-unit price history for each product, by store.
- See the **cheapest store in the last 90 days** among their own purchases.
- Get a **you paid more than usual** hint when they enter a price.
- See **My inflation**: year-on-year change of their own basket, weighted by what they actually spend.
- Use **fuel mode** for vehicles: litres, price and odometer reading, giving mileage and cost per km.

### 6.3 End-to-end flows

**A. Create a tracked product**
1. **Price Book → Add product:** name ("Amul Taaza milk"), a group ("Milk") so brands can be compared, a unit, and a default pack size (500 ml).
2. Optionally **auto-capture**: a rule matching receipt line-item text (contains / starts with / equals) for this product, and the merchants it applies to. This reuses the matching options of category rules.

**B. Add a price point**
- **From a receipt:** after a receipt is reviewed, line items that match an auto-capture rule are suggested: "3 tracked products found on this receipt. Add prices?" Each suggestion shows the pack size and quantity, and the person confirms or edits them. Unmatched lines have **Track this product**.
- **From a transaction** (for single-item purchases such as petrol, a haircut or a gas cylinder): tap **Add to Price Book** on the transaction, enter the quantity and unit, and the price is the transaction amount.
- **By hand:** a quick price check (store, price, pack size, date) without linking a purchase. It is marked "seen, not bought" and is shown in history but **excluded from My inflation**.

Each price point stores the date, store (merchant), pack size, quantity, total paid, currency and the computed **per-unit price** (for example ₹/L), all in exact minor units with the rounding shown.

**C. Usual-price hint (deterministic)**
- When a new price point is at least 15 % above the median per-unit price of the last 5 price points for that product (all stores), the entry shows "You usually pay ₹54/L. This is ₹60/L (+11 %)." (The threshold can be set from 5 % to 50 %.) Products need at least 3 earlier points.
- Optionally, this can also appear as an insight in the existing Insights feature (`price_above_usual`), with the same "Why am I seeing this".

**D. Shrinkflation flag**
- If a product's pack size drops while the price per pack stays within ±2 % of the last point at the same store, the product is flagged: "Pack got smaller: 500 g → 450 g at the same price. That's an 11 % per-unit increase."

**E. My inflation**
1. **Basket:** every tracked product with at least one *bought* price point in both the last 12 months and the 12 months before that.
2. **Weights:** each product's share of what the person actually spent on it in the earlier 12 months.
3. **Change per product:** average per-unit price over the last 12 months ÷ average over the earlier 12 months − 1.
4. **My inflation** = weighted average of the changes. It is shown per currency with the full table: product, weight, old price, new price and change.
5. It is labelled honestly: "Based on {n} products you track, {coverage}% of your spending last year." If coverage is under 10 % of their spending, a note says the figure covers a small part of their spending.
6. The person may enter an official figure for comparison by hand ("Official CPI: 5.4 %"). Montra never fetches one.

**F. Fuel mode**
1. Mark a tracked product as fuel and link it to a vehicle in Things I Own.
2. Each fill-up asks for litres, price per litre (or total), odometer reading and whether the tank was filled to full.
3. Mileage is computed **only between two full-tank fills** (the standard method), shown as km/L, and cost per km = fuel cost ÷ distance. A partial fill is carried into the next full-to-full calculation.
4. Odometer readings also feed the vehicle's service schedule.

### 6.4 Screens

Price Book list (products with their latest per-unit price and a 12-month change chip); product page (a per-unit price chart with a line per store, a table of points, the cheapest store in 90 days, pack-size changes); My inflation page; vehicle fuel page (mileage trend, cost per km, monthly fuel spend).

### 6.5 Rules and edge cases

- Prices in different currencies are never mixed. A product's history is per currency.
- Units convert only within the same dimension (g↔kg, ml↔L). A product's unit can't change once it has points (`unit_locked`).
- Discounts: the per-unit price uses what was actually paid. An optional "MRP" field records the label price and shows the discount.
- "Seen, not bought" points are shown with a hollow marker and never count in inflation or weights.
- Fair use: 500 tracked products, 20,000 price points.

### 6.6 Data it needs

Tracked products (group, unit, default pack, auto-capture rules); price points (product, date, store, pack size, quantity, paid, per-unit price, bought or seen, links to the receipt line or transaction); fuel fill-ups (litres, odometer, full tank); computed inflation snapshots.

### 6.7 Acceptance criteria

- [ ] Every per-unit price and every inflation figure can be reproduced from the table shown on screen.
- [ ] Hints and shrinkflation flags need the stated minimum history and say which points they used.
- [ ] Mileage is computed only from full-to-full fills.

---

## 7. Cash Drawer

### 7.1 Why it is unique

India still runs a lot on cash, and cash accounts in trackers always drift: people forget to log a chai, a tip or an auto ride. Cash Drawer lets a person **count physical cash by notes and coins in a few taps**, compare it with the tracked balance, and **fix the gap honestly**, either by adding what they forgot or by recording an "unexplained" amount. Over time they see their **cash leak**. They can also split physical cash into **envelopes** (rent, groceries, kids' fees), as many families already do.

### 7.2 What a person can do

- Count cash with a denomination counter for the account's currency.
- Compare the count with the tracked balance and resolve any difference.
- Quickly add the expenses they forgot, straight from the count screen.
- See the cash leak trend (the unexplained amount per month).
- Record an ATM withdrawal or a cash deposit as a transfer in one tap.
- Split cash into **envelopes**: sub-balances inside one cash account, each with its own target.
- Get a **count reminder** (weekly, every two weeks or monthly).

### 7.3 End-to-end flows

**A. Count**
1. On any account of type `cash`, tap **Count cash**.
2. The denomination grid shows notes and coins for the currency. For INR the defaults are notes 500, 200, 100, 50, 20, 10 and coins 20, 10, 5, 2, 1. The person can add or hide denominations, for example old notes still held. Each row has − and + buttons and a number field, and shows its subtotal.
3. A live total shows at the top. **Done** compares it with the tracked balance as of now.
4. Results:
   - **Matches:** "Counted, matches." A `count` record is saved and the account's "last counted" date is set.
   - **Less cash than tracked** (the usual case): "₹340 less than Montra expects." Options:
     1. **Add forgotten expenses:** a quick-add list (amount, category, optional note; date defaults to today). The remaining difference updates live as items are added.
     2. **Record the rest as unexplained:** creates a balance adjustment with reason `cash_count_unexplained`, which uses the existing adjustment flow and audit trail. **Unexplained spending** is shown in analytics as its own line, not mixed into a category.
     3. **Leave it**: the count is saved with the open difference and nothing changes.
   - **More cash than tracked:** options are **Add forgotten income** (a refund, money received, or a forgotten ATM withdrawal) or record an unexplained adjustment.

**B. ATM and deposit shortcuts**
- On a cash account: **Withdrew from ATM** (choose the bank account, amount, optional ATM fee) creates a transfer from bank to cash. **Deposited cash** does the reverse. Neither counts as spending; only the ATM fee does.

**C. Envelopes**
1. **Envelopes → Add:** name, optional monthly target, colour.
2. Cash in the account is split across envelopes plus an **Unassigned** envelope. The envelopes always add up exactly to the account balance.
3. **Fill envelopes:** after an ATM withdrawal or on payday, a screen moves Unassigned money into envelopes (or between envelopes). These moves are not transactions.
4. Each cash expense picks an envelope (default: Unassigned, or the envelope linked to the expense's category). If an envelope would go below zero, the person is warned and can take the money from another envelope.
5. A count can be done per envelope (optional) or for the whole drawer.
6. Envelopes reset monthly if the person chooses. Any leftover stays or returns to Unassigned.

**D. Reminders and the trend**
- A count reminder at the chosen frequency: "Time to count your cash."
- **Cash leak:** a monthly chart of unexplained amounts per cash account, with the share of cash spending that was unexplained.

### 7.4 Rules and edge cases

- Counting is available only on `cash` accounts (and in a kitty held as cash, see 1.6 E).
- The denomination list depends on the currency. Unknown currencies get a free-form "add denomination" list.
- A count records the timestamp and the balance at that time. Back-dated transactions entered later show the count as "balance changed since this count".
- Envelopes are an organizing layer only. They never change balances or analytics categories.

### 7.5 Screens

Count screen (big tap targets, works one-handed, with haptic feedback on mobile); count result and resolve sheet; envelope board; cash-leak chart; count history on the account.

### 7.6 Data it needs

Denomination sets per currency (plus the person's custom ones); counts (account, timestamp, per-denomination quantities, total, tracked balance, difference, resolution); envelopes (name, target, balance share); envelope moves; envelope on cash transactions.

### 7.7 Acceptance criteria

- [ ] A count's total equals the sum of denomination × quantity, exactly.
- [ ] After resolution, the account balance equals the counted amount (unless the person chose Leave it).
- [ ] Envelopes always add up to the account balance; a mismatch is impossible to save.
- [ ] Unexplained adjustments appear in analytics as their own line, never inside a category.

---

## 8. Money Map & Trusted Contact

### 8.1 Why it is unique

When someone dies or is hospitalized, their family often doesn't know which banks they used, which policies exist, who owes them money, which bills will keep debiting, or where the locker key is. Huge amounts of money go unclaimed every year for exactly this reason. Money Map lets a person keep a **structured map of their financial life (without any passwords or numbers)** and nominate **trusted contacts** who receive it **only under release rules the person controls**: an inactivity check with a waiting period they can cancel. No expense tracker does this. It builds directly on Lend & Borrow, Things I Own, Subscriptions, Bills and Accounts that Montra already holds.

### 8.2 Hard rules (non-negotiable)

- Money Map **never stores** passwords, PINs, OTPs, CVVs, net-banking IDs, full account, card or policy numbers, or Aadhaar or PAN numbers. Fields accept only the last 4 characters and labels. Free text is checked with the `contains_secret` filter and refused if it matches.
- Trusted contacts get **read-only** access to what the person chose, and only after release. They can never see transactions unless the person explicitly included summaries.
- The person can see, change or revoke everything at any time, and every view by a contact is logged and shown to the person while they are active.
- Montra makes **no legal claim**. The screens say: "This is not a will or a legal nomination. Update nominations with your bank and insurer too."

### 8.3 What a person can do

- Build a Money Map in sections (all optional):
  - **Accounts:** pulled from Montra accounts (name, institution label, type, last digits), plus accounts not tracked in Montra.
  - **Insurance:** type (life, health, vehicle, home), insurer, policy label (last 4), sum assured as a label, nominee name, renewal date, and where the policy document is kept.
  - **Investments:** type (FD, PPF, EPF, mutual funds, stocks, gold, real estate, NPS), institution or platform, label, and nominee.
  - **Loans and liabilities:** home loan, car loan, credit cards (from Montra accounts) and informal debts (from Lend & Borrow).
  - **Money owed to me:** open IOUs from Lend & Borrow, which update automatically.
  - **Recurring commitments:** bills, subscriptions and recurring rules from Montra, each marked **Continue**, **Cancel** or **Decide later**, with a note.
  - **Valuables and documents:** locker (bank and branch label), property papers, and important items from Things I Own.
  - **People to contact:** CA, insurance agent, lawyer, employer HR — name, role and how to reach them (phone or email, entered by the person).
  - **A letter:** free text to the trusted contacts (also checked for secrets).
- See a **completeness score** per section (simple: sections filled / sections marked relevant).
- Get a **review reminder** every 6 months: "Review your Money Map."
- Nominate **1–3 trusted contacts** (Montra friends), choose which sections each sees, and set release rules.

### 8.4 Release rules

The person chooses:

| Setting | Options | Default |
|---|---|---|
| Inactivity period | 30, 60, 90, 180 days without signing in **and** without answering a check-in | 90 days |
| Check-in attempts | 3 attempts over the grace period, by email + push + in-app | 3 over 14 days |
| Waiting period after a contact asks | 3, 7, 14 days, during which the person can deny | 7 days |
| Who can ask | Any one contact / two contacts must both ask | Any one |
| Manual share | Share now with a contact (no release needed), revocable | Off |

### 8.5 Release states

```
active_owner
   │ inactivity period passes
   ▼
check_in_pending ──owner taps "I'm here" (any time)──▶ active_owner
   │ all check-ins unanswered
   ▼
contact_may_request ── a contact taps "Request access"
   ▼
waiting_period ──owner denies or signs in──▶ active_owner (contact told "access was not released")
   │ waiting period ends with no answer
   ▼
released ──owner signs in later──▶ owner sees full access log; can revoke (back to active_owner)
```

### 8.6 End-to-end flows

**A. Build the map**
1. **Settings → Money Map → Start.** A short explainer covers what it is, what is never stored and how release works.
2. A guided, section-by-section build. Sections that can be pulled from Montra show the existing records with checkboxes ("Include these 4 accounts?"). Pulled items stay **live**: a renamed account or a new IOU updates the map automatically, and the snapshot is taken at release.
3. Every free-text field shows a "never enter passwords or full numbers" hint. Text that matches the secret patterns is refused, with the field and a code (`contains_secret`).
4. The person sees a preview of exactly what each contact would see.

**B. Nominate a trusted contact**
1. Choose a Montra friend and the sections they can see.
2. The contact gets: "{name} has named you as a trusted contact." They open an explainer (what it means, nothing visible now) and **Accept** or **Decline**. They see the person's name only, never the content.
3. Accepted contacts are listed with the date. The person can remove a contact anytime, and the contact gets "You're no longer a trusted contact for {name}."

**C. Inactivity and check-ins**
1. Montra tracks the last sign-in and the last check-in answer.
2. When the inactivity period passes, check-in 1 is sent: "Are you okay? Tap to confirm it's you." Any sign-in also counts.
3. Further attempts are sent across the grace period.
4. If none is answered, the state becomes `contact_may_request`. **Contacts are not notified automatically.** They see a **Request access** button the next time they open the person's trusted-contact card. Optionally, the person can choose "Notify my contacts when they can request", which is off by default to avoid alarming people.

**D. Request and waiting period**
1. A contact taps **Request access** and optionally adds a note ("He's in hospital").
2. The person gets an urgent notification on every channel, which ignores quiet hours: "Someone requested access to your Money Map. If this is a mistake, deny it." **Deny** needs the person to sign in (with two-step verification if it's on).
3. If two contacts are required, the waiting period starts only once both have asked.
4. When the waiting period ends with no denial, the state becomes `released`.

**E. Release**
1. Each contact gets "{name}'s Money Map is now available to you," and sees a **read-only snapshot** of only their permitted sections, with a "Snapshot as of {date}" header.
2. They can download a PDF copy, which is watermarked with their name and the date.
3. Every view and download is logged.
4. If the person signs in later, they see a banner "Your Money Map was released on {date}," with the access log and a **Revoke** button. Revoking removes access at once, and contacts are told access was withdrawn. Downloads already made cannot be recalled, and the screen says so before release.

**F. After the person's account is deleted**
- If the account is deleted while the map is released, the snapshot stays available to the contacts for 90 days, then is purged.
- If the account is deleted while the map has not been released, the map is deleted with it, as with any other data.

### 8.7 Screens

- **Money Map home:** sections with completeness, last-reviewed date, the trusted contacts list, release settings, and the access log.
- **Section editors**, with "pull from Montra" pickers.
- **Preview as {contact}.**
- **Contact side:** a list of "People who trust you" with each person's state (nothing visible / can request / waiting / released) and the snapshot viewer once released.

### 8.8 Notifications (safe text)

| Event | Who | Text |
|---|---|---|
| Named as a contact | Contact | "{name} has named you as a trusted contact." |
| Check-in | Owner | "Are you okay? Tap to confirm it's you." |
| Access requested | Owner (urgent, every channel) | "Someone requested access to your Money Map." |
| Released | Contacts | "{name}'s Money Map is now available to you." |
| Denied or revoked | Contacts | "Access to {name}'s Money Map was not released." / "…was withdrawn." |
| Review | Owner | "Review your Money Map." |

### 8.9 Security

- Sensitive actions (adding or removing contacts, changing release rules, manual sharing, denying a request) require a recent re-authentication.
- Releasing never happens while the owner has an active session in the last 24 hours. Any sign-in by the owner during the waiting period cancels the release.
- All Money Map content is encrypted at rest with a separate key purpose, never included in logs, and never shown to staff.
- A dedicated consent, `money_map_release`, is versioned and recorded when release rules are first saved.
- Abuse protection: a contact can request at most once per release cycle. A denied request blocks that contact from requesting again for 30 days.

### 8.10 Data it needs

Map sections and entries (with links to live Montra records); trusted contacts (status, sections, acceptance); release settings; release state machine and check-in log; requests; snapshots; access log; consent record.

### 8.11 Acceptance criteria

- [ ] No field anywhere in Money Map accepts a full account, card, policy, Aadhaar or PAN number, or anything matching a password or OTP pattern.
- [ ] Before release, a contact can never see any content, and can't even tell whether the map has entries.
- [ ] Any owner sign-in or check-in answer cancels a pending release.
- [ ] Every contact view or download appears in the owner's access log.
- [ ] Revoking removes access at once.

---

## 9. Cross-feature connections

| From | To | Connection |
|---|---|---|
| Kitty | Cash Drawer | The holder counts kitty cash with the denomination counter. |
| Kitty | Lend & Borrow | A member's open kitty position can be moved into group balances, then into an IOU. |
| Lend & Borrow | Gift Register | Forgiving a loan can be recorded as a gift given. |
| Lend & Borrow | Things I Own | Lending an owned item puts it in the `lent` state. |
| Think Twice | Things I Own | A bought item can become a tracked item, and the regret check shows on both. |
| Think Twice | Goals | Skipped money can become a planned goal contribution. |
| Things I Own | Price Book | A vehicle's fuel entries feed mileage and service-by-km schedules. |
| Things I Own | Gift Register | Giving an item away can be recorded as a gift. |
| Price Book | Receipts | Reviewed line items feed price points. |
| Gift Register | Cash Drawer | An envelope count total can be checked with the denomination counter. |
| Money Map | Accounts, Bills, Subscriptions, Recurring, IOUs, Things I Own | Live sections pull from these. |

### New dashboard widgets

`lend_borrow`, `think_twice`, `ownership`, `kitty` (my active kitties and positions), `gift_events` (upcoming gift events), `cash_drawer` (last counted, envelopes). They follow the existing widget layout rules: new widgets appear at the end, visible, and can be hidden or reordered.

### New calendar item kinds

IOU promise dates, item due-back dates, gift events, Think Twice decision dates, warranty and return-window ends, service due dates, Money Map review.

### New search sections

IOUs (by person name), owned items (name, model, serial), tracked products, gift families and events, wishlist items.

### Data export and deletion

Every new record is included in the full data export as its own JSON section. On account deletion:
- Private records (gifts, wishlist, items, price book, cash counts, Money Map) are deleted.
- Shared records (shared IOUs, kitty contributions and settlements) keep the counterpart's history with the deleted person shown as "Deleted member", following the existing group rule.

---

## 10. Out of scope for this wave

- Any AI, OCR or model-based suggestion.
- Montra holding, collecting or moving money (kitty, IOUs and settlements stay user-reported).
- Fetching prices, product pages, CPI figures or warranty data from outside sources.
- Legal wills, nomination filing or any claim of legal effect for Money Map.
- Public profiles or leaderboards built on any of these features.
