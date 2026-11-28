import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type SyntheticEvent, useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { errorDetailCode } from '@/shared/finance/domainErrors';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterGiftWrite, giftApi } from '../api';
import { giftErrorMessage } from '../errors';
import type { Gift } from '../types';

/**
 * Void a gift entered by mistake (history is kept): it stays in every list,
 * marked voided with the optional reason, but counts nowhere until it is
 * restored. A stale version (or a gift voided elsewhere) reloads the lists.
 */
export function VoidGiftDialog({
  gift,
  open,
  onOpenChange,
  onVoided,
}: {
  gift: Gift;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onVoided: () => void;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [reason, setReason] = useState('');
  const voidGift = useMutation({
    mutationFn: (version: number) =>
      giftApi.voidGift(gift.id, { version, ...(reason.trim() ? { reason: reason.trim() } : {}) }),
    onSuccess: () => {
      afterGiftWrite(queryClient);
      toast.show({ tone: 'success', title: t('gifts.void.done') });
      onVoided();
      onOpenChange(false);
    },
    onError: (error) => {
      // Changed or voided elsewhere: show the latest (the next attempt sends its version).
      if (hasErrorCode(error, 'VERSION_CONFLICT') || errorDetailCode(error) === 'gift_voided') {
        afterGiftWrite(queryClient);
      }
    },
  });
  const submit = (e: SyntheticEvent) => {
    e.preventDefault();
    if (voidGift.isPending) return;
    voidGift.mutate(gift.version);
  };
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('gifts.void.title')}
      description={t('gifts.void.body')}
      busy={voidGift.isPending}
    >
      <form onSubmit={submit} className="space-y-4" noValidate>
        <FormAlert message={voidGift.isError ? giftErrorMessage(voidGift.error, t) : null} />
        <TextField
          label={t('gifts.void.reason')}
          optional
          maxLength={200}
          help={t('gifts.void.reasonHelp')}
          value={reason}
          onChange={(e) => {
            setReason(e.target.value);
          }}
        />
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <Button
            variant="secondary"
            disabled={voidGift.isPending}
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('common.cancel')}
          </Button>
          <Button type="submit" variant="danger" loading={voidGift.isPending}>
            {t('gifts.void.confirm')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
