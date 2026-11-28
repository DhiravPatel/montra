import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { moneyMapApi, useMoneyMapSources } from '../api';
import { moneyMapErrorMessage } from '../errors';
import { liveSummary } from '../format';
import { moneyMapKeys } from '../keys';
import type { MoneyMapPullSection, MoneyMapSourceType } from '../types';

/**
 * "Include these records?": the section's Montra records with checkboxes.
 * Included records stay live (a renamed account updates the map) until
 * release, when the snapshot copies them.
 */
export function SourcePicker({
  section,
  onClose,
}: {
  section: MoneyMapPullSection;
  onClose: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const toast = useToast();
  const sources = useMoneyMapSources(section, true);
  const [chosen, setChosen] = useState<Set<string>>(() => new Set());
  const [error, setError] = useState<string | null>(null);
  /**
   * One idempotency key per record for as long as the picker is open: after
   * a failure part-way, trying again replays the records already added
   * instead of adding them twice.
   */
  const keys = useRef(new Map<string, string>());
  const keyFor = (id: string) => {
    let key = keys.current.get(id);
    if (!key) {
      key = newIdempotencyKey();
      keys.current.set(id, key);
    }
    return key;
  };
  const add = useMutation({
    mutationFn: async (picked: { kind: MoneyMapSourceType; id: string }[]) => {
      for (const record of picked) {
        await moneyMapApi.createEntry(
          { section, source_type: record.kind, source_id: record.id, fields: {} },
          keyFor(`${record.kind}:${record.id}`),
        );
      }
      return picked.length;
    },
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: moneyMapKeys.all });
    },
    onSuccess: (count) => {
      toast.show({ tone: 'success', title: t('moneyMap.pull.included', { count }) });
      onClose();
    },
    onError: (failure) => {
      setError(moneyMapErrorMessage(failure, t));
    },
  });
  const available = (sources.data ?? []).filter((option) => !option.entry_id);
  const included = (sources.data ?? []).filter((option) => option.entry_id);
  let content;
  if (sources.isPending) content = <LoadingState label={t('moneyMap.pull.loading')} />;
  else if (sources.isError) {
    content = (
      <ErrorState
        title={t('moneyMap.pull.error')}
        error={sources.error}
        retrying={sources.isFetching}
        onRetry={() => {
          void sources.refetch();
        }}
      />
    );
  } else if (available.length === 0) {
    content = <p className="text-sm text-fg-muted">{t('moneyMap.pull.empty')}</p>;
  } else {
    content = (
      <fieldset className="space-y-2" disabled={add.isPending}>
        <legend className="text-sm font-medium text-fg">
          {t('moneyMap.pull.legend', { count: available.length })}
        </legend>
        {available.map(({ record }) => (
          <Checkbox
            key={`${record.kind}:${record.id}`}
            label={record.name}
            description={liveSummary(record, t, formatLocale)}
            checked={chosen.has(`${record.kind}:${record.id}`)}
            onChange={(event) => {
              setChosen((current) => {
                const next = new Set(current);
                const id = `${record.kind}:${record.id}`;
                if (event.target.checked) next.add(id);
                else next.delete(id);
                return next;
              });
            }}
          />
        ))}
      </fieldset>
    );
  }
  const alreadyIn =
    included.length > 0 ? (
      <section aria-labelledby="mm-pull-included" className="space-y-1">
        <h3 id="mm-pull-included" className="text-sm font-medium text-fg">
          {t('moneyMap.pull.alreadyTitle')}
        </h3>
        <ul className="space-y-1 text-sm">
          {included.map(({ record }) => (
            <li key={`${record.kind}:${record.id}`}>
              <span className="text-fg">{record.name}</span>{' '}
              <span className="text-fg-muted">{liveSummary(record, t, formatLocale)}</span>
            </li>
          ))}
        </ul>
      </section>
    ) : null;
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={t('moneyMap.pull.title')}
      description={t('moneyMap.pull.description')}
      busy={add.isPending}
      size="lg"
    >
      <div className="space-y-4">
        <FormAlert message={error} />
        {content}
        {alreadyIn}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button
            loading={add.isPending}
            disabled={chosen.size === 0}
            onClick={() => {
              const picked = [...chosen].map((value) => {
                const [kind, id] = value.split(':') as [MoneyMapSourceType, string];
                return { kind, id };
              });
              add.mutate(picked);
            }}
          >
            {t('moneyMap.pull.include', { count: chosen.size })}
          </Button>
        </div>
      </div>
    </Dialog>
  );
}
