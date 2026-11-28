import { useState } from 'react';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { LoadingState } from '@/shared/components/states';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { loansApi } from '../api';
import { emptyEvent, type EventErrors, type EventField, type EventValues } from '../eventForm';
import type { LoanDetail, LoanEventCreate } from '../types';
import { useLoanAction } from '../useLoanAction';
import { ComparisonView } from './Comparison';
import { useEventPreview } from '../useEventPreview';
import { EventFields, PreviewProblem } from './EventFields';
import { canLink } from '../rules';

type Scenario = 'lump' | 'monthly' | 'rate';

function scenarioValues(scenario: Scenario): EventValues {
  switch (scenario) {
    case 'lump':
      return emptyEvent('prepayment');
    case 'monthly':
      return emptyEvent('prepayment', true);
    case 'rate':
      return emptyEvent('rate_change');
  }
}

/**
 * What if (WAVE3 §1.5 D): "pay X extra on a date", "pay X more every
 * month" or a rate change, shown against today's schedule. Nothing is saved
 * unless the person taps Apply, which records it: a prepayment as planned
 * (a monthly one is always planned), a rate change as recorded.
 */
export function WhatIfPanel({ loan }: { loan: LoanDetail }) {
  const { t } = useI18n();
  const [scenario, setScenario] = useState<Scenario>('lump');
  const [values, setValues] = useState<EventValues>(() => scenarioValues('lump'));
  const [errors, setErrors] = useState<EventErrors>({});
  const [key, setKey] = useState(newIdempotencyKey);
  const preview = useEventPreview(loan, values);
  const apply = useLoanAction(
    loan.id,
    (body: LoanEventCreate) => loansApi.recordEvent(loan.id, body, key),
    scenario === 'rate' ? 'loans.event.recorded' : 'loans.event.planDone',
    () => {
      setKey(newIdempotencyKey());
      setValues(scenarioValues(scenario));
    },
  );
  if (!canLink(loan)) return null;

  const set = <K extends EventField>(field: K, value: EventValues[K]) => {
    setValues((current) => ({ ...current, [field]: value }));
    setErrors((current) => (current[field] ? { ...current, [field]: undefined } : current));
  };

  return (
    <Card title={t('loans.whatIf.title')} description={t('loans.whatIf.description')}>
      <div className="space-y-5">
        <RadioGroup<Scenario>
          legend={t('loans.whatIf.scenario')}
          value={scenario}
          onChange={(next) => {
            setScenario(next);
            setValues(scenarioValues(next));
            setErrors({});
            setKey(newIdempotencyKey());
            apply.clearError();
          }}
          variant="cards"
          options={[
            {
              value: 'lump',
              label: t('loans.whatIf.lump'),
              description: t('loans.whatIf.lumpHelp'),
            },
            {
              value: 'monthly',
              label: t('loans.whatIf.monthly'),
              description: t('loans.whatIf.monthlyHelp'),
            },
            {
              value: 'rate',
              label: t('loans.whatIf.rate'),
              description: t('loans.whatIf.rateHelp'),
            },
          ]}
        />
        <EventFields values={values} errors={errors} currency={loan.currency} onChange={set} />
        <section
          aria-label={t('loans.whatIf.result')}
          aria-busy={preview.whatIf.isFetching}
          aria-live="polite"
          className="space-y-3"
        >
          {preview.waiting ? (
            <p className="text-sm text-fg-muted">{t('loans.whatIf.waiting')}</p>
          ) : preview.whatIf.isError ? (
            <PreviewProblem
              error={preview.whatIf.error}
              values={values}
              onMode={(mode) => {
                set('mode', mode);
              }}
            />
          ) : preview.whatIf.data ? (
            <ComparisonView comparison={preview.whatIf.data} />
          ) : (
            <LoadingState label={t('loans.whatIf.loading')} />
          )}
        </section>
        <p className="text-sm text-fg-muted">{t('loans.whatIf.notSaved')}</p>
        <FormAlert message={apply.error} />
        <div className="flex justify-end">
          <Button
            disabled={!preview.current}
            loading={apply.pending}
            onClick={() => {
              const { event, errors: found } = preview.parsed;
              setErrors(found);
              if (!event || !preview.current) return;
              apply.run({
                ...event,
                version: loan.version,
                ...(scenario === 'lump' ? { planned: true } : {}),
              });
            }}
          >
            {scenario === 'rate' ? t('loans.whatIf.applyRate') : t('loans.whatIf.apply')}
          </Button>
        </div>
      </div>
    </Card>
  );
}
