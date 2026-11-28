import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths, transactionPath } from '@/shared/config/paths';
import { financeKeys } from '@/shared/finance/keys';
import type { TransferPairLeg, TransferPairSuggestion } from '@/shared/finance/types';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { transactionsApi, useTransferSuggestions } from '../api';
import { ConvertConfirmDialog } from '../components/ConvertConfirmDialog';
import { conversionErrorMessage, formatConfidence, pairReasons } from '../transferConversion';

const pairKey = (pair: TransferPairSuggestion) =>
  `${pair.from.transaction_id}:${pair.to.transaction_id}`;

/**
 * Explainable expense + income pairs that look like transfers between the
 * user's own accounts (spec §20B.11): why each matched, convert after an
 * explicit confirmation, or dismiss for good.
 */
export function TransferSuggestionsPage() {
  const { t } = useI18n();
  useDocumentTitle(t('transactions.suggestions.documentTitle'));
  const format = useFormatMoney();
  const toast = useToast();
  const queryClient = useQueryClient();
  const query = useTransferSuggestions();
  const [converting, setConverting] = useState<TransferPairSuggestion | null>(null);
  const [dismissing, setDismissing] = useState<TransferPairSuggestion | null>(null);
  const [dismissError, setDismissError] = useState<string | null>(null);
  const dismiss = useMutation({
    mutationFn: (pair: TransferPairSuggestion) =>
      transactionsApi.dismissTransferPair({
        from_transaction_id: pair.from.transaction_id,
        to_transaction_id: pair.to.transaction_id,
      }),
  });

  const label = (pair: TransferPairSuggestion) => ({
    amount: format(pair.amount),
    from: pair.from.account_name,
    to: pair.to.account_name,
  });

  const runDismiss = () => {
    if (!dismissing || dismiss.isPending) return;
    setDismissError(null);
    dismiss.mutate(dismissing, {
      onSuccess: () => {
        toast.show({ tone: 'success', title: t('transactions.suggestions.dismissed') });
        setDismissing(null);
        void queryClient.invalidateQueries({ queryKey: financeKeys.transferSuggestions('') });
      },
      onError: (error) => {
        setDismissError(conversionErrorMessage(error, t));
      },
    });
  };

  let content;
  if (query.isPending) {
    content = <LoadingState label={t('transactions.suggestions.loading')} />;
  } else if (query.isError) {
    content = (
      <ErrorState
        titleAs="h2"
        title={t('transactions.suggestions.error')}
        error={query.error}
        retrying={query.isFetching}
        onRetry={() => {
          void query.refetch();
        }}
      />
    );
  } else {
    const pairs = query.data.pages.flatMap((page) => page.items);
    content =
      pairs.length === 0 ? (
        <EmptyState
          titleAs="h2"
          icon="arrow-left-right"
          title={t('transactions.suggestions.emptyTitle')}
          description={t('transactions.suggestions.emptyBody')}
        />
      ) : (
        <>
          <ul className="space-y-4" aria-label={t('transactions.suggestions.listLabel')}>
            {pairs.map((pair) => (
              <li key={pairKey(pair)}>
                <SuggestionCard
                  pair={pair}
                  onConvert={() => {
                    setConverting(pair);
                  }}
                  onDismiss={() => {
                    setDismissError(null);
                    setDismissing(pair);
                  }}
                  labels={label(pair)}
                />
              </li>
            ))}
          </ul>
          {query.hasNextPage ? (
            <div className="mt-6 flex justify-center">
              <Button
                variant="secondary"
                loading={query.isFetchingNextPage}
                onClick={() => {
                  void query.fetchNextPage();
                }}
              >
                {t('transactions.suggestions.loadMore')}
              </Button>
            </div>
          ) : null}
        </>
      );
  }

  return (
    <>
      <p className="mb-2">
        <TextLink to={paths.transactions}>
          <Icon name="arrow-left" className="me-1 inline size-4" />
          {t('transactions.backToList')}
        </TextLink>
      </p>
      <PageHeader
        title={t('transactions.suggestions.title')}
        description={t('transactions.suggestions.description')}
      />
      {content}
      <ConvertConfirmDialog
        pair={converting}
        origin="suggestion"
        onClose={() => {
          setConverting(null);
        }}
      />
      <ConfirmDialog
        open={dismissing !== null}
        onOpenChange={(open) => {
          if (!open) setDismissing(null);
        }}
        tone="primary"
        title={t('transactions.suggestions.dismissTitle')}
        description={t('transactions.suggestions.dismissBody')}
        confirmLabel={t('transactions.suggestions.dismissConfirm')}
        onConfirm={runDismiss}
        pending={dismiss.isPending}
        error={dismissError}
      />
    </>
  );
}

function SuggestionCard({
  pair,
  labels,
  onConvert,
  onDismiss,
}: {
  pair: TransferPairSuggestion;
  labels: { amount: string; from: string; to: string };
  onConvert: () => void;
  onDismiss: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const reasons = pairReasons(pair.reason_codes, pair.reasons, t);
  return (
    <Card title={t('transactions.suggestions.pairLabel', labels)}>
      <div className="mb-4 flex flex-wrap items-center gap-2">
        <StatusBadge tone="info" icon="git-merge">
          {t('transactions.convert.confidence', {
            percent: formatConfidence(pair.confidence, formatLocale),
          })}
        </StatusBadge>
        <span className="text-sm text-fg-muted">
          {pair.days_apart === 0
            ? t('transactions.convert.sameDay')
            : t('transactions.convert.daysApart', { count: pair.days_apart })}
        </span>
      </div>
      <dl className="grid gap-3 sm:grid-cols-2">
        <Leg label={t('transactions.convert.moneyOut')} leg={pair.from} locale={formatLocale} />
        <Leg label={t('transactions.convert.moneyIn')} leg={pair.to} locale={formatLocale} />
      </dl>
      <h3 className="mt-4 text-sm font-bold text-fg">{t('transactions.convert.reasons')}</h3>
      <ul className="mt-1 list-disc space-y-1 ps-5 text-sm text-fg-muted">
        {reasons.map((reason) => (
          <li key={reason}>{reason}</li>
        ))}
      </ul>
      <div className="mt-4 flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button
          variant="secondary"
          aria-label={t('transactions.suggestions.dismissAria', labels)}
          onClick={onDismiss}
        >
          <Icon name="x-circle" className="size-4" />
          {t('transactions.suggestions.dismiss')}
        </Button>
        <Button aria-label={t('transactions.suggestions.convertAria', labels)} onClick={onConvert}>
          <Icon name="arrow-left-right" className="size-4" />
          {t('transactions.suggestions.convert')}
        </Button>
      </div>
    </Card>
  );
}

function Leg({ label, leg, locale }: { label: string; leg: TransferPairLeg; locale: string }) {
  const { t } = useI18n();
  return (
    <div className="rounded-lg bg-surface-muted p-4">
      <dt className="text-sm font-medium text-fg-muted">{label}</dt>
      <dd className="mt-1 font-semibold text-fg">
        <TextLink to={transactionPath(leg.transaction_id)}>{leg.account_name}</TextLink>
        {' · '}
        <MoneyText money={leg.amount} />
        <span className="block text-sm font-normal text-fg-muted">
          {formatLocalDate(leg.local_date, locale, 'medium')}
          {' · '}
          {leg.description ?? leg.merchant_name ?? t('transactions.suggestions.noDescription')}
        </span>
      </dd>
    </div>
  );
}
