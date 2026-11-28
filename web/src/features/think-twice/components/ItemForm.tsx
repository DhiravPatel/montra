import { zodResolver } from '@hookform/resolvers/zod';
import { type ReactNode, useMemo, useState } from 'react';
import { Controller, useForm, useWatch } from 'react-hook-form';
import { z } from 'zod';
import { hasErrorCode } from '@/shared/api/errors';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select, type SelectOption } from '@/shared/components/Select';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { currencyOptions, exponentFor, useCurrencies } from '@/shared/currency/api';
import { categoryOptions } from '@/shared/finance/options';
import { useCategories } from '@/shared/finance/reference';
import { applyServerErrors } from '@/shared/forms/applyServerErrors';
import { checkAmount } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useDebouncedValue } from '@/shared/hooks/useDebouncedValue';
import { useNow } from '@/shared/hooks/useNow';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { Translate } from '@/shared/i18n/types';
import { useWaitPreview } from '../api';
import { isHttpsLink } from '../formValues';
import { thinkTwiceCode, thinkTwiceErrorMessage } from '../errors';
import { formatDecideAt, formatWaitHours, waitChoices } from '../wait';
import { PhotoField } from './PhotoField';
import { WaitPreview } from './WaitPreview';

export interface ItemFormValues {
  name: string;
  currency: string;
  price: string;
  categoryId: string;
  merchant: string;
  link: string;
  reason: string;
  photoFileId: string;
  /** 'rule' (the rule's wait) or a number of hours (create only). */
  wait: string;
}

/** What the page sends: the validated values with the exact price and the chosen wait. */
export interface ItemFormResult {
  values: ItemFormValues;
  /** Canonical decimal (e.g. "12999.00"). */
  price: string;
  /** 0: the rule's wait (create only). */
  waitHours: number;
  confirmShorter: boolean;
}

function buildSchema(t: Translate, locale: string, exponent: (currency: string) => number) {
  return z
    .object({
      name: z
        .string()
        .trim()
        .min(1, { error: t('thinkTwice.form.nameRequired') })
        .max(120, { error: t('validation.maxLength', { max: 120 }) }),
      currency: z.string().regex(/^[A-Z]{3}$/, { error: t('validation.currencyRequired') }),
      price: z.string(),
      categoryId: z.string(),
      merchant: z
        .string()
        .trim()
        .max(120, { error: t('validation.maxLength', { max: 120 }) }),
      link: z
        .string()
        .trim()
        .max(2048, { error: t('validation.maxLength', { max: 2048 }) })
        .refine(isHttpsLink, { error: t('thinkTwice.form.linkHttps') }),
      reason: z
        .string()
        .trim()
        .max(1000, { error: t('validation.maxLength', { max: 1000 }) }),
      photoFileId: z.string(),
      wait: z.string(),
    })
    .superRefine((values, ctx) => {
      checkAmount(ctx, {
        value: values.price,
        path: 'price',
        locale,
        currency: values.currency,
        exponent: exponent(values.currency),
        t,
      });
    });
}

/** API field (without `body.`) -> form field. */
const serverFields = {
  name: 'name',
  price: 'price',
  currency: 'currency',
  link_url: 'link',
  merchant_name: 'merchant',
  category_id: 'categoryId',
  reason: 'reason',
  photo_file_id: 'photoFileId',
  wait_hours: 'wait',
} as const;

interface ItemFormProps {
  mode: 'create' | 'edit';
  initialValues: ItemFormValues;
  /** Edit: the item's category name, kept as a choice even when archived. */
  categoryName?: string | undefined;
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
      ? { title: t('thinkTwice.form.categoriesError'), query: categories }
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

function ItemFormInner({
  mode,
  initialValues,
  categoryName,
  onSubmit,
  onError,
  submitLabel,
  secondaryAction,
}: ItemFormProps) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const currencies = useCurrencies();
  const categories = useCategories();
  const [formError, setFormError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [shorter, setShorter] = useState<ItemFormResult | null>(null);

  const schema = useMemo(
    () => buildSchema(t, formatLocale, (code) => exponentFor(currencies.data, code)),
    [t, formatLocale, currencies.data],
  );
  const form = useForm<ItemFormValues, unknown, ItemFormValues>({
    resolver: zodResolver(schema),
    defaultValues: initialValues,
  });
  const [currency, price, categoryId, name, wait] = useWatch({
    control: form.control,
    name: ['currency', 'price', 'categoryId', 'name', 'wait'],
  });

  // The live wait preview (create only): debounced while the person types.
  const exponent = exponentFor(currencies.data, currency);
  const canonical = normalizeDecimalInput(price, formatLocale, { exponent });
  const typed = useDebouncedValue(
    canonical.ok && /^[A-Z]{3}$/.test(currency)
      ? { price: canonical.value, currency, categoryId }
      : null,
    400,
  );
  const preview = useWaitPreview(mode === 'create' ? typed : null);
  const ruleHours = preview.data?.rule_hours;
  const noRate = mode === 'create' && preview.data !== undefined && ruleHours === undefined;

  const categoryChoices: SelectOption[] = categoryOptions(
    categories.data ?? [],
    t,
    formatLocale,
    (category) => category.kind !== 'income' && category.status === 'active',
  );
  if (
    initialValues.categoryId &&
    !categoryChoices.some((o) => o.value === initialValues.categoryId)
  ) {
    categoryChoices.push({
      value: initialValues.categoryId,
      label: categoryName ?? t('thinkTwice.form.categoryUnavailable'),
    });
  }
  const chosenCategory = categoryChoices.find((option) => option.value === categoryId)?.label;

  const waitOptions: SelectOption[] = [
    ...(noRate
      ? []
      : [
          {
            value: 'rule',
            label:
              ruleHours !== undefined
                ? t('thinkTwice.form.waitRule', { wait: formatWaitHours(t, ruleHours) })
                : t('thinkTwice.form.waitRuleUnknown'),
          },
        ]),
    ...waitChoices(ruleHours).map((hours) => ({
      value: String(hours),
      label:
        ruleHours !== undefined && hours < ruleHours
          ? t('thinkTwice.form.waitShorter', { wait: formatWaitHours(t, hours) })
          : formatWaitHours(t, hours),
    })),
  ];
  const now = useNow();
  const chosenHours = wait === 'rule' || wait === '' ? null : Number(wait);
  const chosenEnd =
    chosenHours !== null && Number.isFinite(chosenHours)
      ? new Date(now + chosenHours * 3_600_000)
      : null;

  const send = async (result: ItemFormResult) => {
    setFormError(null);
    setSubmitting(true);
    try {
      await onSubmit(result);
    } catch (error) {
      if (onError?.(error)) return;
      const code = thinkTwiceCode(error);
      if (code === 'shorter_wait_needs_confirmation' && !result.confirmShorter) {
        setShorter(result);
      } else if (code === 'wait_required_no_rate') {
        form.setError(
          'wait',
          { type: 'server', message: t('thinkTwice.errors.waitRequired') },
          { shouldFocus: true },
        );
      } else if (hasErrorCode(error, 'VALIDATION_ERROR')) {
        const rest = applyServerErrors(error, form.setError, serverFields);
        setFormError(
          rest.length > 0
            ? rest.join(' ')
            : error.details.length === 0
              ? t('errors.VALIDATION_ERROR')
              : null,
        );
      } else {
        setFormError(thinkTwiceErrorMessage(error, t));
      }
    } finally {
      setSubmitting(false);
    }
  };

  const onValid = form.handleSubmit(async (values) => {
    if (submitting || uploading) return;
    const exact = normalizeDecimalInput(values.price, formatLocale, {
      exponent: exponentFor(currencies.data, values.currency),
    });
    if (!exact.ok) return;
    let waitHours = 0;
    if (mode === 'create') {
      if (values.wait === '' || (values.wait === 'rule' && noRate)) {
        form.setError(
          'wait',
          { type: 'manual', message: t('thinkTwice.form.waitRequired') },
          { shouldFocus: true },
        );
        return;
      }
      waitHours = values.wait === 'rule' ? 0 : Number(values.wait);
    }
    const result: ItemFormResult = { values, price: exact.value, waitHours, confirmShorter: false };
    // Shorter than the rule needs an explicit confirmation (spec §4.5 A).
    if (waitHours > 0 && ruleHours !== undefined && waitHours < ruleHours) {
      setShorter(result);
      return;
    }
    await send(result);
  });

  const { errors } = form.formState;

  return (
    <form onSubmit={onValid} noValidate className="space-y-6">
      <FormAlert message={formError} />
      <TextField
        label={t('thinkTwice.form.name')}
        help={t('thinkTwice.form.nameHelp')}
        maxLength={120}
        autoComplete="off"
        error={errors.name?.message}
        {...form.register('name')}
      />
      <div className="grid gap-5 sm:grid-cols-2">
        <Select
          label={t('thinkTwice.form.currency')}
          options={currencyOptions(currencies.data, formatLocale, initialValues.currency)}
          disabled={mode === 'edit'}
          help={mode === 'edit' ? t('thinkTwice.form.currencyLocked') : undefined}
          error={errors.currency?.message}
          {...form.register('currency')}
        />
        <MoneyField
          label={t('thinkTwice.form.price')}
          currency={currency || null}
          help={mode === 'edit' ? t('thinkTwice.form.priceHistoryHelp') : undefined}
          error={errors.price?.message}
          {...form.register('price')}
        />
      </div>
      <Select
        label={t('thinkTwice.form.category')}
        optional
        placeholder={t('common.none')}
        options={categoryChoices}
        help={
          mode === 'edit'
            ? t('thinkTwice.form.categoryEditHelp')
            : t('thinkTwice.form.categoryHelp')
        }
        error={errors.categoryId?.message}
        {...form.register('categoryId')}
      />
      <TextArea
        label={t('thinkTwice.form.reason')}
        optional
        maxLength={1000}
        help={t('thinkTwice.form.reasonHelp')}
        error={errors.reason?.message}
        {...form.register('reason')}
      />
      <div className="grid gap-5 sm:grid-cols-2">
        <TextField
          label={t('thinkTwice.form.merchant')}
          optional
          maxLength={120}
          autoComplete="off"
          help={t('thinkTwice.form.merchantHelp')}
          error={errors.merchant?.message}
          {...form.register('merchant')}
        />
        <TextField
          label={t('thinkTwice.form.link')}
          optional
          type="url"
          inputMode="url"
          maxLength={2048}
          autoComplete="off"
          placeholder="https://"
          help={t('thinkTwice.form.linkHelp')}
          error={errors.link?.message}
          {...form.register('link')}
        />
      </div>
      <Controller
        control={form.control}
        name="photoFileId"
        render={({ field }) => (
          <PhotoField
            value={field.value}
            onChange={field.onChange}
            name={name}
            onBusyChange={setUploading}
          />
        )}
      />

      {mode === 'create' ? (
        <fieldset className="space-y-4 rounded-lg bg-surface-muted p-4">
          <legend className="float-start w-full text-sm font-bold text-fg [&+*]:clear-both">
            {t('thinkTwice.form.waitTitle')}
          </legend>
          <WaitPreview
            preview={preview.data}
            hasPrice={typed !== null}
            loading={preview.isFetching}
            failed={preview.isError}
            onRetry={() => {
              void preview.refetch();
            }}
            itemCurrency={currency}
            categoryName={chosenCategory}
          />
          <Select
            label={t('thinkTwice.form.wait')}
            placeholder={noRate ? t('thinkTwice.form.waitPlaceholder') : undefined}
            options={waitOptions}
            help={noRate ? t('thinkTwice.form.waitNoRateHelp') : t('thinkTwice.form.waitHelp')}
            error={errors.wait?.message}
            {...form.register('wait')}
          />
          {chosenEnd ? (
            <p className="text-sm text-fg" aria-live="polite">
              {t('thinkTwice.preview.decideOn', {
                date: formatDecideAt(chosenEnd, formatLocale, user.timezone),
              })}
            </p>
          ) : null}
        </fieldset>
      ) : null}

      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        {secondaryAction}
        <Button type="submit" loading={submitting} disabled={uploading}>
          {submitLabel}
        </Button>
      </div>
      <ConfirmDialog
        open={shorter !== null}
        onOpenChange={(open) => {
          if (!open) setShorter(null);
        }}
        tone="primary"
        title={t('thinkTwice.shorter.title')}
        description={
          shorter && ruleHours !== undefined
            ? t('thinkTwice.shorter.body', {
                wait: formatWaitHours(t, shorter.waitHours),
                rule: formatWaitHours(t, ruleHours),
              })
            : t('thinkTwice.shorter.bodyGeneric')
        }
        confirmLabel={t('thinkTwice.shorter.confirm')}
        cancelLabel={t('thinkTwice.shorter.keep')}
        pending={submitting}
        onConfirm={() => {
          if (!shorter) return;
          const confirmed = { ...shorter, confirmShorter: true };
          setShorter(null);
          void send(confirmed);
        }}
      />
    </form>
  );
}
