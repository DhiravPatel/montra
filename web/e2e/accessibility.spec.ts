import AxeBuilder from '@axe-core/playwright';
import type { Page } from '@playwright/test';
import { expect, test } from './support/test';
import { openPeerPage } from './support/community';
import { csvFile, receiptPng } from './support/files';
import { api, apiUpload, newUser, todayInKolkata } from './support/session';

/**
 * Browser-level accessibility checks on the real app against the local API
 * (§16; WEB-010, WEB-011, A11Y-001): axe (WCAG 2.x A/AA, including colour
 * contrast, which jsdom cannot check) on the main pages in light and dark
 * themes, no horizontal scrolling at the project's width (phone, tablet,
 * desktop), and reduced motion. Component-level axe runs live in
 * src/tests/a11y.
 */

const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'];

interface AxeScope {
  /** Only check inside this selector. */
  include?: string;
  /** Rules known to fail on this page, each with a reported reason. */
  knownIssues?: string[];
}

async function axeViolations(page: Page, { include, knownIssues = [] }: AxeScope = {}) {
  let builder = new AxeBuilder({ page }).withTags(WCAG);
  if (include) builder = builder.include(include);
  if (knownIssues.length > 0) builder = builder.disableRules(knownIssues);
  const results = await builder.analyze();
  return results.violations.map(
    (violation) =>
      `${violation.id} (${violation.impact ?? 'n/a'}): ${violation.help}\n    ` +
      violation.nodes
        .slice(0, 6)
        .map((node) => `${node.target.join(' ')} — ${node.html.slice(0, 600)}`)
        .join('\n    '),
  );
}

/** The page fits the viewport: nothing forces sideways scrolling. */
async function horizontalOverflow(page: Page): Promise<number> {
  return page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
}

/** Waits until the page has its h1 and no loading indicators. */
async function settle(page: Page) {
  // A route seen for the first time may still be compiling on the dev
  // server (or loading its code and messages); give it time to render.
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible({ timeout: 30_000 });
  await page.waitForLoadState('networkidle');
  await expect(page.locator('[aria-busy="true"]')).toHaveCount(0);
  // Entrance animations fade text in; axe must see the settled colours, not a
  // half-faded frame. Looping and scroll-driven animations never finish and
  // are skipped; a bound keeps a stuck animation from stalling the test.
  await page.evaluate(() =>
    Promise.race([
      Promise.all(
        document
          .getAnimations()
          .filter(
            (animation) =>
              animation.timeline instanceof DocumentTimeline &&
              Number.isFinite(animation.effect?.getTiming().iterations ?? 1),
          )
          .map((animation) => animation.finished.catch(() => undefined)),
      ),
      new Promise((resolve) => {
        setTimeout(resolve, 4000);
      }),
    ]),
  );
}

async function checkPage(page: Page, path: string, scope: AxeScope = {}) {
  await page.goto(path);
  await settle(page);
  expect.soft(await axeViolations(page, scope), `axe on ${path}`).toEqual([]);
  expect.soft(await horizontalOverflow(page), `horizontal overflow on ${path} (px)`).toBe(0);
}

const PUBLIC_PAGES = ['/', '/sign-in', '/sign-up', '/forgot-password', '/privacy', '/terms'];

for (const theme of ['light', 'dark'] as const) {
  test(`public pages pass axe and fit the screen (${theme})`, async ({ page }) => {
    await page.addInitScript((value) => {
      window.localStorage.setItem('montra.theme', value);
    }, theme);
    for (const path of PUBLIC_PAGES) await checkPage(page, path);
  });
}

interface Created {
  id: string;
}

/** One user with something on every main page (API setup only). */
async function seed(page: Page, peer: Page) {
  const me = await newUser(page, 'a11y', { name: 'E2E Access' });
  const friend = await newUser(peer, 'a11ypeer', { name: 'E2E Friend' });
  const today = todayInKolkata();
  const account = await api<Created>(page, 'POST', '/accounts', {
    name: 'Everyday account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '25000.00',
  });
  const created = await api<{ transaction: Created }>(page, 'POST', '/transactions', {
    type: 'expense',
    account_id: account.id,
    amount: '1250.50',
    merchant_name: 'Big Bazaar',
    local_date: today,
  });
  await api(page, 'POST', '/transactions', {
    type: 'income',
    account_id: account.id,
    amount: '50000',
    description: 'Salary',
    local_date: today,
  });
  await api(page, 'POST', '/budgets', {
    name: 'Monthly spending',
    budget_type: 'total',
    period: 'monthly',
    currency: 'INR',
    limit: '20000',
    starts_on: today,
  });
  const goal = await api<Created>(page, 'POST', '/goals', {
    name: 'Emergency fund',
    goal_type: 'emergency_fund',
    target_amount: '100000',
  });
  await api(page, 'POST', '/subscriptions', {
    name: 'Music',
    amount: '119',
    billing_frequency: 'monthly',
    start_date: today,
  });
  const group = await api<Created>(page, 'POST', '/groups', {
    name: 'Flat 4B',
    group_type: 'household',
    base_currency: 'INR',
    timezone: 'Asia/Kolkata',
    default_split_method: 'equal',
    simplify_debts: true,
    allow_member_invites: false,
    require_join_approval: false,
  });
  const invitation = await api<{ token: string }>(page, 'POST', `/groups/${group.id}/invitations`, {
    kind: 'link',
    expires_in_days: 1,
  });
  await api(peer, 'POST', '/group-invitations/accept', { token: invitation.token });
  await api(page, 'POST', `/groups/${group.id}/expenses`, {
    description: 'Electricity',
    amount: '1800',
    split_method: 'equal',
    participants: [{ user_id: me.id }, { user_id: friend.id }],
    payers: [{ user_id: me.id, amount: '1800' }],
  });
  const community = await api<{ id: string; slug: string }>(page, 'POST', '/communities', {
    name: `E2E Access ${Date.now().toString(36)}`,
    visibility: 'public',
    description: 'Accessible money talk.',
  });
  return {
    transactionId: created.transaction.id,
    goalId: goal.id,
    groupId: group.id,
    meId: me.id,
    friendId: friend.id,
    community,
  };
}

for (const theme of ['light', 'dark'] as const) {
  test(`signed-in pages pass axe and fit the screen (${theme})`, async ({
    page,
    browser,
  }, testInfo) => {
    await page.addInitScript((value) => {
      window.localStorage.setItem('montra.theme', value);
    }, theme);
    const peer = await openPeerPage(browser, testInfo);
    const { transactionId, goalId, groupId } = await seed(page, peer).finally(() =>
      peer.context().close(),
    );

    const pages = [
      '/dashboard',
      '/transactions',
      '/transactions/new',
      `/transactions/${transactionId}`,
      '/accounts',
      '/accounts/new',
      '/budgets',
      '/budgets/new',
      '/planning',
      '/goals',
      `/goals/${goalId}`,
      '/subscriptions',
      '/receipts',
      '/imports',
      '/imports/new',
      '/analytics',
      '/reports',
      '/groups',
      `/groups/${groupId}`,
      `/groups/${groupId}/expenses/new`,
      `/groups/${groupId}/balances`,
      '/communities',
      '/notifications',
      '/settings/security',
      '/settings/privacy',
      '/settings/exchange-rates',
      '/help',
    ];
    // About a minute per page: the whole run never shares one fixed budget,
    // and each page is its own step so a failure names the page.
    test.setTimeout(120_000 + pages.length * 60_000);
    for (const path of pages) {
      await test.step(path, () => checkPage(page, path));
    }
  });
}

test('field errors and an open dialog pass axe', async ({ page }) => {
  await newUser(page, 'a11yforms', { name: 'E2E Forms' });
  await api(page, 'POST', '/accounts', {
    name: 'Wallet',
    account_type: 'cash',
    currency: 'INR',
    opening_balance: '100.00',
  });

  // A submitted empty form: errors are tied to their fields.
  await page.goto('/transactions/new');
  await settle(page);
  await page.getByRole('button', { name: 'Save transaction' }).click();
  await expect(page.getByLabel('Amount')).toHaveAttribute('aria-invalid', 'true');
  await expect(page.getByLabel('Amount')).toBeFocused();
  expect.soft(await axeViolations(page), 'axe with field errors').toEqual([]);

  // The account menu (Radix) and a modal dialog.
  await page.getByRole('button', { name: 'Account menu' }).click();
  await expect(page.getByRole('menu')).toBeVisible();
  // The open menu itself. Radix hides the rest of the page from assistive
  // technology while the menu is open (aria-hidden on the app root) and keeps
  // focus in the menu, so the page behind is checked separately above.
  expect
    .soft(await axeViolations(page, { include: '[role="menu"]' }), 'axe on the open account menu')
    .toEqual([]);
  await page.keyboard.press('Escape');
  await expect(page.getByRole('menu')).toHaveCount(0);

  await page.goto('/reports');
  await settle(page);
  await page.getByRole('button', { name: 'New report' }).first().click();
  const dialog = page.getByRole('dialog', { name: 'New report' });
  await expect(dialog).toBeVisible();
  expect.soft(await axeViolations(page), 'axe with a dialog open').toEqual([]);
  // Focus is trapped in the dialog and returns to the trigger on close.
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'New report' }).first()).toBeFocused();
});

test('the app shell reflows at 200 % text without sideways scrolling', async ({ page }) => {
  await newUser(page, 'a11ytext', { name: 'E2E Large Text' });
  // The account's text size (Profile → Accessibility): every rem doubles.
  await api(page, 'PATCH', '/me/preferences', { text_scale_percent: 200 });

  // The shell (header, sidebar or tab bar) on pages with long content too:
  // every control stays on screen and nothing in it is wider than the screen.
  // A tab bar too wide for the screen scrolls inside itself.
  const pages = ['/dashboard', '/transactions', '/settings/profile', '/claims'];
  test.setTimeout(120_000 + pages.length * 60_000);
  for (const path of pages) {
    await test.step(path, async () => {
      await page.goto(path);
      await settle(page);
      expect(await page.evaluate(() => document.documentElement.style.fontSize)).toBe('200%');
      const problems = await page.evaluate(() => {
        const width = document.documentElement.clientWidth;
        const out: string[] = [];
        const shell = Array.from(
          document.querySelectorAll<HTMLElement>('[data-shell="header"], aside'),
        ).filter((element) => element.getClientRects().length > 0);
        for (const part of shell) {
          if (part.scrollWidth > part.clientWidth + 1) out.push(`${part.tagName} scrolls sideways`);
          for (const control of Array.from(part.querySelectorAll<HTMLElement>('a, button'))) {
            if (control.getClientRects().length === 0) continue;
            const box = control.getBoundingClientRect();
            if (box.left < -1 || box.right > width + 1) {
              out.push(`${control.getAttribute('aria-label') ?? control.textContent} off screen`);
            }
          }
        }
        const bar = document.querySelector<HTMLElement>('[data-shell="tabbar"] ul');
        if (bar && bar.getClientRects().length > 0) {
          // (A page whose own content is too wide widens the fixed bar with
          // it; that is the page's overflow, checked on /claims below.)
          const pageFits = document.documentElement.scrollWidth <= width;
          if (pageFits && bar.getBoundingClientRect().width > width + 1) {
            out.push('tab bar wider than the screen');
          }
          if (bar.scrollWidth > bar.clientWidth && getComputedStyle(bar).overflowX !== 'auto') {
            out.push('tab bar overflows without scrolling');
          }
        }
        return out;
      });
      expect.soft(problems, `shell at 200 % on ${path}`).toEqual([]);
    });
  }

  // A page whose own content reflows: no sideways page scrolling at all.
  expect(await horizontalOverflow(page), 'horizontal overflow on /claims (px)').toBe(0);

  // Phone: every tab can be reached and used at 200 % (the bar scrolls).
  const tabBar = page.locator('[data-shell="tabbar"]');
  if (await tabBar.isVisible()) {
    const more = tabBar.getByRole('button', { name: 'More' });
    await more.scrollIntoViewIfNeeded();
    await expect(more).toBeInViewport();
    await more.click();
    await expect(page.getByRole('menu')).toBeVisible();
    await page.keyboard.press('Escape');
    const goals = tabBar.getByRole('link', { name: 'Goals' });
    await goals.scrollIntoViewIfNeeded();
    await goals.click();
    await expect(page).toHaveURL(/\/goals$/);
  }
});

/** Records for the newer features' main pages (API setup only). */
async function seedFeatures(page: Page, groupId: string) {
  const today = todayInKolkata();
  const cash = await api<Created>(page, 'POST', '/accounts', {
    name: 'Wallet',
    account_type: 'cash',
    currency: 'INR',
    opening_balance: '3000.00',
  });
  const card = await api<Created>(page, 'POST', '/accounts', {
    name: 'Regalia credit card',
    account_type: 'credit_card',
    currency: 'INR',
  });
  const creditCard = await api<Created>(page, 'POST', '/cards', {
    account_id: card.id,
    statement_day: 5,
    payment_due_day: 25,
  });
  const lunch = await api<{ transaction: Created }>(page, 'POST', '/transactions', {
    type: 'expense',
    account_id: card.id,
    amount: '2400.00',
    merchant_name: 'Client lunch at Indigo Delicatessen',
    local_date: today,
  });
  await api(page, 'POST', '/claims/reimbursables', {
    transaction_ids: [lunch.transaction.id],
    payer_name: 'Acme Corporation Private Limited',
  });
  const claim = await api<Created>(page, 'POST', '/claims', {
    title: 'November client travel and meals',
    currency: 'INR',
    payer_name: 'Acme Corporation Private Limited',
    items: [{ transaction_id: lunch.transaction.id }],
  });
  const loanAccount = await api<Created>(page, 'POST', '/accounts', {
    name: 'Home loan account',
    account_type: 'loan',
    currency: 'INR',
    opening_balance: '-3000000.00',
  });
  const loan = await api<Created>(page, 'POST', '/loans', {
    loan_type: 'home',
    lender_label: 'HDFC home loan',
    account_id: loanAccount.id,
    principal: '3000000.00',
    annual_rate: '8.5',
    start_on: today,
    emi_day: 5,
    tenure_months: 240,
  });
  const holding = await api<Created>(page, 'POST', '/investments/holdings', {
    holding_type: 'fd',
    label: 'SBI fixed deposit',
    currency: 'INR',
    started_on: today,
    amount: '100000.00',
    rate_percent: '7.1',
    tenure_months: 12,
  });
  const kitty = await api<Created>(page, 'POST', `/groups/${groupId}/kitties`, {
    name: 'Weekend trip fund',
    pledge_per_person: '2000.00',
    start: true,
  });
  const iou = await api<Created>(page, 'POST', '/lend-borrow/ious', {
    direction: 'lent',
    amount: '5000.00',
    currency: 'INR',
    counterpart_name: 'Rohan Mehta',
    note: 'For the concert tickets',
  });
  const wish = await api<Created>(page, 'POST', '/think-twice/items', {
    name: 'Noise-cancelling headphones',
    price: '24990.00',
    reason: 'Long flights',
  });
  const family = await api<Created>(page, 'POST', '/gift-register/families', {
    name: 'Sharma family',
    relation: 'relative',
    city: 'Jaipur',
  });
  const wedding = await api<Created>(page, 'POST', '/gift-register/events', {
    title: 'Ananya and Vikram’s wedding',
    event_type: 'wedding',
    event_date: today,
    side: 'theirs',
    host_family_id: family.id,
  });
  await api(page, 'POST', '/gift-register/gifts', {
    direction: 'given',
    family_id: family.id,
    event_id: wedding.id,
    amount: '2101.00',
  });
  const owned = await api<Created>(page, 'POST', '/owned-items', {
    name: 'Front-load washing machine',
    price: '32000.00',
    currency: 'INR',
    purchased_on: today,
  });
  const milk = await api<Created>(page, 'POST', '/price-book/products', {
    name: 'Amul Taaza toned milk',
    group: 'Dairy',
    unit: 'L',
    default_pack_size: '1',
  });
  await api(page, 'POST', `/price-book/products/${milk.id}/points`, {
    paid: '56.00',
    observed_on: today,
    store: 'Daily Mart Supermarket',
  });
  const rule = await api<Created>(page, 'POST', '/automation/rules', {
    name: 'Coffee shops are eating out',
    conditions: [{ field: 'description', operator: 'contains', text: 'coffee' }],
    actions: [{ kind: 'append_note', text: 'Coffee out' }],
  });
  await api(page, 'POST', '/money-map/start');
  return {
    cashId: cash.id,
    details: [
      `/accounts/${cash.id}`,
      `/cards/${creditCard.id}`,
      `/claims/${claim.id}`,
      `/loans/${loan.id}`,
      `/investments/holdings/${holding.id}`,
      `/groups/${groupId}/kitties/${kitty.id}`,
      `/lend-borrow/ious/${iou.id}`,
      `/think-twice/items/${wish.id}`,
      `/things-i-own/items/${owned.id}`,
      `/price-book/products/${milk.id}`,
      `/gifts/events/${wedding.id}`,
      `/gifts/families/${family.id}`,
      `/automation/${rule.id}`,
    ],
  };
}

/** Community, challenge, settlement and file-backed records (API setup only). */
async function seedSocialAndFiles(
  page: Page,
  ids: { groupId: string; meId: string; friendId: string; communityId: string },
) {
  const today = todayInKolkata();
  const post = await api<Created>(page, 'POST', `/communities/${ids.communityId}/posts`, {
    title: 'How do you split a shared electricity bill fairly?',
    body: 'Our consumer reference is MSEDCL-CONSUMER-REF-0001234567890123456789 every month.',
    kind: 'question',
    label: 'question',
  });
  const ends = new Date(`${today}T00:00:00Z`);
  ends.setUTCDate(ends.getUTCDate() + 30);
  const challenge = await api<Created>(page, 'POST', '/challenges', {
    title: 'Thirty days without takeaway',
    challenge_type: 'no_spend',
    metric: 'days',
    target_value: 20,
    starts_on: today,
    ends_on: ends.toISOString().slice(0, 10),
    visibility: 'private',
  });
  const settlement = await api<Created>(page, 'POST', `/groups/${ids.groupId}/settlements`, {
    payer_user_id: ids.friendId,
    payee_user_id: ids.meId,
    amount: '900.00',
    method: 'upi',
    note: 'Electricity share',
  });
  const receiptFile = await apiUpload(page, 'receipt', receiptPng('dmart-receipt.png'));
  const receipt = await api<Created>(page, 'POST', '/receipts', {
    file_ids: [receiptFile],
    notes: 'Monthly groceries',
  });
  const bank = await api<Created>(page, 'POST', '/accounts', {
    name: 'Statement account',
    account_type: 'bank',
    currency: 'INR',
    opening_balance: '10000.00',
  });
  const statement = await apiUpload(
    page,
    'statement_import',
    csvFile('statement.csv', [
      ['Date', 'Description', 'Amount'],
      [today, 'UPI-SWIGGY-ORDER-8899001122@okicici', '-450.00'],
      [today, 'NEFT salary credit', '50000.00'],
    ]),
  );
  const imported = await api<Created>(page, 'POST', '/imports', {
    account_id: bank.id,
    file_id: statement,
  });
  return [
    `/posts/${post.id}`,
    `/challenges/${challenge.id}`,
    `/groups/${ids.groupId}/settings`,
    `/groups/${ids.groupId}/expenses`,
    `/groups/${ids.groupId}/settlements/${settlement.id}`,
    `/receipts/${receipt.id}`,
    `/imports/${imported.id}`,
  ];
}

/**
 * Where the page is wider than the screen: the outermost elements reaching
 * past its right edge (inside a parent that fits), not inside a scroll box or
 * fixed layer of their own.
 */
async function overflowCulprits(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const width = document.documentElement.clientWidth;
    const pastEdge = (element: Element) =>
      element.getClientRects().length > 0 && element.getBoundingClientRect().right > width + 1;
    // Inside a scroll box of its own, or in a fixed layer (the tab bar and
    // toasts span the page's scroll width, so they follow it, not cause it).
    const clipped = (element: Element) => {
      if (getComputedStyle(element).position === 'fixed') return true;
      for (let node = element.parentElement; node; node = node.parentElement) {
        if (node === document.body || node === document.documentElement) return false;
        const style = getComputedStyle(node);
        if (style.overflowX !== 'visible' || style.position === 'fixed') return true;
      }
      return false;
    };
    const describe = (element: Element) =>
      `${element.tagName.toLowerCase()}.${Array.from(element.classList).slice(0, 8).join('.')}`;
    const origins = Array.from(document.body.querySelectorAll('*')).filter(
      (element) =>
        pastEdge(element) &&
        !clipped(element) &&
        element.parentElement !== null &&
        !pastEdge(element.parentElement),
    );
    // Text running past the edge of a box that itself fits (a long word).
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    const texts: string[] = [];
    for (let node = walker.nextNode(); node && texts.length < 4; node = walker.nextNode()) {
      const parent = node.parentElement;
      if (!parent || !node.textContent?.trim() || pastEdge(parent) || clipped(parent)) continue;
      const range = document.createRange();
      range.selectNodeContents(node);
      if (range.getBoundingClientRect().right > width + 1) {
        texts.push(`text “${node.textContent.trim().slice(0, 40)}” in ${describe(parent)}`);
      }
    }
    return [
      ...texts,
      ...origins.slice(0, 4).map((element) => {
        const box = element.getBoundingClientRect();
        const text = element.textContent.trim().slice(0, 40);
        return (
          `${describe(element)} “${text}” (${Math.round(box.width)} px wide, ` +
          `right edge ${Math.round(box.right)}) in ${describe(element.parentElement as Element)}`
        );
      }),
    ];
  });
}

test('every signed-in page reflows at 200 % text', async ({ page, browser }, testInfo) => {
  // WCAG 1.4.4 and 1.4.10: large text reflows (into one column on a phone,
  // beside a narrowed sidebar on a tablet) instead of pushing content off the
  // side, on every project's screen width.
  const peer = await openPeerPage(browser, testInfo);
  const { transactionId, goalId, groupId, meId, friendId, community } = await seed(
    page,
    peer,
  ).finally(() => peer.context().close());
  const { cashId, details } = await seedFeatures(page, groupId);
  const more = await seedSocialAndFiles(page, {
    groupId,
    meId,
    friendId,
    communityId: community.id,
  });
  await api(page, 'PATCH', '/me/preferences', { text_scale_percent: 200 });

  const pages = [
    '/dashboard',
    '/transactions',
    '/transactions/new',
    `/transactions/${transactionId}`,
    '/accounts',
    '/accounts/new',
    '/budgets',
    '/budgets/new',
    '/planning',
    '/goals',
    `/goals/${goalId}`,
    '/subscriptions',
    '/receipts',
    '/imports',
    '/imports/new',
    '/analytics',
    '/reports',
    '/groups',
    `/groups/${groupId}`,
    `/groups/${groupId}/expenses/new`,
    `/groups/${groupId}/balances`,
    `/groups/${groupId}/kitties`,
    '/communities',
    '/notifications',
    '/lend-borrow',
    '/think-twice',
    `/accounts/${cashId}/cash`,
    '/gifts',
    '/things-i-own',
    '/price-book',
    '/money-map',
    '/automation',
    '/loans',
    '/cards',
    '/claims',
    '/investments',
    '/tax-saver',
    '/year-in-review',
    '/search?q=Big',
    '/help',
    '/settings/profile',
    '/settings/security',
    '/settings/privacy',
    '/settings/notifications',
    '/settings/exchange-rates',
    '/settings/integrations',
    '/settings/limits',
    '/accounts/payment-methods',
    '/transfers/new',
    '/categories',
    '/planning/bills',
    '/planning/recurring',
    '/net-worth',
    '/insights',
    '/friends',
    '/challenges',
    '/lend-borrow/new',
    '/think-twice/new',
    '/things-i-own/new',
    '/price-book/new',
    '/automation/new',
    '/loans/new',
    '/loans/planner',
    '/claims/new',
    '/investments/new',
    '/gifts/new',
    '/goals/new',
    '/subscriptions/new',
    `/groups/${groupId}/kitties/new`,
    ...details,
    ...more,
    `/communities/${community.slug}`,
    `/communities/${community.slug}/settings`,
    `/communities/${community.slug}/moderation`,
    `/groups/${groupId}/recurring`,
    `/groups/${groupId}/reports`,
    '/me/moderation',
    '/settings/moderation',
    '/help/guides',
    // Staff pages: a signed-in user without a staff role sees their
    // access notice (the e2e support has no staff user; roles are not set
    // through the API).
    '/staff/support',
    '/staff/usage',
    '/staff/jobs',
    '/staff/moderation',
    '/staff/product-analytics',
  ];
  test.setTimeout(180_000 + pages.length * 30_000);
  for (const path of pages) {
    await test.step(path, async () => {
      await page.goto(path);
      await settle(page);
      expect(await page.evaluate(() => document.documentElement.style.fontSize)).toBe('200%');
      const overflow = await page.evaluate(() => {
        const root = document.scrollingElement ?? document.documentElement;
        return root.scrollWidth - root.clientWidth;
      });
      const where = overflow > 0 ? `: ${(await overflowCulprits(page)).join('; ')}` : '';
      expect
        .soft(overflow, `${path} scrolls sideways by ${overflow} px at 200 % text${where}`)
        .toBeLessThanOrEqual(0);
    });
  }
});

test.describe('reduced motion', () => {
  async function buttonTransition(page: Page) {
    return page.getByRole('button', { name: 'Sign in', exact: true }).evaluate((element) => {
      const style = getComputedStyle(element);
      return { property: style.transitionProperty, duration: style.transitionDuration };
    });
  }

  test('transitions run normally without the setting', async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'no-preference' });
    await page.goto('/sign-in');
    const transition = await buttonTransition(page);
    expect(transition.property).toContain('color');
    expect(transition.duration).not.toMatch(/^0s$/);
  });

  test('prefers-reduced-motion turns transitions and animations off', async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await page.goto('/sign-in');
    await expect(page.getByRole('heading', { level: 1, name: 'Sign in' })).toBeVisible();
    // Buttons animate their colours (transition-colors motion-reduce:transition-none).
    const transition = await buttonTransition(page);
    expect(transition.property).toBe('none');

    // Loading spinners and skeletons stop spinning/pulsing: hold the session check.
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route('**/api/v1/auth/session', async (route) => {
      await held;
      await route.continue();
    });
    await page.goto('/dashboard');
    const animated = page.locator('.animate-spin, .animate-pulse').first();
    await expect(animated).toBeAttached();
    // motion-reduce:animate-none removes the animation outright.
    expect(await animated.evaluate((element) => getComputedStyle(element).animationName)).toBe(
      'none',
    );
    release();
  });
});
