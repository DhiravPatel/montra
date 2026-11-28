import { screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { CSRF_COOKIE } from '@/shared/api/csrf';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const CALLBACK = '/auth/google/callback?code=4%2Fabc&state=state-1234567890abcdef';

describe('GoogleCallbackPage', () => {
  it('posts the code and state once and signs the person in', async () => {
    let posted: unknown[] = [];
    server.use(
      http.post(`${API}/auth/google/callback`, async ({ request }) => {
        posted = [...posted, await request.json()];
        testBackend.user = makeUser({ onboarding_completed: true, has_password: false });
        document.cookie = `${CSRF_COOKIE}=csrf-cookie-token; path=/`;
        return HttpResponse.json(
          envelope({ status: 'authenticated', user: testBackend.user, csrf_token: 'csrf-1' }),
        );
      }),
    );
    renderRoute(CALLBACK);
    expect(await findPageHeading('Home')).toBeInTheDocument();
    expect(posted).toEqual([{ code: '4/abc', state: 'state-1234567890abcdef' }]);
  });

  it('explains that an existing account must be signed in and linked first', async () => {
    server.use(
      http.post(`${API}/auth/google/callback`, () =>
        HttpResponse.json(
          envelope({ status: 'link_required', provider_email: 'asha@example.com' }),
        ),
      ),
    );
    renderRoute(CALLBACK);
    expect(await screen.findByText('You already have a Montra account')).toBeInTheDocument();
    expect(screen.getByText(/An account for asha@example.com already exists/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Back to sign in' })).toHaveAttribute(
      'href',
      '/sign-in',
    );
    await expectNoAxeViolations();
  });

  it('sends a new Google email to the sign-up page', async () => {
    server.use(
      http.post(`${API}/auth/google/callback`, () =>
        HttpResponse.json(
          envelope({ status: 'registration_required', provider_email: 'new@example.com' }),
        ),
      ),
    );
    renderRoute(CALLBACK);
    expect(await screen.findByText('No account for this Google email yet')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Go to sign up' })).toHaveAttribute('href', '/sign-up');
  });

  it('tells a browser to finish in the app when the flow was started there', async () => {
    server.use(
      http.post(`${API}/auth/google/callback`, () =>
        HttpResponse.json(
          errorBody({
            code: 'CONFLICT',
            message: 'This sign-in was started in the Montra app.',
            details: [{ code: 'oauth_client_mismatch', message: 'Finish it in the app.' }],
          }),
          { status: 409 },
        ),
      ),
    );
    renderRoute(CALLBACK);
    expect(await screen.findByText('Finish in the Montra app')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Copy link' })).toBeInTheDocument();
  });

  it('reports an expired attempt and a cancelled consent', async () => {
    server.use(
      http.post(`${API}/auth/google/callback`, () =>
        HttpResponse.json(errorBody({ code: 'GONE', message: 'Expired.' }), { status: 410 }),
      ),
    );
    const { unmount } = renderRoute(CALLBACK);
    expect(await screen.findByText('This sign-in attempt has expired')).toBeInTheDocument();
    unmount();

    renderRoute('/auth/google/callback?error=access_denied');
    expect(await screen.findByText('Google sign-in was cancelled')).toBeInTheDocument();
  });
});
