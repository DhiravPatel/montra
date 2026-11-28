import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type DragEvent, type KeyboardEvent, useEffect, useRef, useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { useToast } from '@/shared/components/toast/ToastContext';
import { automationRulePath } from '@/shared/config/paths';
import { formatRelativeTime, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { automationApi, invalidateAutomation } from '../api';
import { automationErrorMessage, isStaleError } from '../errors';
import { automationKeys } from '../keys';
import type { AutomationRule, AutomationRules } from '../types';

type FocusTarget = 'handle' | 'up' | 'down';

function moved(ids: readonly string[], from: number, to: number): string[] {
  const next = [...ids];
  const [id] = next.splice(from, 1);
  if (id !== undefined) next.splice(to, 0, id);
  return next;
}

/**
 * The rules in the order they run, with reorder handles that work by drag
 * and by keyboard (Move up / Move down buttons, or the arrow keys on the
 * handle), each move announced. A reorder sends every rule id; when the
 * set changed elsewhere (409 rules_changed) the list reloads.
 */
export function RuleList({ list, atCap }: { list: AutomationRules; atCap: boolean }) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const toast = useToast();
  const [order, setOrder] = useState<string[] | null>(null);
  const [announcement, setAnnouncement] = useState('');
  const [problem, setProblem] = useState<string | null>(null);
  const [dragging, setDragging] = useState<string | null>(null);
  const [focus, setFocus] = useState<{ id: string; target: FocusTarget } | null>(null);
  const [deleting, setDeleting] = useState<AutomationRule | null>(null);
  const buttons = useRef(new Map<string, HTMLButtonElement>());
  const duplicateKeys = useRef(new Map<string, string>());

  const byId = new Map(list.rules.map((rule) => [rule.id, rule]));
  const ids = order ?? list.rules.map((rule) => rule.id);
  const rules = ids.map((id) => byId.get(id)).filter((rule): rule is AutomationRule => !!rule);

  useEffect(() => {
    if (!focus) return;
    const el =
      buttons.current.get(`${focus.id}-${focus.target}`) ??
      buttons.current.get(`${focus.id}-handle`);
    (el && !el.disabled ? el : buttons.current.get(`${focus.id}-handle`))?.focus();
  }, [focus, order]);

  const reload = async (message: string) => {
    setProblem(message);
    setOrder(null);
    await queryClient.invalidateQueries({ queryKey: automationKeys.rules() });
  };

  const reorder = useMutation({
    mutationFn: (next: string[]) => automationApi.reorder(next),
    onSuccess: (data) => {
      queryClient.setQueryData(automationKeys.rules(), data);
      setOrder(null);
    },
    onError: (error) => {
      void reload(automationErrorMessage(error, t));
    },
  });

  const move = (id: string, to: number, target: FocusTarget) => {
    const from = ids.indexOf(id);
    if (from === -1 || to < 0 || to >= ids.length || to === from) return;
    const next = moved(ids, from, to);
    setProblem(null);
    setOrder(next);
    setFocus({ id, target });
    setAnnouncement(
      t('automation.list.moved', {
        name: byId.get(id)?.name ?? '',
        position: to + 1,
        count: next.length,
      }),
    );
    reorder.mutate(next);
  };

  const toggle = useMutation({
    mutationFn: (rule: AutomationRule) =>
      automationApi.update(rule.id, { version: rule.version, enabled: !rule.enabled }),
    onSuccess: async (saved) => {
      queryClient.setQueryData(automationKeys.rule(saved.id), saved);
      await queryClient.invalidateQueries({ queryKey: automationKeys.rules() });
    },
    onError: (error) => {
      void reload(
        isStaleError(error)
          ? t('automation.errors.changedReloaded')
          : automationErrorMessage(error, t),
      );
    },
  });

  const duplicate = useMutation({
    mutationFn: (rule: AutomationRule) => {
      const key = duplicateKeys.current.get(rule.id) ?? newIdempotencyKey();
      duplicateKeys.current.set(rule.id, key);
      return automationApi.duplicate(rule.id, key);
    },
    onSuccess: async (copy, rule) => {
      duplicateKeys.current.delete(rule.id);
      toast.show({ tone: 'success', title: t('automation.list.duplicated', { name: copy.name }) });
      await invalidateAutomation(queryClient);
    },
    onError: (error) => {
      setProblem(automationErrorMessage(error, t));
    },
  });

  const remove = useMutation({
    mutationFn: (rule: AutomationRule) => automationApi.remove(rule.id, rule.version),
    onSuccess: async (_, rule) => {
      setDeleting(null);
      toast.show({ tone: 'success', title: t('automation.list.deleted', { name: rule.name }) });
      queryClient.removeQueries({ queryKey: automationKeys.rule(rule.id) });
      await invalidateAutomation(queryClient);
    },
    onError: (error) => {
      if (hasErrorCode(error, 'VERSION_CONFLICT')) {
        setDeleting(null);
        void reload(t('automation.errors.changedReloaded'));
      }
    },
  });

  const onHandleKey = (event: KeyboardEvent<HTMLButtonElement>, id: string, index: number) => {
    if (event.key === 'ArrowUp') {
      event.preventDefault();
      move(id, index - 1, 'handle');
    } else if (event.key === 'ArrowDown') {
      event.preventDefault();
      move(id, index + 1, 'handle');
    }
  };

  const onDrop = (event: DragEvent<HTMLLIElement>, index: number) => {
    event.preventDefault();
    if (dragging) move(dragging, index, 'handle');
    setDragging(null);
  };

  const ref = (key: string) => (el: HTMLButtonElement | null) => {
    if (el) buttons.current.set(key, el);
    else buttons.current.delete(key);
  };

  return (
    <div className="space-y-4">
      <p id="reorder-help" className="sr-only">
        {t('automation.list.reorderHelp')}
      </p>
      <div role="status" aria-live="polite" className="sr-only">
        {announcement}
      </div>
      {problem ? (
        <Alert tone="warning" live="assertive">
          {problem}
        </Alert>
      ) : null}
      <ol className="space-y-4" aria-label={t('automation.list.orderLabel')}>
        {rules.map((rule, index) => {
          const last = rule.stats.last_matched_at
            ? parseTimestamp(rule.stats.last_matched_at)
            : null;
          const unavailable = rule.actions.some((action) => !action.available);
          return (
            // eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions -- dragging is a pointer shortcut; the same moves are buttons and arrow keys (WCAG 2.1.1)
            <li
              key={rule.id}
              draggable
              onDragStart={(event) => {
                event.dataTransfer.effectAllowed = 'move';
                event.dataTransfer.setData('text/plain', rule.id);
                setDragging(rule.id);
              }}
              onDragEnd={() => {
                setDragging(null);
              }}
              onDragOver={(event) => {
                if (dragging) event.preventDefault();
              }}
              onDrop={(event) => {
                onDrop(event, index);
              }}
              className={cx(
                'flex flex-wrap gap-3 rounded-2xl border border-line bg-surface p-4 shadow-card sm:p-5',
                dragging === rule.id && 'opacity-60',
              )}
            >
              <div className="flex shrink-0 flex-col items-center gap-1">
                <button
                  ref={ref(`${rule.id}-handle`)}
                  type="button"
                  aria-label={t('automation.list.handle', {
                    name: rule.name,
                    position: index + 1,
                    count: rules.length,
                  })}
                  aria-describedby="reorder-help"
                  className="inline-flex size-11 cursor-grab items-center justify-center rounded-md text-fg-muted hover:bg-surface-muted hover:text-fg active:cursor-grabbing"
                  onKeyDown={(event) => {
                    onHandleKey(event, rule.id, index);
                  }}
                >
                  <Icon name="more-horizontal" className="rotate-90" />
                </button>
                <button
                  ref={ref(`${rule.id}-up`)}
                  type="button"
                  disabled={index === 0}
                  aria-label={t('automation.list.moveUp', { name: rule.name })}
                  className="inline-flex size-11 items-center justify-center rounded-md text-fg-muted hover:bg-surface-muted hover:text-fg disabled:opacity-40"
                  onClick={() => {
                    move(rule.id, index - 1, 'up');
                  }}
                >
                  <Icon name="chevron-up" />
                </button>
                <button
                  ref={ref(`${rule.id}-down`)}
                  type="button"
                  disabled={index === rules.length - 1}
                  aria-label={t('automation.list.moveDown', { name: rule.name })}
                  className="inline-flex size-11 items-center justify-center rounded-md text-fg-muted hover:bg-surface-muted hover:text-fg disabled:opacity-40"
                  onClick={() => {
                    move(rule.id, index + 1, 'down');
                  }}
                >
                  <Icon name="chevron-down" />
                </button>
              </div>
              <div className="min-w-[min(14rem,100%)] flex-1 space-y-2">
                <div className="flex flex-wrap items-center gap-2">
                  <h3 className="text-base font-bold tracking-tight break-words text-fg">
                    {rule.name}
                  </h3>
                  {rule.enabled ? null : (
                    <StatusBadge tone="neutral" icon="pause">
                      {t('automation.list.off')}
                    </StatusBadge>
                  )}
                  {unavailable ? (
                    <StatusBadge tone="warning">{t('automation.list.unavailable')}</StatusBadge>
                  ) : null}
                </div>
                <p className="text-sm text-fg-muted">
                  {t(`automation.list.mode.${rule.match_mode}`, {
                    count: rule.conditions.length,
                  })}{' '}
                  · {t('automation.list.actions', { count: rule.actions.length })}
                </p>
                <p className="text-sm text-fg">
                  {t('automation.list.matches', { count: rule.stats.matches_30d })} ·{' '}
                  {last
                    ? t('automation.list.lastMatched', {
                        when: formatRelativeTime(last, formatLocale),
                      })
                    : t('automation.list.neverMatched')}
                </p>
                <div className="flex flex-wrap items-center gap-3 pt-1">
                  <Checkbox
                    id={`rule-on-${rule.id}`}
                    label={
                      <>
                        <span aria-hidden="true">{t('automation.list.on')}</span>
                        <span className="sr-only">
                          {t('automation.list.enabledFor', { name: rule.name })}
                        </span>
                      </>
                    }
                    checked={rule.enabled}
                    disabled={toggle.isPending && toggle.variables.id === rule.id}
                    onChange={() => {
                      setProblem(null);
                      toggle.mutate(rule);
                    }}
                  />
                  <ButtonLink
                    to={automationRulePath(rule.id)}
                    variant="secondary"
                    size="sm"
                    aria-label={t('automation.list.editLabel', { name: rule.name })}
                  >
                    <Icon name="pencil" className="size-4" />
                    {t('automation.list.edit')}
                  </ButtonLink>
                  <Button
                    variant="secondary"
                    size="sm"
                    disabled={atCap}
                    loading={duplicate.isPending && duplicate.variables.id === rule.id}
                    aria-label={t('automation.list.duplicateLabel', { name: rule.name })}
                    onClick={() => {
                      setProblem(null);
                      duplicate.mutate(rule);
                    }}
                  >
                    <Icon name="copy" className="size-4" />
                    {t('automation.list.duplicate')}
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={t('automation.list.deleteLabel', { name: rule.name })}
                    onClick={() => {
                      remove.reset();
                      setDeleting(rule);
                    }}
                  >
                    <Icon name="trash" className="size-4" />
                    {t('automation.list.delete')}
                  </Button>
                </div>
              </div>
            </li>
          );
        })}
      </ol>
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) setDeleting(null);
        }}
        title={t('automation.list.deleteTitle', { name: deleting?.name ?? '' })}
        description={t('automation.list.deleteBody')}
        confirmLabel={t('automation.list.deleteConfirm')}
        pending={remove.isPending}
        error={remove.isError ? automationErrorMessage(remove.error, t) : null}
        onConfirm={() => {
          if (deleting) remove.mutate(deleting);
        }}
      />
    </div>
  );
}
