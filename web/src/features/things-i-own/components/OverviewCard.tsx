import { Card } from '@/shared/components/Card';
import { Fact, Facts } from '@/shared/components/Facts';
import { MoneyText } from '@/shared/components/MoneyText';
import { TextLink } from '@/shared/components/TextLink';
import {
  ownedItemPath,
  receiptPath,
  thinkTwiceItemPath,
  transactionPath,
} from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { sourceLabel, statusLook } from '../labels';
import type { OwnedItemDetail } from '../types';
import { Estimated } from './Estimated';

/** What it is, where it came from, where it is kept and what it is worth. */
export function OverviewCard({ item }: { item: OwnedItemDetail }) {
  const { t, formatLocale } = useI18n();
  const date = (value: string) => formatLocalDate(value, formatLocale);
  return (
    <Card title={t('thingsIOwn.detail.overview')}>
      <Facts>
        <Fact label={t('thingsIOwn.detail.price')}>
          <MoneyText money={item.price} />
        </Fact>
        <Fact label={t('thingsIOwn.detail.purchasedOn')}>{date(item.purchased_on)}</Fact>
        {item.seller_name ? (
          <Fact label={t('thingsIOwn.detail.seller')}>{item.seller_name}</Fact>
        ) : null}
        {item.model ? <Fact label={t('thingsIOwn.detail.model')}>{item.model}</Fact> : null}
        {item.serial_number ? (
          <Fact label={t('thingsIOwn.detail.serial')}>
            <span className="break-all">{item.serial_number}</span>
          </Fact>
        ) : null}
        {item.room ? <Fact label={t('thingsIOwn.detail.room')}>{item.room}</Fact> : null}
        {item.category_name ? (
          <Fact label={t('thingsIOwn.detail.category')}>{item.category_name}</Fact>
        ) : null}
        <Fact label={t('thingsIOwn.detail.source')}>
          {t(sourceLabel[item.source])}
          {item.transaction_id ? (
            <span className="block">
              <TextLink to={transactionPath(item.transaction_id)}>
                {t('thingsIOwn.detail.openPurchase')}
              </TextLink>
            </span>
          ) : null}
          {item.receipt_id ? (
            <span className="block">
              <TextLink to={receiptPath(item.receipt_id)}>
                {t('thingsIOwn.detail.openReceipt')}
              </TextLink>
            </span>
          ) : null}
          {item.wishlist_item_id ? (
            <span className="block">
              <TextLink to={thinkTwiceItemPath(item.wishlist_item_id)}>
                {t('thingsIOwn.detail.openWishlist')}
              </TextLink>
            </span>
          ) : null}
        </Fact>
        <Fact label={t('thingsIOwn.detail.value')}>
          <span className="flex flex-wrap items-center gap-2">
            <MoneyText money={item.value.amount} />
            {item.value.estimated ? <Estimated /> : null}
          </span>
          <span className="block text-sm text-fg-muted">
            {item.value.basis === 'current' && item.value.as_of
              ? t('thingsIOwn.detail.valueCurrent', { date: date(item.value.as_of) })
              : item.value.basis === 'depreciated'
                ? t('thingsIOwn.detail.valueDepreciated', {
                    count: item.depreciation_years ?? 0,
                  })
                : t('thingsIOwn.detail.valuePurchase')}
          </span>
        </Fact>
        {item.parent ? (
          <Fact label={t('thingsIOwn.detail.accessoryOf')}>
            <TextLink to={ownedItemPath(item.parent.id)}>{item.parent.name}</TextLink>
          </Fact>
        ) : null}
        {/* This item's own accessories are listed (and linked) on the Accessories card. */}
        {item.replaced_item ? (
          <Fact label={t('thingsIOwn.detail.replaces')}>
            <TextLink to={ownedItemPath(item.replaced_item.id)}>{item.replaced_item.name}</TextLink>
          </Fact>
        ) : null}
        {item.replacement_item ? (
          <Fact label={t('thingsIOwn.detail.replacedBy')}>
            <TextLink to={ownedItemPath(item.replacement_item.id)}>
              {item.replacement_item.name}
            </TextLink>{' '}
            ({t(statusLook[item.replacement_item.status].label)})
          </Fact>
        ) : null}
        {item.notes ? (
          <Fact label={t('thingsIOwn.detail.notes')}>
            <span className="whitespace-pre-line break-words">{item.notes}</span>
          </Fact>
        ) : null}
      </Facts>
    </Card>
  );
}
