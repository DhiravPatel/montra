import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { Select } from '@/shared/components/Select';
import { Spinner } from '@/shared/components/Spinner';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { ownedItemPath } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterItemWrite, ownedApi, useAccessoryChoices } from '../api';
import { isStaleItemError, ownedErrorMessage } from '../errors';
import { ownedKeys } from '../keys';
import { isEnded, itemChoiceLabel, statusLook } from '../labels';
import type { OwnedItem, OwnedItemDetail, OwnedItemPatch, OwnedItemRef } from '../types';
import { DialogButtons } from './DialogButtons';

interface LinkWrite {
  /** The accessory: the item whose parent changes. */
  accessoryId: string;
  patch: OwnedItemPatch;
}

/**
 * A change to another item's accessory link (the PATCH is on the
 * accessory, with its own version). Both items are refreshed afterwards;
 * a stale version reloads them and the picker so the next try is current.
 */
function useAccessoryWrite(parentId: string) {
  const queryClient = useQueryClient();
  const refresh = (accessoryId: string) => {
    void queryClient.invalidateQueries({ queryKey: ownedKeys.item(accessoryId) });
    void queryClient.invalidateQueries({ queryKey: ownedKeys.item(parentId) });
  };
  return useMutation({
    mutationFn: ({ accessoryId, patch }: LinkWrite) => ownedApi.update(accessoryId, patch),
    onSuccess: (accessory) => {
      afterItemWrite(queryClient, accessory);
      refresh(accessory.id);
    },
    onError: (error, { accessoryId }) => {
      if (isStaleItemError(error)) {
        refresh(accessoryId);
        void queryClient.invalidateQueries({ queryKey: ownedKeys.accessoryChoices() });
      }
    },
  });
}

/** Items that can become this item's accessory: active, not linked, without accessories. */
function linkCandidates(item: OwnedItemDetail, choices: OwnedItem[]): OwnedItem[] {
  return choices.filter(
    (choice) =>
      choice.id !== item.id &&
      choice.id !== item.parent_item_id &&
      !choice.parent_item_id &&
      choice.accessory_count === 0,
  );
}

function LinkDialog({ item, onClose }: { item: OwnedItemDetail; onClose: () => void }) {
  const { t } = useI18n();
  const toast = useToast();
  const choices = useAccessoryChoices();
  const write = useAccessoryWrite(item.id);
  const [chosen, setChosen] = useState('');
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const candidates = choices.data ? linkCandidates(item, choices.data) : [];

  let body;
  if (choices.isPending) {
    body = <Spinner label={t('thingsIOwn.accessory.loading')} />;
  } else if (choices.isError) {
    body = (
      <Alert tone="danger">
        <p>{t('thingsIOwn.accessory.loadError')}</p>
        <Button
          variant="secondary"
          size="sm"
          loading={choices.isFetching}
          onClick={() => {
            void choices.refetch();
          }}
        >
          {t('common.retry')}
        </Button>
      </Alert>
    );
  } else if (candidates.length === 0) {
    body = (
      <div className="space-y-4">
        <p className="text-sm text-fg">{t('thingsIOwn.accessory.noCandidates')}</p>
        <div className="flex justify-end">
          <Button variant="secondary" onClick={onClose}>
            {t('common.close')}
          </Button>
        </div>
      </div>
    );
  } else {
    body = (
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (write.isPending) return;
          const candidate = candidates.find((choice) => choice.id === chosen);
          if (!candidate) {
            setFieldError(t('thingsIOwn.accessory.chooseRequired'));
            return;
          }
          setFieldError(undefined);
          setError(null);
          write.mutate(
            {
              accessoryId: candidate.id,
              patch: { version: candidate.version, parent_item_id: item.id },
            },
            {
              onSuccess: () => {
                toast.show({ tone: 'success', title: t('thingsIOwn.accessory.linked') });
                onClose();
              },
              onError: (failure) => {
                setError(ownedErrorMessage(failure, t));
              },
            },
          );
        }}
      >
        <FormAlert message={error} />
        <Select
          label={t('thingsIOwn.accessory.item')}
          placeholder={t('thingsIOwn.accessory.choose')}
          options={candidates.map((choice) => ({
            value: choice.id,
            label: itemChoiceLabel(choice),
          }))}
          help={t('thingsIOwn.accessory.linkHelp')}
          error={fieldError}
          value={chosen}
          onChange={(event) => {
            setChosen(event.target.value);
          }}
        />
        <DialogButtons
          pending={write.isPending}
          onCancel={onClose}
          submitLabel={t('thingsIOwn.accessory.linkSubmit')}
        />
      </form>
    );
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={t('thingsIOwn.accessory.linkTitle')}
      description={t('thingsIOwn.accessory.linkDescription', { name: item.name })}
      busy={write.isPending}
    >
      {body}
    </Dialog>
  );
}

/**
 * Accessories linked to this item (spec §5.4 D): their prices count in its
 * cost of ownership. One level only, so an accessory can't have its own;
 * linking and unlinking change the accessory (with its version).
 */
export function AccessoriesCard({ item, editable }: { item: OwnedItemDetail; editable: boolean }) {
  const { t } = useI18n();
  const toast = useToast();
  const write = useAccessoryWrite(item.id);
  const [linking, setLinking] = useState(false);
  const [unlinking, setUnlinking] = useState<OwnedItemRef | null>(null);
  const [unlinkError, setUnlinkError] = useState<string | null>(null);
  const isAccessory = Boolean(item.parent_item_id);
  // An accessory can't have accessories of its own: nothing to show or link.
  if (item.accessories.length === 0 && (!editable || isAccessory)) return null;

  return (
    <Card
      title={t('thingsIOwn.detail.accessories')}
      description={t('thingsIOwn.accessory.description')}
    >
      <div className="space-y-4">
        {item.accessories.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('thingsIOwn.accessory.empty')}</p>
        ) : (
          <ul className="divide-y divide-line">
            {item.accessories.map((accessory) => {
              const look = statusLook[accessory.status];
              return (
                <li
                  key={accessory.id}
                  className="flex flex-wrap items-center justify-between gap-2 py-3 first:pt-0 last:pb-0"
                >
                  <div className="min-w-0 space-y-1">
                    <TextLink to={ownedItemPath(accessory.id)} className="break-words">
                      {accessory.name}
                    </TextLink>
                    <div className="flex flex-wrap items-center gap-2 text-sm">
                      <MoneyText money={accessory.price} className="text-fg" />
                      <StatusBadge tone={look.tone} icon={look.icon}>
                        {t(look.label)}
                      </StatusBadge>
                    </div>
                  </div>
                  {editable && !isEnded(accessory.status) ? (
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={t('thingsIOwn.accessory.unlinkNamed', { name: accessory.name })}
                      onClick={() => {
                        setUnlinkError(null);
                        setUnlinking(accessory);
                      }}
                    >
                      {t('thingsIOwn.accessory.unlink')}
                    </Button>
                  ) : null}
                </li>
              );
            })}
          </ul>
        )}
        {editable && !isAccessory ? (
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setLinking(true);
            }}
          >
            <Icon name="link" className="size-4" />
            {t('thingsIOwn.accessory.link')}
          </Button>
        ) : null}
      </div>
      {linking ? (
        <LinkDialog
          item={item}
          onClose={() => {
            setLinking(false);
          }}
        />
      ) : null}
      <ConfirmDialog
        open={unlinking !== null}
        onOpenChange={(open) => {
          if (!open) setUnlinking(null);
        }}
        title={t('thingsIOwn.accessory.unlinkTitle')}
        description={t('thingsIOwn.accessory.unlinkBody', {
          name: unlinking?.name ?? '',
          parent: item.name,
        })}
        confirmLabel={t('thingsIOwn.accessory.unlinkConfirm')}
        tone="primary"
        pending={write.isPending}
        error={unlinkError}
        onConfirm={() => {
          if (!unlinking || write.isPending) return;
          setUnlinkError(null);
          write.mutate(
            {
              accessoryId: unlinking.id,
              patch: { version: unlinking.version, clear: ['parent_item_id'] },
            },
            {
              onSuccess: () => {
                toast.show({ tone: 'success', title: t('thingsIOwn.accessory.unlinked') });
                setUnlinking(null);
              },
              onError: (failure) => {
                setUnlinkError(ownedErrorMessage(failure, t));
              },
            },
          );
        }}
      />
    </Card>
  );
}
