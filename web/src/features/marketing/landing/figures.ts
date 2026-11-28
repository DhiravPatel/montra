/**
 * Example figures shown in the landing page's product vignettes.
 *
 * Every amount is a precomputed, hand-checked constant (the project never
 * does money arithmetic in the browser). Shares add up to their totals to
 * the paisa; running totals are listed, not summed at runtime. The figures
 * are labelled as examples wherever they appear, and
 * `LandingPage.test.tsx` re-checks the sums in integer paisa.
 */

export type FigureId =
  | 'groceries'
  | 'metro'
  | 'dinnerShare'
  | 'electricity'
  | 'pharmacy'
  | 'streaming'
  | 'petrol'
  | 'tea';

export type PersonId = 'riya' | 'arjun' | 'meera' | 'you';

export interface ExampleRow {
  id: FigureId;
  amount: string;
  /** The month's running total after this row (precomputed). */
  runningTotal: string;
  amountPaise: number;
}

/** Hero: an example month tallying up. */
export const monthRows: readonly ExampleRow[] = [
  { id: 'groceries', amount: '₹2,310.00', runningTotal: '₹2,310.00', amountPaise: 231_000 },
  { id: 'metro', amount: '₹500.00', runningTotal: '₹2,810.00', amountPaise: 50_000 },
  { id: 'dinnerShare', amount: '₹782.34', runningTotal: '₹3,592.34', amountPaise: 78_234 },
  { id: 'electricity', amount: '₹1,870.00', runningTotal: '₹5,462.34', amountPaise: 187_000 },
  { id: 'pharmacy', amount: '₹412.50', runningTotal: '₹5,874.84', amountPaise: 41_250 },
];
export const monthTotal = { amount: '₹5,874.84', amountPaise: 587_484 } as const;

/** Hero and budgets chapter: a food budget on day 14 of 30. */
export const foodBudget = {
  spent: '₹4,320.00',
  spentPaise: 432_000,
  limit: '₹10,000.00',
  limitPaise: 1_000_000,
  remaining: '₹5,680.00',
  remainingPaise: 568_000,
  /** 4,320 / 10,000 as a basis-point share (precomputed). */
  percentBp: 4320,
  /** Day 14 of 30 (precomputed). */
  expectedBp: 4667,
  /** The alert the budgets chapter shows, from the published thresholds. */
  alertThreshold: 80,
  alertSpent: '₹8,000.00',
  alertSpentPaise: 800_000,
} as const;

export interface Share {
  person: PersonId;
  amount: string;
  amountPaise: number;
  payer: boolean;
}

/** Hero: a dinner for three, split equally; the odd paisa is assigned deterministically. */
export const dinnerSplit = {
  total: '₹2,347.00',
  totalPaise: 234_700,
  shares: [
    { person: 'riya', amount: '₹782.33', amountPaise: 78_233, payer: true },
    { person: 'arjun', amount: '₹782.33', amountPaise: 78_233, payer: false },
    { person: 'meera', amount: '₹782.34', amountPaise: 78_234, payer: false },
  ] satisfies readonly Share[],
} as const;

/** Groups chapter: the classic ₹1,000 cab, three ways. */
export const cabSplit = {
  total: '₹1,000.00',
  totalPaise: 100_000,
  payer: 'riya' as PersonId,
  /** A payer's own share (the two equal shares); the third carries the odd paisa. */
  equalSharePaise: 33_333,
  shares: [
    { person: 'riya', amount: '₹333.33', amountPaise: 33_333, payer: true },
    { person: 'arjun', amount: '₹333.33', amountPaise: 33_333, payer: false },
    { person: 'meera', amount: '₹333.34', amountPaise: 33_334, payer: false },
  ] satisfies readonly Share[],
} as const;

/** Goals chapter: a trip fund at 45 % with 25/50/75/100 milestones. */
export const tripGoal = {
  saved: '₹18,000.00',
  savedPaise: 1_800_000,
  target: '₹40,000.00',
  targetPaise: 4_000_000,
  percentBp: 4500,
  milestones: [25, 50, 75, 100],
} as const;

/** Insights chapter: two overlapping music subscriptions; keeping one saves the other's price. */
export const overlapInsight = {
  keep: '₹119.00',
  cancel: '₹149.00',
  cancelPaise: 14_900,
  /** Precomputed 1, 6 and 12 month horizons of ₹149.00. */
  horizons: [
    { months: 1, amount: '₹149.00', amountPaise: 14_900 },
    { months: 6, amount: '₹894.00', amountPaise: 89_400 },
    { months: 12, amount: '₹1,788.00', amountPaise: 178_800 },
  ],
} as const;

/** Planning chapter: what is coming up (amounts only; dates are message keys). */
export const upcoming = {
  rent: '₹11,500.00',
  music: '₹119.00',
  internet: '₹799.00',
  detected: '₹299.00',
} as const;

/** Track chapter: one quick entry and the balance it leaves (precomputed). */
export const quickEntry = {
  amount: '₹412.50',
  amountPaise: 41_250,
  balanceBefore: '₹24,612.50',
  balanceBeforePaise: 2_461_250,
  balanceAfter: '₹24,200.00',
  balanceAfterPaise: 2_420_000,
} as const;

/** Receipts and imports chapter. */
export const receiptExample = {
  lines: [
    { id: 'atta', amount: '₹285.00', amountPaise: 28_500 },
    { id: 'milk', amount: '₹64.00', amountPaise: 6_400 },
    { id: 'eggs', amount: '₹90.00', amountPaise: 9_000 },
  ],
  total: '₹439.00',
  totalPaise: 43_900,
} as const;

export type StatementStatus = 'duplicate' | 'new';

export const statementRows: readonly { id: FigureId; amount: string; status: StatementStatus }[] = [
  { id: 'electricity', amount: '₹1,870.00', status: 'duplicate' },
  { id: 'streaming', amount: '₹299.00', status: 'new' },
  { id: 'petrol', amount: '₹1,250.00', status: 'new' },
  { id: 'tea', amount: '₹55.00', status: 'new' },
];

/** Communities and challenges chapter: percentages only, never money. */
export const challenge = {
  done: 12,
  total: 20,
  percentBp: 6000,
  board: [
    { person: 'you', percent: '60 %', percentBp: 6000 },
    { person: 'meera', percent: '55 %', percentBp: 5500 },
    { person: 'arjun', percent: '45 %', percentBp: 4500 },
  ] satisfies readonly { person: PersonId; percent: string; percentBp: number }[],
} as const;

/**
 * The receipt-split sequence: one bill for four, split equally. Items,
 * GST (5 % of the subtotal) and service (10 % of the subtotal) add up to
 * the total exactly; the four shares add up to the total, with the two odd
 * paise assigned deterministically (LandingPage.test.tsx re-checks it).
 */
export type BillLineId = 'grill' | 'biryani' | 'paneer' | 'dal' | 'naan' | 'lassi';
export type BillPersonId = 'riya' | 'arjun' | 'meera' | 'kabir';

export const bill = {
  lines: [
    {
      id: 'grill',
      qty: 1,
      rate: '1,349.00',
      ratePaise: 134_900,
      amount: '1,349.00',
      amountPaise: 134_900,
    },
    {
      id: 'biryani',
      qty: 2,
      rate: '499.00',
      ratePaise: 49_900,
      amount: '998.00',
      amountPaise: 99_800,
    },
    {
      id: 'paneer',
      qty: 1,
      rate: '469.00',
      ratePaise: 46_900,
      amount: '469.00',
      amountPaise: 46_900,
    },
    { id: 'dal', qty: 1, rate: '399.00', ratePaise: 39_900, amount: '399.00', amountPaise: 39_900 },
    { id: 'naan', qty: 6, rate: '89.00', ratePaise: 8_900, amount: '534.00', amountPaise: 53_400 },
    {
      id: 'lassi',
      qty: 4,
      rate: '106.45',
      ratePaise: 10_645,
      amount: '425.80',
      amountPaise: 42_580,
    },
  ] satisfies readonly {
    id: BillLineId;
    qty: number;
    rate: string;
    ratePaise: number;
    amount: string;
    amountPaise: number;
  }[],
  subtotal: '4,174.80',
  subtotalPaise: 417_480,
  /** GST 5 % is billed as CGST 2.5 % + SGST 2.5 %. */
  gstRateBp: 500,
  gstPaise: 20_874,
  cgst: '104.37',
  cgstPaise: 10_437,
  sgst: '104.37',
  sgstPaise: 10_437,
  serviceRateBp: 1000,
  service: '417.48',
  servicePaise: 41_748,
  total: '4,801.02',
  totalPaise: 480_102,
  /** The same total with the currency sign, for prose. */
  totalLabel: '₹4,801.02',
  shares: [
    { person: 'riya', amount: '₹1,200.26', amountPaise: 120_026 },
    { person: 'arjun', amount: '₹1,200.26', amountPaise: 120_026 },
    { person: 'meera', amount: '₹1,200.25', amountPaise: 120_025 },
    { person: 'kabir', amount: '₹1,200.25', amountPaise: 120_025 },
  ] satisfies readonly { person: BillPersonId; amount: string; amountPaise: number }[],
} as const;
