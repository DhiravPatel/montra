import { useEffect, useRef, useState } from 'react';
import { Dialog } from '@/shared/components/Dialog';
import { TextField } from '@/shared/components/TextField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { decimalSeparators } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { formatRate } from '@/features/fx/rate';
import { useMontraRate } from '../api';
import { readRate } from '../rate';
import { DialogButtons } from './Dialogs';

/**
 * A rate the person confirms (`to` units per 1 `from`), for amounts that
 * leave a kitty in another currency than the group. Montra's current rate
 * prefills it, with its source and time disclosed; the person may type
 * their own. The server converts with exactly what is sent.
 */
export function RateField({
  from,
  to,
  value,
  onChange,
  error,
}: {
  from: string;
  to: string;
  value: string;
  onChange: (value: string) => void;
  error?: string | undefined;
}) {
  const { t, formatLocale } = useI18n();
  const montra = useMontraRate(from, to, true);
  const suggested = montra.data?.rate.rate;
  const prefilled = useRef(false);
  useEffect(() => {
    // Prefill once with Montra's rate; never overwrite what the person typed
    // (or cleared).
    if (!suggested || prefilled.current) return;
    prefilled.current = true;
    if (value === '') onChange(suggested.replace('.', decimalSeparators(formatLocale).decimal));
  }, [suggested, value, onChange, formatLocale]);
  let note: string;
  if (montra.isPending) note = t('kitty.rate.looking');
  else if (montra.isError || !montra.data) note = t('kitty.rate.none', { from, to });
  else {
    const asOf = parseTimestamp(montra.data.rate.as_of);
    note = t('kitty.rate.montra', {
      rate: formatRate(montra.data.rate.rate, formatLocale),
      from,
      to,
      when: asOf ? formatDateTime(asOf, formatLocale) : '—',
    });
  }
  return (
    <div className="space-y-2">
      <TextField
        label={t('kitty.rate.label', { from, to })}
        help={t('kitty.rate.help', { from, to })}
        inputMode="decimal"
        autoComplete="off"
        value={value}
        error={error}
        onChange={(event) => {
          onChange(event.target.value);
        }}
      />
      <p className="text-sm text-fg-muted" aria-live="polite">
        {note}
      </p>
    </div>
  );
}

/** Asks for the rate before something leaves a kitty in another currency. */
export function RateDialog({
  open,
  onOpenChange,
  title,
  description,
  submitLabel,
  from,
  to,
  pending,
  error,
  onSubmit,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description: string;
  submitLabel: string;
  from: string;
  to: string;
  pending: boolean;
  error: string | null;
  onSubmit: (rate: string) => void;
}) {
  const { t, formatLocale } = useI18n();
  const [rate, setRate] = useState('');
  const [problem, setProblem] = useState<string | undefined>(undefined);
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={title}
      description={description}
      busy={pending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          const read = readRate(rate, formatLocale);
          if (!read.ok) {
            setProblem(t(read.message));
            return;
          }
          setProblem(undefined);
          onSubmit(read.value);
        }}
      >
        <FormAlert message={error} />
        {open ? (
          <RateField
            from={from}
            to={to}
            value={rate}
            error={problem}
            onChange={(next) => {
              setRate(next);
              setProblem(undefined);
            }}
          />
        ) : null}
        <DialogButtons
          pending={pending}
          submitLabel={submitLabel}
          onCancel={() => {
            onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}
