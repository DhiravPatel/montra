import { useEffect, useRef, useState } from 'react';
import { useParams, useSearchParams } from 'react-router';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextLink } from '@/shared/components/TextLink';
import { groupKittiesPath, kittyClosePath } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { kittyApi, useKitty } from '../api';
import { ContributeDialog } from '../components/ContributeDialog';
import { ContributionsTab } from '../components/ContributionsTab';
import { CountCashDialog } from '../components/CountCashDialog';
import { ExpensesTab } from '../components/ExpensesTab';
import { kittyExpenseLink } from '../group';
import { AcceptHandoverDialog, HandOverDialog } from '../components/HandoverDialogs';
import { RateDialog } from '../components/RateField';
import { HistoryTab } from '../components/HistoryTab';
import { KittyFrame } from '../components/KittyFrame';
import { KittyQueryState } from '../components/KittyStates';
import { KittyTabs } from '../components/KittyTabs';
import { MembersTab } from '../components/MembersTab';
import { CashCard, MyPositionCard, TopUpsCard } from '../components/OverviewTab';
import { SettlementsCard } from '../components/SettlementsCard';
import {
  AddMemberDialog,
  HolderAccountDialog,
  SettingsDialog,
} from '../components/SettingsDialogs';
import { TopUpDialog } from '../components/TopUpDialog';
import { closeRuleLabel, stateLook } from '../labels';
import { usePersonName } from '../person';
import type { GroupDetail, KittyDetail, KittyTab, VersionAction } from '../types';
import { useKittyAction } from '../useKittyAction';

type DialogName =
  | 'contribute'
  | 'count'
  | 'handover'
  | 'replaceHolder'
  | 'acceptHandover'
  | 'topUp'
  | 'settings'
  | 'account'
  | 'addMember'
  | VersionAction
  | 'declineHandover'
  | 'cancelHandover'
  | null;

const TABS: readonly KittyTab[] = ['overview', 'contributions', 'expenses', 'members', 'history'];

const tabLabel: Readonly<Record<KittyTab, MessageKey>> = {
  overview: 'kitty.tab.overview',
  contributions: 'kitty.tab.contributions',
  expenses: 'kitty.tab.expenses',
  members: 'kitty.tab.members',
  history: 'kitty.tab.history',
};

const versionDone: Readonly<Record<VersionAction, MessageKey>> = {
  start: 'kitty.action.doneStart',
  'accept-holding': 'kitty.action.doneAcceptHolding',
  'decline-holding': 'kitty.action.doneDeclineHolding',
  'start-spending': 'kitty.action.doneStartSpending',
  cancel: 'kitty.action.doneCancel',
  'approve-treat': 'kitty.action.doneApproveTreat',
  'decline-treat': 'kitty.treat.doneDecline',
  'move-position': 'kitty.action.doneMovePosition',
};

const confirmText: Readonly<
  Partial<Record<VersionAction, { title: MessageKey; body: MessageKey; confirm: MessageKey }>>
> = {
  start: {
    title: 'kitty.action.startTitle',
    body: 'kitty.action.startBody',
    confirm: 'kitty.action.start',
  },
  'decline-holding': {
    title: 'kitty.action.declineTitle',
    body: 'kitty.action.declineBody',
    confirm: 'kitty.action.decline',
  },
  'start-spending': {
    title: 'kitty.action.startSpendingTitle',
    body: 'kitty.action.startSpendingBody',
    confirm: 'kitty.action.startSpending',
  },
  cancel: {
    title: 'kitty.action.cancelTitle',
    body: 'kitty.action.cancelBody',
    confirm: 'kitty.action.cancel',
  },
  'move-position': {
    title: 'kitty.action.moveTitle',
    body: 'kitty.action.moveBody',
    confirm: 'kitty.action.move',
  },
};

/** What waits for someone: the holder's acceptance, a handover, the close. */
function Banners({
  kitty,
  open,
  versionAction,
}: {
  kitty: KittyDetail;
  open: (dialog: DialogName) => void;
  versionAction: { run: (action: VersionAction) => void; pending: boolean; error: string | null };
}) {
  const { t } = useI18n();
  const name = usePersonName();
  const me = useCurrentUser();
  const { permissions } = kitty;
  const handover = kitty.pending_handover;
  return (
    <>
      <FormAlert message={versionAction.error} />
      {kitty.state === 'draft' && !kitty.holder_accepted && !kitty.holder_declined ? (
        permissions.can_accept_holding ? (
          <Alert tone="info" title={t('kitty.banner.askedToHold')}>
            <p>{t('kitty.banner.askedToHoldBody')}</p>
            <div className="mt-3 flex flex-wrap gap-2">
              <Button
                size="sm"
                loading={versionAction.pending}
                onClick={() => {
                  versionAction.run('accept-holding');
                }}
              >
                <Icon name="check" className="size-4" />
                {t('kitty.action.accept')}
              </Button>
              <Button
                size="sm"
                variant="secondary"
                onClick={() => {
                  open('decline-holding');
                }}
              >
                <Icon name="x" className="size-4" />
                {t('kitty.action.decline')}
              </Button>
            </div>
          </Alert>
        ) : (
          <Alert tone="info" title={t('kitty.waitingFor', { name: name(kitty.holder, true) })}>
            {kitty.start_requested
              ? t('kitty.banner.startsOnAccept')
              : t('kitty.banner.notStarted')}
          </Alert>
        )
      ) : null}
      {kitty.state === 'draft' && kitty.holder_declined ? (
        <Alert tone="warning" title={t('kitty.banner.declined', { name: name(kitty.holder) })}>
          {t('kitty.banner.declinedBody')}
        </Alert>
      ) : null}
      {kitty.holder.deleted &&
      !handover &&
      kitty.state !== 'closed' &&
      kitty.state !== 'cancelled' ? (
        <Alert tone="warning" title={t('kitty.banner.holderDeleted')}>
          {permissions.can_replace_holder ? (
            <>
              <p>{t('kitty.banner.holderDeletedAdmin')}</p>
              <Button
                size="sm"
                className="mt-3"
                onClick={() => {
                  open('replaceHolder');
                }}
              >
                <Icon name="arrow-left-right" className="size-4" />
                {t('kitty.handover.replaceAction')}
              </Button>
            </>
          ) : (
            <p>{t('kitty.banner.holderDeletedMember')}</p>
          )}
        </Alert>
      ) : null}
      {handover?.to.user_id === me.id ? (
        <Alert
          tone="info"
          title={
            handover.replacement
              ? t('kitty.banner.replacementToYou')
              : t('kitty.banner.handoverToYou', { name: name(handover.from) })
          }
        >
          <p>
            {handover.replacement
              ? t('kitty.banner.replacementToYouBody')
              : t('kitty.banner.handoverToYouBody')}
          </p>
          <div className="mt-3 flex flex-wrap gap-2">
            <Button
              size="sm"
              onClick={() => {
                open('acceptHandover');
              }}
            >
              <Icon name="check" className="size-4" />
              {t('kitty.handover.accept')}
            </Button>
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                open('declineHandover');
              }}
            >
              <Icon name="x" className="size-4" />
              {t('kitty.handover.decline')}
            </Button>
          </div>
        </Alert>
      ) : null}
      {handover && permissions.can_cancel_handover ? (
        <Alert
          tone="info"
          title={t('kitty.banner.handoverWaiting', { name: name(handover.to, true) })}
        >
          <Button
            size="sm"
            variant="secondary"
            className="mt-2"
            onClick={() => {
              open('cancelHandover');
            }}
          >
            {t('kitty.handover.cancel')}
          </Button>
        </Alert>
      ) : null}
      {kitty.state === 'closing' && kitty.close_awaiting_rule ? (
        <Alert tone="warning" title={t('kitty.banner.awaitingRule')}>
          <p>
            {permissions.can_close
              ? t('kitty.banner.awaitingRuleManager')
              : t('kitty.banner.awaitingRuleMember')}
          </p>
          <TextLink to={kittyClosePath(kitty.group_id, kitty.id)}>
            {t('kitty.banner.openSettleUp')}
          </TextLink>
        </Alert>
      ) : null}
      {kitty.state === 'closing' && !kitty.close_awaiting_rule ? (
        <Alert tone="warning" title={t('kitty.banner.closing')}>
          <TextLink to={kittyClosePath(kitty.group_id, kitty.id)}>
            {t('kitty.banner.openSettleUp')}
          </TextLink>
        </Alert>
      ) : null}
      {kitty.state === 'closed' ? (
        <Alert tone="success" title={t('kitty.banner.closed')}>
          <TextLink to={kittyClosePath(kitty.group_id, kitty.id)}>
            {t('kitty.banner.openPlan')}
          </TextLink>
        </Alert>
      ) : null}
      {kitty.low_balance ? (
        <Alert tone="warning" title={t('kitty.banner.lowBalance')}>
          {permissions.can_request_top_up ? t('kitty.banner.lowBalanceHolder') : null}
        </Alert>
      ) : null}
    </>
  );
}

/** Buttons for what the caller may do now (the server's `permissions`). */
function Actions({ kitty, open }: { kitty: KittyDetail; open: (dialog: DialogName) => void }) {
  const { t } = useI18n();
  const p = kitty.permissions;
  const button = (
    show: boolean,
    dialog: DialogName,
    label: MessageKey,
    icon: Parameters<typeof Icon>[0]['name'],
    variant: 'primary' | 'secondary' = 'secondary',
  ) =>
    show ? (
      <Button
        variant={variant}
        size="sm"
        onClick={() => {
          open(dialog);
        }}
      >
        <Icon name={icon} className="size-4" />
        {t(label)}
      </Button>
    ) : null;
  return (
    <section aria-label={t('kitty.action.label')} className="flex flex-wrap gap-2">
      {button(p.can_start, 'start', 'kitty.action.start', 'play', 'primary')}
      {button(p.can_contribute, 'contribute', 'kitty.contribute.action', 'banknote', 'primary')}
      {p.can_add_expense ? (
        <ButtonLink to={kittyExpenseLink(kitty)} size="sm" variant="secondary">
          <Icon name="receipt" className="size-4" />
          {t('kitty.expenses.add')}
        </ButtonLink>
      ) : null}
      {button(p.can_request_top_up, 'topUp', 'kitty.topUp.action', 'arrow-up')}
      {button(p.can_count, 'count', 'kitty.count.action', 'table')}
      {button(p.can_hand_over, 'handover', 'kitty.handover.action', 'arrow-left-right')}
      {button(p.can_start_spending, 'start-spending', 'kitty.action.startSpending', 'wallet')}
      {p.can_close ? (
        <ButtonLink to={kittyClosePath(kitty.group_id, kitty.id)} size="sm" variant="secondary">
          <Icon name="check-circle" className="size-4" />
          {t('kitty.action.close')}
        </ButtonLink>
      ) : null}
      {button(p.can_move_position, 'move-position', 'kitty.action.move', 'users')}
      {button(p.can_add_member, 'addMember', 'kitty.members.add', 'user-plus')}
      {button(p.can_set_account, 'account', 'kitty.account.action', 'landmark')}
      {button(p.can_edit, 'settings', 'kitty.settings.action', 'sliders')}
      {button(p.can_cancel, 'cancel', 'kitty.action.cancel', 'x-circle')}
    </section>
  );
}

function KittyView({ kitty, group }: { kitty: KittyDetail; group: GroupDetail }) {
  const { t } = useI18n();
  const me = useCurrentUser();
  const [params, setParams] = useSearchParams();
  const raw = params.get('tab');
  const tab: KittyTab = TABS.includes(raw as KittyTab) ? (raw as KittyTab) : 'overview';
  // ?open=top-up (the expense form's "Request top-up" shortcut) opens the
  // top-up request at once when the caller may send one.
  const [dialog, setDialog] = useState<DialogName>(() =>
    params.get('open') === 'top-up' && kitty.permissions.can_request_top_up ? 'topUp' : null,
  );
  const close = () => {
    setDialog(null);
  };
  const openParam = params.get('open');
  useEffect(() => {
    // The shortcut opens the dialog once; drop it from the address.
    if (openParam === null) return;
    setParams(
      (current) => {
        const next = new URLSearchParams(current);
        next.delete('open');
        return next;
      },
      { replace: true },
    );
  }, [openParam, setParams]);
  // Which state change ran last (its own "done" message).
  const lastAction = useRef<VersionAction | null>(null);
  const versionMutation = useKittyAction(
    kitty.id,
    (action: VersionAction) => kittyApi.act(kitty.id, action, kitty.version),
    () => (lastAction.current ? versionDone[lastAction.current] : 'kitty.action.done'),
    { onDone: close },
  );
  const versionAction = {
    ...versionMutation,
    run: (action: VersionAction) => {
      lastAction.current = action;
      versionMutation.run(action);
    },
  };
  const moveWithRate = useKittyAction(
    kitty.id,
    (rate: string) => kittyApi.act(kitty.id, 'move-position', kitty.version, rate),
    'kitty.action.doneMovePosition',
    { onDone: close },
  );
  const handover = kitty.pending_handover;
  const handoverAction = useKittyAction(
    kitty.id,
    (verb: 'decline' | 'cancel') =>
      handover
        ? kittyApi.actOnHandover(kitty.id, handover.id, verb, { version: handover.version })
        : Promise.reject(new Error('no handover')),
    (result) =>
      result.pending_handover === undefined && dialog === 'cancelHandover'
        ? 'kitty.handover.doneCancelled'
        : 'kitty.handover.doneDeclined',
    { onDone: close },
  );
  const needsRate = dialog === 'move-position' && kitty.permissions.move_needs_rate;
  const confirm =
    dialog && dialog in confirmText && !needsRate
      ? confirmText[dialog as VersionAction]
      : undefined;
  const look = stateLook[kitty.state];

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center gap-2">
        <StatusBadge tone={look.tone} icon={look.icon}>
          {t(look.label)}
        </StatusBadge>
        <StatusBadge tone="neutral" icon="wallet">
          {t('kitty.heldBy', {
            name: kitty.holder.user_id === me.id ? t('kitty.you') : kitty.holder.name,
          })}
        </StatusBadge>
        <StatusBadge tone="neutral">{t(closeRuleLabel[kitty.close_rule])}</StatusBadge>
        {kitty.repeat === 'monthly' ? (
          <StatusBadge tone="neutral" icon="repeat">
            {t('kitty.periodNumber', { count: kitty.period_number })}
          </StatusBadge>
        ) : null}
      </div>
      <Banners kitty={kitty} open={setDialog} versionAction={versionAction} />
      <Actions kitty={kitty} open={setDialog} />
      <KittyTabs<KittyTab>
        label={t('kitty.tab.label')}
        selected={tab}
        onSelect={(next) => {
          setParams(next === 'overview' ? {} : { tab: next }, { replace: true });
        }}
        tabs={TABS.map((id) => ({
          id,
          label: t(tabLabel[id]),
          ...(id === 'contributions' && kitty.to_confirm > 0 ? { badge: kitty.to_confirm } : {}),
        }))}
      >
        {tab === 'overview' ? (
          <div className="space-y-6">
            <div className="grid gap-6 lg:grid-cols-2">
              <CashCard kitty={kitty} />
              <MyPositionCard kitty={kitty} />
            </div>
            {kitty.state === 'closing' ? <SettlementsCard kitty={kitty} /> : null}
            <TopUpsCard kitty={kitty} />
          </div>
        ) : null}
        {tab === 'contributions' ? <ContributionsTab kitty={kitty} /> : null}
        {tab === 'expenses' ? <ExpensesTab kitty={kitty} /> : null}
        {tab === 'members' ? <MembersTab kitty={kitty} /> : null}
        {tab === 'history' ? <HistoryTab kitty={kitty} /> : null}
      </KittyTabs>

      <ContributeDialog
        kitty={kitty}
        mode="self"
        open={dialog === 'contribute'}
        onOpenChange={(next) => {
          if (!next) close();
        }}
      />
      <CountCashDialog
        kitty={kitty}
        open={dialog === 'count'}
        onOpenChange={(next) => {
          if (!next) close();
        }}
      />
      <HandOverDialog
        kitty={kitty}
        group={group}
        meId={me.id}
        open={dialog === 'handover'}
        onOpenChange={(next) => {
          if (!next) close();
        }}
      />
      {kitty.permissions.can_replace_holder ? (
        <HandOverDialog
          kitty={kitty}
          group={group}
          meId={me.id}
          replacement
          open={dialog === 'replaceHolder'}
          onOpenChange={(next) => {
            if (!next) close();
          }}
        />
      ) : null}
      {handover ? (
        <AcceptHandoverDialog
          key={handover.id}
          kitty={kitty}
          handover={handover}
          open={dialog === 'acceptHandover'}
          onOpenChange={(next) => {
            if (!next) close();
          }}
        />
      ) : null}
      <TopUpDialog
        kitty={kitty}
        open={dialog === 'topUp'}
        onOpenChange={(next) => {
          if (!next) close();
        }}
      />
      {dialog === 'settings' ? (
        <SettingsDialog
          kitty={kitty}
          group={group}
          open
          onOpenChange={(next) => {
            if (!next) close();
          }}
        />
      ) : null}
      {dialog === 'account' ? (
        <HolderAccountDialog
          kitty={kitty}
          open
          onOpenChange={(next) => {
            if (!next) close();
          }}
        />
      ) : null}
      <AddMemberDialog
        kitty={kitty}
        group={group}
        open={dialog === 'addMember'}
        onOpenChange={(next) => {
          if (!next) close();
        }}
      />
      <ConfirmDialog
        open={confirm !== undefined}
        onOpenChange={(next) => {
          if (!next) {
            versionAction.clearError();
            close();
          }
        }}
        title={confirm ? t(confirm.title) : ''}
        description={
          dialog === 'move-position' && kitty.state === 'closing'
            ? t('kitty.action.moveBodyClosing')
            : confirm
              ? t(confirm.body)
              : ''
        }
        confirmLabel={confirm ? t(confirm.confirm) : ''}
        tone={dialog === 'cancel' || dialog === 'decline-holding' ? 'danger' : 'primary'}
        pending={versionAction.pending}
        error={versionAction.error}
        onConfirm={() => {
          if (dialog && dialog in confirmText) versionAction.run(dialog as VersionAction);
        }}
      />
      <RateDialog
        open={needsRate}
        onOpenChange={(next) => {
          if (!next) {
            moveWithRate.clearError();
            close();
          }
        }}
        title={t('kitty.action.moveTitle')}
        description={t('kitty.rate.moveBody', { currency: kitty.group_currency })}
        submitLabel={t('kitty.action.move')}
        from={kitty.currency}
        to={kitty.group_currency}
        pending={moveWithRate.pending}
        error={moveWithRate.error}
        onSubmit={(rate) => {
          moveWithRate.run(rate);
        }}
      />
      <ConfirmDialog
        open={dialog === 'declineHandover' || dialog === 'cancelHandover'}
        onOpenChange={(next) => {
          if (!next) {
            handoverAction.clearError();
            close();
          }
        }}
        title={
          dialog === 'cancelHandover'
            ? t('kitty.handover.cancelTitle')
            : t('kitty.handover.declineTitle')
        }
        description={
          dialog === 'cancelHandover'
            ? t('kitty.handover.cancelBody')
            : t('kitty.handover.declineBody')
        }
        confirmLabel={
          dialog === 'cancelHandover' ? t('kitty.handover.cancel') : t('kitty.handover.decline')
        }
        pending={handoverAction.pending}
        error={handoverAction.error}
        onConfirm={() => {
          handoverAction.run(dialog === 'cancelHandover' ? 'cancel' : 'decline');
        }}
      />
    </div>
  );
}

/** One kitty (spec §1.10): overview, contributions, expenses, members and history. */
export function KittyDetailPage() {
  const { t } = useI18n();
  // The title never carries the kitty's name or an amount.
  useDocumentTitle(t('kitty.detail.documentTitle'));
  const { groupId = '', kittyId = '' } = useParams();
  // Read every field here, not inside the frame's render prop: React Query
  // re-renders only for the fields read during render, and the render prop
  // runs only once the group has loaded (a 404 arriving first would be missed).
  const { data, isPending, isSuccess, isFetching, error, refetch } = useKitty(kittyId);
  const kitty = data?.group_id === groupId ? data : undefined;
  return (
    <KittyFrame
      groupId={groupId}
      title={kitty?.name ?? t('kitty.detail.documentTitle')}
      back={{ to: groupKittiesPath(groupId), label: t('kitty.backToList') }}
    >
      {(group) =>
        kitty ? (
          <KittyView kitty={kitty} group={group} />
        ) : (
          <KittyQueryState
            groupId={groupId}
            isPending={isPending}
            notFound={isSuccess}
            error={error}
            retrying={isFetching}
            onRetry={() => {
              void refetch();
            }}
          />
        )
      }
    </KittyFrame>
  );
}
