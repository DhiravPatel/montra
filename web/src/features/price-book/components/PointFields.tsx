import type { ReactNode } from 'react';
import { Checkbox } from '@/shared/components/Checkbox';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { currencyOptions, useCurrencies } from '@/shared/currency/api';
import { MerchantField } from '@/shared/finance/components/MerchantField';
import { useI18n } from '@/shared/i18n/I18nContext';
import { NOTE_MAX } from '../formValues';
import { kindLabel, packUnitsFor, unitLabel } from '../labels';
import type { PointErrors, PointFormValues } from '../pointForm';
import type { PriceUnit } from '../types';

interface PointFieldsProps {
  values: PointFormValues;
  errors: PointErrors;
  onChange: (patch: Partial<PointFormValues>) => void;
  unit: PriceUnit;
  today: string;
  /** Show the currency picker (new prices only: a price keeps its currency). */
  currencyEditable?: boolean;
  /** A price from a transaction keeps its amount and date. */
  linked?: boolean;
  /** Fuel fill-ups: the odometer and full-tank fields, no kind. */
  fuel?: boolean;
  /**
   * The kind cannot be chosen: a price from a receipt stays bought, and fuel
   * linked to a vehicle is bought only as a fill-up. A note says why, if given.
   */
  kindFixed?: boolean;
  kindNote?: ReactNode;
}

/** The fields of one price: bought or a price check, paid, store, pack, quantity and date. */
export function PointFields({
  values,
  errors,
  onChange,
  unit,
  today,
  currencyEditable = false,
  linked = false,
  fuel = false,
  kindFixed = false,
  kindNote,
}: PointFieldsProps) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const packUnits = packUnitsFor(unit);
  return (
    <div className="space-y-4">
      {kindNote}
      {!linked && !fuel && !kindFixed ? (
        <RadioGroup
          legend={t('priceBook.points.kind')}
          value={values.kind}
          onChange={(kind) => {
            onChange({ kind });
          }}
          options={[
            {
              value: 'bought',
              label: t(kindLabel.bought),
              description: t('priceBook.add.boughtHelp'),
            },
            {
              value: 'seen',
              label: t('priceBook.add.seen'),
              description: t('priceBook.add.seenHelp'),
            },
          ]}
          variant="cards"
        />
      ) : null}
      {linked ? <p className="text-sm text-fg-muted">{t('priceBook.edit.linkedNote')}</p> : null}
      <div className="grid gap-4 sm:grid-cols-2">
        <MoneyField
          label={values.kind === 'seen' ? t('priceBook.add.priceSeen') : t('priceBook.add.paid')}
          help={values.kind === 'seen' ? undefined : t('priceBook.add.paidHelp')}
          currency={values.currency}
          disabled={linked}
          error={errors.paid}
          value={values.paid}
          onChange={(event) => {
            onChange({ paid: event.target.value });
          }}
        />
        {currencyEditable ? (
          <Select
            label={t('common.currency')}
            options={currencyOptions(currencies.data, formatLocale, values.currency)}
            value={values.currency}
            onChange={(event) => {
              onChange({ currency: event.target.value });
            }}
          />
        ) : null}
      </div>
      <MerchantField
        search={values.store}
        value={values.store}
        error={errors.store}
        onChange={(event) => {
          onChange({ store: event.target.value });
        }}
      />
      <div className="grid gap-4 sm:grid-cols-3">
        <TextField
          label={fuel ? t('priceBook.fuel.litres') : t('priceBook.add.packSize')}
          inputMode="decimal"
          autoComplete="off"
          error={errors.packSize}
          value={values.packSize}
          onChange={(event) => {
            onChange({ packSize: event.target.value });
          }}
        />
        {fuel ? null : (
          <Select
            label={t('priceBook.add.packUnit')}
            options={packUnits.map((value) => ({ value, label: t(unitLabel[value]) }))}
            disabled={packUnits.length < 2}
            value={packUnits.includes(values.packUnit) ? values.packUnit : unit}
            onChange={(event) => {
              const next = packUnits.find((value) => value === event.target.value);
              if (next) onChange({ packUnit: next });
            }}
          />
        )}
        {fuel ? null : (
          <TextField
            label={t('priceBook.add.quantity')}
            help={t('priceBook.add.quantityHelp')}
            inputMode="decimal"
            autoComplete="off"
            error={errors.quantity}
            value={values.quantity}
            onChange={(event) => {
              onChange({ quantity: event.target.value });
            }}
          />
        )}
      </div>
      {fuel ? (
        <div className="grid gap-4 sm:grid-cols-2">
          <TextField
            label={t('priceBook.fuel.odometer')}
            inputMode="numeric"
            autoComplete="off"
            error={errors.odometer}
            value={values.odometer}
            onChange={(event) => {
              onChange({ odometer: event.target.value });
            }}
          />
          <Checkbox
            label={t('priceBook.fuel.fullTank')}
            description={t('priceBook.fuel.fullTankHelp')}
            checked={values.fullTank}
            onChange={(event) => {
              onChange({ fullTank: event.target.checked });
            }}
          />
        </div>
      ) : null}
      <div className="grid gap-4 sm:grid-cols-2">
        <TextField
          label={t('priceBook.add.date')}
          type="date"
          max={today}
          disabled={linked}
          error={errors.observedOn}
          value={values.observedOn}
          onChange={(event) => {
            onChange({ observedOn: event.target.value });
          }}
        />
        {fuel ? null : (
          <MoneyField
            label={t('priceBook.add.mrp')}
            help={t('priceBook.add.mrpHelp')}
            optional
            currency={values.currency}
            error={errors.mrp}
            value={values.mrp}
            onChange={(event) => {
              onChange({ mrp: event.target.value });
            }}
          />
        )}
      </div>
      <TextArea
        label={t('priceBook.add.note')}
        optional
        rows={2}
        maxLength={NOTE_MAX}
        error={errors.note}
        value={values.note}
        onChange={(event) => {
          onChange({ note: event.target.value });
        }}
      />
    </div>
  );
}
