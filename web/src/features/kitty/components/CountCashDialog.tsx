import { useMemo, useState } from 'react';
import { useAnnounce } from '@/shared/accessibility/AnnouncerContext';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { DenominationCounter } from '@/shared/components/DenominationCounter';
import { Dialog } from '@/shared/components/Dialog';
import { Fact, Facts } from '@/shared/components/Facts';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { LoadingState } from '@/shared/components/states';
import {
  type CounterDenomination,
  denominationKey,
  sortDenominations,
} from '@/shared/finance/cashCount';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { readAmount } from '../amount';
import { kittyApi, useKittyDenominations } from '../api';
import { kittyExpenseLink } from '../group';
import { type CountDifference, countDiffers } from '../errors';
import { countReasonLabel, treatmentHelp, treatmentLabel } from '../labels';
import type { CashCountInput, CountReason, KittyDetail, UnexplainedTreatment } from '../types';
import { useKittyAction } from '../useKittyAction';
import { DialogButtons } from './Dialogs';

type CountMode = 'notes' | 'total';

/**
 * Count the kitty's cash (spec §1.6 E): by notes and coins with the shared
 * denomination counter, or as a total (money kept in a bank account). When
 * the count differs from cash on hand the server says by how much and the
 * holder records why; an unexplained difference becomes a discrepancy every
 * member sees.
 */
export function CountCashDialog({
  kitty,
  open,
  onOpenChange,
}: {
  kitty: KittyDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const announce = useAnnounce();
  const idempotency = useIdempotencyKey();
  const [mode, setMode] = useState<CountMode>('notes');
  const [quantities, setQuantities] = useState<Record<string, number>>({});
  const [added, setAdded] = useState<CounterDenomination[]>([]);
  const [total, setTotal] = useState('');
  const [totalError, setTotalError] = useState<string | undefined>(undefined);
  const [difference, setDifference] = useState<CountDifference | null>(null);
  const [reason, setReason] = useState<CountReason>('unexplained');
  const [treatment, setTreatment] = useState<UnexplainedTreatment>(kitty.unexplained_treatment);
  const denominations = useKittyDenominations(kitty.currency, open && mode === 'notes');
  const exponent = denominations.data?.exponent ?? 2;

  const visible = useMemo(() => {
    const fromServer = (denominations.data?.denominations ?? [])
      .filter((d) => !d.hidden)
      .map((d) => ({ kind: d.kind, value: d.value.amount }));
    const keys = new Set(fromServer.map(denominationKey));
    return sortDenominations(
      [...fromServer, ...added.filter((d) => !keys.has(denominationKey(d)))],
      exponent,
    );
  }, [denominations.data, added, exponent]);

  const reset = () => {
    setQuantities({});
    setAdded([]);
    setTotal('');
    setTotalError(undefined);
    setDifference(null);
    setReason('unexplained');
    setTreatment(kitty.unexplained_treatment);
  };

  const action = useKittyAction(
    kitty.id,
    (body: CashCountInput) => kittyApi.countCash(kitty.id, body, idempotency.key),
    (result) => {
      const last = result.cash_counts[0];
      return last?.outcome === 'matches' ? 'kitty.count.doneMatches' : 'kitty.count.doneRecorded';
    },
    {
      onDone: () => {
        idempotency.renew();
        reset();
        onOpenChange(false);
      },
      onError: (error) => {
        const differs = countDiffers(error);
        if (!differs) return false;
        setDifference(differs);
        announce(t('kitty.count.differsAnnounce'));
        return true;
      },
    },
  );

  const body = (): CashCountInput | null => {
    const input: CashCountInput = {};
    if (mode === 'notes') {
      input.lines = visible
        .map((d) => ({
          kind: d.kind,
          value: d.value,
          quantity: quantities[denominationKey(d)] ?? 0,
        }))
        .filter((line) => line.quantity > 0);
      if (input.lines.length === 0) input.counted = '0';
    } else {
      const counted = readAmount(total, kitty.currency, formatLocale, t, { allowZero: true });
      if (!counted.ok) {
        setTotalError(counted.error);
        return null;
      }
      input.counted = counted.value;
    }
    if (difference) {
      input.reason = reason;
      if (reason === 'unexplained') input.treatment = treatment;
    }
    return input;
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          reset();
          action.clearError();
        }
        onOpenChange(next);
      }}
      title={t('kitty.count.title')}
      description={t('kitty.count.body')}
      busy={action.pending}
      size="lg"
    >
      <form
        noValidate
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault();
          const input = body();
          if (input) action.run(input);
        }}
      >
        <FormAlert message={action.error} />
        <p className="text-sm text-fg">
          {t('kitty.count.expected')}{' '}
          <MoneyText money={kitty.cash_on_hand} className="font-semibold" />
        </p>
        <RadioGroup<CountMode>
          legend={t('kitty.count.how')}
          value={mode}
          disabled={difference !== null}
          onChange={setMode}
          options={[
            { value: 'notes', label: t('kitty.count.byNotes') },
            { value: 'total', label: t('kitty.count.byTotal') },
          ]}
        />
        {mode === 'notes' ? (
          denominations.isPending ? (
            <LoadingState label={t('kitty.count.loadingNotes')} />
          ) : denominations.isError ? (
            <Alert tone="warning" title={t('kitty.count.notesError')}>
              {t('kitty.count.notesErrorBody')}
            </Alert>
          ) : (
            <DenominationCounter
              currency={kitty.currency}
              exponent={exponent}
              denominations={visible}
              quantities={quantities}
              label={t('kitty.count.counterLabel')}
              onQuantityChange={(key, quantity) => {
                setDifference(null);
                setQuantities((current) => ({ ...current, [key]: quantity }));
              }}
              onAddDenomination={(d) => {
                setAdded((current) => [...current, d]);
              }}
            />
          )
        ) : (
          <MoneyField
            label={t('kitty.count.total')}
            currency={kitty.currency}
            help={t('kitty.count.totalHelp')}
            value={total}
            error={totalError}
            onChange={(event) => {
              setTotal(event.target.value);
              setTotalError(undefined);
              setDifference(null);
            }}
          />
        )}
        {difference ? (
          <section
            aria-labelledby="count-difference"
            className="space-y-4 rounded-lg border border-warning/40 bg-warning-soft p-4"
          >
            <h3 id="count-difference" className="text-base font-bold tracking-tight text-fg">
              {t('kitty.count.differs')}
            </h3>
            <Facts>
              <Fact label={t('kitty.count.expectedLabel')}>
                <MoneyText money={{ amount: difference.expected, currency: difference.currency }} />
              </Fact>
              <Fact label={t('kitty.count.countedLabel')}>
                <MoneyText money={{ amount: difference.counted, currency: difference.currency }} />
              </Fact>
              <Fact label={t('kitty.count.differenceLabel')}>
                <MoneyText
                  money={{ amount: difference.difference, currency: difference.currency }}
                  emphasis="signed"
                />
              </Fact>
            </Facts>
            <RadioGroup<CountReason>
              legend={t('kitty.count.why')}
              variant="cards"
              value={reason}
              onChange={setReason}
              options={(['missed_expense', 'missed_contribution', 'unexplained'] as const).map(
                (value) => ({ value, label: t(countReasonLabel[value]) }),
              )}
            />
            {reason === 'unexplained' ? (
              <RadioGroup<UnexplainedTreatment>
                legend={t('kitty.count.treatment')}
                variant="cards"
                value={treatment}
                onChange={setTreatment}
                options={(['holder_absorbs', 'split_equally'] as const).map((value) => ({
                  value,
                  label: t(treatmentLabel[value]),
                  description: t(treatmentHelp[value]),
                }))}
              />
            ) : (
              <p className="text-sm text-fg">{t('kitty.count.addMissing')}</p>
            )}
            {reason === 'missed_expense' ? (
              <div className="space-y-1">
                <ButtonLink to={kittyExpenseLink(kitty)} size="sm" variant="secondary">
                  <Icon name="receipt" className="size-4" />
                  {t('kitty.count.addMissedExpense')}
                </ButtonLink>
                <p className="text-sm text-fg-muted">{t('kitty.count.addMissedExpenseHelp')}</p>
              </div>
            ) : null}
            <p className="text-sm text-fg-muted">{t('kitty.count.visibleToAll')}</p>
          </section>
        ) : null}
        <DialogButtons
          pending={action.pending}
          submitLabel={difference ? t('kitty.count.record') : t('kitty.count.submit')}
          onCancel={() => {
            onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}
