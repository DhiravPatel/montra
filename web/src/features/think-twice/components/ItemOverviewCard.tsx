import { Card } from '@/shared/components/Card';
import { Fact, Facts } from '@/shared/components/Facts';
import { MoneyText } from '@/shared/components/MoneyText';
import { ExternalLink } from '@/shared/components/TextLink';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { formatDate, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import type { WishlistItem, WishlistWaitSource } from '../types';
import { formatDecideAt, formatWaitHours } from '../wait';
import { Countdown } from './Countdown';
import { ItemPhoto } from './ItemPhoto';
import { WaitBasis } from './WaitPreview';

const waitSourceLabel: Readonly<Record<WishlistWaitSource, MessageKey>> = {
  rule: 'thinkTwice.waitSource.rule',
  longer_than_rule: 'thinkTwice.waitSource.longer_than_rule',
  shorter_than_rule: 'thinkTwice.waitSource.shorter_than_rule',
  chosen_no_rate: 'thinkTwice.waitSource.chosen_no_rate',
};

/** The item's facts: price, wait (with why), why I want it, shop and link. */
export function ItemOverviewCard({ item }: { item: WishlistItem }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const added = parseTimestamp(item.added_at);
  const ends = parseTimestamp(item.wait_ends_at);
  const decided = parseTimestamp(item.decided_at);
  const open = item.status === 'waiting' || item.status === 'ready_to_decide';
  const date = (value: Date) => formatDate(value, formatLocale, user.timezone);

  return (
    <Card title={t('thinkTwice.detail.overview')}>
      <div className="flex flex-col gap-5 sm:flex-row">
        {item.photo_file_id ? (
          <ItemPhoto
            fileId={item.photo_file_id}
            name={item.name}
            variant="preview"
            className="size-40 self-start"
          />
        ) : null}
        <Facts className="min-w-0 flex-1">
          <Fact label={t('thinkTwice.detail.priceNow')}>
            <MoneyText money={item.price} className="font-semibold" />
          </Fact>
          <Fact label={t('thinkTwice.detail.priceAdded')}>
            <MoneyText money={item.added_price} />
            {added ? (
              <span className="text-sm text-fg-muted">
                {' · '}
                {t('thinkTwice.detail.addedOn', { date: date(added) })}
              </span>
            ) : null}
          </Fact>
          <Fact label={t('thinkTwice.detail.wait')}>
            <p>
              {formatWaitHours(t, item.wait.hours)} · {t(waitSourceLabel[item.wait.source])}
            </p>
            {open && ends ? (
              <>
                <p className="text-sm text-fg-muted">
                  {t('thinkTwice.detail.decideAt', {
                    date: formatDecideAt(ends, formatLocale, user.timezone),
                  })}
                </p>
                <Countdown endsAt={item.wait_ends_at} />
              </>
            ) : null}
            <div className="mt-2">
              <WaitBasis
                basis={item.wait.basis}
                itemCurrency={item.price.currency}
                categoryName={item.category_name}
              />
            </div>
          </Fact>
          {item.reason ? (
            <Fact label={t('thinkTwice.detail.reason')}>
              <p className="whitespace-pre-line">{item.reason}</p>
            </Fact>
          ) : null}
          {item.category_name ? (
            <Fact label={t('thinkTwice.detail.category')}>{item.category_name}</Fact>
          ) : null}
          {item.merchant_name ? (
            <Fact label={t('thinkTwice.detail.merchant')}>{item.merchant_name}</Fact>
          ) : null}
          {item.link_url ? (
            <Fact label={t('thinkTwice.detail.link')}>
              <ExternalLink href={item.link_url} newTab className="break-all">
                {item.link_url}
              </ExternalLink>
              <p className="mt-1 text-sm text-fg-muted">{t('thinkTwice.detail.linkNote')}</p>
            </Fact>
          ) : null}
          {item.decision_price && decided ? (
            <Fact label={t('thinkTwice.detail.decision')}>
              <MoneyText money={item.decision_price} />
              <span className="text-sm text-fg-muted">
                {' · '}
                {t('thinkTwice.detail.decidedOn', { date: date(decided) })}
              </span>
            </Fact>
          ) : null}
          {item.regret_due_on && item.status === 'bought' ? (
            <Fact label={t('thinkTwice.detail.regretDue')}>
              {formatLocalDate(item.regret_due_on, formatLocale)}
            </Fact>
          ) : null}
        </Facts>
      </div>
    </Card>
  );
}
