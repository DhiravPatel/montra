import { type ReactNode, useEffect, useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { useAccounts, writableAccounts } from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useT } from '@/shared/i18n/I18nContext';

const REASON_MAX = 500;

export interface BaseDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: ReactNode;
  submitLabel: string;
  pending: boolean;
  error: string | null;
}

/** Cancel and submit, stacked on narrow screens. */
export function DialogButtons({
  pending,
  submitLabel,
  tone = 'primary',
  onCancel,
}: {
  pending: boolean;
  submitLabel: string;
  tone?: 'primary' | 'danger';
  onCancel: () => void;
}) {
  const t = useT();
  return (
    <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
      <Button variant="secondary" disabled={pending} onClick={onCancel}>
        {t('common.cancel')}
      </Button>
      <Button type="submit" variant={tone} loading={pending}>
        {submitLabel}
      </Button>
    </div>
  );
}

/**
 * Optional account to record kitty money in, as a kitty transfer (never
 * income or spending). Only your active accounts in `currency`.
 */
export function KittyAccountField({
  currency,
  value,
  onChange,
  label,
  help,
  optional = true,
  noneLabel,
}: {
  currency: string;
  value: string;
  onChange: (accountId: string) => void;
  label: string;
  help?: string;
  optional?: boolean;
  noneLabel?: string;
}) {
  const t = useT();
  const accounts = useAccounts();
  const options = writableAccounts(accounts.data)
    .filter((account) => account.currency === currency)
    .map((account) => ({ value: account.id, label: account.name }));
  const stale =
    !accounts.isPending && value !== '' && !options.some((option) => option.value === value);
  useEffect(() => {
    // A currency change can leave a chosen account that no longer fits.
    if (stale) onChange('');
  }, [stale, onChange]);
  return (
    <Select
      label={label}
      optional={optional}
      placeholder={
        accounts.isPending
          ? t('kitty.account.loading')
          : options.length === 0
            ? t('kitty.account.none', { currency })
            : (noneLabel ?? t('kitty.account.noAccount'))
      }
      options={options}
      value={value}
      help={help ?? t('kitty.account.help')}
      onChange={(event) => {
        onChange(event.target.value);
      }}
    />
  );
}

/** An action with a reason or note (not received, void, dispute). */
export function ReasonDialog({
  label,
  help,
  required = false,
  tone = 'primary',
  onSubmit,
  ...props
}: BaseDialogProps & {
  label: string;
  help?: string;
  required?: boolean;
  tone?: 'primary' | 'danger';
  onSubmit: (reason: string) => void;
}) {
  const t = useT();
  const [reason, setReason] = useState('');
  const [missing, setMissing] = useState(false);
  return (
    <Dialog
      open={props.open}
      onOpenChange={(open) => {
        if (!open) {
          setReason('');
          setMissing(false);
        }
        props.onOpenChange(open);
      }}
      title={props.title}
      description={props.description}
      busy={props.pending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (required && !reason.trim()) {
            setMissing(true);
            return;
          }
          onSubmit(reason.trim());
        }}
      >
        <FormAlert message={props.error} />
        <TextArea
          label={label}
          optional={!required}
          help={help}
          maxLength={REASON_MAX}
          value={reason}
          error={missing ? t('kitty.reasonRequired') : undefined}
          onChange={(event) => {
            setReason(event.target.value);
            setMissing(false);
          }}
        />
        <DialogButtons
          pending={props.pending}
          submitLabel={props.submitLabel}
          tone={tone}
          onCancel={() => {
            props.onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}

/** An action that can record the money in one of your accounts (optional). */
export function AccountDialog({
  currency,
  accountLabel,
  children,
  onSubmit,
  ...props
}: BaseDialogProps & {
  currency: string;
  accountLabel: string;
  children?: ReactNode;
  onSubmit: (accountId: string) => void;
}) {
  const [accountId, setAccountId] = useState('');
  return (
    <Dialog
      open={props.open}
      onOpenChange={(open) => {
        if (!open) setAccountId('');
        props.onOpenChange(open);
      }}
      title={props.title}
      description={props.description}
      busy={props.pending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          onSubmit(accountId);
        }}
      >
        <FormAlert message={props.error} />
        {children}
        <KittyAccountField
          currency={currency}
          value={accountId}
          label={accountLabel}
          onChange={setAccountId}
        />
        <DialogButtons
          pending={props.pending}
          submitLabel={props.submitLabel}
          onCancel={() => {
            props.onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}
