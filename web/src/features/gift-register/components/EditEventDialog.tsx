import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type SyntheticEvent, useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalToInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterGiftWrite, giftApi } from '../api';
import { readAmount } from '../amount';
import { giftErrorMessage } from '../errors';
import { giftKeys } from '../keys';
import { EVENT_TYPES, eventTypeLabel } from '../labels';
import { readRuleOverride, ruleOverrideValue } from '../ruleOverride';
import type { GiftEventDetail, GiftEventPatch, GiftEventType, GiftRule } from '../types';
import { CurrencySelect } from './CurrencySelect';
import { RuleOverrideFields } from './RuleOverrideFields';

function sameRule(a: GiftRule | undefined, b: GiftRule | null): boolean {
  if (!a || !b) return !a && !b;
  return a.kind === b.kind && a.percent === b.percent && a.shagun_rounding === b.shagun_rounding;
}

/** The fields of one version of the event (remounted with the latest after a stale edit). */
function EditEventForm({
  event,
  defaultCurrency,
  registerRule,
  pending,
  error,
  onSave,
  onCancel,
}: {
  event: GiftEventDetail;
  defaultCurrency: string;
  registerRule: GiftRule | undefined;
  pending: boolean;
  error: string | null;
  onSave: (body: GiftEventPatch) => void;
  onCancel: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const [title, setTitle] = useState(event.title);
  const [type, setType] = useState<GiftEventType>(event.event_type);
  const [date, setDate] = useState(event.event_date);
  const [notes, setNotes] = useState(event.notes ?? '');
  const [planned, setPlanned] = useState(
    event.planned ? decimalToInput(event.planned.amount, formatLocale) : '',
  );
  const [currency, setCurrency] = useState(event.planned?.currency ?? defaultCurrency);
  const [suggestions, setSuggestions] = useState(event.suggestions_enabled);
  const [rule, setRule] = useState(() => ruleOverrideValue(event.rule_override, registerRule));
  const [errors, setErrors] = useState<{ title?: string; planned?: string; percent?: string }>({});
  const theirs = event.side === 'theirs';
  const submit = (e: SyntheticEvent) => {
    e.preventDefault();
    if (pending) return;
    const next: typeof errors = {};
    if (!title.trim()) next.title = t('gifts.event.titleRequired');
    let plannedValue: string | null = null;
    if (theirs && planned.trim()) {
      const r = readAmount(
        planned,
        formatLocale,
        currency,
        exponentFor(currencies.data, currency),
        t,
      );
      if (r.ok) plannedValue = r.value;
      else next.planned = r.message;
    }
    const override = theirs ? readRuleOverride(rule, t) : { ok: true as const, rule: null };
    if (!override.ok) next.percent = override.message;
    setErrors(next);
    if (Object.keys(next).length > 0 || !override.ok) return;
    const clear: GiftEventPatch['clear'] = [];
    if (!notes.trim()) clear.push('notes');
    if (theirs && !plannedValue && event.planned) clear.push('planned_amount');
    const ownRule = override.rule;
    if (theirs && !ownRule && event.rule_override) clear.push('rule_override');
    onSave({
      version: event.version,
      title: title.trim(),
      event_type: type,
      event_date: date,
      ...(notes.trim() ? { notes: notes.trim() } : {}),
      ...(plannedValue ? { planned_amount: plannedValue, planned_currency: currency } : {}),
      ...(theirs ? { suggestions_enabled: suggestions } : {}),
      ...(ownRule && !sameRule(event.rule_override, ownRule) ? { rule_override: ownRule } : {}),
      ...(clear.length > 0 ? { clear } : {}),
    });
  };
  return (
    <form onSubmit={submit} className="space-y-4" noValidate>
      <FormAlert message={error} />
      <TextField
        label={t('gifts.event.title')}
        value={title}
        error={errors.title}
        maxLength={120}
        onChange={(e) => {
          setTitle(e.target.value);
        }}
      />
      <Select
        label={t('gifts.event.type')}
        value={type}
        options={EVENT_TYPES.map((x) => ({ value: x, label: t(eventTypeLabel[x]) }))}
        onChange={(e) => {
          const v = e.target.value;
          const found = EVENT_TYPES.find((x) => x === v);
          if (found) setType(found);
        }}
      />
      <TextField
        label={t('gifts.event.date')}
        type="date"
        value={date}
        onChange={(e) => {
          setDate(e.target.value);
        }}
      />
      {theirs ? (
        <>
          <div className="grid gap-4 sm:grid-cols-2">
            <MoneyField
              label={t('gifts.event.planned')}
              currency={currency}
              optional
              value={planned}
              error={errors.planned}
              onChange={(e) => {
                setPlanned(e.target.value);
              }}
            />
            <CurrencySelect value={currency} onChange={setCurrency} />
          </div>
          <Checkbox
            label={t('gifts.event.suggestions')}
            checked={suggestions}
            onChange={(e) => {
              setSuggestions(e.target.checked);
            }}
          />
          <RuleOverrideFields
            value={rule}
            onChange={setRule}
            registerRule={registerRule}
            error={errors.percent}
          />
        </>
      ) : null}
      <TextArea
        label={t('gifts.event.notes')}
        optional
        rows={3}
        value={notes}
        onChange={(e) => {
          setNotes(e.target.value);
        }}
      />
      <div className="flex flex-wrap gap-2">
        <Button type="submit" loading={pending}>
          {t('common.save')}
        </Button>
        <Button variant="secondary" onClick={onCancel} disabled={pending}>
          {t('common.cancel')}
        </Button>
      </div>
    </form>
  );
}

/**
 * Edit an event's name, type, date, notes, planned amount, suggestions and
 * (their events) its own suggestion rule; the side is fixed. A stale edit
 * (409 VERSION_CONFLICT) reloads the event into the form and says so.
 */
export function EditEventDialog({
  event,
  defaultCurrency,
  registerRule,
  open,
  onOpenChange,
}: {
  event: GiftEventDetail;
  defaultCurrency: string;
  /** The register's rule (the starting point for this event's own rule). */
  registerRule: GiftRule | undefined;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const queryClient = useQueryClient();
  const [reloaded, setReloaded] = useState(false);
  const save = useMutation({
    mutationFn: (body: GiftEventPatch) => giftApi.updateEvent(event.id, body),
    onSuccess: (detail) => {
      queryClient.setQueryData(giftKeys.event(event.id), detail);
      afterGiftWrite(queryClient);
      onOpenChange(false);
    },
    onError: async (error) => {
      if (!hasErrorCode(error, 'VERSION_CONFLICT')) return;
      // The page shows the latest event; the form remounts with it.
      await queryClient.invalidateQueries({ queryKey: giftKeys.event(event.id) });
      setReloaded(true);
    },
  });
  const stale = reloaded && hasErrorCode(save.error, 'VERSION_CONFLICT');
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('gifts.event.edit')}
      busy={save.isPending}
      size="lg"
    >
      {stale ? (
        <Alert
          tone="warning"
          live="assertive"
          title={t('gifts.event.conflictTitle')}
          className="mb-4"
        >
          {t('gifts.event.conflict')}
        </Alert>
      ) : null}
      <EditEventForm
        key={event.version}
        event={event}
        defaultCurrency={defaultCurrency}
        registerRule={registerRule}
        pending={save.isPending}
        error={save.isError && !stale ? giftErrorMessage(save.error, t) : null}
        onSave={(body) => {
          setReloaded(false);
          save.mutate(body);
        }}
        onCancel={() => {
          onOpenChange(false);
        }}
      />
    </Dialog>
  );
}
