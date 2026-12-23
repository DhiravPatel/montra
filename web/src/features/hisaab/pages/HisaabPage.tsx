import { Link, useSearchParams } from 'react-router';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { minorToDecimal } from '@/shared/formatting/decimal';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useHisaabList } from '../api';
import { ItemRow } from '../components/ItemRow';
import type { HisaabItem, ListShow } from '../types';

const tabClasses =
  'inline-flex min-h-10 items-center rounded-full border-2 border-transparent px-4 text-sm font-medium text-fg-muted ' +
  'hover:bg-surface-muted hover:text-fg aria-[current=page]:border-accent aria-[current=page]:bg-accent-soft ' +
  'aria-[current=page]:font-bold aria-[current=page]:text-fg';

/** Per currency, what is still to pay this month (items you paid more are not netted against others). */
function stillToPay(items: readonly HisaabItem[]): Map<string, number> {
  const out = new Map<string, number>();
  for (const item of items) {
    const b = item.this_month.balance.amount_minor;
    if (b > 0) out.set(item.currency, (out.get(item.currency) ?? 0) + b);
  }
  return out;
}

/**
 * Household Help and Daily Hisaab (FEATURES §3.56): helpers with their
 * attendance and salary, and daily supplies with quantity × rate, each
 * with this month's balance and today's mark in one tap.
 */
export function HisaabPage() {
  const { t } = useI18n();
  useDocumentTitle(t('hisaab.title'));
  const [params] = useSearchParams();
  const show: ListShow = params.get('show') === 'archived' ? 'archived' : 'current';
  const list = useHisaabList(show);
  const currencies = useCurrencies();

  let content;
  if (list.isPending) {
    content = (
      <Card>
        <LoadingState label={t('hisaab.loading')} />
      </Card>
    );
  } else if (list.isError) {
    content = (
      <Card>
        <ErrorState
          titleAs="p"
          title={t('hisaab.error')}
          error={list.error}
          retrying={list.isFetching}
          onRetry={() => {
            void list.refetch();
          }}
        />
      </Card>
    );
  } else if (list.data.length === 0) {
    content = (
      <Card>
        {show === 'archived' ? (
          <EmptyState titleAs="p" icon="archive" title={t('hisaab.emptyArchived')} />
        ) : (
          <EmptyState
            titleAs="p"
            icon="users"
            title={t('hisaab.empty.title')}
            description={t('hisaab.empty.body')}
            action={
              <ButtonLink to={paths.hisaabNew}>
                <Icon name="plus" className="size-4" />
                {t('hisaab.add')}
              </ButtonLink>
            }
          />
        )}
      </Card>
    );
  } else {
    const helpers = list.data.filter((item) => item.kind === 'helper');
    const supplies = list.data.filter((item) => item.kind === 'supply');
    const toPay = stillToPay(list.data);
    content = (
      <div className="space-y-6">
        {show === 'current' && toPay.size > 0 ? (
          <Card>
            <p className="text-sm text-fg-muted">{t('hisaab.list.stillToPay')}</p>
            <ul className="mt-1 flex flex-wrap gap-x-6 gap-y-1">
              {[...toPay.entries()].map(([currency, minor]) => (
                <li key={currency} className="text-2xl font-bold text-fg">
                  <MoneyText
                    money={{
                      amount: minorToDecimal(minor, exponentFor(currencies.data, currency)),
                      currency,
                    }}
                  />
                </li>
              ))}
            </ul>
          </Card>
        ) : null}
        {helpers.length > 0 ? (
          <Card title={t('hisaab.list.helpers')}>
            <ul className="divide-y divide-line">
              {helpers.map((item) => (
                <ItemRow key={item.id} item={item} />
              ))}
            </ul>
          </Card>
        ) : null}
        {supplies.length > 0 ? (
          <Card title={t('hisaab.list.supplies')}>
            <ul className="divide-y divide-line">
              {supplies.map((item) => (
                <ItemRow key={item.id} item={item} />
              ))}
            </ul>
          </Card>
        ) : null}
      </div>
    );
  }

  return (
    <>
      <PageHeader
        title={t('hisaab.title')}
        description={t('hisaab.description')}
        actions={
          <ButtonLink to={paths.hisaabNew}>
            <Icon name="plus" className="size-4" />
            {t('hisaab.add')}
          </ButtonLink>
        }
      />
      <nav aria-label={t('hisaab.sections')} className="mb-6">
        <ul className="flex gap-1.5">
          {(
            [
              ['current', paths.hisaab, 'hisaab.showCurrent'],
              ['archived', `${paths.hisaab}?show=archived`, 'hisaab.showArchived'],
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
      {content}
      <p className="mt-4 text-sm text-fg-muted">{t('hisaab.privacyNote')}</p>
    </>
  );
}
