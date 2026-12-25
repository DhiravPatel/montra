import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type SyntheticEvent, useState } from 'react';
import { hasErrorCode, isApiError } from '@/shared/api/errors';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { IconButton } from '@/shared/components/IconButton';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { categoryFitsType } from '@/shared/finance/categories';
import { domainRuleMessage, fieldIssueMessage } from '@/shared/finance/domainErrors';
import { invalidateFinance } from '@/shared/finance/keys';
import { categoryOptions } from '@/shared/finance/options';
import { useCategories } from '@/shared/finance/reference';
import type { Transaction } from '@/shared/finance/types';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { isZeroDecimal, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { describeError } from '@/shared/i18n/describeError';
import { useI18n } from '@/shared/i18n/I18nContext';
import { transactionsApi } from '../api';
import {
  MAX_SPLIT_LINES,
  MIN_SPLIT_LINES,
  type SplitDraftLine,
  draftLine,
  initialSplitLines,
  splitRemaining,
  toSplitInput,
} from '../split';

interface SplitDialogProps {
  transaction: Transaction;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

/**
 * Divides one expense or income across categories (a supermarket bill into
 * groceries, clothes and medicine). The lines must add up to the amount
 * exactly; what is left to assign is shown as you type.
 */
export function SplitDialog({ transaction, open, onOpenChange }: SplitDialogProps) {
  const { t } = useI18n();
  const [pending, setPending] = useState(false);
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={
        transaction.is_split ? t('transactions.split.editTitle') : t('transactions.split.title')
      }
      description={t('transactions.split.description')}
      busy={pending}
      size="lg"
    >
      {open ? (
        <SplitForm
          transaction={transaction}
          onPendingChange={setPending}
          onDone={() => {
            onOpenChange(false);
          }}
        />
      ) : null}
    </Dialog>
  );
}

interface LineErrors {
  categoryId?: string;
  amount?: string;
  note?: string;
}

function SplitForm({
  transaction,
  onDone,
  onPendingChange,
}: {
  transaction: Transaction;
  onDone: () => void;
  onPendingChange: (pending: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const categories = useCategories();
  const currencies = useCurrencies();
  const currency = transaction.amount.currency;
  const exponent = exponentFor(currencies.data, currency);
  const [lines, setLines] = useState<SplitDraftLine[]>(() =>
    initialSplitLines(transaction, formatLocale),
  );
  const [lineErrors, setLineErrors] = useState<LineErrors[]>([]);
  const [formError, setFormError] = useState<string | null>(null);
  const choices = categoryOptions(categories.data ?? [], t, formatLocale, (category) =>
    categoryFitsType(category, transaction.type),
  );
  const remaining = splitRemaining(transaction.amount.amount, lines, formatLocale, exponent);

  const mutation = useMutation({
    mutationFn: () =>
      transactionsApi.setSplits(
        transaction.id,
        toSplitInput(transaction.version, lines, formatLocale, exponent),
      ),
    onSuccess: () => invalidateFinance(queryClient),
  });

  const update = (index: number, patch: Partial<SplitDraftLine>) => {
    setLines((current) => current.map((line, i) => (i === index ? { ...line, ...patch } : line)));
    setLineErrors((current) => current.map((errors, i) => (i === index ? {} : errors)));
  };

  const validate = (): boolean => {
    const errors: LineErrors[] = lines.map(() => ({}));
    const seen = new Set<string>();
    lines.forEach((line, i) => {
      const lineErrors = errors[i] ?? {};
      if (!line.categoryId) lineErrors.categoryId = t('transactions.split.categoryRequired');
      else if (seen.has(line.categoryId))
        lineErrors.categoryId = t('transactions.split.duplicateCategory');
      seen.add(line.categoryId);
      const parsed = normalizeDecimalInput(line.amount, formatLocale, { exponent });
      if (!parsed.ok) lineErrors.amount = decimalIssueMessage(parsed.issue, t, currency, exponent);
      if (line.note.length > 200) lineErrors.note = t('validation.maxLength', { max: 200 });
      errors[i] = lineErrors;
    });
    setLineErrors(errors);
    if (errors.some((e) => e.categoryId ?? e.amount ?? e.note)) return false;
    if (remaining === null || !isZeroDecimal(remaining)) {
      setFormError(t('transactions.split.mustAddUp'));
      return false;
    }
    return true;
  };

  const onSubmit = async (event: SyntheticEvent) => {
    event.preventDefault();
    if (mutation.isPending) return;
    setFormError(null);
    if (!validate()) return;
    onPendingChange(true);
    try {
      await mutation.mutateAsync();
      onPendingChange(false);
      toast.show({ tone: 'success', title: t('transactions.split.saved') });
      onDone();
    } catch (error) {
      onPendingChange(false);
      if (hasErrorCode(error, 'VERSION_CONFLICT')) {
        setFormError(t('transactions.split.conflict'));
        void invalidateFinance(queryClient);
      } else if (hasErrorCode(error, 'DOMAIN_RULE_VIOLATION')) {
        setFormError(
          domainRuleMessage(error, t, formatLocale) ?? t('transactions.split.notAllowed'),
        );
      } else if (hasErrorCode(error, 'VALIDATION_ERROR') && isApiError(error)) {
        const next: LineErrors[] = lines.map(() => ({}));
        const rest: string[] = [];
        for (const detail of error.details) {
          const match = /^body\.lines\[(\d+)\]\.(category_id|amount|note)$/.exec(
            detail.field ?? '',
          );
          const index = match ? Number(match[1]) : -1;
          const target = next[index];
          if (match && target) {
            const key =
              match[2] === 'category_id' ? 'categoryId' : match[2] === 'amount' ? 'amount' : 'note';
            target[key] =
              detail.code === 'duplicate_category'
                ? t('transactions.split.duplicateCategory')
                : fieldIssueMessage(detail, t);
          } else if (detail.code === 'split_total_mismatch') {
            rest.push(t('transactions.split.mustAddUp'));
          } else {
            rest.push(fieldIssueMessage(detail, t));
          }
        }
        setLineErrors(next);
        if (rest.length > 0) setFormError(rest.join(' '));
      } else {
        setFormError(describeError(error, t));
      }
    }
  };

  const over = remaining?.startsWith('-') === true;
  const settled = remaining !== null && isZeroDecimal(remaining);

  return (
    <form onSubmit={(event) => void onSubmit(event)} noValidate className="space-y-5">
      <FormAlert message={formError} />
      <ol className="space-y-4" aria-label={t('transactions.split.linesLabel')}>
        {lines.map((line, index) => {
          const errors = lineErrors[index] ?? {};
          const number = index + 1;
          return (
            <li key={line.key} className="rounded-lg border border-border p-3">
              <div className="mb-2 flex items-center justify-between gap-2">
                <span className="text-sm font-semibold">
                  {t('transactions.split.lineLabel', { number })}
                </span>
                {lines.length > MIN_SPLIT_LINES ? (
                  <IconButton
                    icon="trash"
                    label={t('transactions.split.removeLine', { number })}
                    onClick={() => {
                      setLines((current) => current.filter((_, i) => i !== index));
                      setLineErrors((current) => current.filter((_, i) => i !== index));
                    }}
                  />
                ) : null}
              </div>
              <div className="grid gap-3 sm:grid-cols-2">
                <Select
                  label={t('transactions.split.category', { number })}
                  placeholder={t('transactions.split.categoryPlaceholder')}
                  options={choices}
                  value={line.categoryId}
                  error={errors.categoryId}
                  onChange={(event) => {
                    update(index, { categoryId: event.target.value });
                  }}
                />
                <MoneyField
                  label={t('transactions.split.amount', { number })}
                  currency={currency}
                  value={line.amount}
                  error={errors.amount}
                  onChange={(event) => {
                    update(index, { amount: event.target.value });
                  }}
                />
              </div>
              <TextField
                className="mt-3"
                label={t('transactions.split.note', { number })}
                optional
                maxLength={200}
                value={line.note}
                error={errors.note}
                onChange={(event) => {
                  update(index, { note: event.target.value });
                }}
              />
            </li>
          );
        })}
      </ol>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Button
          variant="secondary"
          size="sm"
          disabled={lines.length >= MAX_SPLIT_LINES}
          onClick={() => {
            setLines((current) => [...current, draftLine()]);
          }}
        >
          <Icon name="plus" className="size-4" />
          {t('transactions.split.addLine')}
        </Button>
        <p
          className={over ? 'text-sm font-semibold text-danger' : 'text-sm text-fg-muted'}
          aria-live="polite"
        >
          {remaining === null ? (
            t('transactions.split.remainingUnknown')
          ) : settled ? (
            t('transactions.split.allAssigned')
          ) : over ? (
            <>
              {t('transactions.split.over')}{' '}
              <MoneyText money={{ amount: remaining.slice(1), currency }} />
            </>
          ) : (
            <>
              {t('transactions.split.remaining')}{' '}
              <MoneyText money={{ amount: remaining, currency }} />
            </>
          )}
        </p>
      </div>
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button variant="secondary" disabled={mutation.isPending} onClick={onDone}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" loading={mutation.isPending}>
          {t('transactions.split.submit')}
        </Button>
      </div>
    </form>
  );
}
