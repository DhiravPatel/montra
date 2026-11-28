import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type SyntheticEvent, useState } from 'react';
import { useNavigate } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { MoneyField } from '@/shared/components/MoneyField';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { giftEventPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterGiftWrite, giftApi, useRegister, useRegisterParam } from '../api';
import { readAmount, todayLocal } from '../amount';
import { CurrencySelect } from '../components/CurrencySelect';
import { FamilyCombobox } from '../components/FamilyCombobox';
import { type FamilyChoice, NO_FAMILY } from '../familyChoice';
import { GiftNav } from '../components/GiftNav';
import { QueryProblem } from '../components/QueryProblem';
import { RuleOverrideFields } from '../components/RuleOverrideFields';
import { giftErrorMessage } from '../errors';
import { EVENT_TYPES, eventTypeLabel } from '../labels';
import { readRuleOverride, type RuleOverrideValue, ruleOverrideValue } from '../ruleOverride';
import type { GiftEventType, GiftRule } from '../types';

type Side = 'theirs' | 'ours';

function isEventType(v: string): v is GiftEventType {
  return (EVENT_TYPES as readonly string[]).includes(v);
}

/** Add an event: theirs (with a host family and a planned amount) or ours (count envelopes). */
export function GiftEventNewPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('gifts.event.add'));
  const register = useRegisterParam();
  const settings = useRegister(register);
  const currencies = useCurrencies();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const [side, setSide] = useState<Side>('theirs');
  const [title, setTitle] = useState('');
  const [type, setType] = useState<GiftEventType>('wedding');
  const [date, setDate] = useState(todayLocal());
  const [host, setHost] = useState<FamilyChoice>(NO_FAMILY);
  const [planned, setPlanned] = useState('');
  const [currency, setCurrency] = useState('');
  const [notes, setNotes] = useState('');
  // Condolence events have suggestions off by default (until the person chooses).
  const [suggestionsChoice, setSuggestions] = useState<boolean | null>(null);
  const suggestions = suggestionsChoice ?? type !== 'condolence';
  // Their events can use their own suggestion rule (spec §3.5), starting from the register's.
  const [ruleChoice, setRule] = useState<RuleOverrideValue | null>(null);
  const rule = ruleChoice ?? ruleOverrideValue(undefined, settings.data?.rule);
  const [errors, setErrors] = useState<{
    title?: string;
    date?: string;
    planned?: string;
    percent?: string;
  }>({});
  const cur = currency || settings.data?.default_currency || '';

  const create = useMutation({
    mutationFn: ({
      plannedValue,
      ownRule,
    }: {
      plannedValue: string | null;
      ownRule: GiftRule | null;
    }) =>
      giftApi.createEvent(
        {
          ...(register ? { register_id: register } : {}),
          title: title.trim(),
          event_type: type,
          event_date: date,
          side,
          ...(side === 'theirs' && host.id ? { host_family_id: host.id } : {}),
          ...(side === 'theirs' && !host.id && host.name.trim()
            ? { host_family_name: host.name.trim() }
            : {}),
          ...(notes.trim() ? { notes: notes.trim() } : {}),
          ...(plannedValue ? { planned_amount: plannedValue, planned_currency: cur } : {}),
          suggestions_enabled: suggestions,
          ...(side === 'theirs' && ownRule ? { rule_override: ownRule } : {}),
        },
        idempotency.key,
      ),
    onSuccess: (event) => {
      idempotency.renew();
      afterGiftWrite(queryClient);
      void navigate(giftEventPath(event.id));
    },
  });

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    const next: typeof errors = {};
    if (!title.trim()) next.title = t('gifts.event.titleRequired');
    if (!date) next.date = t('gifts.event.dateRequired');
    let plannedValue: string | null = null;
    if (side === 'theirs' && planned.trim()) {
      const r = readAmount(planned, formatLocale, cur, exponentFor(currencies.data, cur), t);
      if (r.ok) plannedValue = r.value;
      else next.planned = r.message;
    }
    const override = side === 'theirs' ? readRuleOverride(rule, t) : null;
    if (override && !override.ok) next.percent = override.message;
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    create.mutate({ plannedValue, ownRule: override?.ok ? override.rule : null });
  };

  if (!settings.isSuccess) {
    return (
      <>
        <PageHeader title={t('gifts.event.add')} />
        <QueryProblem
          isPending={settings.isPending}
          error={settings.error}
          retrying={settings.isFetching}
          onRetry={() => {
            void settings.refetch();
          }}
          loadingLabel={t('gifts.loading')}
          errorTitle={t('gifts.error')}
        />
      </>
    );
  }
  return (
    <>
      <PageHeader title={t('gifts.event.add')} description={t('gifts.event.addHelp')} />
      <GiftNav />
      <Card>
        <form onSubmit={submit} className="space-y-5" noValidate>
          <FormAlert message={create.isError ? giftErrorMessage(create.error, t) : null} />
          <RadioGroup<Side>
            legend={t('gifts.event.side')}
            variant="cards"
            value={side}
            onChange={setSide}
            options={[
              {
                value: 'theirs',
                label: t('gifts.event.theirs'),
                description: t('gifts.event.theirsHelp'),
              },
              {
                value: 'ours',
                label: t('gifts.event.oursLong'),
                description: t('gifts.event.oursHelp'),
              },
            ]}
          />
          <TextField
            label={t('gifts.event.title')}
            value={title}
            maxLength={120}
            error={errors.title}
            onChange={(e) => {
              setTitle(e.target.value);
            }}
          />
          <Select
            label={t('gifts.event.type')}
            value={type}
            options={EVENT_TYPES.map((x) => ({ value: x, label: t(eventTypeLabel[x]) }))}
            onChange={(e) => {
              if (isEventType(e.target.value)) setType(e.target.value);
            }}
          />
          <TextField
            label={t('gifts.event.date')}
            type="date"
            value={date}
            error={errors.date}
            onChange={(e) => {
              setDate(e.target.value);
            }}
          />
          {side === 'theirs' ? (
            <>
              <FamilyCombobox
                register={register}
                label={t('gifts.event.host')}
                help={t('gifts.event.hostHelp')}
                optional
                value={host}
                onChange={setHost}
              />
              <div className="grid gap-4 sm:grid-cols-2">
                <MoneyField
                  label={t('gifts.event.planned')}
                  currency={cur}
                  optional
                  value={planned}
                  error={errors.planned}
                  help={t('gifts.event.plannedHelp')}
                  onChange={(e) => {
                    setPlanned(e.target.value);
                  }}
                />
                <CurrencySelect value={cur} onChange={setCurrency} />
              </div>
              <Checkbox
                label={t('gifts.event.suggestions')}
                description={type === 'condolence' ? t('gifts.event.suggestionsQuiet') : undefined}
                checked={suggestions}
                onChange={(e) => {
                  setSuggestions(e.target.checked);
                }}
              />
              <RuleOverrideFields
                value={rule}
                onChange={setRule}
                registerRule={settings.data.rule}
                error={errors.percent}
              />
            </>
          ) : null}
          <TextArea
            label={t('gifts.event.notes')}
            optional
            rows={3}
            maxLength={2000}
            value={notes}
            onChange={(e) => {
              setNotes(e.target.value);
            }}
          />
          <Button type="submit" loading={create.isPending}>
            {t('gifts.event.save')}
          </Button>
        </form>
      </Card>
    </>
  );
}
