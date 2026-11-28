import { render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { AppProviders } from '@/app/providers/AppProviders';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeExplanation } from '@/tests/loansFixtures';
import { createTestQueryClient } from '@/tests/render';
import { ExplanationList, FigureExplanation } from './Explanation';

function renderWith(node: ReactNode) {
  return render(
    <AppProviders queryClient={createTestQueryClient()} language="en">
      <main>{node}</main>
    </AppProviders>,
  );
}

describe('FigureExplanation', () => {
  it('names the figure and shows formula, inputs, exact value and rounding when opened', async () => {
    const user = userEvent.setup();
    const { container } = renderWith(<FigureExplanation explanation={makeExplanation()} />);
    const toggle = screen.getByRole('button', { name: 'How is “EMI” calculated?' });
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByText('Formula')).not.toBeInTheDocument();

    await user.click(toggle);
    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    const panel = document.getElementById(toggle.getAttribute('aria-controls') ?? '');
    expect(panel).not.toBeNull();
    expect(panel).toBeVisible();
    expect(screen.getByText('EMI = P·r·(1+r)ⁿ ÷ ((1+r)ⁿ − 1)')).toBeInTheDocument();
    expect(screen.getByText('Principal')).toBeInTheDocument();
    expect(screen.getByText('100000.00')).toBeInTheDocument();
    expect(screen.getByText('Monthly rate')).toBeInTheDocument();
    expect(screen.getByText('8745.148')).toBeInTheDocument();
    expect(screen.getByText('8745.15')).toBeInTheDocument();
    expect(
      screen.getByText('Rounded up to the smallest unit of the currency.'),
    ).toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(toggle);
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
  });

  it('labels an estimate and names its assumption', async () => {
    const user = userEvent.setup();
    renderWith(
      <FigureExplanation
        explanation={makeExplanation({
          figure: 'interest_saved',
          estimate: 'formula_from_lender_balance',
        })}
      />,
    );
    await user.click(screen.getByRole('button', { name: 'How is “Interest saved” calculated?' }));
    expect(screen.getByText('Estimate')).toBeInTheDocument();
    expect(
      screen.getByText(/Assumes Montra’s formula from the lender’s balance/),
    ).toBeInTheDocument();
  });

  it('renders nothing without an explanation, and lists every other figure', () => {
    const { container } = renderWith(<FigureExplanation explanation={undefined} />);
    expect(container.querySelector('button')).toBeNull();
    renderWith(
      <ExplanationList
        explanations={[makeExplanation(), makeExplanation({ figure: 'end_date' })]}
        exclude={['emi']}
      />,
    );
    expect(
      screen.getByRole('button', { name: 'How is “End date” calculated?' }),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'How is “EMI” calculated?' })).toBeNull();
  });
});
