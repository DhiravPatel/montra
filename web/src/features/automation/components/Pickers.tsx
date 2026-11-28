import { useState } from 'react';
import { Checkbox } from '@/shared/components/Checkbox';
import { FieldError, FieldHelp } from '@/shared/components/FieldParts';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useMerchantSearch } from '@/shared/finance/reference';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useDebouncedValue } from '@/shared/hooks/useDebouncedValue';
import type { Tag } from '@/shared/finance/types';
import { withSaved } from '../pickerOptions';

/** Search your merchants, then pick one (GET /merchants is searched, not listed). */
export function MerchantPicker({
  id,
  label,
  value,
  savedName,
  error,
  onChange,
}: {
  id: string;
  label: string;
  value: string;
  savedName: string;
  error?: string | undefined;
  onChange: (id: string, name: string) => void;
}) {
  const { t } = useI18n();
  const [search, setSearch] = useState('');
  const debounced = useDebouncedValue(search, 300);
  const merchants = useMerchantSearch(debounced);
  const options = withSaved(
    (merchants.data ?? []).map((merchant) => ({ value: merchant.id, label: merchant.name })),
    value,
    savedName,
    t('automation.value.removedMerchant'),
  );
  return (
    <div className="space-y-3">
      <TextField
        id={`${id}-search`}
        type="search"
        label={t('automation.picker.searchMerchants')}
        optional
        value={search}
        onChange={(event) => {
          setSearch(event.target.value);
        }}
      />
      <Select
        id={id}
        label={label}
        placeholder={
          merchants.isPending
            ? t('automation.picker.loading')
            : t('automation.picker.chooseMerchant')
        }
        options={options}
        value={value}
        error={error}
        help={
          merchants.isSuccess && merchants.data.length === 0
            ? t('automation.picker.noMerchants')
            : undefined
        }
        onChange={(event) => {
          const chosen = options.find((option) => option.value === event.target.value);
          onChange(event.target.value, chosen?.label ?? '');
        }}
      />
    </div>
  );
}

/** Tags as a list of checkboxes (a native, keyboard-friendly multi-select). */
export function TagPicker({
  id,
  legend,
  tags,
  value,
  savedTags,
  error,
  onChange,
}: {
  id: string;
  legend: string;
  tags: readonly Tag[];
  value: readonly string[];
  /** Tags the saved action names (shown even when they are gone). */
  savedTags: readonly { id: string; name?: string }[];
  error?: string | undefined;
  onChange: (ids: string[]) => void;
}) {
  const { t } = useI18n();
  const known = new Set(tags.map((tag) => tag.id));
  const extra = savedTags
    .filter((tag) => value.includes(tag.id) && !known.has(tag.id))
    .map((tag) => ({ id: tag.id, name: tag.name ?? t('automation.value.removedTag') }));
  const all = [...tags.map((tag) => ({ id: tag.id, name: tag.name })), ...extra];
  const errorId = `${id}-error`;
  return (
    <fieldset className="space-y-2" aria-describedby={error ? errorId : undefined}>
      <legend className="text-sm font-medium text-fg">{legend}</legend>
      {all.length === 0 ? (
        <FieldHelp id={`${id}-help`}>{t('automation.picker.noTags')}</FieldHelp>
      ) : (
        <div className="grid max-h-56 gap-2 overflow-y-auto sm:grid-cols-2">
          {all.map((tag) => (
            <Checkbox
              key={tag.id}
              id={`${id}-${tag.id}`}
              label={tag.name}
              checked={value.includes(tag.id)}
              aria-invalid={error ? true : undefined}
              onChange={(event) => {
                onChange(
                  event.target.checked
                    ? [...value, tag.id]
                    : value.filter((tagId) => tagId !== tag.id),
                );
              }}
            />
          ))}
        </div>
      )}
      {error ? <FieldError id={errorId}>{error}</FieldError> : null}
    </fieldset>
  );
}
