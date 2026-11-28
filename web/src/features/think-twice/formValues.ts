import { decimalToInput } from '@/shared/formatting/decimal';
import type { ItemFormResult, ItemFormValues } from './components/ItemForm';
import type {
  WishlistClearField,
  WishlistItem,
  WishlistItemInput,
  WishlistItemPatch,
} from './types';

export function emptyItemValues(currency: string): ItemFormValues {
  return {
    name: '',
    currency,
    price: '',
    categoryId: '',
    merchant: '',
    link: '',
    reason: '',
    photoFileId: '',
    wait: 'rule',
  };
}

export function itemToValues(item: WishlistItem, locale: string): ItemFormValues {
  return {
    name: item.name,
    currency: item.price.currency,
    price: decimalToInput(item.price.amount, locale),
    categoryId: item.category_id ?? '',
    merchant: item.merchant_name ?? '',
    link: item.link_url ?? '',
    reason: item.reason ?? '',
    photoFileId: item.photo_file_id ?? '',
    wait: 'rule',
  };
}

/** The create body: optional fields only when filled; the rule's wait unless one was chosen. */
export function toItemInput({
  values,
  price,
  waitHours,
  confirmShorter,
}: ItemFormResult): WishlistItemInput {
  const text = (value: string) => value.trim();
  return {
    name: text(values.name),
    price,
    currency: values.currency,
    ...(text(values.link) ? { link_url: text(values.link) } : {}),
    ...(text(values.merchant) ? { merchant_name: text(values.merchant) } : {}),
    ...(values.categoryId ? { category_id: values.categoryId } : {}),
    ...(text(values.reason) ? { reason: text(values.reason) } : {}),
    ...(values.photoFileId ? { photo_file_id: values.photoFileId } : {}),
    ...(waitHours > 0 ? { wait_hours: waitHours } : {}),
    ...(confirmShorter ? { confirm_shorter_wait: true } : {}),
  };
}

/**
 * Only what changed, with the version that was edited; emptied optional
 * fields go in `clear`. A changed price is kept in the price history.
 */
export function toItemPatch(
  { values, price }: ItemFormResult,
  item: WishlistItem,
): WishlistItemPatch {
  const patch: WishlistItemPatch = { version: item.version };
  const clear: WishlistClearField[] = [];
  const name = values.name.trim();
  if (name !== item.name) patch.name = name;
  if (price !== item.price.amount) patch.price = price;
  const optional = (
    field: 'link_url' | 'merchant_name' | 'reason',
    value: string,
    current: string | undefined,
  ) => {
    const next = value.trim();
    if (next === (current ?? '')) return;
    if (next) patch[field] = next;
    else clear.push(field);
  };
  optional('link_url', values.link, item.link_url);
  optional('merchant_name', values.merchant, item.merchant_name);
  optional('reason', values.reason, item.reason);
  if (values.categoryId !== (item.category_id ?? '')) {
    if (values.categoryId) patch.category_id = values.categoryId;
    else clear.push('category_id');
  }
  if (values.photoFileId !== (item.photo_file_id ?? '')) {
    if (values.photoFileId) patch.photo_file_id = values.photoFileId;
    else clear.push('photo_file_id');
  }
  if (clear.length > 0) patch.clear = clear;
  return patch;
}

/** An https link (Montra never opens or fetches it). */
export function isHttpsLink(value: string): boolean {
  const text = value.trim();
  if (!text) return true;
  if (/\s/.test(text)) return false;
  try {
    const url = new URL(text);
    return url.protocol === 'https:' && url.hostname !== '' && !url.username && !url.password;
  } catch {
    return false;
  }
}
