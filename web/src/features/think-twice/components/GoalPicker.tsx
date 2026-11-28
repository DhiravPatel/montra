import { ButtonLink } from '@/shared/components/Button';
import { Select } from '@/shared/components/Select';
import { Spinner } from '@/shared/components/Spinner';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { usePlanGoals } from '../api';
import type { PlanGoal } from '../types';

/** Active goals you can contribute to, in the item currency (amounts are never converted). */
function plannableGoals(goals: readonly PlanGoal[] | undefined, currency: string): PlanGoal[] {
  return (goals ?? []).filter(
    (goal) =>
      goal.status === 'active' && goal.access !== 'viewer' && goal.target.currency === currency,
  );
}

interface GoalPickerProps {
  currency: string;
  value: string;
  onChange: (goalId: string) => void;
  /** Allow "Don't plan it" (skipping); planning later requires a goal. */
  optional?: boolean;
  error?: string | undefined;
}

export function GoalPicker({
  currency,
  value,
  onChange,
  optional = false,
  error,
}: GoalPickerProps) {
  const t = useT();
  const goals = usePlanGoals();
  if (goals.isPending) return <Spinner size="sm" label={t('thinkTwice.plan.loading')} />;
  if (goals.isError) {
    return (
      <p role="alert" className="text-sm text-danger">
        {t('thinkTwice.plan.loadError')}
      </p>
    );
  }
  const choices = plannableGoals(goals.data, currency);
  if (choices.length === 0) {
    return (
      <div className="space-y-2 text-sm">
        <p className="text-fg-muted">{t('thinkTwice.plan.noGoals', { currency })}</p>
        <ButtonLink to={paths.goalNew} variant="secondary" size="sm">
          {t('thinkTwice.plan.createGoal')}
        </ButtonLink>
      </div>
    );
  }
  return (
    <Select
      label={t('thinkTwice.plan.goal')}
      optional={optional}
      placeholder={optional ? t('thinkTwice.plan.none') : t('thinkTwice.plan.choose')}
      options={choices.map((goal) => ({ value: goal.id, label: goal.name }))}
      value={value}
      help={t('thinkTwice.plan.help', { currency })}
      error={error}
      onChange={(event) => {
        onChange(event.target.value);
      }}
    />
  );
}
