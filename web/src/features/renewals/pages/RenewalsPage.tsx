import { Link, useSearchParams } from 'react-router';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useRenewals } from '../api';
import { DocumentRow } from '../components/DocumentRow';
import type { ListShow } from '../types';

const tabClasses =
  'inline-flex min-h-10 items-center rounded-full border-2 border-transparent px-4 text-sm font-medium text-fg-muted ' +
  'hover:bg-surface-muted hover:text-fg aria-[current=page]:border-accent aria-[current=page]:bg-accent-soft ' +
  'aria-[current=page]:font-bold aria-[current=page]:text-fg';

/**
 * Renewals and Documents (FEATURES §3.55): passports, licences, PUC,
 * registrations, rent agreements and memberships by expiry date, soonest
 * first, with reminders before each one expires.
 */
export function RenewalsPage() {
  const { t } = useI18n();
  useDocumentTitle(t('renewals.title'));
  const [params] = useSearchParams();
  const show: ListShow = params.get('show') === 'archived' ? 'archived' : 'current';
  const list = useRenewals(show);

  let content;
  if (list.isPending) {
    content = <LoadingState label={t('renewals.loading')} />;
  } else if (list.isError) {
    content = (
      <ErrorState
        titleAs="p"
        title={t('renewals.error')}
        error={list.error}
        retrying={list.isFetching}
        onRetry={() => {
          void list.refetch();
        }}
      />
    );
  } else if (list.data.length === 0) {
    content =
      show === 'archived' ? (
        <EmptyState titleAs="p" icon="archive" title={t('renewals.emptyArchived')} />
      ) : (
        <EmptyState
          titleAs="p"
          icon="calendar"
          title={t('renewals.empty.title')}
          description={t('renewals.empty.body')}
          action={
            <ButtonLink to={paths.renewalsNew}>
              <Icon name="plus" className="size-4" />
              {t('renewals.add')}
            </ButtonLink>
          }
        />
      );
  } else {
    const dueSoon = list.data.filter((d) => d.state === 'due_soon' || d.state === 'expired').length;
    content = (
      <>
        {show === 'current' && dueSoon > 0 ? (
          <p className="mb-3 text-sm font-medium text-fg">
            {t('renewals.needAttention', { count: dueSoon })}
          </p>
        ) : null}
        <ul className="divide-y divide-line">
          {list.data.map((document) => (
            <DocumentRow key={document.id} document={document} />
          ))}
        </ul>
      </>
    );
  }

  return (
    <>
      <PageHeader
        title={t('renewals.title')}
        description={t('renewals.description')}
        actions={
          <ButtonLink to={paths.renewalsNew}>
            <Icon name="plus" className="size-4" />
            {t('renewals.add')}
          </ButtonLink>
        }
      />
      <nav aria-label={t('renewals.sections')} className="mb-6">
        <ul className="flex gap-1.5">
          {(
            [
              ['current', paths.renewals, 'renewals.showCurrent'],
              ['archived', `${paths.renewals}?show=archived`, 'renewals.showArchived'],
            ] as const
          ).map(([value, to, label]) => (
            <li key={value}>
              <Link
                to={to}
                aria-current={show === value ? 'page' : undefined}
                className={tabClasses}
              >
                {t(label)}
              </Link>
            </li>
          ))}
        </ul>
      </nav>
      <Card>{content}</Card>
      <p className="mt-4 text-sm text-fg-muted">{t('renewals.privacyNote')}</p>
    </>
  );
}
