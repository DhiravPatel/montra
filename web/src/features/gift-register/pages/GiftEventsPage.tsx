import { useState } from 'react';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { paths, withQuery } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { useEvents, useRegisterParam } from '../api';
import { EventRow } from '../components/EventRow';
import { GiftNav } from '../components/GiftNav';
import { RegisterBar } from '../components/RegisterBar';
import type { EventTab } from '../types';

/** Events: upcoming (soonest first), past or all. */
export function GiftEventsPage() {
  const t = useT();
  useDocumentTitle(t('gifts.events.title'));
  const register = useRegisterParam();
  const [tab, setTab] = useState<EventTab>('upcoming');
  const events = useEvents(register, tab);
  return (
    <>
      <PageHeader
        title={t('gifts.events.title')}
        description={t('gifts.events.description')}
        actions={
          <ButtonLink to={withQuery(paths.giftEventNew, { register })}>
            {t('gifts.event.add')}
          </ButtonLink>
        }
      />
      <RegisterBar />
      <GiftNav />
      <Card>
        <RadioGroup<EventTab>
          legend={t('gifts.events.show')}
          variant="segmented"
          value={tab}
          onChange={setTab}
          options={[
            { value: 'upcoming', label: t('gifts.events.upcoming') },
            { value: 'past', label: t('gifts.events.past') },
            { value: 'all', label: t('gifts.events.all') },
          ]}
          className="mb-4"
        />
        {events.isPending ? (
          <LoadingState label={t('gifts.events.loading')} />
        ) : events.isError ? (
          <ErrorState
            titleAs="h2"
            title={t('gifts.events.error')}
            error={events.error}
            retrying={events.isFetching}
            onRetry={() => {
              void events.refetch();
            }}
          />
        ) : events.data.items.length === 0 ? (
          <EmptyState
            titleAs="h2"
            icon="calendar"
            title={t('gifts.events.empty')}
            description={t('gifts.events.emptyBody')}
          />
        ) : (
          <ul className="divide-y divide-line">
            {events.data.items.map((event) => (
              <EventRow key={event.id} event={event} />
            ))}
          </ul>
        )}
      </Card>
    </>
  );
}
