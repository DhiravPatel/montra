import { useRef, useState } from 'react';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { fullFormPath } from '../labels';
import type { QuickAddTemplate, QuickAddUseInput } from '../types';

interface UseAmountDialogProps {
  template: QuickAddTemplate | null;
  onOpenChange: (open: boolean) => void;
  onSubmit: (body: QuickAddUseInput) => void;
  pending: boolean;
  error: string | null;
}

/** A template without an amount (or a cross-currency transfer) asks only for the amount. */
export function UseAmountDialog({
  template,
  onOpenChange,
  onSubmit,
  pending,
  error,
}: UseAmountDialogProps) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const [amount, setAmount] = useState('');
  const [toAmount, setToAmount] = useState('');
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const firstField = useRef<HTMLInputElement>(null);
  if (!template) return null;
  const needsAmount = template.needs_input.includes('amount');
  const needsTo = template.needs_input.includes('to_amount');
  const toCurrency = template.to_account?.currency ?? template.currency;

  const read = (value: string, currency: string) =>
    normalizeDecimalInput(value, formatLocale, {
      exponent: exponentFor(currencies.data, currency),
    });

  const submit = () => {
    if (pending) return;
    const errors: Record<string, string> = {};
    const body: QuickAddUseInput = {};
    if (needsAmount) {
      const r = read(amount, template.currency);
      if (r.ok) body.amount = r.value;
      else
        errors.amount = decimalIssueMessage(
          r.issue,
          t,
          template.currency,
          exponentFor(currencies.data, template.currency),
        );
    }
    if (needsTo) {
      const r = read(toAmount, toCurrency);
      if (r.ok) body.to_amount = r.value;
      else
        errors.toAmount = decimalIssueMessage(
          r.issue,
          t,
          toCurrency,
          exponentFor(currencies.data, toCurrency),
        );
    }
    setFieldErrors(errors);
    if (Object.keys(errors).length === 0) onSubmit(body);
  };

  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      title={t('quickAdd.use.title', { name: template.name })}
      description={t('quickAdd.use.description')}
      busy={pending}
      size="sm"
      initialFocusRef={firstField}
    >
      <form
        noValidate
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <FormAlert message={error} />
        {needsAmount ? (
          <MoneyField
            label={
              template.type === 'transfer' ? t('quickAdd.use.amountSent') : t('quickAdd.use.amount')
            }
            currency={template.currency}
            value={amount}
            ref={firstField}
            error={fieldErrors.amount}
            onChange={(event) => {
              setAmount(event.target.value);
            }}
          />
        ) : null}
        {needsTo ? (
          <MoneyField
            label={t('quickAdd.use.amountReceived')}
            currency={toCurrency}
            value={toAmount}
            ref={needsAmount ? undefined : firstField}
            error={fieldErrors.toAmount}
            onChange={(event) => {
              setToAmount(event.target.value);
            }}
          />
        ) : null}
        <div className="flex flex-wrap gap-3">
          <Button type="submit" loading={pending}>
            {t('quickAdd.use.submit')}
          </Button>
          <ButtonLink to={fullFormPath(template)} variant="ghost">
            {t('quickAdd.openFullForm')}
          </ButtonLink>
        </div>
      </form>
    </Dialog>
  );
}
