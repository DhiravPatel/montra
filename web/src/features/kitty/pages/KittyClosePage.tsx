import { useState } from 'react';
import { useParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { Skeleton } from '@/shared/components/Skeleton';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { TextField } from '@/shared/components/TextField';
import { kittyPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { kittyApi, useClosePlan, useGroupKitties, useKitty } from '../api';
import { ClosePlanView } from '../components/ClosePlanView';
import { KittyFrame } from '../components/KittyFrame';
import { KittyQueryState } from '../components/KittyStates';
import { RateField } from '../components/RateField';
import { readRate } from '../rate';
import { SettlementsCard } from '../components/SettlementsCard';
import { formatRate } from '@/features/fx/rate';
import { MoneyText } from '@/shared/components/MoneyText';
import { CLOSE_RULES, closeRuleHelp, closeRuleLabel } from '../labels';
import { usePersonName } from '../person';
import type { CloseInput, CloseRule, KittyDetail } from '../types';
import { useKittyAction } from '../useKittyAction';

function PlanPreview({ kitty, rule }: { kitty: KittyDetail; rule: CloseRule | '' }) {
  const { t } = useI18n();
  const plan = useClosePlan(kitty.id, rule);
  if (plan.isPending) {
    return (
      <LoadingState label={t('kitty.plan.loading')}>
        <Skeleton className="h-48 w-full" aria-hidden="true" />
      </LoadingState>
    );
  }
  if (plan.isError) {
    return (
      <ErrorState
        titleAs="h3"
        title={t('kitty.plan.error')}
        error={plan.error}
        retrying={plan.isFetching}
        onRetry={() => {
          void plan.refetch();
        }}
      />
    );
  }
  return <ClosePlanView plan={plan.data} />;
}

/** Start closing: the rule, a roll-over target or the treat, then a confirmation. */
function CloseForm({ kitty, rule }: { kitty: KittyDetail; rule: CloseRule }) {
  const { t } = useI18n();
  const name = usePersonName();
  const others = useGroupKitties(kitty.group_id, 'open');
  const { formatLocale } = useI18n();
  const [target, setTarget] = useState('');
  const [treat, setTreat] = useState('');
  const [rate, setRate] = useState('');
  const [rateProblem, setRateProblem] = useState<string | undefined>(undefined);
  const [problem, setProblem] = useState<string | undefined>(undefined);
  // Donate from a kitty in another currency: the treat is a group-currency
  // expense at a rate the closer confirms and every member sees.
  const needsRate = rule === 'donate' && kitty.currency !== kitty.group_currency;
  const [confirming, setConfirming] = useState(false);
  const action = useKittyAction(
    kitty.id,
    (body: CloseInput) => kittyApi.close(kitty.id, body),
    (result) => (result.state === 'closed' ? 'kitty.close.doneClosed' : 'kitty.close.doneClosing'),
    {
      onDone: () => {
        setConfirming(false);
      },
    },
  );
  // Roll over into another open kitty with the same holder and currency.
  const targets = (others.data ?? []).filter(
    (other) =>
      other.id !== kitty.id &&
      other.currency === kitty.currency &&
      other.holder.user_id === kitty.holder.user_id &&
      other.state !== 'closing',
  );
  const needsTarget = rule === 'roll_over' && kitty.repeat !== 'monthly';
  return (
    <Card title={t('kitty.close.title')} description={t('kitty.close.body')}>
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (needsTarget && !target) {
            setProblem(t('kitty.close.chooseTarget'));
            return;
          }
          if (rule === 'donate' && !treat.trim()) {
            setProblem(t('kitty.close.describeTreat'));
            return;
          }
          if (needsRate) {
            const read = readRate(rate, formatLocale);
            if (!read.ok) {
              setRateProblem(t(read.message));
              return;
            }
          }
          setProblem(undefined);
          setConfirming(true);
        }}
      >
        {needsTarget ? (
          <Select
            label={t('kitty.close.target')}
            placeholder={
              targets.length === 0 ? t('kitty.close.noTargets') : t('kitty.close.chooseTarget')
            }
            options={targets.map((other) => ({
              value: other.id,
              label: `${other.name} · ${name(other.holder)}`,
            }))}
            value={target}
            error={problem}
            onChange={(event) => {
              setTarget(event.target.value);
              setProblem(undefined);
            }}
          />
        ) : null}
        {rule === 'donate' ? (
          <TextField
            label={t('kitty.close.treat')}
            help={t('kitty.close.treatHelp')}
            maxLength={200}
            value={treat}
            error={problem}
            onChange={(event) => {
              setTreat(event.target.value);
              setProblem(undefined);
            }}
          />
        ) : null}
        {needsRate ? (
          <RateField
            from={kitty.currency}
            to={kitty.group_currency}
            value={rate}
            error={rateProblem}
            onChange={(next) => {
              setRate(next);
              setRateProblem(undefined);
            }}
          />
        ) : null}
        <Button type="submit" variant="danger">
          <Icon name="check-circle" className="size-4" />
          {t('kitty.close.submit')}
        </Button>
      </form>
      <ConfirmDialog
        open={confirming}
        onOpenChange={(next) => {
          if (!next) {
            setConfirming(false);
            action.clearError();
          }
        }}
        title={
          kitty.state === 'closing' ? t('kitty.close.changeTitle') : t('kitty.close.confirmTitle')
        }
        description={t('kitty.close.confirmBody', { rule: t(closeRuleLabel[rule]) })}
        confirmLabel={t('kitty.close.submit')}
        pending={action.pending}
        error={action.error}
        onConfirm={() => {
          const body: CloseInput = { version: kitty.version, rule };
          if (needsTarget && target) body.rollover_target_kitty_id = target;
          if (rule === 'donate') body.treat_description = treat.trim();
          if (needsRate) {
            const read = readRate(rate, formatLocale);
            if (read.ok) body.fx_rate = read.value;
          }
          action.run(body);
        }}
      />
    </Card>
  );
}

/**
 * Donate or treat: every member approves before the treat is recorded. Any
 * member may decline it instead (the plan goes back to rule selection), and
 * the holder or an admin may choose another rule while it waits.
 */
function TreatCard({ kitty, onChangeRule }: { kitty: KittyDetail; onChangeRule: () => void }) {
  const { t, formatLocale } = useI18n();
  const name = usePersonName();
  const [declining, setDeclining] = useState(false);
  const approve = useKittyAction(
    kitty.id,
    () => kittyApi.act(kitty.id, 'approve-treat', kitty.version),
    'kitty.action.doneApproveTreat',
  );
  const decline = useKittyAction(
    kitty.id,
    () => kittyApi.act(kitty.id, 'decline-treat', kitty.version),
    'kitty.treat.doneDecline',
    {
      onDone: () => {
        setDeclining(false);
      },
    },
  );
  if (kitty.close_rule !== 'donate' || !kitty.treat_description) return null;
  const { permissions } = kitty;
  return (
    <Card title={t('kitty.treat.title')} description={kitty.treat_description}>
      <div className="space-y-3">
        {kitty.treat_fx ? (
          <p className="text-sm text-fg">
            {t('kitty.treat.rate', {
              rate: formatRate(kitty.treat_fx.rate, formatLocale),
              from: kitty.currency,
              to: kitty.group_currency,
            })}{' '}
            <MoneyText money={kitty.treat_fx.group_amount} className="font-semibold" />
          </p>
        ) : null}
        <p className="text-sm text-fg">
          {kitty.treat_approvals.length === 0
            ? t('kitty.treat.noApprovals')
            : t('kitty.treat.approvedBy', {
                names: kitty.treat_approvals.map((person) => name(person)).join(', '),
              })}
        </p>
        {approve.error ? <Alert tone="danger">{approve.error}</Alert> : null}
        <div className="flex flex-wrap gap-2">
          {permissions.can_approve_treat ? (
            <Button
              loading={approve.pending}
              onClick={() => {
                approve.run(undefined);
              }}
            >
              <Icon name="check" className="size-4" />
              {t('kitty.treat.approve')}
            </Button>
          ) : null}
          {permissions.can_decline_treat ? (
            <Button
              variant="secondary"
              onClick={() => {
                decline.clearError();
                setDeclining(true);
              }}
            >
              <Icon name="x" className="size-4" />
              {t('kitty.treat.decline')}
            </Button>
          ) : null}
          {permissions.can_change_close_rule ? (
            <Button variant="ghost" onClick={onChangeRule}>
              <Icon name="sliders" className="size-4" />
              {t('kitty.treat.changeRule')}
            </Button>
          ) : null}
        </div>
      </div>
      <ConfirmDialog
        open={declining}
        onOpenChange={(next) => {
          if (!next) {
            setDeclining(false);
            decline.clearError();
          }
        }}
        title={t('kitty.treat.declineTitle')}
        description={t('kitty.treat.declineBody')}
        confirmLabel={t('kitty.treat.decline')}
        tone="danger"
        pending={decline.pending}
        error={decline.error}
        onConfirm={() => {
          decline.run(undefined);
        }}
      />
    </Card>
  );
}

/** Choose the close rule: a preview of every rule's plan, then the close form. */
function RuleChooser({ kitty }: { kitty: KittyDetail }) {
  const { t } = useI18n();
  const [rule, setRule] = useState<CloseRule>(kitty.close_rule);
  const canChoose = kitty.permissions.can_close || kitty.permissions.can_change_close_rule;
  return (
    <div className="space-y-6">
      <Card title={t('kitty.plan.title')} description={t('kitty.plan.previewBody')}>
        <div className="space-y-6">
          <RadioGroup<CloseRule>
            legend={t('kitty.plan.ruleLegend')}
            variant="cards"
            value={rule}
            onChange={setRule}
            options={CLOSE_RULES.map((value) => ({
              value,
              label: t(closeRuleLabel[value]),
              description: t(closeRuleHelp[value]),
            }))}
          />
          <div aria-live="polite">
            <PlanPreview kitty={kitty} rule={rule} />
          </div>
        </div>
      </Card>
      {canChoose ? (
        <CloseForm key={rule} kitty={kitty} rule={rule} />
      ) : (
        <p className="text-sm text-fg-muted">{t('kitty.close.onlyHolder')}</p>
      )}
    </div>
  );
}

function CloseView({ kitty }: { kitty: KittyDetail }) {
  const { t } = useI18n();
  const [changing, setChanging] = useState(false);
  const awaitingRule = kitty.state === 'closing' && kitty.close_awaiting_rule;
  const frozen = (kitty.state === 'closing' && !awaitingRule) || kitty.state === 'closed';
  if (awaitingRule) {
    return (
      <div className="space-y-6">
        <Alert tone="warning" title={t('kitty.banner.awaitingRule')}>
          {kitty.permissions.can_close
            ? t('kitty.banner.awaitingRuleManager')
            : t('kitty.banner.awaitingRuleMember')}
        </Alert>
        <SettlementsCard kitty={kitty} />
        <RuleChooser kitty={kitty} />
      </div>
    );
  }
  if (frozen) {
    return (
      <div className="space-y-6">
        {kitty.state === 'closed' ? (
          <Alert tone="success" title={t('kitty.banner.closed')} />
        ) : (
          <Alert tone="warning" title={t('kitty.banner.closing')}>
            {t('kitty.close.closingBody')}
          </Alert>
        )}
        <TreatCard
          kitty={kitty}
          onChangeRule={() => {
            setChanging(true);
          }}
        />
        {changing && kitty.permissions.can_change_close_rule ? <RuleChooser kitty={kitty} /> : null}
        <SettlementsCard kitty={kitty} />
        <Card title={t('kitty.plan.title')} description={t('kitty.plan.frozen')}>
          {kitty.close_plan ? (
            <ClosePlanView plan={kitty.close_plan} />
          ) : (
            <PlanPreview kitty={kitty} rule="" />
          )}
        </Card>
      </div>
    );
  }
  if (kitty.state === 'cancelled' || kitty.state === 'draft') {
    return (
      <Alert tone="info" title={t('kitty.close.notYet')}>
        {t('kitty.close.notYetBody')}
      </Alert>
    );
  }
  return <RuleChooser kitty={kitty} />;
}

/** The close plan screen (spec §1.10): the rule, who returns what to whom, and the arithmetic. */
export function KittyClosePage() {
  const { t } = useI18n();
  useDocumentTitle(t('kitty.close.documentTitle'));
  const { groupId = '', kittyId = '' } = useParams();
  // Read every field here, not inside the frame's render prop (React Query
  // re-renders only for fields read during render; see KittyDetailPage).
  const { data, isPending, isSuccess, isFetching, error, refetch } = useKitty(kittyId);
  const kitty = data?.group_id === groupId ? data : undefined;
  return (
    <KittyFrame
      groupId={groupId}
      title={t('kitty.close.documentTitle')}
      description={kitty?.name}
      back={{ to: kittyPath(groupId, kittyId), label: t('kitty.backToKitty') }}
    >
      {() =>
        kitty ? (
          <CloseView kitty={kitty} />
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
