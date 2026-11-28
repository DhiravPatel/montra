import { expect, test } from './support/test';
import { api, navigateTo, newUser, pageHeading, todayInKolkata } from './support/session';

/**
 * Weekly Review (WAVE4 §6) against the local Go API, through the UI: a new
 * person has nothing to do; an uncategorized expense and a bill due in
 * three days (API setup) appear as tasks whose links open the exact screen
 * and filter that shows the same count; categorizing the expense ticks its
 * task; "not this week" and undo; the reminder saved; finishing with a
 * private note (the streak counts the week); the past review with its
 * snapshot, and the note edited there. Nothing is written to the database
 * directly.
 * Run with: E2E_PORT=5206 PW_CHANNEL=chrome pnpm exec playwright test weekly-review.spec.ts
 */

function daysAhead(days: number): string {
  const today = new Date(`${todayInKolkata()}T00:00:00Z`);
  today.setUTCDate(today.getUTCDate() + days);
  return today.toISOString().slice(0, 10);
}

interface Created {
  transaction: { id: string; version: number };
}

test('tasks link to their screens, tick themselves, skip, finish with a note and read it back', async ({
  page,
}) => {
  test.setTimeout(240_000);
  await newUser(page, 'wr', { name: 'E2E Reviewer' });

  // Nothing recorded yet: nothing needs attention.
  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  await navigateTo(page, 'Weekly review');
  await expect(pageHeading(page, 'Weekly review')).toBeVisible();
  await expect(page.getByText('Nothing needs attention this week')).toBeVisible();
  await expect(page.getByTestId('streak')).toHaveText('0 weeks in a row');

  // An uncategorized expense and a bill due in 3 days.
  const account = await api<{ id: string }>(page, 'POST', '/accounts', {
    name: 'Salary account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '20000',
  });
  const created = await api<Created>(page, 'POST', '/transactions', {
    type: 'expense',
    account_id: account.id,
    amount: '450',
    description: 'Corner shop',
  });
  await api(page, 'POST', '/bills', {
    name: 'Electricity',
    expected_amount: '1200',
    frequency: 'monthly',
    start_date: daysAhead(3),
    timezone: 'Asia/Kolkata',
    currency: 'INR',
  });
  await page.reload();
  await expect(pageHeading(page, 'Weekly review')).toBeVisible();
  const uncategorized = page.getByTestId('review-task-uncategorized_transactions');
  await expect(uncategorized.getByText('1 expense or income has no category.')).toBeVisible();
  const bills = page.getByTestId('review-task-bills_due');
  await expect(bills.getByText('1 bill is due in the next 7 days or overdue.')).toBeVisible();
  await expect(page.getByText('2 tasks with something to do')).toBeVisible();

  // The bill task opens Bills filtered to the same count.
  await bills.getByRole('link', { name: /^Open/ }).click();
  await expect(pageHeading(page, 'Bills')).toBeVisible();
  await expect(page.getByTestId('filter-notice')).toContainText(
    'active bills due in the next 7 days or overdue',
  );
  await expect(page.getByRole('link', { name: 'Electricity' })).toBeVisible();
  await page.goBack();
  await expect(pageHeading(page, 'Weekly review')).toBeVisible();

  // The transactions task opens the uncategorized expenses and incomes.
  await uncategorized.getByRole('link', { name: /^Open/ }).click();
  await expect(pageHeading(page, 'Transactions')).toBeVisible();
  await expect(page).toHaveURL(/uncategorized=true/);
  await expect(page.getByText('Corner shop').first()).toBeVisible();
  await page.goBack();
  await expect(pageHeading(page, 'Weekly review')).toBeVisible();

  // "Not this week" keeps the task listed without counting it, and undo.
  await bills.getByRole('button', { name: /^Not this week/ }).click();
  await expect(bills.getByText('Not this week', { exact: true })).toBeVisible();
  await expect(page.getByText('1 task with something to do')).toBeVisible();
  await bills.getByRole('button', { name: /^Undo “not this week”/ }).click();
  await expect(bills.getByText('To do', { exact: true })).toBeVisible();

  // Categorizing the expense ticks its task.
  const categories = await api<{ id: string; system_key?: string }[]>(page, 'GET', '/categories');
  const groceries = categories.find((category) => category.system_key === 'groceries');
  expect(groceries).toBeTruthy();
  await api(page, 'PATCH', `/transactions/${created.transaction.id}`, {
    category_id: groceries?.id,
    version: created.transaction.version,
  });
  await page.reload();
  await expect(uncategorized.getByText('Done', { exact: true })).toBeVisible();
  await expect(uncategorized.getByText('Nothing left to do here this week.')).toBeVisible();
  await expect(page.getByText('1 task with something to do')).toBeVisible();

  // The week in numbers shows this week's spending.
  await expect(page.getByTestId('week-numbers-INR')).toContainText('₹450.00');

  // The weekly reminder: off by default, saved on.
  await page.getByLabel('Remind me every week').check();
  await page.getByLabel('Day', { exact: true }).selectOption('sunday');
  await page.getByLabel('Time', { exact: true }).selectOption('18:30');
  await page.getByRole('button', { name: 'Save reminder' }).click();
  await expect(page.getByText('Reminder saved')).toBeVisible();

  // Finish with a private note: the week counts in the streak.
  await page.getByLabel(/^Private note/).fill('Paid attention to the bills.');
  await page.getByRole('button', { name: 'Finish review' }).click();
  await expect(page.getByText('This week’s review is finished')).toBeVisible();
  await expect(page.getByTestId('streak')).toHaveText('1 week in a row');

  // The past review keeps its snapshot; the note can be edited there.
  await page.getByRole('link', { name: 'View it' }).click();
  await expect(pageHeading(page, /^Week of/)).toBeVisible();
  const snapshot = page.getByRole('table', { name: 'Tasks when finished' });
  await expect(snapshot.getByRole('row', { name: /Bills due soon or overdue/ })).toBeVisible();
  const note = page.getByLabel(/^Private note/);
  await expect(note).toHaveValue('Paid attention to the bills.');
  await note.fill('Paid attention to the bills. Next: receipts.');
  await page.getByRole('button', { name: 'Save note' }).click();
  await expect(page.getByText('Note saved')).toBeVisible();

  const reviewNav = page.getByRole('navigation', { name: 'Weekly review' });
  await reviewNav.getByRole('link', { name: 'Past reviews', exact: true }).click();
  await expect(pageHeading(page, 'Past reviews')).toBeVisible();
  await expect(page.getByTestId('review-history-item')).toHaveCount(1);
});
