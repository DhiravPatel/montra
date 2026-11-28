import { createMemoryRouter } from 'react-router';
import { describe, expect, it } from 'vitest';
import { routes } from './routes';
import { observeScreenViews, routeTemplateFromMatches } from '@/shared/analytics/routeTemplate';

/** The app's own route definitions, without rendering anything. */
function routerAt(path: string) {
  return createMemoryRouter(routes, { initialEntries: [path] });
}

describe('route templates', () => {
  it('come from the router definitions, never from the URL', async () => {
    const reported: string[] = [];
    const router = routerAt('/budgets/3f2a9c1e-0000-4000-8000-000000000000');
    const stop = observeScreenViews(router, (template) => reported.push(template));
    await router.navigate('/groups/g-1/expenses/e-2/edit?from=list#top');
    await router.navigate('/transactions/42');
    await router.navigate('/settings/exchange-rates');
    await router.navigate('/');
    stop();
    expect(reported).toEqual([
      '/budgets/:budgetId',
      '/groups/:groupId/expenses/:expenseId/edit',
      '/transactions/:transactionId',
      '/settings/exchange-rates',
      '/',
    ]);
    expect(reported.join(' ')).not.toMatch(/3f2a|g-1|e-2|42|from=|#top/);
  });

  it('reports nothing for the catch-all route', async () => {
    const reported: string[] = [];
    const router = routerAt('/no/such/page');
    const stop = observeScreenViews(router, (template) => reported.push(template));
    await router.navigate('/also-missing');
    stop();
    expect(reported).toEqual([]);
  });

  it('skips templates the API would refuse', () => {
    expect(
      routeTemplateFromMatches([{ route: { path: 'reports' } }, { route: { index: true } }]),
    ).toBe('/reports');
    expect(routeTemplateFromMatches([{ route: { path: 'settings/2fa' } }])).toBeNull();
    expect(routeTemplateFromMatches([{ route: { path: '*' } }])).toBeNull();
  });
});
