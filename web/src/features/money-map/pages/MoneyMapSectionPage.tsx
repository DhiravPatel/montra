import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { useToast } from '@/shared/components/toast/ToastContext';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { moneyMapApi, useMoneyMapSection } from '../api';
import { Disclaimer } from '../components/Disclaimer';
import { EntryDialog } from '../components/EntryDialog';
import { LetterEditor } from '../components/LetterEditor';
import { SourcePicker } from '../components/SourcePicker';
import { StartCard } from '../components/StartCard';
import { moneyMapErrorMessage, moneyMapRuleCode } from '../errors';
import { entryTitle, fieldFacts, liveSummary } from '../format';
import { moneyMapKeys } from '../keys';
import { isPullSection, isSectionKey, sectionHelp, sectionLabel } from '../labels';
import type { MoneyMapEntry, MoneyMapEntrySection, MoneyMapSection } from '../types';

function EntryRow({
  entry,
  onEdit,
  onDelete,
}: {
  entry: MoneyMapEntry;
  onEdit: () => void;
  onDelete: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const title = entryTitle(entry.fields, entry.live, t);
  const facts = fieldFacts(entry.fields, t, formatLocale);
  return (
    <li className="space-y-1 py-3">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="font-semibold text-fg">{title}</h3>
        {entry.live ? (
          entry.live.available ? (
            <StatusBadge tone="info" icon="refresh">
              {t('moneyMap.entry.live')}
            </StatusBadge>
          ) : (
            <StatusBadge tone="warning" icon="alert-triangle">
              {t('moneyMap.entry.unavailable')}
            </StatusBadge>
          )
        ) : null}
      </div>
      {entry.live?.available ? (
        <p className="text-sm text-fg-muted">{liveSummary(entry.live, t, formatLocale)}</p>
      ) : null}
      {facts.length > 0 ? (
        <dl className="grid gap-x-4 gap-y-1 text-sm sm:grid-cols-[max-content_1fr]">
          {facts.map((fact) => (
            <div key={fact.label} className="contents">
              <dt className="text-fg-muted">{fact.label}</dt>
              <dd className="whitespace-pre-wrap text-fg">{fact.value}</dd>
            </div>
          ))}
        </dl>
      ) : null}
      <div className="flex gap-2 pt-1">
        <Button
          variant="secondary"
          size="sm"
          aria-label={t('moneyMap.entry.editNamed', { name: title })}
          onClick={onEdit}
        >
          {t('moneyMap.entry.edit')}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          aria-label={t('moneyMap.entry.removeNamed', { name: title })}
          onClick={onDelete}
        >
          {t('moneyMap.entry.remove')}
        </Button>
      </div>
    </li>
  );
}

function SectionEntries({ data }: { data: MoneyMapSection }) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const toast = useToast();
  const section = data.key as MoneyMapEntrySection;
  const [editing, setEditing] = useState<MoneyMapEntry | null | 'new'>(null);
  const [pulling, setPulling] = useState(false);
  const [deleting, setDeleting] = useState<MoneyMapEntry | null>(null);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  /** The entry being edited as stored now (reloaded after a stale save). */
  const editingNow =
    editing && editing !== 'new'
      ? (data.entries.find((entry) => entry.id === editing.id) ?? editing)
      : null;
  const remove = useMutation({
    mutationFn: (entry: MoneyMapEntry) => moneyMapApi.deleteEntry(entry.id, entry.version),
    onSuccess: () => {
      setDeleting(null);
      setDeleteError(null);
      toast.show({ tone: 'success', title: t('moneyMap.entry.removed') });
    },
    onError: (failure) => {
      // A stale version is reloaded (onSettled) and said in the dialog: never removed unseen.
      setDeleteError(moneyMapErrorMessage(failure, t));
    },
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: moneyMapKeys.all });
    },
  });
  const empty = data.entries.length === 0 && data.automatic.length === 0;
  return (
    <>
      <Card
        title={t('moneyMap.entry.listTitle')}
        actions={
          <div className="flex flex-wrap gap-2">
            {isPullSection(data.key) ? (
              <Button
                size="sm"
                variant="secondary"
                onClick={() => {
                  setPulling(true);
                }}
              >
                {t('moneyMap.pull.action')}
              </Button>
            ) : null}
            <Button
              size="sm"
              onClick={() => {
                setEditing('new');
              }}
            >
              {t('moneyMap.entry.add')}
            </Button>
          </div>
        }
      >
        {!data.relevant ? (
          <p className="mb-3 text-sm text-fg-muted">{t('moneyMap.entry.notRelevant')}</p>
        ) : null}
        {empty ? (
          <EmptyState
            title={t('moneyMap.entry.emptyTitle')}
            description={t('moneyMap.entry.empty')}
          />
        ) : (
          <ul className="divide-y divide-line">
            {data.entries.map((entry) => (
              <EntryRow
                key={entry.id}
                entry={entry}
                onEdit={() => {
                  setEditing(entry);
                }}
                onDelete={() => {
                  setDeleteError(null);
                  setDeleting(entry);
                }}
              />
            ))}
          </ul>
        )}
      </Card>
      {data.automatic.length > 0 ? (
        <Card
          title={t('moneyMap.entry.automaticTitle')}
          description={t('moneyMap.entry.automatic')}
        >
          <ul className="divide-y divide-line">
            {data.automatic.map((record) => (
              <li key={record.id} className="py-3">
                <p className="font-semibold text-fg">{record.name}</p>
                <p className="text-sm text-fg-muted">{liveSummary(record, t, formatLocale)}</p>
              </li>
            ))}
          </ul>
        </Card>
      ) : null}
      {editing ? (
        <EntryDialog
          section={section}
          entry={editingNow}
          onClose={() => {
            setEditing(null);
          }}
        />
      ) : null}
      {pulling && isPullSection(data.key) ? (
        <SourcePicker
          section={data.key}
          onClose={() => {
            setPulling(false);
          }}
        />
      ) : null}
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) setDeleting(null);
        }}
        title={t('moneyMap.entry.removeTitle')}
        description={t('moneyMap.entry.removeBody')}
        confirmLabel={t('moneyMap.entry.remove')}
        pending={remove.isPending}
        error={deleteError}
        onConfirm={() => {
          if (!deleting) return;
          // After a reload, remove the version now shown.
          const current = data.entries.find((entry) => entry.id === deleting.id) ?? deleting;
          remove.mutate(current);
        }}
      />
    </>
  );
}

/** A section editor with "pull from Montra" pickers (spec §8.7). */
export function MoneyMapSectionPage() {
  const { t } = useI18n();
  const { section: raw } = useParams();
  const valid = isSectionKey(raw);
  const key = valid ? raw : 'accounts';
  const title = valid ? t(sectionLabel[key]) : t('moneyMap.notFound');
  useDocumentTitle(title);
  const data = useMoneyMapSection(key, valid);
  let content;
  if (!valid || (data.isError && hasErrorCode(data.error, 'NOT_FOUND'))) {
    content = (
      <EmptyState
        titleAs="h2"
        icon="alert-circle"
        title={t('moneyMap.notFound')}
        description={t('moneyMap.notFoundBody')}
        action={<ButtonLink to={paths.moneyMap}>{t('moneyMap.backHome')}</ButtonLink>}
      />
    );
  } else if (data.isPending) {
    content = <LoadingState label={t('moneyMap.sectionLoading')} />;
  } else if (data.isError && hasErrorCode(data.error, 'FORBIDDEN')) {
    content = <PermissionDenied titleAs="h2" />;
  } else if (data.isError) {
    // No map yet: the start explainer, right here.
    content =
      moneyMapRuleCode(data.error) === 'money_map_not_started' ? (
        <StartCard />
      ) : (
        <ErrorState
          titleAs="h2"
          title={t('moneyMap.sectionError')}
          error={data.error}
          retrying={data.isFetching}
          onRetry={() => {
            void data.refetch();
          }}
        />
      );
  } else if (data.data.key === 'letter') {
    content = <LetterEditor />;
  } else {
    content = (
      <div className="space-y-6">
        <SectionEntries data={data.data} />
      </div>
    );
  }
  return (
    <>
      <PageHeader
        title={title}
        description={valid ? t(sectionHelp[key]) : undefined}
        actions={
          <ButtonLink to={paths.moneyMap} variant="secondary" size="sm">
            {t('moneyMap.backHome')}
          </ButtonLink>
        }
      />
      <Disclaimer />
      {content}
    </>
  );
}
