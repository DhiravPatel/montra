import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useMemo, useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { categoryFitsType } from '@/shared/finance/categories';
import { invalidateFinance } from '@/shared/finance/keys';
import { accountGroups, categoryOptions, paymentMethodOptions } from '@/shared/finance/options';
import {
  useAccounts,
  useCategories,
  usePaymentMethods,
  useTags,
  writableAccounts,
} from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { compareDecimal, decimalToInput, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { quickAddApi } from '../api';
import { isStale, quickAddErrorMessage, quickAddFieldErrors } from '../errors';
import { hasProblem, typeLabel } from '../labels';
import { NAME_MAX, runeLength } from '../text';
import type {
  QuickAddTemplate,
  QuickAddTemplateInput,
  QuickAddTemplatePatch,
  QuickAddType,
} from '../types';

interface Values {
  type: QuickAddType;
  name: string;
  accountId: string;
  toAccountId: string;
  categoryId: string;
  merchant: string;
  paymentMethodId: string;
  tagIds: string[];
  description: string;
  notes: string;
  amount: string;
}

function initialValues(template: QuickAddTemplate | null, locale: string): Values {
  if (!template) {
    return {
      type: 'expense',
      name: '',
      accountId: '',
      toAccountId: '',
      categoryId: '',
      merchant: '',
      paymentMethodId: '',
      tagIds: [],
      description: '',
      notes: '',
      amount: '',
    };
  }
  // The API leaves out references that can no longer be used; an archived
  // account must be chosen again.
  return {
    type: template.type,
    name: template.name,
    accountId: hasProblem(template, 'account') ? '' : template.account.id,
    toAccountId:
      template.to_account && !hasProblem(template, 'to_account') ? template.to_account.id : '',
    categoryId: template.category?.id ?? '',
    merchant: template.merchant?.name ?? '',
    paymentMethodId: template.payment_method?.id ?? '',
    tagIds: template.tags.map((tag) => tag.id),
    description: template.description ?? '',
    notes: template.notes ?? '',
    amount: template.amount ? decimalToInput(template.amount.amount, locale) : '',
  };
}

interface TemplateFormDialogProps {
  /** null creates a template. */
  template: QuickAddTemplate | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The template changed elsewhere (VERSION_CONFLICT): the page reloads it. */
  onStale?: () => void;
}

/** Create or edit a template (one column, labels above fields). */
export function TemplateFormDialog(props: TemplateFormDialogProps) {
  const { t } = useI18n();
  const queries = [useAccounts(), useCategories(), useTags(), usePaymentMethods(), useCurrencies()];
  const failed = queries.find((query) => query.isError);
  const title = props.template ? t('quickAdd.form.editTitle') : t('quickAdd.form.createTitle');
  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange} title={title} size="lg">
      {failed ? (
        <ErrorState
          title={t('quickAdd.form.loadFailed')}
          error={failed.error}
          onRetry={() => {
            for (const query of queries) if (query.isError) void query.refetch();
          }}
        />
      ) : queries.some((query) => query.isPending) ? (
        <LoadingState label={t('quickAdd.form.loading')} />
      ) : (
        <TemplateForm {...props} />
      )}
    </Dialog>
  );
}

function TemplateForm({ template, onOpenChange, onStale }: TemplateFormDialogProps) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const accounts = useAccounts();
  const categories = useCategories();
  const tags = useTags();
  const methods = usePaymentMethods();
  const currencies = useCurrencies();
  const [values, setValues] = useState(() => initialValues(template, formatLocale));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const set = <K extends keyof Values>(key: K, value: Values[K]) => {
    setValues((current) => ({ ...current, [key]: value }));
  };

  const writable = useMemo(() => writableAccounts(accounts.data), [accounts.data]);
  const account = writable.find((item) => item.id === values.accountId);
  const currency = account?.currency ?? template?.currency ?? null;
  const transfer = values.type === 'transfer';
  const categoryChoices = categoryOptions(categories.data ?? [], t, formatLocale, (category) =>
    categoryFitsType(category, values.type),
  );
  const activeTags = (tags.data ?? []).filter((tag) => !tag.archived_at);

  const mutation = useMutation({
    mutationFn: (body: { create?: QuickAddTemplateInput; patch?: QuickAddTemplatePatch }) =>
      body.create
        ? quickAddApi.create(body.create, idempotency.key)
        : quickAddApi.update(template?.id ?? '', body.patch ?? { version: 0 }),
    onSuccess: () => {
      idempotency.renew();
      void invalidateFinance(queryClient);
    },
  });

  const validate = (): { amount: string | null } | null => {
    const next: Record<string, string> = {};
    const name = values.name.trim();
    if (!name) next.name = t('quickAdd.form.nameRequired');
    else if (runeLength(name) > NAME_MAX) next.name = t('validation.maxLength', { max: NAME_MAX });
    if (!values.accountId) next.accountId = t('quickAdd.form.accountRequired');
    if (transfer && !values.toAccountId) next.toAccountId = t('quickAdd.form.toAccountRequired');
    if (transfer && values.toAccountId && values.toAccountId === values.accountId) {
      next.toAccountId = t('quickAdd.form.sameAccount');
    }
    let amount: string | null = null;
    if (values.amount.trim() !== '' && currency) {
      const exponent = exponentFor(currencies.data, currency);
      const result = normalizeDecimalInput(values.amount, formatLocale, { exponent });
      if (result.ok) amount = result.value;
      else next.amount = decimalIssueMessage(result.issue, t, currency, exponent);
    }
    setErrors(next);
    return Object.keys(next).length === 0 ? { amount } : null;
  };

  const build = (
    amount: string | null,
  ): { create?: QuickAddTemplateInput; patch?: QuickAddTemplatePatch } => {
    const merchant = values.merchant.trim();
    if (!template) {
      const body: QuickAddTemplateInput = {
        name: values.name.trim(),
        type: values.type,
        account_id: values.accountId,
      };
      if (transfer) body.to_account_id = values.toAccountId;
      else {
        if (values.categoryId) body.category_id = values.categoryId;
        if (merchant) body.merchant_name = merchant;
        if (values.paymentMethodId) body.payment_method_id = values.paymentMethodId;
        if (values.tagIds.length > 0) body.tag_ids = values.tagIds;
      }
      if (values.description.trim()) body.description = values.description.trim();
      if (values.notes.trim()) body.notes = values.notes.trim();
      if (amount) body.amount = amount;
      return { create: body };
    }
    const patch: QuickAddTemplatePatch = { version: template.version };
    const clear: NonNullable<QuickAddTemplatePatch['clear']> = [];
    if (values.name.trim() !== template.name) patch.name = values.name.trim();
    if (values.accountId !== template.account.id || hasProblem(template, 'account'))
      patch.account_id = values.accountId;
    if (
      transfer &&
      (values.toAccountId !== template.to_account?.id || hasProblem(template, 'to_account'))
    ) {
      patch.to_account_id = values.toAccountId;
    }
    if (!transfer) {
      if (values.categoryId !== (template.category?.id ?? '') || hasProblem(template, 'category')) {
        if (values.categoryId) patch.category_id = values.categoryId;
        else clear.push('category_id');
      }
      if (merchant !== (template.merchant?.name ?? '') || hasProblem(template, 'merchant')) {
        if (merchant) patch.merchant_name = merchant;
        else clear.push('merchant_id');
      }
      if (
        values.paymentMethodId !== (template.payment_method?.id ?? '') ||
        hasProblem(template, 'payment_method')
      ) {
        if (values.paymentMethodId) patch.payment_method_id = values.paymentMethodId;
        else clear.push('payment_method_id');
      }
      const before = template.tags.map((tag) => tag.id);
      const sameTags =
        before.length === values.tagIds.length && before.every((id) => values.tagIds.includes(id));
      if (!sameTags || hasProblem(template, 'tags')) patch.tag_ids = values.tagIds;
    }
    if (values.description.trim() !== (template.description ?? ''))
      patch.description = values.description.trim();
    if (values.notes.trim() !== (template.notes ?? '')) patch.notes = values.notes.trim();
    const currencyChanged = account !== undefined && account.currency !== template.currency;
    if (amount === null && template.amount) clear.push('amount');
    else if (
      amount !== null &&
      (!template.amount || currencyChanged || compareDecimal(amount, template.amount.amount) !== 0)
    ) {
      patch.amount = amount;
    }
    if (clear.length > 0) patch.clear = clear;
    return { patch };
  };

  const submit = () => {
    if (mutation.isPending) return;
    const ok = validate();
    if (!ok) return;
    setFormError(null);
    mutation.mutate(build(ok.amount), {
      onSuccess: (saved) => {
        toast.show({
          tone: 'success',
          title: template
            ? t('quickAdd.form.updated', { name: saved.name })
            : t('quickAdd.form.created', { name: saved.name }),
        });
        onOpenChange(false);
      },
      onError: (failure) => {
        if (isStale(failure)) {
          setFormError(t('quickAdd.errors.changedElsewhere'));
          onStale?.();
          return;
        }
        const fields = quickAddFieldErrors(failure, t);
        const mapped: Record<string, string> = {};
        const names: Record<string, keyof Values> = {
          name: 'name',
          account_id: 'accountId',
          to_account_id: 'toAccountId',
          category_id: 'categoryId',
          merchant_id: 'merchant',
          merchant_name: 'merchant',
          payment_method_id: 'paymentMethodId',
          tag_ids: 'tagIds',
          description: 'description',
          notes: 'notes',
          amount: 'amount',
        };
        for (const [field, message] of Object.entries(fields)) {
          const key = names[field];
          if (key) mapped[key] = message;
        }
        setErrors(mapped);
        if (Object.keys(mapped).length === 0)
          setFormError(quickAddErrorMessage(failure, t, formatLocale));
      },
    });
  };

  return (
    <form
      noValidate
      className="space-y-5"
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
    >
      <FormAlert message={formError} />
      {template ? null : (
        <RadioGroup
          legend={t('quickAdd.form.type')}
          variant="segmented"
          value={values.type}
          onChange={(type) => {
            setValues((current) => ({ ...current, type, categoryId: '', toAccountId: '' }));
          }}
          options={(['expense', 'income', 'transfer'] as const).map((type) => ({
            value: type,
            label: t(typeLabel[type]),
          }))}
        />
      )}
      <TextField
        label={t('quickAdd.form.name')}
        help={t('quickAdd.form.nameHelp')}
        value={values.name}
        maxLength={80}
        error={errors.name}
        onChange={(event) => {
          set('name', event.target.value);
        }}
      />
      <Select
        label={transfer ? t('quickAdd.form.fromAccount') : t('quickAdd.form.account')}
        placeholder={t('quickAdd.form.chooseAccount')}
        groups={accountGroups(writable, t)}
        value={values.accountId}
        error={errors.accountId}
        onChange={(event) => {
          set('accountId', event.target.value);
        }}
      />
      {transfer ? (
        <Select
          label={t('quickAdd.form.toAccount')}
          placeholder={t('quickAdd.form.chooseAccount')}
          groups={accountGroups(
            writable.filter((item) => item.id !== values.accountId),
            t,
          )}
          value={values.toAccountId}
          error={errors.toAccountId}
          onChange={(event) => {
            set('toAccountId', event.target.value);
          }}
        />
      ) : (
        <>
          <Select
            label={t('quickAdd.form.category')}
            optional
            placeholder={t('quickAdd.form.noCategory')}
            options={categoryChoices}
            value={values.categoryId}
            error={errors.categoryId}
            onChange={(event) => {
              set('categoryId', event.target.value);
            }}
          />
          <TextField
            label={t('quickAdd.form.merchant')}
            optional
            value={values.merchant}
            maxLength={120}
            error={errors.merchant}
            onChange={(event) => {
              set('merchant', event.target.value);
            }}
          />
          <Select
            label={t('quickAdd.form.paymentMethod')}
            optional
            placeholder={t('quickAdd.form.noPaymentMethod')}
            options={paymentMethodOptions(methods.data ?? [], t)}
            value={values.paymentMethodId}
            error={errors.paymentMethodId}
            onChange={(event) => {
              set('paymentMethodId', event.target.value);
            }}
          />
          {activeTags.length > 0 ? (
            <fieldset className="space-y-2">
              <legend className="mb-1 text-sm font-semibold text-fg">
                {t('quickAdd.form.tags')}
              </legend>
              {activeTags.map((tag) => (
                <Checkbox
                  key={tag.id}
                  label={tag.name}
                  checked={values.tagIds.includes(tag.id)}
                  onChange={(event) => {
                    set(
                      'tagIds',
                      event.target.checked
                        ? [...values.tagIds, tag.id]
                        : values.tagIds.filter((id) => id !== tag.id),
                    );
                  }}
                />
              ))}
              {errors.tagIds ? <p className="text-sm text-danger">{errors.tagIds}</p> : null}
            </fieldset>
          ) : null}
        </>
      )}
      <MoneyField
        label={transfer ? t('quickAdd.form.amountSent') : t('quickAdd.form.amount')}
        optional
        currency={currency}
        help={t('quickAdd.form.amountHelp')}
        value={values.amount}
        error={errors.amount}
        onChange={(event) => {
          set('amount', event.target.value);
        }}
      />
      <TextField
        label={t('quickAdd.form.description')}
        optional
        value={values.description}
        maxLength={500}
        error={errors.description}
        onChange={(event) => {
          set('description', event.target.value);
        }}
      />
      <TextArea
        label={t('quickAdd.form.notes')}
        optional
        value={values.notes}
        maxLength={4000}
        error={errors.notes}
        onChange={(event) => {
          set('notes', event.target.value);
        }}
      />
      <div className="flex flex-wrap gap-3">
        <Button type="submit" loading={mutation.isPending}>
          {template ? t('quickAdd.form.save') : t('quickAdd.form.create')}
        </Button>
        <Button
          type="button"
          variant="ghost"
          onClick={() => {
            onOpenChange(false);
          }}
        >
          {t('common.cancel')}
        </Button>
      </div>
    </form>
  );
}
