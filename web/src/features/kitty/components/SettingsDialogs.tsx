import { useState } from 'react';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { decimalToInput } from '@/shared/formatting/decimal';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { readAmount } from '../amount';
import { kittyApi } from '../api';
import {
  CLOSE_RULES,
  closeRuleHelp,
  closeRuleLabel,
  leftoverLabel,
  topUpBasisLabel,
  treatmentLabel,
} from '../labels';
import type {
  CloseRule,
  GroupDetail,
  KittyDetail,
  KittyPatch,
  RepeatLeftover,
  TopUpBasis,
  UnexplainedTreatment,
} from '../types';
import { useKittyAction } from '../useKittyAction';
import { DialogButtons, KittyAccountField } from './Dialogs';

/**
 * Kitty settings (creator, holder or admins, until closing starts): name,
 * low-balance alert, close rule, unexplained differences, top-up basis and
 * the monthly leftover. The holder changes only while it is a draft (the
 * new holder must accept).
 */
export function SettingsDialog({
  kitty,
  group,
  open,
  onOpenChange,
}: {
  kitty: KittyDetail;
  group: GroupDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const initialAlert = kitty.alert_level
    ? decimalToInput(kitty.alert_level.amount, formatLocale)
    : '';
  const [name, setName] = useState(kitty.name);
  const [alert, setAlert] = useState(initialAlert);
  const [rule, setRule] = useState<CloseRule>(kitty.close_rule);
  const [treatment, setTreatment] = useState<UnexplainedTreatment>(kitty.unexplained_treatment);
  const [basis, setBasis] = useState<TopUpBasis>(kitty.top_up_basis);
  const [leftover, setLeftover] = useState<RepeatLeftover>(kitty.repeat_leftover);
  const [holder, setHolder] = useState(kitty.holder.user_id);
  const [errors, setErrors] = useState<{ name?: string; alert?: string }>({});
  const action = useKittyAction(
    kitty.id,
    (body: KittyPatch) => kittyApi.update(kitty.id, body),
    'kitty.settings.done',
    {
      onDone: () => {
        onOpenChange(false);
      },
    },
  );
  const draft = kitty.state === 'draft';
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) action.clearError();
        onOpenChange(next);
      }}
      title={t('kitty.settings.title')}
      busy={action.pending}
      size="lg"
    >
      <form
        noValidate
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault();
          const next: { name?: string; alert?: string } = {};
          if (!name.trim()) next.name = t('kitty.form.nameRequired');
          const alertValue = readAmount(alert, kitty.currency, formatLocale, t, { optional: true });
          if (!alertValue.ok) next.alert = alertValue.error;
          setErrors(next);
          if (Object.keys(next).length > 0 || !alertValue.ok) return;
          const body: KittyPatch = { version: kitty.version };
          if (name.trim() !== kitty.name) body.name = name.trim();
          if (alert !== initialAlert) body.alert_level = alertValue.value;
          if (rule !== kitty.close_rule) body.close_rule = rule;
          if (treatment !== kitty.unexplained_treatment) body.unexplained_treatment = treatment;
          if (basis !== kitty.top_up_basis) body.top_up_basis = basis;
          if (kitty.repeat === 'monthly' && leftover !== kitty.repeat_leftover) {
            body.repeat_leftover = leftover;
          }
          if (draft && holder !== kitty.holder.user_id) body.holder_user_id = holder;
          action.run(body);
        }}
      >
        <FormAlert message={action.error} />
        <TextField
          label={t('kitty.form.name')}
          maxLength={60}
          autoComplete="off"
          value={name}
          error={errors.name}
          onChange={(event) => {
            setName(event.target.value);
          }}
        />
        {draft ? (
          <Select
            label={t('kitty.form.holder')}
            help={t('kitty.settings.holderHelp')}
            options={group.members
              .filter((member) => member.status === 'active')
              .map((member) => ({ value: member.user_id, label: member.display_name }))}
            value={holder}
            onChange={(event) => {
              setHolder(event.target.value);
            }}
          />
        ) : null}
        <MoneyField
          label={t('kitty.form.alertLevel')}
          currency={kitty.currency}
          optional
          help={t('kitty.settings.alertHelp')}
          value={alert}
          error={errors.alert}
          onChange={(event) => {
            setAlert(event.target.value);
          }}
        />
        <RadioGroup<CloseRule>
          legend={t('kitty.form.closeRule')}
          variant="cards"
          value={rule}
          onChange={setRule}
          options={CLOSE_RULES.map((value) => ({
            value,
            label: t(closeRuleLabel[value]),
            description: t(closeRuleHelp[value]),
          }))}
        />
        <RadioGroup<UnexplainedTreatment>
          legend={t('kitty.form.treatment')}
          value={treatment}
          onChange={setTreatment}
          options={(['holder_absorbs', 'split_equally'] as const).map((value) => ({
            value,
            label: t(treatmentLabel[value]),
          }))}
        />
        <RadioGroup<TopUpBasis>
          legend={t('kitty.form.topUpBasis')}
          value={basis}
          onChange={setBasis}
          options={(['pledge_method', 'spend_so_far'] as const).map((value) => ({
            value,
            label: t(topUpBasisLabel[value]),
          }))}
        />
        {kitty.repeat === 'monthly' ? (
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
        <DialogButtons
          pending={action.pending}
          submitLabel={t('kitty.settings.save')}
          onCancel={() => {
            onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}

/** The holder's account for "Held for others" in their Accounts (spec §1.7). */
export function HolderAccountDialog({
  kitty,
  open,
  onOpenChange,
}: {
  kitty: KittyDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const [accountId, setAccountId] = useState(kitty.my_account_id ?? '');
  const action = useKittyAction(
    kitty.id,
    (id: string) => kittyApi.setHolderAccount(kitty.id, id || null),
    'kitty.account.done',
    {
      onDone: () => {
        onOpenChange(false);
      },
    },
  );
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) action.clearError();
        onOpenChange(next);
      }}
      title={t('kitty.account.title')}
      description={t('kitty.account.body')}
      busy={action.pending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          action.run(accountId);
        }}
      >
        <FormAlert message={action.error} />
        <KittyAccountField
          currency={kitty.currency}
          value={accountId}
          label={t('kitty.account.label')}
          help={t('kitty.account.heldHelp')}
          noneLabel={t('kitty.account.noneChosen')}
          onChange={setAccountId}
        />
        <DialogButtons
          pending={action.pending}
          submitLabel={t('kitty.account.save')}
          onCancel={() => {
            onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}

/** Add a group member to the kitty (a late joiner gets an initial pledge, default 0). */
export function AddMemberDialog({
  kitty,
  group,
  open,
  onOpenChange,
}: {
  kitty: KittyDetail;
  group: GroupDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const [userId, setUserId] = useState('');
  const [pledge, setPledge] = useState('');
  const [errors, setErrors] = useState<{ user?: string; pledge?: string }>({});
  const action = useKittyAction(
    kitty.id,
    (body: { user_id: string; pledge?: string }) =>
      kittyApi.addMember(kitty.id, { version: kitty.version, ...body }),
    'kitty.members.doneAdded',
    {
      onDone: () => {
        setUserId('');
        setPledge('');
        onOpenChange(false);
      },
    },
  );
  const inKitty = new Set(
    kitty.members.filter((member) => member.in_kitty).map((member) => member.person.user_id),
  );
  const candidates = group.members.filter(
    (member) => member.status === 'active' && !inKitty.has(member.user_id),
  );
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) action.clearError();
        onOpenChange(next);
      }}
      title={t('kitty.members.addTitle')}
      description={t('kitty.members.addBody')}
      busy={action.pending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          const next: { user?: string; pledge?: string } = {};
          if (!userId) next.user = t('kitty.members.choose');
          const amount = readAmount(pledge, kitty.currency, formatLocale, t, {
            optional: true,
            allowZero: true,
          });
          if (!amount.ok) next.pledge = amount.error;
          setErrors(next);
          if (Object.keys(next).length > 0 || !amount.ok) return;
          action.run({ user_id: userId, ...(amount.value ? { pledge: amount.value } : {}) });
        }}
      >
        <FormAlert message={action.error} />
        {candidates.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('kitty.members.everyoneIn')}</p>
        ) : (
          <Select
            label={t('kitty.members.member')}
            placeholder={t('kitty.members.choose')}
            options={candidates.map((member) => ({
              value: member.user_id,
              label: member.display_name,
            }))}
            value={userId}
            error={errors.user}
            onChange={(event) => {
              setUserId(event.target.value);
            }}
          />
        )}
        <MoneyField
          label={t('kitty.members.pledge')}
          currency={kitty.currency}
          optional
          value={pledge}
          error={errors.pledge}
          onChange={(event) => {
            setPledge(event.target.value);
          }}
        />
        <DialogButtons
          pending={action.pending}
          submitLabel={t('kitty.members.add')}
          onCancel={() => {
            onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}
