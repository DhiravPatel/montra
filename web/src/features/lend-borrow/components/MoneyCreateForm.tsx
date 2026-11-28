import { zodResolver } from '@hookform/resolvers/zod';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useMemo, useState } from 'react';
import { useForm, useWatch } from 'react-hook-form';
import { useNavigate } from 'react-router';
import { z } from 'zod';
import { hasErrorCode, isApiError } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button, ButtonLink } from '@/shared/components/Button';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { currencyOptions, exponentFor, useCurrencies } from '@/shared/currency/api';
import { iouPath, paths } from '@/shared/config/paths';
import { applyServerErrors } from '@/shared/forms/applyServerErrors';
import { checkAmount } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { isLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterIouWrite, lendBorrowApi } from '../api';
import { lendBorrowErrorMessage } from '../errors';
import { percentToBasisPoints } from '../interest';
import type { Direction, IouInput } from '../types';
import { AccountField } from './AccountField';
import { isShared, type PersonChoice, type PersonErrors, personErrors } from '../person';
import { PersonFields } from './PersonFields';

interface Values {
  amount: string;
  currency: string;
  givenOn: string;
  promiseDate: string;
  interest: string;
  sharedTerms: string;
  note: string;
  accountId: string;
}

const TERMS_MAX = 1000;
const NOTE_MAX = 2000;

/** I lent money / I borrowed money (spec §2.4 A and B). */
export function MoneyCreateForm({
  direction,
  initialPerson,
}: {
  direction: Direction;
  initialPerson: PersonChoice;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const navigate = useNavigate();
  const toast = useToast();
  const queryClient = useQueryClient();
  const currencies = useCurrencies();
  const idempotency = useIdempotencyKey();
  const today = todayInTimeZone(user.timezone);
  const [person, setPerson] = useState<PersonChoice>(initialPerson);
  const [personProblems, setPersonProblems] = useState<PersonErrors>({});
  const [formError, setFormError] = useState<string | null>(null);
  const shared = isShared(person);

  const schema = useMemo(
    () =>
      z
        .object({
          amount: z.string(),
          currency: z.string(),
          givenOn: z.string(),
          promiseDate: z.string(),
          interest: z.string(),
          sharedTerms: z.string(),
          note: z.string(),
          accountId: z.string(),
        })
        .superRefine((values, ctx) => {
          if (!values.currency) {
            ctx.addIssue({
              code: 'custom',
              path: ['currency'],
              message: t('lendBorrow.form.currencyRequired'),
            });
          }
          checkAmount(ctx, {
            value: values.amount,
            path: 'amount',
            locale: formatLocale,
            currency: values.currency || 'XXX',
            exponent: exponentFor(currencies.data, values.currency),
            t,
          });
          if (values.givenOn && !isLocalDate(values.givenOn)) {
            ctx.addIssue({
              code: 'custom',
              path: ['givenOn'],
              message: t('validation.dateInvalid'),
            });
          } else if (values.givenOn > today) {
            ctx.addIssue({
              code: 'custom',
              path: ['givenOn'],
              message: t('lendBorrow.form.givenFuture'),
            });
          }
          if (values.promiseDate) {
            if (!isLocalDate(values.promiseDate)) {
              ctx.addIssue({
                code: 'custom',
                path: ['promiseDate'],
                message: t('validation.dateInvalid'),
              });
            } else if (values.promiseDate < (values.givenOn || today)) {
              ctx.addIssue({
                code: 'custom',
                path: ['promiseDate'],
                message: t('lendBorrow.form.promiseBeforeGiven'),
              });
            }
          }
          if (values.interest.trim() && percentToBasisPoints(values.interest) === null) {
            ctx.addIssue({
              code: 'custom',
              path: ['interest'],
              message: t('lendBorrow.form.interestInvalid'),
            });
          }
          if (values.sharedTerms.length > TERMS_MAX) {
            ctx.addIssue({
              code: 'custom',
              path: ['sharedTerms'],
              message: t('lendBorrow.form.tooLong', { count: TERMS_MAX }),
            });
          }
          if (values.note.length > NOTE_MAX) {
            ctx.addIssue({
              code: 'custom',
              path: ['note'],
              message: t('lendBorrow.form.tooLong', { count: NOTE_MAX }),
            });
          }
        }),
    [t, formatLocale, currencies.data, today],
  );

  const form = useForm<Values, unknown, Values>({
    resolver: zodResolver(schema),
    defaultValues: {
      amount: '',
      currency: user.base_currency,
      givenOn: today,
      promiseDate: '',
      interest: '',
      sharedTerms: '',
      note: '',
      accountId: '',
    },
  });
  const currency = useWatch({ control: form.control, name: 'currency' });
  const accountId = useWatch({ control: form.control, name: 'accountId' });

  const mutation = useMutation({
    mutationFn: (body: IouInput) => lendBorrowApi.createIou(body, idempotency.key),
    onSuccess: (iou) => {
      idempotency.renew();
      afterIouWrite(queryClient, iou);
    },
  });

  const submit = (send: boolean) =>
    form.handleSubmit(
      async (values) => {
        if (mutation.isPending) return;
        setFormError(null);
        const problems = personErrors(person, t);
        setPersonProblems(problems);
        if (problems.friend ?? problems.name) return;
        const exact = normalizeDecimalInput(values.amount, formatLocale, {
          exponent: exponentFor(currencies.data, values.currency),
        });
        if (!exact.ok) return;
        const rate = values.interest.trim() ? percentToBasisPoints(values.interest) : null;
        const body: IouInput = {
          direction,
          amount: exact.value,
          currency: values.currency,
          ...(person.mode === 'friend'
            ? { counterpart_user_id: person.friendId }
            : { counterpart_name: person.name.trim() }),
          ...(person.mode === 'friend' && person.keepPrivate ? { keep_private: true } : {}),
          ...(shared ? { send } : {}),
          ...(values.givenOn ? { given_on: values.givenOn } : {}),
          ...(values.promiseDate ? { promise_date: values.promiseDate } : {}),
          ...(rate ? { interest_rate_bp: rate } : {}),
          ...(shared && values.sharedTerms.trim()
            ? { shared_terms: values.sharedTerms.trim() }
            : {}),
          ...(values.note.trim() ? { note: values.note.trim() } : {}),
          ...(values.accountId ? { account_id: values.accountId } : {}),
        };
        try {
          const iou = await mutation.mutateAsync(body);
          toast.show({
            tone: 'success',
            title:
              iou.status === 'pending_confirmation'
                ? t('lendBorrow.form.doneSent')
                : iou.status === 'draft'
                  ? t('lendBorrow.form.doneDraft')
                  : t('lendBorrow.form.done'),
          });
          void navigate(iouPath(iou.id));
        } catch (error) {
          if (hasErrorCode(error, 'VALIDATION_ERROR') && isApiError(error)) {
            const rest = applyServerErrors(error, form.setError, {
              amount: 'amount',
              currency: 'currency',
              given_on: 'givenOn',
              promise_date: 'promiseDate',
              interest_rate_bp: 'interest',
              shared_terms: 'sharedTerms',
              note: 'note',
              account_id: 'accountId',
            });
            if (rest.length > 0) setFormError(rest.join(' '));
            return;
          }
          setFormError(lendBorrowErrorMessage(error, t, formatLocale));
        }
      },
      () => {
        setPersonProblems(personErrors(person, t));
      },
    );

  const { errors } = form.formState;
  const pending = mutation.isPending;

  return (
    <form onSubmit={submit(true)} noValidate className="space-y-6">
      <FormAlert message={formError} />
      <PersonFields
        value={person}
        onChange={(next) => {
          setPerson(next);
          setPersonProblems({});
        }}
        errors={personProblems}
        disabled={pending}
      />
      <p className="rounded-md bg-surface-muted p-3 text-sm text-fg">
        {shared ? t('lendBorrow.form.sharedNote') : t('lendBorrow.form.privateNote')}
      </p>
      <fieldset className="space-y-4" disabled={pending}>
        <legend className="text-base font-bold tracking-tight text-fg">
          {t('lendBorrow.form.money')}
        </legend>
        <div className="grid gap-4 sm:grid-cols-2">
          <MoneyField
            label={t('lendBorrow.form.amount')}
            currency={currency || null}
            error={errors.amount?.message}
            {...form.register('amount')}
          />
          <Select
            label={t('lendBorrow.form.currency')}
            options={currencyOptions(currencies.data, formatLocale, currency)}
            error={errors.currency?.message}
            {...form.register('currency', {
              onChange: () => {
                form.setValue('accountId', '');
              },
            })}
          />
          <TextField
            label={t('lendBorrow.form.givenOn')}
            type="date"
            max={today}
            error={errors.givenOn?.message}
            {...form.register('givenOn')}
          />
          <TextField
            label={t('lendBorrow.form.promiseDate')}
            type="date"
            optional
            help={t('lendBorrow.form.promiseDateHelp')}
            error={errors.promiseDate?.message}
            {...form.register('promiseDate')}
          />
          <TextField
            label={t('lendBorrow.form.interest')}
            inputMode="decimal"
            optional
            help={t('lendBorrow.form.interestHelp')}
            error={errors.interest?.message}
            {...form.register('interest')}
          />
        </div>
        {shared ? (
          <TextArea
            label={t('lendBorrow.form.sharedTerms')}
            optional
            help={t('lendBorrow.form.sharedTermsHelp')}
            maxLength={TERMS_MAX}
            error={errors.sharedTerms?.message}
            {...form.register('sharedTerms')}
          />
        ) : null}
        <TextArea
          label={t('lendBorrow.form.note')}
          optional
          help={t('lendBorrow.note.onlyYou')}
          maxLength={NOTE_MAX}
          error={errors.note?.message}
          {...form.register('note')}
        />
        <AccountField
          currency={currency}
          value={accountId}
          label={
            direction === 'lent' ? t('lendBorrow.form.accountFrom') : t('lendBorrow.form.accountTo')
          }
          error={errors.accountId?.message}
          onChange={(id) => {
            form.setValue('accountId', id);
          }}
        />
      </fieldset>
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <ButtonLink to={paths.lendBorrow} variant="secondary">
          {t('common.cancel')}
        </ButtonLink>
        {shared ? (
          <>
            <Button variant="secondary" disabled={pending} onClick={() => void submit(false)()}>
              {t('lendBorrow.form.saveDraft')}
            </Button>
            <Button type="submit" loading={pending}>
              {t('lendBorrow.form.send')}
            </Button>
          </>
        ) : (
          <Button type="submit" loading={pending}>
            {t('lendBorrow.form.save')}
          </Button>
        )}
      </div>
    </form>
  );
}
