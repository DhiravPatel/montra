import { useState } from 'react';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Dialog } from '@/shared/components/Dialog';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { priceBookApi } from '../api';
import { useProductAction } from '../hooks';
import {
  type PointErrors,
  type PointFormValues,
  pointValues,
  takesFillsOnly,
  validatePointUpdate,
} from '../pointForm';
import type { PricePoint, PricePointUpdate, TrackedProductDetail } from '../types';
import { DialogButtons } from './DialogButtons';
import { PointFields } from './PointFields';

/**
 * Correct a price. Fields left as they were are not sent; a price from a
 * transaction keeps the transaction's amount and date, and a fill-up's
 * corrected reading replaces its reading on the vehicle. Only a price
 * typed by hand can switch between bought and a price check, and a price
 * check of fuel linked to a vehicle stays one (bought fuel is a fill-up).
 * A stale version reloads the product and says so.
 */
export function EditPointDialog({
  product,
  point,
  onClose,
}: {
  product: TrackedProductDetail;
  point: PricePoint;
  onClose: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const currencies = useCurrencies();
  const today = todayInTimeZone(user.timezone);
  const [values, setValues] = useState<PointFormValues>(() => pointValues(point));
  const [errors, setErrors] = useState<PointErrors>({});
  const seenFuel = point.kind === 'seen' && takesFillsOnly(product);
  const save = useProductAction(
    product.id,
    (input: PricePointUpdate) => priceBookApi.updatePoint(point.id, input),
    'priceBook.edit.pointDone',
    onClose,
  );
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !save.pending) onClose();
      }}
      title={t('priceBook.edit.pointTitle')}
      description={t('priceBook.edit.pointDescription', {
        date: formatLocalDate(point.observed_on, formatLocale),
        name: product.name,
      })}
      busy={save.pending}
      size="lg"
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          const checked = validatePointUpdate(values, point, {
            t,
            locale: formatLocale,
            exponent: exponentFor(currencies.data, point.paid.currency),
            today,
            unit: product.unit,
          });
          setErrors(checked.errors);
          if (checked.input) save.run(checked.input);
        }}
      >
        <FormAlert message={save.error} />
        <PointFields
          values={values}
          errors={errors}
          onChange={(patch) => {
            setValues((current) => ({ ...current, ...patch }));
          }}
          unit={product.unit}
          today={today}
          linked={point.source === 'transaction'}
          fuel={point.source === 'fuel'}
          kindFixed={point.source !== 'manual' || seenFuel}
          kindNote={
            seenFuel ? (
              <p className="text-sm text-fg-muted">{t('priceBook.edit.seenFuelNote')}</p>
            ) : undefined
          }
        />
        <DialogButtons pending={save.pending} onCancel={onClose} submitLabel={t('common.save')} />
      </form>
    </Dialog>
  );
}
