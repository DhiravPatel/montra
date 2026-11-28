import { Link } from 'react-router';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { TextLink } from '@/shared/components/TextLink';
import { thinkTwiceDecidePath, thinkTwiceItemPath } from '@/shared/config/paths';
import { formatDate, parseTimestamp } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { WishlistItem } from '../types';
import { Countdown } from './Countdown';
import { ItemBadges } from './ItemBadges';
import { ItemPhoto } from './ItemPhoto';
import { PriceChange } from './PriceChange';

/** One item in the list: what, how much, how the price moved and what happens next. */
export function ItemCard({ item }: { item: WishlistItem }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const formatMoney = useFormatMoney();
  const decided = parseTimestamp(item.decided_at);
  const bought = parseTimestamp(item.bought_at);
  return (
    <article className="flex h-full gap-4 rounded-2xl border border-line bg-surface p-5 shadow-card">
      <ItemPhoto fileId={item.photo_file_id} name={item.name} className="size-16" />
      <div className="min-w-0 flex-1 space-y-2">
        <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
          <h3 className="min-w-0 font-semibold break-words text-fg">
            <Link to={thinkTwiceItemPath(item.id)} className="underline-offset-4 hover:underline">
              {item.name}
            </Link>
          </h3>
          <MoneyText money={item.price} className="font-semibold text-fg" />
        </div>
        {item.category_name ? <p className="text-sm text-fg-muted">{item.category_name}</p> : null}
        <PriceChange change={item.price_change} />
        <ItemBadges item={item} />
        {item.status === 'waiting' ? <Countdown endsAt={item.wait_ends_at} /> : null}
        {item.status === 'ready_to_decide' ? (
          <ButtonLink to={thinkTwiceDecidePath(item.id)} size="sm">
            {t('thinkTwice.card.decide')}
          </ButtonLink>
        ) : null}
        {item.status === 'skipped' && item.kept ? (
          <p className="text-sm text-fg">
            {t('thinkTwice.card.kept', { amount: formatMoney(item.kept) })}
            {decided
              ? ` · ${t('thinkTwice.card.decidedOn', { date: formatDate(decided, formatLocale, user.timezone) })}`
              : ''}
          </p>
        ) : null}
        {(item.status === 'bought' || item.status === 'reviewed') && bought ? (
          <p className="text-sm text-fg-muted">
            {t('thinkTwice.card.boughtOn', {
              date: formatDate(bought, formatLocale, user.timezone),
            })}
            {item.linked_transaction_id ? ` · ${t('thinkTwice.card.linked')}` : ''}
          </p>
        ) : null}
        {item.possible_purchases > 0 && !item.linked_transaction_id ? (
          // The matching job found expenses that may be this purchase: the item page lists them.
          <p className="text-sm">
            <TextLink to={thinkTwiceItemPath(item.id)}>
              <Icon name="search" className="me-1 inline size-4" />
              {t('thinkTwice.card.possiblePurchase', { count: item.possible_purchases })}
            </TextLink>
          </p>
        ) : null}
      </div>
    </article>
  );
}
