import { Button } from '@/shared/components/Button';
import { Select, type SelectOption } from '@/shared/components/Select';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useAccessoryChoices } from '../api';
import { itemChoiceLabel } from '../labels';
import type { OwnedItemRef } from '../types';

/** What the edit form knows about an item's accessory link. */
export interface AccessoryOfProps {
  /** The item being edited (never its own parent). */
  itemId: string;
  /** Its parent now (kept as a choice even when it is no longer active). */
  parent: OwnedItemRef | undefined;
  /** Accessories of its own: then it can't become one (one level only). */
  accessoryCount: number;
}

interface AccessoryOfFieldProps extends AccessoryOfProps {
  /** The chosen parent's id, '' for none (unlinks it). */
  value: string;
  onChange: (parentId: string) => void;
  error?: string | undefined;
}

/**
 * "Accessory of" (spec §5.4 D): one of your other items that isn't an
 * accessory itself; its price then counts in that item's cost of
 * ownership. An item with accessories of its own can't become one.
 */
export function AccessoryOfField({
  itemId,
  parent,
  accessoryCount,
  value,
  onChange,
  error,
}: AccessoryOfFieldProps) {
  const { t } = useI18n();
  const locked = accessoryCount > 0;
  const choices = useAccessoryChoices(!locked);
  const current: SelectOption[] = parent ? [{ value: parent.id, label: parent.name }] : [];
  const label = t('thingsIOwn.accessory.of');
  const none = t('thingsIOwn.accessory.none');

  if (locked) {
    return (
      <Select
        label={label}
        optional
        disabled
        placeholder={none}
        options={current}
        help={t('thingsIOwn.accessory.locked', { count: accessoryCount })}
        value={value}
      />
    );
  }
  if (choices.isPending || choices.isError) {
    return (
      <div className="space-y-2">
        <Select
          label={label}
          optional
          disabled
          placeholder={none}
          options={current}
          help={
            choices.isPending
              ? t('thingsIOwn.accessory.loading')
              : t('thingsIOwn.accessory.loadError')
          }
          value={value}
        />
        {choices.isError ? (
          <Button
            variant="ghost"
            size="sm"
            loading={choices.isFetching}
            onClick={() => {
              void choices.refetch();
            }}
          >
            {t('common.retry')}
          </Button>
        ) : null}
      </div>
    );
  }
  // Other items that aren't accessories themselves (one level only).
  const options: SelectOption[] = choices.data
    .filter((item) => item.id !== itemId && !item.parent_item_id)
    .map((item) => ({ value: item.id, label: itemChoiceLabel(item) }));
  if (parent && !options.some((option) => option.value === parent.id)) options.push(...current);
  return (
    <Select
      label={label}
      optional
      placeholder={none}
      options={options}
      help={t('thingsIOwn.accessory.help')}
      error={error}
      value={value}
      onChange={(event) => {
        onChange(event.target.value);
      }}
    />
  );
}
