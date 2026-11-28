import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { useToast } from '@/shared/components/toast/ToastContext';
import { giftEventPath, giftFamilyPath, ownedItemPath } from '@/shared/config/paths';
import { formatDate, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { afterGiftWrite, giftApi } from '../api';
import { giftErrorMessage } from '../errors';
import { voidedByText } from '../labels';
import type { Gift } from '../types';
import { AddedBy } from './AddedBy';
import { EditGiftDialog } from './EditGiftDialog';
import { EstimatedBadge } from './EstimatedBadge';
import { VoidGiftDialog } from './VoidGiftDialog';

/**
 * Edit and Void for a gift that counts, Restore for a voided one. Each
 * button's name repeats which gift ("Edit: Received from Sharma family,
 * ₹2,101.00"), so a list of gifts stays unambiguous. After voiding or
 * restoring, focus moves to the button that replaced the one used.
 */
function GiftActions({ gift, summary }: { gift: Gift; summary: string }) {
  const { t } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [voiding, setVoiding] = useState(false);
  // The button to focus once the list shows the gift voided (or restored).
  const focusNext = useRef<'restore' | 'edit' | null>(null);
  const restoreRef = useRef<HTMLButtonElement>(null);
  const editRef = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (focusNext.current === 'restore' && gift.voided) {
      focusNext.current = null;
      restoreRef.current?.focus();
    } else if (focusNext.current === 'edit' && !gift.voided) {
      focusNext.current = null;
      editRef.current?.focus();
    }
  }, [gift.voided]);
  const restore = useMutation({
    mutationFn: (version: number) => giftApi.restoreGift(gift.id, version),
    onSuccess: () => {
      afterGiftWrite(queryClient);
      toast.show({ tone: 'success', title: t('gifts.void.restored') });
      focusNext.current = 'edit';
    },
    onError: (error) => {
      if (hasErrorCode(error, 'VERSION_CONFLICT')) afterGiftWrite(queryClient);
    },
  });

  if (gift.voided) {
    return (
      <span className="flex flex-col items-end gap-1">
        <Button
          ref={restoreRef}
          variant="secondary"
          size="sm"
          loading={restore.isPending}
          aria-label={`${t('gifts.void.restore')}: ${summary}`}
          onClick={() => {
            restore.mutate(gift.version);
          }}
        >
          <Icon name="rotate-ccw" className="size-4" />
          {t('gifts.void.restore')}
        </Button>
        {restore.isError ? (
          <span role="alert" className="max-w-xs text-end text-sm font-medium text-danger">
            {giftErrorMessage(restore.error, t)}
          </span>
        ) : null}
      </span>
    );
  }
  return (
    <span className="flex flex-wrap justify-end gap-2">
      <Button
        ref={editRef}
        variant="secondary"
        size="sm"
        aria-label={`${t('gifts.gift.edit')}: ${summary}`}
        onClick={() => {
          setEditing(true);
        }}
      >
        <Icon name="pencil" className="size-4" />
        {t('gifts.gift.edit')}
      </Button>
      <Button
        variant="ghost"
        size="sm"
        aria-label={`${t('gifts.void.button')}: ${summary}`}
        onClick={() => {
          setVoiding(true);
        }}
      >
        <Icon name="ban" className="size-4" />
        {t('gifts.void.button')}
      </Button>
      {editing ? <EditGiftDialog gift={gift} open={editing} onOpenChange={setEditing} /> : null}
      {voiding ? (
        <VoidGiftDialog
          gift={gift}
          open={voiding}
          onOpenChange={setVoiding}
          onVoided={() => {
            focusNext.current = 'restore';
          }}
        />
      ) : null}
    </span>
  );
}

/**
 * One gift: who, at which event, which way, the amount (estimated for items)
 * and who added it. A voided gift stays in the list (history is kept),
 * marked voided with its reason and counted in no total.
 */
export function GiftRow({ gift, showEvent = true }: { gift: Gift; showEvent?: boolean }) {
  const { t, formatLocale } = useI18n();
  const money = useFormatMoney();
  const way = gift.direction === 'given' ? t('gifts.gift.givenTo') : t('gifts.gift.receivedFrom');
  const summary = `${way} ${gift.family.name}, ${money(gift.amount)}`;
  const voidedAt = parseTimestamp(gift.voided_at);
  return (
    <li className="flex flex-wrap items-start justify-between gap-3 py-3">
      <span className="flex min-w-0 items-start gap-2">
        <Icon
          name={gift.direction === 'given' ? 'arrow-up' : 'arrow-down'}
          className="mt-1 size-4 shrink-0 text-fg-muted"
        />
        <span className="min-w-0">
          <span className={cx('block font-medium', gift.voided ? 'text-fg-muted' : 'text-fg')}>
            {way}{' '}
            <Link
              to={giftFamilyPath(gift.family.id)}
              className="underline-offset-4 hover:underline"
            >
              {gift.family.name}
            </Link>
          </span>
          <span className="block text-sm text-fg-muted">
            {formatLocalDate(gift.gift_date, formatLocale)}
            {showEvent && gift.event ? (
              <>
                {' · '}
                <Link
                  to={giftEventPath(gift.event.id)}
                  className="underline-offset-4 hover:underline"
                >
                  {gift.event.title}
                </Link>
              </>
            ) : null}
            {gift.item_name ? ` · ${gift.item_name}` : ''}
            {gift.envelope_number
              ? ` · ${t('gifts.gift.envelope', { number: gift.envelope_number })}`
              : ''}
          </span>
          {gift.note ? <span className="block text-sm text-fg">{gift.note}</span> : null}
          {gift.voided ? (
            <>
              <span className="mt-1 flex flex-wrap items-center gap-2">
                <StatusBadge tone="neutral" icon="ban">
                  {t('gifts.void.badge')}
                </StatusBadge>
                <span className="text-sm text-fg-muted">{t('gifts.void.notCounted')}</span>
              </span>
              {gift.void_reason ? (
                <span className="block text-sm text-fg">
                  {t('gifts.void.reasonLine', { reason: gift.void_reason })}
                </span>
              ) : null}
              {gift.voided_by && voidedAt ? (
                <span className="block text-sm text-fg-muted">
                  {voidedByText(gift.voided_by, formatDate(voidedAt, formatLocale), t)}
                </span>
              ) : null}
            </>
          ) : null}
          {gift.owned_item_id && gift.added_by.kind === 'you' ? (
            <Link
              to={ownedItemPath(gift.owned_item_id)}
              className="block text-sm underline-offset-4 hover:underline"
            >
              {t('gifts.gift.openOwnedItem')}
            </Link>
          ) : null}
          <AddedBy addedBy={gift.added_by} />
        </span>
      </span>
      <span className="flex flex-col items-end gap-2">
        <span className="flex items-center gap-2">
          <MoneyText
            money={gift.amount}
            className={cx('font-semibold', gift.voided ? 'text-fg-muted line-through' : 'text-fg')}
          />
          {gift.voided ? (
            <span className="sr-only">({t('gifts.void.amountNotCounted')})</span>
          ) : null}
          {gift.estimated ? <EstimatedBadge /> : null}
        </span>
        <GiftActions gift={gift} summary={summary} />
      </span>
    </li>
  );
}
