import { useState } from 'react';
import { Link, useParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Fact, Facts } from '@/shared/components/Facts';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextLink } from '@/shared/components/TextLink';
import {
  groupBalancesPath,
  itemLoanPath,
  paths,
  transactionPath,
  withQuery,
} from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatDateTime, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useNow } from '@/shared/hooks/useNow';
import { useI18n } from '@/shared/i18n/I18nContext';
import { lendBorrowApi, useIou } from '../api';
import { AccountDialog, ReasonDialog } from '../components/ActionDialogs';
import { CalculationCard } from '../components/CalculationCard';
import { ForgiveDialog } from '../components/ForgiveDialog';
import { NoteCard } from '../components/NoteCard';
import { usePersonName } from '../usePersonName';
import { ProposalsCard } from '../components/ProposalsCard';
import { RepaymentDialog } from '../components/RepaymentDialog';
import { RepaymentsCard } from '../components/RepaymentsCard';
import { OverdueChip } from '../components/Rows';
import { RecordQueryState } from '../components/States';
import { TermsDialog, type TermsMode } from '../components/TermsDialog';
import { TimelineCard } from '../components/Timeline';
import { formatRate } from '../interest';
import { iouStatusLook, warningLook } from '../labels';
import type { DeclinedTransferAction, IouDetail, LinkTarget } from '../types';
import { useIouAction } from '../useRecordAction';

type DialogName = 'repay' | 'forgive' | 'decline' | 'confirm' | 'link' | TermsMode | null;

/** "Confirm the loan" / "Send it" / "Keep it private": what this record waits for from you. */
function ResponseCard({ iou, open }: { iou: IouDetail; open: (dialog: DialogName) => void }) {
  const { t } = useI18n();
  const name = usePersonName();
  const send = useIouAction(
    iou.id,
    () => lendBorrowApi.send(iou.id, iou.version),
    'lendBorrow.response.doneSent',
  );
  const keepPrivate = useIouAction(
    iou.id,
    () => lendBorrowApi.keepPrivate(iou.id, iou.version),
    'lendBorrow.response.doneKeptPrivate',
  );
  const { actions } = iou;
  if (!actions.confirm && !actions.decline && !actions.send && !actions.keep_private) return null;
  return (
    <Card
      title={
        actions.confirm
          ? t('lendBorrow.response.confirmTitle')
          : t('lendBorrow.response.draftTitle')
      }
      description={
        actions.confirm
          ? t('lendBorrow.response.confirmBody', { name: name(iou.person) })
          : t('lendBorrow.response.draftBody', { name: name(iou.person) })
      }
    >
      <div className="space-y-3">
        <FormAlert message={send.error ?? keepPrivate.error} />
        {iou.pending_conversion ? (
          <p className="text-sm text-fg">
            {t('lendBorrow.response.conversion', { group: iou.pending_conversion.group_name })}
          </p>
        ) : null}
        <div className="flex flex-wrap gap-2">
          {actions.confirm ? (
            <Button
              onClick={() => {
                open('confirm');
              }}
            >
              <Icon name="check" className="size-4" />
              {t('lendBorrow.response.confirm')}
            </Button>
          ) : null}
          {actions.propose_change && actions.confirm ? (
            <Button
              variant="secondary"
              onClick={() => {
                open('propose');
              }}
            >
              <Icon name="pencil" className="size-4" />
              {t('lendBorrow.response.suggest')}
            </Button>
          ) : null}
          {actions.decline ? (
            <Button
              variant="secondary"
              onClick={() => {
                open('decline');
              }}
            >
              <Icon name="x" className="size-4" />
              {t('lendBorrow.response.decline')}
            </Button>
          ) : null}
          {actions.send ? (
            <Button
              loading={send.pending}
              onClick={() => {
                send.run(undefined);
              }}
            >
              <Icon name="share" className="size-4" />
              {t('lendBorrow.response.send')}
            </Button>
          ) : null}
          {actions.keep_private ? (
            <Button
              variant="secondary"
              loading={keepPrivate.pending}
              onClick={() => {
                keepPrivate.run(undefined);
              }}
            >
              <Icon name="lock" className="size-4" />
              {t('lendBorrow.response.keepPrivate')}
            </Button>
          ) : null}
        </div>
      </div>
    </Card>
  );
}

/**
 * A loan the other person declined while your lending transfer was already
 * recorded: the money is still in (or out of) your account, with nothing
 * owed beside it. You decide: void it (the money never moved) or keep it
 * (it moved; it stays out of income and spending). Montra never voids it
 * on someone else's answer.
 */
function DeclinedTransferAlert({ iou }: { iou: IouDetail }) {
  const { t } = useI18n();
  const name = usePersonName();
  const resolve = useIouAction(
    iou.id,
    (choice: DeclinedTransferAction) =>
      lendBorrowApi.resolveDeclinedTransfer(iou.id, iou.version, choice),
    (result) =>
      result.timeline.at(-1)?.kind === 'declined_transfer_voided'
        ? 'lendBorrow.declined.doneVoided'
        : 'lendBorrow.declined.doneKept',
  );
  if (!iou.warnings.includes('declined_transfer_open')) return null;
  return (
    <Alert tone="warning" title={t('lendBorrow.declined.title', { name: name(iou.person) })}>
      <p>
        {iou.my_role === 'lender'
          ? t('lendBorrow.declined.bodyLent')
          : t('lendBorrow.declined.bodyBorrowed')}
      </p>
      <FormAlert message={resolve.error} />
      {iou.actions.resolve_declined_transfer ? (
        <div className="flex flex-wrap gap-2">
          <Button
            size="sm"
            variant="danger"
            loading={resolve.pending}
            onClick={() => {
              resolve.run('void');
            }}
          >
            <Icon name="x-circle" className="size-4" />
            {t('lendBorrow.declined.void')}
          </Button>
          <Button
            size="sm"
            variant="secondary"
            disabled={resolve.pending}
            onClick={() => {
              resolve.run('keep');
            }}
          >
            <Icon name="check" className="size-4" />
            {t('lendBorrow.declined.keep')}
          </Button>
        </div>
      ) : null}
      <p className="text-fg-muted">{t('lendBorrow.declined.help')}</p>
    </Alert>
  );
}

/** Send a reminder (lender, once a week) or mute reminders (borrower). */
function RemindersCard({ iou }: { iou: IouDetail }) {
  const { t, formatLocale } = useI18n();
  const now = useNow();
  const name = usePersonName();
  const remind = useIouAction(
    iou.id,
    () => lendBorrowApi.remind(iou.id),
    'lendBorrow.reminder.doneSent',
  );
  const mute = useIouAction(
    iou.id,
    (muted: boolean) => lendBorrowApi.mute(iou.id, muted),
    (result) =>
      result.reminders_muted ? 'lendBorrow.reminder.doneMuted' : 'lendBorrow.reminder.doneUnmuted',
  );
  if (iou.visibility !== 'shared' || iou.status !== 'open') return null;
  const last = parseTimestamp(iou.last_reminder_at);
  const next = parseTimestamp(iou.next_reminder_at);
  const nextAt = next !== null && next.getTime() > now ? next : null;
  if (iou.my_role === 'lender') {
    return (
      <Card title={t('lendBorrow.reminder.title')} description={t('lendBorrow.reminder.body')}>
        <div className="space-y-3">
          <FormAlert message={remind.error} />
          {iou.reminders_muted ? (
            <Alert tone="info">{t('lendBorrow.reminder.muted', { name: name(iou.person) })}</Alert>
          ) : null}
          {last ? (
            <p className="text-sm text-fg-muted">
              {t('lendBorrow.reminder.last', { date: formatDateTime(last, formatLocale) })}
            </p>
          ) : null}
          {!iou.reminders_muted && nextAt ? (
            <p className="text-sm text-fg-muted" id={`reminder-next-${iou.id}`}>
              {t('lendBorrow.reminder.next', { date: formatDateTime(nextAt, formatLocale) })}
            </p>
          ) : null}
          <Button
            variant="secondary"
            loading={remind.pending}
            disabled={!iou.actions.send_reminder}
            aria-describedby={
              nextAt && !iou.reminders_muted ? `reminder-next-${iou.id}` : undefined
            }
            onClick={() => {
              remind.run(undefined);
            }}
          >
            <Icon name="bell" className="size-4" />
            {t('lendBorrow.reminder.send')}
          </Button>
        </div>
      </Card>
    );
  }
  if (!iou.actions.mute_reminders && !iou.reminders_muted) return null;
  return (
    <Card title={t('lendBorrow.reminder.title')} description={t('lendBorrow.reminder.muteBody')}>
      <div className="space-y-3">
        <FormAlert message={mute.error} />
        <p className="text-sm text-fg">
          {iou.reminders_muted ? t('lendBorrow.reminder.youMuted') : t('lendBorrow.reminder.on')}
        </p>
        <Button
          variant="secondary"
          loading={mute.pending}
          disabled={!iou.actions.mute_reminders}
          onClick={() => {
            mute.run(!iou.reminders_muted);
          }}
        >
          <Icon name={iou.reminders_muted ? 'bell' : 'bell-off'} className="size-4" />
          {iou.reminders_muted ? t('lendBorrow.reminder.unmute') : t('lendBorrow.reminder.mute')}
        </Button>
      </div>
    </Card>
  );
}

function Details({ iou, open }: { iou: IouDetail; open: (dialog: DialogName) => void }) {
  const { t, formatLocale } = useI18n();
  const { actions } = iou;
  const lender = iou.my_role === 'lender';
  return (
    <Card title={t('lendBorrow.iou.details')}>
      <div className="space-y-5">
        <div className="rounded-lg bg-surface-muted p-4 sm:p-5">
          <p className="text-sm font-medium text-fg-muted">
            {lender ? t('lendBorrow.row.owesYou') : t('lendBorrow.row.youOwe')}
          </p>
          <p className="mt-1 text-3xl font-extrabold tracking-tight text-fg sm:text-4xl">
            <MoneyText money={iou.remaining} />
          </p>
          <p className="mt-1 text-sm text-fg-muted">{t('lendBorrow.recordedNotGuaranteed')}</p>
        </div>
        <Facts>
          <Fact label={t('lendBorrow.iou.principal')}>
            <MoneyText money={iou.principal} />
          </Fact>
          <Fact label={t('lendBorrow.iou.givenOn')}>
            {formatLocalDate(iou.given_on, formatLocale)}
          </Fact>
          <Fact label={t('lendBorrow.iou.promiseDate')}>
            {iou.promise_date
              ? formatLocalDate(iou.promise_date, formatLocale)
              : t('lendBorrow.iou.noPromise')}
          </Fact>
          <Fact label={t('lendBorrow.iou.interest')}>
            {iou.interest_rate_bp === undefined
              ? t('lendBorrow.iou.noInterest')
              : t('lendBorrow.iou.interestRate', {
                  rate: formatRate(iou.interest_rate_bp, formatLocale),
                })}
          </Fact>
          {iou.closed_on ? (
            <Fact label={t('lendBorrow.iou.closedOn')}>
              {formatLocalDate(iou.closed_on, formatLocale)}
            </Fact>
          ) : null}
          {iou.my_transaction_id ? (
            <Fact label={t('lendBorrow.iou.transaction')}>
              <Link
                to={transactionPath(iou.my_transaction_id)}
                className="text-accent underline underline-offset-4"
              >
                {t('lendBorrow.iou.openTransaction')}
              </Link>
            </Fact>
          ) : null}
        </Facts>
        {iou.shared_terms ? (
          <div className="space-y-1">
            <h3 className="text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
              {t('lendBorrow.iou.sharedTerms')}
            </h3>
            <p className="whitespace-pre-wrap break-words text-fg">{iou.shared_terms}</p>
          </div>
        ) : null}
        {iou.decline_reason ? (
          <p className="text-sm text-fg">
            {t('lendBorrow.iou.declineReason', { reason: iou.decline_reason })}
          </p>
        ) : null}
        <div className="flex flex-wrap gap-2">
          {actions.record_repayment ? (
            <Button
              onClick={() => {
                open('repay');
              }}
            >
              <Icon name="banknote" className="size-4" />
              {t('lendBorrow.repay.action')}
            </Button>
          ) : null}
          {actions.edit ? (
            <Button
              variant="secondary"
              onClick={() => {
                open('edit');
              }}
            >
              <Icon name="pencil" className="size-4" />
              {t('lendBorrow.terms.editAction')}
            </Button>
          ) : null}
          {actions.propose_change && !actions.confirm ? (
            <Button
              variant="secondary"
              onClick={() => {
                open('propose');
              }}
            >
              <Icon name="pencil" className="size-4" />
              {t('lendBorrow.response.suggest')}
            </Button>
          ) : null}
          {actions.link_account ? (
            <Button
              variant="secondary"
              onClick={() => {
                open('link');
              }}
            >
              <Icon name="wallet" className="size-4" />
              {t('lendBorrow.account.link')}
            </Button>
          ) : null}
          {actions.forgive ? (
            <Button
              variant="secondary"
              onClick={() => {
                open('forgive');
              }}
            >
              <Icon name="handshake" className="size-4" />
              {t('lendBorrow.forgive.action')}
            </Button>
          ) : null}
        </div>
      </div>
    </Card>
  );
}

function IouDetailView({ iou }: { iou: IouDetail }) {
  const { t, formatLocale } = useI18n();
  const name = usePersonName();
  const [dialog, setDialog] = useState<DialogName>(null);
  const close = () => {
    setDialog(null);
  };
  const confirm = useIouAction(
    iou.id,
    (target: LinkTarget) => lendBorrowApi.confirm(iou.id, iou.version, target),
    'lendBorrow.response.doneConfirmed',
    close,
  );
  const decline = useIouAction(
    iou.id,
    (reason: string) => lendBorrowApi.decline(iou.id, iou.version, reason),
    'lendBorrow.response.doneDeclined',
    close,
  );
  const link = useIouAction(
    iou.id,
    (target: LinkTarget) => lendBorrowApi.linkAccount(iou.id, target),
    'lendBorrow.account.doneLinked',
    close,
  );
  const note = useIouAction(
    iou.id,
    (body: string) => lendBorrowApi.iouNote(iou.id, body),
    (result) => (result.my_note ? 'lendBorrow.note.doneSaved' : 'lendBorrow.note.doneRemoved'),
  );
  const look = iouStatusLook[iou.status];
  const person = name(iou.person);
  const lender = iou.my_role === 'lender';
  const personLink = iou.person.user_id
    ? withQuery(paths.lendBorrowPerson, { user_id: iou.person.user_id })
    : iou.person.deleted
      ? null
      : withQuery(paths.lendBorrowPerson, { name: iou.person.name });

  return (
    <>
      <p className="mb-2">
        <TextLink to={paths.lendBorrow}>
          <Icon name="arrow-left" className="me-1 inline size-4" />
          {t('lendBorrow.backHome')}
        </TextLink>
      </p>
      <PageHeader
        title={
          lender
            ? t('lendBorrow.iou.titleLent', { name: person })
            : t('lendBorrow.iou.titleBorrowed', { name: person })
        }
        description={
          <span className="flex flex-wrap items-center gap-2">
            <StatusBadge tone={look.tone} icon={look.icon}>
              {iou.status === 'settled' && iou.closed_on
                ? t('lendBorrow.iou.settledOn', {
                    date: formatLocalDate(iou.closed_on, formatLocale),
                  })
                : t(look.label)}
            </StatusBadge>
            {iou.overdue ? <OverdueChip /> : null}
            <StatusBadge tone="neutral" icon={iou.visibility === 'private' ? 'lock' : 'users'}>
              {iou.visibility === 'private' ? t('lendBorrow.private') : t('lendBorrow.shared')}
            </StatusBadge>
          </span>
        }
      />
      <div className="space-y-6">
        {iou.warnings.map((code) => {
          const warning = warningLook(code);
          return warning ? (
            <Alert key={code} tone="warning" title={t(warning.title)}>
              {t(warning.body)}
            </Alert>
          ) : null;
        })}
        <DeclinedTransferAlert iou={iou} />
        {iou.origin === 'group_conversion' && iou.group_id ? (
          <Alert tone="info" title={t('lendBorrow.iou.fromGroup')}>
            <TextLink to={groupBalancesPath(iou.group_id)}>
              {t('lendBorrow.iou.openGroup')}
            </TextLink>
          </Alert>
        ) : null}
        {iou.origin === 'item_compensation' && iou.item_loan_id ? (
          <Alert tone="info" title={t('lendBorrow.iou.fromItem')}>
            <TextLink to={itemLoanPath(iou.item_loan_id)}>{t('lendBorrow.iou.openItem')}</TextLink>
          </Alert>
        ) : null}
        {iou.status === 'pending_confirmation' && iou.owned ? (
          <Alert tone="info" title={t('lendBorrow.iou.waitingThem', { name: person })}>
            {t('lendBorrow.iou.waitingThemBody')}
          </Alert>
        ) : null}
        <ResponseCard iou={iou} open={setDialog} />
        <Details iou={iou} open={setDialog} />
        <RemindersCard iou={iou} />
        <ProposalsCard iou={iou} />
        <CalculationCard calculation={iou.calculation} currency={iou.currency} />
        <RepaymentsCard iou={iou} />
        <TimelineCard entries={iou.timeline} />
        <NoteCard
          key={iou.my_note ?? ''}
          note={iou.my_note}
          pending={note.pending}
          error={note.error}
          onSave={(body) => {
            note.run(body);
          }}
        />
        {personLink ? (
          <p>
            <TextLink to={personLink}>
              {t('lendBorrow.person.everything', { name: person })}
            </TextLink>
          </p>
        ) : null}
      </div>
      <RepaymentDialog
        iou={iou}
        open={dialog === 'repay'}
        onOpenChange={(open) => {
          if (!open) close();
        }}
      />
      <ForgiveDialog
        iou={iou}
        open={dialog === 'forgive'}
        onOpenChange={(open) => {
          if (!open) close();
        }}
      />
      <TermsDialog
        iou={iou}
        mode={dialog === 'edit' ? 'edit' : 'propose'}
        open={dialog === 'edit' || dialog === 'propose'}
        onOpenChange={(open) => {
          if (!open) close();
        }}
      />
      <AccountDialog
        open={dialog === 'confirm'}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        title={t('lendBorrow.response.confirmDialog')}
        description={t('lendBorrow.response.confirmDialogBody')}
        submitLabel={t('lendBorrow.response.confirm')}
        currency={iou.currency}
        accountLabel={lender ? t('lendBorrow.form.accountFrom') : t('lendBorrow.form.accountTo')}
        link={{ iouId: iou.id }}
        pending={confirm.pending}
        error={confirm.error}
        onSubmit={(target) => {
          confirm.run(target);
        }}
      />
      <ReasonDialog
        open={dialog === 'decline'}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        title={t('lendBorrow.response.declineTitle')}
        description={t('lendBorrow.response.declineBody', { name: person })}
        label={t('lendBorrow.response.declineReason')}
        help={t('lendBorrow.response.declineReasonHelp')}
        submitLabel={t('lendBorrow.response.decline')}
        tone="danger"
        pending={decline.pending}
        error={decline.error}
        onSubmit={(reason) => {
          decline.run(reason);
        }}
      />
      <AccountDialog
        open={dialog === 'link'}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        title={t('lendBorrow.account.linkTitle')}
        description={t('lendBorrow.account.help')}
        submitLabel={t('lendBorrow.account.link')}
        currency={iou.currency}
        accountLabel={lender ? t('lendBorrow.form.accountFrom') : t('lendBorrow.form.accountTo')}
        required
        link={{ iouId: iou.id }}
        pending={link.pending}
        error={link.error}
        onSubmit={(target) => {
          link.run(target);
        }}
      />
    </>
  );
}

/** One IOU (spec §2.5): calculation, repayments, changes, reminders and a timeline. */
export function IouDetailPage() {
  const { t } = useI18n();
  // The title never carries the person's name or an amount.
  useDocumentTitle(t('lendBorrow.iou.documentTitle'));
  const { iouId = '' } = useParams();
  const query = useIou(iouId);
  if (query.isSuccess) return <IouDetailView iou={query.data} />;
  return (
    <>
      {query.isPending ? null : <PageHeader title={t('lendBorrow.iou.documentTitle')} />}
      <RecordQueryState
        isPending={query.isPending}
        error={query.error}
        retrying={query.isFetching}
        onRetry={() => {
          void query.refetch();
        }}
        loadingLabel={t('lendBorrow.iou.loading')}
        errorTitle={t('lendBorrow.iou.error')}
      />
    </>
  );
}
