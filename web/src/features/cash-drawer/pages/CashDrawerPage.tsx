import { useState } from 'react';
import { useParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { TextLink } from '@/shared/components/TextLink';
import { accountCashCountPath, accountPath } from '@/shared/config/paths';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useDrawer } from '../api';
import { AtmDialog, type AtmMode } from '../components/AtmDialog';
import { DrawerQueryState } from '../components/DrawerStates';
import { EnvelopeBoardCard } from '../components/EnvelopeBoardCard';
import { EnvelopeTransactionsCard } from '../components/EnvelopeTransactionsCard';
import { HistoryCard } from '../components/HistoryCard';
import { LeakCard } from '../components/LeakCard';
import { ReminderCard } from '../components/ReminderCard';

/**
 * A cash account's drawer (§7): count the cash, ATM and deposit shortcuts,
 * envelopes, count history, reminders and the cash-leak trend.
 */
export function CashDrawerPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('cashDrawer.documentTitle'));
  const { accountId = '' } = useParams();
  const drawer = useDrawer(accountId);
  const [atm, setAtm] = useState<AtmMode | null>(null);
  // After an ATM withdrawal the envelope board offers to fill the envelopes.
  const [fillPrompt, setFillPrompt] = useState(false);

  if (!drawer.isSuccess) {
    return (
      <DrawerQueryState
        accountId={accountId}
        isPending={drawer.isPending}
        error={drawer.error}
        retrying={drawer.isFetching}
        onRetry={() => {
          void drawer.refetch();
        }}
      />
    );
  }
  const d = drawer.data;
  const active = d.status === 'active';
  const last = parseTimestamp(d.last_counted_at);
  return (
    <>
      <p className="mb-2">
        <TextLink to={accountPath(d.account_id)}>
          <Icon name="arrow-left" className="me-1 inline size-4" />
          {t('cashDrawer.back', { name: d.account_name })}
        </TextLink>
      </p>
      <PageHeader
        title={t('cashDrawer.title', { name: d.account_name })}
        description={t('cashDrawer.description')}
        actions={
          active ? (
            <ButtonLink to={accountCashCountPath(d.account_id)} className="min-h-12">
              <Icon name="banknote" className="size-4" />
              {t('cashDrawer.countCash')}
            </ButtonLink>
          ) : null
        }
      />
      {!active ? (
        <Alert tone="warning" title={t('cashDrawer.inactive')} className="mb-6">
          {t('cashDrawer.inactiveBody')}
        </Alert>
      ) : null}
      <div className="space-y-6">
        <Card title={t('cashDrawer.summary.title')}>
          <dl className="hero-surface flex flex-wrap gap-x-10 gap-y-4 rounded-2xl p-5 text-sm sm:p-7">
            <div className="min-w-0 basis-full border-b border-line pb-5">
              <dt className="font-medium text-fg-muted">{t('cashDrawer.summary.balance')}</dt>
              <dd className="mt-1 text-4xl font-extrabold tracking-tight text-fg sm:text-5xl">
                <MoneyText money={d.balance} emphasis="signed" />
              </dd>
            </div>
            <div className="min-w-0">
              <dt className="text-fg-muted">{t('cashDrawer.summary.lastCounted')}</dt>
              <dd className="mt-0.5 text-lg font-bold text-fg">
                {last ? formatDateTime(last, formatLocale) : t('cashDrawer.summary.never')}
              </dd>
            </div>
            {d.last_count && d.last_count.status !== 'matched' ? (
              <div className="min-w-0">
                <dt className="text-fg-muted">{t('cashDrawer.summary.lastDifference')}</dt>
                <dd className="mt-0.5 text-lg font-bold text-fg">
                  <MoneyText money={d.last_count.difference} emphasis="signed" /> ·{' '}
                  {t(`cashDrawer.status.${d.last_count.status}`)}
                </dd>
              </div>
            ) : null}
          </dl>
          {active ? (
            <div className="mt-5 flex flex-wrap gap-2">
              <Button
                variant="secondary"
                className="min-h-12"
                onClick={() => {
                  setAtm('withdraw');
                }}
              >
                <Icon name="landmark" className="size-4" />
                {t('cashDrawer.atm.withdrawAction')}
              </Button>
              <Button
                variant="secondary"
                className="min-h-12"
                onClick={() => {
                  setAtm('deposit');
                }}
              >
                <Icon name="arrow-up" className="size-4" />
                {t('cashDrawer.atm.depositAction')}
              </Button>
            </div>
          ) : null}
        </Card>
        <EnvelopeBoardCard
          accountId={d.account_id}
          active={active}
          fillPrompt={fillPrompt}
          onFillPromptClose={() => {
            setFillPrompt(false);
          }}
        />
        <EnvelopeTransactionsCard accountId={d.account_id} active={active} />
        <HistoryCard accountId={d.account_id} />
        <LeakCard accountId={d.account_id} title={t('cashDrawer.leak.title')} />
        <ReminderCard drawer={d} />
      </div>
      <AtmDialog
        drawer={d}
        mode={atm ?? 'withdraw'}
        open={atm !== null}
        onOpenChange={(open) => {
          if (!open) setAtm(null);
        }}
        onSaved={(mode) => {
          setFillPrompt(mode === 'withdraw');
        }}
      />
    </>
  );
}
