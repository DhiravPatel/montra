import { http, HttpResponse } from 'msw';
import type { LoanDetail, LoanEventCreate, LoanEventInput } from '@/features/loans/types';
import { makeAccount, money } from './financeFixtures';
import { API, envelope } from './fixtures';
import {
  LOAN_ACCOUNT,
  LOAN_ID,
  makeComparison,
  makeLoanDetail,
  makeSchedule,
} from './loansFixtures';
import { server } from './msw/server';

/** What the loan page sent, for assertions (tests only). */
export interface LoanPageCalls {
  whatIf: LoanEventInput[][];
  events: { body: LoanEventCreate; key: string | null }[];
}

/**
 * The loan page's reads (loan, schedule, suggestions, timeline, financial
 * years, the liability account) and the what-if and record-event writes,
 * answering with `loan`. Tests add their own handlers on top.
 */
export function serveLoanPage(loan: LoanDetail = makeLoanDetail()): LoanPageCalls {
  const calls: LoanPageCalls = { whatIf: [], events: [] };
  server.use(
    http.get(`${API}/loans/${LOAN_ID}`, () => HttpResponse.json(envelope(loan))),
    http.get(`${API}/loans/${LOAN_ID}/schedule`, () => HttpResponse.json(envelope(makeSchedule()))),
    http.get(`${API}/loans/${LOAN_ID}/suggestions`, () =>
      HttpResponse.json(
        envelope({
          rule: 'Same account or payee',
          rule_code: 'same_account_or_payee_1pct_5days',
          suggestions: [],
        }),
      ),
    ),
    http.get(`${API}/loans/${LOAN_ID}/timeline`, () => HttpResponse.json(envelope([]))),
    http.get(`${API}/loans/${LOAN_ID}/financial-years`, () =>
      HttpResponse.json(
        envelope({
          loan_id: LOAN_ID,
          loan_type: loan.loan_type,
          currency: loan.currency,
          explanations: [],
          years: [],
        }),
      ),
    ),
    http.get(`${API}/accounts/${LOAN_ACCOUNT}`, () =>
      HttpResponse.json(
        envelope(
          makeAccount({
            id: LOAN_ACCOUNT,
            name: 'HDFC loan account',
            account_type: 'loan',
            is_liability: true,
            balance: money('-95000.00'),
          }),
        ),
      ),
    ),
    http.post(`${API}/loans/${LOAN_ID}/what-if`, async ({ request }) => {
      calls.whatIf.push(((await request.json()) as { events: LoanEventInput[] }).events);
      return HttpResponse.json(envelope(makeComparison()));
    }),
    http.post(`${API}/loans/${LOAN_ID}/events`, async ({ request }) => {
      calls.events.push({
        body: (await request.json()) as LoanEventCreate,
        key: request.headers.get('Idempotency-Key'),
      });
      return HttpResponse.json(envelope(makeLoanDetail({ version: loan.version + 1 })), {
        status: 201,
      });
    }),
  );
  return calls;
}
