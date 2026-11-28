import { Link } from 'react-router';
import { MoneyText } from '@/shared/components/MoneyText';
import { ownedItemPath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { OwnedItem } from '../types';
import { ItemBadges } from './ItemBadges';
import { ItemPhoto } from './ItemPhoto';

/** One item in the list: what, what it cost, where it is and what covers it. */
export function ItemCard({ item }: { item: OwnedItem }) {
  const { t, formatLocale } = useI18n();
  const details = [item.model, item.room, item.category_name].filter(Boolean).join(' · ');
  return (
    <article className="flex h-full gap-4 rounded-2xl border border-line bg-surface p-5 shadow-card">
      <ItemPhoto fileId={item.photo_file_id} name={item.name} className="size-16" />
      <div className="min-w-0 flex-1 space-y-2">
        <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
          <h3 className="min-w-0 font-semibold break-words text-fg">
            <Link to={ownedItemPath(item.id)} className="underline-offset-4 hover:underline">
              {item.name}
            </Link>
          </h3>
          <MoneyText money={item.price} className="font-semibold text-fg" />
        </div>
        {details ? <p className="text-sm break-words text-fg-muted">{details}</p> : null}
        <ItemBadges item={item} />
        <p className="text-sm text-fg-muted">
          {t('thingsIOwn.card.bought', { date: formatLocalDate(item.purchased_on, formatLocale) })}
          {item.return_closes_on && item.badges.includes('returnable')
            ? ` · ${t('thingsIOwn.card.returnBy', { date: formatLocalDate(item.return_closes_on, formatLocale) })}`
            : ''}
          {item.coverage_ends_on
            ? ` · ${t('thingsIOwn.card.coverUntil', { date: formatLocalDate(item.coverage_ends_on, formatLocale) })}`
            : ''}
          {item.next_service_due_on
            ? ` · ${t('thingsIOwn.card.serviceOn', { date: formatLocalDate(item.next_service_due_on, formatLocale) })}`
            : ''}
        </p>
      </div>
    </article>
  );
}
