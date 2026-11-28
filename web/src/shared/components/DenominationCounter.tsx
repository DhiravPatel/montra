import { useId, useState, type SyntheticEvent } from 'react';
import { haptic } from '@/shared/utils/haptics';
import { useAnnounce } from '@/shared/accessibility/AnnouncerContext';
import {
  clampQuantity,
  type CounterDenomination,
  type DenominationKind,
  countTotal,
  denominationKey,
  lineSubtotal,
  MAX_QUANTITY,
  minorToDecimalString,
} from '@/shared/finance/cashCount';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { Button } from './Button';
import { Icon } from './Icon';
import { MoneyField } from './MoneyField';
import { Select } from './Select';

interface DenominationCounterProps {
  currency: string;
  /** Minor-unit digits of the currency. */
  exponent: number;
  /** The denominations to show, in order (notes first, largest first). */
  denominations: readonly CounterDenomination[];
  /** Pieces counted, by denominationKey(). Missing keys count as 0. */
  quantities: Readonly<Record<string, number>>;
  onQuantityChange: (key: string, quantity: number) => void;
  /** Adds a denomination the person holds (free-form: old notes, unknown currencies). */
  onAddDenomination?: (denomination: CounterDenomination) => void;
  /** Accessible name of the counter (e.g. "Count Wallet"). */
  label: string;
}

/**
 * Counts notes and coins: a big − / number / + row per denomination with its
 * subtotal, and the live total on top. Every amount is exact (BigInt minor
 * units). Reusable wherever physical cash is counted.
 */
export function DenominationCounter({
  currency,
  exponent,
  denominations,
  quantities,
  onQuantityChange,
  onAddDenomination,
  label,
}: DenominationCounterProps) {
  const { t } = useI18n();
  const formatMoney = useFormatMoney();
  const headingId = useId();
  const lines = denominations.map((d) => ({ ...d, quantity: quantities[denominationKey(d)] ?? 0 }));
  const total = countTotal(lines, exponent);
  const money = (minor: bigint) => ({ amount: minorToDecimalString(minor, exponent), currency });

  return (
    <section aria-labelledby={headingId} className="space-y-4">
      <h2 id={headingId} className="sr-only">
        {label}
      </h2>
      <div
        className="sticky top-0 z-10 rounded-lg border border-line bg-surface-muted p-4 shadow-card"
        aria-live="polite"
        aria-atomic="true"
      >
        <p className="text-sm text-fg-muted">{t('cashCounter.total')}</p>
        <p className="text-3xl font-extrabold tracking-tight text-fg" data-testid="count-total">
          {formatMoney(money(total))}
        </p>
      </div>
      {denominations.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('cashCounter.empty')}</p>
      ) : (
        <ul className="divide-y divide-line rounded-lg bg-surface-muted">
          {lines.map((line) => (
            <CounterRow
              key={denominationKey(line)}
              line={line}
              valueText={formatMoney({ amount: line.value, currency })}
              subtotalText={formatMoney(money(lineSubtotal(line, exponent)))}
              onChange={(q) => {
                onQuantityChange(denominationKey(line), q);
              }}
            />
          ))}
        </ul>
      )}
      {onAddDenomination ? (
        <AddDenomination
          currency={currency}
          exponent={exponent}
          onAdd={onAddDenomination}
          existing={denominations}
        />
      ) : null}
    </section>
  );
}

function CounterRow({
  line,
  valueText,
  subtotalText,
  onChange,
}: {
  line: CounterDenomination & { quantity: number };
  valueText: string;
  subtotalText: string;
  onChange: (quantity: number) => void;
}) {
  const { t } = useI18n();
  const inputId = useId();
  const name =
    line.kind === 'note'
      ? t('cashCounter.noteName', { value: valueText })
      : t('cashCounter.coinName', { value: valueText });
  const step = (delta: number) => {
    onChange(clampQuantity(line.quantity + delta));
    haptic(10);
  };
  return (
    <li className="flex flex-wrap items-center gap-3 px-4 py-3">
      <label htmlFor={inputId} className="min-w-28 flex-1 font-medium text-fg">
        <span className="block">{valueText}</span>
        <span className="text-xs text-fg-muted">
          {line.kind === 'note' ? t('cashCounter.note') : t('cashCounter.coin')}
        </span>
      </label>
      <div className="flex max-w-full min-w-0 items-center gap-1">
        <button
          type="button"
          className="inline-flex size-12 items-center justify-center rounded-md border border-line-strong bg-surface text-fg hover:bg-surface-muted disabled:opacity-50"
          aria-label={t('cashCounter.less', { name })}
          disabled={line.quantity <= 0}
          onClick={() => {
            step(-1);
          }}
        >
          <Icon name="minus" className="size-5" />
        </button>
        <input
          id={inputId}
          type="text"
          inputMode="numeric"
          pattern="[0-9]*"
          autoComplete="off"
          aria-label={t('cashCounter.quantity', { name })}
          className="h-12 w-20 min-w-0 shrink rounded-md border border-line-strong bg-surface px-2 text-center text-lg tabular-nums text-fg"
          value={String(line.quantity)}
          onFocus={(event) => {
            event.currentTarget.select();
          }}
          onChange={(event) => {
            const digits = event.target.value.replace(/\D/g, '');
            onChange(digits === '' ? 0 : clampQuantity(Number(digits)));
          }}
        />
        <button
          type="button"
          className="inline-flex size-12 items-center justify-center rounded-md border border-line-strong bg-surface text-fg hover:bg-surface-muted disabled:opacity-50"
          aria-label={t('cashCounter.more', { name })}
          disabled={line.quantity >= MAX_QUANTITY}
          onClick={() => {
            step(1);
          }}
        >
          <Icon name="plus" className="size-5" />
        </button>
      </div>
      <p className="ms-auto min-w-24 text-end tabular-nums text-fg">
        <span className="sr-only">{t('cashCounter.subtotal')} </span>
        {subtotalText}
      </p>
    </li>
  );
}

function AddDenomination({
  currency,
  exponent,
  existing,
  onAdd,
}: {
  currency: string;
  exponent: number;
  existing: readonly CounterDenomination[];
  onAdd: (denomination: CounterDenomination) => void;
}) {
  const { t, formatLocale } = useI18n();
  const announce = useAnnounce();
  const [kind, setKind] = useState<DenominationKind>('note');
  const [value, setValue] = useState('');
  const [error, setError] = useState<string | undefined>();
  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    event.stopPropagation();
    const parsed = normalizeDecimalInput(value, formatLocale, { exponent });
    if (!parsed.ok) {
      setError(
        parsed.issue === 'precision'
          ? t('validation.amountPrecision', { currency, count: exponent })
          : t('cashCounter.addInvalid'),
      );
      return;
    }
    if (
      existing.some((d) => denominationKey(d) === denominationKey({ kind, value: parsed.value }))
    ) {
      setError(t('cashCounter.addDuplicate'));
      return;
    }
    setError(undefined);
    setValue('');
    onAdd({ kind, value: parsed.value });
    announce(t('cashCounter.added'));
  };
  return (
    <form
      onSubmit={submit}
      noValidate
      className="grid gap-3 rounded-lg border border-dashed border-line-strong p-3 sm:grid-cols-[10rem_1fr_auto] sm:items-end"
    >
      <Select
        label={t('cashCounter.addKind')}
        value={kind}
        onChange={(event) => {
          setKind(event.target.value === 'coin' ? 'coin' : 'note');
        }}
        options={[
          { value: 'note', label: t('cashCounter.note') },
          { value: 'coin', label: t('cashCounter.coin') },
        ]}
      />
      <MoneyField
        label={t('cashCounter.addValue')}
        currency={currency}
        value={value}
        error={error}
        onChange={(event) => {
          setValue(event.target.value);
        }}
      />
      <Button type="submit" variant="secondary" className={cx('min-h-12')}>
        <Icon name="plus" className="size-4" />
        {t('cashCounter.add')}
      </Button>
    </form>
  );
}
