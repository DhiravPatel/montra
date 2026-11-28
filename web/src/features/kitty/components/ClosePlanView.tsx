import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Disclosure } from '@/shared/components/Disclosure';
import { Fact, Facts } from '@/shared/components/Facts';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { useI18n } from '@/shared/i18n/I18nContext';
import { closeRuleLabel } from '../labels';
import { usePersonName } from '../person';
import type { ClosePlan, ClosePlanLine, ClosePlanTransfer, Money } from '../types';

function Step({
  label,
  money,
  op,
  strong = false,
}: {
  label: string;
  money: Money;
  op: string;
  strong?: boolean;
}) {
  return (
    <div
      className={
        strong ? 'flex justify-between gap-3 py-1 font-semibold' : 'flex justify-between gap-3 py-1'
      }
    >
      <dt className={strong ? 'text-fg' : 'text-fg-muted'}>
        <span aria-hidden="true" className="me-1 inline-block w-3 text-center">
          {op}
        </span>
        {label}
      </dt>
      <dd>
        <MoneyText money={money} emphasis={strong ? 'signed' : 'none'} />
      </dd>
    </div>
  );
}

/**
 * One person's line, expandable into its arithmetic (spec §1.12: every
 * number can be expanded): contributed − shares ± adjustments = position;
 * + advances = net; ± rule adjustment − treat share = entitlement; settle.
 * Contributed, shares and adjustments come only for the holder, admins and
 * the person themselves; others see the steps from the position on.
 */
function PlanLine({ line }: { line: ClosePlanLine }) {
  const { t } = useI18n();
  const name = usePersonName();
  const person = name(line.person);
  const settleSign = line.settle.amount_minor;
  let settleText: string;
  if (line.holder) settleText = t('kitty.plan.holderSettle');
  else if (settleSign > 0) settleText = t('kitty.plan.getsBack');
  else if (settleSign < 0) settleText = t('kitty.plan.paysIn');
  else settleText = t('kitty.plan.even');
  return (
    <li className="space-y-2 py-3.5 first:pt-0 last:pb-0">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="flex flex-wrap items-center gap-2 font-semibold text-fg">
          {person}
          {line.holder ? (
            <StatusBadge tone="info" icon="wallet">
              {t('kitty.holder')}
            </StatusBadge>
          ) : null}
        </p>
        <p className="text-sm text-fg">
          {settleText} <MoneyText money={line.settle} emphasis="signed" className="font-semibold" />
        </p>
      </div>
      <Disclosure summary={t('kitty.plan.showWorking', { name: person })}>
        <dl
          className="divide-y divide-line text-sm"
          aria-label={t('kitty.plan.working', { name: person })}
        >
          {line.contributed ? (
            <Step label={t('kitty.plan.contributed')} money={line.contributed} op="" />
          ) : null}
          {line.shares ? <Step label={t('kitty.plan.shares')} money={line.shares} op="−" /> : null}
          {line.adjustments ? (
            <Step label={t('kitty.plan.adjustments')} money={line.adjustments} op="±" />
          ) : null}
          <Step label={t('kitty.plan.position')} money={line.position} op="=" strong />
          <Step label={t('kitty.plan.advances')} money={line.advances} op="+" />
          <Step label={t('kitty.plan.net')} money={line.net} op="=" strong />
          <Step label={t('kitty.plan.ruleAdjustment')} money={line.rule_adjustment} op="±" />
          <Step label={t('kitty.plan.treatShare')} money={line.treat_share} op="−" />
          {line.remainder.amount_minor !== 0 ? (
            <Step label={t('kitty.plan.remainder')} money={line.remainder} op="±" />
          ) : null}
          <Step label={t('kitty.plan.entitlement')} money={line.entitlement} op="=" strong />
          <Step label={t('kitty.plan.settle')} money={line.settle} op="→" strong />
        </dl>
        {!line.contributed ? (
          <p className="mt-2 text-sm text-fg-muted">{t('kitty.plan.private')}</p>
        ) : null}
      </Disclosure>
    </li>
  );
}

/** The close plan: who returns what to whom, the rule used, and the arithmetic per person. */
export function ClosePlanView({ plan }: { plan: ClosePlan }) {
  const { t } = useI18n();
  const name = usePersonName();
  const me = useCurrentUser();
  const transferText = (transfer: ClosePlanTransfer): string => {
    const to = name(transfer.to, true);
    if (transfer.from.user_id === me.id) {
      return transfer.kind === 'refund'
        ? t('kitty.plan.refundLineMine', { to })
        : t('kitty.plan.topUpLineMine', { to });
    }
    const from = name(transfer.from);
    return transfer.kind === 'refund'
      ? t('kitty.plan.refundLine', { from, to })
      : t('kitty.plan.topUpLine', { from, to });
  };
  return (
    <div className="space-y-6">
      <Facts>
        <Fact label={t('kitty.plan.rule')}>{t(closeRuleLabel[plan.rule])}</Fact>
        <Fact label={t('kitty.cashOnHand')}>
          <MoneyText money={plan.cash_on_hand} />
        </Fact>
        <Fact label={t('kitty.plan.advancesTotal')}>
          <MoneyText money={plan.advances} />
        </Fact>
        <Fact label={t('kitty.plan.leftover')}>
          <MoneyText money={plan.leftover} />
        </Fact>
        {plan.treat.amount_minor !== 0 ? (
          <Fact label={t('kitty.plan.treat')}>
            <MoneyText money={plan.treat} />
          </Fact>
        ) : null}
      </Facts>

      <section aria-labelledby="plan-transfers" className="space-y-2">
        <h3 id="plan-transfers" className="text-base font-bold tracking-tight text-fg">
          {t('kitty.plan.transfers')}
        </h3>
        {plan.transfers.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('kitty.plan.noTransfers')}</p>
        ) : (
          <ul className="divide-y divide-line rounded-lg bg-surface-muted">
            {plan.transfers.map((transfer) => (
              <li
                key={`${transfer.kind}-${transfer.from.user_id}-${transfer.to.user_id}`}
                className="flex flex-wrap justify-between gap-2 px-4 py-3 text-sm"
              >
                <span className="text-fg">{transferText(transfer)}</span>
                <MoneyText money={transfer.amount} className="font-semibold" />
              </li>
            ))}
          </ul>
        )}
      </section>

      <section aria-labelledby="plan-lines" className="space-y-2">
        <h3 id="plan-lines" className="text-base font-bold tracking-tight text-fg">
          {t('kitty.plan.perPerson')}
        </h3>
        <ul className="divide-y divide-line">
          {plan.lines.map((line) => (
            <PlanLine key={line.person.user_id} line={line} />
          ))}
        </ul>
      </section>

      <p className="text-sm text-fg" data-testid="plan-sum">
        {t('kitty.plan.sum')} <MoneyText money={plan.sum} className="font-semibold" />{' '}
        <span className="text-fg-muted">{t('kitty.plan.sumHelp')}</span>
      </p>
    </div>
  );
}
