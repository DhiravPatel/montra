import { Link } from 'react-router';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { iouPath, itemLoanPath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import {
  acknowledgementKey,
  conditionLabel,
  iouStatusLook,
  itemStatusLook,
  waitingLabel,
} from '../labels';
import type { Iou, ItemLoan } from '../types';
import { usePersonName } from '../usePersonName';

const rowClasses = 'flex gap-4 py-4 first:pt-0 last:pb-0';
const chipClasses =
  'inline-flex size-10 shrink-0 items-center justify-center rounded-full bg-surface-muted text-fg-muted';

/** "Overdue" chip: shown to both people, with no penalties and no public labels. */
export function OverdueChip() {
  const { t } = useI18n();
  return (
    <StatusBadge tone="warning" icon="clock">
      {t('lendBorrow.overdue')}
    </StatusBadge>
  );
}

/** One money IOU: the person, what remains, the promise date and what waits for you. */
export function IouRow({ iou }: { iou: Iou }) {
  const { t, formatLocale } = useI18n();
  const name = usePersonName();
  const look = iouStatusLook[iou.status];
  const waiting = iou.waiting_for_me
    .map((code) => waitingLabel(code))
    .filter((key) => key !== null);
  return (
    <li className={rowClasses}>
      <span className={chipClasses}>
        <Icon name="banknote" className="size-5" />
      </span>
      <div className="flex min-w-0 flex-1 flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0 space-y-1">
          <Link
            to={iouPath(iou.id)}
            className="font-semibold break-words text-fg underline-offset-4 hover:underline"
          >
            {name(iou.person)}
          </Link>
          <p className="text-sm text-fg-muted">
            {iou.my_role === 'lender' ? t('lendBorrow.row.lent') : t('lendBorrow.row.borrowed')}
            {' · '}
            {iou.visibility === 'private' ? t('lendBorrow.private') : t('lendBorrow.shared')}
            {iou.promise_date
              ? ` · ${t('lendBorrow.row.promise', { date: formatLocalDate(iou.promise_date, formatLocale) })}`
              : ''}
          </p>
          <div className="flex flex-wrap gap-2">
            {iou.status !== 'open' ? (
              <StatusBadge tone={look.tone} icon={look.icon}>
                {t(look.label)}
              </StatusBadge>
            ) : null}
            {iou.overdue ? <OverdueChip /> : null}
            {waiting.map((key) => (
              <StatusBadge key={key} tone="info" icon="bell">
                {t('lendBorrow.waiting.label', { action: t(key) })}
              </StatusBadge>
            ))}
          </div>
        </div>
        <div className="shrink-0 text-start sm:text-end">
          <p className="text-sm text-fg-muted">
            {iou.my_role === 'lender' ? t('lendBorrow.row.owesYou') : t('lendBorrow.row.youOwe')}
          </p>
          <MoneyText money={iou.remaining} className="text-lg font-bold text-fg" />
        </div>
      </div>
    </li>
  );
}

/** One thing lent or borrowed: the item, the person, the due-back date and its state. */
export function ItemRow({ item }: { item: ItemLoan }) {
  const { t, formatLocale } = useI18n();
  const name = usePersonName();
  const look = itemStatusLook[item.status];
  const person = name(item.person);
  return (
    <li className={rowClasses}>
      <div className="flex min-w-0 gap-4">
        <span className={chipClasses}>
          <Icon name="shopping-bag" className="size-5" />
        </span>
        <div className="min-w-0 space-y-1">
          <Link
            to={itemLoanPath(item.id)}
            className="font-semibold break-words text-fg underline-offset-4 hover:underline"
          >
            {item.item_name}
          </Link>
          <p className="text-sm text-fg-muted">
            {item.my_role === 'lender'
              ? t('lendBorrow.item.lentTo', { name: person })
              : t('lendBorrow.item.borrowedFrom', { name: person })}
            {' · '}
            {t(conditionLabel[item.condition_lent])}
            {item.due_back_on
              ? ` · ${t('lendBorrow.item.dueBack', { date: formatLocalDate(item.due_back_on, formatLocale) })}`
              : ''}
          </p>
          <div className="flex flex-wrap gap-2">
            {item.status !== 'lent' ? (
              <StatusBadge tone={look.tone} icon={look.icon}>
                {t(look.label)}
              </StatusBadge>
            ) : null}
            {item.overdue ? <OverdueChip /> : null}
            {item.actions.acknowledge ? (
              <StatusBadge tone="info" icon="bell">
                {t('lendBorrow.waiting.label', {
                  action:
                    item.my_role === 'lender'
                      ? t('lendBorrow.waiting.acknowledgeLent')
                      : t('lendBorrow.waiting.acknowledge'),
                })}
              </StatusBadge>
            ) : item.acknowledgement === 'pending' && item.status === 'lent' ? (
              <StatusBadge tone="neutral" icon="clock">
                {t(acknowledgementKey(item))}
              </StatusBadge>
            ) : null}
          </div>
        </div>
      </div>
    </li>
  );
}
