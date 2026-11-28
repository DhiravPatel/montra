import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useT } from '@/shared/i18n/I18nContext';
import { moneyMapApi } from '../api';
import { moneyMapErrorMessage, moneyMapFieldErrors } from '../errors';
import { moneyMapKeys } from '../keys';
import {
  DECISIONS,
  type FieldName,
  ROLES,
  TYPE_REQUIRED,
  decisionLabel,
  fieldLabel,
  manualFields,
  pulledFields,
  roleLabelKey,
  sectionTypes,
  typeLabelKey,
} from '../labels';
import type { MoneyMapEntry, MoneyMapEntrySection, MoneyMapFields } from '../types';

const MAX: Partial<Record<FieldName, number>> = {
  label: 120,
  institution: 120,
  branch: 120,
  nominee: 120,
  sum_assured: 60,
  location: 200,
  frequency: 60,
  note: 1000,
  phone: 24,
  email: 254,
};

type Values = Partial<Record<FieldName, string>>;

function initialValues(entry: MoneyMapEntry | null): Values {
  const out: Values = {};
  if (!entry) return out;
  for (const [key, value] of Object.entries(entry.fields)) {
    if (typeof value === 'string') out[key as FieldName] = value;
  }
  return out;
}

/** Only the fields that apply, without blanks (the server refuses others). */
function toFields(values: Values, allowed: readonly FieldName[]): MoneyMapFields {
  const out: Record<string, string> = {};
  for (const name of allowed) {
    const value = values[name]?.trim();
    if (value) out[name] = value;
  }
  return out;
}

/**
 * What a paste into "Last 4 characters" keeps: the last 4 letters or digits
 * (`cut` when more were pasted), or null when the text goes in as it is.
 */
function pastedLast4(text: string): { kept: string; cut: boolean } | null {
  const alnum = text.replace(/[^A-Za-z0-9]/g, '');
  if (!alnum || (alnum === text && alnum.length <= 4)) return null;
  return { kept: alnum.slice(-4), cut: alnum.length > 4 };
}

/**
 * Adds or edits an entry typed by the person, or the person's own fields on
 * a pulled record. Every text field carries the "never enter passwords or
 * full numbers" hint; refused text is shown on its field.
 */
export function EntryDialog({
  section,
  entry,
  onClose,
}: {
  section: MoneyMapEntrySection;
  /** Null adds a typed entry. */
  entry: MoneyMapEntry | null;
  onClose: () => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const toast = useToast();
  const allowed = entry?.source_type ? pulledFields[entry.source_type] : manualFields[section];
  /**
   * The stored entry the form was filled from. A save sends its version, so
   * a change made elsewhere meanwhile answers VERSION_CONFLICT instead of
   * being overwritten.
   */
  const [base, setBase] = useState(entry);
  const [values, setValues] = useState<Values>(() => initialValues(entry));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  /** A save was refused as stale: said until the next save. */
  const [conflict, setConflict] = useState<string | null>(null);
  if (conflict && entry && base && entry.version !== base.version) {
    // The reloaded entry arrived: show what is stored now.
    setBase(entry);
    setValues(initialValues(entry));
    setErrors({});
  }
  /** A pasted number was cut to its last 4 characters (said in the field's help). */
  const [last4Cut, setLast4Cut] = useState(false);
  const [key] = useState(newIdempotencyKey);
  const save = useMutation({
    mutationFn: (fields: MoneyMapFields) =>
      base
        ? moneyMapApi.updateEntry(base.id, fields, base.version)
        : moneyMapApi.createEntry({ section, fields }, key),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: moneyMapKeys.all });
      toast.show({ tone: 'success', title: t('moneyMap.entry.saved') });
      onClose();
    },
    onError: (failure) => {
      if (hasErrorCode(failure, 'VERSION_CONFLICT')) {
        setErrors({});
        setConflict(moneyMapErrorMessage(failure, t));
        void queryClient.invalidateQueries({ queryKey: moneyMapKeys.all });
        return;
      }
      setErrors(moneyMapFieldErrors(failure, t));
      setError(moneyMapErrorMessage(failure, t));
    },
  });
  const set = (name: FieldName, value: string) => {
    setValues((current) => ({ ...current, [name]: value }));
  };
  const validate = (): Record<string, string> => {
    const out: Record<string, string> = {};
    if (entry?.source_type) return out;
    const has = (name: FieldName) => Boolean(values[name]?.trim());
    if (section === 'people') {
      if (!has('label')) out.label = t('moneyMap.entry.nameRequired');
      if (!has('phone') && !has('email')) out.phone = t('moneyMap.entry.reachRequired');
    } else if (TYPE_REQUIRED.includes(section)) {
      if (!has('type')) out.type = t('moneyMap.entry.typeRequired');
    } else if (!has('label')) {
      out.label = t('moneyMap.entry.labelRequired');
    }
    const last4 = values.last4?.trim();
    if (last4 && !/^[A-Za-z0-9]{1,4}$/.test(last4)) out.last4 = t('moneyMap.errors.masked_only');
    return out;
  };
  const hint = t('moneyMap.entry.secretHint');
  const field = (name: FieldName) => {
    const label = t(fieldLabel(name, section));
    const value = values[name] ?? '';
    const err = errors[name];
    switch (name) {
      case 'type': {
        const kinds = sectionTypes[section] ?? [];
        return (
          <Select
            key={name}
            label={label}
            placeholder={t('moneyMap.entry.chooseType')}
            optional={!TYPE_REQUIRED.includes(section)}
            options={kinds.map((kind) => {
              const k = typeLabelKey(kind);
              return { value: kind, label: k ? t(k) : kind };
            })}
            value={value}
            error={err}
            onChange={(event) => {
              set(name, event.target.value);
            }}
          />
        );
      }
      case 'role':
        return (
          <Select
            key={name}
            label={label}
            placeholder={t('moneyMap.entry.chooseRole')}
            optional
            options={ROLES.map((role) => {
              const k = roleLabelKey(role);
              return { value: role, label: k ? t(k) : role };
            })}
            value={value}
            error={err}
            onChange={(event) => {
              set(name, event.target.value);
            }}
          />
        );
      case 'decision':
        return (
          <Select
            key={name}
            label={label}
            options={DECISIONS.map((decision) => ({
              value: decision,
              label: t(decisionLabel[decision]),
            }))}
            value={value || 'decide_later'}
            error={err}
            onChange={(event) => {
              set(name, event.target.value);
            }}
          />
        );
      case 'note':
        return (
          <TextArea
            key={name}
            label={label}
            optional
            help={hint}
            maxLength={MAX.note}
            value={value}
            error={err}
            onChange={(event) => {
              set(name, event.target.value);
            }}
          />
        );
      case 'renewal_on':
        return (
          <TextField
            key={name}
            type="date"
            label={label}
            optional
            value={value}
            error={err}
            onChange={(event) => {
              set(name, event.target.value);
            }}
          />
        );
      case 'last4':
        return (
          <TextField
            key={name}
            label={label}
            optional
            help={
              <>
                {t('moneyMap.entry.last4Help')}{' '}
                <span role="status">{last4Cut ? t('moneyMap.entry.last4Kept') : null}</span>
              </>
            }
            maxLength={4}
            inputMode="text"
            autoComplete="off"
            value={value}
            error={err}
            onPaste={(event) => {
              // A browser cuts a longer paste to its first 4 characters (the
              // wrong ones): keep the last 4 letters or digits instead, so the
              // full number never reaches the form or the server.
              const pasted = pastedLast4(event.clipboardData.getData('text'));
              if (!pasted) return;
              event.preventDefault();
              set(name, pasted.kept);
              setLast4Cut(pasted.cut);
            }}
            onChange={(event) => {
              set(name, event.target.value);
              setLast4Cut(false);
            }}
          />
        );
      default: {
        const required =
          !entry?.source_type && name === 'label' && !TYPE_REQUIRED.includes(section);
        // A phone number follows the server's rule (+ and the country code, or 10 digits).
        const help =
          name === 'phone' ? t('moneyMap.entry.phoneHelp') : name === 'email' ? undefined : hint;
        return (
          <TextField
            key={name}
            label={label}
            optional={!required}
            help={help}
            type={name === 'email' ? 'email' : name === 'phone' ? 'tel' : 'text'}
            maxLength={MAX[name]}
            autoComplete="off"
            value={value}
            error={err}
            onChange={(event) => {
              set(name, event.target.value);
            }}
          />
        );
      }
    }
  };
  const title = entry ? t('moneyMap.entry.editTitle') : t('moneyMap.entry.addTitle');
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={title}
      description={t('moneyMap.entry.secretHint')}
      busy={save.isPending}
      size="lg"
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          const local = validate();
          setErrors(local);
          if (Object.keys(local).length > 0) return;
          setError(null);
          setConflict(null);
          save.mutate(toFields(values, allowed));
        }}
      >
        <FormAlert tone="warning" message={conflict} />
        <FormAlert message={error} />
        {allowed.map((name) => field(name))}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={save.isPending}>
            {t('common.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
