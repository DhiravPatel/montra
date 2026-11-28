import { type ReactNode, useState } from 'react';
import { hasErrorCode, isApiError } from '@/shared/api/errors';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Icon } from '@/shared/components/Icon';
import { Select, type SelectOption } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useVehicles } from '../api';
import { priceBookErrorCode, priceBookErrorMessage, priceBookFieldMessage } from '../errors';
import {
  GROUP_MAX,
  MAX_RULES,
  NAME_MAX,
  newRule,
  NOTES_MAX,
  PATTERN_MAX,
  type ProductErrors,
  type ProductFormValues,
  type RuleDraft,
  ruleErrorKey,
  validateProduct,
} from '../formValues';
import {
  MATCH_TYPES,
  matchTypeLabel,
  packUnitsFor,
  PRICE_UNITS,
  unitLabel,
  vehicleStatusLabel,
} from '../labels';
import type { PriceUnit, TrackedProductInput } from '../types';
import { MerchantsPicker } from './MerchantsPicker';

/** API field (without `body.`) -> form field. */
const serverFields: Readonly<Record<string, string>> = {
  name: 'name',
  group: 'group',
  unit: 'unit',
  default_pack_size: 'packSize',
  default_pack_unit: 'packSize',
  notes: 'notes',
  is_fuel: 'isFuel',
  vehicle_item_id: 'vehicleItemId',
};

/** Coded answers that belong next to one field. */
const codeFields: Readonly<Record<string, string>> = {
  product_name_taken: 'name',
  unit_locked: 'unit',
  unit_dimension: 'packSize',
  fuel_unit: 'unit',
  fuel_has_fills: 'isFuel',
  vehicle_needs_km: 'vehicleItemId',
  vehicle_ended: 'vehicleItemId',
};

const RULE_FIELD = /^capture_rules\[(\d+)\]\.(pattern|merchant_ids)/;

interface ProductFormProps {
  initialValues: ProductFormValues;
  /** The product has prices: its unit can't change (unit_locked). */
  unitLocked?: boolean;
  /** How many prices lock the unit (for the explanation). */
  pointCount?: number;
  /** A fuel product with fill-ups stays in fuel mode (fuel_has_fills). */
  fuelLocked?: boolean;
  intro?: ReactNode;
  submitLabel: string;
  secondaryAction?: ReactNode;
  onSubmit: (input: TrackedProductInput) => Promise<void>;
  /** Handles an error itself (e.g. a stale version); true when handled. */
  onError?: (error: unknown) => boolean;
}

/**
 * Track a product (spec §6.3 A): name, group, unit and default pack size,
 * optional auto-capture rules for reviewed receipt lines, and fuel mode
 * linked to a vehicle in Things I Own.
 */
export function ProductForm({
  initialValues,
  unitLocked = false,
  pointCount = 0,
  fuelLocked = false,
  intro,
  submitLabel,
  secondaryAction,
  onSubmit,
  onError,
}: ProductFormProps) {
  const { t, formatLocale } = useI18n();
  const [values, setValues] = useState<ProductFormValues>(initialValues);
  const [errors, setErrors] = useState<ProductErrors>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const vehicles = useVehicles(values.isFuel);

  const set = <K extends keyof ProductFormValues>(key: K, value: ProductFormValues[K]) => {
    setValues((current) => ({ ...current, [key]: value }));
  };
  const setRule = (index: number, patch: Partial<RuleDraft>) => {
    setValues((current) => ({
      ...current,
      rules: current.rules.map((rule, at) => (at === index ? { ...rule, ...patch } : rule)),
    }));
  };

  const unit: PriceUnit = values.isFuel ? 'L' : values.unit;
  const packUnits = packUnitsFor(unit);
  // Fuel is measured in litres: a product locked to another unit can't become fuel.
  const fuelBlocked = !values.isFuel && unitLocked && values.unit !== 'L';

  const applyServerErrors = (error: unknown): boolean => {
    if (!isApiError(error)) return false;
    const next: ProductErrors = {};
    const rest: string[] = [];
    if (hasErrorCode(error, 'VALIDATION_ERROR')) {
      for (const detail of error.details) {
        const field = detail.field?.replace(/^body\./, '') ?? '';
        const message = priceBookFieldMessage(detail, t);
        const rule = RULE_FIELD.exec(field);
        if (rule) {
          next[ruleErrorKey(Number(rule[1]), rule[2] === 'pattern' ? 'pattern' : 'merchants')] =
            message;
        } else if (serverFields[field]) {
          next[serverFields[field]] = message;
        } else {
          rest.push(message);
        }
      }
    } else {
      const code = priceBookErrorCode(error);
      const field = code ? codeFields[code] : undefined;
      if (!field) return false;
      next[field] = priceBookErrorMessage(error, t);
    }
    if (Object.keys(next).length === 0 && rest.length === 0) return false;
    setErrors(next);
    setFormError(rest.length > 0 ? rest.join(' ') : t('priceBook.form.fixFields'));
    return true;
  };

  const submit = async () => {
    if (submitting) return;
    setFormError(null);
    const checked = validateProduct(values, t, formatLocale);
    setErrors(checked.errors);
    if (!checked.input) {
      setFormError(t('priceBook.form.fixFields'));
      return;
    }
    setSubmitting(true);
    try {
      await onSubmit(checked.input);
    } catch (error) {
      if (onError?.(error)) return;
      if (applyServerErrors(error)) return;
      setFormError(priceBookErrorMessage(error, t));
    } finally {
      setSubmitting(false);
    }
  };

  const vehicleOptions: SelectOption[] = (vehicles.data ?? []).map((vehicle) => ({
    value: vehicle.item_id,
    label: vehicle.eligible
      ? vehicle.name
      : t('priceBook.form.vehicleIneligible', {
          name: vehicle.name,
          reason:
            vehicle.status === 'owned' ||
            vehicle.status === 'lent' ||
            vehicle.status === 'in_repair'
              ? t('priceBook.form.vehicleNeedsKm')
              : t(vehicleStatusLabel[vehicle.status]),
        }),
    disabled: !vehicle.eligible && vehicle.item_id !== initialValues.vehicleItemId,
  }));
  const eligibleCount = (vehicles.data ?? []).filter((vehicle) => vehicle.eligible).length;

  return (
    <form
      noValidate
      className="space-y-8"
      onSubmit={(event) => {
        event.preventDefault();
        void submit();
      }}
    >
      <FormAlert message={formError} />
      {intro}
      <fieldset className="space-y-5" disabled={submitting}>
        <legend className="text-base font-semibold text-fg">{t('priceBook.form.what')}</legend>
        <TextField
          label={t('priceBook.form.name')}
          help={t('priceBook.form.nameHelp')}
          maxLength={NAME_MAX}
          autoComplete="off"
          error={errors.name}
          value={values.name}
          onChange={(event) => {
            set('name', event.target.value);
          }}
        />
        <TextField
          label={t('priceBook.form.group')}
          help={t('priceBook.form.groupHelp')}
          optional
          maxLength={GROUP_MAX}
          autoComplete="off"
          error={errors.group}
          value={values.group}
          onChange={(event) => {
            set('group', event.target.value);
          }}
        />
        <Select
          label={t('priceBook.form.unit')}
          help={
            unitLocked
              ? t('priceBook.form.unitLocked', { count: pointCount })
              : values.isFuel
                ? t('priceBook.form.unitFuel')
                : t('priceBook.form.unitHelp')
          }
          disabled={unitLocked || values.isFuel}
          options={PRICE_UNITS.map((value) => ({ value, label: t(unitLabel[value]) }))}
          error={errors.unit}
          value={unit}
          onChange={(event) => {
            const next = PRICE_UNITS.find((value) => value === event.target.value);
            if (!next) return;
            setValues((current) => ({
              ...current,
              unit: next,
              packUnit: packUnitsFor(next).includes(current.packUnit) ? current.packUnit : next,
            }));
          }}
        />
        <div className="grid gap-4 sm:grid-cols-2">
          <TextField
            label={t('priceBook.form.packSize')}
            help={t('priceBook.form.packSizeHelp')}
            inputMode="decimal"
            autoComplete="off"
            error={errors.packSize}
            value={values.packSize}
            onChange={(event) => {
              set('packSize', event.target.value);
            }}
          />
          <Select
            label={t('priceBook.form.packUnit')}
            options={packUnits.map((value) => ({ value, label: t(unitLabel[value]) }))}
            disabled={packUnits.length < 2}
            value={packUnits.includes(values.packUnit) ? values.packUnit : unit}
            onChange={(event) => {
              const next = packUnits.find((value) => value === event.target.value);
              if (next) set('packUnit', next);
            }}
          />
        </div>
        <TextArea
          label={t('priceBook.form.notes')}
          optional
          maxLength={NOTES_MAX}
          rows={2}
          error={errors.notes}
          value={values.notes}
          onChange={(event) => {
            set('notes', event.target.value);
          }}
        />
      </fieldset>

      <fieldset className="space-y-4" disabled={submitting}>
        <legend className="text-base font-semibold text-fg">{t('priceBook.form.fuel')}</legend>
        <Checkbox
          label={t('priceBook.form.isFuel')}
          description={
            fuelLocked
              ? t('priceBook.form.fuelLocked')
              : fuelBlocked
                ? t('priceBook.form.fuelBlocked')
                : t('priceBook.form.isFuelHelp')
          }
          disabled={fuelLocked || fuelBlocked}
          error={errors.isFuel}
          checked={values.isFuel}
          onChange={(event) => {
            const checked = event.target.checked;
            setValues((current) => ({
              ...current,
              isFuel: checked,
              ...(checked ? { unit: 'L' as const, packUnit: 'L' as const } : {}),
            }));
          }}
        />
        {values.isFuel ? (
          <div className="space-y-2">
            <Select
              label={t('priceBook.form.vehicle')}
              help={t('priceBook.form.vehicleHelp')}
              optional
              placeholder={
                vehicles.isPending ? t('common.loading') : t('priceBook.form.vehicleNone')
              }
              options={vehicleOptions}
              error={errors.vehicleItemId}
              value={values.vehicleItemId}
              onChange={(event) => {
                set('vehicleItemId', event.target.value);
              }}
            />
            {vehicles.isError ? (
              <p className="text-sm text-danger" role="alert">
                {t('priceBook.form.vehiclesError')}
              </p>
            ) : null}
            {vehicles.data && eligibleCount === 0 ? (
              <p className="text-sm text-fg-muted">
                {t('priceBook.form.noVehicles')}{' '}
                <TextLink to={paths.thingsIOwn}>{t('priceBook.form.openThingsIOwn')}</TextLink>
              </p>
            ) : null}
          </div>
        ) : null}
      </fieldset>

      <fieldset className="space-y-4" disabled={submitting}>
        <legend className="text-base font-semibold text-fg">{t('priceBook.form.capture')}</legend>
        <p className="text-sm text-fg-muted">{t('priceBook.form.captureHelp')}</p>
        {values.rules.map((rule, index) => (
          <div key={rule.key} className="space-y-4 rounded-lg bg-surface-muted p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="text-sm font-semibold text-fg">
                {t('priceBook.form.ruleTitle', { number: index + 1 })}
              </h2>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => {
                  set(
                    'rules',
                    values.rules.filter((_, at) => at !== index),
                  );
                }}
              >
                <Icon name="trash" className="size-4" />
                {t('priceBook.form.ruleRemove', { number: index + 1 })}
              </Button>
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <Select
                label={t('priceBook.form.matchType')}
                options={MATCH_TYPES.map((value) => ({ value, label: t(matchTypeLabel[value]) }))}
                value={rule.matchType}
                onChange={(event) => {
                  const next = MATCH_TYPES.find((value) => value === event.target.value);
                  if (next) setRule(index, { matchType: next });
                }}
              />
              <TextField
                label={t('priceBook.form.pattern')}
                help={t('priceBook.form.patternHelp')}
                maxLength={PATTERN_MAX}
                autoComplete="off"
                error={errors[ruleErrorKey(index, 'pattern')]}
                value={rule.pattern}
                onChange={(event) => {
                  setRule(index, { pattern: event.target.value });
                }}
              />
            </div>
            <MerchantsPicker
              legend={t('priceBook.form.merchants')}
              help={t('priceBook.form.merchantsHelp')}
              error={errors[ruleErrorKey(index, 'merchants')]}
              value={rule.merchants}
              onChange={(merchants) => {
                setRule(index, { merchants });
              }}
            />
          </div>
        ))}
        {values.rules.length < MAX_RULES ? (
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              set('rules', [...values.rules, newRule()]);
            }}
          >
            <Icon name="plus" className="size-4" />
            {t('priceBook.form.ruleAdd')}
          </Button>
        ) : null}
      </fieldset>

      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        {secondaryAction}
        <Button type="submit" loading={submitting}>
          {submitLabel}
        </Button>
      </div>
    </form>
  );
}
