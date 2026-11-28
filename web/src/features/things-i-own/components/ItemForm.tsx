import { type ReactNode, useId, useState } from 'react';
import { hasErrorCode, isApiError } from '@/shared/api/errors';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select, type SelectOption } from '@/shared/components/Select';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { currencyOptions, exponentFor, useCurrencies } from '@/shared/currency/api';
import { domainRuleCode } from '@/shared/finance/domainErrors';
import { categoryOptions } from '@/shared/finance/options';
import { useCategories } from '@/shared/finance/reference';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { isLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { Translate } from '@/shared/i18n/types';
import { useRooms } from '../api';
import { ownedErrorMessage, ownedFieldMessage } from '../errors';
import type { CoverageDraft, ItemFormResult, ItemFormValues } from '../formValues';
import {
  COVERAGE_KINDS,
  coverageKindLabel,
  documentKindLabel,
  PAPER_KINDS,
  RETURN_WINDOWS,
  USAGE_METHODS,
  USAGE_PERIODS,
  USAGE_UNITS,
  usageMethodHelp,
  usageMethodLabel,
  usagePeriodLabel,
  usageUnitLabel,
} from '../labels';
import type { OwnedDocumentKind } from '../types';
import { AccessoryOfField, type AccessoryOfProps } from './AccessoryOfField';
import { UploadButton } from './UploadButton';

const NAME_MAX = 120;
const MODEL_MAX = 80;
const SERIAL_MAX = 80;
const SELLER_MAX = 120;
const ROOM_MAX = 60;
const NOTES_MAX = 2000;
const PROVIDER_MAX = 80;
const MAX_COVERAGES = 5;
const MAX_DOCUMENTS = 30;
/** The last 4 letters or digits of a policy reference (never the whole number). */
const POLICY_REF = /^[A-Za-z0-9]{1,4}$/;

type Errors = Record<string, string | undefined>;

/** API field (without `body.`) -> form field. */
const serverFields: Readonly<Record<string, keyof ItemFormValues>> = {
  name: 'name',
  price: 'price',
  currency: 'currency',
  purchased_on: 'purchasedOn',
  seller_name: 'sellerName',
  category_id: 'categoryId',
  room: 'room',
  model: 'model',
  serial_number: 'serialNumber',
  return_window_days: 'returnWindow',
  warranty_months: 'warrantyMonths',
  installed_on: 'installedOn',
  usage_estimate_count: 'estimateCount',
  current_value: 'currentValue',
  depreciation_years: 'depreciationYears',
  notes: 'notes',
  parent_item_id: 'parentItemId',
};

const COVERAGE_FIELD = /^coverages\[(\d+)\]\.(\w+)$/;
const coverageFields: Readonly<Record<string, keyof CoverageDraft>> = {
  provider: 'provider',
  ends_on: 'endsOn',
  policy_ref_label: 'policyRef',
  cost: 'cost',
};

function coverageErrorKey(index: number, field: keyof CoverageDraft): string {
  return `coverage.${index}.${field}`;
}

interface ItemFormProps {
  mode: 'create' | 'edit';
  initialValues: ItemFormValues;
  /** The currency follows the source (or the saved item) and cannot change. */
  currencyLocked: boolean;
  /** Edit: the item's category name, kept as a choice even when archived. */
  categoryName?: string | undefined;
  /** The warranty was carried over from a replaced item (its start cannot change). */
  carriedOver?: boolean;
  /** Shown above the fields (e.g. what the purchase filled in). */
  intro?: ReactNode;
  /** Edit: the "Accessory of" picker (one level only). */
  accessory?: AccessoryOfProps | undefined;
  onSubmit: (result: ItemFormResult) => Promise<void>;
  /** Return true when the page handled the error itself (e.g. a version conflict). */
  onError?: (error: unknown) => boolean;
  submitLabel: string;
  secondaryAction?: ReactNode;
}

/** Renders once currencies and categories have loaded, so the selects show saved choices. */
export function ItemForm(props: ItemFormProps) {
  const { t } = useI18n();
  const currencies = useCurrencies();
  const categories = useCategories();
  const failed = currencies.isError
    ? { title: t('currency.loadFailed'), query: currencies }
    : categories.isError
      ? { title: t('thingsIOwn.form.categoriesError'), query: categories }
      : null;
  if (failed) {
    return (
      <ErrorState
        title={failed.title}
        error={failed.query.error}
        retrying={failed.query.isFetching}
        onRetry={() => {
          void failed.query.refetch();
        }}
      />
    );
  }
  if (currencies.isPending || categories.isPending) {
    return <LoadingState label={t('common.loading')} />;
  }
  return <ItemFormInner {...props} />;
}

function wholeIn(value: string, min: number, max: number): boolean {
  const trimmed = value.trim();
  if (!/^\d+$/.test(trimmed)) return false;
  const number = Number(trimmed);
  return number >= min && number <= max;
}

function validate(
  values: ItemFormValues,
  t: Translate,
  locale: string,
  exponent: number,
  today: string,
): { errors: Errors; result: ItemFormResult | null } {
  const errors: Errors = {};
  const name = values.name.trim();
  if (!name) errors.name = t('thingsIOwn.form.nameRequired');
  else if (name.length > NAME_MAX) errors.name = t('validation.maxLength', { max: NAME_MAX });
  const price = normalizeDecimalInput(values.price, locale, { exponent, allowZero: true });
  if (!price.ok) {
    errors.price = decimalIssueMessage(price.issue, t, values.currency, exponent);
  }
  if (!isLocalDate(values.purchasedOn)) errors.purchasedOn = t('validation.dateInvalid');
  else if (values.purchasedOn > today) errors.purchasedOn = t('thingsIOwn.form.boughtFuture');
  if (values.warrantyMonths.trim() && !wholeIn(values.warrantyMonths, 0, 240)) {
    errors.warrantyMonths = t('thingsIOwn.form.warrantyMonthsRange');
  }
  const hasWarranty = wholeIn(values.warrantyMonths, 1, 240);
  if (hasWarranty && values.warrantyStarts === 'installation') {
    if (!isLocalDate(values.installedOn))
      errors.installedOn = t('thingsIOwn.form.installedRequired');
    else if (values.installedOn < values.purchasedOn) {
      errors.installedOn = t('thingsIOwn.form.installedBeforePurchase');
    }
  }
  if (values.usageMethod === 'estimated') {
    if (!wholeIn(values.estimateCount, 1, 1000)) {
      errors.estimateCount = t('thingsIOwn.form.estimateRange');
    }
  }
  if (values.depreciationYears.trim() && !wholeIn(values.depreciationYears, 0, 50)) {
    errors.depreciationYears = t('thingsIOwn.form.depreciationRange');
  }
  let currentValue = '';
  if (values.currentValue.trim()) {
    const value = normalizeDecimalInput(values.currentValue, locale, { exponent, allowZero: true });
    if (value.ok) currentValue = value.value;
    else errors.currentValue = decimalIssueMessage(value.issue, t, values.currency, exponent);
  }
  const coverageCosts = values.coverages.map((draft, index) => {
    if (!draft.provider.trim()) {
      errors[coverageErrorKey(index, 'provider')] = t('thingsIOwn.coverage.providerRequired');
    }
    if (!isLocalDate(draft.endsOn)) {
      errors[coverageErrorKey(index, 'endsOn')] = t('thingsIOwn.coverage.endsRequired');
    }
    if (draft.policyRef.trim() && !POLICY_REF.test(draft.policyRef.trim())) {
      errors[coverageErrorKey(index, 'policyRef')] = t('thingsIOwn.errors.masked_only');
    }
    if (!draft.cost.trim()) return '';
    const cost = normalizeDecimalInput(draft.cost, locale, { exponent, allowZero: true });
    if (cost.ok) return cost.value;
    errors[coverageErrorKey(index, 'cost')] = decimalIssueMessage(
      cost.issue,
      t,
      values.currency,
      exponent,
    );
    return '';
  });
  if (Object.values(errors).some(Boolean) || !price.ok) return { errors, result: null };
  return { errors, result: { values, price: price.value, currentValue, coverageCosts } };
}

function ItemFormInner({
  mode,
  initialValues,
  currencyLocked,
  categoryName,
  carriedOver = false,
  intro,
  accessory,
  onSubmit,
  onError,
  submitLabel,
  secondaryAction,
}: ItemFormProps) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const currencies = useCurrencies();
  const categories = useCategories();
  const rooms = useRooms();
  const roomListId = useId();
  const today = todayInTimeZone(user.timezone);
  const [values, setValues] = useState<ItemFormValues>(initialValues);
  const [errors, setErrors] = useState<Errors>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [uploads, setUploads] = useState(0);
  const [paperKind, setPaperKind] = useState<OwnedDocumentKind>('invoice');

  const set = <K extends keyof ItemFormValues>(key: K, value: ItemFormValues[K]) => {
    setValues((current) => ({ ...current, [key]: value }));
  };
  const setCoverage = (index: number, patch: Partial<CoverageDraft>) => {
    setValues((current) => ({
      ...current,
      coverages: current.coverages.map((draft, at) =>
        at === index ? { ...draft, ...patch } : draft,
      ),
    }));
  };
  const busy = (delta: number) => {
    setUploads((count) => Math.max(0, count + delta));
  };

  const exponent = exponentFor(currencies.data, values.currency);
  const categoryChoices: SelectOption[] = categoryOptions(
    categories.data ?? [],
    t,
    formatLocale,
    (category) => category.kind !== 'income' && category.status === 'active',
  );
  if (
    initialValues.categoryId &&
    !categoryChoices.some((option) => option.value === initialValues.categoryId)
  ) {
    categoryChoices.push({
      value: initialValues.categoryId,
      label: categoryName ?? t('thingsIOwn.form.categoryUnavailable'),
    });
  }

  const applyServerErrors = (error: unknown): boolean => {
    if (!isApiError(error) || !hasErrorCode(error, 'VALIDATION_ERROR')) return false;
    const next: Errors = {};
    const rest: string[] = [];
    for (const detail of error.details) {
      const field = detail.field?.replace(/^body\./, '') ?? '';
      const message = ownedFieldMessage(detail, t);
      const coverage = COVERAGE_FIELD.exec(field);
      const coverageField = coverage ? coverageFields[coverage[2] ?? ''] : undefined;
      if (coverage && coverageField) {
        next[coverageErrorKey(Number(coverage[1]), coverageField)] = message;
      } else if (serverFields[field]) {
        next[serverFields[field]] = message;
      } else {
        rest.push(message);
      }
    }
    setErrors(next);
    setFormError(
      rest.length > 0
        ? rest.join(' ')
        : Object.keys(next).length > 0
          ? t('thingsIOwn.form.fixFields')
          : t('errors.VALIDATION_ERROR'),
    );
    return true;
  };

  const submit = async () => {
    if (submitting || uploads > 0) return;
    setFormError(null);
    const checked = validate(values, t, formatLocale, exponent, today);
    setErrors(checked.errors);
    if (!checked.result) {
      setFormError(t('thingsIOwn.form.fixFields'));
      return;
    }
    setSubmitting(true);
    try {
      await onSubmit(checked.result);
    } catch (error) {
      if (onError?.(error)) return;
      if (applyServerErrors(error)) return;
      if (domainRuleCode(error)?.code === 'price_share_exceeded') {
        // The shares of one purchase can't add up to more than it cost: point at the price.
        const message = t('thingsIOwn.errors.price_share_exceeded');
        setErrors({ price: message });
        setFormError(message);
        return;
      }
      setFormError(ownedErrorMessage(error, t));
    } finally {
      setSubmitting(false);
    }
  };

  const hasWarranty = wholeIn(values.warrantyMonths, 1, 240);
  const photos = values.documents.filter((document) => document.kind === 'photo');
  const papers = values.documents.filter((document) => document.kind !== 'photo');
  const documentsFull = values.documents.length >= MAX_DOCUMENTS;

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
        <legend className="text-base font-semibold text-fg">{t('thingsIOwn.form.what')}</legend>
        <TextField
          label={t('thingsIOwn.form.name')}
          maxLength={NAME_MAX}
          autoComplete="off"
          error={errors.name}
          value={values.name}
          onChange={(event) => {
            set('name', event.target.value);
          }}
        />
        <div className="grid gap-5 sm:grid-cols-2">
          <Select
            label={t('thingsIOwn.form.currency')}
            options={currencyOptions(currencies.data, formatLocale, initialValues.currency)}
            disabled={currencyLocked}
            help={currencyLocked ? t('thingsIOwn.form.currencyLocked') : undefined}
            error={errors.currency}
            value={values.currency}
            onChange={(event) => {
              set('currency', event.target.value);
            }}
          />
          <MoneyField
            label={t('thingsIOwn.form.price')}
            currency={values.currency || null}
            help={t('thingsIOwn.form.priceHelp')}
            error={errors.price}
            value={values.price}
            onChange={(event) => {
              set('price', event.target.value);
            }}
          />
        </div>
        <div className="grid gap-5 sm:grid-cols-2">
          <TextField
            label={t('thingsIOwn.form.purchasedOn')}
            type="date"
            max={today}
            error={errors.purchasedOn}
            value={values.purchasedOn}
            onChange={(event) => {
              set('purchasedOn', event.target.value);
            }}
          />
          <TextField
            label={t('thingsIOwn.form.seller')}
            optional
            maxLength={SELLER_MAX}
            autoComplete="off"
            error={errors.sellerName}
            value={values.sellerName}
            onChange={(event) => {
              set('sellerName', event.target.value);
            }}
          />
        </div>
        <div className="grid gap-5 sm:grid-cols-2">
          <TextField
            label={t('thingsIOwn.form.model')}
            optional
            maxLength={MODEL_MAX}
            autoComplete="off"
            error={errors.model}
            value={values.model}
            onChange={(event) => {
              set('model', event.target.value);
            }}
          />
          <TextField
            label={t('thingsIOwn.form.serial')}
            optional
            maxLength={SERIAL_MAX}
            autoComplete="off"
            help={t('thingsIOwn.form.serialHelp')}
            error={errors.serialNumber}
            value={values.serialNumber}
            onChange={(event) => {
              set('serialNumber', event.target.value);
            }}
          />
        </div>
        <div className="grid gap-5 sm:grid-cols-2">
          <TextField
            label={t('thingsIOwn.form.room')}
            optional
            maxLength={ROOM_MAX}
            autoComplete="off"
            list={roomListId}
            help={t('thingsIOwn.form.roomHelp')}
            error={errors.room}
            value={values.room}
            onChange={(event) => {
              set('room', event.target.value);
            }}
          />
          <datalist id={roomListId}>
            {(rooms.data ?? []).map((room) => (
              <option key={room} value={room} />
            ))}
          </datalist>
          <Select
            label={t('thingsIOwn.form.category')}
            optional
            placeholder={t('common.none')}
            options={categoryChoices}
            error={errors.categoryId}
            value={values.categoryId}
            onChange={(event) => {
              set('categoryId', event.target.value);
            }}
          />
        </div>
        {mode === 'edit' && accessory ? (
          <AccessoryOfField
            {...accessory}
            value={values.parentItemId}
            error={errors.parentItemId}
            onChange={(parentId) => {
              set('parentItemId', parentId);
            }}
          />
        ) : null}
      </fieldset>

      <fieldset className="space-y-5 rounded-lg bg-surface-muted p-4" disabled={submitting}>
        <legend className="float-start w-full text-base font-bold text-fg [&+*]:clear-both">
          {t('thingsIOwn.form.coverTitle')}
        </legend>
        <RadioGroup
          legend={t('thingsIOwn.form.returnWindow')}
          help={t('thingsIOwn.form.returnWindowHelp')}
          variant="segmented"
          value={values.returnWindow}
          onChange={(value) => {
            set('returnWindow', value);
          }}
          error={errors.returnWindow}
          options={RETURN_WINDOWS.map((days) => ({
            value: String(days),
            label:
              days === 0
                ? t('thingsIOwn.form.returnNone')
                : t('thingsIOwn.form.returnDays', { count: days }),
          }))}
        />
        <TextField
          label={t('thingsIOwn.form.warrantyMonths')}
          optional
          inputMode="numeric"
          help={t('thingsIOwn.form.warrantyMonthsHelp')}
          error={errors.warrantyMonths}
          value={values.warrantyMonths}
          onChange={(event) => {
            set('warrantyMonths', event.target.value);
          }}
        />
        {hasWarranty && !carriedOver ? (
          <div className="space-y-4">
            <RadioGroup<'purchase' | 'installation'>
              legend={t('thingsIOwn.form.warrantyStarts')}
              value={values.warrantyStarts}
              onChange={(value) => {
                set('warrantyStarts', value);
              }}
              options={[
                { value: 'purchase', label: t('thingsIOwn.form.startsPurchase') },
                { value: 'installation', label: t('thingsIOwn.form.startsInstallation') },
              ]}
            />
            {values.warrantyStarts === 'installation' ? (
              <TextField
                label={t('thingsIOwn.form.installedOn')}
                type="date"
                error={errors.installedOn}
                value={values.installedOn}
                onChange={(event) => {
                  set('installedOn', event.target.value);
                }}
              />
            ) : null}
          </div>
        ) : null}
        {carriedOver ? (
          <p className="text-sm text-fg-muted">{t('thingsIOwn.form.carriedOver')}</p>
        ) : null}

        {mode === 'create' ? (
          <div className="space-y-4">
            <h2 className="text-sm font-semibold text-fg">{t('thingsIOwn.coverage.title')}</h2>
            <p className="text-sm text-fg-muted">{t('thingsIOwn.coverage.formHelp')}</p>
            {values.coverages.map((draft, index) => (
              <fieldset
                key={draft.key}
                className="space-y-4 rounded-lg bg-surface-muted p-4"
                aria-label={t('thingsIOwn.coverage.number', { count: index + 1 })}
              >
                <legend className="sr-only">
                  {t('thingsIOwn.coverage.number', { count: index + 1 })}
                </legend>
                <RadioGroup
                  legend={t('thingsIOwn.coverage.kind')}
                  value={draft.kind}
                  onChange={(kind) => {
                    setCoverage(index, { kind });
                  }}
                  options={COVERAGE_KINDS.map((kind) => ({
                    value: kind,
                    label: t(coverageKindLabel[kind]),
                  }))}
                />
                <div className="grid gap-4 sm:grid-cols-2">
                  <TextField
                    label={t('thingsIOwn.coverage.provider')}
                    maxLength={PROVIDER_MAX}
                    autoComplete="off"
                    error={errors[coverageErrorKey(index, 'provider')]}
                    value={draft.provider}
                    onChange={(event) => {
                      setCoverage(index, { provider: event.target.value });
                    }}
                  />
                  <TextField
                    label={t('thingsIOwn.coverage.endsOn')}
                    type="date"
                    error={errors[coverageErrorKey(index, 'endsOn')]}
                    value={draft.endsOn}
                    onChange={(event) => {
                      setCoverage(index, { endsOn: event.target.value });
                    }}
                  />
                  <TextField
                    label={t('thingsIOwn.coverage.policyRef')}
                    optional
                    maxLength={4}
                    autoComplete="off"
                    help={t('thingsIOwn.coverage.policyRefHelp')}
                    error={errors[coverageErrorKey(index, 'policyRef')]}
                    value={draft.policyRef}
                    onChange={(event) => {
                      setCoverage(index, { policyRef: event.target.value });
                    }}
                  />
                  <MoneyField
                    label={t('thingsIOwn.coverage.cost')}
                    optional
                    currency={values.currency || null}
                    help={t('thingsIOwn.coverage.costHelp')}
                    error={errors[coverageErrorKey(index, 'cost')]}
                    value={draft.cost}
                    onChange={(event) => {
                      setCoverage(index, { cost: event.target.value });
                    }}
                  />
                </div>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setValues((current) => ({
                      ...current,
                      coverages: current.coverages.filter((_, at) => at !== index),
                    }));
                    setErrors({});
                  }}
                >
                  <Icon name="trash" className="size-4" />
                  {t('thingsIOwn.coverage.removeDraft', { count: index + 1 })}
                </Button>
              </fieldset>
            ))}
            {values.coverages.length < MAX_COVERAGES ? (
              <Button
                variant="secondary"
                size="sm"
                onClick={() => {
                  setValues((current) => ({
                    ...current,
                    coverages: [
                      ...current.coverages,
                      {
                        key: crypto.randomUUID(),
                        kind: 'extended_warranty',
                        provider: '',
                        endsOn: '',
                        policyRef: '',
                        cost: '',
                      },
                    ],
                  }));
                }}
              >
                <Icon name="plus" className="size-4" />
                {t('thingsIOwn.coverage.addDraft')}
              </Button>
            ) : null}
          </div>
        ) : null}
      </fieldset>

      <fieldset className="space-y-5 rounded-lg bg-surface-muted p-4" disabled={submitting}>
        <legend className="float-start w-full text-base font-bold text-fg [&+*]:clear-both">
          {t('thingsIOwn.form.usageTitle')}
        </legend>
        <RadioGroup<ItemFormValues['usageMethod']>
          legend={t('thingsIOwn.form.usageMethod')}
          variant="cards"
          value={values.usageMethod}
          onChange={(value) => {
            set('usageMethod', value);
          }}
          options={[
            {
              value: 'none',
              label: t('thingsIOwn.usage.method.none'),
              description: t('thingsIOwn.usage.methodHelp.none'),
            },
            ...USAGE_METHODS.map((method) => ({
              value: method,
              label: t(usageMethodLabel[method]),
              description: t(usageMethodHelp[method]),
            })),
          ]}
        />
        {values.usageMethod === 'estimated' ? (
          <div className="grid gap-4 sm:grid-cols-2">
            <TextField
              label={t('thingsIOwn.form.estimateCount')}
              inputMode="numeric"
              help={t('thingsIOwn.form.estimateHelp')}
              error={errors.estimateCount}
              value={values.estimateCount}
              onChange={(event) => {
                set('estimateCount', event.target.value);
              }}
            />
            <Select
              label={t('thingsIOwn.form.estimatePeriod')}
              options={USAGE_PERIODS.map((period) => ({
                value: period,
                label: t(usagePeriodLabel[period]),
              }))}
              value={values.estimatePeriod}
              onChange={(event) => {
                const period = USAGE_PERIODS.find((value) => value === event.target.value);
                if (period) set('estimatePeriod', period);
              }}
            />
          </div>
        ) : null}
        {values.usageMethod === 'readings' ? (
          <RadioGroup
            legend={t('thingsIOwn.form.usageUnit')}
            value={values.usageUnit}
            onChange={(value) => {
              set('usageUnit', value);
            }}
            options={USAGE_UNITS.map((unit) => ({ value: unit, label: t(usageUnitLabel[unit]) }))}
          />
        ) : null}
      </fieldset>

      {mode === 'create' ? (
        <fieldset className="space-y-5 rounded-lg bg-surface-muted p-4" disabled={submitting}>
          <legend className="float-start w-full text-base font-bold text-fg [&+*]:clear-both">
            {t('thingsIOwn.form.filesTitle')}
          </legend>
          <div className="space-y-3">
            <h2 className="text-sm font-semibold text-fg">{t('thingsIOwn.form.photos')}</h2>
            {photos.length > 0 ? (
              <ul className="space-y-1 text-sm text-fg">
                {photos.map((document) => (
                  <li key={document.fileId} className="flex flex-wrap items-center gap-2">
                    <Icon name="image" className="size-4 text-fg-muted" />
                    <span className="break-all">{document.filename}</span>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        set(
                          'documents',
                          values.documents.filter((other) => other.fileId !== document.fileId),
                        );
                      }}
                    >
                      {t('thingsIOwn.form.removeFile', { name: document.filename })}
                    </Button>
                  </li>
                ))}
              </ul>
            ) : null}
            <UploadButton
              purpose="owned_item_photo"
              label={t('thingsIOwn.form.addPhoto')}
              help={t('thingsIOwn.form.photoHelp')}
              disabled={documentsFull}
              onBusyChange={(value) => {
                busy(value ? 1 : -1);
              }}
              onUploaded={(file) => {
                setValues((current) => ({
                  ...current,
                  documents: [
                    ...current.documents,
                    {
                      fileId: file.id,
                      kind: 'photo',
                      filename: file.original_filename ?? t('thingsIOwn.form.unnamedFile'),
                    },
                  ],
                }));
              }}
            />
          </div>
          <div className="space-y-3">
            <h2 className="text-sm font-semibold text-fg">{t('thingsIOwn.form.papers')}</h2>
            {papers.length > 0 ? (
              <ul className="space-y-1 text-sm text-fg">
                {papers.map((document) => (
                  <li key={document.fileId} className="flex flex-wrap items-center gap-2">
                    <Icon name="file-text" className="size-4 text-fg-muted" />
                    <span className="break-all">
                      {t(documentKindLabel[document.kind])}: {document.filename}
                    </span>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        set(
                          'documents',
                          values.documents.filter((other) => other.fileId !== document.fileId),
                        );
                      }}
                    >
                      {t('thingsIOwn.form.removeFile', { name: document.filename })}
                    </Button>
                  </li>
                ))}
              </ul>
            ) : null}
            <Select
              label={t('thingsIOwn.form.paperKind')}
              options={PAPER_KINDS.map((kind) => ({
                value: kind,
                label: t(documentKindLabel[kind]),
              }))}
              value={paperKind}
              onChange={(event) => {
                const kind = PAPER_KINDS.find((value) => value === event.target.value);
                if (kind) setPaperKind(kind);
              }}
            />
            <UploadButton
              purpose="owned_item_document"
              label={t('thingsIOwn.form.addPaper')}
              help={t('thingsIOwn.form.paperHelp')}
              disabled={documentsFull}
              onBusyChange={(value) => {
                busy(value ? 1 : -1);
              }}
              onUploaded={(file) => {
                setValues((current) => ({
                  ...current,
                  documents: [
                    ...current.documents,
                    {
                      fileId: file.id,
                      kind: paperKind,
                      filename: file.original_filename ?? t('thingsIOwn.form.unnamedFile'),
                    },
                  ],
                }));
              }}
            />
          </div>
        </fieldset>
      ) : null}

      <fieldset className="space-y-5" disabled={submitting}>
        <legend className="text-base font-semibold text-fg">
          {t('thingsIOwn.form.moreTitle')}
        </legend>
        <div className="grid gap-5 sm:grid-cols-2">
          <MoneyField
            label={t('thingsIOwn.form.currentValue')}
            optional
            currency={values.currency || null}
            help={t('thingsIOwn.form.currentValueHelp')}
            error={errors.currentValue}
            value={values.currentValue}
            onChange={(event) => {
              set('currentValue', event.target.value);
            }}
          />
          <TextField
            label={t('thingsIOwn.form.depreciationYears')}
            optional
            inputMode="numeric"
            help={t('thingsIOwn.form.depreciationHelp')}
            error={errors.depreciationYears}
            value={values.depreciationYears}
            onChange={(event) => {
              set('depreciationYears', event.target.value);
            }}
          />
        </div>
        <TextArea
          label={t('thingsIOwn.form.notes')}
          optional
          maxLength={NOTES_MAX}
          help={t('thingsIOwn.form.notesHelp')}
          error={errors.notes}
          value={values.notes}
          onChange={(event) => {
            set('notes', event.target.value);
          }}
        />
      </fieldset>

      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        {secondaryAction}
        <Button type="submit" loading={submitting} disabled={uploads > 0}>
          {submitLabel}
        </Button>
      </div>
    </form>
  );
}
