import { type SyntheticEvent, useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useT } from '@/shared/i18n/I18nContext';
import { isRelation, RELATIONS, relationLabel } from '../labels';
import type { FamilyValues } from '../familyValues';

/** A family / person card: name, relation, city label, notes and the people under it. */
export function FamilyForm({
  initial,
  submitLabel,
  pending,
  error,
  onSubmit,
  onCancel,
}: {
  initial: FamilyValues;
  submitLabel: string;
  pending: boolean;
  error: string | null;
  onSubmit: (values: FamilyValues) => void;
  onCancel?: () => void;
}) {
  const t = useT();
  const [values, setValues] = useState(initial);
  const [nameError, setNameError] = useState<string | undefined>(undefined);
  const set = (patch: Partial<FamilyValues>) => {
    setValues((v) => ({ ...v, ...patch }));
  };
  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    if (!values.name.trim()) {
      setNameError(t('gifts.family.nameRequired'));
      return;
    }
    setNameError(undefined);
    onSubmit(values);
  };
  return (
    <form onSubmit={submit} className="space-y-4" noValidate>
      <FormAlert message={error} />
      <p className="text-sm text-fg-muted">{t('gifts.family.privateNote')}</p>
      <TextField
        label={t('gifts.family.name')}
        value={values.name}
        maxLength={120}
        error={nameError}
        onChange={(event) => {
          set({ name: event.target.value });
        }}
      />
      <Select
        label={t('gifts.family.relation')}
        optional
        placeholder={t('gifts.family.relationNone')}
        options={RELATIONS.map((r) => ({ value: r, label: t(relationLabel[r]) }))}
        value={values.relation}
        onChange={(event) => {
          const v = event.target.value;
          set({ relation: isRelation(v) ? v : '' });
        }}
      />
      <TextField
        label={t('gifts.family.city')}
        optional
        value={values.city}
        maxLength={80}
        onChange={(event) => {
          set({ city: event.target.value });
        }}
      />
      <TextArea
        label={t('gifts.family.members')}
        help={t('gifts.family.membersHelp')}
        optional
        rows={3}
        value={values.members}
        onChange={(event) => {
          set({ members: event.target.value });
        }}
      />
      <TextArea
        label={t('gifts.family.notes')}
        optional
        rows={3}
        maxLength={2000}
        value={values.notes}
        onChange={(event) => {
          set({ notes: event.target.value });
        }}
      />
      <div className="flex flex-wrap gap-2">
        <Button type="submit" loading={pending}>
          {submitLabel}
        </Button>
        {onCancel ? (
          <Button variant="secondary" onClick={onCancel} disabled={pending}>
            {t('common.cancel')}
          </Button>
        ) : null}
      </div>
    </form>
  );
}
