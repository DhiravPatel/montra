import { Link } from 'react-router';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { hisaabItemPath } from '@/shared/config/paths';
import { useI18n } from '@/shared/i18n/I18nContext';
import { balanceLook, roleIcon, roleLabel } from '../labels';
import type { HisaabItem } from '../types';
import { QuickMark } from './QuickMark';

/** One helper or supply in the list: this month's balance and today's mark. */
export function ItemRow({ item }: { item: HisaabItem }) {
  const { t } = useI18n();
  const month = item.this_month;
  const look = balanceLook[month.balance_state];
  return (
    <li className="py-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 items-start gap-3">
          <span className="mt-0.5 grid size-9 shrink-0 place-items-center rounded-full bg-surface-muted text-fg-muted">
            <Icon name={roleIcon(item.kind, item.role)} className="size-4" />
          </span>
          <div className="min-w-0">
            <Link
              to={hisaabItemPath(item.id)}
              className="font-semibold text-fg underline-offset-2 hover:underline"
            >
              {item.label}
            </Link>
            <p className="text-sm text-fg-muted">{t(roleLabel[item.role])}</p>
          </div>
        </div>
        <div className="text-end">
          <p className="text-sm text-fg-muted">{t('hisaab.list.thisMonth')}</p>
          <p className="font-semibold text-fg">
            <MoneyText money={month.balance} />
          </p>
          <StatusBadge tone={look.tone}>{t(look.label)}</StatusBadge>
        </div>
      </div>
      <QuickMark item={item} />
    </li>
  );
}
