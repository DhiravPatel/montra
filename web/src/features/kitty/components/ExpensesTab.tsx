import { Link } from 'react-router';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { groupExpensePath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { kittyExpenseLink } from '../group';
import type { KittyDetail } from '../types';

/** Kitty-paid group expenses only (edited through the group expense pages). */
export function ExpensesTab({ kitty }: { kitty: KittyDetail }) {
  const { t, formatLocale } = useI18n();
  return (
    <Card
      title={t('kitty.expenses.title')}
      description={t('kitty.expenses.body')}
      actions={
        kitty.permissions.can_add_expense ? (
          <ButtonLink to={kittyExpenseLink(kitty)} size="sm">
            <Icon name="plus" className="size-4" />
            {t('kitty.expenses.add')}
          </ButtonLink>
        ) : null
      }
    >
      {kitty.expenses.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('kitty.expenses.none')}</p>
      ) : (
        <ul className="divide-y divide-line">
          {kitty.expenses.map((expense) => (
            <li
              key={expense.expense_id}
              className="flex flex-col gap-2 py-3.5 first:pt-0 last:pb-0 sm:flex-row sm:items-start sm:justify-between"
            >
              <div className="min-w-0 space-y-1">
                {expense.status === 'deleted' ? (
                  <p className="font-semibold text-fg line-through">{expense.description}</p>
                ) : (
                  <Link
                    to={groupExpensePath(kitty.group_id, expense.expense_id)}
                    className="font-semibold text-fg underline-offset-4 hover:underline"
                  >
                    {expense.description}
                  </Link>
                )}
                <p className="text-sm text-fg-muted">
                  {formatLocalDate(expense.expense_date, formatLocale)}
                </p>
                {expense.status !== 'active' ? (
                  <StatusBadge tone={expense.status === 'deleted' ? 'neutral' : 'warning'}>
                    {expense.status === 'deleted'
                      ? t('kitty.expenses.deleted')
                      : t('kitty.expenses.disputed')}
                  </StatusBadge>
                ) : null}
                {expense.advance.amount_minor > 0 ? (
                  <p className="text-sm text-fg">
                    {t('kitty.expenses.advance')} <MoneyText money={expense.advance} />
                  </p>
                ) : null}
              </div>
              <div className="shrink-0 space-y-1 text-start sm:text-end">
                <MoneyText money={expense.amount} className="block font-bold text-fg" />
                {expense.group_amount.currency !== expense.amount.currency ? (
                  <p className="text-sm text-fg-muted">
                    <MoneyText money={expense.group_amount} />
                  </p>
                ) : null}
                <p className="text-sm text-fg-muted">
                  {t('kitty.expenses.myShare')} <MoneyText money={expense.my_share} />
                </p>
              </div>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}
