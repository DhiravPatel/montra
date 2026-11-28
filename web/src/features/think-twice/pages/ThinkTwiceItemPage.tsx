import { useParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { Skeleton } from '@/shared/components/Skeleton';
import { LoadingState } from '@/shared/components/states';
import { ownedItemPath, paths, thinkTwiceDecidePath, withQuery } from '@/shared/config/paths';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { useItem } from '../api';
import { BuddyCard } from '../components/BuddyCard';
import { ItemBadges } from '../components/ItemBadges';
import { BackLink, ItemLoadProblem } from '../components/ItemLoadProblem';
import { ItemOverviewCard } from '../components/ItemOverviewCard';
import { ManageCard } from '../components/ManageCard';
import { PriceHistoryCard } from '../components/PriceHistoryCard';
import { PurchaseCard } from '../components/PurchaseCard';
import { ReviewCard } from '../components/ReviewCard';
import { SkippedCard } from '../components/SkippedCard';
import { isOpen } from '../labels';

function DetailSkeleton() {
  const t = useT();
  return (
    <LoadingState label={t('thinkTwice.detail.loading')}>
      <div className="space-y-6" aria-hidden="true">
        <Skeleton className="h-9 w-1/2" />
        <Skeleton className="h-48 w-full" />
        <Skeleton className="h-40 w-full" />
      </div>
    </LoadingState>
  );
}

/** One item: price history, wait, buddy, and what can be done in its state. */
export function ThinkTwiceItemPage() {
  const t = useT();
  const formatMoney = useFormatMoney();
  const { itemId = '' } = useParams();
  // The title never carries the item's name (personal data).
  useDocumentTitle(t('thinkTwice.detail.documentTitle'));
  const query = useItem(itemId);

  if (query.isPending) {
    return (
      <>
        <BackLink />
        <DetailSkeleton />
      </>
    );
  }
  if (query.isError) {
    return (
      <>
        <BackLink />
        <PageHeader title={t('thinkTwice.detail.documentTitle')} />
        <ItemLoadProblem
          error={query.error}
          retrying={query.isFetching}
          onRetry={() => {
            void query.refetch();
          }}
        />
      </>
    );
  }

  const item = query.data;
  const open = isOpen(item.status);
  const bought = item.status === 'bought' || item.status === 'reviewed';
  return (
    <>
      <BackLink />
      <PageHeader
        title={item.name}
        description={[formatMoney(item.price), item.category_name].filter(Boolean).join(' · ')}
        actions={
          item.status === 'ready_to_decide' ? (
            <ButtonLink to={thinkTwiceDecidePath(item.id)}>
              <Icon name="flag" className="size-4" />
              {t('thinkTwice.manage.decide')}
            </ButtonLink>
          ) : bought ? (
            // Things I Own (spec §9): a bought item can become a tracked item.
            item.owned_item_id ? (
              <ButtonLink to={ownedItemPath(item.owned_item_id)} variant="secondary">
                <Icon name="package" className="size-4" />
                {t('thinkTwice.detail.viewOwned')}
              </ButtonLink>
            ) : (
              <ButtonLink
                to={withQuery(paths.thingsIOwnNew, { wishlist_item_id: item.id })}
                variant="secondary"
              >
                <Icon name="package" className="size-4" />
                {t('thinkTwice.detail.trackItem')}
              </ButtonLink>
            )
          ) : undefined
        }
      />
      <div className="mb-6">
        <ItemBadges item={item} />
      </div>
      {item.status === 'removed' ? (
        <Alert tone="info" className="mb-6">
          {t('thinkTwice.detail.removedNote')}
        </Alert>
      ) : null}
      {item.impulse ? (
        <Alert tone="warning" className="mb-6">
          {t('thinkTwice.detail.impulseNote')}
        </Alert>
      ) : null}
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <ItemOverviewCard item={item} />
          {item.status === 'skipped' ? <SkippedCard item={item} /> : null}
          {item.status === 'bought' ? <ReviewCard item={item} /> : null}
          {item.status === 'reviewed' ? <ReviewCard item={item} /> : null}
          {bought ? <PurchaseCard item={item} /> : null}
          <PriceHistoryCard item={item} />
        </div>
        <div className="space-y-6">
          {open ? <ManageCard item={item} /> : null}
          <BuddyCard item={item} />
        </div>
      </div>
    </>
  );
}
