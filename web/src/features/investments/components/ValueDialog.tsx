import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { TextField } from '@/shared/components/TextField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { investmentsApi } from '../api';
import { investmentErrorMessage, investmentFieldErrors } from '../errors';
import { cleanDecimal } from '../form';
import { useHoldingAction } from '../useHoldingAction';
import type { HoldingType, InvestmentValueInput } from '../types';

interface ValueDialogProps {
  holdingId: string;
  holdingType: HoldingType;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  today: string;
}

/** Record today's (or a past) value: an amount, or units × NAV/price (gold: grams × price per gram). */
export function ValueDialog({
  holdingId,
  holdingType,
  open,
  onOpenChange,
  today,
}: ValueDialogProps) {
  const { t, formatLocale } = useI18n();
  const idempotency = useIdempotencyKey();
  const gold = holdingType === 'gold';
  const [method, setMethod] = useState<'amount' | 'quantity'>('amount');
  const [date, setDate] = useState(today);
  const [amount, setAmount] = useState('');
  const [quantity, setQuantity] = useState('');
  const [price, setPrice] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const save = useHoldingAction(holdingId, (body: InvestmentValueInput) =>
    investmentsApi.addValue(holdingId, body, idempotency.key),
  );
  function submit(event: { preventDefault: () => void }) {
    event.preventDefault();
    setErrors({});
    setFormError(null);
    const body: InvestmentValueInput =
      method === 'amount'
        ? { date, amount: cleanDecimal(amount) }
        : { date, quantity: cleanDecimal(quantity), unit_price: cleanDecimal(price) };
    save.mutate(body, {
      onSuccess: () => {
        idempotency.renew();
        setAmount('');
        setQuantity('');
        setPrice('');
        onOpenChange(false);
      },
      onError: (error) => {
        setErrors(investmentFieldErrors(error, t));
        setFormError(investmentErrorMessage(error, t, formatLocale));
      },
    });
  }
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('investments.value.add')}
      busy={save.isPending}
    >
      <form noValidate onSubmit={submit} className="space-y-4">
        <FormAlert message={formError} />
        <RadioGroup
          legend={t('investments.value.method')}
          value={method}
          onChange={setMethod}
          options={[
            { value: 'amount', label: t('investments.value.byAmount') },
            {
              value: 'quantity',
              label: gold ? t('investments.value.byGrams') : t('investments.value.byUnits'),
            },
          ]}
        />
        <TextField
          type="date"
          label={t('investments.field.date')}
          value={date}
          error={errors.date}
          onChange={(event) => {
            setDate(event.target.value);
          }}
        />
        {method === 'amount' ? (
          <TextField
            label={t('investments.field.value')}
            inputMode="decimal"
            value={amount}
            error={errors.amount}
            onChange={(event) => {
              setAmount(event.target.value);
            }}
          />
        ) : (
          <>
            <TextField
              label={gold ? t('investments.field.grams') : t('investments.field.units')}
              help={t('investments.field.unitsHelp')}
              inputMode="decimal"
              value={quantity}
              error={errors.quantity}
              onChange={(event) => {
                setQuantity(event.target.value);
              }}
            />
            <TextField
              label={gold ? t('investments.field.pricePerGram') : t('investments.field.nav')}
              inputMode="decimal"
              value={price}
              error={errors.unit_price}
              onChange={(event) => {
                setPrice(event.target.value);
              }}
            />
          </>
        )}
        <div className="flex justify-end gap-2">
          <Button
            variant="secondary"
            type="button"
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('investments.cancel')}
          </Button>
          <Button type="submit" loading={save.isPending}>
            {t('investments.value.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
