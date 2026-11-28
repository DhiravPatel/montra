import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { lendBorrowApi } from '../api';
import type { IouDetail } from '../types';
import { useIouAction } from '../useRecordAction';

type Scope = 'all' | 'part';

/**
 * Forgive all or part of what remains (the lender). The forgiven part is a
 * gift given in the loan's history; it also goes on your Gift Register
 * unless you turn that off (spec §2.4 F: optional, on by default).
 */
export function ForgiveDialog({
  iou,
  open,
  onOpenChange,
}: {
  iou: IouDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('lendBorrow.forgive.title')}
      description={t('lendBorrow.forgive.body')}
    >
      {open ? (
        <ForgiveForm
          iou={iou}
          onDone={() => {
            onOpenChange(false);
          }}
        />
      ) : null}
    </Dialog>
  );
}

function ForgiveForm({ iou, onDone }: { iou: IouDetail; onDone: () => void }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const currencies = useCurrencies();
  const exponent = exponentFor(currencies.data, iou.currency);
  const [scope, setScope] = useState<Scope>('all');
  const [amount, setAmount] = useState('');
  const [amountError, setAmountError] = useState<string | undefined>();
  const [recordAsGift, setRecordAsGift] = useState(true);
  const action = useIouAction(
    iou.id,
    (value: string | null) => lendBorrowApi.forgive(iou.id, iou.version, value, recordAsGift),
    (result) =>
      result.status === 'forgiven' ? 'lendBorrow.forgive.doneAll' : 'lendBorrow.forgive.donePart',
    onDone,
  );
  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        if (scope === 'all') {
          action.run(null);
          return;
        }
        const exact = normalizeDecimalInput(amount, formatLocale, { exponent });
        if (!exact.ok) {
          setAmountError(decimalIssueMessage(exact.issue, t, iou.currency, exponent));
          return;
        }
        setAmountError(undefined);
        action.run(exact.value);
      }}
    >
      <FormAlert message={action.error} />
      <RadioGroup<Scope>
        legend={t('lendBorrow.forgive.scope')}
        value={scope}
        onChange={setScope}
        variant="cards"
        options={[
          {
            value: 'all',
            label: t('lendBorrow.forgive.all'),
            description: t('lendBorrow.forgive.allHelp', { amount: formatMoney(iou.remaining) }),
          },
          { value: 'part', label: t('lendBorrow.forgive.part') },
        ]}
      />
      {scope === 'part' ? (
        <MoneyField
          label={t('lendBorrow.forgive.amount')}
          currency={iou.currency}
          value={amount}
          error={amountError}
          onChange={(event) => {
            setAmount(event.target.value);
          }}
        />
      ) : null}
      <p className="text-sm text-fg-muted">{t('lendBorrow.forgive.gift')}</p>
      <Checkbox
        label={t('lendBorrow.forgive.recordAsGift')}
        description={t('lendBorrow.forgive.recordAsGiftHelp')}
        checked={recordAsGift}
        onChange={(event) => {
          setRecordAsGift(event.target.checked);
        }}
      />
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button variant="secondary" disabled={action.pending} onClick={onDone}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" loading={action.pending}>
          {t('lendBorrow.forgive.submit')}
        </Button>
      </div>
    </form>
  );
}
