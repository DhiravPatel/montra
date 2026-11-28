import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { FormAlert } from '@/shared/forms/FormAlert';
import { isLocalDate } from '@/shared/formatting/dates';
import { decimalToInput, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { priceBookApi } from '../api';
import { priceBookErrorMessage } from '../errors';
import { priceBookKeys } from '../keys';
import type { InflationBenchmark } from '../types';

const LABEL_MAX = 60;

/**
 * The official figure you typed in to compare with My inflation in one
 * currency ("Official CPI: 5.4 %"). Montra never fetches one.
 */
export function BenchmarkForm({
  currency,
  benchmark,
  today,
}: {
  currency: string;
  benchmark: InflationBenchmark | undefined;
  today: string;
}) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [label, setLabel] = useState(benchmark?.label ?? t('priceBook.benchmark.defaultLabel'));
  const [rate, setRate] = useState(
    benchmark ? decimalToInput(benchmark.rate.percent, formatLocale) : '',
  );
  const [notedOn, setNotedOn] = useState(benchmark?.noted_on ?? '');
  const [errors, setErrors] = useState<{ label?: string; rate?: string; notedOn?: string }>({});
  const [formError, setFormError] = useState<string | null>(null);
  const refresh = () => queryClient.invalidateQueries({ queryKey: priceBookKeys.inflation() });
  const save = useMutation({
    mutationFn: (body: { label: string; rate: string; noted_on?: string }) =>
      priceBookApi.setBenchmark(currency, { ...body, version: benchmark?.version ?? 0 }),
    onSettled: refresh,
  });
  const remove = useMutation({
    mutationFn: (version: number) => priceBookApi.deleteBenchmark(currency, version),
    onSettled: refresh,
  });

  return (
    <form
      noValidate
      className="space-y-3"
      onSubmit={(event) => {
        event.preventDefault();
        const next: typeof errors = {};
        const trimmed = label.trim();
        if (!trimmed) next.label = t('priceBook.benchmark.labelRequired');
        else if (trimmed.length > LABEL_MAX) {
          next.label = t('priceBook.form.tooLong', { count: LABEL_MAX });
        }
        const parsed = normalizeDecimalInput(rate, formatLocale, {
          exponent: 2,
          allowNegative: true,
          allowZero: true,
        });
        const value = parsed.ok ? parsed.value : null;
        if (!value || !/^-?\d{1,4}(\.\d{1,2})?$/.test(value)) {
          next.rate = t('priceBook.benchmark.rateInvalid');
        }
        if (notedOn && (!isLocalDate(notedOn) || notedOn > today)) {
          next.notedOn = t('validation.dateInvalid');
        }
        setErrors(next);
        setFormError(null);
        if (Object.keys(next).length > 0 || !value) return;
        save.mutate(
          { label: trimmed, rate: value, ...(notedOn ? { noted_on: notedOn } : {}) },
          {
            onSuccess: () => {
              toast.show({ tone: 'success', title: t('priceBook.benchmark.saved') });
            },
            onError: (error) => {
              setFormError(priceBookErrorMessage(error, t));
            },
          },
        );
      }}
    >
      <FormAlert message={formError} />
      <p className="text-sm text-fg-muted">{t('priceBook.benchmark.help')}</p>
      <div className="grid gap-3 sm:grid-cols-3">
        <TextField
          label={t('priceBook.benchmark.label')}
          maxLength={LABEL_MAX}
          autoComplete="off"
          error={errors.label}
          value={label}
          onChange={(event) => {
            setLabel(event.target.value);
          }}
        />
        <TextField
          label={t('priceBook.benchmark.rate')}
          inputMode="decimal"
          autoComplete="off"
          error={errors.rate}
          value={rate}
          onChange={(event) => {
            setRate(event.target.value);
          }}
        />
        <TextField
          label={t('priceBook.benchmark.notedOn')}
          type="date"
          optional
          max={today}
          error={errors.notedOn}
          value={notedOn}
          onChange={(event) => {
            setNotedOn(event.target.value);
          }}
        />
      </div>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" variant="secondary" size="sm" loading={save.isPending}>
          {benchmark ? t('priceBook.benchmark.update') : t('priceBook.benchmark.add')}
        </Button>
        {benchmark ? (
          <Button
            variant="ghost"
            size="sm"
            loading={remove.isPending}
            onClick={() => {
              setFormError(null);
              remove.mutate(benchmark.version, {
                onSuccess: () => {
                  toast.show({ tone: 'success', title: t('priceBook.benchmark.removed') });
                },
                onError: (error) => {
                  setFormError(priceBookErrorMessage(error, t));
                },
              });
            }}
          >
            {t('priceBook.benchmark.remove')}
          </Button>
        ) : null}
      </div>
    </form>
  );
}
