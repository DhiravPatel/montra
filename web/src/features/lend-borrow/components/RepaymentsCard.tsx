import { useState } from 'react';
import { Link } from 'react-router';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import type { Tone } from '@/shared/components/tones';
import { transactionPath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { lendBorrowApi, linkBody } from '../api';
import type { IouDetail, IouRepayment, LinkTarget } from '../types';
import { useIouAction } from '../useRecordAction';
import { AccountDialog, ReasonDialog } from './ActionDialogs';
import { usePersonName } from '../usePersonName';

const statusLook: Readonly<Record<IouRepayment['status'], { label: MessageKey; tone: Tone }>> = {
  reported: { label: 'lendBorrow.repayment.reported', tone: 'warning' },
  confirmed: { label: 'lendBorrow.repayment.confirmed', tone: 'success' },
  rejected: { label: 'lendBorrow.repayment.rejected', tone: 'neutral' },
};

type Pending = { kind: 'confirm' | 'reject' | 'link'; repayment: IouRepayment } | null;

/** Repayments (interest first, then principal) and forgiven amounts, with answers to reports. */
export function RepaymentsCard({ iou }: { iou: IouDetail }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const name = usePersonName();
  const [pending, setPending] = useState<Pending>(null);
  const close = () => {
    setPending(null);
  };
  const answer = useIouAction(
    iou.id,
    (
      input:
        | { kind: 'confirm'; repayment: IouRepayment; target: LinkTarget }
        | { kind: 'reject'; repayment: IouRepayment; reason: string },
    ) =>
      lendBorrowApi.answerRepayment(iou.id, input.repayment.id, input.kind, {
        version: input.repayment.version,
        ...(input.kind === 'confirm' ? linkBody(input.target) : {}),
        ...(input.kind === 'reject' && input.reason ? { reason: input.reason } : {}),
      }),
    (result) =>
      result.status === 'settled'
        ? 'lendBorrow.repayment.doneSettled'
        : pending?.kind === 'reject'
          ? 'lendBorrow.repayment.doneRejected'
          : 'lendBorrow.repayment.doneConfirmed',
    close,
  );
  const link = useIouAction(
    iou.id,
    (input: { repayment: IouRepayment; target: LinkTarget }) =>
      lendBorrowApi.linkRepaymentAccount(iou.id, input.repayment.id, input.target),
    'lendBorrow.account.doneLinked',
    close,
  );
  const canAnswer = (repayment: IouRepayment) =>
    repayment.status === 'reported' &&
    !repayment.recorded_by_me &&
    iou.my_role === 'lender' &&
    !iou.read_only;
  const canLink = (repayment: IouRepayment) =>
    repayment.status === 'confirmed' && !repayment.my_transaction_id && !iou.read_only;

  return (
    <Card title={t('lendBorrow.repayment.title')} description={t('lendBorrow.calc.interestFirst')}>
      {iou.repayments.length === 0 && iou.forgiven.length === 0 ? (
        <p className="text-fg-muted">{t('lendBorrow.repayment.empty')}</p>
      ) : (
        <ul className="divide-y divide-line">
          {iou.repayments.map((repayment) => {
            const look = statusLook[repayment.status];
            return (
              <li key={repayment.id} className="space-y-2 py-3.5 first:pt-0 last:pb-0">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p className="font-semibold text-fg">
                    <MoneyText money={repayment.amount} />{' '}
                    <span className="font-normal text-fg-muted">
                      · {formatLocalDate(repayment.paid_on, formatLocale)}
                      {repayment.method_label ? ` · ${repayment.method_label}` : ''}
                    </span>
                  </p>
                  <StatusBadge tone={look.tone}>{t(look.label)}</StatusBadge>
                </div>
                <p className="text-sm text-fg-muted">
                  {repayment.recorded_by_me
                    ? t('lendBorrow.repayment.byYou')
                    : t('lendBorrow.repayment.byThem', { name: name(iou.person) })}
                </p>
                {repayment.original_amount && repayment.fx_rate ? (
                  <p className="text-sm text-fg">
                    {t('lendBorrow.repayment.fx', {
                      original: formatMoney(repayment.original_amount),
                      rate: repayment.fx_rate,
                      from: repayment.original_amount.currency,
                      to: repayment.amount.currency,
                    })}
                  </p>
                ) : null}
                {repayment.status === 'confirmed' &&
                repayment.to_interest &&
                repayment.to_principal ? (
                  <p className="text-sm text-fg">
                    {t('lendBorrow.repayment.allocation', {
                      interest: formatMoney(repayment.to_interest),
                      principal: formatMoney(repayment.to_principal),
                    })}
                    {repayment.remaining_after
                      ? ` · ${t('lendBorrow.repayment.remainingAfter', { amount: formatMoney(repayment.remaining_after) })}`
                      : ''}
                  </p>
                ) : null}
                {repayment.status === 'reported' && repayment.recorded_by_me ? (
                  <p className="text-sm text-fg-muted">{t('lendBorrow.repayment.waitingLender')}</p>
                ) : null}
                {repayment.reject_reason ? (
                  <p className="text-sm text-fg">
                    {t('lendBorrow.repayment.rejectReason', { reason: repayment.reject_reason })}
                  </p>
                ) : null}
                {repayment.my_transaction_id ? (
                  <p className="text-sm">
                    {repayment.my_transaction_voided ? (
                      t('lendBorrow.repayment.voided')
                    ) : (
                      <Link
                        to={transactionPath(repayment.my_transaction_id)}
                        className="text-accent underline underline-offset-4"
                      >
                        {t('lendBorrow.repayment.openTransaction')}
                      </Link>
                    )}
                  </p>
                ) : null}
                {canAnswer(repayment) || canLink(repayment) ? (
                  <div className="flex flex-wrap gap-2">
                    {canAnswer(repayment) ? (
                      <>
                        <Button
                          size="sm"
                          onClick={() => {
                            answer.clearError();
                            setPending({ kind: 'confirm', repayment });
                          }}
                        >
                          <Icon name="check" className="size-4" />
                          {t('lendBorrow.repayment.confirm')}
                        </Button>
                        <Button
                          size="sm"
                          variant="secondary"
                          onClick={() => {
                            answer.clearError();
                            setPending({ kind: 'reject', repayment });
                          }}
                        >
                          <Icon name="x" className="size-4" />
                          {t('lendBorrow.repayment.reject')}
                        </Button>
                      </>
                    ) : null}
                    {canLink(repayment) ? (
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => {
                          link.clearError();
                          setPending({ kind: 'link', repayment });
                        }}
                      >
                        <Icon name="wallet" className="size-4" />
                        {t('lendBorrow.account.link')}
                      </Button>
                    ) : null}
                  </div>
                ) : null}
              </li>
            );
          })}
          {iou.forgiven.map((forgiven) => (
            <li key={forgiven.id} className="space-y-1 py-3.5 first:pt-0 last:pb-0">
              <p className="font-semibold text-fg">
                {forgiven.whole
                  ? t('lendBorrow.forgive.rowWhole', { amount: formatMoney(forgiven.amount) })
                  : t('lendBorrow.forgive.rowPart', { amount: formatMoney(forgiven.amount) })}{' '}
                <span className="font-normal text-fg-muted">
                  · {formatLocalDate(forgiven.forgiven_on, formatLocale)}
                </span>
              </p>
              {forgiven.counts_as_gift_given ? (
                <p className="text-sm text-fg-muted">{t('lendBorrow.forgive.gift')}</p>
              ) : null}
              {forgiven.to_interest && forgiven.to_principal ? (
                <p className="text-sm text-fg">
                  {t('lendBorrow.repayment.allocation', {
                    interest: formatMoney(forgiven.to_interest),
                    principal: formatMoney(forgiven.to_principal),
                  })}
                </p>
              ) : null}
            </li>
          ))}
        </ul>
      )}
      <AccountDialog
        open={pending?.kind === 'confirm'}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        title={t('lendBorrow.repayment.confirmTitle')}
        description={
          pending
            ? t('lendBorrow.repayment.confirmBody', {
                amount: formatMoney(pending.repayment.amount),
              })
            : undefined
        }
        submitLabel={t('lendBorrow.repayment.confirm')}
        currency={iou.currency}
        accountLabel={t('lendBorrow.repay.accountIn')}
        {...(pending ? { link: { iouId: iou.id, repaymentId: pending.repayment.id } } : {})}
        pending={answer.pending}
        error={answer.error}
        onSubmit={(target) => {
          if (pending) answer.run({ kind: 'confirm', repayment: pending.repayment, target });
        }}
      />
      <ReasonDialog
        open={pending?.kind === 'reject'}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        title={t('lendBorrow.repayment.rejectTitle')}
        description={t('lendBorrow.repayment.rejectBody')}
        label={t('lendBorrow.repayment.rejectReasonLabel')}
        help={t('lendBorrow.repayment.rejectReasonHelp')}
        submitLabel={t('lendBorrow.repayment.reject')}
        tone="danger"
        pending={answer.pending}
        error={answer.error}
        onSubmit={(reason) => {
          if (pending) answer.run({ kind: 'reject', repayment: pending.repayment, reason });
        }}
      />
      <AccountDialog
        open={pending?.kind === 'link'}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        title={t('lendBorrow.account.linkTitle')}
        description={t('lendBorrow.account.help')}
        submitLabel={t('lendBorrow.account.link')}
        currency={iou.currency}
        accountLabel={
          iou.my_role === 'lender'
            ? t('lendBorrow.repay.accountIn')
            : t('lendBorrow.repay.accountOut')
        }
        required
        {...(pending ? { link: { iouId: iou.id, repaymentId: pending.repayment.id } } : {})}
        pending={link.pending}
        error={link.error}
        onSubmit={(target) => {
          if (pending) link.run({ repayment: pending.repayment, target });
        }}
      />
    </Card>
  );
}
