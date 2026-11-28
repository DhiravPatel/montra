import { type SyntheticEvent, useState } from 'react';
import { useParams } from 'react-router';
import { Button } from '@/shared/components/Button';
import { Card as Section } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyField } from '@/shared/components/MoneyField';
import { PageHeader } from '@/shared/components/PageHeader';
import { TextField } from '@/shared/components/TextField';
import { TextLink } from '@/shared/components/TextLink';
import { cardPath } from '@/shared/config/paths';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalToInput } from '@/shared/formatting/decimal';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cardsApi, useCard } from '../api';
import { QueryState } from '../components/States';
import { parseAmount, parseDay, parsePercent } from '../formUtils';
import type { CardDetail, CardSettingsInput } from '../types';
import { useCardAction } from '../useCardAction';

type Field = 'limit' | 'statementDay' | 'dueDay' | 'last4' | 'apr' | 'minPercent' | 'minFloor';

interface Values {
  limit: string;
  statementDay: string;
  dueDay: string;
  last4: string;
  apr: string;
  minPercent: string;
  minFloor: string;
  remindDue: boolean;
  remindStatement: boolean;
  remindOverdue: boolean;
}

function initialValues(card: CardDetail, locale: string): Values {
  return {
    limit: card.credit_limit ? decimalToInput(card.credit_limit.amount, locale) : '',
    statementDay: card.statement_day === undefined ? '' : String(card.statement_day),
    dueDay: card.payment_due_day === undefined ? '' : String(card.payment_due_day),
    last4: card.last4 ?? '',
    apr: card.apr ? decimalToInput(card.apr, locale) : '',
    minPercent: card.min_due_percent ? decimalToInput(card.min_due_percent, locale) : '',
    minFloor: card.min_due_floor ? decimalToInput(card.min_due_floor.amount, locale) : '',
    remindDue: card.reminders.due,
    remindStatement: card.reminders.statement,
    remindOverdue: card.reminders.overdue,
  };
}

/** The settings form. Remounted on every new version, so it always starts from the saved card. */
function SettingsForm({
  card,
  save,
}: {
  card: CardDetail;
  save: ReturnType<typeof useCardAction<CardSettingsInput>>;
}) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const currencies = useCurrencies();
  const exponent = exponentFor(currencies.data, card.currency);
  const [initial] = useState(() => initialValues(card, formatLocale));
  const [values, setValues] = useState(initial);
  const [errors, setErrors] = useState<Partial<Record<Field, string>>>({});
  const set = <K extends keyof Values>(key: K, value: Values[K]) => {
    setValues((current) => ({ ...current, [key]: value }));
  };
  const changed = (key: keyof Values) => values[key] !== initial[key];

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    const next: Partial<Record<Field, string>> = {};
    const body: CardSettingsInput = { version: card.version };
    const money = { locale: formatLocale, exponent, currency: card.currency, t, optional: true };
    if (changed('limit')) {
      const parsed = parseAmount(values.limit, money);
      if (!parsed.ok) next.limit = parsed.error;
      else body.credit_limit = parsed.value ?? '';
    }
    if (changed('statementDay')) {
      const day = parseDay(values.statementDay);
      if (day === null) next.statementDay = t('creditCards.settings.dayInvalid');
      else body.statement_day = day;
    }
    if (changed('dueDay')) {
      const day = parseDay(values.dueDay);
      if (day === null) next.dueDay = t('creditCards.settings.dayInvalid');
      else body.payment_due_day = day;
    }
    if (changed('last4')) {
      const text = values.last4.trim();
      if (text !== '' && !/^\d{4}$/.test(text)) next.last4 = t('creditCards.settings.last4Invalid');
      else body.last4 = text;
    }
    if (changed('apr')) {
      if (values.apr.trim() === '') body.apr = '';
      else {
        const apr = parsePercent(values.apr, 4, formatLocale);
        if (apr === null) next.apr = t('creditCards.settings.percentInvalid');
        else body.apr = apr;
      }
    }
    if (changed('minPercent') || changed('minFloor')) {
      const pctText = values.minPercent.trim();
      const floorText = values.minFloor.trim();
      if (pctText === '' && floorText === '') {
        body.min_due_percent = '';
        body.min_due_floor = '';
      } else if (pctText === '' || floorText === '') {
        const message = t('creditCards.errors.card_min_due_rule_incomplete');
        if (pctText === '') next.minPercent = message;
        else next.minFloor = message;
      } else {
        const pct = parsePercent(pctText, 2, formatLocale);
        const floor = parseAmount(floorText, { ...money, allowZero: true, optional: false });
        if (pct === null) next.minPercent = t('creditCards.settings.percentInvalid');
        if (!floor.ok) next.minFloor = floor.error;
        if (pct !== null && floor.ok && floor.value !== null) {
          body.min_due_percent = pct;
          body.min_due_floor = floor.value;
        }
      }
    }
    if (changed('remindDue')) body.remind_due = values.remindDue;
    if (changed('remindStatement')) body.remind_statement = values.remindStatement;
    if (changed('remindOverdue')) body.remind_overdue = values.remindOverdue;
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    save.run(body);
  };

  return (
    <form noValidate onSubmit={submit} className="space-y-6">
      <FormAlert message={save.error} />
      <Section title={t('creditCards.settings.cardTitle')}>
        <div className="space-y-4">
          <MoneyField
            label={t('creditCards.settings.limit')}
            help={t('creditCards.settings.limitHelp')}
            currency={card.currency}
            optional
            value={values.limit}
            error={errors.limit}
            onChange={(event) => {
              set('limit', event.target.value);
            }}
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <TextField
              label={t('creditCards.settings.statementDay')}
              help={t('creditCards.settings.statementDayHelp')}
              inputMode="numeric"
              value={values.statementDay}
              error={errors.statementDay}
              onChange={(event) => {
                set('statementDay', event.target.value);
              }}
            />
            <TextField
              label={t('creditCards.settings.dueDay')}
              help={t('creditCards.settings.dueDayHelp')}
              inputMode="numeric"
              value={values.dueDay}
              error={errors.dueDay}
              onChange={(event) => {
                set('dueDay', event.target.value);
              }}
            />
          </div>
          <TextField
            label={t('creditCards.settings.last4')}
            help={t('creditCards.settings.last4Help')}
            inputMode="numeric"
            autoComplete="off"
            maxLength={4}
            optional
            value={values.last4}
            error={errors.last4}
            onChange={(event) => {
              set('last4', event.target.value);
            }}
          />
        </div>
      </Section>
      <Section
        title={t('creditCards.settings.plannerTitle')}
        description={t('creditCards.settings.plannerHelp')}
      >
        <div className="space-y-4">
          <TextField
            label={t('creditCards.settings.apr')}
            help={t('creditCards.settings.aprHelp')}
            inputMode="decimal"
            optional
            value={values.apr}
            error={errors.apr}
            onChange={(event) => {
              set('apr', event.target.value);
            }}
          />
          <fieldset className="space-y-3">
            <legend className="text-sm font-semibold text-fg">
              {t('creditCards.settings.minRule')}
            </legend>
            <p className="text-sm text-fg-muted">
              {card.min_due_percent && card.min_due_floor
                ? t('creditCards.settings.minRuleNow', {
                    percent: card.min_due_percent,
                    floor: formatMoney(card.min_due_floor),
                  })
                : t('creditCards.settings.minRuleNone')}
            </p>
            <div className="grid gap-4 sm:grid-cols-2">
              <TextField
                label={t('creditCards.settings.minPercent')}
                inputMode="decimal"
                optional
                value={values.minPercent}
                error={errors.minPercent}
                onChange={(event) => {
                  set('minPercent', event.target.value);
                }}
              />
              <MoneyField
                label={t('creditCards.settings.minFloor')}
                currency={card.currency}
                optional
                value={values.minFloor}
                error={errors.minFloor}
                onChange={(event) => {
                  set('minFloor', event.target.value);
                }}
              />
            </div>
            <p className="text-sm text-fg-muted">{t('creditCards.settings.minRuleHelp')}</p>
          </fieldset>
        </div>
      </Section>
      <Section title={t('creditCards.settings.remindersTitle')}>
        <fieldset className="space-y-3">
          <legend className="sr-only">{t('creditCards.settings.remindersTitle')}</legend>
          <Checkbox
            label={t('creditCards.settings.remindDue')}
            checked={values.remindDue}
            onChange={(event) => {
              set('remindDue', event.target.checked);
            }}
          />
          <Checkbox
            label={t('creditCards.settings.remindStatement')}
            checked={values.remindStatement}
            onChange={(event) => {
              set('remindStatement', event.target.checked);
            }}
          />
          <Checkbox
            label={t('creditCards.settings.remindOverdue')}
            checked={values.remindOverdue}
            onChange={(event) => {
              set('remindOverdue', event.target.checked);
            }}
          />
          <p className="text-sm text-fg-muted">{t('creditCards.settings.remindersHelp')}</p>
        </fieldset>
      </Section>
      <div className="flex justify-end">
        <Button type="submit" loading={save.pending}>
          {t('creditCards.settings.save')}
        </Button>
      </div>
    </form>
  );
}

function ArchiveSection({ card }: { card: CardDetail }) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const archived = card.archived;
  const action = useCardAction(
    card.id,
    () =>
      archived
        ? cardsApi.unarchive(card.id, card.version)
        : cardsApi.archive(card.id, card.version),
    archived ? 'creditCards.restored' : 'creditCards.archived.done',
    () => {
      setOpen(false);
    },
  );
  return (
    <Section
      title={
        archived ? t('creditCards.archived.restoreTitle') : t('creditCards.archived.archiveTitle')
      }
      description={
        archived ? t('creditCards.archived.restoreBody') : t('creditCards.archived.archiveBody')
      }
    >
      <Button
        variant="secondary"
        onClick={() => {
          setOpen(true);
        }}
      >
        <Icon name={archived ? 'archive-restore' : 'archive'} className="size-4" />
        {archived ? t('creditCards.restore') : t('creditCards.archived.archive')}
      </Button>
      <ConfirmDialog
        open={open}
        onOpenChange={(next) => {
          if (!next) {
            setOpen(false);
            action.clearError();
          }
        }}
        tone="primary"
        title={
          archived ? t('creditCards.archived.restoreTitle') : t('creditCards.archived.archiveTitle')
        }
        description={
          archived ? t('creditCards.archived.restoreBody') : t('creditCards.archived.archiveBody')
        }
        confirmLabel={archived ? t('creditCards.restore') : t('creditCards.archived.archive')}
        pending={action.pending}
        error={action.error}
        onConfirm={() => {
          action.run(undefined);
        }}
      />
    </Section>
  );
}

/**
 * Card settings: limit, cycle days and last 4 digits (saved on the
 * account), the APR and minimum-due rule (for the debt-free planner only),
 * reminders, and archiving. Sends only what changed, with the version shown.
 */
export function CardSettingsPage() {
  const { t } = useI18n();
  const { cardId = '' } = useParams();
  const card = useCard(cardId);
  const save = useCardAction(
    cardId,
    (body: CardSettingsInput) => cardsApi.update(cardId, body),
    'creditCards.settings.saved',
  );
  useDocumentTitle(t('creditCards.settings.title'));
  const back = (
    <p className="mb-2">
      <TextLink to={cardPath(cardId)}>{t('creditCards.settings.back')}</TextLink>
    </p>
  );
  if (card.isPending || card.isError) {
    return (
      <>
        {back}
        <PageHeader title={t('creditCards.settings.title')} />
        <QueryState
          isPending={card.isPending}
          error={card.error}
          retrying={card.isFetching}
          onRetry={() => {
            void card.refetch();
          }}
          loadingLabel={t('creditCards.detail.loading')}
          errorTitle={t('creditCards.detail.error')}
          notFound
        />
      </>
    );
  }
  const data = card.data;
  return (
    <>
      {back}
      <PageHeader
        title={t('creditCards.settings.title')}
        description={t('creditCards.settings.description', { name: data.name })}
      />
      <div className="space-y-6">
        {data.archived ? (
          <FormAlert tone="info" message={t('creditCards.archived.notice')} />
        ) : (
          <SettingsForm key={data.version} card={data} save={save} />
        )}
        <ArchiveSection card={data} />
      </div>
    </>
  );
}
