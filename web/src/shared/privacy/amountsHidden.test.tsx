import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it } from 'vitest';
import { formatAxisMoney } from '@/shared/components/charts/scale';
import { MoneyText } from '@/shared/components/MoneyText';
import { formatMoney } from '@/shared/formatting/money';
import { I18nProvider } from '@/shared/i18n/I18nProvider';
import { readPreference } from '@/shared/utils/preferences';
import { amountsHidden, setAmountsHidden } from './amountsHidden';
import { HideAmountsButton } from './HideAmountsButton';

afterEach(() => {
  setAmountsHidden(false);
});

describe('hide amounts', () => {
  it('masks digits and sign but keeps the currency, unless revealed', () => {
    setAmountsHidden(true);
    expect(formatMoney('1234.50', 'INR', 'en-IN')).toBe('₹••••');
    expect(formatMoney('-99999999.00', 'USD', 'en-US')).toBe('$••••');
    expect(formatMoney('-5.00', 'USD', 'en-US', { accounting: true })).toBe('$••••');
    expect(formatMoney('12.00', 'EUR', 'de-DE')).toBe('••••\u00a0€');
    expect(formatMoney('7.00', 'USD', 'en-US', { signDisplay: 'always' })).toBe('$••••');
    expect(formatMoney('1234.50', 'INR', 'en-IN', { reveal: true })).toBe('₹1,234.50');
    expect(formatAxisMoney(250000, 'INR', 2, 'en-IN')).toBe('••••');
    setAmountsHidden(false);
    expect(formatMoney('1234.50', 'INR', 'en-IN')).toBe('₹1,234.50');
  });

  it('is remembered on this device', () => {
    setAmountsHidden(true);
    expect(readPreference('hideAmounts')).toBe('1');
    setAmountsHidden(false);
    expect(readPreference('hideAmounts')).toBeNull();
  });

  it('switches every amount on screen from one pressed button', async () => {
    const user = userEvent.setup();
    render(
      <I18nProvider language="en">
        <HideAmountsButton />
        <MoneyText money={{ amount: '-25.00', currency: 'USD' }} emphasis="signed" />
      </I18nProvider>,
    );
    const button = screen.getByRole('button', { name: 'Hide amounts' });
    expect(button).toHaveAttribute('aria-pressed', 'false');
    expect(screen.getByText('-$25.00')).toHaveClass('text-danger');

    await user.click(button);
    expect(button).toHaveAttribute('aria-pressed', 'true');
    expect(amountsHidden()).toBe(true);
    expect(screen.queryByText('-$25.00')).not.toBeInTheDocument();
    expect(screen.getByText('Amount hidden')).toBeInTheDocument();
    const mask = screen.getByText('$••••');
    expect(mask).toHaveAttribute('aria-hidden', 'true');
    // Neither the exact value nor the direction leaks through markup or color.
    expect(document.querySelector('data')).toBeNull();
    expect(document.querySelector('.text-danger')).toBeNull();

    await user.click(button);
    expect(screen.getByText('-$25.00')).toBeInTheDocument();
  });

  it('follows a change made in another tab', () => {
    render(
      <I18nProvider language="en">
        <MoneyText money={{ amount: '10.00', currency: 'USD' }} />
      </I18nProvider>,
    );
    act(() => {
      // eslint-disable-next-line no-restricted-globals -- simulating the other tab's write
      localStorage.setItem('montra.hideAmounts', '1');
      window.dispatchEvent(new StorageEvent('storage', { key: 'montra.hideAmounts' }));
    });
    expect(screen.getByText('Amount hidden')).toBeInTheDocument();
  });
});
