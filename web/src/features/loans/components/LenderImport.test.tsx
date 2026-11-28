import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import type { LoanLenderCSVResult, LoanLenderRowInput } from '@/features/loans/types';
import { expectNoAxeViolations } from '@/tests/axe';
import { money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { LOAN_ID, makeLoanDetail } from '@/tests/loansFixtures';
import { serveLoanPage } from '@/tests/loansMsw';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });
const CSV = '1,2026-11-05,8745.15,750.00,7995.15\n2,2026-12-05,8745.15,760.00,7985.15';

function parsedRow(number: number, due: string, interest: string, principal: string) {
  return {
    number,
    due_on: due,
    installment: money('8745.15'),
    interest: money(interest),
    principal: money(principal),
  };
}

const PARSED: LoanLenderCSVResult = {
  rows: [
    // Same as Montra's row 1; row 2's interest differs; row 3 isn't in Montra's schedule.
    parsedRow(1, '2026-11-05', '750.00', '7995.15'),
    parsedRow(2, '2026-12-05', '760.00', '7985.15'),
    parsedRow(3, '2027-01-05', '700.00', '8045.15'),
  ],
  problems: [],
};

function serve(result: LoanLenderCSVResult = PARSED) {
  serveLoanPage();
  const calls = {
    parses: [] as { currency: string; csv: string }[],
    saves: [] as { version: number; rows: LoanLenderRowInput[] }[],
  };
  server.use(
    http.post(`${API}/loans/lender-schedule/parse`, async ({ request }) => {
      calls.parses.push((await request.json()) as { currency: string; csv: string });
      return HttpResponse.json(envelope(result));
    }),
    http.put(`${API}/loans/${LOAN_ID}/lender-schedule`, async ({ request }) => {
      calls.saves.push((await request.json()) as { version: number; rows: LoanLenderRowInput[] });
      return HttpResponse.json(envelope(makeLoanDetail({ method: 'lender_schedule', version: 4 })));
    }),
  );
  return calls;
}

async function openImport(user: ReturnType<typeof userEvent.setup>) {
  renderRoute(`/loans/${LOAN_ID}`, { user: signedIn() });
  await findPageHeading('HDFC home loan');
  await user.click(screen.getByRole('button', { name: 'Import the lender’s table' }));
  return screen.findByRole('dialog', { name: 'Import the lender’s table' });
}

describe('Lender schedule import dialog', () => {
  it('reads a pasted table, compares each row with Montra, then saves it', async () => {
    const calls = serve();
    const user = userEvent.setup();
    const dialog = await openImport(user);
    const save = within(dialog).getByRole('button', { name: 'Use this table as the schedule' });
    expect(save).toBeDisabled();

    await user.click(within(dialog).getByLabelText('Paste the lender’s table'));
    await user.paste(CSV);
    await user.click(within(dialog).getByRole('button', { name: 'Read the table' }));
    const table = await within(dialog).findByRole('table', {
      name: 'Rows read from the lender’s table',
    });
    expect(calls.parses).toEqual([{ currency: 'INR', csv: CSV }]);
    expect(within(dialog).getByText('3 rows read.')).toBeInTheDocument();
    expect(within(table).getByRole('columnheader', { name: 'Montra’s interest' })).toBeVisible();
    const rows = within(table).getAllByRole('row');
    await waitFor(() => {
      expect(within(rows[1]!).getByText('Same')).toBeInTheDocument();
    });
    expect(within(rows[2]!).getByText('Differs')).toBeInTheDocument();
    expect(within(rows[3]!).getByText('Not in Montra’s schedule')).toBeInTheDocument();
    await expectNoAxeViolations(dialog);

    expect(save).toBeEnabled();
    await user.click(save);
    await waitFor(() => {
      expect(calls.saves).toHaveLength(1);
    });
    expect(calls.saves[0]).toEqual({
      version: 3,
      rows: [
        {
          number: 1,
          due_on: '2026-11-05',
          installment: '8745.15',
          interest: '750.00',
          principal: '7995.15',
        },
        {
          number: 2,
          due_on: '2026-12-05',
          installment: '8745.15',
          interest: '760.00',
          principal: '7985.15',
        },
        {
          number: 3,
          due_on: '2027-01-05',
          installment: '8745.15',
          interest: '700.00',
          principal: '8045.15',
        },
      ],
    });
    expect(await screen.findByText('Lender’s table saved')).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
  });

  it('lists lines it could not read and keeps the table unsaved', async () => {
    const calls = serve({
      rows: [parsedRow(1, '2026-11-05', '750.00', '7995.15')],
      problems: [{ line: 2, problem: 'date' }],
    });
    const user = userEvent.setup();
    const dialog = await openImport(user);
    await user.click(within(dialog).getByLabelText('Paste the lender’s table'));
    await user.paste('1,2026-11-05,8745.15,750.00,7995.15\n2,soon,8745.15,760.00,7985.15');
    await user.click(within(dialog).getByRole('button', { name: 'Read the table' }));
    expect(await within(dialog).findByText('Line 2: the date isn’t a date')).toBeInTheDocument();
    expect(
      within(dialog).getByRole('button', { name: 'Use this table as the schedule' }),
    ).toBeDisabled();
    expect(calls.saves).toHaveLength(0);
  });

  it('reads a chosen CSV file into the box', async () => {
    serve();
    const user = userEvent.setup();
    const dialog = await openImport(user);
    const file = new File([CSV], 'lender.csv', { type: 'text/csv' });
    await user.upload(within(dialog).getByLabelText('Or choose a CSV file'), file);
    await waitFor(() => {
      expect(within(dialog).getByLabelText('Paste the lender’s table')).toHaveValue(CSV);
    });
  });

  it('keeps the dialog open with the reason when the save is refused', async () => {
    const calls = serve();
    server.use(
      http.put(`${API}/loans/${LOAN_ID}/lender-schedule`, async ({ request }) => {
        calls.saves.push((await request.json()) as { version: number; rows: LoanLenderRowInput[] });
        return HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [{ message: 'A row does not add up.', code: 'lender_row_invalid' }],
          }),
          { status: 422 },
        );
      }),
    );
    const user = userEvent.setup();
    const dialog = await openImport(user);
    await user.click(within(dialog).getByLabelText('Paste the lender’s table'));
    await user.paste(CSV);
    await user.click(within(dialog).getByRole('button', { name: 'Read the table' }));
    await within(dialog).findByRole('table', { name: 'Rows read from the lender’s table' });
    await user.click(
      within(dialog).getByRole('button', { name: 'Use this table as the schedule' }),
    );
    expect(
      await within(dialog).findByText(
        'A row of the lender’s table doesn’t add up: interest + principal must equal the installment.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole('dialog', { name: 'Import the lender’s table' })).toBeInTheDocument();
  });
});
