import { useState } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { TextField } from '@/shared/components/TextField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { normalizeRateInput, type RateIssue } from '@/features/fx/rate';
import type { SplitwiseBatch } from '../types';

const issueText: Readonly<Record<RateIssue, MessageKey>> = {
  empty: 'splitwise.rates.issue.empty',
  format: 'splitwise.rates.issue.format',
  precision: 'splitwise.rates.issue.precision',
  zero: 'splitwise.rates.issue.zero',
  ambiguous: 'splitwise.rates.issue.ambiguous',
};

/**
 * Step 3 (only when the file has rows in other currencies): one rate per
 * currency, in group-currency units per unit. It is disclosed that the
 * rate is kept and shown on every converted record.
 */
export function RatesStep({
  batch,
  saving,
  error,
  onBack,
  onSave,
}: {
  batch: SplitwiseBatch;
  saving: boolean;
  error: string | null;
  onBack: () => void;
  onSave: (changes: Record<string, string>) => void;
}) {
  const { t, formatLocale } = useI18n();
  const group = batch.preview.group_currency;
  const [values, setValues] = useState<Record<string, string>>(() =>
    Object.fromEntries(batch.rates.map((rate) => [rate.currency, rate.rate ?? ''])),
  );
  const [issues, setIssues] = useState<Record<string, MessageKey>>({});

  return (
    <Card title={t('splitwise.rates.title')} description={t('splitwise.rates.description')}>
      <form
        noValidate
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault();
          if (saving) return;
          const nextIssues: Record<string, MessageKey> = {};
          const changes: Record<string, string> = {};
          for (const rate of batch.rates) {
            const result = normalizeRateInput(values[rate.currency] ?? '', formatLocale);
            if (!result.ok) {
              nextIssues[rate.currency] = issueText[result.issue];
              continue;
            }
            if (result.value !== (rate.rate ?? '')) changes[rate.currency] = result.value;
          }
          setIssues(nextIssues);
          if (Object.keys(nextIssues).length > 0) return;
          onSave(changes);
        }}
      >
        <FormAlert message={error} />
        <Alert tone="info" title={t('splitwise.rates.disclosureTitle')}>
          {t('splitwise.rates.disclosure', { currency: group })}
        </Alert>
        {batch.rates.map((rate) => {
          const issue = issues[rate.currency];
          return (
            <TextField
              key={rate.currency}
              label={t('splitwise.rates.label', { from: rate.currency, to: group })}
              help={t('splitwise.rates.help', { from: rate.currency, to: group })}
              inputMode="decimal"
              autoComplete="off"
              value={values[rate.currency] ?? ''}
              disabled={saving}
              error={issue ? t(issue) : undefined}
              onChange={(event) => {
                const value = event.target.value;
                setValues((current) => ({ ...current, [rate.currency]: value }));
              }}
            />
          );
        })}
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-between">
          <Button variant="secondary" onClick={onBack} disabled={saving}>
            <Icon name="arrow-left" className="size-4" />
            {t('common.back')}
          </Button>
          <Button type="submit" loading={saving}>
            {t('splitwise.rates.save')}
            <Icon name="arrow-right" className="size-4" />
          </Button>
        </div>
      </form>
    </Card>
  );
}
