import { useState } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { goalPath } from '@/shared/config/paths';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { thinkTwiceApi } from '../api';
import { thinkTwiceErrorMessage } from '../errors';
import { useItemMutation } from '../hooks';
import type { WishlistItemDetail } from '../types';
import { GoalPicker } from './GoalPicker';
import { KeptNote } from './KeptNote';

function PlanDialog({
  item,
  open,
  onOpenChange,
}: {
  item: WishlistItemDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const formatMoney = useFormatMoney();
  const [goalId, setGoalId] = useState('');
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const mutation = useItemMutation(item.id, (goal: string) =>
    thinkTwiceApi.plan(item.id, item.version, goal),
  );
  const kept = item.kept ?? item.price;
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('thinkTwice.plan.title')}
      description={t('thinkTwice.plan.body', { amount: formatMoney(kept) })}
      busy={mutation.isPending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (mutation.isPending) return;
          if (!goalId) {
            setFieldError(t('thinkTwice.plan.required'));
            return;
          }
          setFieldError(undefined);
          setError(null);
          mutation.mutate(goalId, {
            onSuccess: () => {
              toast.show({ tone: 'success', title: t('thinkTwice.plan.done') });
              onOpenChange(false);
            },
            onError: (failure) => {
              setError(thinkTwiceErrorMessage(failure, t));
            },
          });
        }}
      >
        {error ? (
          <Alert tone="danger" live="assertive">
            {error}
          </Alert>
        ) : null}
        <GoalPicker
          currency={kept.currency}
          value={goalId}
          onChange={setGoalId}
          error={fieldError}
        />
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <Button
            variant="secondary"
            disabled={mutation.isPending}
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={mutation.isPending}>
            {t('thinkTwice.plan.submit')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

/** Kept: the amount, plan it into a goal (planned only) or reopen the decision. */
export function SkippedCard({ item }: { item: WishlistItemDetail }) {
  const { t } = useI18n();
  const toast = useToast();
  const [planning, setPlanning] = useState(false);
  const [reopening, setReopening] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const reopen = useItemMutation(item.id, () => thinkTwiceApi.reopen(item.id, item.version));
  return (
    <Card title={t('thinkTwice.skipped.title')}>
      <div className="space-y-4">
        {item.kept ? (
          <p className="text-fg">
            {t('thinkTwice.skipped.kept')}{' '}
            <MoneyText money={item.kept} className="text-2xl font-bold tracking-tight" />
          </p>
        ) : null}
        <KeptNote />
        {item.planned_goal_id ? (
          <p className="text-sm text-fg">
            {t('thinkTwice.skipped.planned')}{' '}
            <TextLink to={goalPath(item.planned_goal_id)}>
              {t('thinkTwice.skipped.openGoal')}
            </TextLink>
          </p>
        ) : null}
        <div className="flex flex-wrap gap-3">
          {!item.planned_contribution_id ? (
            <Button
              variant="secondary"
              onClick={() => {
                setPlanning(true);
              }}
            >
              <Icon name="target" className="size-4" />
              {t('thinkTwice.plan.action')}
            </Button>
          ) : null}
          <Button
            variant="secondary"
            onClick={() => {
              setError(null);
              setReopening(true);
            }}
          >
            <Icon name="rotate-ccw" className="size-4" />
            {t('thinkTwice.reopen.action')}
          </Button>
        </div>
      </div>
      <PlanDialog key={item.version} item={item} open={planning} onOpenChange={setPlanning} />
      <ConfirmDialog
        open={reopening}
        onOpenChange={setReopening}
        tone="primary"
        title={t('thinkTwice.reopen.title')}
        description={
          item.planned_contribution_id
            ? t('thinkTwice.reopen.bodyPlanned')
            : t('thinkTwice.reopen.body')
        }
        confirmLabel={t('thinkTwice.reopen.confirm')}
        pending={reopen.isPending}
        error={error}
        onConfirm={() => {
          if (reopen.isPending) return;
          setError(null);
          reopen.mutate(undefined, {
            onSuccess: () => {
              toast.show({ tone: 'success', title: t('thinkTwice.reopen.done') });
              setReopening(false);
            },
            onError: (failure) => {
              setError(thinkTwiceErrorMessage(failure, t));
            },
          });
        }}
      />
    </Card>
  );
}
