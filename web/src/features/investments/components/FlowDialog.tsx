import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { investmentsApi } from '../api';
import { investmentErrorMessage, investmentFieldErrors } from '../errors';
import { cleanDecimal } from '../form';
import { FLOW_KINDS, flowKindLabel } from '../labels';
import { useHoldingAction } from '../useHoldingAction';
import type { FlowKind, InvestmentFlowInput } from '../types';

interface FlowDialogProps {
  holdingId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  today: string;
}

/** Record a cash flow, optionally backed by one of your transactions (exact amount, right direction). */
export function FlowDialog({ holdingId, open, onOpenChange, today }: FlowDialogProps) {
  const { t, formatLocale } = useI18n();
  const idempotency = useIdempotencyKey();
  const [kind, setKind] = useState<FlowKind>('invest');
  const [date, setDate] = useState(today);
  const [amount, setAmount] = useState('');
  const [units, setUnits] = useState('');
  const [transactionId, setTransactionId] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const clean = cleanDecimal(amount);
  const candidates = useQuery({
    queryKey: ['finance', 'investments', 'candidates', holdingId, kind, clean, date],
    queryFn: ({ signal }) =>
      investmentsApi.candidates(holdingId, { kind, amount: clean, date }, signal),
    enabled: open && /^\d+(\.\d+)?$/.test(clean) && date !== '',
    retry: false,
  });
  const save = useHoldingAction(holdingId, (body: InvestmentFlowInput) =>
    investmentsApi.addFlow(holdingId, body, idempotency.key),
  );
  function submit(event: { preventDefault: () => void }) {
    event.preventDefault();
    setErrors({});
    setFormError(null);
    save.mutate(
      {
        kind,
        date,
        amount: clean,
        ...(units.trim() ? { units: cleanDecimal(units) } : {}),
        ...(transactionId ? { transaction_id: transactionId } : {}),
      },
      {
        onSuccess: () => {
          idempotency.renew();
          setAmount('');
          setUnits('');
          setTransactionId('');
          onOpenChange(false);
        },
        onError: (error) => {
          setErrors(investmentFieldErrors(error, t));
          setFormError(investmentErrorMessage(error, t, formatLocale));
        },
      },
    );
  }
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('investments.flow.add')}
      busy={save.isPending}
    >
      <form noValidate onSubmit={submit} className="space-y-4">
        <FormAlert message={formError} />
        <Select
          label={t('investments.field.flowKind')}
          value={kind}
          onChange={(event) => {
            setKind(event.target.value as FlowKind);
            setTransactionId('');
          }}
          options={FLOW_KINDS.map((value) => ({ value, label: t(flowKindLabel[value]) }))}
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
        <TextField
          label={t('investments.field.amount')}
          inputMode="decimal"
          value={amount}
          error={errors.amount}
          onChange={(event) => {
            setAmount(event.target.value);
          }}
        />
        <TextField
          label={t('investments.field.units')}
          help={t('investments.field.unitsHelp')}
          optional
          inputMode="decimal"
          value={units}
          error={errors.units}
          onChange={(event) => {
            setUnits(event.target.value);
          }}
        />
        <Select
          label={t('investments.field.transaction')}
          help={t('investments.field.transactionHelp')}
          optional
          value={transactionId}
          error={errors.transaction_id}
          onChange={(event) => {
            setTransactionId(event.target.value);
          }}
          options={[
            { value: '', label: t('investments.field.noTransaction') },
            ...(candidates.data ?? []).map((candidate) => ({
              value: candidate.transaction_id,
              label: `${formatLocalDate(candidate.local_date, formatLocale)} · ${candidate.account_name}${
                candidate.description ? ` · ${candidate.description}` : ''
              }`,
            })),
          ]}
        />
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
            {t('investments.flow.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
