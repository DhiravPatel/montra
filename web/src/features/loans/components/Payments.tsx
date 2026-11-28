import { type ReactNode, useId, useRef, useState } from 'react';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { TextField } from '@/shared/components/TextField';
import { EmptyState, LoadingState } from '@/shared/components/states';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { isZeroDecimal, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDebouncedValue } from '@/shared/hooks/useDebouncedValue';
import { useI18n } from '@/shared/i18n/I18nContext';
import { loansApi, useLoanSuggestions, useLoanTransactions } from '../api';
import { candidateReasonLabel } from '../labels';
import type { LoanCandidate, LoanDetail, LoanInstallment, LoanLink, LoanLinkInput } from '../types';
import { useLoanAction } from '../useLoanAction';
import { canLink } from '../rules';
import { InstallmentStatusChip } from './ScheduleTable';
import { QueryState } from './States';

/**
 * Links payments to installments. One Idempotency-Key per link intent, so
 * retrying the same link replays it instead of linking twice.
 */
function useLinkAction(loan: LoanDetail, onDone?: () => void) {
  const keys = useRef(new Map<string, string>());
  return useLoanAction(
    loan.id,
    (links: LoanLinkInput[]) => {
      const intent = links
        .map((link) => `${link.installment_number}:${link.transaction_id}:${link.amount ?? ''}`)
        .join('|');
      let key = keys.current.get(intent);
      if (!key) {
        key = newIdempotencyKey();
        keys.current.set(intent, key);
      }
      return loansApi.link(loan.id, loan.version, links, key);
    },
    'loans.match.done',
    () => {
      keys.current.clear();
      onDone?.();
    },
  );
}

function CandidateLine({ candidate }: { candidate: LoanCandidate }) {
  const { t, formatLocale } = useI18n();
  const label = candidate.merchant_name ?? candidate.description;
  return (
    <div className="min-w-0 space-y-1 text-sm">
      <p className="flex flex-wrap items-center gap-x-2 text-fg">
        <MoneyText money={candidate.amount} className="font-semibold" />
        <span>{formatLocalDate(candidate.local_date, formatLocale)}</span>
        <span className="text-fg-muted">{candidate.account_name}</span>
      </p>
      {label ? <p className="truncate text-fg-muted">{label}</p> : null}
      <p className="text-fg-muted">
        {t('loans.match.why', {
          reasons: candidate.reasons.map((reason) => t(candidateReasonLabel[reason])).join(', '),
        })}{' '}
        {t('loans.match.offBy', {
          days: candidate.days_off,
          percent: (candidate.amount_off_bp / 100).toFixed(2),
        })}
      </p>
    </div>
  );
}

/**
 * "Match past EMIs" (WAVE3 §1.5 A.5, B): transactions that look like each
 * unpaid installment (same account or payee, within ±1 % and ±5 days),
 * closest first, each with why it is suggested. Nothing links until the
 * person confirms "This is EMI #n".
 */
export function MatchPanel({ loan }: { loan: LoanDetail }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const suggestions = useLoanSuggestions(loan.id, canLink(loan));
  const action = useLinkAction(loan);
  if (!canLink(loan)) return null;
  let content;
  if (suggestions.isPending || suggestions.isError) {
    content = (
      <QueryState
        isPending={suggestions.isPending}
        error={suggestions.error}
        retrying={suggestions.isFetching}
        onRetry={() => {
          void suggestions.refetch();
        }}
        loadingLabel={t('loans.match.loading')}
        errorTitle={t('loans.match.error')}
        titleAs="h3"
      />
    );
  } else {
    const withCandidates = suggestions.data.suggestions.filter(
      (item) => item.candidates.length > 0,
    );
    content = (
      <div className="space-y-4">
        <p className="text-sm text-fg-muted">{t('loans.match.rule')}</p>
        {action.error ? <FormAlert message={action.error} /> : null}
        {withCandidates.length === 0 ? (
          <p className="text-sm text-fg">
            {loan.unlinked_past > 0
              ? t('loans.match.noneFound', { count: loan.unlinked_past })
              : t('loans.match.nothing')}
          </p>
        ) : (
          <ul className="space-y-4">
            {withCandidates.map((suggestion) => (
              <li
                key={suggestion.installment_number}
                className="space-y-3 rounded-lg bg-surface-muted p-4"
              >
                <p className="flex flex-wrap items-center gap-2 text-sm font-medium text-fg">
                  {t('loans.match.installment', {
                    number: suggestion.installment_number,
                    date: formatLocalDate(suggestion.due_on, formatLocale),
                  })}
                  <MoneyText money={suggestion.remaining} />
                  <InstallmentStatusChip status={suggestion.status} />
                </p>
                <ul className="space-y-3">
                  {suggestion.candidates.map((candidate) => (
                    <li
                      key={candidate.transaction_id}
                      className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between"
                    >
                      <CandidateLine candidate={candidate} />
                      <Button
                        size="sm"
                        loading={action.pending}
                        aria-label={t('loans.match.confirmLabel', {
                          number: suggestion.installment_number,
                          amount: formatMoney(candidate.amount),
                          date: formatLocalDate(candidate.local_date, formatLocale),
                        })}
                        onClick={() => {
                          action.run([
                            {
                              installment_number: suggestion.installment_number,
                              transaction_id: candidate.transaction_id,
                              source: 'suggestion',
                            },
                          ]);
                        }}
                      >
                        {t('loans.match.confirm', { number: suggestion.installment_number })}
                      </Button>
                    </li>
                  ))}
                </ul>
              </li>
            ))}
          </ul>
        )}
        <p className="text-sm text-fg-muted">{t('loans.match.noBalanceChange')}</p>
      </div>
    );
  }
  return (
    <Card title={t('loans.match.title')} description={t('loans.match.description')}>
      {content}
    </Card>
  );
}

/** Linked payments of one installment, with unlink and "Link payment". */
export function PaymentsCell({
  loan,
  row,
  onLink,
}: {
  loan: LoanDetail;
  row: LoanInstallment;
  onLink: (row: LoanInstallment) => void;
}) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const [unlinking, setUnlinking] = useState<LoanLink | null>(null);
  const unlink = useLoanAction(
    loan.id,
    (link: LoanLink) => loansApi.unlink(loan.id, link.id, loan.version),
    'loans.link.unlinked',
    () => {
      setUnlinking(null);
    },
  );
  const open = canLink(loan);
  const payable =
    open && row.status !== 'paid' && row.status !== 'skipped' && !row.paid_before_tracking;
  return (
    <div className="min-w-48 space-y-2 text-sm">
      {!isZeroDecimal(row.paid_amount.amount) ? (
        <p className="text-fg">
          {t('loans.link.paid')} <MoneyText money={row.paid_amount} className="font-medium" />
        </p>
      ) : null}
      {row.links.length > 0 ? (
        <ul className="space-y-1">
          {row.links.map((link) => (
            <li key={link.id} className="flex flex-wrap items-center gap-2">
              <span className={link.counts ? 'text-fg' : 'text-fg-muted line-through'}>
                <MoneyText money={link.amount} /> · {formatLocalDate(link.local_date, formatLocale)}
              </span>
              {!link.counts ? (
                <span className="text-xs text-danger">{t('loans.link.voided')}</span>
              ) : null}
              {open ? (
                <Button
                  size="sm"
                  variant="ghost"
                  aria-label={t('loans.link.unlinkLabel', {
                    number: row.number,
                    amount: formatMoney(link.amount),
                  })}
                  onClick={() => {
                    setUnlinking(link);
                  }}
                >
                  {t('loans.link.unlink')}
                </Button>
              ) : null}
            </li>
          ))}
        </ul>
      ) : null}
      {payable ? (
        <Button
          size="sm"
          variant="secondary"
          aria-label={t('loans.link.linkLabel', { number: row.number })}
          onClick={() => {
            onLink(row);
          }}
        >
          {t('loans.link.link')}
        </Button>
      ) : null}
      <ConfirmDialog
        open={unlinking !== null}
        onOpenChange={(next) => {
          if (!next) {
            setUnlinking(null);
            unlink.clearError();
          }
        }}
        title={t('loans.link.unlinkTitle', { number: row.number })}
        description={t('loans.link.unlinkBody')}
        confirmLabel={t('loans.link.unlink')}
        pending={unlink.pending}
        error={unlink.error}
        onConfirm={() => {
          if (unlinking) unlink.run(unlinking);
        }}
      />
    </div>
  );
}

/**
 * Link a payment to one installment: Montra's suggestions first, then any
 * posted transaction in the loan's currency. Partial payments are allowed;
 * a link never changes a balance.
 */
export function LinkPaymentDialog({
  loan,
  row,
  onClose,
}: {
  loan: LoanDetail;
  row: LoanInstallment | null;
  onClose: () => void;
}) {
  const { t } = useI18n();
  return (
    <Dialog
      open={row !== null}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      title={row ? t('loans.link.title', { number: row.number }) : ''}
      description={t('loans.link.description')}
      size="lg"
    >
      {row ? <LinkPaymentForm loan={loan} row={row} onClose={onClose} /> : null}
    </Dialog>
  );
}

function LinkPaymentForm({
  loan,
  row,
  onClose,
}: {
  loan: LoanDetail;
  row: LoanInstallment;
  onClose: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const suggestions = useLoanSuggestions(loan.id);
  const [query, setQuery] = useState('');
  const debounced = useDebouncedValue(query.trim(), 300);
  const transactions = useLoanTransactions(loan.currency, debounced, true);
  const [chosen, setChosen] = useState('');
  const [amount, setAmount] = useState('');
  const [amountError, setAmountError] = useState<string | undefined>();
  const action = useLinkAction(loan, onClose);
  const groupName = useId();
  const exponent = exponentFor(currencies.data, loan.currency);

  const suggested =
    suggestions.data?.suggestions.find((item) => item.installment_number === row.number)
      ?.candidates ?? [];
  const suggestedIds = new Set(suggested.map((item) => item.transaction_id));
  const others = (transactions.data ?? []).filter(
    (item) =>
      !suggestedIds.has(item.id) && item.type !== 'adjustment' && item.type !== 'opening_balance',
  );

  const submit = () => {
    if (!chosen) return;
    let parsed: string | null = null;
    if (amount.trim() !== '') {
      const result = normalizeDecimalInput(amount, formatLocale, { exponent });
      if (!result.ok) {
        setAmountError(decimalIssueMessage(result.issue, t, loan.currency, exponent));
        return;
      }
      parsed = result.value;
    }
    setAmountError(undefined);
    action.run([
      {
        installment_number: row.number,
        transaction_id: chosen,
        source: suggestedIds.has(chosen) ? 'suggestion' : 'manual',
        ...(parsed ? { amount: parsed } : {}),
      },
    ]);
  };

  const option = (id: string, body: ReactNode) => (
    <li key={id}>
      <label className="flex cursor-pointer items-start gap-3 rounded-lg border border-line-strong p-3 has-[:checked]:border-accent has-[:checked]:bg-accent-soft">
        <input
          type="radio"
          name={groupName}
          value={id}
          checked={chosen === id}
          onChange={() => {
            setChosen(id);
          }}
          className="mt-1 size-4"
        />
        {body}
      </label>
    </li>
  );

  return (
    <div className="space-y-4">
      <FormAlert message={action.error} />
      <p className="flex flex-wrap items-center gap-2 text-sm text-fg">
        {t('loans.link.due', { date: formatLocalDate(row.due_on, formatLocale) })}
        <MoneyText money={row.installment} className="font-medium" />
        <InstallmentStatusChip status={row.status} />
      </p>
      {suggested.length > 0 ? (
        <fieldset className="space-y-2">
          <legend className="text-sm font-semibold text-fg">{t('loans.link.suggested')}</legend>
          <ul className="space-y-2">
            {suggested.map((candidate) =>
              option(candidate.transaction_id, <CandidateLine candidate={candidate} />),
            )}
          </ul>
        </fieldset>
      ) : null}
      <fieldset className="space-y-2">
        <legend className="text-sm font-semibold text-fg">{t('loans.link.pick')}</legend>
        <TextField
          label={t('loans.link.search')}
          type="search"
          value={query}
          onChange={(event) => {
            setQuery(event.target.value);
          }}
        />
        {transactions.isPending ? (
          <LoadingState label={t('loans.link.loading')} />
        ) : transactions.isError ? (
          <Alert tone="danger">{t('loans.link.loadError')}</Alert>
        ) : others.length === 0 ? (
          <EmptyState titleAs="p" title={t('loans.link.noTransactions')} />
        ) : (
          <ul className="max-h-72 space-y-2 overflow-y-auto">
            {others.map((item) =>
              option(
                item.id,
                <span className="min-w-0 space-y-1 text-sm">
                  <span className="flex flex-wrap gap-x-2 text-fg">
                    <MoneyText money={item.amount} className="font-semibold" />
                    <span>{formatLocalDate(item.local_date, formatLocale)}</span>
                    <span className="text-fg-muted">{item.account_name}</span>
                  </span>
                  {(item.merchant?.name ?? item.description) ? (
                    <span className="block truncate text-fg-muted">
                      {item.merchant?.name ?? item.description}
                    </span>
                  ) : null}
                </span>,
              ),
            )}
          </ul>
        )}
      </fieldset>
      <MoneyField
        label={t('loans.link.amount')}
        help={t('loans.link.amountHelp')}
        currency={loan.currency}
        optional
        value={amount}
        error={amountError}
        onChange={(event) => {
          setAmount(event.target.value);
        }}
      />
      <p className="text-sm text-fg-muted">{t('loans.match.noBalanceChange')}</p>
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button variant="secondary" disabled={action.pending} onClick={onClose}>
          {t('common.cancel')}
        </Button>
        <Button disabled={!chosen} loading={action.pending} onClick={submit}>
          {t('loans.link.submit')}
        </Button>
      </div>
    </div>
  );
}
