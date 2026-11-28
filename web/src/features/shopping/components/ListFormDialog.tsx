import { type SyntheticEvent, useState } from 'react';
import { useNavigate } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { shoppingListPath } from '@/shared/config/paths';
import { currencyOptions, useCurrencies } from '@/shared/currency/api';
import { useCategories, usePreferences } from '@/shared/finance/reference';
import { useI18n, useT } from '@/shared/i18n/I18nContext';
import { shoppingApi, useBudgetChoices, useListMutation, useUsuals } from '../api';
import { shoppingErrorMessage } from '../errors';
import type {
  ShoppingList,
  ShoppingListDetail,
  ShoppingListInput,
  ShoppingListPatch,
} from '../types';

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Edit this list's settings (the owner); create a new list when absent. */
  list?: ShoppingList;
}

/** Create a list (empty or from usuals) or change a list's settings. */
export function ListFormDialog({ open, onOpenChange, list }: Props) {
  const t = useT();
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={list ? t('shopping.form.editTitle') : t('shopping.form.createTitle')}
      size="lg"
    >
      {open ? (
        <ListForm
          list={list}
          onDone={() => {
            onOpenChange(false);
          }}
        />
      ) : null}
    </Dialog>
  );
}

function ListForm({ list, onDone }: { list?: ShoppingList; onDone: () => void }) {
  const t = useT();
  const { formatLocale } = useI18n();
  const toast = useToast();
  const navigate = useNavigate();
  const idempotency = useIdempotencyKey();
  const preferences = usePreferences();
  const currencies = useCurrencies();
  const categories = useCategories();
  const budgets = useBudgetChoices();
  const usuals = useUsuals(!list);
  const [name, setName] = useState(list?.name ?? '');
  const [store, setStore] = useState(list?.store ?? '');
  const [planned, setPlanned] = useState(list?.planned_on ?? '');
  const [currency, setCurrency] = useState(list?.currency ?? '');
  const [budgetId, setBudgetId] = useState(list?.budget_id ?? '');
  const [categoryId, setCategoryId] = useState(list?.category_id ?? '');
  const [isUsuals, setIsUsuals] = useState(list?.is_usuals ?? false);
  const [fromId, setFromId] = useState('');
  const [nameError, setNameError] = useState<string | undefined>();
  const chosenCurrency = currency || preferences.data?.base_currency || 'INR';

  const save = useListMutation((body: { create?: ShoppingListInput; patch?: ShoppingListPatch }) =>
    body.patch && list
      ? shoppingApi.update(list.id, body.patch)
      : shoppingApi.create(body.create ?? {}, idempotency.key),
  );

  const onSubmit = (event: SyntheticEvent) => {
    event.preventDefault();
    if (save.isPending) return;
    if (!name.trim() && !fromId) {
      setNameError(t('shopping.form.nameRequired'));
      return;
    }
    setNameError(undefined);
    const done = (detail: ShoppingListDetail) => {
      toast.show({ tone: 'success', title: list ? t('shopping.form.saved') : detail.list.name });
      onDone();
      if (!list) {
        idempotency.renew();
        void navigate(shoppingListPath(detail.list.id));
      }
    };
    if (list) {
      const patch: ShoppingListPatch = { version: list.version };
      const clear: NonNullable<ShoppingListPatch['clear']> = [];
      if (name.trim() !== list.name) patch.name = name.trim();
      if (store.trim() !== (list.store ?? '')) patch.store = store.trim();
      if (planned !== (list.planned_on ?? '')) {
        if (planned) patch.planned_on = planned;
        else clear.push('planned_on');
      }
      if (currency && currency !== list.currency) patch.currency = currency;
      if (budgetId !== (list.budget_id ?? '')) {
        if (budgetId) patch.budget_id = budgetId;
        else clear.push('budget_id');
      }
      if (categoryId !== (list.category_id ?? '')) {
        if (categoryId) patch.category_id = categoryId;
        else clear.push('category_id');
      }
      if (isUsuals !== list.is_usuals) patch.is_usuals = isUsuals;
      if (clear.length) patch.clear = clear;
      save.mutate({ patch }, { onSuccess: done });
      return;
    }
    const create: ShoppingListInput = {
      ...(name.trim() ? { name: name.trim() } : {}),
      ...(store.trim() ? { store: store.trim() } : {}),
      ...(planned ? { planned_on: planned } : {}),
      ...(budgetId ? { budget_id: budgetId } : {}),
      ...(categoryId ? { category_id: categoryId } : {}),
      ...(isUsuals ? { is_usuals: true } : {}),
      ...(fromId
        ? { from_list_id: fromId, from_mode: 'usuals' as const }
        : { currency: chosenCurrency }),
    };
    save.mutate({ create }, { onSuccess: done });
  };

  const usualOptions = (usuals.data ?? []).map((item) => ({ value: item.id, label: item.name }));
  const expenseCategories = (categories.data ?? []).filter(
    (category) => category.kind !== 'income' && category.status === 'active',
  );

  return (
    <form onSubmit={onSubmit} noValidate className="space-y-4">
      {!list && usualOptions.length > 0 ? (
        <Select
          label={t('shopping.form.fromUsuals')}
          value={fromId}
          onChange={(event) => {
            setFromId(event.target.value);
          }}
          options={[{ value: '', label: t('shopping.form.fromUsualsNone') }, ...usualOptions]}
        />
      ) : null}
      <TextField
        label={t('shopping.form.name')}
        value={name}
        maxLength={120}
        required={!fromId}
        error={nameError}
        onChange={(event) => {
          setName(event.target.value);
        }}
      />
      <TextField
        label={t('shopping.form.store')}
        help={t('shopping.form.storeHelp')}
        value={store}
        maxLength={120}
        optional
        onChange={(event) => {
          setStore(event.target.value);
        }}
      />
      <TextField
        label={t('shopping.form.planned')}
        type="date"
        value={planned}
        optional
        onChange={(event) => {
          setPlanned(event.target.value);
        }}
      />
      {!fromId ? (
        <Select
          label={t('shopping.form.currency')}
          value={currency || chosenCurrency}
          onChange={(event) => {
            setCurrency(event.target.value);
          }}
          options={currencyOptions(currencies.data, formatLocale, list?.currency ?? chosenCurrency)}
        />
      ) : null}
      <Select
        label={t('shopping.form.budget')}
        help={t('shopping.form.budgetHelp')}
        value={budgetId}
        optional
        onChange={(event) => {
          setBudgetId(event.target.value);
        }}
        options={[
          { value: '', label: t('shopping.form.budgetNone') },
          ...(budgets.data ?? []).map((budget) => ({
            value: budget.id,
            label: `${budget.name} (${budget.currency})`,
          })),
        ]}
      />
      <Select
        label={t('shopping.form.category')}
        value={categoryId}
        optional
        onChange={(event) => {
          setCategoryId(event.target.value);
        }}
        options={[
          { value: '', label: t('shopping.form.categoryNone') },
          ...expenseCategories.map((category) => ({ value: category.id, label: category.name })),
        ]}
      />
      <Checkbox
        label={t('shopping.form.usuals')}
        checked={isUsuals}
        onChange={(event) => {
          setIsUsuals(event.target.checked);
        }}
      />
      {save.isError ? (
        <Alert tone="danger">{shoppingErrorMessage(save.error, t, formatLocale)}</Alert>
      ) : null}
      <div className="flex flex-wrap gap-3">
        <Button type="submit" loading={save.isPending}>
          {list ? t('shopping.form.save') : t('shopping.form.create')}
        </Button>
        <Button variant="ghost" onClick={onDone}>
          {t('common.cancel')}
        </Button>
      </div>
    </form>
  );
}
