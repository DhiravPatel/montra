import { useParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { Skeleton } from '@/shared/components/Skeleton';
import { LoadingState } from '@/shared/components/states';
import { ownedItemClaimPath, ownedItemEditPath } from '@/shared/config/paths';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { useOwnedItem } from '../api';
import { AccessoriesCard } from '../components/AccessoriesCard';
import { CheckItNowCard } from '../components/CheckItNowCard';
import { ClaimPacksCard } from '../components/ClaimPacks';
import { ClaimsCard } from '../components/ClaimsCard';
import { CostCard } from '../components/CostCard';
import { CostPerUseCard } from '../components/CostPerUseCard';
import { CoverageCard } from '../components/CoverageCard';
import { DocumentsCard } from '../components/DocumentsCard';
import { ItemBadges } from '../components/ItemBadges';
import { BackLink, ItemLoadProblem } from '../components/ItemLoadProblem';
import { ItemPhoto } from '../components/ItemPhoto';
import { DisposalCard, ManageCard } from '../components/ManageCard';
import { OverviewCard } from '../components/OverviewCard';
import { RegretCheckCard } from '../components/RegretCheckCard';
import { SchedulesCard } from '../components/SchedulesCard';
import { ServicesCard } from '../components/ServicesCard';
import { TimelineCard } from '../components/TimelineCard';
import { UsageCard } from '../components/UsageCard';
import { usageOf } from '../formValues';
import { isEnded } from '../labels';

function DetailSkeleton() {
  const t = useT();
  return (
    <LoadingState label={t('thingsIOwn.detail.loading')}>
      <div className="space-y-6" aria-hidden="true">
        <Skeleton className="h-9 w-1/2" />
        <Skeleton className="h-48 w-full" />
        <Skeleton className="h-40 w-full" />
      </div>
    </LoadingState>
  );
}

/**
 * One item (spec §5.6): coverage badges, Check it now, cost of ownership
 * per currency, cost per use, timeline, coverages, files, schedules,
 * services, usage, claims, claim packs, Lend & Borrow, the Think Twice
 * regret check and its end of life. The deep link /things-i-own/items/{id}
 * is what reminders open.
 */
export function OwnedItemPage() {
  const t = useT();
  const formatMoney = useFormatMoney();
  const { itemId = '' } = useParams();
  // The title never carries the item's name (personal data).
  useDocumentTitle(t('thingsIOwn.detail.documentTitle'));
  const query = useOwnedItem(itemId);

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
        <PageHeader title={t('thingsIOwn.detail.documentTitle')} />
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
  const ended = isEnded(item.status);
  const editable = !ended;
  const usage = usageOf(item);
  const coverPhoto = item.photo_file_id;
  return (
    <>
      <BackLink />
      <div className="mb-2 flex flex-wrap items-start gap-4">
        {coverPhoto ? (
          <ItemPhoto fileId={coverPhoto} name={item.name} variant="preview" className="size-20" />
        ) : null}
        <div className="min-w-0 flex-1">
          <PageHeader
            title={item.name}
            description={[formatMoney(item.price), item.model, item.room]
              .filter(Boolean)
              .join(' · ')}
            actions={
              editable ? (
                <>
                  <ButtonLink to={ownedItemEditPath(item.id)} variant="secondary">
                    <Icon name="pencil" className="size-4" />
                    {t('common.edit')}
                  </ButtonLink>
                  <ButtonLink to={ownedItemClaimPath(item.id)}>
                    <Icon name="file-text" className="size-4" />
                    {t('thingsIOwn.manage.claim')}
                  </ButtonLink>
                </>
              ) : undefined
            }
          />
        </div>
      </div>
      <div className="mb-6">
        <ItemBadges item={item} />
      </div>
      <div className="mb-6 space-y-4 empty:hidden">
        {item.warnings.includes('linked_transaction_voided') ? (
          <Alert tone="warning" title={t('thingsIOwn.detail.voidedTitle')}>
            {t('thingsIOwn.detail.voidedBody')}
          </Alert>
        ) : null}
        {ended ? (
          <Alert tone="info" title={t('thingsIOwn.detail.endedTitle')}>
            {t('thingsIOwn.detail.endedBody')}
          </Alert>
        ) : null}
        {item.status === 'lent' ? (
          <Alert tone="info">{t('thingsIOwn.loan.changesThere')}</Alert>
        ) : null}
        {item.check_it_now && !ended ? <CheckItNowCard check={item.check_it_now} /> : null}
      </div>
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <CostCard totals={item.cost_of_ownership} />
          <CostPerUseCard itemId={item.id} perUse={item.cost_per_use} editable={editable} />
          <UsageCard item={item} method={usage?.method} unit={usage?.unit} editable={editable} />
          <ServicesCard item={item} unit={usage?.unit} editable={editable} />
          <SchedulesCard item={item} unit={usage?.unit} editable={editable} />
          <ClaimsCard item={item} editable={editable} />
          <ClaimPacksCard
            itemId={item.id}
            packs={item.claim_packs}
            action={
              editable ? (
                <ButtonLink to={ownedItemClaimPath(item.id)} size="sm" variant="secondary">
                  {t('thingsIOwn.pack.create')}
                </ButtonLink>
              ) : undefined
            }
          />
          <TimelineCard entries={item.timeline} />
        </div>
        <div className="space-y-6">
          <ManageCard item={item} />
          <DisposalCard item={item} />
          {item.wishlist ? <RegretCheckCard link={item.wishlist} /> : null}
          <OverviewCard item={item} />
          <AccessoriesCard item={item} editable={editable} />
          <CoverageCard item={item} editable={editable} />
          <DocumentsCard item={item} editable={editable} />
        </div>
      </div>
    </>
  );
}
