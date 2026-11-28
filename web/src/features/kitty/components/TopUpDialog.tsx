import { useMutation } from '@tanstack/react-query';
import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { readAmount } from '../amount';
import { kittyApi } from '../api';
import { kittyErrorMessage } from '../errors';
import { topUpBasisLabel } from '../labels';
import { usePersonName } from '../person';
import type { KittyDetail, TopUpBasis, TopUpPreview } from '../types';
import { useKittyAction } from '../useKittyAction';
import { DialogButtons } from './Dialogs';

/**
 * Request a top-up (spec §1.6 D): a total, split by the pledge method or
 * by spend so far. Each person's share is previewed (worked out by the
 * server, exactly) before anything is sent.
 */
export function TopUpDialog({
  kitty,
  open,
  onOpenChange,
}: {
  kitty: KittyDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const name = usePersonName();
  const idempotency = useIdempotencyKey();
  const [amount, setAmount] = useState('');
  const [basis, setBasis] = useState<TopUpBasis>(kitty.top_up_basis);
  const [error, setError] = useState<string | undefined>(undefined);
  const [preview, setPreview] = useState<{ amount: string; result: TopUpPreview } | null>(null);
  const previewMutation = useMutation({
    mutationFn: (value: string) => kittyApi.previewTopUp(kitty.id, { amount: value, basis }),
    onSuccess: (result, value) => {
      setPreview({ amount: value, result });
    },
  });
  const send = useKittyAction(
    kitty.id,
    (value: string) => kittyApi.requestTopUp(kitty.id, { amount: value, basis }, idempotency.key),
    'kitty.topUp.done',
    {
      onDone: () => {
        idempotency.renew();
        reset();
        onOpenChange(false);
      },
    },
  );
  const reset = () => {
    setAmount('');
    setError(undefined);
    setPreview(null);
    previewMutation.reset();
  };
  const read = () => {
    const value = readAmount(amount, kitty.currency, formatLocale, t);
    if (!value.ok) {
      setError(value.error);
      return null;
    }
    return value.value;
  };
  const previewError = previewMutation.error
    ? kittyErrorMessage(previewMutation.error, t, formatLocale)
    : null;
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          reset();
          send.clearError();
        }
        onOpenChange(next);
      }}
      title={t('kitty.topUp.title')}
      description={t('kitty.topUp.body')}
      busy={send.pending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          const value = read();
          if (!value) return;
          if (preview?.amount !== value) {
            previewMutation.mutate(value);
            return;
          }
          send.run(value);
        }}
      >
        <FormAlert message={send.error ?? previewError} />
        <MoneyField
          label={t('kitty.topUp.amount')}
          currency={kitty.currency}
          value={amount}
          error={error}
          onChange={(event) => {
            setAmount(event.target.value);
            setError(undefined);
            setPreview(null);
          }}
        />
        <RadioGroup<TopUpBasis>
          legend={t('kitty.topUp.basis')}
          value={basis}
          onChange={(value) => {
            setBasis(value);
            setPreview(null);
          }}
          options={(['pledge_method', 'spend_so_far'] as const).map((value) => ({
            value,
            label: t(topUpBasisLabel[value]),
          }))}
        />
        <div aria-live="polite">
          {preview ? (
            <section aria-labelledby="top-up-preview" className="space-y-2">
              <h3 id="top-up-preview" className="text-sm font-semibold text-fg">
                {t('kitty.topUp.previewTitle')}
              </h3>
              <ul className="divide-y divide-line rounded-lg bg-surface-muted">
                {preview.result.shares.map((share) => (
                  <li
                    key={share.person.user_id}
                    className="flex flex-wrap justify-between gap-3 px-4 py-2.5 text-sm"
                  >
                    <span>{name(share.person)}</span>
                    <MoneyText money={share.amount} className="font-semibold" />
                  </li>
                ))}
              </ul>
              <p className="text-sm text-fg-muted">
                {t('kitty.topUp.total')} <MoneyText money={preview.result.total} />
              </p>
              <p className="text-sm text-fg-muted">{t('kitty.topUp.rule')}</p>
            </section>
          ) : null}
        </div>
        {preview ? (
          <DialogButtons
            pending={send.pending}
            submitLabel={t('kitty.topUp.send')}
            onCancel={() => {
              onOpenChange(false);
            }}
          />
        ) : (
          <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
            <Button
              variant="secondary"
              onClick={() => {
                onOpenChange(false);
              }}
            >
              {t('common.cancel')}
            </Button>
            <Button type="submit" loading={previewMutation.isPending}>
              {t('kitty.topUp.preview')}
            </Button>
          </div>
        )}
      </form>
    </Dialog>
  );
}
