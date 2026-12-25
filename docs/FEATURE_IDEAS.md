# Montra: Feature Review and Ideas

Status: In progress, see section 6 · Date: 2026-12-19

Based on `FEATURES.md`, the Wave 2 to 4 specifications and a keyword search of
the backend, web and mobile code for each main gap. A search can miss
something built under another name, so check again before specifying an idea.

**Left out on purpose:** anything using AI, and anything that needs a paid
service or heavy infrastructure (OCR, SMS sending, live prices, bank feeds,
video or large file storage). Everything below runs on the existing API,
worker and PostgreSQL. Montra's own rules also apply: free, private, no bank
linking, no moving money, no reading SMS, no advice.

Size: **S** = one or two screens, little or no new data · **M** = a new table or
two plus screens · **L** = a full feature area.

---

## 1. Improvements to existing features

### Money: daily use

| Feature today | What we can add | Size |
|---|---|---|
| **Transactions** | **Split one transaction across categories** (a ₹3,000 supermarket bill = groceries + clothes + medicine). Affects budgets, analytics and exports, so it needs care. | L |
| | **Offline add on mobile:** save on the phone, send when back online. Creates are already idempotent, so retries are safe. | M |
| **Quick Add** | **Paste a bank message:** the person pastes the text, fixed patterns fill amount, date and merchant, and they confirm. Montra never reads SMS itself. | M |
| | **Phone home-screen widget** and long-press shortcuts for favourites. | M |
| **Accounts** | **Hide amounts** with one tap, for use in public. | S |
| **Sign-in** | **App lock** on mobile with fingerprint, face or PIN. | S |
| **Statement imports** | **Remember the column mapping** for each account, so the next statement needs no setup. | S |
| | **Import from other expense apps** using CSV presets. | M |
| **Receipts** | Split receipt line items into categories (after split transactions). | M |
| **Cash Drawer** | Choose the envelope on recurring, imported and receipt expenses (today they use the default). | S |

### Planning

| Feature today | What we can add | Size |
|---|---|---|
| **Budgets** | **Copy a budget**, and suggest limits from the median of the last 3 to 6 months, with the calculation shown. | S |
| **Bills and calendar** | **Export to phone calendar** (.ics file). Titles without amounts by default. | S |
| **Forecast** | **Save and compare what-if scenarios** ("buy a car" against "wait"). Today a what-if is lost on leaving. | M |
| **Goals** | **Salary-day plan:** when income arrives, propose how to divide it between goals, bills and envelopes. The person confirms. | M |
| | Optional interest rate in the goal forecast (today it assumes none). | S |
| **Subscriptions** | **"Still using it?" check-in** every few months, giving cost per use. This fills the missing unused-subscription hint without any outside data. | S |
| **Loans** | **Compare loan offers** side by side before taking one: EMI, fees, total cost. | S |
| **Credit cards** | **Reward points ledger:** balance, expiry and redemptions. Today there is only an optional number on each statement. | M |
| | **"Which card today?"**: the card with the most interest-free days. | S |
| | Annual-fee waiver progress ("₹1.4 lakh of ₹2 lakh spent"). | S |
| **Investments** | Target allocation against actual; FD ladder view by maturity date. | S |
| **Insurance** | Health cover per family member; a printable emergency card. | S |
| **Tax Saver** | Mark a mutual fund as ELSS, so it stops being only "possible ELSS". | S |

### Shared and everyday life

| Feature today | What we can add | Size |
|---|---|---|
| **Group money** | **Saved split presets** ("Rent: 40/30/30"). Today a group saves only the method, not the shares. | S |
| | **Share a settle-up summary** as text or an image drawn on the device. | S |
| **Kitty** | Automatic reminder for members whose pledge is still open. | S |
| **Shopping lists** | Repeat a list weekly or monthly; group items by aisle. | S |
| **Price Book** | **Target price:** say so when a recorded price is at or below it. | S |
| **Things I Own** | One page per vehicle: fuel, service, insurance and cost per km together. The data already exists. | M |
| **Gift Register** | Yearly repeating events (birthdays, anniversaries) with a reminder. | S |
| **Analytics** | **Spending calendar:** a month grid with daily totals and no-spend days. | S |
| **Weekly Review** | A matching **month-end close**: reconcile accounts, review budgets, set up next month. | M |

---

## 2. New features

| # | Feature | What it does | Reuses | Size |
|---|---|---|---|---|
| 1 | **Household Help and Daily Hisaab** | Attendance and salary for a maid, cook or driver: leave, advances, festival bonus, month-end amount with the sum shown. The same log covers milk, newspaper, tiffin and water cans (quantity × rate, with skipped days). | Transactions, recurring, Price Book | M |
| 2 | **Chit Fund / Bhishi / Committee** | Members, monthly instalments, whose turn it is, bid discount and dividend, who has paid, and each person's real gain or cost. Records only; Montra never holds money. | Groups, Kitty, forecast | L |
| 3 | **Renewals and Documents** | Expiry reminders for passport, driving licence, PUC, vehicle registration, rent agreement and memberships. Labels and last 4 characters only. **No file upload**, so no storage cost. | Calendar, notifications, Money Map | S |
| 4 | **Family Members** | Tag an expense with who it was for (child, parent, pet) and see yearly cost per person: school, medical, clothes. Members are private labels, not accounts. | Transactions, analytics, insurance | M |
| 5 | **Event and Trip Planner** | Plan a wedding, festival or trip: estimated against actual per head, vendors, advances paid, balances due. | Budgets, groups, gifts, forecast | L |
| 6 | **Rent and Home** | For a tenant: rent, deposit to get back, yearly increase, notice date, move-in condition. For a landlord: rent received and pending per property. | Recurring, Tax Saver receipts | M |
| 7 | **Meter and Utility Tracker** | Electricity, gas and water readings, units per day, and a bill estimate from the slab rates the person enters. | Bills, forecast | M |
| 8 | **Vouchers and Gift Cards** | Remaining balance and expiry of gift cards, store credit and coupons, with a reminder. The code itself is not stored. | Notifications, transactions | S |
| 9 | **Pocket Money** | Allowance per child, what they spent and saved, managed by the parent. No child accounts. | Family Members, goals | S |
| 10 | **Freelance Income** | Clients, invoice records, paid and pending, money set aside for tax. No GST filing or tax calculation. | Claims, forecast | L |

---

## 3. Suggested order

1. **Quick wins:** hide amounts, app lock, remembered import mapping, copy a
   budget, split presets, calendar export, spending calendar.
2. **Distinctive and small:** Renewals and Documents, then Household Help and
   Daily Hisaab. Few trackers handle these everyday Indian needs.
3. **Biggest gap:** split transactions. Do it before Family Members and receipt
   splitting, because both build on the same transaction lines.
4. **Faster entry:** paste a bank message, offline add, home-screen widget.
5. **Larger bets:** Chit Fund, then the Event and Trip Planner.

## 4. Before adding more

- Montra already has more than 50 feature areas. New ones should be **optional
  and hidden until turned on**, or the menu will become hard to use.
- Wave 4 is still marked "in progress" in its specification and the changelog.
- Phone push, Google sign-in and web push are built but wait for the owner's
  credentials. Many ideas above depend on reminders, so enabling push adds more
  value than any single new feature.

## 5. Considered and left out

| Idea | Why not |
|---|---|
| Receipt scanning (OCR), smart categorization, chat | AI or paid processing |
| Bank sync, live share prices and NAVs | Paid data and legal review |
| Automatic SMS reading | Breaks Montra's privacy promise |
| UPI payment buttons | Montra never initiates payments |
| General document vault | Storage cost, and sensitive files |

## 6. Progress

| Phase | Feature | API | Web | Mobile |
|---|---|---|---|---|
| 1 | Remembered import mapping | Done | Done | To do: regenerate the client, show the note |
| 1 | Copy a budget | Not needed | Done | To do |
| 1 | Hide amounts | Not needed (per device) | Done | To do |
| 1 | Saved split presets | Done | Done | To do |
| 1 | Calendar export (.ics) | Not needed (built from GET /calendar) | Done | To do |
| 1 | Spending calendar | Not needed (GET /analytics/expenses by day) | Done | To do |
| 1 | App lock | Not needed (on device) | Not planned (mobile only) | To do: needs Flutter |
| 2 | Renewals and Documents | Done | Done | To do: needs Flutter |
| 2 | Household Help and Daily Hisaab | Done | Done | To do: needs Flutter |
| 3 | Split transactions | Done | Done | To do: needs Flutter |
