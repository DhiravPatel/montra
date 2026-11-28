import { useState } from 'react';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { formatLocalDate } from '@/shared/formatting/dates';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { kittyApi } from '../api';
import { contributionLook, methodLabel } from '../labels';
import { usePersonName } from '../person';
import type { KittyContribution, KittyDetail } from '../types';
import { useKittyAction } from '../useKittyAction';
import { ContributeDialog } from './ContributeDialog';
import { AccountDialog, ReasonDialog } from './Dialogs';

type Pending =
  | { kind: 'confirm' | 'dispute' | 'void'; contribution: KittyContribution }
  | { kind: 'self' | 'forMember' }
  | null;

/** "₹4,150.00 (US$50.00 at 83.00, entered by hand)": the rate is always disclosed. */
function ContributionLine({ contribution }: { contribution: KittyContribution }) {
  const { t, formatLocale } = useI18n();
  return (
    <p className="text-sm text-fg-muted">
      {t(methodLabel[contribution.method])} · {formatLocalDate(contribution.paid_on, formatLocale)}
      {contribution.original_amount && contribution.fx_rate ? (
        <>
          {' · '}
          {t('kitty.contribution.paidIn')} <MoneyText money={contribution.original_amount} />{' '}
          {t('kitty.contribution.atRate', { rate: contribution.fx_rate })}
        </>
      ) : null}
    </p>
  );
}

export function ContributionsTab({ kitty }: { kitty: KittyDetail }) {
  const { t } = useI18n();
  const name = usePersonName();
  const me = useCurrentUser();
  const [pending, setPending] = useState<Pending>(null);
  const close = () => {
    setPending(null);
  };
  const target = pending && 'contribution' in pending ? pending.contribution : null;
  const confirm = useKittyAction(
    kitty.id,
    ({ contribution, accountId }: { contribution: KittyContribution; accountId: string }) =>
      kittyApi.actOnContribution(kitty.id, contribution.id, 'confirm', {
        version: contribution.version,
        ...(accountId ? { account_id: accountId } : {}),
      }),
    'kitty.contribution.doneConfirmed',
    { onDone: close },
  );
  const dispute = useKittyAction(
    kitty.id,
    ({ contribution, note }: { contribution: KittyContribution; note: string }) =>
      kittyApi.actOnContribution(kitty.id, contribution.id, 'dispute', {
        version: contribution.version,
        ...(note ? { note } : {}),
      }),
    'kitty.contribution.doneDisputed',
    { onDone: close },
  );
  const voidAction = useKittyAction(
    kitty.id,
    ({ contribution, reason }: { contribution: KittyContribution; reason: string }) =>
      kittyApi.actOnContribution(kitty.id, contribution.id, 'void', {
        version: contribution.version,
        ...(reason ? { reason } : {}),
      }),
    'kitty.contribution.doneVoided',
    { onDone: close },
  );
  const holder = kitty.permissions.can_confirm;
  const toConfirm = kitty.contributions.filter((c) => c.status === 'reported');
  const canVoid = (c: KittyContribution) =>
    c.status !== 'voided' &&
    ((holder && c.status === 'confirmed') ||
      (c.status !== 'confirmed' && (holder || c.contributor.user_id === me.id)));
  const privileged = kitty.members.some((member) => member.contributed !== undefined);

  return (
    <div className="space-y-6">
      {kitty.permissions.can_contribute || kitty.permissions.can_record_for_others ? (
        <div className="flex flex-wrap gap-2">
          {kitty.permissions.can_contribute ? (
            <Button
              onClick={() => {
                setPending({ kind: 'self' });
              }}
            >
              <Icon name="banknote" className="size-4" />
              {t('kitty.contribute.action')}
            </Button>
          ) : null}
          {kitty.permissions.can_record_for_others ? (
            <Button
              variant="secondary"
              onClick={() => {
                setPending({ kind: 'forMember' });
              }}
            >
              <Icon name="plus" className="size-4" />
              {t('kitty.contribute.recordAction')}
            </Button>
          ) : null}
        </div>
      ) : null}

      {holder ? (
        <Card
          title={t('kitty.contribution.toConfirm')}
          description={t('kitty.contribution.toConfirmBody')}
        >
          <FormAlert message={confirm.error ?? null} />
          {toConfirm.length === 0 ? (
            <p className="text-sm text-fg-muted">{t('kitty.contribution.nothingToConfirm')}</p>
          ) : (
            <ul className="divide-y divide-line">
              {toConfirm.map((contribution) => (
                <li
                  key={contribution.id}
                  className="flex flex-col gap-3 py-3.5 first:pt-0 last:pb-0 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="min-w-0 space-y-1">
                    <p className="font-semibold text-fg">
                      {name(contribution.contributor)} · <MoneyText money={contribution.amount} />
                    </p>
                    <ContributionLine contribution={contribution} />
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <Button
                      size="sm"
                      onClick={() => {
                        setPending({ kind: 'confirm', contribution });
                      }}
                    >
                      <Icon name="check" className="size-4" />
                      {t('kitty.contribution.confirm')}
                    </Button>
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => {
                        setPending({ kind: 'dispute', contribution });
                      }}
                    >
                      <Icon name="x" className="size-4" />
                      {t('kitty.contribution.notReceived')}
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </Card>
      ) : null}

      <Card
        title={t('kitty.contribution.totalsTitle')}
        description={t('kitty.paidCount', { paid: kitty.paid_count, count: kitty.pledged_count })}
      >
        {privileged ? (
          <ul className="divide-y divide-line">
            {kitty.members
              .filter((member) => member.contributed !== undefined)
              .map((member) => (
                <li
                  key={member.person.user_id}
                  className="flex flex-wrap justify-between gap-2 py-3 text-sm first:pt-0 last:pb-0"
                >
                  <span className="text-fg">{name(member.person)}</span>
                  <span className="text-fg-muted">
                    {member.contributed ? <MoneyText money={member.contributed} /> : null}
                    {member.pledged ? (
                      <>
                        {' / '}
                        <MoneyText money={member.pledged} />
                      </>
                    ) : null}
                  </span>
                </li>
              ))}
          </ul>
        ) : (
          <p className="text-sm text-fg">
            {t('kitty.contribution.confirmedTotal')} <MoneyText money={kitty.confirmed} /> /{' '}
            <MoneyText money={kitty.pledged} />
          </p>
        )}
      </Card>

      <Card
        title={holder ? t('kitty.contribution.allTitle') : t('kitty.contribution.mineTitle')}
        description={holder ? undefined : t('kitty.contribution.mineBody')}
      >
        <FormAlert message={voidAction.error ?? dispute.error ?? null} />
        {kitty.contributions.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('kitty.contribution.none')}</p>
        ) : (
          <ul className="divide-y divide-line">
            {kitty.contributions.map((contribution) => {
              const look = contributionLook[contribution.status];
              return (
                <li
                  key={contribution.id}
                  className="flex flex-col gap-2 py-3.5 first:pt-0 last:pb-0 sm:flex-row sm:items-start sm:justify-between"
                >
                  <div className="min-w-0 space-y-1">
                    <p className="font-semibold text-fg">
                      {name(contribution.contributor)} · <MoneyText money={contribution.amount} />
                    </p>
                    <ContributionLine contribution={contribution} />
                    <StatusBadge tone={look.tone} icon={look.icon}>
                      {t(look.label)}
                    </StatusBadge>
                    {contribution.dispute_note ? (
                      <p className="text-sm text-fg">
                        {t('kitty.contribution.note', { note: contribution.dispute_note })}
                      </p>
                    ) : null}
                    {contribution.void_reason ? (
                      <p className="text-sm text-fg">
                        {t('kitty.contribution.voidReason', { reason: contribution.void_reason })}
                      </p>
                    ) : null}
                  </div>
                  {canVoid(contribution) ? (
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        setPending({ kind: 'void', contribution });
                      }}
                    >
                      <Icon name="undo" className="size-4" />
                      {contribution.status === 'confirmed'
                        ? t('kitty.contribution.void')
                        : t('kitty.contribution.withdraw')}
                    </Button>
                  ) : null}
                </li>
              );
            })}
          </ul>
        )}
      </Card>

      <ContributeDialog
        kitty={kitty}
        mode={pending?.kind === 'forMember' ? 'forMember' : 'self'}
        open={pending?.kind === 'self' || pending?.kind === 'forMember'}
        onOpenChange={(open) => {
          if (!open) close();
        }}
      />
      <AccountDialog
        open={pending?.kind === 'confirm'}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        title={t('kitty.contribution.confirmTitle')}
        description={
          target
            ? t('kitty.contribution.confirmBody', { name: name(target.contributor) })
            : undefined
        }
        submitLabel={t('kitty.contribution.confirm')}
        currency={target?.original_amount?.currency ?? kitty.currency}
        accountLabel={t('kitty.contribution.confirmAccount')}
        pending={confirm.pending}
        error={confirm.error}
        onSubmit={(accountId) => {
          if (target) confirm.run({ contribution: target, accountId });
        }}
      >
        {target ? (
          <p className="text-sm text-fg">
            <MoneyText money={target.amount} className="font-semibold" />
          </p>
        ) : null}
      </AccountDialog>
      <ReasonDialog
        open={pending?.kind === 'dispute'}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        title={t('kitty.contribution.disputeTitle')}
        description={t('kitty.contribution.disputeBody')}
        label={t('kitty.contribution.disputeNote')}
        help={t('kitty.contribution.bothSee')}
        submitLabel={t('kitty.contribution.notReceived')}
        tone="danger"
        pending={dispute.pending}
        error={dispute.error}
        onSubmit={(note) => {
          if (target) dispute.run({ contribution: target, note });
        }}
      />
      <ReasonDialog
        open={pending?.kind === 'void'}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        title={
          target?.status === 'confirmed'
            ? t('kitty.contribution.voidTitle')
            : t('kitty.contribution.withdrawTitle')
        }
        description={t('kitty.contribution.voidBody')}
        label={t('kitty.contribution.voidReasonLabel')}
        help={t('kitty.contribution.voidVisible')}
        required={target?.status === 'confirmed'}
        submitLabel={
          target?.status === 'confirmed'
            ? t('kitty.contribution.void')
            : t('kitty.contribution.withdraw')
        }
        tone="danger"
        pending={voidAction.pending}
        error={voidAction.error}
        onSubmit={(reason) => {
          if (target) voidAction.run({ contribution: target, reason });
        }}
      />
    </div>
  );
}
