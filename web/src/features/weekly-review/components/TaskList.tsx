import { Button, ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { isKnownTask, statusLook, taskLook } from '../labels';
import type { ReviewTask, TaskCode } from '../types';

interface TaskListProps {
  tasks: readonly ReviewTask[];
  busy: boolean;
  onSkip: (code: TaskCode) => void;
  onUnskip: (code: TaskCode) => void;
}

/**
 * The week's tasks: each with its live count and a link to the screen and
 * filter that count comes from. A done task is ticked; "Not this week"
 * keeps a task listed without counting it as open. Codes this client does
 * not know yet are left out.
 */
export function TaskList({ tasks, busy, onSkip, onUnskip }: TaskListProps) {
  const t = useT();
  const known = tasks.filter((task) => isKnownTask(task.code));
  return (
    <ul className="space-y-3" aria-label={t('weeklyReview.tasks.listLabel')}>
      {known.map((task) => {
        const look = taskLook[task.code];
        const status = statusLook[task.status];
        const title = t(look.title);
        const done = task.status === 'done';
        return (
          <li
            key={task.code}
            className={cx('rounded-lg bg-surface-muted p-4', done && 'opacity-90')}
            data-testid={`review-task-${task.code}`}
          >
            <div className="flex flex-wrap items-start gap-3">
              <span className="inline-flex size-10 shrink-0 items-center justify-center rounded-full bg-surface text-fg-muted">
                <Icon name={done ? 'check-circle' : look.icon} className="size-4" />
              </span>
              <div className="min-w-0 flex-1 space-y-1">
                <h3 className="font-semibold break-words text-fg">{title}</h3>
                <p className="text-sm text-fg-muted">
                  {done ? t('weeklyReview.tasks.doneBody') : t(look.body, { count: task.count })}
                </p>
                <StatusBadge tone={status.tone} icon={status.icon}>
                  {t(status.label)}
                </StatusBadge>
              </div>
              {done ? null : (
                <span
                  className="shrink-0 text-2xl font-bold tabular-nums text-fg"
                  aria-hidden="true"
                >
                  {task.count}
                </span>
              )}
            </div>
            {done ? null : (
              <div className="mt-3 flex flex-wrap gap-2">
                <ButtonLink to={task.link} variant="secondary" size="sm">
                  {t('weeklyReview.tasks.open')}
                  <span className="sr-only">: {title}</span>
                  <Icon name="arrow-right" className="size-4" />
                </ButtonLink>
                {task.status === 'skipped' ? (
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={busy}
                    onClick={() => {
                      onUnskip(task.code);
                    }}
                  >
                    {t('weeklyReview.tasks.unskip')}
                    <span className="sr-only">: {title}</span>
                  </Button>
                ) : (
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={busy}
                    onClick={() => {
                      onSkip(task.code);
                    }}
                  >
                    {t('weeklyReview.tasks.skip')}
                    <span className="sr-only">: {title}</span>
                  </Button>
                )}
              </div>
            )}
          </li>
        );
      })}
    </ul>
  );
}
