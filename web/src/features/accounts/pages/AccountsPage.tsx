import { useState } from 'react';
import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { accountPath, kittyPath, paths } from '@/shared/config/paths';
import {
  ACCOUNT_TYPES,
  accountIcon,
  accountTypeGroupLabel,
  isAccountType,
} from '@/shared/finance/labels';
import { useAccounts } from '@/shared/finance/reference';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import type { Account, AccountType } from '@/shared/finance/types';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { useAccountTotals, useHeldForOthers } from '../api';
import { AccountBalance } from '../components/AccountBalance';
import { AccountsSubNav } from '../components/AccountsSubNav';
import { AccountStatusBadges } from '../components/AccountStatusBadges';
import { HelpGuideLink } from '@/shared/help/HelpGuideLink';

function groupAccounts(accounts: readonly Account[]): { type: AccountType; accounts: Account[] }[] {
  const sorted = [...accounts].sort(
    (a, b) => a.display_order - b.display_order || a.name.localeCompare(b.name),
  );
  return ACCOUNT_TYPES.map((type) => ({
    type,
    accounts: sorted.filter((account) =>
      isAccountType(account.account_type) ? account.account_type === type : type === 'custom',
    ),
  })).filter((group) => group.accounts.length > 0);
}

type HeldLine = NonNullable<ReturnType<typeof useHeldForOthers>['data']>[number];

/** "Held for others: ₹X across 2 kitties" (kitty money in your hands; never your income). */
function HeldForOthers({ line }: { line: HeldLine }) {
  const t = useT();
  const formatMoney = useFormatMoney();
  return (
    <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-fg">
      <Icon name="wallet" className="size-4 shrink-0 text-fg-muted" />
      <span>
        {t('accounts.held.line', {
          amount: formatMoney(line.held_for_others),
          count: line.kitties.length,
        })}
      </span>
      {line.kitties.map((kitty) => (
        <Link
          key={kitty.kitty_id}
          to={kittyPath(kitty.group_id, kitty.kitty_id)}
          className="text-accent underline underline-offset-4"
        >
          {kitty.name}
        </Link>
      ))}
    </p>
  );
}

function AccountRow({ account, held }: { account: Account; held?: HeldLine | undefined }) {
  const t = useT();
  const details = [
    account.institution_label,
    account.masked_number ? `•••• ${account.masked_number}` : null,
    account.currency,
  ].filter(Boolean);
  return (
    <li className="flex flex-wrap items-center gap-3 py-3.5 first:pt-0 last:pb-0">
      <span className="inline-flex size-10 shrink-0 items-center justify-center rounded-full bg-accent-soft text-accent">
        <Icon name={accountIcon(account)} />
      </span>
      {/* With large text on a phone the details move under the icon, and the
          balance under the details, instead of overflowing. */}
      <div className="flex min-w-[min(12rem,100%)] flex-1 flex-wrap items-center gap-x-3 gap-y-1">
        <div className="min-w-[min(7rem,100%)] flex-1 space-y-1">
          <Link
            to={accountPath(account.id)}
            className="font-semibold text-fg underline-offset-4 hover:underline"
          >
            {account.name}
          </Link>
          <p className="text-sm text-fg-muted">{details.join(' · ')}</p>
          <AccountStatusBadges account={account} />
          {held ? <HeldForOthers line={held} /> : null}
        </div>
        <div className="ms-auto">
          <AccountBalance account={account} />
        </div>
      </div>
      <span className="sr-only">{t('accounts.list.trackedNote')}</span>
    </li>
  );
}

function AccountsSkeleton() {
  return (
    <ul className="space-y-4" aria-hidden="true">
      {[0, 1, 2].map((key) => (
        <li key={key} className="flex items-center gap-3">
          <Skeleton className="size-10 rounded-full" />
          <div className="flex-1 space-y-2">
            <Skeleton className="h-4 w-1/3" />
            <Skeleton className="h-3 w-1/2" />
          </div>
          <Skeleton className="h-5 w-24" />
        </li>
      ))}
    </ul>
  );
}

function TotalsCard() {
  const t = useT();
  const totals = useAccountTotals();
  const rows = totals.data?.totals ?? [];
  if (rows.length === 0) return null;
  return (
    <Card title={t('accounts.totals.title')} description={t('accounts.totals.description')}>
      <ul className={cx('grid gap-4', rows.length > 1 && 'lg:grid-cols-2')}>
        {rows.map((total) => (
          <li key={total.currency} className="hero-surface rounded-2xl p-5 sm:p-7">
            <p className="text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
              {t('accounts.totals.currency', { currency: total.currency })}
            </p>
            <dl className="mt-3 flex flex-wrap gap-x-10 gap-y-4 text-sm">
              <div className="min-w-0 basis-full border-b border-line pb-5">
                <dt className="font-medium text-fg-muted">{t('accounts.totals.netWorth')}</dt>
                <dd className="mt-1">
                  <MoneyText
                    money={total.net_worth}
                    className="block text-4xl font-extrabold tracking-tight text-fg sm:text-5xl"
                  />
                </dd>
              </div>
              <div className="min-w-0">
                <dt className="text-fg-muted">{t('accounts.totals.assets')}</dt>
                <dd className="mt-0.5 text-lg font-bold text-fg">
                  <MoneyText money={total.assets} />
                </dd>
              </div>
              <div className="min-w-0">
                <dt className="text-fg-muted">{t('accounts.totals.liabilities')}</dt>
                <dd className="mt-0.5 text-lg font-bold text-fg">
                  <MoneyText money={total.liabilities} />
                </dd>
              </div>
              <div className="min-w-0">
                <dt className="text-fg-muted">{t('accounts.totals.count')}</dt>
                <dd className="mt-0.5 text-lg font-bold text-fg tabular-nums">
                  {total.account_count}
                </dd>
              </div>
            </dl>
          </li>
        ))}
      </ul>
    </Card>
  );
}

/** Accounts grouped by type with ledger balances (spec §4.3, §20B.4). */
export function AccountsPage() {
  const t = useT();
  useDocumentTitle(t('accounts.title'));
  const [showArchived, setShowArchived] = useState(false);
  const accounts = useAccounts(showArchived);
  const held = useHeldForOthers();
  const heldByAccount = new Map(
    (held.data ?? []).filter((line) => line.account_id).map((line) => [line.account_id, line]),
  );
  const heldNowhere = (held.data ?? []).filter((line) => !line.account_id);

  let content;
  if (accounts.isPending) {
    content = (
      <LoadingState label={t('accounts.list.loading')}>
        <AccountsSkeleton />
      </LoadingState>
    );
  } else if (accounts.isError) {
    content = hasErrorCode(accounts.error, 'FORBIDDEN') ? (
      <PermissionDenied />
    ) : (
      <ErrorState
        title={t('accounts.list.error')}
        error={accounts.error}
        retrying={accounts.isFetching}
        onRetry={() => {
          void accounts.refetch();
        }}
      />
    );
  } else if (accounts.data.length === 0) {
    content = (
      <EmptyState
        icon="wallet"
        title={showArchived ? t('accounts.list.emptyArchived') : t('accounts.list.empty.title')}
        description={t('accounts.list.empty.body')}
        action={
          <ButtonLink to={paths.accountNew}>
            <Icon name="plus" className="size-4" />
            {t('accounts.add')}
          </ButtonLink>
        }
      />
    );
  } else {
    content = (
      <div className="space-y-8">
        {groupAccounts(accounts.data).map((group) => (
          <section key={group.type} aria-labelledby={`accounts-group-${group.type}`}>
            <h3
              id={`accounts-group-${group.type}`}
              className="mb-3 text-xs font-bold tracking-[0.08em] text-fg-muted uppercase"
            >
              {t(accountTypeGroupLabel[group.type])}
            </h3>
            <ul className="divide-y divide-line">
              {group.accounts.map((account) => (
                <AccountRow
                  key={account.id}
                  account={account}
                  held={heldByAccount.get(account.id)}
                />
              ))}
            </ul>
          </section>
        ))}
      </div>
    );
  }

  return (
    <>
      <PageHeader
        help={<HelpGuideLink guide="balances" />}
        title={t('accounts.title')}
        description={t('accounts.description')}
        actions={
          <>
            <ButtonLink to={paths.accountNew}>
              <Icon name="plus" className="size-4" />
              {t('accounts.add')}
            </ButtonLink>
            <ButtonLink to={paths.transferNew} variant="secondary">
              <Icon name="arrow-left-right" className="size-4" />
              {t('transfers.add')}
            </ButtonLink>
          </>
        }
      />
      <AccountsSubNav />
      <div className="space-y-6">
        <TotalsCard />
        {heldNowhere.length > 0 ? (
          <Card title={t('accounts.held.title')} description={t('accounts.held.description')}>
            <ul className="space-y-2">
              {heldNowhere.map((line) => (
                <li key={line.currency}>
                  <HeldForOthers line={line} />
                </li>
              ))}
            </ul>
          </Card>
        ) : null}
        <Card
          title={t('accounts.list.title')}
          description={t('accounts.list.description')}
          actions={
            <label className="inline-flex min-h-9 cursor-pointer items-center gap-2 text-sm text-fg">
              <input
                type="checkbox"
                checked={showArchived}
                onChange={(event) => {
                  setShowArchived(event.target.checked);
                }}
                className="size-4 accent-accent"
              />
              {t('accounts.list.showArchived')}
            </label>
          }
        >
          {content}
        </Card>
      </div>
    </>
  );
}
