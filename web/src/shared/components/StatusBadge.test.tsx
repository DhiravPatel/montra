import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { StatusBadge } from './StatusBadge';

describe('StatusBadge', () => {
  it('shows an icon and its text', () => {
    render(<StatusBadge tone="success">Paid</StatusBadge>);
    const badge = screen.getByText('Paid');
    expect(badge.querySelector('svg')).not.toBeNull();
  });

  it('never grows wider than its container: the label wraps instead', () => {
    render(<StatusBadge>Reimbursable · Acme Corporation Private Limited</StatusBadge>);
    const badge = screen.getByText(/Reimbursable/);
    expect(badge).toHaveClass('max-w-full', '[overflow-wrap:anywhere]');
    expect(badge).not.toHaveClass('whitespace-nowrap');
  });
});
