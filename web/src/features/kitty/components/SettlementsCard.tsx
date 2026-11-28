import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { Select } from '@/shared/components/Select';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { kittyApi } from '../api';
import { CONTRIBUTION_METHODS, methodLabel, settlementLook } from '../labels';
import { usePersonName } from '../person';
import type {
  KittyDetail,
  KittySettlement,
  SettlementActionInput,
  SettlementMethod,
  SettlementVerb,
} from '../types';
import { useKittyAction } from '../useKittyAction';
import { AccountDialog, DialogButtons, KittyAccountField, ReasonDialog } from './Dialogs';
import { RateDialog } from './RateField';

type Pending = { verb: SettlementVerb; settlement: KittySettlement } | null;

const done: Readonly<Record<SettlementVerb, `kitty.settlement.done.${SettlementVerb}`>> = {
  report: 'kitty.settlement.done.report',
  confirm: 'kitty.settlement.done.confirm',
  dispute: 'kitty.settlement.done.dispute',
  waive: 'kitty.settlement.done.waive',
  move: 'kitty.settlement.done.move',
};

/** Report paid: a method label and, optionally, the account it came from. */
function ReportDialog({
  settlement,
  currency,
  open,
  onOpenChange,
  pending,
  error,
  onSubmit,
}: {
  settlement: KittySettlement | null;
  currency: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  pending: boolean;
  error: string | null;
  onSubmit: (method: SettlementMethod, accountId: string) => void;
}) {
  const { t } = useI18n();
  const [method, setMethod] = useState<SettlementMethod>('cash');
  const [accountId, setAccountId] = useState('');
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('kitty.settlement.reportTitle')}
      description={t('kitty.settlement.reportBody')}
      busy={pending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          onSubmit(method, accountId);
        }}
      >
        <FormAlert message={error} />
        {settlement ? (
          <p className="text-sm text-fg">
            <MoneyText money={settlement.amount} className="font-semibold" />
          </p>
        ) : null}
        <Select
          label={t('kitty.contribute.method')}
          help={t('kitty.contribute.methodHelp')}
          options={CONTRIBUTION_METHODS.map((value) => ({ value, label: t(methodLabel[value]) }))}
          value={method}
          onChange={(event) => {
            setMethod(event.target.value as SettlementMethod);
          }}
        />
        <KittyAccountField
          currency={currency}
          value={accountId}
          label={t('kitty.settlement.accountFrom')}
          onChange={setAccountId}
        />
        <DialogButtons
          pending={pending}
          submitLabel={t('kitty.settlement.report')}
          onCancel={() => {
            onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}

/**
 * Kitty settlements (spec §1.6 F): each refund or top-up of the close plan
 * goes proposed → reported paid → confirmed by the person receiving it.
 * Someone owed money can waive it; a member can move theirs into the
 * group's balances instead. Montra never moves money.
 */
export function SettlementsCard({ kitty }: { kitty: KittyDetail }) {
  const { t } = useI18n();
  const name = usePersonName();
  const [pending, setPending] = useState<Pending>(null);
  const close = () => {
    setPending(null);
  };
  const action = useKittyAction(
    kitty.id,
    ({
      verb,
      settlement,
      body,
    }: {
      verb: SettlementVerb;
      settlement: KittySettlement;
      body: SettlementActionInput;
    }) => kittyApi.actOnSettlement(kitty.id, settlement.id, verb, body),
    () => (pending ? done[pending.verb] : 'kitty.settlement.done.report'),
    { onDone: close },
  );
  const target = pending?.settlement ?? null;
  const run = (body: Omit<SettlementActionInput, 'version'>) => {
    if (!pending) return;
    action.run({
      verb: pending.verb,
      settlement: pending.settlement,
      body: { version: pending.settlement.version, ...body },
    });
  };
  const open = (verb: SettlementVerb, settlement: KittySettlement) => {
    action.clearError();
    setPending({ verb, settlement });
  };
  if (kitty.settlements.length === 0) return null;
  return (
    <Card title={t('kitty.settlement.title')} description={t('kitty.settlement.body')}>
      <ul className="divide-y divide-line">
        {kitty.settlements.map((settlement) => {
          const look = settlementLook[settlement.status];
          return (
            <li key={settlement.id} className="space-y-2 py-3.5 first:pt-0 last:pb-0">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <p className="text-sm text-fg">
                  {settlement.kind === 'refund'
                    ? t('kitty.plan.refundLine', {
                        from: name(settlement.payer),
                        to: name(settlement.payee, true),
                      })
                    : t('kitty.plan.topUpLine', {
                        from: name(settlement.payer),
                        to: name(settlement.payee, true),
                      })}
                </p>
                <MoneyText money={settlement.amount} className="font-semibold" />
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <StatusBadge tone={look.tone} icon={look.icon}>
                  {t(look.label)}
                </StatusBadge>
                {settlement.status === 'user_reported_paid' ? (
                  <span className="text-sm text-fg-muted">{t(methodLabel[settlement.method])}</span>
                ) : null}
              </div>
              {settlement.resolution === 'counterparty_deleted' ? (
                <p className="text-sm text-fg-muted">
                  {settlement.status === 'confirmed'
                    ? t('kitty.settlement.resolvedConfirmed')
                    : t('kitty.settlement.resolvedWaived')}
                </p>
              ) : null}
              {settlement.dispute_reason ? (
                <p className="text-sm text-fg">
                  {t('kitty.contribution.note', { note: settlement.dispute_reason })}
                </p>
              ) : null}
              <div className="flex flex-wrap gap-2">
                {settlement.can_report ? (
                  <Button
                    size="sm"
                    onClick={() => {
                      open('report', settlement);
                    }}
                  >
                    <Icon name="banknote" className="size-4" />
                    {t('kitty.settlement.report')}
                  </Button>
                ) : null}
                {settlement.can_confirm ? (
                  <>
                    <Button
                      size="sm"
                      onClick={() => {
                        open('confirm', settlement);
                      }}
                    >
                      <Icon name="check" className="size-4" />
                      {t('kitty.settlement.confirm')}
                    </Button>
                    {settlement.status === 'user_reported_paid' ? (
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => {
                          open('dispute', settlement);
                        }}
                      >
                        <Icon name="flag" className="size-4" />
                        {t('kitty.settlement.dispute')}
                      </Button>
                    ) : null}
                  </>
                ) : null}
                {settlement.can_waive ? (
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => {
                      open('waive', settlement);
                    }}
                  >
                    <Icon name="handshake" className="size-4" />
                    {t('kitty.settlement.waive')}
                  </Button>
                ) : null}
                {settlement.can_move ? (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => {
                      open('move', settlement);
                    }}
                  >
                    <Icon name="users" className="size-4" />
                    {t('kitty.settlement.move')}
                  </Button>
                ) : null}
              </div>
            </li>
          );
        })}
      </ul>
      <ReportDialog
        key={target?.id ?? 'none'}
        settlement={target}
        currency={kitty.currency}
        open={pending?.verb === 'report'}
        onOpenChange={(next) => {
          if (!next) close();
        }}
        pending={action.pending}
        error={action.error}
        onSubmit={(method, accountId) => {
          run({ method, ...(accountId ? { account_id: accountId } : {}) });
        }}
      />
      <AccountDialog
        open={pending?.verb === 'confirm'}
        onOpenChange={(next) => {
          if (!next) close();
        }}
        title={t('kitty.settlement.confirmTitle')}
        description={t('kitty.settlement.confirmBody')}
        submitLabel={t('kitty.settlement.confirm')}
        currency={kitty.currency}
        accountLabel={t('kitty.settlement.accountTo')}
        pending={action.pending}
        error={action.error}
        onSubmit={(accountId) => {
          run(accountId ? { account_id: accountId } : {});
        }}
      >
        {target ? (
          <p className="text-sm text-fg">
            <MoneyText money={target.amount} className="font-semibold" />
          </p>
        ) : null}
      </AccountDialog>
      <ReasonDialog
        open={pending?.verb === 'dispute'}
        onOpenChange={(next) => {
          if (!next) close();
        }}
        title={t('kitty.settlement.disputeTitle')}
        label={t('kitty.settlement.disputeReason')}
        help={t('kitty.contribution.bothSee')}
        submitLabel={t('kitty.settlement.dispute')}
        tone="danger"
        pending={action.pending}
        error={action.error}
        onSubmit={(reason) => {
          run(reason ? { reason } : {});
        }}
      />
      <ConfirmDialog
        open={pending?.verb === 'waive'}
        onOpenChange={(next) => {
          if (!next) close();
        }}
        title={t('kitty.settlement.waiveTitle')}
        description={t('kitty.settlement.waiveBody')}
        confirmLabel={t('kitty.settlement.waive')}
        tone="primary"
        pending={action.pending}
        error={action.error}
        onConfirm={() => {
          run({});
        }}
      />
      <RateDialog
        open={pending?.verb === 'move' && target?.move_needs_rate === true}
        onOpenChange={(next) => {
          if (!next) close();
        }}
        title={t('kitty.settlement.moveTitle')}
        description={t('kitty.rate.moveBody', { currency: kitty.group_currency })}
        submitLabel={t('kitty.settlement.move')}
        from={kitty.currency}
        to={kitty.group_currency}
        pending={action.pending}
        error={action.error}
        onSubmit={(rate) => {
          run({ fx_rate: rate });
        }}
      />
      <ConfirmDialog
        open={pending?.verb === 'move' && target?.move_needs_rate !== true}
        onOpenChange={(next) => {
          if (!next) close();
        }}
        title={t('kitty.settlement.moveTitle')}
        description={t('kitty.settlement.moveBody')}
        confirmLabel={t('kitty.settlement.move')}
        tone="primary"
        pending={action.pending}
        error={action.error}
        onConfirm={() => {
          run({});
        }}
      />
    </Card>
  );
}
