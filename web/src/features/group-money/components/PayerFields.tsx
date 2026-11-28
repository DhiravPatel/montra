import { useId } from 'react';
import { Controller, useFormContext, useWatch } from 'react-hook-form';
import { MoneyField } from '@/shared/components/MoneyField';
import { type RadioOption, RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { useT } from '@/shared/i18n/I18nContext';
import type { People } from '../people';
import { type PayerMode, type SplitContext, type SplitShape, payersGuidance } from '../splitForm';
import { GuidanceLine, SectionError } from './FormBits';
import { kittyIdOf, kittyPayerValue } from '../kittyPayer';

interface PayerFieldsProps {
  people: People;
  /** The amount in the group currency (null while incomplete). */
  total: string | null;
  context: SplitContext;
  /** Recurring expenses: "whoever adds it pays" is offered (and is the default). */
  allowAdder?: boolean;
  /** Open kitties that can pay instead of a person ("Kitty — {name}"). */
  kitties?: readonly { id: string; name: string }[];
  /** A kitty-paid expense being edited: who paid cannot change. */
  fixedKitty?: { name: string } | null;
}

/** Who paid: one person (the whole amount) or several people with their amounts. */
export function PayerFields({
  people,
  total,
  context,
  allowAdder = false,
  kitties = [],
  fixedKitty = null,
}: PayerFieldsProps) {
  const t = useT();
  const errorId = useId();
  const { register, control, formState } = useFormContext<SplitShape>();
  const errors = formState.errors;
  const [mode, payers, singlePayer] = useWatch({
    control,
    name: ['payerMode', 'payers', 'singlePayer'],
  });
  const options: RadioOption<PayerMode>[] = [
    ...(allowAdder
      ? [
          {
            value: 'adder' as const,
            label: t('groupMoney.form.payers.adder'),
            description: t('groupMoney.form.payers.adderHelp'),
          },
        ]
      : []),
    { value: 'one', label: t('groupMoney.form.payers.one') },
    { value: 'several', label: t('groupMoney.form.payers.several') },
  ];
  const sectionError = errors.checks?.payers?.message;
  const personOptions = people.active.map((member) => ({
    value: member.user_id,
    label: people.optionLabel(member),
  }));

  if (fixedKitty) {
    return (
      <fieldset className="space-y-2">
        <legend className="mb-3 text-base font-bold tracking-tight text-fg">
          {t('groupMoney.form.payers.legend')}
        </legend>
        <p className="text-sm text-fg">{t('groupMoney.kitty.paidBy', { name: fixedKitty.name })}</p>
        <p className="text-sm text-fg-muted">{t('groupMoney.kitty.payerFixed')}</p>
      </fieldset>
    );
  }

  return (
    <fieldset className="space-y-4" aria-describedby={sectionError ? errorId : undefined}>
      <legend className="mb-3 text-base font-bold tracking-tight text-fg">
        {t('groupMoney.form.payers.legend')}
      </legend>
      <Controller
        control={control}
        name="payerMode"
        render={({ field }) => (
          <RadioGroup<PayerMode>
            legend={t('groupMoney.form.payers.mode')}
            hideLegend
            value={field.value}
            onChange={field.onChange}
            options={options}
            variant={allowAdder ? 'cards' : 'segmented'}
          />
        )}
      />
      {mode === 'one' ? (
        <Select
          label={t('groupMoney.form.payers.paidBy')}
          {...(kitties.length > 0
            ? {
                groups: [
                  { label: t('groupMoney.kitty.people'), options: personOptions },
                  {
                    label: t('groupMoney.kitty.kitties'),
                    options: kitties.map((kitty) => ({
                      value: kittyPayerValue(kitty.id),
                      label: t('groupMoney.kitty.option', { name: kitty.name }),
                    })),
                  },
                ],
              }
            : { options: personOptions })}
          help={
            kittyIdOf(singlePayer)
              ? t('groupMoney.kitty.paidByHelp')
              : t('groupMoney.form.payers.paidByHelp')
          }
          error={errors.singlePayer?.message}
          {...register('singlePayer')}
        />
      ) : null}
      {mode === 'several' ? (
        <div className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            {payers.map((row, index) => {
              const member = people.active.find((item) => item.user_id === row.userId);
              const name = member ? people.optionLabel(member) : people.name(row.userId);
              return (
                <MoneyField
                  key={row.userId}
                  label={t('groupMoney.form.payers.amountFor', { name })}
                  currency={context.currency}
                  optional
                  error={errors.payers?.[index]?.amount?.message}
                  {...register(`payers.${index}.amount`)}
                />
              );
            })}
          </div>
          <GuidanceLine guidance={payersGuidance(payers, total, context)} />
        </div>
      ) : null}
      <SectionError id={errorId} message={sectionError} />
    </fieldset>
  );
}
