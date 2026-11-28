import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { FormAlert } from '@/shared/forms/FormAlert';
import { paths, withQuery } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { afterGiftWrite, giftApi, useFamily } from '../api';
import { AddedBy } from '../components/AddedBy';
import { EventRow } from '../components/EventRow';
import { FamilyForm } from '../components/FamilyForm';
import { familyValues, membersFromText, type FamilyValues } from '../familyValues';
import { GiftNav } from '../components/GiftNav';
import { QueryProblem } from '../components/QueryProblem';
import { ReciprocityCard } from '../components/ReciprocityCard';
import { giftErrorMessage } from '../errors';
import { relationLabel } from '../labels';
import { giftKeys } from '../keys';

/** A family card: the timeline both ways, totals per currency, notes and the people under it. */
export function GiftFamilyPage() {
  const t = useT();
  // The title never carries the family's name.
  useDocumentTitle(t('gifts.family.documentTitle'));
  const { familyId = '' } = useParams();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const family = useFamily(familyId);
  const [editing, setEditing] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const update = useMutation({
    mutationFn: (values: FamilyValues) => {
      const version = family.data?.version ?? 0;
      const clear: ('relation' | 'city' | 'notes')[] = [];
      if (!values.relation) clear.push('relation');
      if (!values.city.trim()) clear.push('city');
      if (!values.notes.trim()) clear.push('notes');
      return giftApi.updateFamily(familyId, {
        version,
        name: values.name.trim(),
        ...(values.relation ? { relation: values.relation } : {}),
        ...(values.city.trim() ? { city: values.city.trim() } : {}),
        ...(values.notes.trim() ? { notes: values.notes.trim() } : {}),
        members: membersFromText(values.members),
        ...(clear.length > 0 ? { clear } : {}),
      });
    },
    onSuccess: (detail) => {
      queryClient.setQueryData(giftKeys.family(familyId), detail);
      afterGiftWrite(queryClient);
      setEditing(false);
    },
  });
  const archive = useMutation({
    mutationFn: (archived: boolean) =>
      giftApi.archiveFamily(familyId, family.data?.version ?? 0, archived),
    onSuccess: (detail) => {
      queryClient.setQueryData(giftKeys.family(familyId), detail);
      afterGiftWrite(queryClient);
    },
  });
  const remove = useMutation({
    mutationFn: () => giftApi.deleteFamily(familyId, family.data?.version ?? 0),
    onSuccess: () => {
      afterGiftWrite(queryClient);
      void navigate(paths.giftFamilies);
    },
  });

  if (!family.isSuccess) {
    return (
      <>
        <PageHeader title={t('gifts.family.documentTitle')} />
        <GiftNav />
        <QueryProblem
          isPending={family.isPending}
          error={family.error}
          retrying={family.isFetching}
          onRetry={() => {
            void family.refetch();
          }}
          loadingLabel={t('gifts.family.loading')}
          errorTitle={t('gifts.family.error')}
          notFoundTitle={t('gifts.family.notFound')}
        />
      </>
    );
  }
  const data = family.data;
  const archived = data.status === 'archived';
  return (
    <>
      <PageHeader
        title={data.name}
        description={[data.relation ? t(relationLabel[data.relation]) : null, data.city]
          .filter(Boolean)
          .join(' · ')}
        actions={
          <div className="flex flex-wrap gap-2">
            {archived ? null : (
              <ButtonLink
                to={withQuery(paths.giftsNew, { family: data.id, register: data.register_id })}
              >
                {t('gifts.gift.add')}
              </ButtonLink>
            )}
            <Button
              variant="secondary"
              onClick={() => {
                setEditing(true);
              }}
            >
              {t('common.edit')}
            </Button>
          </div>
        }
      />
      <GiftNav />
      <div className="space-y-6">
        <Card title={t('gifts.family.about')}>
          <div className="space-y-3">
            {archived ? (
              <StatusBadge icon="archive">{t('gifts.family.archivedBadge')}</StatusBadge>
            ) : null}
            {data.members.length > 0 ? (
              <div>
                <h3 className="text-sm font-medium text-fg-muted">{t('gifts.family.members')}</h3>
                <ul className="list-disc ps-5 text-fg">
                  {data.members.map((m, i) => (
                    <li key={`${m.name}-${i}`}>{m.name}</li>
                  ))}
                </ul>
              </div>
            ) : null}
            {data.notes ? (
              <div>
                <h3 className="text-sm font-medium text-fg-muted">{t('gifts.family.notes')}</h3>
                <p className="whitespace-pre-line text-fg">{data.notes}</p>
              </div>
            ) : null}
            <AddedBy addedBy={data.added_by} />
            <p className="text-sm text-fg-muted">{t('gifts.family.privateNote')}</p>
          </div>
        </Card>
        <ReciprocityCard reciprocity={data.reciprocity} title={t('gifts.family.timeline')} />
        <Card title={t('gifts.family.events')}>
          {data.events.length === 0 ? (
            <p className="text-fg-muted">{t('gifts.family.noEvents')}</p>
          ) : (
            <ul className="divide-y divide-line">
              {data.events.map((event) => (
                <EventRow key={event.id} event={event} />
              ))}
            </ul>
          )}
        </Card>
        <Card title={t('gifts.family.manage')}>
          <div className="space-y-3">
            <FormAlert
              message={
                archive.isError
                  ? giftErrorMessage(archive.error, t)
                  : remove.isError
                    ? giftErrorMessage(remove.error, t)
                    : null
              }
            />
            <div className="flex flex-wrap gap-2">
              <Button
                variant="secondary"
                loading={archive.isPending}
                onClick={() => {
                  archive.mutate(!archived);
                }}
              >
                {archived ? t('gifts.family.unarchive') : t('gifts.family.archive')}
              </Button>
              {data.can_delete ? (
                <Button
                  variant="danger"
                  onClick={() => {
                    setConfirmDelete(true);
                  }}
                >
                  {t('gifts.family.delete')}
                </Button>
              ) : null}
            </div>
            {data.can_delete ? null : (
              <p className="text-sm text-fg-muted">{t('gifts.family.cannotDelete')}</p>
            )}
          </div>
        </Card>
      </div>
      <Dialog
        open={editing}
        onOpenChange={setEditing}
        title={t('gifts.family.edit')}
        busy={update.isPending}
      >
        <FamilyForm
          initial={familyValues(data)}
          submitLabel={t('common.save')}
          pending={update.isPending}
          error={update.isError ? giftErrorMessage(update.error, t) : null}
          onSubmit={(values) => {
            update.mutate(values);
          }}
          onCancel={() => {
            setEditing(false);
          }}
        />
      </Dialog>
      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        title={t('gifts.family.deleteTitle')}
        description={t('gifts.family.deleteBody')}
        confirmLabel={t('gifts.family.delete')}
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
