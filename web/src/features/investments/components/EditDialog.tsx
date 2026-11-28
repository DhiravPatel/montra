import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useAccounts } from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { investmentsApi } from '../api';
import { investmentErrorMessage, investmentFieldErrors } from '../errors';
import { cleanDecimal, todayIn } from '../form';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { COMPOUNDINGS, compoundingLabel, goldFormLabel, isDeposit, isProjectable } from '../labels';
import { useHoldingAction } from '../useHoldingAction';
import type { Compounding, GoldForm, HoldingDetail, HoldingPatch } from '../types';
import type { MessageKey } from '@/shared/i18n/types';

const WHOLE = /^\d+$/;
const DECIMAL = /^\d+(\.\d+)?$/;

/** The SIP fields as the dialog keeps them (strings, as typed). */
interface SipFields {
  sipOn: boolean;
  sipAmount: string;
  sipDay: string;
  sipStart: string;
  sipEnd: string;
}

/**
 * Checks deposit terms and the SIP before sending, by field name as the
 * API reports them (tenure_months, sip.day, …). Returns message keys.
 */
function editProblems(
  input: {
    termsEditable: boolean;
    fd: boolean;
    rate: string;
    months: string;
    days: string;
    sipAllowed: boolean;
  } & SipFields,
): Record<string, MessageKey> {
  const out: Record<string, MessageKey> = {};
  if (input.termsEditable) {
    if (!DECIMAL.test(input.rate.trim())) out.rate_percent = 'investments.edit.rateInvalid';
    const months = input.months.trim();
    if (!WHOLE.test(months)) out.tenure_months = 'investments.edit.wholeNumber';
    else if (Number(months) > 1200) out.tenure_months = 'investments.edit.monthsRange';
    if (input.fd) {
      const days = input.days.trim() || '0';
      if (!WHOLE.test(days)) out.tenure_days = 'investments.edit.wholeNumber';
      else if (Number(days) > 365) out.tenure_days = 'investments.edit.daysRange';
    }
  }
  if (input.sipAllowed && input.sipOn) {
    const amount = cleanDecimal(input.sipAmount);
    if (!DECIMAL.test(amount) || Number(amount) <= 0) {
      out['sip.amount'] = 'investments.edit.sipAmountRequired';
    }
    const day = input.sipDay.trim();
    if (!WHOLE.test(day) || Number(day) < 1 || Number(day) > 28) {
      out['sip.day'] = 'investments.edit.sipDayInvalid';
    }
    if (!input.sipStart) out['sip.start'] = 'investments.edit.sipStartRequired';
    else if (input.sipEnd && input.sipEnd < input.sipStart) {
      out['sip.end'] = 'investments.edit.sipEndOrder';
    }
  }
  return out;
}

interface EditDialogProps {
  detail: HoldingDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

/**
 * Edit a holding (PATCH with the version shown): labels only (masked_only
 * for an account or folio number), the linked account, the maturity date,
 * the bank's maturity figure for a deposit ("" removes it), the PPF/EPF
 * estimate rate, an active FD's or RD's terms (rate, tenure, an FD's
 * compounding) and a SIP schedule for other types (switched off, it is
 * cleared with clear_sip). Fields are checked before sending and coded
 * field errors show on their fields. Only changed fields are sent. A change made elsewhere
 * answers VERSION_CONFLICT: the holding reloads and the dialog says so.
 * Mount it only while open, so each opening starts from the holding shown.
 */
export function EditDialog({ detail, open, onOpenChange }: EditDialogProps) {
  const { t, formatLocale } = useI18n();
  const holding = detail.holding;
  const terms = detail.terms;
  const accounts = useAccounts();
  const user = useCurrentUser();
  // What the dialog opened with: only fields changed from it are sent, so a
  // reload after a conflict never reverts what someone else changed.
  const [initial] = useState(() => ({
    label: holding.label,
    institution: holding.institution_label ?? '',
    ref: holding.ref_last4 ?? '',
    goldForm: holding.gold_form ?? 'physical',
    accountId: holding.linked_account?.id ?? '',
    counted: holding.counted_in_account,
    maturityDate: holding.maturity?.date ?? '',
    bank: terms.bank_maturity?.amount ?? '',
    projRate: terms.projection_rate_percent ?? '',
    projContrib: terms.projection_contribution?.amount ?? '',
    notes: detail.notes ?? '',
    rate: terms.rate_percent ?? '',
    months: terms.tenure_months === undefined ? '' : String(terms.tenure_months),
    days: terms.tenure_days === undefined ? '' : String(terms.tenure_days),
    compounding: terms.compounding ?? 'quarterly',
    sipOn: holding.sip !== undefined,
    sipAmount: holding.sip?.amount.amount ?? '',
    sipDay: holding.sip === undefined ? '' : String(holding.sip.day),
    sipStart: holding.sip?.start ?? '',
    sipEnd: holding.sip?.end ?? '',
  }));
  const [form, setForm] = useState(initial);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const save = useHoldingAction(holding.id, (body: HoldingPatch) =>
    investmentsApi.update(holding.id, body),
  );
  const deposit = isDeposit(holding.holding_type);
  const fd = holding.holding_type === 'fd';
  // An FD's or RD's terms change only while it is active (409 holding_ended
  // afterwards); an RD compounds quarterly and runs in whole months.
  const termsEditable = deposit && holding.status === 'active';
  const sipAllowed = !deposit;
  const eligible = (accounts.data ?? []).filter(
    (account) =>
      account.id === initial.accountId ||
      (!account.is_liability &&
        account.status !== 'closed' &&
        account.currency === holding.currency),
  );

  type Form = typeof initial;
  function set<K extends keyof Form>(key: K, value: Form[K]) {
    setForm((current) => ({ ...current, [key]: value }));
  }

  function submit(event: { preventDefault: () => void }) {
    event.preventDefault();
    setErrors({});
    setFormError(null);
    const problems: Record<string, string> = Object.fromEntries(
      Object.entries(editProblems({ ...form, termsEditable, fd, sipAllowed })).map(
        ([field, key]) => [field, t(key)],
      ),
    );
    if (!form.label.trim()) problems.label = t('investments.new.labelRequired');
    if (Object.keys(problems).length > 0) {
      setErrors(problems);
      return;
    }
    const body: HoldingPatch = { version: holding.version };
    const changed = (key: keyof Form) => form[key] !== initial[key];
    if (changed('label')) body.label = form.label.trim();
    if (changed('institution')) body.institution_label = form.institution.trim();
    if (changed('ref')) body.ref_last4 = form.ref.trim();
    if (holding.holding_type === 'gold' && changed('goldForm')) body.gold_form = form.goldForm;
    if (changed('accountId')) body.linked_account_id = form.accountId;
    if (form.accountId && (changed('counted') || changed('accountId'))) {
      body.counted_in_account = form.counted;
    }
    if (!deposit && changed('maturityDate') && form.maturityDate) {
      body.maturity_date = form.maturityDate;
    }
    if (deposit && changed('bank')) body.bank_maturity = cleanDecimal(form.bank);
    if (isProjectable(holding.holding_type)) {
      if (changed('projRate')) body.projection_rate_percent = form.projRate.trim();
      if (form.projRate.trim() && changed('projContrib')) {
        body.projection_contribution = cleanDecimal(form.projContrib);
      }
    }
    if (termsEditable) {
      if (form.rate.trim() !== initial.rate) body.rate_percent = form.rate.trim();
      if (form.months.trim() !== initial.months) body.tenure_months = Number(form.months.trim());
      if (fd) {
        const days = form.days.trim() || '0';
        if (days !== (initial.days || '0')) body.tenure_days = Number(days);
        if (changed('compounding')) body.compounding = form.compounding;
      }
    }
    if (sipAllowed) {
      const sipChanged =
        changed('sipOn') ||
        cleanDecimal(form.sipAmount) !== initial.sipAmount ||
        form.sipDay.trim() !== initial.sipDay ||
        changed('sipStart') ||
        changed('sipEnd');
      if (form.sipOn && sipChanged) {
        body.sip = {
          amount: cleanDecimal(form.sipAmount),
          day: Number(form.sipDay.trim()),
          start: form.sipStart,
          ...(form.sipEnd ? { end: form.sipEnd } : {}),
        };
      } else if (!form.sipOn && initial.sipOn) {
        body.clear_sip = true;
      }
    }
    if (changed('notes')) body.notes = form.notes.trim();
    if (Object.keys(body).length === 1) {
      onOpenChange(false);
      return;
    }
    save.mutate(body, {
      onSuccess: () => {
        onOpenChange(false);
      },
      onError: (error) => {
        setErrors(investmentFieldErrors(error, t));
        setFormError(investmentErrorMessage(error, t, formatLocale));
      },
    });
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('investments.edit.title')}
      busy={save.isPending}
    >
      <form noValidate onSubmit={submit} className="space-y-4">
        <FormAlert message={formError} />
        <TextField
          label={t('investments.field.label')}
          help={t('investments.field.labelHelp')}
          value={form.label}
          error={errors.label}
          onChange={(event) => {
            set('label', event.target.value);
          }}
        />
        {holding.holding_type === 'gold' ? (
          <Select
            label={t('investments.field.goldForm')}
            value={form.goldForm}
            onChange={(event) => {
              set('goldForm', event.target.value as GoldForm);
            }}
            options={(['physical', 'digital', 'sgb'] as const).map((value) => ({
              value,
              label: t(goldFormLabel[value]),
            }))}
          />
        ) : null}
        <TextField
          label={t('investments.field.institution')}
          optional
          value={form.institution}
          error={errors.institution_label}
          onChange={(event) => {
            set('institution', event.target.value);
          }}
        />
        <TextField
          label={t('investments.field.ref')}
          help={t('investments.field.refHelp')}
          optional
          maxLength={4}
          value={form.ref}
          error={errors.ref_last4}
          onChange={(event) => {
            set('ref', event.target.value);
          }}
        />
        <Select
          label={t('investments.field.account')}
          help={t('investments.field.accountHelp')}
          optional
          value={form.accountId}
          error={errors.linked_account_id}
          onChange={(event) => {
            set('accountId', event.target.value);
            if (!event.target.value) set('counted', false);
          }}
          options={[
            { value: '', label: t('investments.field.noAccount') },
            ...eligible.map((account) => ({ value: account.id, label: account.name })),
          ]}
        />
        {form.accountId ? (
          <Checkbox
            label={t('investments.field.counted')}
            description={t('investments.field.countedHelp')}
            checked={form.counted}
            onChange={(event) => {
              set('counted', event.target.checked);
            }}
          />
        ) : null}
        {deposit ? (
          <TextField
            label={t('investments.field.bankMaturity')}
            help={t('investments.edit.bankHelp')}
            optional
            inputMode="decimal"
            value={form.bank}
            error={errors.bank_maturity}
            onChange={(event) => {
              set('bank', event.target.value);
            }}
          />
        ) : (
          <TextField
            type="date"
            label={t('investments.field.maturityDate')}
            optional
            value={form.maturityDate}
            error={errors.maturity_date}
            onChange={(event) => {
              set('maturityDate', event.target.value);
            }}
          />
        )}
        {isProjectable(holding.holding_type) ? (
          <>
            <TextField
              label={t('investments.field.projectionRate')}
              help={t('investments.edit.projectionHelp')}
              optional
              inputMode="decimal"
              value={form.projRate}
              error={errors.projection_rate_percent}
              onChange={(event) => {
                set('projRate', event.target.value);
              }}
            />
            <TextField
              label={t('investments.field.projectionContribution')}
              optional
              inputMode="decimal"
              value={form.projContrib}
              error={errors.projection_contribution}
              onChange={(event) => {
                set('projContrib', event.target.value);
              }}
            />
          </>
        ) : null}
        {deposit ? (
          <fieldset className="space-y-4">
            <legend className="text-sm font-semibold text-fg">{t('investments.new.terms')}</legend>
            {termsEditable ? (
              <>
                <TextField
                  label={t('investments.field.ratePercent')}
                  inputMode="decimal"
                  value={form.rate}
                  error={errors.rate_percent}
                  onChange={(event) => {
                    set('rate', event.target.value);
                  }}
                />
                <TextField
                  label={t('investments.field.months')}
                  inputMode="numeric"
                  value={form.months}
                  error={errors.tenure_months}
                  onChange={(event) => {
                    set('months', event.target.value);
                  }}
                />
                {fd ? (
                  <>
                    <TextField
                      label={t('investments.field.days')}
                      optional
                      inputMode="numeric"
                      value={form.days}
                      error={errors.tenure_days}
                      onChange={(event) => {
                        set('days', event.target.value);
                      }}
                    />
                    <Select
                      label={t('investments.field.compounding')}
                      value={form.compounding}
                      error={errors.compounding}
                      onChange={(event) => {
                        set('compounding', event.target.value as Compounding);
                      }}
                      options={COMPOUNDINGS.map((value) => ({
                        value,
                        label: t(compoundingLabel[value]),
                      }))}
                    />
                  </>
                ) : (
                  <p className="text-sm text-fg-muted">{t('investments.edit.rdTermsHelp')}</p>
                )}
              </>
            ) : (
              <p className="text-sm text-fg-muted">{t('investments.edit.termsEnded')}</p>
            )}
          </fieldset>
        ) : null}
        {sipAllowed ? (
          <fieldset className="space-y-4">
            <legend className="text-sm font-semibold text-fg">{t('investments.edit.sip')}</legend>
            <Checkbox
              label={t('investments.edit.sipOn')}
              description={
                initial.sipOn && !form.sipOn
                  ? t('investments.edit.sipOffHelp')
                  : t('investments.field.sipHelp')
              }
              checked={form.sipOn}
              onChange={(event) => {
                set('sipOn', event.target.checked);
                if (event.target.checked && !form.sipStart) set('sipStart', todayIn(user.timezone));
              }}
            />
            {form.sipOn ? (
              <>
                <TextField
                  label={t('investments.field.sipAmount')}
                  inputMode="decimal"
                  value={form.sipAmount}
                  error={errors['sip.amount'] ?? errors.sip}
                  onChange={(event) => {
                    set('sipAmount', event.target.value);
                  }}
                />
                <TextField
                  label={t('investments.field.sipDay')}
                  inputMode="numeric"
                  value={form.sipDay}
                  error={errors['sip.day']}
                  onChange={(event) => {
                    set('sipDay', event.target.value);
                  }}
                />
                <TextField
                  type="date"
                  label={t('investments.field.sipStart')}
                  value={form.sipStart}
                  error={errors['sip.start']}
                  onChange={(event) => {
                    set('sipStart', event.target.value);
                  }}
                />
                <TextField
                  type="date"
                  label={t('investments.field.sipEnd')}
                  optional
                  value={form.sipEnd}
                  error={errors['sip.end']}
                  onChange={(event) => {
                    set('sipEnd', event.target.value);
                  }}
                />
              </>
            ) : null}
          </fieldset>
        ) : null}
        <TextField
          label={t('investments.field.notes')}
          optional
          value={form.notes}
          error={errors.notes}
          onChange={(event) => {
            set('notes', event.target.value);
          }}
        />
        <div className="flex justify-end gap-2">
          <Button
            variant="secondary"
            type="button"
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('investments.cancel')}
          </Button>
          <Button type="submit" loading={save.isPending}>
            {t('investments.edit.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
