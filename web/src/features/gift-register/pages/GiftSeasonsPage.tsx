import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Link } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Dialog } from '@/shared/components/Dialog';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { giftSeasonPath } from '@/shared/config/paths';
import { formatLocalDateRange } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterGiftWrite, giftApi, useRegister, useRegisterParam, useSeasons } from '../api';
import { GiftNav } from '../components/GiftNav';
import { RegisterBar } from '../components/RegisterBar';
import { SeasonForm, type SeasonSubmit } from '../components/SeasonForm';
import { SeasonUsage } from '../components/SeasonUsage';
import { giftErrorMessage } from '../errors';

/** Gifting seasons: a date range with a budget per currency; planned and given gifts count against it. */
export function GiftSeasonsPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('gifts.seasons.title'));
  const register = useRegisterParam();
  const settings = useRegister(register);
  const seasons = useSeasons(register);
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const [adding, setAdding] = useState(false);
  const create = useMutation({
    mutationFn: (body: SeasonSubmit) =>
      giftApi.createSeason(
        { ...(register ? { register_id: register } : {}), ...body },
        idempotency.key,
      ),
    onSuccess: () => {
      idempotency.renew();
      afterGiftWrite(queryClient);
      setAdding(false);
    },
  });
  return (
    <>
      <PageHeader
        title={t('gifts.seasons.title')}
        description={t('gifts.seasons.description')}
        actions={
          <Button
            onClick={() => {
              setAdding(true);
            }}
            disabled={!settings.isSuccess}
          >
            {t('gifts.season.add')}
          </Button>
        }
      />
      <RegisterBar />
      <GiftNav />
      {seasons.isPending ? (
        <LoadingState label={t('gifts.seasons.loading')} />
      ) : seasons.isError ? (
        <ErrorState
          titleAs="h2"
          title={t('gifts.seasons.error')}
          error={seasons.error}
          retrying={seasons.isFetching}
          onRetry={() => {
            void seasons.refetch();
          }}
        />
      ) : seasons.data.length === 0 ? (
        <EmptyState
          titleAs="h2"
          icon="pie-chart"
          title={t('gifts.seasons.empty')}
          description={t('gifts.seasons.emptyBody')}
        />
      ) : (
        <div className="space-y-6">
          {seasons.data.map((season) => (
            <Card key={season.id}>
              <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-lg font-bold tracking-tight text-fg">
                  <Link
                    to={giftSeasonPath(season.id)}
                    className="underline-offset-4 hover:underline"
                  >
                    {season.name}
                  </Link>
                </h2>
                <span className="flex items-center gap-2 text-sm text-fg-muted">
                  {formatLocalDateRange(season.starts_on, season.ends_on, formatLocale)}
                  {season.current ? (
                    <StatusBadge tone="info">{t('gifts.season.current')}</StatusBadge>
                  ) : null}
                </span>
              </div>
              <SeasonUsage season={season} />
            </Card>
          ))}
        </div>
      )}
      {adding && settings.data ? (
        <Dialog
          open={adding}
          onOpenChange={setAdding}
          title={t('gifts.season.add')}
          busy={create.isPending}
        >
          <SeasonForm
            initial={{
              name: '',
              startsOn: '',
              endsOn: '',
              budgets: [{ currency: settings.data.default_currency, amount: '' }],
            }}
            submitLabel={t('gifts.season.save')}
            pending={create.isPending}
            error={create.isError ? giftErrorMessage(create.error, t) : null}
            onSubmit={(body) => {
              create.mutate(body);
            }}
            onCancel={() => {
              setAdding(false);
            }}
          />
        </Dialog>
      ) : null}
    </>
  );
}
