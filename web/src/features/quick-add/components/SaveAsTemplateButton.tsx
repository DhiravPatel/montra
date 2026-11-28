import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths } from '@/shared/config/paths';
import { invalidateFinance } from '@/shared/finance/keys';
import type { Transaction } from '@/shared/finance/types';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { quickAddApi } from '../api';
import { quickAddErrorMessage, quickAddFieldErrors } from '../errors';
import { typeLabel } from '../labels';
import { NAME_MAX, runeLength, truncateRunes } from '../text';

function defaultName(transaction: Transaction, fallback: string): string {
  const name =
    transaction.merchant?.name ?? transaction.category?.name ?? transaction.description ?? fallback;
  return truncateRunes(name.trim(), NAME_MAX);
}

/** "Save as template" on a transaction's page (W4 §3): name, keep the amount, pin. */
export function SaveAsTemplateButton({ transaction }: { transaction: Transaction }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const kind =
    transaction.type === 'income'
      ? 'income'
      : transaction.type === 'transfer'
        ? 'transfer'
        : 'expense';
  const [open, setOpen] = useState(false);
  const [name, setName] = useState(() => defaultName(transaction, t(typeLabel[kind])));
  const [keepAmount, setKeepAmount] = useState(true);
  const [pin, setPin] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [nameError, setNameError] = useState<string | undefined>();
  const save = useMutation({
    mutationFn: () =>
      quickAddApi.fromTransaction(
        { transaction_id: transaction.id, name: name.trim(), include_amount: keepAmount, pin },
        idempotency.key,
      ),
    onSuccess: () => {
      idempotency.renew();
      void invalidateFinance(queryClient);
    },
  });

  const submit = () => {
    if (save.isPending) return;
    const trimmed = name.trim();
    if (trimmed === '') {
      setNameError(t('quickAdd.form.nameRequired'));
      return;
    }
    if (runeLength(trimmed) > NAME_MAX) {
      setNameError(t('validation.maxLength', { max: NAME_MAX }));
      return;
    }
    setNameError(undefined);
    setError(null);
    save.mutate(undefined, {
      onSuccess: (template) => {
        setOpen(false);
        toast.show({ tone: 'success', title: t('quickAdd.save.done', { name: template.name }) });
      },
      onError: (failure) => {
        const fields = quickAddFieldErrors(failure, t);
        if (fields.name) setNameError(fields.name);
        else setError(quickAddErrorMessage(failure, t, formatLocale));
      },
    });
  };

  return (
    <>
      <Button
        variant="secondary"
        onClick={() => {
          setOpen(true);
        }}
      >
        <Icon name="bookmark" className="size-4" />
        {t('quickAdd.save.action')}
      </Button>
      <Dialog
        open={open}
        onOpenChange={setOpen}
        title={t('quickAdd.save.title')}
        description={t('quickAdd.save.description')}
        busy={save.isPending}
        size="sm"
      >
        <form
          noValidate
          className="space-y-5"
          onSubmit={(event) => {
            event.preventDefault();
            submit();
          }}
        >
          <FormAlert message={error} />
          <TextField
            label={t('quickAdd.form.name')}
            help={t('quickAdd.form.nameHelp')}
            value={name}
            maxLength={80}
            error={nameError}
            onChange={(event) => {
              setName(event.target.value);
            }}
          />
          <Checkbox
            label={t('quickAdd.save.keepAmount')}
            checked={keepAmount}
            onChange={(event) => {
              setKeepAmount(event.target.checked);
            }}
          />
          <Checkbox
            label={t('quickAdd.save.pin')}
            checked={pin}
            onChange={(event) => {
              setPin(event.target.checked);
            }}
          />
          <div className="flex flex-wrap gap-3">
            <Button type="submit" loading={save.isPending}>
              {t('quickAdd.save.submit')}
            </Button>
            <ButtonLink to={paths.quickAdd} variant="ghost">
              {t('quickAdd.save.manage')}
            </ButtonLink>
          </div>
        </form>
      </Dialog>
    </>
  );
}
