import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalToInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { insuranceApi } from '../api';
import { insuranceErrorMessage, insuranceFieldErrors } from '../errors';
import { cleanDecimal } from '../form';
import { FREQUENCIES, frequencyLabel } from '../labels';
import { usePolicyAction } from '../usePolicyAction';
import type { Frequency, PolicyDetail, RenewInput } from '../types';

/**
 * Renew a yearly-renewed policy for a new term (R3): new dates, premium and
 * cover. The current term and its payments stay as history.
 */
export function RenewDialog({
  detail,
  onOpenChange,
}: {
  detail: PolicyDetail;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const policy = detail.policy;
  const term = policy.term;
  const idempotency = useIdempotencyKey();
  const [startOn, setStartOn] = useState(detail.renewal_defaults?.start_on ?? '');
  const [endOn, setEndOn] = useState(detail.renewal_defaults?.end_on ?? '');
  const [cover, setCover] = useState(
    term.cover ? decimalToInput(term.cover.amount, formatLocale) : '',
  );
  const [premium, setPremium] = useState(
    term.premium ? decimalToInput(term.premium.amount, formatLocale) : '',
  );
  const [frequency, setFrequency] = useState<Frequency | ''>(term.frequency ?? 'yearly');
  const [firstDue, setFirstDue] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const renew = usePolicyAction(policy.id, (body: RenewInput) =>
    insuranceApi.renew(policy.id, body, idempotency.key),
  );
  const submit = (event: { preventDefault: () => void }) => {
    event.preventDefault();
    setFormError(null);
    const next: Record<string, string> = {};
    if (!startOn) next.start_on = t('insurance.form.startRequired');
    if (!endOn) next.end_on = t('insurance.renew.endRequired');
    if (cleanDecimal(premium) && !frequency) next.frequency = t('insurance.form.frequencyRequired');
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    const body: RenewInput = {
      version: policy.version,
      start_on: startOn,
      end_on: endOn,
      ...(cleanDecimal(cover) ? { cover: cleanDecimal(cover) } : {}),
      ...(cleanDecimal(premium) && frequency
        ? {
            premium: cleanDecimal(premium),
            frequency,
            ...(firstDue ? { first_due_on: firstDue } : {}),
          }
        : {}),
    };
    renew.mutate(body, {
      onSuccess: () => {
        idempotency.renew();
        onOpenChange(false);
      },
      onError: (error) => {
        setErrors(insuranceFieldErrors(error, t));
        setFormError(insuranceErrorMessage(error, t, formatLocale));
      },
    });
  };
  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      title={t('insurance.renew.title')}
      description={t('insurance.renew.description')}
      busy={renew.isPending}
    >
      <form noValidate onSubmit={submit} className="space-y-4">
        <FormAlert message={formError} />
        <TextField
          type="date"
          label={t('insurance.field.startOn')}
          value={startOn}
          error={errors.start_on}
          onChange={(event) => {
            setStartOn(event.target.value);
          }}
        />
        <TextField
          type="date"
          label={t('insurance.field.endOn')}
          value={endOn}
          error={errors.end_on}
          onChange={(event) => {
            setEndOn(event.target.value);
          }}
        />
        <MoneyField
          label={t('insurance.field.cover')}
          optional
          currency={policy.currency}
          value={cover}
          error={errors.cover}
          onChange={(event) => {
            setCover(event.target.value);
          }}
        />
        <MoneyField
          label={t('insurance.field.premium')}
          optional
          currency={policy.currency}
          value={premium}
          error={errors.premium}
          onChange={(event) => {
            setPremium(event.target.value);
          }}
        />
        <Select
          label={t('insurance.field.frequency')}
          optional
          value={frequency}
          error={errors.frequency}
          onChange={(event) => {
            setFrequency(event.target.value as Frequency | '');
          }}
          options={[
            { value: '', label: t('insurance.field.noFrequency') },
            ...FREQUENCIES.map((value) => ({ value, label: t(frequencyLabel[value]) })),
          ]}
        />
        <TextField
          type="date"
          label={t('insurance.field.firstDueOn')}
          help={t('insurance.renew.firstDueHelp')}
          optional
          value={firstDue}
          error={errors.first_due_on}
          onChange={(event) => {
            setFirstDue(event.target.value);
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
            {t('insurance.cancel')}
          </Button>
          <Button type="submit" loading={renew.isPending}>
            {t('insurance.renew.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
