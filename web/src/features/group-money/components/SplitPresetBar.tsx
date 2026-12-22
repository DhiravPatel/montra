import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useFormContext, useWatch } from 'react-hook-form';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { Select } from '@/shared/components/Select';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useI18n } from '@/shared/i18n/I18nContext';
import { groupMoneyApi } from '../api';
import { groupMoneyErrorMessage } from '../errors';
import { groupMoneyKeys } from '../keys';
import type { SplitShape } from '../splitForm';
import { applyPreset, isPresetMethod, presetMembers } from '../splitPresets';
import type { SplitPreset } from '../types';
import { TextPromptDialog } from './TextPromptDialog';

const NAME_MAX = 60;

/**
 * Saved splits for the add-expense form: apply one (it sets the method and
 * each person's percentage or shares), save the split on screen, and rename
 * or delete saved ones (their creator or a group admin). A preset only
 * fills in the form; the expense is checked and split as usual.
 */
export function SplitPresetBar({ groupId, canSave }: { groupId: string; canSave: boolean }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const { control, getValues, setValue } = useFormContext<SplitShape>();
  const method = useWatch({ control, name: 'splitMethod' });
  const presets = useQuery({
    queryKey: groupMoneyKeys.splitPresets(groupId),
    queryFn: ({ signal }) => groupMoneyApi.splitPresets(groupId, signal),
  });
  const [chosen, setChosen] = useState('');
  const [saving, setSaving] = useState(false);
  const [managing, setManaging] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [key, setKey] = useState(newIdempotencyKey);
  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: groupMoneyKeys.splitPresets(groupId) });
  const message = (failure: unknown) => groupMoneyErrorMessage(failure, t, formatLocale);

  const create = useMutation({
    mutationFn: (name: string) => {
      if (!isPresetMethod(method)) throw new Error('not a preset method');
      return groupMoneyApi.createSplitPreset(
        groupId,
        { name, split_method: method, members: presetMembers(getValues('participants')) },
        key,
      );
    },
  });

  const list = presets.data ?? [];
  const apply = (id: string) => {
    setChosen(id);
    const preset = list.find((item) => item.id === id);
    if (!preset) return;
    setValue('splitMethod', preset.split_method, { shouldDirty: true });
    setValue('participants', applyPreset(preset, getValues('participants')), {
      shouldDirty: true,
      shouldValidate: true,
    });
    toast.show({ tone: 'info', title: t('groupMoney.presets.applied', { name: preset.name }) });
  };

  const savable = canSave && isPresetMethod(method);
  if (list.length === 0 && !savable) return null;

  return (
    <div className="space-y-3 rounded-lg border border-line p-4">
      {list.length > 0 ? (
        <Select
          label={t('groupMoney.presets.use')}
          help={t('groupMoney.presets.useHelp')}
          placeholder={t('groupMoney.presets.choose')}
          value={chosen}
          options={list.map((preset) => ({
            value: preset.id,
            label: preset.usable
              ? preset.name
              : t('groupMoney.presets.needsFix', { name: preset.name }),
            disabled: !preset.usable,
          }))}
          onChange={(event) => {
            apply(event.target.value);
          }}
        />
      ) : null}
      <div className="flex flex-wrap gap-2">
        {savable ? (
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setError(null);
              setKey(newIdempotencyKey());
              setSaving(true);
            }}
          >
            <Icon name="bookmark" className="size-4" />
            {t('groupMoney.presets.save')}
          </Button>
        ) : null}
        {list.length > 0 ? (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              setManaging(true);
            }}
          >
            {t('groupMoney.presets.manage')}
          </Button>
        ) : null}
      </div>
      <TextPromptDialog
        open={saving}
        onOpenChange={setSaving}
        title={t('groupMoney.presets.saveTitle')}
        description={t('groupMoney.presets.saveBody')}
        label={t('groupMoney.presets.name')}
        required
        requiredMessage={t('groupMoney.presets.nameRequired')}
        maxLength={NAME_MAX}
        confirmLabel={t('groupMoney.presets.saveConfirm')}
        pending={create.isPending}
        error={error}
        onConfirm={(name) => {
          if (create.isPending) return;
          setError(null);
          create.mutate(name.trim(), {
            onSuccess: (preset) => {
              setSaving(false);
              setChosen(preset.id);
              void refresh();
              toast.show({
                tone: 'success',
                title: t('groupMoney.presets.saved', { name: preset.name }),
              });
            },
            onError: (failure) => {
              setError(message(failure));
            },
          });
        }}
      />
      <ManagePresets
        groupId={groupId}
        presets={list}
        open={managing}
        onOpenChange={setManaging}
        onChanged={() => {
          setChosen('');
          void refresh();
        }}
      />
    </div>
  );
}

function ManagePresets({
  groupId,
  presets,
  open,
  onOpenChange,
  onChanged,
}: {
  groupId: string;
  presets: readonly SplitPreset[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onChanged: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const [renaming, setRenaming] = useState<SplitPreset | null>(null);
  const [deleting, setDeleting] = useState<SplitPreset | null>(null);
  const [error, setError] = useState<string | null>(null);
  const rename = useMutation({
    mutationFn: ({ preset, name }: { preset: SplitPreset; name: string }) =>
      groupMoneyApi.updateSplitPreset(groupId, preset.id, { name, version: preset.version }),
  });
  const remove = useMutation({
    mutationFn: (preset: SplitPreset) =>
      groupMoneyApi.deleteSplitPreset(groupId, preset.id, preset.version),
  });
  const message = (failure: unknown) => groupMoneyErrorMessage(failure, t, formatLocale);

  return (
    <>
      <Dialog
        open={open && !renaming && !deleting}
        onOpenChange={onOpenChange}
        title={t('groupMoney.presets.manageTitle')}
        description={t('groupMoney.presets.manageBody')}
      >
        <ul className="divide-y divide-line">
          {presets.map((preset) => (
            <li key={preset.id} className="flex flex-wrap items-center gap-2 py-3">
              <div className="min-w-0 flex-1">
                <p className="font-semibold text-fg">{preset.name}</p>
                <p className="text-sm text-fg-muted">
                  {preset.members
                    .map((member) =>
                      t(
                        preset.split_method === 'percentage'
                          ? 'groupMoney.presets.memberPercent'
                          : 'groupMoney.presets.memberShares',
                        { name: member.display_name, value: member.value },
                      ),
                    )
                    .join(' · ')}
                </p>
                {preset.usable ? null : (
                  <p className="text-sm text-warning">{t('groupMoney.presets.memberLeft')}</p>
                )}
              </div>
              {preset.can_manage ? (
                <>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={t('groupMoney.presets.renameItem', { name: preset.name })}
                    onClick={() => {
                      setError(null);
                      setRenaming(preset);
                    }}
                  >
                    {t('groupMoney.presets.rename')}
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={t('groupMoney.presets.deleteItem', { name: preset.name })}
                    onClick={() => {
                      setError(null);
                      setDeleting(preset);
                    }}
                  >
                    {t('groupMoney.presets.delete')}
                  </Button>
                </>
              ) : null}
            </li>
          ))}
        </ul>
      </Dialog>
      <TextPromptDialog
        open={renaming !== null}
        onOpenChange={(next) => {
          if (!next) setRenaming(null);
        }}
        title={t('groupMoney.presets.renameTitle')}
        description={renaming?.name ?? ''}
        label={t('groupMoney.presets.name')}
        required
        requiredMessage={t('groupMoney.presets.nameRequired')}
        maxLength={NAME_MAX}
        confirmLabel={t('groupMoney.presets.rename')}
        pending={rename.isPending}
        error={error}
        onConfirm={(name) => {
          if (!renaming || rename.isPending) return;
          rename.mutate(
            { preset: renaming, name: name.trim() },
            {
              onSuccess: () => {
                setRenaming(null);
                onChanged();
              },
              onError: (failure) => {
                setError(message(failure));
                onChanged();
              },
            },
          );
        }}
      />
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(next) => {
          if (!next) setDeleting(null);
        }}
        title={t('groupMoney.presets.deleteTitle')}
        description={t('groupMoney.presets.deleteBody', { name: deleting?.name ?? '' })}
        confirmLabel={t('groupMoney.presets.delete')}
        pending={remove.isPending}
        error={error}
        onConfirm={() => {
          if (!deleting || remove.isPending) return;
          remove.mutate(deleting, {
            onSuccess: () => {
              toast.show({ tone: 'success', title: t('groupMoney.presets.deleted') });
              setDeleting(null);
              onChanged();
            },
            onError: (failure) => {
              setError(message(failure));
              onChanged();
            },
          });
        }}
      />
    </>
  );
}
