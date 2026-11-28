import { type SyntheticEvent, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { hasErrorCode } from '@/shared/api/errors';
import { decimalToInput } from '@/shared/formatting/decimal';
import { useI18n, useT } from '@/shared/i18n/I18nContext';
import { useAmountParser } from '../amount';
import { shoppingApi, useListMutation } from '../api';
import { shoppingErrorMessage } from '../errors';
import { shoppingKeys } from '../keys';
import { unitLabel } from '../labels';
import { type ShoppingItem, type ShoppingItemPatch, type ShoppingUnit, UNITS } from '../types';
import { EstimateWhy } from './Estimate';

interface Props {
  listId: string;
  currency: string;
  item: ShoppingItem | null;
  onClose: () => void;
}

/** Edit or remove one item (versioned: a change made meanwhile reloads and asks to re-apply). */
export function ItemDialog({ listId, currency, item, onClose }: Props) {
  const t = useT();
  return (
    <Dialog
      open={item !== null}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={t('shopping.edit.title')}
      size="lg"
    >
      {item ? (
        <ItemForm
          key={`${item.id}-${String(item.version)}`}
          listId={listId}
          currency={currency}
          item={item}
          onClose={onClose}
        />
      ) : null}
    </Dialog>
  );
}

function ItemForm({ listId, currency, item, onClose }: Props & { item: ShoppingItem }) {
  const t = useT();
  const { formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const parseAmount = useAmountParser(currency);
  const typed = item.estimate?.source === 'typed' ? item.estimate.amount.amount : '';
  const [name, setName] = useState(item.name);
  const [quantity, setQuantity] = useState(item.quantity);
  const [unit, setUnit] = useState<ShoppingUnit | ''>(item.unit ?? '');
  const [note, setNote] = useState(item.note ?? '');
  const [estimate, setEstimate] = useState(typed ? decimalToInput(typed, formatLocale) : '');
  const [estimateError, setEstimateError] = useState<string | undefined>();
  const onError = (error: unknown) => {
    if (hasErrorCode(error, 'VERSION_CONFLICT'))
      void queryClient.invalidateQueries({ queryKey: shoppingKeys.list(listId) });
  };
  const save = useListMutation((patch: ShoppingItemPatch) =>
    shoppingApi.updateItem(listId, item.id, patch),
  );
  const remove = useListMutation(() => shoppingApi.removeItem(listId, item.id, item.version));
  const busy = save.isPending || remove.isPending;

  const send = (patch: ShoppingItemPatch, title: string) => {
    save.mutate(patch, {
      onSuccess: () => {
        toast.show({ tone: 'success', title });
        onClose();
      },
      onError,
    });
  };

  const onSubmit = (event: SyntheticEvent) => {
    event.preventDefault();
    if (busy) return;
    const amount = parseAmount(estimate);
    if (amount.invalid) {
      setEstimateError(t('shopping.errors.amountInvalid'));
      return;
    }
    setEstimateError(undefined);
    const patch: ShoppingItemPatch = { version: item.version };
    if (name.trim() !== item.name) patch.name = name.trim();
    if (quantity.trim() && quantity.trim() !== item.quantity) patch.quantity = quantity.trim();
    if (unit !== (item.unit ?? '')) patch.unit = unit;
    if (note.trim() !== (item.note ?? '')) patch.note = note.trim();
    if (amount.value && amount.value !== typed) patch.estimate = amount.value;
    if (!amount.value && typed) patch.clear = ['estimate'];
    send(patch, t('shopping.edit.saved'));
  };

  const error = save.error ?? remove.error;
  return (
    <form onSubmit={onSubmit} noValidate className="space-y-4">
      <TextField
        label={t('shopping.add.name')}
        value={name}
        maxLength={120}
        onChange={(event) => {
          setName(event.target.value);
        }}
      />
      <div className="grid gap-3 sm:grid-cols-2">
        <TextField
          label={t('shopping.add.quantity')}
          inputMode="decimal"
          value={quantity}
          onChange={(event) => {
            setQuantity(event.target.value);
          }}
        />
        <Select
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
      </div>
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
        error={estimateError}
        onChange={(event) => {
          setEstimate(event.target.value);
        }}
      />
      {item.product ? (
        <p className="text-sm text-fg-muted">
          {item.product.mine && item.product.name
            ? t('shopping.items.linked', { product: item.product.name })
            : t('shopping.items.linkedOther')}
        </p>
      ) : null}
      <EstimateWhy item={item} currency={currency} />
      {error ? <Alert tone="danger">{shoppingErrorMessage(error, t, formatLocale)}</Alert> : null}
      <div className="flex flex-wrap gap-3">
        <Button type="submit" loading={save.isPending}>
          {t('shopping.edit.save')}
        </Button>
        {item.product ? (
          <Button
            variant="secondary"
            onClick={() => {
              send({ version: item.version, clear: ['product_id'] }, t('shopping.edit.saved'));
            }}
          >
            {t('shopping.edit.unlink')}
          </Button>
        ) : null}
        {typed && item.last_price ? (
          <Button
            variant="secondary"
            onClick={() => {
              send({ version: item.version, clear: ['estimate'] }, t('shopping.edit.saved'));
            }}
          >
            {t('shopping.edit.useLastPrice')}
          </Button>
        ) : null}
      </div>
      <div className="border-t border-line pt-4">
        <Button
          variant="danger"
          loading={remove.isPending}
          onClick={() => {
            remove.mutate(undefined, {
              onSuccess: () => {
                toast.show({ tone: 'success', title: t('shopping.edit.removed') });
                onClose();
              },
              onError,
            });
          }}
        >
          {t('shopping.edit.remove')}
        </Button>
      </div>
    </form>
  );
}
