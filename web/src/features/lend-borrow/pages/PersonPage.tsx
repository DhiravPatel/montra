import { useSearchParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { usePerson } from '../api';
import { NewMenu } from '../components/NewMenu';
import { usePersonName } from '../usePersonName';
import { IouRow, ItemRow } from '../components/Rows';
import { RecordQueryState } from '../components/States';
import { TotalsGrid } from '../components/Totals';
import type { PersonQuery } from '../types';

function BackLink() {
  const { t } = useI18n();
  return (
    <p className="mb-2">
      <TextLink to={paths.lendBorrow}>
        <Icon name="arrow-left" className="me-1 inline size-4" />
        {t('lendBorrow.backHome')}
      </TextLink>
    </p>
  );
}

/** Everything with one person (spec §2.5): money and things on one page, net per currency. */
export function PersonPage() {
  const { t } = useI18n();
  // The title never carries the person's name.
  useDocumentTitle(t('lendBorrow.person.documentTitle'));
  const name = usePersonName();
  const [searchParams] = useSearchParams();
  const userId = searchParams.get('user_id') ?? '';
  const typed = searchParams.get('name') ?? '';
  const query: PersonQuery = userId ? { userId } : typed ? { name: typed } : {};
  const person = usePerson(query);

  if (!userId && !typed) {
    return (
      <>
        <BackLink />
        <PageHeader title={t('lendBorrow.person.documentTitle')} />
        <EmptyState
          titleAs="h2"
          icon="user"
          title={t('lendBorrow.person.missing')}
          description={t('lendBorrow.person.missingBody')}
        />
      </>
    );
  }
  if (!person.isSuccess) {
    if (hasErrorCode(person.error, 'NOT_FOUND')) {
      return (
        <>
          <BackLink />
          <PageHeader title={t('lendBorrow.person.documentTitle')} />
          <EmptyState
            titleAs="h2"
            icon="user"
            title={t('lendBorrow.person.nothing')}
            description={t('lendBorrow.person.nothingBody')}
            action={<NewMenu person={query} />}
          />
        </>
      );
    }
    return (
      <>
        <BackLink />
        {person.isPending ? null : <PageHeader title={t('lendBorrow.person.documentTitle')} />}
        <RecordQueryState
          isPending={person.isPending}
          error={person.error}
          retrying={person.isFetching}
          onRetry={() => {
            void person.refetch();
          }}
          loadingLabel={t('lendBorrow.person.loading')}
          errorTitle={t('lendBorrow.person.error')}
        />
      </>
    );
  }
  const data = person.data;
  const shown = name(data.person);
  return (
    <>
      <BackLink />
      <PageHeader
        title={t('lendBorrow.person.title', { name: shown })}
        description={
          data.person.on_montra
            ? t('lendBorrow.person.onMontra')
            : t('lendBorrow.person.notOnMontra')
        }
        actions={
          data.person.deleted ? null : (
            <NewMenu
              person={
                data.person.user_id ? { userId: data.person.user_id } : { name: data.person.name }
              }
            />
          )
        }
      />
      <div className="space-y-6">
        <Card
          title={t('lendBorrow.person.net')}
          description={t('lendBorrow.recordedNotGuaranteed')}
        >
          {data.totals.length === 0 ? (
            <p className="text-fg-muted">{t('lendBorrow.summary.nothingOpen')}</p>
          ) : (
            <TotalsGrid totals={data.totals} />
          )}
        </Card>
        <Card title={t('lendBorrow.tab.money')}>
          {data.ious.length === 0 ? (
            <p className="text-fg-muted">{t('lendBorrow.person.noMoney')}</p>
          ) : (
            <ul className="divide-y divide-line">
              {data.ious.map((iou) => (
                <IouRow key={iou.id} iou={iou} />
              ))}
            </ul>
          )}
        </Card>
        <Card title={t('lendBorrow.tab.things')}>
          {data.items.length === 0 ? (
            <p className="text-fg-muted">{t('lendBorrow.person.noThings')}</p>
          ) : (
            <ul className="divide-y divide-line">
              {data.items.map((item) => (
                <ItemRow key={item.id} item={item} />
              ))}
            </ul>
          )}
        </Card>
      </div>
    </>
  );
}
