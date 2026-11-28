import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { describe, expect, it } from 'vitest';
import { Button, ButtonLink } from './Button';
import { buttonClasses } from './buttonStyles';
import { IconButton } from './IconButton';

const LONG = 'Review possible transfers';

describe('Button', () => {
  it('never grows wider than its container: a long label wraps instead', () => {
    render(<Button>{LONG}</Button>);
    const button = screen.getByRole('button', { name: LONG });
    // Large text in a narrow container, at any breakpoint: cap the width and
    // wrap (centred) instead of overflowing. A label that fits stays on one line.
    expect(button).toHaveClass('max-w-full', 'whitespace-normal', 'break-words', 'text-center');
    // In a row it keeps its width while it fits (siblings give way first).
    expect(button).toHaveClass('shrink-0');
    expect(button).not.toHaveClass('whitespace-nowrap');
    expect(button.className).not.toMatch(/(^|\s)\w+:whitespace-nowrap/);
  });

  it('keeps its accessible name when the label wraps', () => {
    render(
      <Button aria-label="Save accessibility settings for this account">
        Save accessibility settings
      </Button>,
    );
    expect(
      screen.getByRole('button', { name: 'Save accessibility settings for this account' }),
    ).toBeVisible();
  });

  it('styles links as buttons the same way', () => {
    render(
      <MemoryRouter>
        <ButtonLink to="/transactions/transfer-suggestions">{LONG}</ButtonLink>
      </MemoryRouter>,
    );
    const link = screen.getByRole('link', { name: LONG });
    expect(link.className).toBe(buttonClasses('primary', 'md'));
    expect(link).toHaveClass('max-w-full', 'whitespace-normal');
  });

  it('keeps the minimum touch target for both sizes', () => {
    expect(buttonClasses('primary', 'md')).toContain('min-h-11');
    expect(buttonClasses('secondary', 'sm')).toContain('min-h-9');
  });

  it('blocks activation while loading without losing focus', () => {
    render(<Button loading>{LONG}</Button>);
    const button = screen.getByRole('button', { name: LONG });
    expect(button).toHaveAttribute('aria-disabled', 'true');
    expect(button).toHaveAttribute('aria-busy', 'true');
    expect(button).not.toBeDisabled();
  });
});

describe('IconButton', () => {
  it('is unchanged: a fixed square named by its label', () => {
    render(<IconButton icon="trash" label="Delete rule" />);
    const button = screen.getByRole('button', { name: 'Delete rule' });
    expect(button).toHaveClass('size-11', 'shrink-0');
    expect(button).not.toHaveClass('whitespace-normal');
    expect(button).not.toHaveClass('max-w-full');
    expect(button).toHaveTextContent('');
  });
});
