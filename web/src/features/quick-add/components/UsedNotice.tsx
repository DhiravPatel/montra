import { useEffect, useRef, useState } from 'react';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { IconButton } from '@/shared/components/IconButton';
import { transactionPath } from '@/shared/config/paths';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { quickAddErrorMessage } from '../errors';
import type { QuickAddUseResult } from '../types';
import { useUndoUse } from '../useQuickUse';

/** How long Undo stays offered (paused while the notice is hovered or focused). */
export const UNDO_MS = 8000;

interface UsedNoticeProps {
  result: QuickAddUseResult;
  onClose: () => void;
}

/**
 * "Recorded" with Undo (the existing void) and a link to edit, for a few
 * seconds. Fixed to the viewport so it never moves the page's layout; the
 * timer pauses on hover and focus (WCAG 2.2.1).
 */
export function UsedNotice({ result, onClose }: UsedNoticeProps) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const undo = useUndoUse();
  const [paused, setPaused] = useState(false);
  const [undone, setUndone] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const closeRef = useRef(onClose);
  useEffect(() => {
    closeRef.current = onClose;
  });

  // Hovering or focusing the notice pauses its timer (WCAG 2.2.1), as toasts do.
  useEffect(() => {
    const node = ref.current;
    if (!node) return;
    const pause = () => {
      setPaused(true);
    };
    const resume = (event: Event) => {
      if (
        event instanceof FocusEvent &&
        event.relatedTarget instanceof Node &&
        node.contains(event.relatedTarget)
      ) {
        return;
      }
      setPaused(false);
    };
    node.addEventListener('pointerenter', pause);
    node.addEventListener('pointerleave', resume);
    node.addEventListener('focusin', pause);
    node.addEventListener('focusout', resume);
    return () => {
      node.removeEventListener('pointerenter', pause);
      node.removeEventListener('pointerleave', resume);
      node.removeEventListener('focusin', pause);
      node.removeEventListener('focusout', resume);
    };
  }, []);

  useEffect(() => {
    if (paused || undo.isPending || undo.isError) return;
    const timer = window.setTimeout(() => {
      closeRef.current();
    }, UNDO_MS);
    return () => {
      window.clearTimeout(timer);
    };
  }, [paused, undone, undo.isPending, undo.isError]);

  const amount = result.transaction?.amount ?? result.transfer?.from_amount;
  const txId = result.transaction?.id ?? result.transfer?.from_transaction_id;
  return (
    <div
      ref={ref}
      role="status"
      className="fixed inset-x-4 bottom-24 z-[60] flex items-start gap-3 rounded-xl border border-line bg-surface p-4 text-sm text-fg shadow-overlay sm:inset-x-auto sm:end-6 sm:bottom-6 sm:w-96"
    >
      <Icon
        name={undone ? 'undo' : 'check-circle'}
        className={undone ? 'mt-0.5 text-fg-muted' : 'mt-0.5 text-success'}
      />
      <div className="min-w-0 flex-1">
        <p className="font-semibold">
          {undone
            ? t('quickAdd.used.undone', { name: result.template.name })
            : t('quickAdd.used.title', { name: result.template.name })}
        </p>
        {!undone && amount ? <p className="mt-1 text-fg-muted">{formatMoney(amount)}</p> : null}
        {undo.isError ? (
          <p className="mt-1 text-danger">{quickAddErrorMessage(undo.error, t, formatLocale)}</p>
        ) : null}
        {!undone ? (
          <div className="mt-3 flex flex-wrap gap-2">
            <Button
              size="sm"
              variant="secondary"
              loading={undo.isPending}
              onClick={() => {
                undo.mutate(result, {
                  onSuccess: () => {
                    setUndone(true);
                  },
                });
              }}
            >
              <Icon name="undo" className="size-4" />
              {t('quickAdd.used.undo')}
            </Button>
            {txId ? (
              <ButtonLink size="sm" variant="ghost" to={transactionPath(txId)}>
                {t('quickAdd.used.edit')}
              </ButtonLink>
            ) : null}
          </div>
        ) : null}
      </div>
      <IconButton
        icon="x"
        size="sm"
        label={t('common.dismissNotification')}
        className="-me-2 -mt-2"
        onClick={onClose}
      />
    </div>
  );
}
