import { http, HttpResponse } from 'msw';
import { afterEach, describe, expect, it } from 'vitest';
import { api } from '@/shared/api/client';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { FEATURE_OPERATIONS, featureFor } from './featureUsage';
import { productAnalytics } from './instance';

afterEach(() => {
  productAnalytics.setEnabled(false);
});

describe('feature use from API operations', () => {
  it('maps the contract operation, not the concrete URL', () => {
    expect(featureFor('post', '/transactions')).toBe('transaction_created');
    expect(featureFor('POST', '/groups/{id}/expenses')).toBe('group_expense_created');
    expect(featureFor('GET', '/transactions')).toBeUndefined();
    expect(featureFor('POST', '/analytics/events')).toBeUndefined();
    expect(new Set(FEATURE_OPERATIONS.map(([, , key]) => key)).size).toBe(
      FEATURE_OPERATIONS.length,
    );
  });

  it('counts successful operations only, and only while opted in', async () => {
    testBackend.user = makeUser();
    let answer = 201;
    server.use(
      http.post(`${API}/transactions`, () =>
        answer === 201
          ? HttpResponse.json(envelope({}), { status: 201 })
          : HttpResponse.json(errorBody({ code: 'VALIDATION_ERROR' }), { status: 422 }),
      ),
    );
    const create = () =>
      api.POST('/transactions', { body: {} as never, params: { header: {} as never } });

    await create();
    expect(productAnalytics.pending()).toBe(0); // opted out

    productAnalytics.setEnabled(true);
    await create();
    expect(productAnalytics.pending()).toBe(1);
    answer = 422;
    await create();
    expect(productAnalytics.pending()).toBe(1);
  });
});
