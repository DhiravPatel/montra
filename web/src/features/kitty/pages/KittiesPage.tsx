import { useState } from 'react';
import { useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { groupKittyNewPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { useGroupKitties } from '../api';
import { KittyCard } from '../components/KittyCard';
import { KittyFrame } from '../components/KittyFrame';
import { canStartKitty } from '../group';
import type { GroupDetail, KittyListState } from '../types';

function KittyList({ group }: { group: GroupDetail }) {
  const t = useT();
  const [state, setState] = useState<KittyListState>('open');
  const kitties = useGroupKitties(group.id, state);
  const canStart = canStartKitty(group);

  let content;
  if (kitties.isPending) {
    content = (
      <LoadingState label={t('kitty.list.loading')}>
        <div className="grid gap-4 md:grid-cols-2" aria-hidden="true">
          <Skeleton className="h-48 w-full" />
          <Skeleton className="h-48 w-full" />
        </div>
      </LoadingState>
    );
  } else if (kitties.isError) {
    content = hasErrorCode(kitties.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h3" />
    ) : (
      <ErrorState
        titleAs="h3"
        title={t('kitty.list.error')}
        error={kitties.error}
        retrying={kitties.isFetching}
        onRetry={() => {
          void kitties.refetch();
        }}
      />
    );
  } else if (kitties.data.length === 0) {
    content = (
      <EmptyState
        titleAs="h3"
        icon="wallet"
        title={state === 'closed' ? t('kitty.list.emptyClosed') : t('kitty.list.empty')}
        description={t('kitty.list.emptyBody')}
        action={
          canStart && state !== 'closed' ? (
            <ButtonLink to={groupKittyNewPath(group.id)}>
              <Icon name="plus" className="size-4" />
              {t('kitty.new')}
            </ButtonLink>
          ) : undefined
        }
      />
    );
  } else {
    content = (
      <ul className="grid gap-4 md:grid-cols-2">
        {kitties.data.map((kitty) => (
          <li key={kitty.id}>
            <KittyCard kitty={kitty} />
          </li>
        ))}
      </ul>
    );
  }

  return (
    <Card
      title={t('kitty.list.title')}
      description={t('kitty.list.description')}
      actions={
        <RadioGroup<KittyListState>
          legend={t('kitty.list.show')}
          hideLegend
          value={state}
          onChange={setState}
          options={[
            { value: 'open', label: t('kitty.list.open') },
            { value: 'closed', label: t('kitty.list.closed') },
            { value: 'all', label: t('kitty.list.all') },
          ]}
        />
      }
    >
      <div aria-live="polite" aria-busy={kitties.isFetching}>
        {content}
      </div>
    </Card>
  );
}

/** A group's kitties (spec §1.10): cards with holder, cash on hand and progress. */
export function KittiesPage() {
  const t = useT();
  useDocumentTitle(t('kitty.title'));
  const { groupId = '' } = useParams();
  return (
    <KittyFrame
      groupId={groupId}
      title={t('kitty.title')}
      actions={(group) =>
        canStartKitty(group) ? (
          <ButtonLink to={groupKittyNewPath(group.id)}>
            <Icon name="plus" className="size-4" />
            {t('kitty.new')}
          </ButtonLink>
        ) : null
      }
    >
      {(group) => (
        <div className="space-y-6">
          <p className="text-sm text-fg-muted">{t('kitty.intro')}</p>
          <KittyList group={group} />
        </div>
      )}
    </KittyFrame>
  );
}
