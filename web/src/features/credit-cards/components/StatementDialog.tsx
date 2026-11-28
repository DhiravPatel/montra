import { type SyntheticEvent, useState } from 'react';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { compareDecimal, decimalToInput } from '@/shared/formatting/decimal';
import { formatLocalDate, formatLocalDateRange, isLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cardsApi } from '../api';
import { parseAmount, parsePoints } from '../formUtils';
import type { CardDetail, CardStatementEdit, CardStatementView } from '../types';
import { useCardAction } from '../useCardAction';

export type StatementDialogMode =
  { kind: 'record'; statementDate?: string } | { kind: 'edit'; statementId: string };

type Field = 'statementDate' | 'amount' | 'minimum' | 'dueDate' | 'points';
type Errors = Partial<Record<Field, string>>;

/** Closed cycles without a recorded statement, newest first (from the card detail). */
function recordable(card: CardDetail): CardStatementView[] {
  return card.statements.filter((item) => !item.recorded);
}

/**
 * Record a statement from the bank's PDF or SMS, or edit a recorded one
 * (a new revision; history is kept). Amounts stay exact decimal strings.
 */
export function StatementDialog({
  card,
  mode,
  onClose,
}: {
  card: CardDetail;
  mode: StatementDialogMode | null;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const title =
    mode?.kind === 'edit' ? t('creditCards.statement.editTitle') : t('creditCards.statement.title');
  return (
    <Dialog
      open={mode !== null}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      title={title}
      description={t('creditCards.statement.description')}
      size="lg"
    >
      {mode ? <StatementForm card={card} mode={mode} onClose={onClose} /> : null}
    </Dialog>
  );
}

function StatementForm({
  card,
  mode,
  onClose,
}: {
  card: CardDetail;
  mode: StatementDialogMode;
  onClose: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const exponent = exponentFor(currencies.data, card.currency);
  const editing =
    mode.kind === 'edit'
      ? card.statements.find((item) => item.statement_id === mode.statementId)
      : undefined;
  const options = recordable(card);
  const initialDate =
    mode.kind === 'record'
      ? (mode.statementDate ??
        (card.last_statement && !card.last_statement.recorded
          ? card.last_statement.statement_date
          : (options[0]?.statement_date ?? '')))
      : (editing?.statement_date ?? '');
  const initialView = card.statements.find((item) => item.statement_date === initialDate);
  const [statementDate, setStatementDate] = useState(initialDate);
  const [amount, setAmount] = useState(
    editing?.statement_amount ? decimalToInput(editing.statement_amount.amount, formatLocale) : '',
  );
  const [minimum, setMinimum] = useState(
    editing?.minimum_due ? decimalToInput(editing.minimum_due.amount, formatLocale) : '',
  );
  const [dueDate, setDueDate] = useState(editing?.due_date ?? initialView?.due_date ?? '');
  const [points, setPoints] = useState(
    editing?.reward_points === undefined ? '' : String(editing.reward_points),
  );
  const [errors, setErrors] = useState<Errors>({});
  const [key] = useState(newIdempotencyKey);

  const record = useCardAction(
    card.id,
    (body: Parameters<typeof cardsApi.recordStatement>[1]) =>
      cardsApi.recordStatement(card.id, body, key),
    'creditCards.statement.recorded',
    onClose,
  );
  const edit = useCardAction(
    card.id,
    (body: CardStatementEdit) => cardsApi.editStatement(card.id, editing?.statement_id ?? '', body),
    'creditCards.statement.edited',
    onClose,
  );
  const action = mode.kind === 'edit' ? edit : record;

  if (mode.kind === 'edit' && !editing) {
    return <FormAlert message={t('creditCards.statement.gone')} />;
  }
  if (mode.kind === 'record' && options.length === 0) {
    return (
      <div className="space-y-4">
        <p className="text-fg">{t('creditCards.statement.nothingToRecord')}</p>
        <div className="flex justify-end">
          <Button variant="secondary" onClick={onClose}>
            {t('common.close')}
          </Button>
        </div>
      </div>
    );
  }

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    const next: Errors = {};
    const parseOptions = { locale: formatLocale, exponent, currency: card.currency, t };
    const parsedAmount = parseAmount(amount, { ...parseOptions, allowZero: true });
    const parsedMinimum = parseAmount(minimum, { ...parseOptions, allowZero: true });
    if (!statementDate) next.statementDate = t('creditCards.statement.dateRequired');
    if (!parsedAmount.ok) next.amount = parsedAmount.error;
    if (!parsedMinimum.ok) next.minimum = parsedMinimum.error;
    if (
      parsedAmount.ok &&
      parsedMinimum.ok &&
      parsedAmount.value !== null &&
      parsedMinimum.value !== null &&
      compareDecimal(parsedMinimum.value, parsedAmount.value) > 0
    ) {
      next.minimum = t('creditCards.errors.card_minimum_above_amount');
    }
    if (!isLocalDate(dueDate)) next.dueDate = t('creditCards.statement.dueRequired');
    else if (statementDate && dueDate <= statementDate) {
      next.dueDate = t('creditCards.errors.card_due_date_invalid');
    }
    const pointsValue = points.trim() === '' ? null : parsePoints(points);
    if (points.trim() !== '' && pointsValue === null) {
      next.points = t('creditCards.statement.pointsInvalid');
    }
    setErrors(next);
    if (Object.keys(next).length > 0 || !parsedAmount.ok || !parsedMinimum.ok) return;
    const amountValue = parsedAmount.value ?? '0';
    const minimumValue = parsedMinimum.value ?? '0';
    if (mode.kind === 'record') {
      record.run({
        statement_date: statementDate,
        statement_amount: amountValue,
        minimum_due: minimumValue,
        due_date: dueDate,
        ...(pointsValue === null ? {} : { reward_points: pointsValue }),
      });
      return;
    }
    if (!editing) return;
    const body: CardStatementEdit = { version: editing.version ?? 1 };
    if (editing.statement_amount?.amount !== amountValue) body.statement_amount = amountValue;
    if (editing.minimum_due?.amount !== minimumValue) body.minimum_due = minimumValue;
    if (editing.due_date !== dueDate) body.due_date = dueDate;
    if (pointsValue === null && editing.reward_points !== undefined) {
      body.clear_reward_points = true;
    } else if (pointsValue !== null && pointsValue !== editing.reward_points) {
      body.reward_points = pointsValue;
    }
    edit.run(body);
  };

  return (
    <form noValidate onSubmit={submit} className="space-y-4">
      <FormAlert message={action.error} />
      {mode.kind === 'record' ? (
        <Select
          label={t('creditCards.statement.date')}
          help={t('creditCards.statement.dateHelp')}
          value={statementDate}
          error={errors.statementDate}
          options={options.map((item) => ({
            value: item.statement_date,
            label: t('creditCards.statement.dateOption', {
              date: formatLocalDate(item.statement_date, formatLocale),
              range: formatLocalDateRange(item.cycle_start, item.statement_date, formatLocale),
            }),
          }))}
          onChange={(event) => {
            const value = event.target.value;
            setStatementDate(value);
            const view = card.statements.find((item) => item.statement_date === value);
            if (view) setDueDate(view.due_date);
          }}
        />
      ) : (
        <p className="text-sm text-fg">
          <span className="text-fg-muted">{t('creditCards.statement.date')}: </span>
          {formatLocalDate(statementDate, formatLocale)}
        </p>
      )}
      <MoneyField
        label={t('creditCards.statement.amount')}
        help={t('creditCards.statement.amountHelp')}
        currency={card.currency}
        value={amount}
        error={errors.amount}
        onChange={(event) => {
          setAmount(event.target.value);
        }}
      />
      <MoneyField
        label={t('creditCards.statement.minimum')}
        help={t('creditCards.statement.minimumHelp')}
        currency={card.currency}
        value={minimum}
        error={errors.minimum}
        onChange={(event) => {
          setMinimum(event.target.value);
        }}
      />
      <TextField
        label={t('creditCards.statement.dueDate')}
        help={t('creditCards.statement.dueDateHelp')}
        type="date"
        value={dueDate}
        error={errors.dueDate}
        aria-required
        onChange={(event) => {
          setDueDate(event.target.value);
        }}
      />
      <TextField
        label={t('creditCards.statement.points')}
        inputMode="numeric"
        optional
        value={points}
        error={errors.points}
        onChange={(event) => {
          setPoints(event.target.value);
        }}
      />
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button type="button" variant="secondary" disabled={action.pending} onClick={onClose}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" loading={action.pending}>
          {mode.kind === 'edit'
            ? t('creditCards.statement.save')
            : t('creditCards.statement.submit')}
        </Button>
      </div>
    </form>
  );
}
