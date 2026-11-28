import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { todayInTimeZone } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { priceBookApi } from '../api';
import { useProductAction } from '../hooks';
import {
  newPointValues,
  type PointErrors,
  type PointFormValues,
  takesFillsOnly,
  validateNewPoint,
} from '../pointForm';
import type { PricePoint, PricePointInput, TrackedProductDetail } from '../types';
import { DialogButtons } from './DialogButtons';
import { PointFields } from './PointFields';
import { PointResult } from './PointResult';

/**
 * Add a price by hand (spec §6.3 B): a purchase, or a quick price check
 * ("seen, not bought", never in My inflation). After saving, the dialog
 * shows what the price came to and whether it is above your usual price.
 * Fuel linked to a vehicle is bought only as a fill-up (ADR-067), so here
 * it takes a price check, with a way to the fill-up form (`onRecordFill`).
 */
export function AddPriceDialog({
  product,
  open,
  onOpenChange,
  onRecordFill,
}: {
  product: TrackedProductDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onRecordFill?: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const currencies = useCurrencies();
  const today = todayInTimeZone(user.timezone);
  const idempotency = useIdempotencyKey();
  const startCurrency = product.latest?.per_unit.rounded.currency ?? user.base_currency;
  const fillsOnly = takesFillsOnly(product);
  const [values, setValues] = useState<PointFormValues>(() =>
    newPointValues(product, startCurrency, today),
  );
  const [errors, setErrors] = useState<PointErrors>({});
  const [saved, setSaved] = useState<PricePoint | null>(null);
  const add = useProductAction(
    product.id,
    (input: PricePointInput) => priceBookApi.addPoint(product.id, input, idempotency.key),
    null,
    (result) => {
      idempotency.renew();
      setSaved(result.point);
    },
  );

  const reset = () => {
    setValues(newPointValues(product, startCurrency, today));
    setErrors({});
    setSaved(null);
    add.reset();
  };
  const close = (next: boolean) => {
    if (add.pending) return;
    onOpenChange(next);
    if (!next) reset();
  };

  return (
    <Dialog
      open={open}
      onOpenChange={close}
      title={saved ? t('priceBook.add.savedTitle') : t('priceBook.add.title')}
      description={saved ? undefined : t('priceBook.add.description', { name: product.name })}
      busy={add.pending}
      size="lg"
    >
      {saved ? (
        <div className="space-y-4">
          <PointResult point={saved} unit={product.unit} />
          <div className="flex flex-col-reverse gap-3 pt-2 sm:flex-row sm:justify-end">
            <Button variant="secondary" onClick={reset}>
              {t('priceBook.add.another')}
            </Button>
            <Button
              onClick={() => {
                close(false);
              }}
            >
              {t('priceBook.add.done')}
            </Button>
          </div>
        </div>
      ) : (
        <form
          noValidate
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault();
            const checked = validateNewPoint(values, {
              t,
              locale: formatLocale,
              exponent: exponentFor(currencies.data, values.currency),
              today,
              unit: product.unit,
            });
            setErrors(checked.errors);
            if (checked.input) add.run(checked.input);
          }}
        >
          <FormAlert message={add.error} />
          <PointFields
            values={values}
            errors={errors}
            onChange={(patch) => {
              setValues((current) => ({ ...current, ...patch }));
            }}
            unit={product.unit}
            today={today}
            currencyEditable
            kindFixed={fillsOnly}
            kindNote={
              fillsOnly ? (
                <Alert tone="info" title={t('priceBook.add.fillsOnlyTitle')}>
                  <p>
                    {t('priceBook.add.fillsOnlyBody', {
                      vehicle: product.vehicle_name ?? t('priceBook.fuel.noVehicle'),
                    })}
                  </p>
                  {onRecordFill ? (
                    <Button
                      variant="secondary"
                      size="sm"
                      className="mt-2"
                      onClick={() => {
                        close(false);
                        onRecordFill();
                      }}
                    >
                      {t('priceBook.add.recordFillInstead')}
                    </Button>
                  ) : null}
                </Alert>
              ) : undefined
            }
          />
          <DialogButtons
            pending={add.pending}
            onCancel={() => {
              close(false);
            }}
            submitLabel={
              values.kind === 'seen' ? t('priceBook.add.saveSeen') : t('priceBook.add.save')
            }
          />
        </form>
      )}
    </Dialog>
  );
}
