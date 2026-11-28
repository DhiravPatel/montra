import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { useToast } from '@/shared/components/toast/ToastContext';
import { detailCount, domainRuleCode } from '@/shared/finance/domainErrors';
import { useI18n } from '@/shared/i18n/I18nContext';
import { thinkTwiceApi } from '../api';
import { thinkTwiceErrorMessage } from '../errors';
import { useItemMutation } from '../hooks';
import type { WishlistItem, WishlistItemDetail } from '../types';
import { formatWaitAdjective } from '../wait';

interface BuyActionProps {
  item: WishlistItem;
  /** "Buy now anyway" while waiting, "Buy" at the decision. */
  label: string;
  variant?: 'primary' | 'secondary';
  onBought?: (item: WishlistItemDetail) => void;
}

/**
 * Decide to buy. While the wait is still running the person confirms first
 * ("You set a 7-day wait. Buy now?") and the item is marked impulse; if the
 * server answers impulse_needs_confirmation (the wait was lengthened
 * elsewhere) the same question is asked before resending.
 */
export function BuyAction({ item, label, variant = 'primary', onBought }: BuyActionProps) {
  const { t } = useI18n();
  const toast = useToast();
  const [confirmHours, setConfirmHours] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [inlineError, setInlineError] = useState<string | null>(null);
  const mutation = useItemMutation(item.id, (confirm: boolean) =>
    thinkTwiceApi.buy(item.id, item.version, confirm),
  );

  const buy = (confirm: boolean) => {
    if (mutation.isPending) return;
    setError(null);
    setInlineError(null);
    mutation.mutate(confirm, {
      onSuccess: (updated) => {
        setConfirmHours(null);
        toast.show({
          tone: 'success',
          title: updated.impulse ? t('thinkTwice.buy.doneImpulse') : t('thinkTwice.buy.done'),
          description: t('thinkTwice.buy.doneBody'),
        });
        onBought?.(updated);
      },
      onError: (failure) => {
        const rule = domainRuleCode(failure);
        if (rule?.code === 'impulse_needs_confirmation' && !confirm) {
          setConfirmHours(detailCount(rule.params, 'wait_hours') ?? item.wait.hours);
          return;
        }
        const message = thinkTwiceErrorMessage(failure, t);
        if (confirmHours !== null) setError(message);
        else setInlineError(message);
      },
    });
  };

  return (
    <>
      <Button
        variant={variant}
        loading={mutation.isPending && confirmHours === null}
        onClick={() => {
          if (item.status === 'waiting') {
            setError(null);
            setConfirmHours(item.wait.hours);
          } else {
            buy(false);
          }
        }}
      >
        <Icon name="shopping-bag" className="size-4" />
        {label}
      </Button>
      {inlineError ? (
        <p role="alert" className="text-sm text-danger">
          {inlineError}
        </p>
      ) : null}
      <ConfirmDialog
        open={confirmHours !== null}
        onOpenChange={(open) => {
          if (!open) setConfirmHours(null);
        }}
        tone="primary"
        title={t('thinkTwice.buy.impulseTitle')}
        description={
          <>
            <span className="block">
              {t('thinkTwice.buy.impulseBody', {
                wait: formatWaitAdjective(t, confirmHours ?? item.wait.hours),
              })}
            </span>
            <span className="mt-2 block">{t('thinkTwice.buy.impulseNote')}</span>
          </>
        }
        confirmLabel={t('thinkTwice.buy.impulseConfirm')}
        cancelLabel={t('thinkTwice.buy.impulseKeep')}
        pending={mutation.isPending}
        error={error}
        onConfirm={() => {
          buy(true);
        }}
      />
    </>
  );
}
