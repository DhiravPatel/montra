import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useSearchParams } from 'react-router';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { IconButton } from '@/shared/components/IconButton';
import { PageHeader } from '@/shared/components/PageHeader';
import { Select } from '@/shared/components/Select';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { invalidateFinance } from '@/shared/finance/keys';
import { formatDate, parseTimestamp } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { quickAddApi, useQuickAddTemplates } from '../api';
import { TemplateFormDialog } from '../components/TemplateFormDialog';
import { isStale, quickAddErrorMessage } from '../errors';
import { problemKey, typeIcon, typeLabel } from '../labels';
import type { QuickAddSort, QuickAddTemplate } from '../types';

const SORTS: readonly QuickAddSort[] = ['pinned', 'most_used', 'recent', 'name'];

function isSort(value: string | null): value is QuickAddSort {
  return SORTS.includes(value as QuickAddSort);
}

/** Manage Quick Add templates and favourites (`/quick-add`, W4 §3). */
export function QuickAddPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('quickAdd.title'));
  const toast = useToast();
  const queryClient = useQueryClient();
  const formatMoney = useFormatMoney();
  const [params, setParams] = useSearchParams();
  const sortParam = params.get('sort');
  const sort: QuickAddSort = isSort(sortParam) ? sortParam : 'pinned';
  const list = useQuickAddTemplates(sort);
  const [creating, setCreating] = useState(false);
  const [deleting, setDeleting] = useState<QuickAddTemplate | null>(null);
  const editId = params.get('edit') ?? '';
  const editing = list.data?.templates.find((item) => item.id === editId) ?? null;

  const closeEdit = () => {
    const next = new URLSearchParams(params);
    next.delete('edit');
    setParams(next, { replace: true });
  };
  const fail = (error: unknown) => {
    if (isStale(error)) {
      void list.refetch();
      toast.show({ tone: 'warning', title: t('quickAdd.errors.changedElsewhere') });
      return;
    }
    toast.show({ tone: 'danger', title: quickAddErrorMessage(error, t, formatLocale) });
  };
  const pins = useMutation({
    mutationFn: (
      change: { kind: 'pin' | 'unpin'; id: string } | { kind: 'order'; ids: string[] },
    ) => {
      const version = list.data?.pins_version ?? 1;
      if (change.kind === 'order') return quickAddApi.setPins(version, change.ids);
      return change.kind === 'pin'
        ? quickAddApi.pin(change.id, version)
        : quickAddApi.unpin(change.id, version);
    },
    onSuccess: () => {
      void invalidateFinance(queryClient);
    },
    onError: fail,
  });
  const remove = useMutation({
    mutationFn: (id: string) => quickAddApi.remove(id),
    onSuccess: () => {
      setDeleting(null);
      toast.show({ tone: 'success', title: t('quickAdd.deleted') });
      void invalidateFinance(queryClient);
    },
  });

  const header = (
    <PageHeader
      title={t('quickAdd.title')}
      description={t('quickAdd.description')}
      actions={
        <Button
          onClick={() => {
            setCreating(true);
          }}
        >
          <Icon name="plus" className="size-4" />
          {t('quickAdd.new')}
        </Button>
      }
    />
  );

  let content;
  if (list.isPending) {
    content = <LoadingState label={t('quickAdd.loading')} />;
  } else if (list.isError) {
    content = (
      <ErrorState
        title={t('quickAdd.error')}
        error={list.error}
        retrying={list.isFetching}
        onRetry={() => {
          void list.refetch();
        }}
      />
    );
  } else if (list.data.templates.length === 0) {
    content = (
      <EmptyState
        icon="bookmark"
        title={t('quickAdd.empty.title')}
        description={t('quickAdd.empty.body')}
        action={
          <Button
            onClick={() => {
              setCreating(true);
            }}
          >
            {t('quickAdd.new')}
          </Button>
        }
      />
    );
  } else {
    const data = list.data;
    const favourites = data.templates
      .filter((item) => item.pinned)
      .sort((a, b) => (a.pinned_position ?? 0) - (b.pinned_position ?? 0));
    const favIds = favourites.map((item) => item.id);
    const move = (index: number, by: -1 | 1) => {
      const ids = [...favIds];
      const [moved] = ids.splice(index, 1);
      if (moved === undefined) return;
      ids.splice(index + by, 0, moved);
      pins.mutate({ kind: 'order', ids });
    };
    const full = favourites.length >= data.max_pins;
    content = (
      <div className="grid gap-6">
        <p className="text-sm text-fg-muted">
          {t('quickAdd.usage', {
            count: data.templates.length,
            max: data.max_templates,
            pinned: favourites.length,
            maxPins: data.max_pins,
          })}
        </p>
        <Card
          title={t('quickAdd.favourites.title')}
          description={t('quickAdd.favourites.description')}
        >
          {favourites.length === 0 ? (
            <p className="text-sm text-fg-muted">{t('quickAdd.favourites.none')}</p>
          ) : (
            <ol className="divide-y divide-line">
              {favourites.map((item, index) => (
                <li key={item.id} className="flex items-center gap-3 py-3.5">
                  <span className="w-6 text-center text-sm font-semibold text-fg-muted tabular-nums">
                    {index + 1}
                  </span>
                  <span className="min-w-0 flex-1 font-semibold break-words">{item.name}</span>
                  <IconButton
                    icon="arrow-up"
                    label={t('quickAdd.favourites.moveUp', { name: item.name })}
                    disabled={index === 0 || pins.isPending}
                    onClick={() => {
                      move(index, -1);
                    }}
                  />
                  <IconButton
                    icon="arrow-down"
                    label={t('quickAdd.favourites.moveDown', { name: item.name })}
                    disabled={index === favourites.length - 1 || pins.isPending}
                    onClick={() => {
                      move(index, 1);
                    }}
                  />
                </li>
              ))}
            </ol>
          )}
        </Card>
        <Card
          title={t('quickAdd.all.title')}
          actions={
            <Select
              label={t('quickAdd.sort.label')}
              value={sort}
              options={SORTS.map((value) => ({ value, label: t(`quickAdd.sort.${value}`) }))}
              onChange={(event) => {
                const next = new URLSearchParams(params);
                next.set('sort', event.target.value);
                setParams(next, { replace: true });
              }}
            />
          }
        >
          <ul className="divide-y divide-line">
            {data.templates.map((item) => {
              const lastUsed = parseTimestamp(item.last_used_at);
              return (
                <li key={item.id} className="flex flex-wrap items-start gap-3 py-3.5">
                  <span className="flex size-10 shrink-0 items-center justify-center rounded-full bg-surface-muted">
                    <Icon name={typeIcon[item.type]} className="size-5 text-accent" />
                  </span>
                  <div className="min-w-0 flex-1 basis-48">
                    <p className="font-semibold break-words">{item.name}</p>
                    <p className="text-sm text-fg-muted">
                      {[
                        t(typeLabel[item.type]),
                        item.to_account
                          ? `${item.account.name} → ${item.to_account.name}`
                          : item.account.name,
                        item.amount ? formatMoney(item.amount) : t('quickAdd.askAmount'),
                      ].join(' · ')}
                    </p>
                    <p className="text-sm text-fg-muted">
                      {t('quickAdd.used.count', { count: item.usage_count })}
                      {lastUsed
                        ? ` · ${t('quickAdd.used.last', { date: formatDate(lastUsed, formatLocale) })}`
                        : ''}
                    </p>
                    {item.state === 'needs_fixing' ? (
                      <div className="mt-2 space-y-1">
                        <StatusBadge tone="warning" icon="alert-triangle">
                          {t('quickAdd.state.needs_fixing')}
                        </StatusBadge>
                        <ul className="list-disc ps-5 text-sm text-fg">
                          {item.problems.map((problem) => (
                            <li key={`${problem.field}-${problem.code}`}>
                              {t(problemKey(problem))}
                            </li>
                          ))}
                        </ul>
                      </div>
                    ) : null}
                  </div>
                  <div className="flex flex-wrap gap-2">
                    {item.pinned ? (
                      <Button
                        size="sm"
                        variant="secondary"
                        loading={
                          pins.isPending &&
                          pins.variables.kind === 'unpin' &&
                          pins.variables.id === item.id
                        }
                        aria-label={t('quickAdd.unpinLabel', { name: item.name })}
                        onClick={() => {
                          pins.mutate({ kind: 'unpin', id: item.id });
                        }}
                      >
                        {t('quickAdd.unpin')}
                      </Button>
                    ) : (
                      <Button
                        size="sm"
                        variant="secondary"
                        aria-disabled={full || undefined}
                        aria-label={t('quickAdd.pinLabel', { name: item.name })}
                        title={
                          full
                            ? t('quickAdd.errors.pin_limit_reached', { limit: data.max_pins })
                            : undefined
                        }
                        onClick={() => {
                          if (full) {
                            toast.show({
                              tone: 'warning',
                              title: t('quickAdd.errors.pin_limit_reached', {
                                limit: data.max_pins,
                              }),
                            });
                            return;
                          }
                          pins.mutate({ kind: 'pin', id: item.id });
                        }}
                      >
                        {t('quickAdd.pin')}
                      </Button>
                    )}
                    <Button
                      size="sm"
                      variant="secondary"
                      aria-label={
                        item.state === 'needs_fixing'
                          ? t('quickAdd.fixLabel', { name: item.name })
                          : t('quickAdd.editLabel', { name: item.name })
                      }
                      onClick={() => {
                        const next = new URLSearchParams(params);
                        next.set('edit', item.id);
                        setParams(next, { replace: true });
                      }}
                    >
                      {item.state === 'needs_fixing' ? t('quickAdd.fix.edit') : t('common.edit')}
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      aria-label={t('quickAdd.deleteLabel', { name: item.name })}
                      onClick={() => {
                        remove.reset();
                        setDeleting(item);
                      }}
                    >
                      {t('common.delete')}
                    </Button>
                  </div>
                </li>
              );
            })}
          </ul>
        </Card>
      </div>
    );
  }

  return (
    <>
      {header}
      {content}
      <TemplateFormDialog key="create" template={null} open={creating} onOpenChange={setCreating} />
      {editing ? (
        <TemplateFormDialog
          key={`${editing.id}-${editing.version}`}
          template={editing}
          open
          onOpenChange={(open) => {
            if (!open) closeEdit();
          }}
          onStale={() => {
            void list.refetch();
          }}
        />
      ) : null}
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) setDeleting(null);
        }}
        title={t('quickAdd.delete.title')}
        description={t('quickAdd.delete.body', { name: deleting?.name ?? '' })}
        confirmLabel={t('common.delete')}
        pending={remove.isPending}
        error={remove.isError ? quickAddErrorMessage(remove.error, t, formatLocale) : null}
        onConfirm={() => {
          if (deleting) remove.mutate(deleting.id);
        }}
      />
    </>
  );
}
