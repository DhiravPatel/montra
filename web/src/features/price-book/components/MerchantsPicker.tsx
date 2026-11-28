import { useId, useState } from 'react';
import { Button } from '@/shared/components/Button';
import { FieldError, FieldHelp } from '@/shared/components/FieldParts';
import { Icon } from '@/shared/components/Icon';
import { IconButton } from '@/shared/components/IconButton';
import { TextField } from '@/shared/components/TextField';
import { useMerchant, useMerchantSearch } from '@/shared/finance/reference';
import { useDebouncedValue } from '@/shared/hooks/useDebouncedValue';
import { useT } from '@/shared/i18n/I18nContext';
import type { MerchantChoice } from '../formValues';

/** A chosen merchant's name (looked up when only its ID is known). */
function MerchantName({ choice }: { choice: MerchantChoice }) {
  const t = useT();
  const merchant = useMerchant(choice.name ? '' : choice.id);
  if (choice.name) return <>{choice.name}</>;
  if (merchant.data) return <>{merchant.data.name}</>;
  return <>{merchant.isPending ? t('common.loading') : t('priceBook.form.merchantUnknown')}</>;
}

interface MerchantsPickerProps {
  legend: string;
  help?: string;
  error?: string | undefined;
  value: readonly MerchantChoice[];
  onChange: (value: MerchantChoice[]) => void;
}

/**
 * Search your merchants and pick the stores a capture rule applies to (by
 * ID; none = any store). Uses the shared merchant search, as category rules do.
 */
export function MerchantsPicker({ legend, help, error, value, onChange }: MerchantsPickerProps) {
  const t = useT();
  const id = useId();
  const [search, setSearch] = useState('');
  const debounced = useDebouncedValue(search.trim(), 250);
  const results = useMerchantSearch(debounced, debounced.length > 0);
  const chosen = new Set(value.map((choice) => choice.id));
  const suggestions = (results.data ?? [])
    .filter((merchant) => merchant.status === 'active' && !chosen.has(merchant.id))
    .slice(0, 6);
  const helpId = `${id}-help`;
  const errorId = `${id}-error`;
  return (
    <fieldset
      className="space-y-3"
      aria-describedby={
        [help ? helpId : null, error ? errorId : null].filter(Boolean).join(' ') || undefined
      }
    >
      <legend className="mb-1.5 text-sm font-medium text-fg">{legend}</legend>
      {help ? <FieldHelp id={helpId}>{help}</FieldHelp> : null}
      {value.length > 0 ? (
        <ul className="flex flex-wrap gap-2">
          {value.map((choice) => (
            <li
              key={choice.id}
              className="inline-flex min-h-9 items-center gap-1 rounded-full border border-line bg-surface-muted ps-3 text-sm text-fg"
            >
              <Icon name="shopping-bag" className="size-4 text-fg-muted" />
              <MerchantName choice={choice} />
              <IconButton
                icon="x"
                size="sm"
                label={t('priceBook.form.merchantRemove', {
                  name: choice.name || t('priceBook.form.merchantUnknown'),
                })}
                onClick={() => {
                  onChange(value.filter((item) => item.id !== choice.id));
                }}
              />
            </li>
          ))}
        </ul>
      ) : null}
      <TextField
        label={t('priceBook.form.merchantSearch')}
        type="search"
        optional
        autoComplete="off"
        maxLength={100}
        value={search}
        onChange={(event) => {
          setSearch(event.target.value);
        }}
      />
      {debounced ? (
        suggestions.length > 0 ? (
          <ul className="flex flex-wrap gap-2" aria-label={t('priceBook.form.merchantMatches')}>
            {suggestions.map((merchant) => (
              <li key={merchant.id}>
                <Button
                  variant="secondary"
                  size="sm"
                  aria-label={t('priceBook.form.merchantAdd', { name: merchant.name })}
                  onClick={() => {
                    onChange([...value, { id: merchant.id, name: merchant.name }]);
                    setSearch('');
                  }}
                >
                  <Icon name="plus" className="size-4" />
                  {merchant.name}
                </Button>
              </li>
            ))}
          </ul>
        ) : results.isFetching ? null : (
          <p role="status" className="text-sm text-fg-muted">
            {t('priceBook.form.merchantNone')}
          </p>
        )
      ) : null}
      {error ? <FieldError id={errorId}>{error}</FieldError> : null}
    </fieldset>
  );
}
