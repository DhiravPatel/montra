import { Alert } from '@/shared/components/Alert';
import { IconButton } from '@/shared/components/IconButton';
import { Select, type SelectGroup, type SelectOption } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import type { Tag } from '@/shared/finance/types';
import { useI18n } from '@/shared/i18n/I18nContext';
import { ACTION_KINDS, type ActionDraft, newAction, NOTE_MAX, PAYER_MAX } from '../draft';
import type { ActionKind, AutomationActionDTO } from '../types';
import { inGroups, withSaved } from '../pickerOptions';
import { MerchantPicker, TagPicker } from './Pickers';

export interface ActionOptions {
  categories: readonly SelectOption[];
  tags: readonly Tag[];
  envelopes: readonly SelectGroup[];
  envelopesLoading: boolean;
  groups: readonly SelectOption[];
  groupsLoading: boolean;
  /** Kinds whose feature is not available here (GET /automation/rules). */
  unavailable: ReadonlySet<string>;
}

interface ActionRowProps {
  action: ActionDraft;
  index: number;
  options: ActionOptions;
  /** Kinds other actions already use (each kind at most once). */
  usedKinds: ReadonlySet<ActionKind>;
  /** The saved action, for the names of tags that are gone. */
  saved: AutomationActionDTO | undefined;
  canRemove: boolean;
  errorFor: (path: string) => string | undefined;
  onChange: (next: ActionDraft) => void;
  onRemove: () => void;
}

/** One action: what to do, then the values it needs. */
export function ActionRow({
  action: a,
  index,
  options,
  usedKinds,
  saved,
  canRemove,
  errorFor,
  onChange,
  onRemove,
}: ActionRowProps) {
  const { t } = useI18n();
  const n = index + 1;
  const at = `actions[${String(index)}]`;
  const id = `action-${a.key}`;
  const set = (patch: Partial<ActionDraft>) => {
    onChange({ ...a, ...patch });
  };
  const missing = t('automation.value.removedRecord');
  const unavailable = options.unavailable.has(a.kind) || !a.available;

  const kindOptions = ACTION_KINDS.map((kind) => {
    const off = options.unavailable.has(kind);
    return {
      value: kind,
      label: off
        ? t('automation.action.unavailableOption', { action: t(`automation.action.${kind}`) })
        : t(`automation.action.${kind}`),
      disabled: kind !== a.kind && (usedKinds.has(kind) || off),
    };
  });

  let values = null;
  switch (a.kind) {
    case 'set_category':
      values = (
        <Select
          id={`${id}-ref`}
          label={t('automation.field.category')}
          placeholder={t('automation.picker.choose')}
          options={withSaved(options.categories, a.refId, a.refName, missing)}
          value={a.refId}
          error={errorFor(`${at}.ref_id`)}
          onChange={(event) => {
            set({ refId: event.target.value });
          }}
        />
      );
      break;
    case 'set_merchant':
      values = (
        <MerchantPicker
          id={`${id}-ref`}
          label={t('automation.field.merchant')}
          value={a.refId}
          savedName={a.refName}
          error={errorFor(`${at}.ref_id`)}
          onChange={(refId, refName) => {
            set({ refId, refName });
          }}
        />
      );
      break;
    case 'add_tags':
    case 'remove_tags':
      values = (
        <TagPicker
          id={`${id}-tags`}
          legend={t('automation.action.tags')}
          tags={options.tags}
          value={a.tagIds}
          savedTags={saved?.tags ?? []}
          error={errorFor(`${at}.tag_ids`)}
          onChange={(tagIds) => {
            set({ tagIds });
          }}
        />
      );
      break;
    case 'append_note':
      values = (
        <TextArea
          id={`${id}-text`}
          label={t('automation.action.note')}
          help={t('automation.action.noteHelp')}
          maxLength={NOTE_MAX}
          rows={3}
          value={a.text}
          error={errorFor(`${at}.text`)}
          onChange={(event) => {
            set({ text: event.target.value });
          }}
        />
      );
      break;
    case 'mark_reimbursable':
      values = (
        <TextField
          id={`${id}-text`}
          label={t('automation.action.payer')}
          help={t('automation.action.payerHelp')}
          maxLength={PAYER_MAX}
          value={a.text}
          error={errorFor(`${at}.text`)}
          onChange={(event) => {
            set({ text: event.target.value });
          }}
        />
      );
      break;
    case 'assign_envelope': {
      const groups = options.envelopes;
      values = (
        <Select
          id={`${id}-ref`}
          label={t('automation.action.envelope')}
          help={t('automation.action.envelopeHelp')}
          placeholder={
            options.envelopesLoading
              ? t('automation.picker.loading')
              : t('automation.picker.choose')
          }
          options={inGroups(groups, a.refId) ? [] : withSaved([], a.refId, a.refName, missing)}
          groups={groups}
          value={a.refId}
          error={errorFor(`${at}.ref_id`)}
          onChange={(event) => {
            set({ refId: event.target.value });
          }}
        />
      );
      break;
    }
    case 'propose_group':
      values = (
        <div className="space-y-2">
          <Select
            id={`${id}-ref`}
            label={t('automation.action.group')}
            placeholder={
              options.groupsLoading ? t('automation.picker.loading') : t('automation.picker.choose')
            }
            options={withSaved(options.groups, a.refId, a.refName, missing)}
            value={a.refId}
            error={errorFor(`${at}.ref_id`)}
            onChange={(event) => {
              set({ refId: event.target.value });
            }}
          />
          <p className="text-sm text-fg-muted">{t('automation.action.groupHelp')}</p>
        </div>
      );
      break;
    case 'notify':
      values = <p className="text-sm text-fg-muted">{t('automation.action.notifyHelp')}</p>;
      break;
    case 'stop_processing':
      values = <p className="text-sm text-fg-muted">{t('automation.action.stopHelp')}</p>;
      break;
  }

  return (
    <fieldset className="relative space-y-3 rounded-lg bg-surface-muted p-4">
      <legend className="float-start min-h-11 pe-12 pt-2 text-sm font-semibold text-fg">
        {t('automation.action.legend', { n })}
      </legend>
      {canRemove ? (
        <IconButton
          icon="trash"
          label={t('automation.action.remove', { n })}
          className="absolute end-2 top-2"
          onClick={onRemove}
        />
      ) : null}
      <div className="clear-both" />
      <Select
        id={`${id}-kind`}
        label={t('automation.action.kind')}
        options={kindOptions}
        value={a.kind}
        error={errorFor(`${at}.kind`)}
        onChange={(event) => {
          const kind = ACTION_KINDS.find((item) => item === event.target.value);
          if (kind) onChange({ ...newAction(kind), key: a.key });
        }}
      />
      {unavailable ? <Alert tone="warning">{t('automation.action.unavailable')}</Alert> : null}
      {values}
    </fieldset>
  );
}
