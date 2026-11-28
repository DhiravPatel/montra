import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { iouPath } from '@/shared/config/paths';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { detailParam, errorDetail } from '@/shared/finance/domainErrors';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { isLocalDate } from '@/shared/formatting/dates';
import { minorToDecimal, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { formatMoney } from '@/shared/formatting/money';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey, Translate } from '@/shared/i18n/types';
import { groupMoneyApi } from '../api';
import { groupMoneyErrorMessage } from '../errors';
import { refreshAfterGroupWrite } from '../keys';
import type { People } from '../people';
import type { GroupConversionInput, GroupTransfer } from '../types';

const codeMessages: Readonly<Record<string, MessageKey>> = {
  no_balance_to_move: 'groupMoney.move.errors.no_balance_to_move',
  conversion_pending: 'groupMoney.move.errors.conversion_pending',
  group_balance_changed: 'groupMoney.move.errors.group_balance_changed',
  group_archived: 'groupMoney.move.errors.group_archived',
  record_limit_reached: 'groupMoney.move.errors.record_limit_reached',
  date_before_given: 'groupMoney.move.errors.date_before_given',
};

/** The coded answers of POST /lend-borrow/group-conversions, then the group money texts. */
function moveErrorMessage(error: unknown, t: Translate, locale: string): string {
  const detail = errorDetail(error, ['DOMAIN_RULE_VIOLATION', 'CONFLICT']);
  if (detail?.code === 'amount_exceeds_group_balance') {
    const max = detailParam(detail.params, 'max_minor');
    const currency = detailParam(detail.params, 'currency');
    if (max && currency && /^\d+$/.test(max)) {
      try {
        const amount = formatMoney(
          minorToDecimal(Number(max), exponentFor(undefined, currency)),
          currency,
          locale,
        );
        return t('groupMoney.move.errors.amount_exceeds_group_balance', { amount });
      } catch {
        // fall through to the generic text
      }
    }
    return t('groupMoney.move.errors.amount_exceeds_group_balance_generic');
  }
  const key = detail ? codeMessages[detail.code] : undefined;
  if (key) return t(key);
  if (hasErrorCode(error, 'IDEMPOTENCY_CONFLICT')) return t('finance.errors.maybeSaved');
  return groupMoneyErrorMessage(error, t, locale);
}

/**
 * Move to Lend & Borrow (spec §2.4 H): turn the balance between you and
 * another member into a shared IOU. Nothing changes in the group until the
 * other person confirms; then a settlement marked as moved is recorded.
 */
export function MoveToLendBorrowDialog({
  groupId,
  transfer,
  people,
  onClose,
}: {
  groupId: string;
  /** The pair's balance (involving you); null closes the dialog. */
  transfer: GroupTransfer | null;
  people: People;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const formatAmount = useFormatMoney();
  const other = transfer
    ? people.isMe(transfer.from_user_id)
      ? transfer.to_name
      : transfer.from_name
    : '';
  return (
    <Dialog
      open={transfer !== null}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={t('groupMoney.move.title')}
      description={
        transfer
          ? t('groupMoney.move.body', { name: other, amount: formatAmount(transfer.amount) })
          : undefined
      }
    >
      {transfer ? (
        <MoveForm
          key={`${transfer.from_user_id}-${transfer.to_user_id}`}
          groupId={groupId}
          transfer={transfer}
          people={people}
          other={other}
          onClose={onClose}
        />
      ) : null}
    </Dialog>
  );
}

function MoveForm({
  groupId,
  transfer,
  people,
  other,
  onClose,
}: {
  groupId: string;
  transfer: GroupTransfer;
  people: People;
  other: string;
  onClose: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const formatAmount = useFormatMoney();
  const toast = useToast();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const currencies = useCurrencies();
  const idempotency = useIdempotencyKey();
  const currency = transfer.amount.currency;
  const exponent = exponentFor(currencies.data, currency);
  const [amount, setAmount] = useState('');
  const [promiseDate, setPromiseDate] = useState('');
  const [note, setNote] = useState('');
  const [errors, setErrors] = useState<{ amount?: string; promise?: string }>({});
  const [formError, setFormError] = useState<string | null>(null);
  const otherId = people.isMe(transfer.from_user_id) ? transfer.to_user_id : transfer.from_user_id;
  const mutation = useMutation({
    mutationFn: (body: GroupConversionInput) =>
      groupMoneyApi.moveToLendBorrow(body, idempotency.key),
    onSuccess: (iou) => {
      idempotency.renew();
      void refreshAfterGroupWrite(queryClient);
      toast.show({ tone: 'success', title: t('groupMoney.move.done', { name: other }) });
      onClose();
      void navigate(iouPath(iou.id));
    },
    onError: (error) => {
      setFormError(moveErrorMessage(error, t, formatLocale));
    },
  });
  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        if (mutation.isPending) return;
        const next: { amount?: string; promise?: string } = {};
        let exact: string | null = null;
        if (amount.trim()) {
          const result = normalizeDecimalInput(amount, formatLocale, { exponent });
          if (result.ok) exact = result.value;
          else next.amount = decimalIssueMessage(result.issue, t, currency, exponent);
        }
        if (promiseDate && !isLocalDate(promiseDate)) next.promise = t('validation.dateInvalid');
        setErrors(next);
        if (next.amount ?? next.promise) return;
        setFormError(null);
        mutation.mutate({
          group_id: groupId,
          other_user_id: otherId,
          ...(exact ? { amount: exact } : {}),
          ...(promiseDate ? { promise_date: promiseDate } : {}),
          ...(note.trim() ? { note: note.trim() } : {}),
        });
      }}
    >
      <FormAlert message={formError} />
      <p className="text-sm text-fg">{t('groupMoney.move.how')}</p>
      <MoneyField
        label={t('groupMoney.move.amount')}
        currency={currency}
        optional
        help={t('groupMoney.move.amountHelp', { amount: formatAmount(transfer.amount) })}
        value={amount}
        error={errors.amount}
        onChange={(event) => {
          setAmount(event.target.value);
        }}
      />
      <TextField
        label={t('groupMoney.move.promiseDate')}
        type="date"
        optional
        value={promiseDate}
        error={errors.promise}
        onChange={(event) => {
          setPromiseDate(event.target.value);
        }}
      />
      <TextArea
        label={t('groupMoney.move.note')}
        optional
        help={t('groupMoney.move.noteHelp')}
        maxLength={2000}
        value={note}
        onChange={(event) => {
          setNote(event.target.value);
        }}
      />
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button variant="secondary" disabled={mutation.isPending} onClick={onClose}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" loading={mutation.isPending}>
          {t('groupMoney.move.submit')}
        </Button>
      </div>
    </form>
  );
}
