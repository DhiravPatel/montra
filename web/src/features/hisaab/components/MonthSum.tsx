import type { ReactNode } from 'react';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { formatMoney } from '@/shared/formatting/money';
import { useI18n } from '@/shared/i18n/I18nContext';
import { balanceLook, lineLabel, unitLabel } from '../labels';
import type { HisaabItem, HisaabLine, HisaabMonth } from '../types';

/**
 * The month's sum, line by line, exactly as the server worked it out:
 * each line is rounded once and the total is the sum of the lines, so
 * what is shown always adds up.
 */
export function MonthSum({ item, month }: { item: HisaabItem; month: HisaabMonth }) {
  const { t, formatLocale } = useI18n();
  const money = (amount: string) => formatMoney(amount, month.currency, formatLocale);
  const unit = item.unit ? t(unitLabel[item.unit]) : '';
  const how = (line: HisaabLine) => {
    const rate = money(line.rate.amount);
    switch (line.code) {
      case 'supply':
        return t('hisaab.sum.qtyTimesRate', { quantity: line.quantity, unit, rate });
      case 'day_pay':
        return t('hisaab.sum.daysTimesRate', { days: line.quantity, rate });
      default:
        return t('hisaab.sum.daysOfSalary', {
          days: line.quantity,
          rate,
          working: line.working_days ?? 0,
        });
    }
  };
  const look = balanceLook[month.balance_state];
  const row = (key: string, label: string, value: ReactNode, detail?: string, strong = false) => (
    <div
      key={key}
      className={
        strong
          ? 'flex items-baseline justify-between gap-4 border-t border-line pt-2 font-semibold'
          : 'flex items-baseline justify-between gap-4'
      }
    >
      <dt className="min-w-0">
        <span className="text-fg">{label}</span>
        {detail ? <span className="block text-sm text-fg-muted">{detail}</span> : null}
      </dt>
      <dd className="shrink-0 tabular-nums text-fg">{value}</dd>
    </div>
  );
  const minus = (amount: string) => `− ${money(amount)}`;
  return (
    <div>
      <dl className="space-y-2">
        {month.lines.length === 0 ? row('nothing', t('hisaab.sum.nothing'), money('0')) : null}
        {month.lines.map((line, i) =>
          row(
            `${line.code}-${String(i)}`,
            t(lineLabel[line.code]),
            line.subtract ? minus(line.amount.amount) : money(line.amount.amount),
            how(line),
          ),
        )}
        {month.bonuses.amount_minor > 0
          ? row('bonuses', t('hisaab.sum.bonuses'), money(month.bonuses.amount))
          : null}
        {month.deductions.amount_minor > 0
          ? row('deductions', t('hisaab.sum.deductions'), minus(month.deductions.amount))
          : null}
        {row('due', t('hisaab.sum.due'), <MoneyText money={month.due} />, undefined, true)}
        {month.paid.amount_minor > 0
          ? row('paid', t('hisaab.sum.paid'), minus(month.paid.amount))
          : null}
        {month.advance_recovered.amount_minor > 0
          ? row(
              'recovered',
              t('hisaab.sum.advanceRecovered'),
              minus(month.advance_recovered.amount),
            )
          : null}
        {row(
          'balance',
          t('hisaab.sum.balance'),
          <MoneyText money={month.balance} />,
          undefined,
          true,
        )}
      </dl>
      <div className="mt-3 flex flex-wrap items-center gap-2">
        <StatusBadge tone={look.tone}>{t(look.label)}</StatusBadge>
        {month.projected ? (
          <span className="text-sm text-fg-muted">{t('hisaab.sum.projected')}</span>
        ) : null}
      </div>
    </div>
  );
}

/** "Worked 21.5 of 27 days · absent 2 · half days 1" or "Delivered 30 days · 46 L". */
export function MonthCounts({ item, month }: { item: HisaabItem; month: HisaabMonth }) {
  const { t } = useI18n();
  const parts: string[] = [];
  if (item.kind === 'supply') {
    parts.push(t('hisaab.counts.delivered', { count: month.delivered_days }));
    if (month.skipped_days > 0)
      parts.push(t('hisaab.counts.skipped', { count: month.skipped_days }));
    parts.push(
      t('hisaab.counts.total', {
        quantity: month.total_quantity,
        unit: item.unit ? t(unitLabel[item.unit]) : '',
      }),
    );
  } else {
    parts.push(
      item.pay_basis === 'monthly'
        ? t('hisaab.counts.workedOf', { worked: month.worked_days, days: month.scheduled_days })
        : t('hisaab.counts.worked', { worked: month.worked_days }),
    );
    if (month.absent_days > 0) parts.push(t('hisaab.counts.absent', { count: month.absent_days }));
    if (month.half_days > 0) parts.push(t('hisaab.counts.halfDays', { count: month.half_days }));
    if (month.paid_leave_days > 0)
      parts.push(t('hisaab.counts.paidLeave', { count: month.paid_leave_days }));
    if (month.extra_days !== '0') parts.push(t('hisaab.counts.extra', { days: month.extra_days }));
    if (month.deduct_absences && month.unpaid_days !== '0') {
      parts.push(
        t('hisaab.counts.unpaid', { days: month.unpaid_days, leaves: month.paid_leaves_per_month }),
      );
    }
  }
  return <p className="text-sm text-fg-muted">{parts.join(' · ')}</p>;
}
