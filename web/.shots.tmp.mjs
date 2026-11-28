// Screenshots of key pages as the seeded demo user. Usage:
//   node shots.mjs <outDir> [baseURL]
import { chromium, devices } from '@playwright/test';
import { mkdirSync } from 'node:fs';
const out = process.argv[2];
const base = process.argv[3] ?? 'http://localhost:5199';
mkdirSync(out, { recursive: true });
const pages = (process.env.PAGES ?? '/dashboard,/transactions,/transactions/new,/accounts,/budgets,/goals,/investments,/groups,/settings,/planning,/loans,/cards').split(',');
const publicPages = (process.env.PUBLIC ?? '/sign-in,/sign-up').split(',');
const variants = [
  { name: 'desktop-light', opts: { viewport: { width: 1440, height: 900 }, colorScheme: 'light' } },
  { name: 'desktop-dark', opts: { viewport: { width: 1440, height: 900 }, colorScheme: 'dark' } },
  { name: 'phone-light', opts: { ...devices['Pixel 7'], colorScheme: 'light' } },
  { name: 'phone-dark', opts: { ...devices['Pixel 7'], colorScheme: 'dark' } },
].filter((v) => !process.env.VARIANTS || process.env.VARIANTS.split(',').includes(v.name));
const browser = await chromium.launch({ channel: 'chrome' });
for (const v of variants) {
  const ctx = await browser.newContext({ ...v.opts, baseURL: base });
  const page = await ctx.newPage();
  for (const p of publicPages) {
    await page.goto(p, { waitUntil: 'networkidle' }).catch(() => {});
    await page.screenshot({ path: `${out}/${v.name}${p.replaceAll('/', '_')}.png`, fullPage: false });
  }
  let login;
  for (let attempt = 0; attempt < 8; attempt += 1) {
    login = await page.request.post('/api/v1/auth/login', {
      headers: { 'X-Montra-Client': 'web' },
      data: { email: process.env.DEMO_EMAIL ?? 'demo.asha@example.com', password: 'Montra-Demo-Seed-2026!' },
    });
    if (login.status() !== 429) break;
    await page.waitForTimeout((Number(login.headers()['retry-after']) || 10) * 1000 + 500);
  }
  if (login.status() !== 200) { console.log('login failed', login.status(), await login.text()); continue; }
  for (const p of pages) {
    await page.goto(p, { waitUntil: 'networkidle' }).catch(() => {});
    await page.waitForTimeout(400);
    await page.screenshot({ path: `${out}/${v.name}${p.replaceAll('/', '_')}.png`, fullPage: process.env.FULL === '1' });
  }
  await ctx.close();
}
await browser.close();
console.log('done');
