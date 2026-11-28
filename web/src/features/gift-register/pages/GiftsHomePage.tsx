import { useState } from 'react';
import { Link } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { TextField } from '@/shared/components/TextField';
import { TextLink } from '@/shared/components/TextLink';
import { giftFamilyPath, giftSeasonPath, paths, withQuery } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import {
  useEvents,
  useFamilies,
  useInvitations,
  useRecentGifts,
  useRegister,
  useRegisterParam,
  useSeasons,
} from '../api';
import { EventRow } from '../components/EventRow';
import { ExportButtons } from '../components/ExportButtons';
import { GiftNav } from '../components/GiftNav';
import { GiftRow } from '../components/GiftRow';
import { QueryProblem } from '../components/QueryProblem';
import { RegisterBar } from '../components/RegisterBar';
import { SeasonUsage } from '../components/SeasonUsage';
import { relationLabel } from '../labels';

/**
 * The inbox entry point: shown only when friends invited you to co-edit
 * their register (the inbox itself has every state).
 */
function InvitationsBanner() {
  const t = useT();
  const invitations = useInvitations();
  const count = (invitations.data ?? []).filter((i) => i.status === 'pending').length;
  if (count === 0) return null;
  return (
    <Alert tone="info" title={t('gifts.home.invitations', { count })} className="mb-6">
      <p>{t('gifts.home.invitationsBody')}</p>
      <p>
        <TextLink to={paths.giftInvitations}>{t('gifts.home.reviewInvitations')}</TextLink>
      </p>
    </Alert>
  );
}

function UpcomingCard({ register }: { register: string }) {
  const t = useT();
  const events = useEvents(register, 'upcoming');
  return (
    <Card
      title={t('gifts.home.upcoming')}
      actions={
        <TextLink to={withQuery(paths.giftEvents, { register })}>
          {t('gifts.home.allEvents')}
        </TextLink>
      }
    >
      {events.isPending ? (
        <LoadingState label={t('gifts.events.loading')} />
      ) : events.isError ? (
        <ErrorState
          titleAs="h3"
          title={t('gifts.events.error')}
          error={events.error}
          retrying={events.isFetching}
          onRetry={() => {
            void events.refetch();
          }}
        />
      ) : events.data.items.length === 0 ? (
        <EmptyState
          titleAs="h3"
          icon="calendar"
          title={t('gifts.home.noUpcoming')}
          description={t('gifts.home.noUpcomingBody')}
          action={
            <ButtonLink to={withQuery(paths.giftEventNew, { register })} size="sm">
              {t('gifts.event.add')}
            </ButtonLink>
          }
        />
      ) : (
        <ul className="divide-y divide-line">
          {events.data.items.slice(0, 5).map((event) => (
            <EventRow key={event.id} event={event} />
          ))}
        </ul>
      )}
    </Card>
  );
}

function SeasonsCard({ register }: { register: string }) {
  const t = useT();
  const seasons = useSeasons(register);
  const current = (seasons.data ?? []).filter((s) => s.current);
  return (
    <Card
      title={t('gifts.home.seasons')}
      actions={
        <TextLink to={withQuery(paths.giftSeasons, { register })}>
          {t('gifts.home.allSeasons')}
        </TextLink>
      }
    >
      {seasons.isPending ? (
        <LoadingState label={t('gifts.seasons.loading')} />
      ) : seasons.isError ? (
        <ErrorState
          titleAs="h3"
          title={t('gifts.seasons.error')}
          error={seasons.error}
          retrying={seasons.isFetching}
          onRetry={() => {
            void seasons.refetch();
          }}
        />
      ) : current.length === 0 ? (
        <p className="text-fg-muted">{t('gifts.home.noSeason')}</p>
      ) : (
        <ul className="space-y-6">
          {current.map((season) => (
            <li key={season.id} className="space-y-2">
              <Link
                to={giftSeasonPath(season.id)}
                className="font-medium text-fg underline-offset-4 hover:underline"
              >
                {season.name}
              </Link>
              <SeasonUsage season={season} />
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

function RecentCard({ register }: { register: string }) {
  const t = useT();
  const gifts = useRecentGifts(register);
  return (
    <Card title={t('gifts.home.recent')}>
      {gifts.isPending ? (
        <LoadingState label={t('gifts.gifts.loading')} />
      ) : gifts.isError ? (
        <ErrorState
          titleAs="h3"
          title={t('gifts.gifts.error')}
          error={gifts.error}
          retrying={gifts.isFetching}
          onRetry={() => {
            void gifts.refetch();
          }}
        />
      ) : gifts.data.length === 0 ? (
        <EmptyState
          titleAs="h3"
          icon="gift"
          title={t('gifts.home.noGifts')}
          description={t('gifts.home.noGiftsBody')}
          action={
            <ButtonLink to={withQuery(paths.giftsNew, { register })} size="sm">
              {t('gifts.gift.add')}
            </ButtonLink>
          }
        />
      ) : (
        <ul className="divide-y divide-line">
          {gifts.data.map((gift) => (
            <GiftRow key={gift.id} gift={gift} />
          ))}
        </ul>
      )}
    </Card>
  );
}

function FamilySearch({ register }: { register: string }) {
  const t = useT();
  const [q, setQ] = useState('');
  const term = q.trim();
  const families = useFamilies(register, term);
  return (
    <Card title={t('gifts.home.search')}>
      <div role="search" className="space-y-3">
        <TextField
          label={t('gifts.home.searchLabel')}
          type="search"
          value={q}
          onChange={(event) => {
            setQ(event.target.value);
          }}
        />
        {term === '' ? null : families.isPending ? (
          <LoadingState label={t('gifts.families.loading')} />
        ) : families.isError ? (
          <ErrorState titleAs="h3" title={t('gifts.families.error')} error={families.error} />
        ) : families.data.items.length === 0 ? (
          <p className="text-fg-muted">{t('gifts.home.searchNone')}</p>
        ) : (
          <ul className="divide-y divide-line" aria-label={t('gifts.home.searchResults')}>
            {families.data.items.slice(0, 8).map((family) => (
              <li key={family.id} className="py-2">
                <Link
                  to={giftFamilyPath(family.id)}
                  className="font-medium text-fg underline-offset-4 hover:underline"
                >
                  {family.name}
                </Link>
                <span className="text-sm text-fg-muted">
                  {[family.relation ? t(relationLabel[family.relation]) : null, family.city]
                    .filter(Boolean)
                    .map((x) => ` · ${x ?? ''}`)
                    .join('')}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </Card>
  );
}

/**
 * Gifts home (spec §3.7): upcoming events with planned amounts, season
 * budget progress, recent entries and search by family, for your own
 * register or the one you co-edit.
 */
export function GiftsHomePage() {
  const t = useT();
  useDocumentTitle(t('gifts.title'));
  const register = useRegisterParam();
  const settings = useRegister(register);
  return (
    <>
      <PageHeader
        title={t('gifts.title')}
        description={t('gifts.description')}
        actions={
          settings.isSuccess ? (
            <div className="flex flex-wrap gap-2">
              <ButtonLink to={withQuery(paths.giftsNew, { register })}>
                {t('gifts.gift.add')}
              </ButtonLink>
              <ButtonLink variant="secondary" to={withQuery(paths.giftEventNew, { register })}>
                {t('gifts.event.add')}
              </ButtonLink>
            </div>
          ) : null
        }
      />
      <RegisterBar />
      <GiftNav />
      <InvitationsBanner />
      {!settings.isSuccess ? (
        <QueryProblem
          isPending={settings.isPending}
          error={settings.error}
          retrying={settings.isFetching}
          onRetry={() => {
            void settings.refetch();
          }}
          loadingLabel={t('gifts.loading')}
          errorTitle={t('gifts.error')}
        />
      ) : (
        <div className="grid gap-6 lg:grid-cols-2">
          <UpcomingCard register={register} />
          <SeasonsCard register={register} />
          <RecentCard register={register} />
          <div className="space-y-6">
            <FamilySearch register={register} />
            <Card title={t('gifts.export.title')} description={t('gifts.export.help')}>
              <ExportButtons register={register} />
            </Card>
          </div>
        </div>
      )}
    </>
  );
}
