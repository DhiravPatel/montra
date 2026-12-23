import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { TextField } from '@/shared/components/TextField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cleanDecimal, validAmount } from '../form';
import type { HisaabItem } from '../types';

/**
 * A raise or a new price from a date. Days before it keep the rate they
 * had; the same date replaces that rate.
 */
export function RateDialog({
  item,
  today,
  pending,
  error,
  onSave,
  onOpenChange,
}: {
  item: HisaabItem;
  today: string;
  pending: boolean;
  error: string | null;
  onSave: (effectiveFrom: string, amount: string) => void;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const [from, setFrom] = useState(today);
  const [amount, setAmount] = useState('');
  const [errors, setErrors] = useState<{ from?: string; amount?: string }>({});
  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      title={t('hisaab.rate.title')}
      description={t('hisaab.rate.body')}
      busy={pending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          const next: { from?: string; amount?: string } = {};
          if (!from) next.from = t('hisaab.rate.fromRequired');
          if (!validAmount(amount)) next.amount = t('hisaab.form.rateRequired');
          setErrors(next);
          if (Object.keys(next).length === 0) onSave(from, cleanDecimal(amount));
        }}
      >
        <FormAlert message={error} />
        <TextField
          type="date"
          label={t('hisaab.rate.from')}
          value={from}
          error={errors.from}
          onChange={(event) => {
            setFrom(event.target.value);
          }}
        />
        <MoneyField
          label={t('hisaab.rate.amount')}
          currency={item.currency}
          value={amount}
          error={errors.amount}
          onChange={(event) => {
            setAmount(event.target.value);
          }}
        />
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            type="button"
            variant="secondary"
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={pending}>
            {t('hisaab.rate.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
