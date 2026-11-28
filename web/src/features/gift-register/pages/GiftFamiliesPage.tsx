import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Link, useNavigate } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Dialog } from '@/shared/components/Dialog';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextField } from '@/shared/components/TextField';
import { giftFamilyPath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterGiftWrite, giftApi, useFamilies, useRegisterParam } from '../api';
import { FamilyForm } from '../components/FamilyForm';
import { familyValues, membersFromText, type FamilyValues } from '../familyValues';
import { GiftNav } from '../components/GiftNav';
import { RegisterBar } from '../components/RegisterBar';
import { giftErrorMessage } from '../errors';
import { relationLabel } from '../labels';

type Status = 'active' | 'archived';

/** The private address book: family and person cards (never matched to Montra users). */
export function GiftFamiliesPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('gifts.families.title'));
  const register = useRegisterParam();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const [q, setQ] = useState('');
  const [status, setStatus] = useState<Status>('active');
  const [adding, setAdding] = useState(false);
  const families = useFamilies(register, q.trim(), status);
  const create = useMutation({
    mutationFn: (values: FamilyValues) =>
      giftApi.createFamily(
        {
          ...(register ? { register_id: register } : {}),
          name: values.name.trim(),
          ...(values.relation ? { relation: values.relation } : {}),
          ...(values.city.trim() ? { city: values.city.trim() } : {}),
          ...(values.notes.trim() ? { notes: values.notes.trim() } : {}),
          members: membersFromText(values.members),
        },
        idempotency.key,
      ),
    onSuccess: (family) => {
      idempotency.renew();
      afterGiftWrite(queryClient);
      void navigate(giftFamilyPath(family.id));
    },
  });
  return (
    <>
      <PageHeader
        title={t('gifts.families.title')}
        description={t('gifts.families.description')}
        actions={
          <Button
            onClick={() => {
              setAdding(true);
            }}
          >
            {t('gifts.family.add')}
          </Button>
        }
      />
      <RegisterBar />
      <GiftNav />
      <Card>
        <div className="mb-4 flex flex-col gap-4 sm:flex-row sm:items-end">
          <div role="search" className="flex-1">
            <TextField
              label={t('gifts.families.search')}
              type="search"
              value={q}
              onChange={(event) => {
                setQ(event.target.value);
              }}
            />
          </div>
          <RadioGroup<Status>
            legend={t('gifts.families.show')}
            variant="segmented"
            value={status}
            onChange={setStatus}
            options={[
              { value: 'active', label: t('gifts.families.active') },
              { value: 'archived', label: t('gifts.families.archived') },
            ]}
          />
        </div>
        {families.isPending ? (
          <LoadingState label={t('gifts.families.loading')} />
        ) : families.isError ? (
          <ErrorState
            titleAs="h2"
            title={t('gifts.families.error')}
            error={families.error}
            retrying={families.isFetching}
            onRetry={() => {
              void families.refetch();
            }}
          />
        ) : families.data.items.length === 0 ? (
          <EmptyState
            titleAs="h2"
            icon="users"
            title={q.trim() ? t('gifts.families.noMatch') : t('gifts.families.empty')}
            description={q.trim() ? undefined : t('gifts.families.emptyBody')}
          />
        ) : (
          <ul className="divide-y divide-line">
            {families.data.items.map((family) => (
              <li
                key={family.id}
                className="flex flex-wrap items-center justify-between gap-2 py-3"
              >
                <span>
                  <Link
                    to={giftFamilyPath(family.id)}
                    className="font-medium text-fg underline-offset-4 hover:underline"
                  >
                    {family.name}
                  </Link>
                  <span className="block text-sm text-fg-muted">
                    {[family.relation ? t(relationLabel[family.relation]) : null, family.city]
                      .filter(Boolean)
                      .join(' · ')}
                  </span>
                </span>
                <span className="flex items-center gap-2 text-sm text-fg-muted">
                  {family.status === 'archived' ? (
                    <StatusBadge icon="archive">{t('gifts.family.archivedBadge')}</StatusBadge>
                  ) : null}
                  {t('gifts.families.giftCount', { count: family.gift_count })}
                  {family.last_gift_date
                    ? ` · ${t('gifts.families.last', { date: formatLocalDate(family.last_gift_date, formatLocale) })}`
                    : ''}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Card>
      <Dialog
        open={adding}
        onOpenChange={setAdding}
        title={t('gifts.family.add')}
        busy={create.isPending}
      >
        <FamilyForm
          initial={familyValues()}
          submitLabel={t('gifts.family.save')}
          pending={create.isPending}
          error={create.isError ? giftErrorMessage(create.error, t) : null}
          onSubmit={(values) => {
            create.mutate(values);
          }}
          onCancel={() => {
            setAdding(false);
          }}
        />
      </Dialog>
    </>
  );
}
