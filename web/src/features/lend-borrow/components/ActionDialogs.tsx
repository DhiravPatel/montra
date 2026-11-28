import { type ReactNode, useState } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { LoadingState } from '@/shared/components/states';
import { TextArea } from '@/shared/components/TextArea';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n, useT } from '@/shared/i18n/I18nContext';
import { useLinkCandidates } from '../api';
import type { LinkTarget } from '../types';
import { AccountField } from './AccountField';

const REASON_MAX = 500;

interface BaseProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: ReactNode;
  submitLabel: string;
  pending: boolean;
  error: string | null;
}

/** An action with an optional reason or note (decline, reject, give away). */
export function ReasonDialog({
  label,
  help,
  tone = 'primary',
  onSubmit,
  ...props
}: BaseProps & {
  label: string;
  help?: string;
  tone?: 'primary' | 'danger';
  onSubmit: (reason: string) => void;
}) {
  const t = useT();
  const [reason, setReason] = useState('');
  return (
    <Dialog
      open={props.open}
      onOpenChange={(open) => {
        if (!open) setReason('');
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
          onSubmit(reason.trim());
        }}
      >
        <FormAlert message={props.error} />
        <TextArea
          label={label}
          optional
          help={help}
          maxLength={REASON_MAX}
          value={reason}
          onChange={(event) => {
            setReason(event.target.value);
          }}
        />
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <Button
            variant="secondary"
            disabled={props.pending}
            onClick={() => {
              props.onOpenChange(false);
            }}
          >
            {t('common.cancel')}
          </Button>
          <Button type="submit" variant={tone} loading={props.pending}>
            {props.submitLabel}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

/**
 * An action that can record your side in your accounts: a new lending
 * transfer in one of them (optional when confirming, required when linking
 * afterwards), or, when `link` names the loan, one of your existing
 * transactions of exactly this amount (re-typed to a lending transfer, so
 * an imported bank transfer is not counted twice).
 */
export function AccountDialog({
  currency,
  accountLabel,
  required = false,
  link,
  onSubmit,
  ...props
}: BaseProps & {
  currency: string;
  accountLabel: string;
  required?: boolean;
  /** Offer "Link a transaction I already have" for this loan (and repayment). */
  link?: { iouId: string; repaymentId?: string };
  onSubmit: (target: LinkTarget) => void;
}) {
  const t = useT();
  const [mode, setMode] = useState<LinkMode>('account');
  const [accountId, setAccountId] = useState('');
  const [transactionId, setTransactionId] = useState('');
  const [missing, setMissing] = useState(false);
  const reset = () => {
    setMode('account');
    setAccountId('');
    setTransactionId('');
    setMissing(false);
  };
  return (
    <Dialog
      open={props.open}
      onOpenChange={(open) => {
        if (!open) reset();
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
          if (mode === 'transaction') {
            if (!transactionId) {
              setMissing(true);
              return;
            }
            onSubmit({ kind: 'transaction', transactionId });
            return;
          }
          if (required && !accountId) {
            setMissing(true);
            return;
          }
          onSubmit(accountId ? { kind: 'account', accountId } : { kind: 'none' });
        }}
      >
        <FormAlert message={props.error} />
        {link ? (
          <RadioGroup<LinkMode>
            legend={t('lendBorrow.link.how')}
            value={mode}
            onChange={(next) => {
              setMode(next);
              setMissing(false);
            }}
            variant="cards"
            options={[
              {
                value: 'account',
                label: t('lendBorrow.link.newTransfer'),
                description: t('lendBorrow.link.newTransferHelp'),
              },
              {
                value: 'transaction',
                label: t('lendBorrow.link.existing'),
                description: t('lendBorrow.link.existingHelp'),
              },
            ]}
          />
        ) : null}
        {link && mode === 'transaction' ? (
          <CandidatePicker
            iouId={link.iouId}
            repaymentId={link.repaymentId ?? ''}
            value={transactionId}
            error={missing ? t('lendBorrow.link.required') : undefined}
            onChange={(id) => {
              setTransactionId(id);
              setMissing(false);
            }}
          />
        ) : (
          <AccountField
            currency={currency}
            value={accountId}
            label={accountLabel}
            optional={!required}
            error={missing ? t('lendBorrow.account.required') : undefined}
            onChange={(id) => {
              setAccountId(id);
              setMissing(false);
            }}
          />
        )}
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <Button
            variant="secondary"
            disabled={props.pending}
            onClick={() => {
              props.onOpenChange(false);
            }}
          >
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={props.pending}>
            {props.submitLabel}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

type LinkMode = 'account' | 'transaction';

/** Your transactions of exactly this amount within 30 days, closest first. */
function CandidatePicker({
  iouId,
  repaymentId,
  value,
  error,
  onChange,
}: {
  iouId: string;
  repaymentId: string;
  value: string;
  error: string | undefined;
  onChange: (transactionId: string) => void;
}) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const candidates = useLinkCandidates(iouId, repaymentId, true);
  if (candidates.isPending) {
    return <LoadingState label={t('lendBorrow.link.loading')} className="py-4" />;
  }
  if (candidates.isError) {
    return (
      <Alert tone="danger" live="assertive" title={t('lendBorrow.link.error')}>
        <Button
          size="sm"
          variant="secondary"
          loading={candidates.isFetching}
          onClick={() => {
            void candidates.refetch();
          }}
        >
          {t('common.retry')}
        </Button>
      </Alert>
    );
  }
  if (candidates.data.length === 0) {
    return (
      <p role="status" className="text-sm text-fg-muted">
        {t('lendBorrow.link.empty')}
      </p>
    );
  }
  return (
    <RadioGroup<string>
      legend={t('lendBorrow.link.choose')}
      value={value}
      onChange={onChange}
      variant="cards"
      error={error}
      options={candidates.data.map((candidate) => ({
        value: candidate.transaction_id,
        label: t('lendBorrow.link.candidate', {
          account: candidate.account_name,
          date: formatLocalDate(candidate.local_date, formatLocale),
        }),
        description: [
          formatMoney(candidate.amount),
          t(
            candidate.type === 'expense'
              ? 'lendBorrow.link.typeExpense'
              : 'lendBorrow.link.typeIncome',
          ),
          candidate.merchant_name ?? candidate.description ?? '',
        ]
          .filter(Boolean)
          .join(' · '),
      }))}
    />
  );
}
