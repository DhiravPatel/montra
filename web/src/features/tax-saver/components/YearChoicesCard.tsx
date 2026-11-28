import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { taxApi } from '../api';
import type { TaxYearOverview } from '../types';
import { useYearAction } from '../useTaxAction';
import { LockedBadge } from './States';

/** Senior-citizen choices for the year (they pick the senior limits). */
function SeniorChoices({ overview }: { overview: TaxYearOverview }) {
  const { t } = useI18n();
  const year = overview.limits.start_year;
  const [self, setSelf] = useState(overview.self_senior);
  const [parents, setParents] = useState(overview.parents_senior);
  const save = useYearAction(
    () =>
      taxApi.updateYear(year, {
        version: overview.version,
        self_senior: self,
        parents_senior: parents,
      }),
    'taxSaver.senior.saved',
  );
  const changed = self !== overview.self_senior || parents !== overview.parents_senior;
  return (
    <form
      className="space-y-3"
      onSubmit={(event) => {
        event.preventDefault();
        if (!save.pending) save.run(undefined);
      }}
    >
      <fieldset className="space-y-3" disabled={overview.locked}>
        <legend className="text-sm font-semibold text-fg">{t('taxSaver.senior.legend')}</legend>
        <Checkbox
          label={t('taxSaver.senior.self')}
          description={t('taxSaver.senior.selfHelp')}
          checked={self}
          onChange={(event) => {
            setSelf(event.target.checked);
          }}
        />
        <Checkbox
          label={t('taxSaver.senior.parents')}
          description={t('taxSaver.senior.parentsHelp')}
          checked={parents}
          onChange={(event) => {
            setParents(event.target.checked);
          }}
        />
      </fieldset>
      <FormAlert message={save.error} />
      {!overview.locked ? (
        <Button
          type="submit"
          size="sm"
          variant="secondary"
          loading={save.pending}
          disabled={!changed}
        >
          {t('taxSaver.senior.save')}
        </Button>
      ) : null}
    </form>
  );
}

/**
 * The year's choices: senior-citizen limits and the lock. Locking takes a
 * snapshot of the pulled amounts and stops entry changes (proofs can still
 * be attached); unlocking drops the snapshot and is confirmed first.
 */
export function YearChoicesCard({ overview }: { overview: TaxYearOverview }) {
  const { t, formatLocale } = useI18n();
  const year = overview.limits.start_year;
  const [confirming, setConfirming] = useState(false);
  const lock = useYearAction(() => taxApi.lock(year, overview.version), 'taxSaver.lock.locked');
  const unlock = useYearAction(
    () => taxApi.unlock(year, overview.version),
    'taxSaver.lock.unlocked',
    () => {
      setConfirming(false);
    },
  );
  const lockedAt = parseTimestamp(overview.locked_at);
  return (
    <Card title={t('taxSaver.year.choicesTitle')}>
      <div className="space-y-6">
        <SeniorChoices key={`${overview.version}`} overview={overview} />
        <section aria-labelledby="tax-lock-heading" className="space-y-3">
          <h3 id="tax-lock-heading" className="text-sm font-semibold text-fg">
            {t('taxSaver.lock.heading')}
          </h3>
          {overview.locked ? (
            <>
              <p className="flex flex-wrap items-center gap-2 text-sm text-fg">
                <LockedBadge />
                {lockedAt
                  ? t('taxSaver.lock.lockedOn', { date: formatDateTime(lockedAt, formatLocale) })
                  : null}
              </p>
              <p className="text-sm text-fg-muted">{t('taxSaver.lock.lockedHelp')}</p>
              <Button
                size="sm"
                variant="secondary"
                onClick={() => {
                  unlock.clearError();
                  setConfirming(true);
                }}
              >
                <Icon name="undo" className="size-4" />
                {t('taxSaver.lock.unlock')}
              </Button>
            </>
          ) : (
            <>
              <p className="text-sm text-fg-muted">{t('taxSaver.lock.help')}</p>
              <FormAlert message={lock.error} />
              <Button
                size="sm"
                variant="secondary"
                loading={lock.pending}
                onClick={() => {
                  lock.run(undefined);
                }}
              >
                <Icon name="lock" className="size-4" />
                {t('taxSaver.lock.lock')}
              </Button>
            </>
          )}
        </section>
      </div>
      <ConfirmDialog
        open={confirming}
        onOpenChange={(open) => {
          if (!unlock.pending) setConfirming(open);
        }}
        title={t('taxSaver.lock.confirmTitle', { fy: overview.limits.fy })}
        description={t('taxSaver.lock.confirmBody')}
        confirmLabel={t('taxSaver.lock.confirm')}
        tone="danger"
        pending={unlock.pending}
        error={unlock.error}
        onConfirm={() => {
          unlock.run(undefined);
        }}
      />
    </Card>
  );
}
