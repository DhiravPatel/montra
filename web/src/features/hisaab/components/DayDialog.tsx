import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { TextField } from '@/shared/components/TextField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { hisaabApi } from '../api';
import { hisaabErrorMessage, hisaabFieldErrors } from '../errors';
import { cleanDecimal, validQuantity } from '../form';
import { hisaabKeys } from '../keys';
import { statusLook, unitLabel } from '../labels';
import type { HisaabDay, HisaabItem, MarkStatus } from '../types';

/**
 * Mark one day: present, absent, half day or paid leave for a helper
 * (absent and leave only on a working day; present or half day on a day
 * off is an extra day), delivered with its quantity or skipped for a
 * supply, or back to usual.
 */
export function DayDialog({
  item,
  day,
  onOpenChange,
}: {
  item: HisaabItem;
  day: HisaabDay;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const supply = item.kind === 'supply';
  const options: Exclude<MarkStatus, 'usual'>[] = supply
    ? day.scheduled
      ? ['delivered', 'skipped']
      : ['delivered']
    : day.scheduled
      ? ['present', 'absent', 'half_day', 'paid_leave']
      : ['present', 'half_day'];
  const initial: MarkStatus = day.marked ? (day.status as MarkStatus) : 'usual';
  const [status, setStatus] = useState<MarkStatus>(initial);
  const [quantity, setQuantity] = useState(day.quantity ?? item.default_quantity ?? '1');
  const [error, setError] = useState<string | null>(null);
  const [fieldError, setFieldError] = useState<string | undefined>();
  const unit = item.unit ? t(unitLabel[item.unit]) : '';
  const usualLabel = supply
    ? day.scheduled
      ? t('hisaab.day.usualDelivery', { quantity: item.default_quantity ?? '', unit })
      : t('hisaab.day.usualNoDelivery')
    : day.scheduled
      ? t('hisaab.day.usualPresent')
      : t('hisaab.day.usualOff');
  const save = useMutation({
    mutationFn: () =>
      hisaabApi.setDay(item.id, day.date, {
        status,
        ...(status === 'delivered' ? { quantity: cleanDecimal(quantity) } : {}),
      }),
    onSuccess: (month) => {
      queryClient.setQueryData(hisaabKeys.month(item.id, month.month), month);
      void queryClient.invalidateQueries({ queryKey: hisaabKeys.list('current') });
      void queryClient.invalidateQueries({ queryKey: hisaabKeys.item(item.id) });
      onOpenChange(false);
    },
    onError: (failure) => {
      setFieldError(hisaabFieldErrors(failure, t).quantity);
      setError(hisaabErrorMessage(failure, t, formatLocale));
    },
  });
  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      title={formatLocalDate(day.date, formatLocale, 'long')}
      description={
        day.scheduled ? undefined : supply ? t('hisaab.day.noDeliveryDay') : t('hisaab.day.offDay')
      }
      busy={save.isPending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          setError(null);
          setFieldError(undefined);
          if (status === 'delivered' && !validQuantity(quantity)) {
            setFieldError(t('hisaab.errors.invalid_quantity'));
            return;
          }
          save.mutate();
        }}
      >
        <FormAlert message={error} />
        <RadioGroup
          legend={t('hisaab.day.how')}
          variant="cards"
          value={status}
          onChange={setStatus}
          options={[
            { value: 'usual', label: usualLabel },
            ...options.map((option) => ({
              value: option,
              label:
                !day.scheduled && option === 'present'
                  ? t('hisaab.day.extraDay')
                  : t(statusLook[option].label),
            })),
          ]}
        />
        {status === 'delivered' ? (
          <TextField
            label={t('hisaab.day.quantity', { unit })}
            inputMode="decimal"
            value={quantity}
            error={fieldError}
            onChange={(event) => {
              setQuantity(event.target.value);
            }}
          />
        ) : null}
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
          <Button type="submit" loading={save.isPending}>
            {t('hisaab.day.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
