import { useState } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { Select } from '@/shared/components/Select';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextLink } from '@/shared/components/TextLink';
import { groupSettingsPath } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useT } from '@/shared/i18n/I18nContext';
import { type Choices, changedChoices, duplicateChoices, initialChoices } from '../mapping';
import { activeMembers } from '../people';
import type { GroupDetail, SplitwiseBatch } from '../types';

/**
 * Step 2: each Splitwise name is one current member of the group. Montra
 * pre-selects members whose display name is exactly the Splitwise name;
 * anyone who isn't in the group yet has to be invited first.
 */
export function MappingStep({
  group,
  batch,
  saving,
  error,
  onSave,
}: {
  group: GroupDetail;
  batch: SplitwiseBatch;
  saving: boolean;
  error: string | null;
  /** Sends the changes (or none) and moves on when every name is mapped. */
  onSave: (changes: Record<string, string>, allMapped: boolean) => void;
}) {
  const t = useT();
  const [choices, setChoices] = useState<Choices>(() => initialChoices(batch));
  const [submitted, setSubmitted] = useState(false);
  const members = activeMembers(group);
  const options = members.map((member) => ({ value: member.user_id, label: member.display_name }));
  const duplicates = duplicateChoices(batch, choices);
  const unmapped = batch.members.filter((member) => !choices[member.name]).map((m) => m.name);
  const nameOf = (userId: string) =>
    members.find((member) => member.user_id === userId)?.display_name ?? '';

  return (
    <Card title={t('splitwise.members.title')} description={t('splitwise.members.description')}>
      <form
        noValidate
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault();
          setSubmitted(true);
          if (saving || duplicates.size > 0) return;
          onSave(changedChoices(batch, choices), unmapped.length === 0);
        }}
      >
        <FormAlert message={error} />
        {submitted && duplicates.size > 0 ? (
          <FormAlert message={t('splitwise.members.fixDuplicates')} />
        ) : null}
        <ul className="divide-y divide-line">
          {batch.members.map((member) => {
            const chosen = choices[member.name] ?? '';
            const duplicateOf = duplicates.get(member.name);
            const suggested = member.suggested && chosen !== '' && chosen === member.user_id;
            return (
              <li key={member.name} className="space-y-2 py-4 first:pt-0 last:pb-0">
                <p className="flex flex-wrap items-center gap-2">
                  <span className="break-all font-semibold text-fg">{member.name}</span>
                  {suggested ? (
                    <StatusBadge tone="info" icon="check">
                      {t('splitwise.members.suggested')}
                    </StatusBadge>
                  ) : null}
                </p>
                <Select
                  label={t('splitwise.members.selectLabel', { name: member.name })}
                  placeholder={t('splitwise.members.placeholder')}
                  options={options}
                  value={chosen}
                  disabled={saving}
                  help={suggested ? t('splitwise.members.suggestedHelp') : undefined}
                  error={
                    duplicateOf
                      ? t('splitwise.members.duplicate', {
                          member: nameOf(chosen),
                          name: duplicateOf,
                        })
                      : undefined
                  }
                  onChange={(event) => {
                    const value = event.target.value;
                    setChoices((current) => ({ ...current, [member.name]: value }));
                  }}
                />
              </li>
            );
          })}
        </ul>
        {unmapped.length > 0 ? (
          <Alert
            tone="warning"
            title={t('splitwise.members.unmappedTitle', { count: unmapped.length })}
          >
            <p>{t('splitwise.members.unmappedNames', { names: unmapped.join(', ') })}</p>
            <p className="mt-2">{t('splitwise.members.inviteFirst')}</p>
            <p className="mt-2">
              <TextLink to={groupSettingsPath(group.id)}>
                {t('splitwise.members.inviteLink')}
              </TextLink>
            </p>
          </Alert>
        ) : null}
        <div className="flex justify-end">
          <Button type="submit" loading={saving}>
            {t('splitwise.members.save')}
            <Icon name="arrow-right" className="size-4" />
          </Button>
        </div>
      </form>
    </Card>
  );
}
