import { type SyntheticEvent, useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Disclosure } from '@/shared/components/Disclosure';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useDebouncedValue } from '@/shared/hooks/useDebouncedValue';
import { useI18n, useT } from '@/shared/i18n/I18nContext';
import { useAmountParser } from '../amount';
import { shoppingApi, useListMutation, useSuggestions } from '../api';
import { shoppingErrorMessage } from '../errors';
import { unitLabel } from '../labels';
import { type ShoppingItemInput, type ShoppingUnit, UNITS } from '../types';

interface Picked {
  productId: string;
  productName: string;
}

/** Quick add from the bottom of the list, with suggestions from your Price Book and earlier lists. */
export function AddItemForm({ listId, currency }: { listId: string; currency: string }) {
  const t = useT();
  const { formatLocale } = useI18n();
  const toast = useToast();
  const idempotency = useIdempotencyKey();
  const parseAmount = useAmountParser(currency);
  const [name, setName] = useState('');
  const [quantity, setQuantity] = useState('');
  const [unit, setUnit] = useState<ShoppingUnit | ''>('');
  const [note, setNote] = useState('');
  const [estimate, setEstimate] = useState('');
  const [picked, setPicked] = useState<Picked | null>(null);
  const [errors, setErrors] = useState<{ name?: string; estimate?: string }>({});
  const q = useDebouncedValue(name.trim(), 250);
  const suggestions = useSuggestions(picked ? '' : q);
  const add = useListMutation((body: ShoppingItemInput) =>
    shoppingApi.addItem(listId, body, idempotency.key),
  );

  const reset = () => {
    setName('');
    setQuantity('');
    setUnit('');
    setNote('');
    setEstimate('');
    setPicked(null);
    setErrors({});
  };

  const onSubmit = (event: SyntheticEvent) => {
    event.preventDefault();
    if (add.isPending) return;
    const next: typeof errors = {};
    if (!name.trim()) next.name = t('shopping.add.nameRequired');
    const amount = parseAmount(estimate);
    if (amount.invalid) next.estimate = t('shopping.errors.amountInvalid');
    setErrors(next);
    if (next.name || next.estimate) return;
    const body: ShoppingItemInput = {
      name: name.trim(),
      ...(quantity.trim() ? { quantity: quantity.trim() } : {}),
      ...(unit ? { unit } : {}),
      ...(note.trim() ? { note: note.trim() } : {}),
      ...(picked ? { product_id: picked.productId } : {}),
      ...(amount.value ? { estimate: amount.value } : {}),
    };
    add.mutate(body, {
      onSuccess: () => {
        toast.show({ tone: 'success', title: t('shopping.add.added', { name: body.name }) });
        idempotency.renew();
        reset();
      },
    });
  };

  const products = picked ? [] : (suggestions.data?.products ?? []).slice(0, 5);
  const earlier = picked ? [] : (suggestions.data?.items ?? []).slice(0, 5);

  return (
    <form onSubmit={onSubmit} noValidate className="space-y-3" aria-label={t('shopping.add.title')}>
      <div className="flex flex-wrap items-end gap-3">
        <TextField
          className="min-w-40 flex-[3_1_12rem]"
          label={t('shopping.add.name')}
          value={name}
          maxLength={120}
          autoComplete="off"
          error={errors.name}
          onChange={(event) => {
            setName(event.target.value);
            setPicked(null);
          }}
        />
        <TextField
          className="min-w-24 flex-[1_1_6rem]"
          label={t('shopping.add.quantity')}
          inputMode="decimal"
          value={quantity}
          placeholder="1"
          onChange={(event) => {
            setQuantity(event.target.value);
          }}
        />
        <Select
          className="min-w-28 flex-[1_1_7rem]"
          label={t('shopping.add.unit')}
          value={unit}
          onChange={(event) => {
            setUnit(event.target.value as ShoppingUnit | '');
          }}
          options={[
            { value: '', label: t('shopping.add.unitNone') },
            ...UNITS.map((u) => ({ value: u, label: unitLabel(t, u) })),
          ]}
        />
        <Button type="submit" loading={add.isPending}>
          {t('shopping.add.submit')}
        </Button>
      </div>
      {products.length + earlier.length > 0 ? (
        <div>
          <p className="text-xs font-semibold text-fg-muted">{t('shopping.add.suggestions')}</p>
          <ul className="mt-1 flex flex-wrap gap-2">
            {products.map((product) => (
              <li key={`p-${product.id}`}>
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => {
                    setName(product.name);
                    setUnit(product.unit);
                    setPicked({ productId: product.id, productName: product.name });
                  }}
                >
                  {t('shopping.add.suggestProduct', { name: product.name })}
                </Button>
              </li>
            ))}
            {earlier.map((item) => (
              <li key={`i-${item.name}`}>
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => {
                    setName(item.name);
                    setQuantity(item.quantity);
                    setUnit(item.unit ?? '');
                    setPicked(
                      item.product_id
                        ? { productId: item.product_id, productName: item.name }
                        : null,
                    );
                  }}
                >
                  {t('shopping.add.suggestItem', { name: item.name })}
                </Button>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      {picked ? (
        <p className="text-sm text-fg-muted">
          {t('shopping.items.linked', { product: picked.productName })}
        </p>
      ) : null}
      <Disclosure summary={t('shopping.add.more')}>
        <div className="mt-3 grid gap-3 sm:grid-cols-2">
          <TextField
            label={t('shopping.add.note')}
            value={note}
            maxLength={300}
            optional
            onChange={(event) => {
              setNote(event.target.value);
            }}
          />
          <MoneyField
            label={t('shopping.add.estimate')}
            help={t('shopping.add.estimateHelp')}
            currency={currency}
            value={estimate}
            optional
            error={errors.estimate}
            onChange={(event) => {
              setEstimate(event.target.value);
            }}
          />
        </div>
      </Disclosure>
      {add.isError ? (
        <Alert tone="danger">{shoppingErrorMessage(add.error, t, formatLocale)}</Alert>
      ) : null}
    </form>
  );
}
