import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { writePreference } from '@/shared/utils/preferences';
import { expectNoAxeViolations } from '@/tests/axe';
import { findPageHeading, renderRoute } from '@/tests/render';

describe('axe: public pages', () => {
  it('landing', async () => {
    renderRoute('/');
    await findPageHeading(/Know your money/);
    await expectNoAxeViolations();
  });

  it('landing in the dark theme (via its own toggle) and with every FAQ answer open', async () => {
    const user = userEvent.setup();
    renderRoute('/');
    await findPageHeading(/Know your money/);
    await user.click(screen.getByRole('button', { name: 'Switch to dark theme' }));
    expect(document.documentElement).toHaveAttribute('data-theme', 'dark');
    const faq = screen.getByRole('region', { name: 'Answered straight.' });
    for (const question of within(faq).getAllByRole('button', { expanded: false })) {
      await user.click(question);
    }
    await expectNoAxeViolations();
    writePreference('theme', null);
  });

  it('landing with reduced motion (account setting) and the ticker paused', async () => {
    const user = userEvent.setup();
    document.documentElement.setAttribute('data-motion', 'reduce');
    try {
      renderRoute('/');
      await findPageHeading(/Know your money/);
      await user.click(screen.getByRole('button', { name: 'Pause ticker' }));
      await expectNoAxeViolations();
    } finally {
      document.documentElement.removeAttribute('data-motion');
    }
  });

  it('sign in', async () => {
    renderRoute('/sign-in');
    await findPageHeading('Sign in');
    await expectNoAxeViolations();
  });

  it('sign in with field errors', async () => {
    const user = userEvent.setup();
    renderRoute('/sign-in');
    await findPageHeading('Sign in');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));
    await waitFor(() => {
      expect(screen.getByLabelText('Email')).toHaveAttribute('aria-invalid', 'true');
    });
    await expectNoAxeViolations();
  });

  it('sign up', async () => {
    renderRoute('/sign-up');
    await findPageHeading('Create your account');
    await waitFor(() => {
      expect(screen.getByLabelText('Main currency')).toBeEnabled();
    });
    await expectNoAxeViolations();
  });

  it('sign up with field errors', async () => {
    const user = userEvent.setup();
    renderRoute('/sign-up');
    await findPageHeading('Create your account');
    await waitFor(() => {
      expect(screen.getByLabelText('Main currency')).toBeEnabled();
    });
    await user.click(screen.getByRole('button', { name: 'Create account' }));
    await waitFor(() => {
      expect(screen.getByLabelText('Email')).toHaveAttribute('aria-invalid', 'true');
    });
    await expectNoAxeViolations();
  });
});
