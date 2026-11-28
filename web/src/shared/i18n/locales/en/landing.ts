import type { Message } from '../../types';

/**
 * English `landing` messages (source of truth for their keys). The landing
 * page is public marketing copy: it describes only what exists today and
 * labels every figure as an example.
 */
const messages = {
  'landing.documentTitle': 'Free, private money management',
  'landing.exampleLabel': 'Example figures, not real data.',
  'landing.screens.caption': 'Screens from the Android app, with example data.',
  'landing.screens.heroCaption':
    'Screens from the Android app, with example figures, not real data.',
  'landing.hero.cycle.summary':
    'A phone shows the app’s Home, Budget, Balances and Insight screens in turn.',
  'landing.hero.cycle.pause': 'Pause app screens',
  'landing.hero.cycle.play': 'Play app screens',
  'landing.screens.home':
    'Home screen of the Montra Android app: balances, spending this month, budgets and what is coming up (example data).',
  'landing.screens.transactions':
    'Transactions screen: a list of recorded expenses, income and transfers (example data).',
  'landing.screens.budget':
    'Budget screen: a monthly limit with spent, remaining and pace (example data).',
  'landing.screens.planning':
    'Planning screen: bills, recurring payments and subscriptions on a calendar (example data).',
  'landing.screens.group':
    'Group screen: shared expenses, who owes whom and settlements (example data).',
  'landing.screens.goals':
    'Goals screen: savings targets with progress and milestones (example data).',
  'landing.screens.insights':
    'Insights screen: rule-based findings with their calculations (example data).',
  'landing.screens.insightDetail':
    'Insight detail screen: a savings suggestion with its calculation over 1, 6 and 12 months and its assumptions (example data).',
  'landing.screens.addExpense':
    'Add expense screen: amount, merchant, category and account (example data).',

  // Sticky chapter navigation and the language toggle
  'landing.chapters.label': 'Page sections',
  'landing.chapters.track': 'Track',
  'landing.chapters.budgets': 'Budgets',
  'landing.chapters.plan': 'Bills',
  'landing.chapters.goals': 'Goals',
  'landing.chapters.groups': 'Groups',
  'landing.chapters.insights': 'Insights',
  'landing.chapters.privacy': 'Privacy',
  'landing.chapters.faq': 'FAQ',
  'landing.language.label': 'Language',
  'landing.theme.toDark': 'Switch to dark theme',
  'landing.theme.toLight': 'Switch to light theme',

  // Hero
  'landing.hero.eyebrow': 'Free · Private · Exact to the paisa',
  'landing.hero.line1': 'Know your money.',
  'landing.hero.line2': 'Share it fairly.',
  'landing.hero.line3': 'Keep it private.',
  'landing.hero.lede':
    'Montra is a free app for your accounts, budgets, bills, goals and the friends you split with. You add what happened; Montra keeps it exact to the paisa and never asks for a bank password.',
  'landing.hero.cta.primary': 'Create your free account',
  'landing.hero.cta.secondary': 'Sign in',
  'landing.hero.note': 'Free for everyone. No plans, no paywall, no ads.',
  'landing.hero.summary':
    'five expenses tally up to ₹5,874.84 this month; a food budget stands at ₹4,320.00 of ₹10,000.00 and is on track; and a ₹2,347.00 dinner for three splits exactly into ₹782.33, ₹782.33 and ₹782.34, then settles one share at a time.',
  'landing.hero.month.title': 'November so far',
  'landing.hero.month.total': 'Spent this month',
  'landing.hero.budget.title': 'Food & dining',
  'landing.hero.budget.pace': 'On track',
  'landing.hero.budget.of': '{spent} of {limit}',
  'landing.hero.budget.today': 'Today',
  'landing.hero.split.title': 'Dinner for three',
  'landing.hero.split.paid': 'paid',
  'landing.hero.split.settled': 'Settled',

  // Example row labels and people (shared by the vignettes)
  'landing.fig.groceries': 'Groceries',
  'landing.fig.metro': 'Metro card',
  'landing.fig.dinnerShare': 'Dinner, your share',
  'landing.fig.electricity': 'Electricity',
  'landing.fig.pharmacy': 'Pharmacy',
  'landing.fig.streaming': 'Streaming service',
  'landing.fig.petrol': 'Petrol',
  'landing.fig.tea': 'Tea stall',
  'landing.fig.person.riya': 'Riya',
  'landing.fig.person.arjun': 'Arjun',
  'landing.fig.person.meera': 'Meera',
  'landing.fig.person.you': 'You',

  // Ticker
  'landing.ticker.label': 'Montra in a few words',
  'landing.ticker.pause': 'Pause ticker',
  'landing.ticker.play': 'Play ticker',
  'landing.ticker.1': 'No bank login',
  'landing.ticker.2': 'Exact to the paisa',
  'landing.ticker.3': 'Free. Actually free.',
  'landing.ticker.4': 'Private by default',
  'landing.ticker.5': 'Export anytime',
  'landing.ticker.6': 'English and Hindi',
  'landing.ticker.7': 'Split and settle up',
  'landing.ticker.8': 'Budgets that know the pace',
  'landing.ticker.9': 'Many currencies, no silent sums',
  'landing.ticker.10': 'No ads. No data selling.',

  // The receipt-split sequence (one bill → four shares → all settled)
  'landing.split.title': 'One bill, four shares, all settled',
  'landing.split.one': 'One bill.',
  'landing.split.oneSub': 'Dinner for four. One person pays; the receipt goes into Montra.',
  'landing.split.four': 'Four shares.',
  'landing.split.fourSub':
    '₹4,801.02 split four ways. The odd paisa lands with someone on purpose, never rounded away.',
  'landing.split.settled': 'All settled.',
  'landing.split.settledSub':
    'Record a settlement, the other person confirms it. Montra never moves money itself.',
  'landing.split.note': 'four friends, one bill',
  'landing.split.stamp': 'Settled',
  'landing.split.place': 'SPICE ROUTE',
  'landing.split.table': 'Example receipt',
  'landing.split.line.grill': 'Tandoori Grill',
  'landing.split.line.biryani': 'Hyd. Biryani',
  'landing.split.line.paneer': 'Paneer Tikka',
  'landing.split.line.dal': 'Dal Makhani',
  'landing.split.line.naan': 'Butter Naan',
  'landing.split.line.lassi': 'Sweet Lassi',
  'landing.split.subtotal': 'SUBTOTAL',
  'landing.split.gst': 'GST 5 %',
  'landing.split.service': 'SERVICE CHARGE 10 %',
  'landing.split.total': 'GRAND TOTAL',
  'landing.split.address': '12 MG Road, Pune 411001 · +91 20 0000 0000',
  'landing.split.gstin': 'GSTIN: 27AAAAA0000A1Z5 · FSSAI: 10000000000000',
  'landing.split.billNo': 'Bill No: 2413',
  'landing.split.date': 'Date: 14-11-2026 21:42',
  'landing.split.covers': 'Table: 7 · Covers: 4 · Steward: 12',
  'landing.split.col.item': 'ITEM',
  'landing.split.col.qty': 'QTY',
  'landing.split.col.rate': 'RATE',
  'landing.split.col.amount': 'AMOUNT',
  'landing.split.cgst': 'CGST 2.5 %',
  'landing.split.sgst': 'SGST 2.5 %',
  'landing.split.thanks': 'THANK YOU · VISIT AGAIN',
  'landing.split.step1':
    'One bill: ₹4,801.02 for four at an example restaurant (₹4,174.80 of food, ₹104.37 CGST, ₹104.37 SGST, ₹417.48 service charge).',
  'landing.split.step2':
    'Four shares: Riya ₹1,200.26, Arjun ₹1,200.26, Meera ₹1,200.25 and Kabir ₹1,200.25, which add up to ₹4,801.02 exactly.',
  'landing.split.step3':
    'All settled: each share is recorded as a settlement in Montra and confirmed by the other person. Montra never moves money.',
  'landing.fig.person.kabir': 'Kabir',

  // Chapters
  'landing.track.eyebrow': 'Track',
  'landing.track.title': 'Record it in seconds. No bank login, ever.',
  'landing.track.body':
    'Add your accounts, cash, cards and wallets. Log expenses, income, refunds and transfers by hand, or import a statement. Montra never asks for bank passwords, UPI PINs or OTPs, and never reads your messages.',
  'landing.track.summary':
    'a new expense of ₹412.50 at a pharmacy, paid from a savings account, takes the balance from ₹24,612.50 to ₹24,200.00.',
  'landing.track.form.title': 'New expense',
  'landing.track.form.merchant': 'Merchant',
  'landing.track.form.merchantValue': 'Corner pharmacy',
  'landing.track.form.amount': 'Amount',
  'landing.track.form.category': 'Category',
  'landing.track.form.categoryValue': 'Health',
  'landing.track.form.account': 'Account',
  'landing.track.form.accountValue': 'Savings account',
  'landing.track.saved': 'Saved',
  'landing.track.balance': 'Savings account balance',

  'landing.budgets.eyebrow': 'Budgets',
  'landing.budgets.title': 'A budget that tells you the pace, not just the total.',
  'landing.budgets.body':
    'Set a limit by category, merchant, account or envelope, weekly, monthly or yearly. Montra shows what you spent, what is left and whether you are under pace, on track or ahead. Alerts arrive at the thresholds you choose, and you can snooze them.',
  'landing.budgets.summary':
    'a Food & dining budget on day 14 of 30 shows ₹4,320.00 spent of ₹10,000.00 and the pace label "On track"; later an alert says the budget reached 80 % at ₹8,000.00, with Snooze and Dismiss actions.',
  'landing.budgets.meterTitle': 'Food & dining · November',
  'landing.budgets.remaining': 'left',
  'landing.budgets.alert.title': 'Food & dining reached {threshold} %',
  'landing.budgets.alert.body': '{spent} of {limit} spent with 9 days to go.',
  'landing.budgets.alert.snooze': 'Snooze',
  'landing.budgets.alert.dismiss': 'Dismiss',

  'landing.plan.eyebrow': 'Bills, subscriptions and the calendar',
  'landing.plan.title': 'See what is due before it is due.',
  'landing.plan.body':
    'Bills with reminders and overdue status, recurring payments that can post themselves, subscriptions with renewal dates and trial ends, all on one planning calendar. Montra also notices charges that look like a subscription and asks you to confirm or dismiss them.',
  'landing.plan.summary':
    'a calendar for the second half of November with an internet bill of ₹799.00 due in 3 days, a music subscription of ₹119.00 renewing on 22 November, a gym trial ending on 28 November, and rent of ₹11,500.00 due on 1 December.',
  'landing.plan.calendar.month': 'November',
  'landing.plan.item.internet': 'Internet',
  'landing.plan.item.internetMeta': 'Due in 3 days',
  'landing.plan.item.music': 'Music subscription',
  'landing.plan.item.musicMeta': 'Renews 22 Nov',
  'landing.plan.item.gym': 'Gym trial',
  'landing.plan.item.gymMeta': 'Trial ends 28 Nov',
  'landing.plan.item.rent': 'Rent',
  'landing.plan.item.rentMeta': 'Due 1 Dec · posts itself',
  'landing.plan.detected': 'Looks like a subscription. Confirm?',

  'landing.goals.eyebrow': 'Goals',
  'landing.goals.title': 'Save towards something, with milestones that light up.',
  'landing.goals.body':
    'Set a target and a date, plan contributions and record them when they happen, linked to real transactions if you like. Montra forecasts when you will get there and says plainly what it assumes.',
  'landing.goals.summary':
    'a trip fund at ₹18,000.00 of ₹40,000.00, which is 45 %; the 25 % milestone is reached and the 50 %, 75 % and 100 % milestones are ahead.',
  'landing.goals.name': 'Trip fund',
  'landing.goals.of': '{saved} of {target}',
  'landing.goals.milestone': '{percent} %',
  'landing.goals.forecast': 'On your planned pace, reached in March',
  'landing.goals.assumption': 'Assumes exact amounts, no growth.',

  'landing.groups.eyebrow': 'Groups and splits',
  'landing.groups.title': 'Split to the paisa. Settle up and move on.',
  'landing.groups.body':
    'Equal, exact, by percentage, by shares or item by item, with one or many payers, even in another currency. Shares always add up to the bill: the odd paisa goes to someone on purpose, never rounded away. Record a settlement and the other person confirms it. Montra never moves money itself.',
  'landing.groups.summary':
    'a ₹1,000.00 cab for three splits into ₹333.33, ₹333.33 and ₹333.34, which add up exactly. Arjun pays Riya ₹333.33 and Meera pays Riya ₹333.34; each settlement is confirmed and the group is settled.',
  'landing.groups.bill': 'Cab to the airport',
  'landing.groups.paidBy': 'Paid by {name}',
  'landing.groups.splitWays': 'Split 3 ways',
  'landing.groups.owes': 'owes {name}',
  'landing.groups.confirmed': 'Confirmed',
  'landing.groups.allSettled': 'All settled',
  'landing.groups.paisa': 'The last paisa lands with someone, on purpose.',

  'landing.receipts.eyebrow': 'Receipts and imports',
  'landing.receipts.title': 'Paper and statements, in without the typing marathon.',
  'landing.receipts.body':
    'Add a receipt as a photo or file, several pages if needed, enter or correct the totals and line items, then record it as a purchase or link it to one you already have. Import CSV, XLSX, OFX or QFX statements, check the column mapping, and let Montra flag duplicates before anything lands. Automatic reading runs only where a reader is configured, and Montra tells you when it is not.',
  'landing.receipts.summary':
    'a grocery receipt with atta ₹285.00, milk ₹64.00 and eggs ₹90.00 totalling ₹439.00 is reviewed and linked to a purchase; a statement import lists four rows, one flagged as already imported and three new ones that are then imported.',
  'landing.receipts.receipt.title': 'Receipt',
  'landing.receipts.receipt.store': 'Neighbourhood store',
  'landing.receipts.line.atta': 'Atta 5 kg',
  'landing.receipts.line.milk': 'Milk',
  'landing.receipts.line.eggs': 'Eggs',
  'landing.receipts.total': 'Total',
  'landing.receipts.status.review': 'Needs review',
  'landing.receipts.status.linked': 'Linked to a purchase',
  'landing.receipts.import.title': 'Statement import',
  'landing.receipts.import.file': 'november.csv · 4 rows',
  'landing.receipts.import.duplicate': 'Already imported',
  'landing.receipts.import.new': 'New',
  'landing.receipts.import.done': 'Imported',

  'landing.insights.eyebrow': 'Insights',
  'landing.insights.title': 'Honest math, with the working shown.',
  'landing.insights.body':
    'Fixed rules, not guesses: a category spike, a price increase, a possible duplicate, two subscriptions that overlap. Every savings suggestion shows its calculation over 1, 6 and 12 months, its assumptions and the trade-offs. Spending that is normal for the season is not called unusual.',
  'landing.insights.summary':
    'two music subscriptions overlap, ₹119.00 and ₹149.00 a month. Keeping only the ₹119.00 one saves ₹149.00 in 1 month, ₹894.00 in 6 months and ₹1,788.00 in 12 months, assuming the price stays the same.',
  'landing.insights.card.title': 'Two music subscriptions overlap',
  'landing.insights.card.body':
    'You pay {keep} and {cancel} a month for two music services. Keeping one would save:',
  'landing.insights.horizon': '{count} months',
  'landing.insights.horizonOne': '1 month',
  'landing.insights.assumption': 'Assumes the price stays the same.',
  'landing.insights.why':
    'Why am I seeing this? Rule: overlapping subscriptions · seasonality checked',

  'landing.together.eyebrow': 'Communities and challenges',
  'landing.together.title': 'Save together, without sharing your numbers.',
  'landing.together.body':
    'Join communities to ask, share and learn. Start challenges like no-spend days or a savings streak, privately, with a group or in a community, and check in each day. Leaderboards show percentages only, never money.',
  'landing.together.summary':
    '20 no-spend days in November, 12 done so far. The leaderboard shows You at 60 %, Meera at 55 % and Arjun at 45 %, as percentages only.',
  'landing.together.challenge': '20 no-spend days',
  'landing.together.progress': '{done} of {total} days',
  'landing.together.checkIn': 'Checked in today',
  'landing.together.board': 'Leaderboard',
  'landing.together.percentOnly': 'Percentages only, never amounts',

  // Privacy and trust
  'landing.trust.eyebrow': 'Privacy and trust',
  'landing.trust.title': 'Private by default. Yours to export or delete.',
  'landing.trust.body':
    'Montra is built so that the least possible is collected and nothing leaves your control.',
  'landing.trust.noPasswords.title': 'No bank passwords, ever',
  'landing.trust.noPasswords.body':
    'Montra never asks for bank passwords, UPI PINs, OTPs or CVVs, and never initiates payments.',
  'landing.trust.ownerOnly.title': 'Only you see your records',
  'landing.trust.ownerOnly.body':
    'Financial records are visible to their owner alone, enforced by row-level security in the database. Sharing is always a choice you make, per account, budget, goal or group.',
  'landing.trust.export.title': 'Export or delete anytime',
  'landing.trust.export.body':
    'Download everything you have recorded, or delete your account and its data, from your privacy settings.',
  'landing.trust.noAds.title': 'No ads. No data selling.',
  'landing.trust.noAds.body': 'There is no advertising, no data sale and no third-party tracking.',
  'landing.trust.twoStep.title': 'Two-step verification',
  'landing.trust.twoStep.body':
    'Protect your sign-in with an authenticator app and recovery codes, and sign out any device from your account.',
  'landing.trust.honest.title': 'Honest about what is not connected',
  'landing.trust.honest.body':
    'Bank linking is not available yet, and Montra says so instead of pretending.',
  'landing.trust.flow.title': 'Your data stays yours',
  'landing.trust.flow.summary':
    'What you record on your phone goes to Montra, encrypted, and comes back only to you, to export or delete. Nothing flows to banks, advertisers or data brokers.',
  'landing.trust.flow.phone': 'Your phone',
  'landing.trust.flow.montra': 'Montra',
  'landing.trust.flow.encrypted': 'Encrypted in transit and at rest',
  'landing.trust.flow.you': 'You',
  'landing.trust.flow.export': 'Export · Delete',
  'landing.trust.flow.banks': 'Banks',
  'landing.trust.flow.ads': 'Advertisers',
  'landing.trust.flow.brokers': 'Data brokers',
  'landing.trust.privacyLink': 'Read the privacy notice',
  'landing.trust.securityLink': 'How Montra secures your account',

  // Free
  'landing.free.eyebrow': 'Free. Actually free.',
  'landing.free.title': 'Every feature, for everyone.',
  'landing.free.body':
    'There are no plans, no premium tier and no locked features. The only limits are fair-use limits, and they are the same for everyone.',
  'landing.free.summary':
    'Montra has none of these: plans, a Pro tier, a paywall, upgrade prompts, ads.',
  'landing.free.none.plans': 'Plans',
  'landing.free.none.pro': 'Pro tier',
  'landing.free.none.paywall': 'Paywall',
  'landing.free.none.upgrade': 'Upgrade prompts',
  'landing.free.none.ads': 'Ads',

  // FAQ
  'landing.faq.eyebrow': 'Questions',
  'landing.faq.title': 'Answered straight.',
  'landing.faq.hint': 'Tap a question to see the answer.',
  'landing.faq.you': 'You',
  'landing.faq.typing': 'Montra is typing…',
  'landing.faq.montra': 'Montra',
  'landing.faq.bank.q': 'Does Montra connect to my bank?',
  'landing.faq.bank.a':
    'Not yet. You add transactions by hand, import a statement file (CSV, XLSX, OFX or QFX) or add a receipt. Montra never asks for your bank password.',
  'landing.faq.ai.q': 'Is there an AI assistant?',
  'landing.faq.ai.a':
    'Not in this version. Insights come from fixed, explainable rules, and every suggestion shows its working.',
  'landing.faq.free.q': 'Is it really free?',
  'landing.faq.free.a':
    'Yes. Every feature is available to everyone. There are no plans, no premium tier and no ads.',
  'landing.faq.settle.q': 'How do groups settle up?',
  'landing.faq.settle.a':
    'Montra shows who owes whom. You pay however you like, record the settlement, and the other person confirms it. Montra never moves money.',
  'landing.faq.hindi.q': 'Can I use it in Hindi?',
  'landing.faq.hindi.a':
    'Yes. Switch between English and Hindi anytime. Amounts and dates follow your own locale settings.',
  'landing.faq.data.q': 'Can I take my data with me, or delete it?',
  'landing.faq.data.a':
    'Yes. Export everything you have recorded, or delete your account and its data, from your privacy settings.',
  'landing.faq.ads.q': 'Do you sell my data or show ads?',
  'landing.faq.ads.a': 'No. There is no advertising, no data sale and no third-party tracking.',
  'landing.faq.currency.q': 'Does it handle more than one currency?',
  'landing.faq.currency.a':
    'Yes. Each account keeps its own currency. Conversions use a rate that is shown to you, and different currencies are never added together silently.',

  // Closing
  'landing.closing.title': 'Start with one account and one expense.',
  'landing.closing.body': 'It takes a minute, and it stays free.',
  'landing.closing.links': 'Learn more',
  'landing.closing.contact': 'Contact',
} as const satisfies Readonly<Record<string, Message>>;

export default messages;
