import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type SyntheticEvent, useState } from 'react';
import { useNavigate } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { cardPath, paths } from '@/shared/config/paths';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterCardWrite, cardsApi } from '../api';
import { cardErrorMessage } from '../errors';
import { parseAmount, parseDay } from '../formUtils';
import type { CardAccountOption, CardManageInput } from '../types';

/**
 * "Manage a card": pick one of your credit-card accounts. The statement
 * day and due day are asked for only when the account has none; the
 * credit limit and last 4 digits are optional.
 */
export function ManageCardDialog({
  options,
  open,
  onClose,
}: {
  options: readonly CardAccountOption[];
  open: boolean;
  onClose: () => void;
}) {
  const { t } = useI18n();
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      title={t('creditCards.manage.title')}
      description={t('creditCards.manage.description')}
      size="lg"
    >
      {open ? <ManageForm options={options} onClose={onClose} /> : null}
    </Dialog>
  );
}

type Field = 'statementDay' | 'dueDay' | 'limit' | 'last4';

function ManageForm({
  options,
  onClose,
}: {
  options: readonly CardAccountOption[];
  onClose: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const navigate = useNavigate();
  const toast = useToast();
  const queryClient = useQueryClient();
  const currencies = useCurrencies();
  const [accountId, setAccountId] = useState(options[0]?.id ?? '');
  const [statementDay, setStatementDay] = useState('');
  const [dueDay, setDueDay] = useState('');
  const [limit, setLimit] = useState('');
  const [last4, setLast4] = useState('');
  const [errors, setErrors] = useState<Partial<Record<Field, string>>>({});
  const idempotency = useIdempotencyKey();
  const option = options.find((item) => item.id === accountId);
  const needsStatementDay = option?.statement_day === undefined;
  const needsDueDay = option?.payment_due_day === undefined;
  const mutation = useMutation({
    mutationFn: (body: CardManageInput) => cardsApi.manage(body, idempotency.key),
    onSuccess: (card) => {
      idempotency.renew();
      afterCardWrite(queryClient, card);
      toast.show({ tone: 'success', title: t('creditCards.manage.done') });
      onClose();
      void navigate(cardPath(card.id));
    },
  });

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    if (!option) return;
    const next: Partial<Record<Field, string>> = {};
    const sd = needsStatementDay ? parseDay(statementDay) : null;
    const dd = needsDueDay ? parseDay(dueDay) : null;
    if (needsStatementDay && sd === null) next.statementDay = t('creditCards.settings.dayInvalid');
    if (needsDueDay && dd === null) next.dueDay = t('creditCards.settings.dayInvalid');
    const parsedLimit = parseAmount(limit, {
      locale: formatLocale,
      exponent: exponentFor(currencies.data, option.currency),
      currency: option.currency,
      t,
      optional: true,
    });
    if (!parsedLimit.ok) next.limit = parsedLimit.error;
    if (last4.trim() !== '' && !/^\d{4}$/.test(last4.trim())) {
      next.last4 = t('creditCards.settings.last4Invalid');
    }
    setErrors(next);
    if (Object.keys(next).length > 0 || !parsedLimit.ok) return;
    mutation.mutate({
      account_id: option.id,
      ...(sd === null ? {} : { statement_day: sd }),
      ...(dd === null ? {} : { payment_due_day: dd }),
      ...(parsedLimit.value ? { credit_limit: parsedLimit.value } : {}),
      ...(last4.trim() ? { last4: last4.trim() } : {}),
    });
  };

  if (options.length === 0) {
    return (
      <div className="space-y-4">
        <p className="text-fg">{t('creditCards.manage.noAccounts')}</p>
        <p>
          <TextLink to={paths.accountNew}>{t('creditCards.manage.createAccount')}</TextLink>
        </p>
        <div className="flex justify-end">
          <Button variant="secondary" onClick={onClose}>
            {t('common.close')}
          </Button>
        </div>
      </div>
    );
  }

  return (
    <form noValidate onSubmit={submit} className="space-y-4">
      <FormAlert
        message={mutation.error ? cardErrorMessage(mutation.error, t, formatLocale) : null}
      />
      <Select
        label={t('creditCards.manage.account')}
        value={accountId}
        options={options.map((item) => ({
          value: item.id,
          label: item.last4
            ? t('creditCards.manage.accountOptionLast4', {
                name: item.name,
                currency: item.currency,
                last4: item.last4,
              })
            : t('creditCards.manage.accountOption', { name: item.name, currency: item.currency }),
        }))}
        onChange={(event) => {
          setAccountId(event.target.value);
        }}
      />
      <p className="text-sm">
        <TextLink to={paths.accountNew}>{t('creditCards.manage.createAccount')}</TextLink>
      </p>
      {needsStatementDay || needsDueDay ? (
        <p className="text-sm text-fg">{t('creditCards.manage.daysNeeded')}</p>
      ) : null}
      {needsStatementDay ? (
        <TextField
          label={t('creditCards.settings.statementDay')}
          help={t('creditCards.settings.statementDayHelp')}
          inputMode="numeric"
          value={statementDay}
          error={errors.statementDay}
          aria-required
          onChange={(event) => {
            setStatementDay(event.target.value);
          }}
        />
      ) : null}
      {needsDueDay ? (
        <TextField
          label={t('creditCards.settings.dueDay')}
          help={t('creditCards.settings.dueDayHelp')}
          inputMode="numeric"
          value={dueDay}
          error={errors.dueDay}
          aria-required
          onChange={(event) => {
            setDueDay(event.target.value);
          }}
        />
      ) : null}
      <MoneyField
        label={t('creditCards.settings.limit')}
        currency={option?.currency ?? null}
        optional
        value={limit}
        error={errors.limit}
        onChange={(event) => {
          setLimit(event.target.value);
        }}
      />
      <TextField
        label={t('creditCards.settings.last4')}
        help={t('creditCards.settings.last4Help')}
        inputMode="numeric"
        autoComplete="off"
        maxLength={4}
        optional
        value={last4}
        error={errors.last4}
        onChange={(event) => {
          setLast4(event.target.value);
        }}
      />
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button type="button" variant="secondary" disabled={mutation.isPending} onClick={onClose}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" loading={mutation.isPending}>
          {t('creditCards.manage.submit')}
        </Button>
      </div>
    </form>
  );
}
