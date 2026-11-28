import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useParams } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { PageHeader } from '@/shared/components/PageHeader';
import { Select } from '@/shared/components/Select';
import { LoadingState } from '@/shared/components/states';
import { TextArea } from '@/shared/components/TextArea';
import { useToast } from '@/shared/components/toast/ToastContext';
import { ownedItemPath } from '@/shared/config/paths';
import { invalidateFinance } from '@/shared/finance/keys';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { ownedApi, useOwnedItem } from '../api';
import { ClaimPacksCard, PackActions, PackSummary } from '../components/ClaimPacks';
import { ClaimsCard } from '../components/ClaimsCard';
import { BackLink, ItemLoadProblem } from '../components/ItemLoadProblem';
import { ownedErrorMessage } from '../errors';
import { CLAIM_PARTS, claimKindLabel, claimPartLabel, isEnded } from '../labels';
import type {
  OwnedClaimPack,
  OwnedClaimPackInput,
  OwnedClaimPart,
  OwnedItemDetail,
} from '../types';

const ISSUE_MAX = 2000;

/** What each part would contain right now (a ticked part with nothing in it is refused). */
function partHint(
  item: OwnedItemDetail,
  part: OwnedClaimPart,
): { key: MessageKey; count?: number } {
  switch (part) {
    case 'invoice': {
      const count = item.documents.filter((document) => document.kind === 'invoice').length;
      return count > 0
        ? { key: 'thingsIOwn.pack.hint.files', count }
        : { key: 'thingsIOwn.pack.hint.none' };
    }
    case 'warranty_card': {
      const count = item.documents.filter((document) => document.kind === 'warranty_card').length;
      return count > 0
        ? { key: 'thingsIOwn.pack.hint.files', count }
        : { key: 'thingsIOwn.pack.hint.none' };
    }
    case 'photos': {
      const count = item.documents.filter((document) => document.kind === 'photo').length;
      return count > 0
        ? { key: 'thingsIOwn.pack.hint.photos', count }
        : { key: 'thingsIOwn.pack.hint.none' };
    }
    case 'serial':
      return item.serial_number
        ? { key: 'thingsIOwn.pack.hint.serial' }
        : { key: 'thingsIOwn.pack.hint.noSerial' };
    case 'service_history': {
      const count = item.services.filter((service) => !service.voided).length;
      return count > 0
        ? { key: 'thingsIOwn.pack.hint.services', count }
        : { key: 'thingsIOwn.pack.hint.none' };
    }
    case 'issue_description':
      return { key: 'thingsIOwn.pack.hint.issue' };
  }
}

/** Parts ticked to start with: the ones that have something in them (never the issue text). */
function defaultParts(item: OwnedItemDetail): Set<OwnedClaimPart> {
  const parts = new Set<OwnedClaimPart>();
  for (const part of CLAIM_PARTS) {
    if (part === 'issue_description') continue;
    const hint = partHint(item, part);
    if (hint.key !== 'thingsIOwn.pack.hint.none' && hint.key !== 'thingsIOwn.pack.hint.noSerial') {
      parts.add(part);
    }
  }
  return parts;
}

function CreatePackCard({ item }: { item: OwnedItemDetail }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const [parts, setParts] = useState<Set<OwnedClaimPart>>(() => defaultParts(item));
  const [issue, setIssue] = useState('');
  const [claimId, setClaimId] = useState('');
  const [issueError, setIssueError] = useState<string | undefined>();
  const [partsError, setPartsError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const [created, setCreated] = useState<OwnedClaimPack | null>(null);
  const mutation = useMutation({
    mutationFn: (body: OwnedClaimPackInput) => ownedApi.createPack(item.id, body, idempotency.key),
    onSuccess: () => {
      idempotency.renew();
      void invalidateFinance(queryClient);
    },
  });
  const claim = item.claims.find((entry) => entry.id === claimId);

  const toggle = (part: OwnedClaimPart, on: boolean) => {
    setParts((current) => {
      const next = new Set(current);
      if (on) next.add(part);
      else next.delete(part);
      return next;
    });
  };

  const submit = () => {
    if (mutation.isPending) return;
    setError(null);
    const chosen = CLAIM_PARTS.filter((part) => parts.has(part));
    let problem = false;
    if (chosen.length === 0) {
      setPartsError(t('thingsIOwn.pack.partsRequired'));
      problem = true;
    } else setPartsError(undefined);
    const text = issue.trim();
    if (parts.has('issue_description') && !text && !claim?.issue_description) {
      setIssueError(t('thingsIOwn.pack.issueRequired'));
      problem = true;
    } else setIssueError(undefined);
    if (problem) return;
    mutation.mutate(
      {
        parts: chosen,
        ...(claimId ? { claim_id: claimId } : {}),
        ...(parts.has('issue_description') && text ? { issue_description: text } : {}),
      },
      {
        onSuccess: (pack) => {
          setCreated(pack);
          toast.show({ tone: 'success', title: t('thingsIOwn.pack.ready') });
        },
        onError: (failure) => {
          setError(ownedErrorMessage(failure, t));
        },
      },
    );
  };

  return (
    <Card title={t('thingsIOwn.pack.createTitle')} description={t('thingsIOwn.pack.createHelp')}>
      <form
        noValidate
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <FormAlert message={error} />
        <Alert tone="info">{t('thingsIOwn.pack.alwaysIncluded')}</Alert>
        <fieldset
          className="space-y-3"
          aria-describedby={partsError ? 'pack-parts-error' : undefined}
        >
          <legend className="text-sm font-semibold text-fg">
            {t('thingsIOwn.pack.partsLegend')}
          </legend>
          {CLAIM_PARTS.map((part) => {
            const hint = partHint(item, part);
            return (
              <Checkbox
                key={part}
                label={t(claimPartLabel[part])}
                description={t(
                  hint.key,
                  hint.count !== undefined ? { count: hint.count } : undefined,
                )}
                checked={parts.has(part)}
                onChange={(event) => {
                  toggle(part, event.target.checked);
                }}
              />
            );
          })}
          {partsError ? (
            <p id="pack-parts-error" role="alert" className="text-sm text-danger">
              {partsError}
            </p>
          ) : null}
        </fieldset>
        {item.claims.length > 0 ? (
          <Select
            label={t('thingsIOwn.pack.claim')}
            optional
            placeholder={t('common.none')}
            options={item.claims.map((entry) => ({
              value: entry.id,
              label: t('thingsIOwn.end.claimOption', {
                kind: t(claimKindLabel[entry.kind]),
                date: formatLocalDate(entry.opened_on, formatLocale),
              }),
            }))}
            value={claimId}
            onChange={(event) => {
              setClaimId(event.target.value);
            }}
          />
        ) : null}
        {parts.has('issue_description') ? (
          <TextArea
            label={t('thingsIOwn.pack.issue')}
            maxLength={ISSUE_MAX}
            optional={Boolean(claim?.issue_description)}
            help={
              claim?.issue_description
                ? t('thingsIOwn.pack.issueFromClaim')
                : t('thingsIOwn.pack.issueHelp')
            }
            value={issue}
            error={issueError}
            onChange={(event) => {
              setIssue(event.target.value);
            }}
          />
        ) : null}
        <div className="flex justify-end">
          <Button type="submit" loading={mutation.isPending}>
            {t('thingsIOwn.pack.createSubmit')}
          </Button>
        </div>
      </form>
      {created ? (
        <section
          aria-labelledby="pack-ready"
          className="mt-6 space-y-3 rounded-lg bg-surface-muted p-4"
        >
          <h3 id="pack-ready" className="font-semibold text-fg">
            {t('thingsIOwn.pack.ready')}
          </h3>
          <PackSummary pack={created} />
          <PackActions itemId={item.id} pack={created} />
          <p className="text-sm text-fg-muted">{t('thingsIOwn.pack.private')}</p>
        </section>
      ) : null}
    </Card>
  );
}

/**
 * Warranty claim (spec §5.4 E): tick what to include, create the PDF, then
 * download it or share it through the device's share sheet (there is no
 * public link); the claim log below.
 */
export function OwnedItemClaimPage() {
  const { t } = useI18n();
  useDocumentTitle(t('thingsIOwn.claimPage.title'));
  const { itemId = '' } = useParams();
  const query = useOwnedItem(itemId);
  if (query.isPending) {
    return (
      <>
        <BackLink />
        <LoadingState label={t('thingsIOwn.detail.loading')} />
      </>
    );
  }
  if (query.isError) {
    return (
      <>
        <BackLink />
        <PageHeader title={t('thingsIOwn.claimPage.title')} />
        <ItemLoadProblem
          error={query.error}
          retrying={query.isFetching}
          onRetry={() => {
            void query.refetch();
          }}
        />
      </>
    );
  }
  const item = query.data;
  const editable = !isEnded(item.status);
  return (
    <>
      <BackLink to={ownedItemPath(item.id)} label={t('thingsIOwn.backToItem')} />
      <PageHeader title={t('thingsIOwn.claimPage.title')} description={item.name} />
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          {editable ? (
            <CreatePackCard item={item} />
          ) : (
            <Alert tone="info">{t('thingsIOwn.errors.item_ended')}</Alert>
          )}
          <ClaimPacksCard itemId={item.id} packs={item.claim_packs} />
        </div>
        <div className="space-y-6">
          <ClaimsCard item={item} editable={editable} />
        </div>
      </div>
    </>
  );
}
