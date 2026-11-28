import { useMutation } from '@tanstack/react-query';
import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { currencyOptions, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { readAmount } from '../amount';
import { kittyApi } from '../api';
import { kittyErrorMessage } from '../errors';
import {
  CLOSE_RULES,
  PLEDGE_METHODS,
  closeRuleHelp,
  closeRuleLabel,
  leftoverLabel,
  pledgeMethodLabel,
  topUpBasisLabel,
  treatmentHelp,
  treatmentLabel,
} from '../labels';
import type {
  CloseRule,
  GroupDetail,
  GroupMember,
  KittyDetail,
  KittyInput,
  KittyMemberInput,
  PledgeMethod,
  RepeatLeftover,
  TopUpBasis,
  UnexplainedTreatment,
} from '../types';

type EqualBasis = 'per_person' | 'total';

interface MemberRow {
  included: boolean;
  amount: string;
  shares: string;
}

type Errors = Partial<Record<string, string>>;

const NAME_MAX = 60;

/**
 * New kitty (spec §1.6 A): name, currency, holder, pledges, members, the
 * low-balance alert, the close rule, how unexplained differences and
 * top-ups are split, and an optional monthly repeat. The server works out
 * every pledge exactly; nothing here adds amounts.
 */
export function KittyCreateForm({
  group,
  meId,
  cancelTo,
  onCreated,
}: {
  group: GroupDetail;
  meId: string;
  cancelTo: string;
  onCreated: (kitty: KittyDetail) => void;
}) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const idempotency = useIdempotencyKey();
  const active: GroupMember[] = group.members
    .filter((member) => member.status === 'active')
    .sort((a, b) => Number(b.user_id === meId) - Number(a.user_id === meId));

  const [name, setName] = useState('');
  const [currency, setCurrency] = useState(group.base_currency);
  const [holder, setHolder] = useState(meId);
  const [method, setMethod] = useState<PledgeMethod>('equal');
  const [equalBasis, setEqualBasis] = useState<EqualBasis>('per_person');
  const [pledgeAmount, setPledgeAmount] = useState('');
  const [rows, setRows] = useState<Record<string, MemberRow>>(() =>
    Object.fromEntries(
      active.map((member) => [member.user_id, { included: true, amount: '', shares: '1' }]),
    ),
  );
  const [alertLevel, setAlertLevel] = useState('');
  const [closeRule, setCloseRule] = useState<CloseRule>('return_by_usage');
  const [treatment, setTreatment] = useState<UnexplainedTreatment>('holder_absorbs');
  const [topUpBasis, setTopUpBasis] = useState<TopUpBasis>('pledge_method');
  const [monthly, setMonthly] = useState(false);
  const [leftover, setLeftover] = useState<RepeatLeftover>('carry_over');
  const [startNow, setStartNow] = useState(true);
  const [errors, setErrors] = useState<Errors>({});
  const [formError, setFormError] = useState<string | null>(null);

  const create = useMutation({
    mutationFn: (body: KittyInput) => kittyApi.create(group.id, body, idempotency.key),
    onSuccess: (kitty) => {
      idempotency.renew();
      onCreated(kitty);
    },
    onError: (error) => {
      setFormError(kittyErrorMessage(error, t, formatLocale));
    },
  });

  const memberName = (member: GroupMember) =>
    member.user_id === meId
      ? t('kitty.youNamed', { name: member.display_name })
      : member.display_name;
  const setRow = (userId: string, patch: Partial<MemberRow>) => {
    setRows((current) => {
      const row = current[userId] ?? { included: true, amount: '', shares: '1' };
      return { ...current, [userId]: { ...row, ...patch } };
    });
  };

  const build = (): KittyInput | null => {
    const next: Errors = {};
    const trimmed = name.trim();
    if (!trimmed) next.name = t('kitty.form.nameRequired');
    const members: KittyMemberInput[] = [];
    for (const member of active) {
      const row = rows[member.user_id];
      const isHolder = member.user_id === holder;
      if (!row?.included && !isHolder) continue;
      const input: KittyMemberInput = { user_id: member.user_id };
      if (method === 'custom') {
        const amount = readAmount(row?.amount ?? '', currency, formatLocale, t, {
          optional: true,
          allowZero: true,
        });
        if (!amount.ok) next[`amount-${member.user_id}`] = amount.error;
        else if (amount.value) input.amount = amount.value;
      }
      if (method === 'shares') {
        const text = (row?.shares ?? '').trim();
        if (!/^\d{1,4}$/.test(text) || Number(text) > 1000) {
          next[`shares-${member.user_id}`] = t('kitty.form.sharesInvalid');
        } else {
          input.shares = Number(text);
        }
      }
      members.push(input);
    }
    if (members.length === 0) next.members = t('kitty.form.membersRequired');
    let pledge = '';
    if (method !== 'custom') {
      const amount = readAmount(pledgeAmount, currency, formatLocale, t, { allowZero: false });
      if (!amount.ok) next.pledge = amount.error;
      else pledge = amount.value;
    }
    const alert = readAmount(alertLevel, currency, formatLocale, t, { optional: true });
    if (!alert.ok) next.alert = alert.error;
    setErrors(next);
    if (Object.keys(next).length > 0) return null;
    const body: KittyInput = {
      name: trimmed,
      currency,
      pledge_method: method,
      members,
      close_rule: closeRule,
      unexplained_treatment: treatment,
      top_up_basis: topUpBasis,
      repeat: monthly ? 'monthly' : 'none',
      start: startNow,
    };
    if (holder !== meId) body.holder_user_id = holder;
    if (method === 'equal' && equalBasis === 'per_person') body.pledge_per_person = pledge;
    else if (method !== 'custom') body.pledge_total = pledge;
    if (alert.ok && alert.value) body.alert_level = alert.value;
    if (monthly) body.repeat_leftover = leftover;
    return body;
  };

  return (
    <form
      noValidate
      className="space-y-8"
      onSubmit={(event) => {
        event.preventDefault();
        setFormError(null);
        const body = build();
        if (!body) {
          setFormError(t('kitty.form.fixErrors'));
          return;
        }
        create.mutate(body);
      }}
    >
      <FormAlert message={formError} />
      <fieldset className="space-y-5">
        <legend className="mb-3 text-base font-bold tracking-tight text-fg">
          {t('kitty.form.basics')}
        </legend>
        <TextField
          label={t('kitty.form.name')}
          help={t('kitty.form.nameHelp')}
          maxLength={NAME_MAX}
          autoComplete="off"
          value={name}
          error={errors.name}
          onChange={(event) => {
            setName(event.target.value);
          }}
        />
        <div className="grid gap-5 sm:grid-cols-2">
          <Select
            label={t('kitty.form.currency')}
            help={t('kitty.form.currencyHelp')}
            options={currencyOptions(currencies.data, formatLocale, group.base_currency)}
            value={currency}
            onChange={(event) => {
              setCurrency(event.target.value);
            }}
          />
          <Select
            label={t('kitty.form.holder')}
            help={holder === meId ? t('kitty.form.holderHelp') : t('kitty.form.holderOtherHelp')}
            options={active.map((member) => ({
              value: member.user_id,
              label: memberName(member),
            }))}
            value={holder}
            onChange={(event) => {
              setHolder(event.target.value);
            }}
          />
        </div>
      </fieldset>

      <fieldset className="space-y-5">
        <legend className="mb-3 text-base font-bold tracking-tight text-fg">
          {t('kitty.form.pledges')}
        </legend>
        <RadioGroup<PledgeMethod>
          legend={t('kitty.form.pledgeMethod')}
          value={method}
          onChange={setMethod}
          options={PLEDGE_METHODS.map((value) => ({ value, label: t(pledgeMethodLabel[value]) }))}
        />
        {method === 'equal' ? (
          <RadioGroup<EqualBasis>
            legend={t('kitty.form.equalBasis')}
            value={equalBasis}
            onChange={setEqualBasis}
            options={[
              { value: 'per_person', label: t('kitty.form.perPerson') },
              { value: 'total', label: t('kitty.form.total') },
            ]}
          />
        ) : null}
        {method !== 'custom' ? (
          <MoneyField
            label={
              method === 'equal' && equalBasis === 'per_person'
                ? t('kitty.form.perPersonAmount')
                : t('kitty.form.totalAmount')
            }
            currency={currency}
            help={method === 'shares' ? t('kitty.form.sharesHelp') : t('kitty.form.remainderHelp')}
            value={pledgeAmount}
            error={errors.pledge}
            onChange={(event) => {
              setPledgeAmount(event.target.value);
            }}
          />
        ) : null}
        <fieldset
          className="space-y-3"
          aria-describedby={errors.members ? 'members-error' : undefined}
        >
          <legend className="text-sm font-medium text-fg">{t('kitty.form.members')}</legend>
          <p className="text-sm text-fg-muted">{t('kitty.form.membersHelp')}</p>
          <ul className="divide-y divide-line rounded-lg bg-surface-muted">
            {active.map((member) => {
              const row = rows[member.user_id];
              const isHolder = member.user_id === holder;
              const label = memberName(member);
              return (
                <li key={member.user_id} className="space-y-3 p-4">
                  <Checkbox
                    label={label}
                    description={isHolder ? t('kitty.form.holderAlwaysIn') : undefined}
                    checked={isHolder || (row?.included ?? false)}
                    disabled={isHolder}
                    onChange={(event) => {
                      setRow(member.user_id, { included: event.target.checked });
                    }}
                  />
                  {(isHolder || row?.included) && method === 'custom' ? (
                    <MoneyField
                      label={t('kitty.form.pledgeFor', { name: member.display_name })}
                      currency={currency}
                      optional
                      value={row?.amount ?? ''}
                      error={errors[`amount-${member.user_id}`]}
                      onChange={(event) => {
                        setRow(member.user_id, { amount: event.target.value });
                      }}
                    />
                  ) : null}
                  {(isHolder || row?.included) && method === 'shares' ? (
                    <TextField
                      label={t('kitty.form.sharesFor', { name: member.display_name })}
                      inputMode="numeric"
                      value={row?.shares ?? '1'}
                      error={errors[`shares-${member.user_id}`]}
                      onChange={(event) => {
                        setRow(member.user_id, { shares: event.target.value });
                      }}
                    />
                  ) : null}
                </li>
              );
            })}
          </ul>
          {errors.members ? (
            <p id="members-error" className="text-sm text-danger">
              {errors.members}
            </p>
          ) : null}
        </fieldset>
      </fieldset>

      <fieldset className="space-y-5">
        <legend className="mb-3 text-base font-bold tracking-tight text-fg">
          {t('kitty.form.rules')}
        </legend>
        <MoneyField
          label={t('kitty.form.alertLevel')}
          currency={currency}
          optional
          help={t('kitty.form.alertLevelHelp')}
          value={alertLevel}
          error={errors.alert}
          onChange={(event) => {
            setAlertLevel(event.target.value);
          }}
        />
        <RadioGroup<CloseRule>
          legend={t('kitty.form.closeRule')}
          variant="cards"
          value={closeRule}
          onChange={setCloseRule}
          options={CLOSE_RULES.map((value) => ({
            value,
            label: t(closeRuleLabel[value]),
            description: t(closeRuleHelp[value]),
          }))}
        />
        <RadioGroup<UnexplainedTreatment>
          legend={t('kitty.form.treatment')}
          variant="cards"
          value={treatment}
          onChange={setTreatment}
          options={(['holder_absorbs', 'split_equally'] as const).map((value) => ({
            value,
            label: t(treatmentLabel[value]),
            description: t(treatmentHelp[value]),
          }))}
        />
        <RadioGroup<TopUpBasis>
          legend={t('kitty.form.topUpBasis')}
          value={topUpBasis}
          onChange={setTopUpBasis}
          options={(['pledge_method', 'spend_so_far'] as const).map((value) => ({
            value,
            label: t(topUpBasisLabel[value]),
          }))}
        />
        <Checkbox
          label={t('kitty.form.monthly')}
          description={t('kitty.form.monthlyHelp')}
          checked={monthly}
          onChange={(event) => {
            setMonthly(event.target.checked);
          }}
        />
        {monthly ? (
          <RadioGroup<RepeatLeftover>
            legend={t('kitty.form.leftover')}
            value={leftover}
            onChange={setLeftover}
            options={(['carry_over', 'return'] as const).map((value) => ({
              value,
              label: t(leftoverLabel[value]),
            }))}
          />
        ) : null}
        <Checkbox
          label={t('kitty.form.startNow')}
          description={
            holder === meId ? t('kitty.form.startNowHelp') : t('kitty.form.startNowOtherHelp')
          }
          checked={startNow}
          onChange={(event) => {
            setStartNow(event.target.checked);
          }}
        />
      </fieldset>

      <p className="text-sm text-fg-muted">{t('kitty.form.neverMoves')}</p>
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <ButtonLink to={cancelTo} variant="ghost">
          {t('common.cancel')}
        </ButtonLink>
        <Button type="submit" loading={create.isPending}>
          {t('kitty.form.submit')}
        </Button>
      </div>
    </form>
  );
}
