import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { invalidateFinance } from '@/shared/finance/keys';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { automationApi, useSuggestions } from '../api';
import { AutomationSubNav } from '../components/AutomationSubNav';
import { TransactionLine } from '../components/PreviewResult';
import { automationErrorMessage, isStaleError } from '../errors';
import { automationKeys } from '../keys';
import type { AutomationSuggestion } from '../types';

function SuggestionCard({
  suggestion: s,
  busy,
  onConfirm,
  onDismiss,
}: {
  suggestion: AutomationSuggestion;
  busy: boolean;
  onConfirm: () => void;
  onDismiss: () => void;
}) {
  const { t } = useI18n();
  const group = s.group_name ?? t('automation.suggestions.groupGone');
  return (
    <li className="space-y-3 rounded-lg bg-surface-muted p-4 sm:p-5">
      <h3 className="text-base font-bold tracking-tight text-fg">
        {t('automation.suggestions.itemTitle', { group })}
      </h3>
      <TransactionLine transaction={s.transaction} />
      <ul className="space-y-0.5 text-sm text-fg">
        <li>{t('automation.suggestions.split', { count: s.member_count })}</li>
        {s.converted ? (
          <li>
            {t('automation.suggestions.converted', {
              currency: s.group_currency ?? '',
            })}
          </li>
        ) : null}
        {s.rule_name ? (
          <li className="text-fg-muted">
            {t('automation.suggestions.byRule', { name: s.rule_name })}
          </li>
        ) : null}
      </ul>
      <div className="flex flex-wrap gap-3">
        <Button
          disabled={busy || !s.group_name}
          aria-label={t('automation.suggestions.confirmLabel', { group })}
          onClick={onConfirm}
        >
          {t('automation.suggestions.confirm')}
        </Button>
        <Button
          variant="secondary"
          disabled={busy}
          aria-label={t('automation.suggestions.dismissLabel', { group })}
          onClick={onDismiss}
        >
          {t('automation.suggestions.dismiss')}
        </Button>
      </div>
    </li>
  );
}

/**
 * The suggestions inbox (/automation/suggestions): proposals a rule made to
 * add a transaction to a group. Nothing is shared until the person
 * confirms one, and the confirmation says exactly what will be shared.
 */
export function AutomationSuggestionsPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('automation.suggestions.title'));
  const formatMoney = useFormatMoney();
  const toast = useToast();
  const queryClient = useQueryClient();
  const suggestions = useSuggestions('pending');
  const [confirming, setConfirming] = useState<AutomationSuggestion | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: automationKeys.suggestions('pending') });
  const onError = (error: unknown) => {
    // A decided proposal and a changed one both reload the list.
    setNotice(
      hasErrorCode(error, 'VERSION_CONFLICT')
        ? t('automation.errors.suggestionChanged')
        : isStaleError(error)
          ? t('automation.errors.suggestionNotPending')
          : automationErrorMessage(error, t),
    );
    void refresh();
  };

  const confirm = useMutation({
    mutationFn: (s: AutomationSuggestion) => automationApi.confirmSuggestion(s.id, s.version),
    onSuccess: async (s) => {
      setConfirming(null);
      toast.show({
        tone: 'success',
        title: t('automation.suggestions.confirmed', {
          group: s.group_name ?? t('automation.suggestions.groupGone'),
        }),
      });
      await invalidateFinance(queryClient);
    },
    onError: (error) => {
      setConfirming(null);
      onError(error);
    },
  });
  const dismiss = useMutation({
    mutationFn: (s: AutomationSuggestion) => automationApi.dismissSuggestion(s.id, s.version),
    onSuccess: async () => {
      toast.show({ tone: 'success', title: t('automation.suggestions.dismissed') });
      await refresh();
    },
    onError,
  });

  let content;
  if (suggestions.isPending) {
    content = <LoadingState label={t('automation.suggestions.loading')} />;
  } else if (suggestions.isError) {
    content = (
      <ErrorState
        titleAs="h2"
        title={t('automation.suggestions.error')}
        error={suggestions.error}
        retrying={suggestions.isFetching}
        onRetry={() => {
          void suggestions.refetch();
        }}
      />
    );
  } else if (suggestions.data.length === 0) {
    content = (
      <EmptyState
        titleAs="h2"
        icon="inbox"
        title={t('automation.suggestions.empty')}
        description={t('automation.suggestions.emptyBody')}
      />
    );
  } else {
    content = (
      <Card
        title={t('automation.suggestions.heading', { count: suggestions.data.length })}
        description={t('automation.suggestions.headingHelp')}
      >
        <ul className="space-y-3">
          {suggestions.data.map((s) => (
            <SuggestionCard
              key={s.id}
              suggestion={s}
              busy={
                (dismiss.isPending && dismiss.variables.id === s.id) ||
                (confirm.isPending && confirm.variables.id === s.id)
              }
              onConfirm={() => {
                setNotice(null);
                confirm.reset();
                setConfirming(s);
              }}
              onDismiss={() => {
                setNotice(null);
                dismiss.mutate(s);
              }}
            />
          ))}
        </ul>
      </Card>
    );
  }

  const c = confirming;
  return (
    <>
      <PageHeader
        title={t('automation.suggestions.title')}
        description={t('automation.suggestions.description')}
      />
      <AutomationSubNav />
      <div className="space-y-6">
        {notice ? (
          <Alert tone="warning" live="assertive">
            {notice}
          </Alert>
        ) : null}
        {content}
      </div>
      <ConfirmDialog
        open={c !== null}
        onOpenChange={(open) => {
          if (!open) setConfirming(null);
        }}
        tone="primary"
        title={t('automation.suggestions.confirmTitle', {
          group: c?.group_name ?? t('automation.suggestions.groupGone'),
        })}
        description={
          c
            ? t('automation.suggestions.confirmBody', {
                description: c.transaction.description || t('automation.preview.noDescription'),
                amount: formatMoney(c.transaction.amount),
                date: formatLocalDate(c.transaction.local_date, formatLocale),
                group: c.group_name ?? t('automation.suggestions.groupGone'),
                count: c.member_count,
              }) + (c.converted ? ` ${t('automation.suggestions.confirmConverted')}` : '')
            : ''
        }
        confirmLabel={t('automation.suggestions.confirmAction')}
        pending={confirm.isPending}
        error={confirm.isError ? automationErrorMessage(confirm.error, t) : null}
        onConfirm={() => {
          if (c) confirm.mutate(c);
        }}
      />
    </>
  );
}
