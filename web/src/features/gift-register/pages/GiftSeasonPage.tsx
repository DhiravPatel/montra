import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { alertMessage, useBudgetAlertActions } from '@/features/budgets/alertActions';
import { BudgetAlertButtons } from '@/features/budgets/components/BudgetAlertButtons';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { paths } from '@/shared/config/paths';
import type { BudgetAlert } from '@/shared/finance/types';
import { formatDateTime, formatLocalDateRange, parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterGiftWrite, giftApi, useSeason } from '../api';
import { AddedBy } from '../components/AddedBy';
import { GiftNav } from '../components/GiftNav';
import { QueryProblem } from '../components/QueryProblem';
import { SeasonForm, type SeasonSubmit } from '../components/SeasonForm';
import { SeasonUsage } from '../components/SeasonUsage';
import { giftErrorMessage } from '../errors';
import { giftKeys } from '../keys';
import type { GiftSeason, GiftSeasonAlert } from '../types';

/** A season's alert as the budget alert it is (snooze and dismiss are the budget alert's). */
function asBudgetAlert(season: GiftSeason, alert: GiftSeasonAlert): BudgetAlert {
  return {
    id: alert.id,
    source: 'gift_season',
    gift_season_id: season.id,
    currency: alert.currency,
    budget_name: season.name,
    kind: 'threshold',
    threshold: alert.threshold,
    period_start: season.starts_on,
    status: alert.status,
    triggered_at: alert.reached_at,
    ...(alert.snoozed_until ? { snoozed_until: alert.snoozed_until } : {}),
  };
}

/**
 * One season: usage per currency, the 80 % / 100 % alerts raised (budget
 * alerts: snooze and dismiss here or in Budgets), edit and delete.
 */
export function GiftSeasonPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('gifts.season.documentTitle'));
  const { seasonId = '' } = useParams();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const season = useSeason(seasonId);
  const alertActions = useBudgetAlertActions({
    onSettled: () => queryClient.invalidateQueries({ queryKey: giftKeys.season(seasonId) }),
  });
  const [editing, setEditing] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const update = useMutation({
    mutationFn: (body: SeasonSubmit) =>
      giftApi.updateSeason(seasonId, { version: season.data?.version ?? 0, ...body }),
    onSuccess: (next) => {
      queryClient.setQueryData(giftKeys.season(seasonId), next);
      afterGiftWrite(queryClient);
      setEditing(false);
    },
  });
  const remove = useMutation({
    mutationFn: () => giftApi.deleteSeason(seasonId, season.data?.version ?? 0),
    onSuccess: () => {
      afterGiftWrite(queryClient);
      void navigate(paths.giftSeasons);
    },
  });
  if (!season.isSuccess) {
    return (
      <>
        <PageHeader title={t('gifts.season.documentTitle')} />
        <GiftNav />
        <QueryProblem
          isPending={season.isPending}
          error={season.error}
          retrying={season.isFetching}
          onRetry={() => {
            void season.refetch();
          }}
          loadingLabel={t('gifts.seasons.loading')}
          errorTitle={t('gifts.seasons.error')}
          notFoundTitle={t('gifts.season.notFound')}
        />
      </>
    );
  }
  const data = season.data;
  return (
    <>
      <PageHeader
        title={data.name}
        description={formatLocalDateRange(data.starts_on, data.ends_on, formatLocale)}
        actions={
          <Button
            variant="secondary"
            onClick={() => {
              setEditing(true);
            }}
          >
            {t('common.edit')}
          </Button>
        }
      />
      <GiftNav />
      <div className="space-y-6">
        <Card title={t('gifts.season.usage')} description={t('gifts.season.usageHelp')}>
          <SeasonUsage season={data} />
        </Card>
        <Card title={t('gifts.season.alerts')} description={t('gifts.season.alertsHelp')}>
          {data.alerts.length === 0 ? (
            <p className="text-fg-muted">{t('gifts.season.noAlerts')}</p>
          ) : (
            <ul className="divide-y divide-line">
              {data.alerts.map((a) => {
                const at = parseTimestamp(a.reached_at);
                const until = parseTimestamp(a.snoozed_until);
                const alert = asBudgetAlert(data, a);
                return (
                  <li
                    key={a.id}
                    className="flex flex-col gap-3 py-3 first:pt-0 last:pb-0 sm:flex-row sm:items-center"
                  >
                    <div className="min-w-0 flex-1 space-y-1">
                      <p className="text-fg">
                        {t('gifts.season.alertLine', {
                          threshold: a.threshold,
                          currency: a.currency,
                          date: at ? formatDateTime(at, formatLocale) : a.reached_at,
                        })}
                      </p>
                      {a.status === 'active' ? (
                        <StatusBadge tone="warning" icon="bell">
                          {t('gifts.season.alertStatus.active')}
                        </StatusBadge>
                      ) : a.status === 'snoozed' ? (
                        <StatusBadge tone="neutral" icon="bell-off">
                          {t('gifts.season.alertStatus.snoozed', {
                            when: until ? formatDateTime(until, formatLocale) : '',
                          })}
                        </StatusBadge>
                      ) : (
                        <StatusBadge tone="neutral" icon="x">
                          {t('gifts.season.alertStatus.dismissed')}
                        </StatusBadge>
                      )}
                    </div>
                    <BudgetAlertButtons
                      alert={alert}
                      message={alertMessage(alert, t, formatLocale)}
                      actions={alertActions}
                    />
                  </li>
                );
              })}
            </ul>
          )}
        </Card>
        <Card title={t('gifts.season.manage')}>
          <div className="space-y-3">
            <AddedBy addedBy={data.added_by} />
            <div>
              <Button
                variant="danger"
                onClick={() => {
                  setConfirmDelete(true);
                }}
              >
                {t('gifts.season.delete')}
              </Button>
            </div>
          </div>
        </Card>
      </div>
      {editing ? (
        <Dialog
          open={editing}
          onOpenChange={setEditing}
          title={t('gifts.season.edit')}
          busy={update.isPending}
        >
          <SeasonForm
            initial={{
              name: data.name,
              startsOn: data.starts_on,
              endsOn: data.ends_on,
              budgets:
                data.budgets.length > 0
                  ? data.budgets.map((b) => ({ currency: b.currency, amount: b.amount }))
                  : [{ currency: data.usage[0]?.currency ?? 'INR', amount: '' }],
            }}
            submitLabel={t('common.save')}
            pending={update.isPending}
            error={update.isError ? giftErrorMessage(update.error, t) : null}
            onSubmit={(body) => {
              update.mutate(body);
            }}
            onCancel={() => {
              setEditing(false);
            }}
          />
        </Dialog>
      ) : null}
      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        title={t('gifts.season.deleteTitle')}
        description={t('gifts.season.deleteBody')}
        confirmLabel={t('gifts.season.delete')}
        tone="danger"
        pending={remove.isPending}
        error={remove.isError ? giftErrorMessage(remove.error, t) : null}
        onConfirm={() => {
          remove.mutate();
        }}
      />
    </>
  );
}
