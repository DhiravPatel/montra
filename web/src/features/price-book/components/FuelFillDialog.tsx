import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { currencyOptions, exponentFor, useCurrencies } from '@/shared/currency/api';
import { MerchantField } from '@/shared/finance/components/MerchantField';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { isLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { priceBookApi } from '../api';
import { usePriceFormat } from '../format';
import { readQuantity, STORE_MAX } from '../formValues';
import { useProductAction } from '../hooks';
import type { FuelFillInput, FuelFillResult, TrackedProduct } from '../types';
import { DialogButtons } from './DialogButtons';
import { PointResult } from './PointResult';

type PriceBy = 'per_litre' | 'total';

interface FillValues {
  litres: string;
  priceBy: PriceBy;
  price: string;
  currency: string;
  odometer: string;
  fullTank: boolean;
  observedOn: string;
  store: string;
}

type FillErrors = Partial<Record<keyof FillValues, string>>;

/**
 * A fuel fill-up (spec §6.3 F): litres, the price per litre or the total,
 * the odometer reading and whether the tank was filled to full. Mileage is
 * measured only between two full-tank fills; the reading also moves the
 * vehicle's km-based service schedules in Things I Own.
 */
export function FuelFillDialog({
  product,
  open,
  onOpenChange,
}: {
  product: TrackedProduct;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const currencies = useCurrencies();
  const format = usePriceFormat();
  const today = todayInTimeZone(user.timezone);
  const idempotency = useIdempotencyKey();
  const startCurrency = product.latest?.per_unit.rounded.currency ?? user.base_currency;
  const blank = (): FillValues => ({
    litres: '',
    priceBy: 'per_litre',
    price: '',
    currency: startCurrency,
    odometer: '',
    fullTank: true,
    observedOn: today,
    store: '',
  });
  const [values, setValues] = useState<FillValues>(blank);
  const [errors, setErrors] = useState<FillErrors>({});
  const [saved, setSaved] = useState<FuelFillResult | null>(null);
  const add = useProductAction(
    product.id,
    (input: FuelFillInput) => priceBookApi.addFuelFill(product.id, input, idempotency.key),
    null,
    (result) => {
      idempotency.renew();
      setSaved(result);
    },
  );
  const set = (patch: Partial<FillValues>) => {
    setValues((current) => ({ ...current, ...patch }));
  };
  const reset = () => {
    setValues(blank());
    setErrors({});
    setSaved(null);
    add.reset();
  };
  const close = (next: boolean) => {
    if (add.pending) return;
    onOpenChange(next);
    if (!next) reset();
  };

  const submit = () => {
    const next: FillErrors = {};
    const litres = readQuantity(values.litres, formatLocale);
    if (!litres) next.litres = t('priceBook.form.quantityInvalid');
    // The price per litre and the total are both in the currency's precision.
    const exponent = exponentFor(currencies.data, values.currency);
    const price = normalizeDecimalInput(values.price, formatLocale, { exponent });
    if (!price.ok) next.price = decimalIssueMessage(price.issue, t, values.currency, exponent);
    const odometer = values.odometer.trim();
    if (!/^\d{1,9}$/.test(odometer)) next.odometer = t('priceBook.fuel.odometerInvalid');
    if (!isLocalDate(values.observedOn) || values.observedOn > today) {
      next.observedOn = t('validation.dateInvalid');
    }
    const store = values.store.trim();
    if (store.length > STORE_MAX) next.store = t('priceBook.form.tooLong', { count: STORE_MAX });
    setErrors(next);
    if (Object.keys(next).length > 0 || !litres || !price.ok) return;
    add.run({
      litres,
      ...(values.priceBy === 'per_litre'
        ? { price_per_litre: price.value }
        : { total: price.value }),
      currency: values.currency,
      odometer_km: Number(odometer),
      full_tank: values.fullTank,
      observed_on: values.observedOn,
      ...(store ? { store } : {}),
    });
  };

  return (
    <Dialog
      open={open}
      onOpenChange={close}
      title={saved ? t('priceBook.fuel.savedTitle') : t('priceBook.fuel.addTitle')}
      description={
        saved
          ? undefined
          : t('priceBook.fuel.addDescription', {
              vehicle: product.vehicle_name ?? t('priceBook.fuel.noVehicle'),
            })
      }
      busy={add.pending}
      size="lg"
    >
      {saved ? (
        <div className="space-y-4">
          {saved.total_exact ? (
            <p className="text-sm text-fg">
              {t('priceBook.fuel.totalRounding', {
                litres: format.decimal(saved.point.pack.size),
                price: saved.point.fuel?.price_per_litre
                  ? format.money(saved.point.fuel.price_per_litre)
                  : '',
                total: format.withRounding(saved.total_exact),
              })}
            </p>
          ) : null}
          <PointResult point={saved.point} unit={product.unit} />
          <p className="text-sm text-fg-muted">
            {saved.point.fuel?.full_tank
              ? t('priceBook.fuel.savedFull')
              : t('priceBook.fuel.savedPartial')}
          </p>
          <div className="flex flex-col-reverse gap-3 pt-2 sm:flex-row sm:justify-end">
            <Button variant="secondary" onClick={reset}>
              {t('priceBook.fuel.another')}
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
            submit();
          }}
        >
          <FormAlert message={add.error} />
          <TextField
            label={t('priceBook.fuel.litres')}
            inputMode="decimal"
            autoComplete="off"
            error={errors.litres}
            value={values.litres}
            onChange={(event) => {
              set({ litres: event.target.value });
            }}
          />
          <RadioGroup
            legend={t('priceBook.fuel.priceBy')}
            value={values.priceBy}
            onChange={(priceBy) => {
              set({ priceBy });
            }}
            options={[
              { value: 'per_litre', label: t('priceBook.fuel.perLitre') },
              { value: 'total', label: t('priceBook.fuel.total') },
            ]}
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <MoneyField
              label={
                values.priceBy === 'per_litre'
                  ? t('priceBook.fuel.perLitreAmount')
                  : t('priceBook.fuel.totalAmount')
              }
              help={values.priceBy === 'per_litre' ? t('priceBook.fuel.perLitreHelp') : undefined}
              currency={values.currency}
              error={errors.price}
              value={values.price}
              onChange={(event) => {
                set({ price: event.target.value });
              }}
            />
            <Select
              label={t('common.currency')}
              options={currencyOptions(currencies.data, formatLocale, values.currency)}
              value={values.currency}
              onChange={(event) => {
                set({ currency: event.target.value });
              }}
            />
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <TextField
              label={t('priceBook.fuel.odometer')}
              help={t('priceBook.fuel.odometerHelp')}
              inputMode="numeric"
              autoComplete="off"
              error={errors.odometer}
              value={values.odometer}
              onChange={(event) => {
                set({ odometer: event.target.value });
              }}
            />
            <TextField
              label={t('priceBook.add.date')}
              type="date"
              max={today}
              error={errors.observedOn}
              value={values.observedOn}
              onChange={(event) => {
                set({ observedOn: event.target.value });
              }}
            />
          </div>
          <Checkbox
            label={t('priceBook.fuel.fullTank')}
            description={t('priceBook.fuel.fullTankHelp')}
            checked={values.fullTank}
            onChange={(event) => {
              set({ fullTank: event.target.checked });
            }}
          />
          <MerchantField
            search={values.store}
            value={values.store}
            error={errors.store}
            onChange={(event) => {
              set({ store: event.target.value });
            }}
          />
          <DialogButtons
            pending={add.pending}
            onCancel={() => {
              close(false);
            }}
            submitLabel={t('priceBook.fuel.save')}
          />
        </form>
      )}
    </Dialog>
  );
}
