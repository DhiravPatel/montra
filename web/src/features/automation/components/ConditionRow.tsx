import { IconButton } from '@/shared/components/IconButton';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select, type SelectGroup, type SelectOption } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { Tag } from '@/shared/finance/types';
import {
  CONDITION_FIELDS,
  CONDITION_TEXT_MAX,
  type ConditionDraft,
  OPERATORS,
  RULE_SOURCES,
  TRANSACTION_TYPES,
  withField,
} from '../draft';
import { inGroups, withSaved } from '../pickerOptions';
import { MerchantPicker } from './Pickers';

export interface ConditionOptions {
  categories: readonly SelectOption[];
  accounts: readonly SelectGroup[];
  tags: readonly Tag[];
  paymentMethods: readonly SelectOption[];
  currencies: readonly SelectOption[];
  defaultCurrency: string;
}

interface ConditionRowProps {
  condition: ConditionDraft;
  index: number;
  options: ConditionOptions;
  canRemove: boolean;
  errorFor: (path: string) => string | undefined;
  onChange: (next: ConditionDraft) => void;
  onRemove: () => void;
}

const WEEKDAYS = ['1', '2', '3', '4', '5', '6', '7'] as const;

/** One condition: field → operator → the values that field and operator need. */
export function ConditionRow({
  condition: c,
  index,
  options,
  canRemove,
  errorFor,
  onChange,
  onRemove,
}: ConditionRowProps) {
  const { t } = useI18n();
  const n = index + 1;
  const at = `conditions[${String(index)}]`;
  const id = `condition-${c.key}`;
  const set = (patch: Partial<ConditionDraft>) => {
    onChange({ ...c, ...patch });
  };
  const missing = t('automation.value.removedRecord');

  const refSelect = (label: string, list: readonly SelectOption[]) => (
    <Select
      id={`${id}-ref`}
      label={label}
      placeholder={t('automation.picker.choose')}
      options={withSaved(list, c.refId, c.refName, missing)}
      value={c.refId}
      error={errorFor(`${at}.ref_id`)}
      onChange={(event) => {
        set({ refId: event.target.value });
      }}
    />
  );

  let values = null;
  switch (c.field) {
    case 'description':
      values = (
        <TextField
          id={`${id}-text`}
          label={t('automation.condition.text')}
          help={t('automation.condition.textHelp')}
          maxLength={CONDITION_TEXT_MAX}
          value={c.text}
          error={errorFor(`${at}.text`)}
          onChange={(event) => {
            set({ text: event.target.value });
          }}
        />
      );
      break;
    case 'merchant':
      values = (
        <MerchantPicker
          id={`${id}-ref`}
          label={t('automation.field.merchant')}
          value={c.refId}
          savedName={c.refName}
          error={errorFor(`${at}.ref_id`)}
          onChange={(refId, refName) => {
            set({ refId, refName });
          }}
        />
      );
      break;
    case 'account': {
      const groups = options.accounts;
      values = (
        <Select
          id={`${id}-ref`}
          label={t('automation.field.account')}
          placeholder={t('automation.picker.choose')}
          options={inGroups(groups, c.refId) ? [] : withSaved([], c.refId, c.refName, missing)}
          groups={groups}
          value={c.refId}
          error={errorFor(`${at}.ref_id`)}
          onChange={(event) => {
            set({ refId: event.target.value });
          }}
        />
      );
      break;
    }
    case 'category':
      values =
        c.operator === 'is' ? refSelect(t('automation.field.category'), options.categories) : null;
      break;
    case 'tag':
      values = refSelect(
        t('automation.field.tag'),
        options.tags.map((tag) => ({ value: tag.id, label: tag.name })),
      );
      break;
    case 'payment_method':
      values = refSelect(t('automation.field.payment_method'), options.paymentMethods);
      break;
    case 'amount':
      values = (
        <div className="grid gap-3 sm:grid-cols-2">
          <Select
            id={`${id}-currency`}
            label={t('automation.condition.currency')}
            placeholder={t('automation.picker.choose')}
            options={withSaved(options.currencies, c.currency, c.currency, c.currency)}
            value={c.currency}
            error={errorFor(`${at}.currency`)}
            onChange={(event) => {
              set({ currency: event.target.value });
            }}
          />
          <MoneyField
            id={`${id}-amount`}
            label={
              c.operator === 'between'
                ? t('automation.condition.amountFrom')
                : t('automation.condition.amount')
            }
            currency={c.currency || null}
            value={c.amount}
            error={errorFor(`${at}.amount`)}
            onChange={(event) => {
              set({ amount: event.target.value });
            }}
          />
          {c.operator === 'between' ? (
            <MoneyField
              id={`${id}-amount-to`}
              label={t('automation.condition.amountTo')}
              currency={c.currency || null}
              value={c.amountTo}
              error={errorFor(`${at}.amount_to`)}
              onChange={(event) => {
                set({ amountTo: event.target.value });
              }}
            />
          ) : null}
        </div>
      );
      break;
    case 'type':
      values = (
        <Select
          id={`${id}-value`}
          label={t('automation.condition.type')}
          options={TRANSACTION_TYPES.map((type) => ({
            value: type,
            label: t(`automation.txType.${type}`),
          }))}
          value={c.value}
          error={errorFor(`${at}.value`)}
          onChange={(event) => {
            set({ value: event.target.value });
          }}
        />
      );
      break;
    case 'currency':
      values = (
        <Select
          id={`${id}-value`}
          label={t('automation.condition.currency')}
          placeholder={t('automation.picker.choose')}
          options={withSaved(options.currencies, c.value, c.value, c.value)}
          value={c.value}
          error={errorFor(`${at}.value`)}
          onChange={(event) => {
            set({ value: event.target.value });
          }}
        />
      );
      break;
    case 'source':
      values = (
        <Select
          id={`${id}-value`}
          label={t('automation.condition.source')}
          options={RULE_SOURCES.map((source) => ({
            value: source,
            label: t(`automation.source.${source}`),
          }))}
          value={c.value}
          error={errorFor(`${at}.value`)}
          onChange={(event) => {
            set({ value: event.target.value });
          }}
        />
      );
      break;
    case 'day_of_week':
      values = (
        <Select
          id={`${id}-day`}
          label={t('automation.condition.weekday')}
          placeholder={t('automation.picker.choose')}
          options={WEEKDAYS.map((day) => ({ value: day, label: t(`automation.weekday.${day}`) }))}
          value={c.day}
          error={errorFor(`${at}.day`)}
          onChange={(event) => {
            set({ day: event.target.value });
          }}
        />
      );
      break;
    case 'day_of_month':
      values = (
        <div className="grid gap-3 sm:grid-cols-2">
          <TextField
            id={`${id}-day`}
            label={
              c.operator === 'between'
                ? t('automation.condition.dayFrom')
                : t('automation.condition.day')
            }
            inputMode="numeric"
            help={t('automation.condition.dayHelp')}
            value={c.day}
            error={errorFor(`${at}.day`)}
            onChange={(event) => {
              set({ day: event.target.value });
            }}
          />
          {c.operator === 'between' ? (
            <TextField
              id={`${id}-day-to`}
              label={t('automation.condition.dayTo')}
              inputMode="numeric"
              value={c.dayTo}
              error={errorFor(`${at}.day_to`)}
              onChange={(event) => {
                set({ dayTo: event.target.value });
              }}
            />
          ) : null}
        </div>
      );
      break;
  }

  return (
    <fieldset className="relative space-y-3 rounded-lg bg-surface-muted p-4">
      <legend className="float-start min-h-11 pe-12 pt-2 text-sm font-semibold text-fg">
        {t('automation.condition.legend', { n })}
      </legend>
      {canRemove ? (
        <IconButton
          icon="trash"
          label={t('automation.condition.remove', { n })}
          className="absolute end-2 top-2"
          onClick={onRemove}
        />
      ) : null}
      <div className="clear-both" />
      <div className="grid gap-3 sm:grid-cols-2">
        <Select
          id={`${id}-field`}
          label={t('automation.condition.field')}
          options={CONDITION_FIELDS.map((field) => ({
            value: field,
            label: t(`automation.field.${field}`),
          }))}
          value={c.field}
          error={errorFor(`${at}.field`)}
          onChange={(event) => {
            const field = CONDITION_FIELDS.find((item) => item === event.target.value);
            if (field) onChange(withField(c, field, options.defaultCurrency));
          }}
        />
        <Select
          id={`${id}-operator`}
          label={t('automation.condition.operator')}
          options={OPERATORS[c.field].map((op) => ({
            value: op,
            label: t(`automation.operator.${op}`),
          }))}
          value={c.operator}
          error={errorFor(`${at}.operator`)}
          onChange={(event) => {
            const operator = OPERATORS[c.field].find((op) => op === event.target.value);
            if (operator) set({ operator });
          }}
        />
      </div>
      {values}
    </fieldset>
  );
}
