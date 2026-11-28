import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { Select } from '@/shared/components/Select';
import { Spinner } from '@/shared/components/Spinner';
import { TextField } from '@/shared/components/TextField';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths, transactionPath } from '@/shared/config/paths';
import { TransactionPickerDialog } from '@/shared/finance/components/TransactionPickerDialog';
import { accountGroups } from '@/shared/finance/options';
import { useAccounts, writableAccounts } from '@/shared/finance/reference';
import { formatLocalDate, isLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { thinkTwiceApi, usePurchaseMatches } from '../api';
import { thinkTwiceErrorMessage } from '../errors';
import { useItemMutation } from '../hooks';
import { matchReasons } from '../labels';
import type { WishlistItemDetail, WishlistPurchaseInput } from '../types';

function RecordPurchaseDialog({
  item,
  open,
  onOpenChange,
}: {
  item: WishlistItemDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const user = useCurrentUser();
  const toast = useToast();
  const formatMoney = useFormatMoney();
  const accounts = useAccounts();
  const idempotency = useIdempotencyKey();
  const price = item.decision_price ?? item.price;
  const choices = writableAccounts(accounts.data).filter(
    (account) => account.currency === price.currency,
  );
  const [accountId, setAccountId] = useState('');
  const [date, setDate] = useState(() => todayInTimeZone(user.timezone));
  const [merchant, setMerchant] = useState(item.merchant_name ?? '');
  const [accountError, setAccountError] = useState<string | undefined>();
  const [dateError, setDateError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const mutation = useItemMutation(item.id, (body: WishlistPurchaseInput) =>
    thinkTwiceApi.recordPurchase(item.id, body, idempotency.key),
  );

  const submit = () => {
    if (mutation.isPending) return;
    const account = accountId || (choices.length === 1 ? (choices[0]?.id ?? '') : '');
    setAccountError(account ? undefined : t('thinkTwice.purchase.accountRequired'));
    setDateError(isLocalDate(date) ? undefined : t('validation.dateInvalid'));
    if (!account || !isLocalDate(date)) return;
    setError(null);
    mutation.mutate(
      {
        version: item.version,
        account_id: account,
        local_date: date,
        ...(merchant.trim() ? { merchant_name: merchant.trim() } : {}),
      },
      {
        onSuccess: () => {
          idempotency.renew();
          toast.show({ tone: 'success', title: t('thinkTwice.purchase.recorded') });
          onOpenChange(false);
        },
        onError: (failure) => {
          setError(thinkTwiceErrorMessage(failure, t));
        },
      },
    );
  };

  let body;
  if (accounts.isPending) {
    body = <Spinner label={t('common.loading')} />;
  } else if (accounts.isError) {
    body = (
      <Alert tone="danger">
        <p>{t('thinkTwice.purchase.accountsError')}</p>
        <Button
          variant="secondary"
          size="sm"
          onClick={() => {
            void accounts.refetch();
          }}
        >
          {t('common.retry')}
        </Button>
      </Alert>
    );
  } else if (choices.length === 0) {
    body = (
      <div className="space-y-3 text-sm">
        <p className="text-fg">
          {t('thinkTwice.purchase.noAccounts', { currency: price.currency })}
        </p>
        <ButtonLink to={paths.accountNew} variant="secondary" size="sm">
          {t('thinkTwice.purchase.addAccount')}
        </ButtonLink>
      </div>
    );
  } else {
    body = (
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        {error ? (
          <Alert tone="danger" live="assertive">
            {error}
          </Alert>
        ) : null}
        <Select
          label={t('thinkTwice.purchase.account')}
          placeholder={choices.length > 1 ? t('thinkTwice.purchase.accountChoose') : undefined}
          groups={accountGroups(choices, t)}
          value={accountId || (choices.length === 1 ? (choices[0]?.id ?? '') : '')}
          error={accountError}
          onChange={(event) => {
            setAccountId(event.target.value);
          }}
        />
        <TextField
          label={t('thinkTwice.purchase.date')}
          type="date"
          value={date}
          error={dateError}
          onChange={(event) => {
            setDate(event.target.value);
          }}
        />
        <TextField
          label={t('thinkTwice.purchase.merchant')}
          optional
          maxLength={120}
          autoComplete="off"
          value={merchant}
          onChange={(event) => {
            setMerchant(event.target.value);
          }}
        />
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <Button
            variant="secondary"
            disabled={mutation.isPending}
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={mutation.isPending}>
            {t('thinkTwice.purchase.recordSubmit')}
          </Button>
        </div>
      </form>
    );
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('thinkTwice.purchase.recordTitle')}
      description={t('thinkTwice.purchase.recordBody', { amount: formatMoney(price) })}
      busy={mutation.isPending}
    >
      {body}
    </Dialog>
  );
}

/**
 * Bought items: link the expense that matches the purchase (same amount
 * within ±10 %, category or shop, within 14 days), pick another one, or
 * record it as a new expense. The link can be removed.
 */
export function PurchaseCard({ item }: { item: WishlistItemDetail }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const linked = item.linked_transaction_id;
  const matches = usePurchaseMatches(item.id, !linked);
  const [recording, setRecording] = useState(false);
  const [picking, setPicking] = useState(false);
  const [unlinking, setUnlinking] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [pickerError, setPickerError] = useState<string | null>(null);
  const [unlinkError, setUnlinkError] = useState<string | null>(null);
  const link = useItemMutation(item.id, (transactionId: string) =>
    thinkTwiceApi.link(item.id, item.version, transactionId),
  );
  const unlink = useItemMutation(item.id, () => thinkTwiceApi.unlink(item.id, item.version));

  const linkTo = (transactionId: string, fromPicker: boolean) => {
    if (link.isPending) return;
    setError(null);
    setPickerError(null);
    link.mutate(transactionId, {
      onSuccess: () => {
        toast.show({ tone: 'success', title: t('thinkTwice.purchase.linked') });
        setPicking(false);
      },
      onError: (failure) => {
        const message = thinkTwiceErrorMessage(failure, t);
        if (fromPicker) setPickerError(message);
        else setError(message);
      },
    });
  };

  let content;
  if (linked) {
    content = (
      <div className="space-y-3">
        <p className="flex items-center gap-2 text-fg">
          <Icon name="link" className="size-4 text-fg-muted" />
          {t('thinkTwice.purchase.isLinked')}{' '}
          <TextLink to={transactionPath(linked)}>
            {t('thinkTwice.purchase.openTransaction')}
          </TextLink>
        </p>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => {
            setUnlinkError(null);
            setUnlinking(true);
          }}
        >
          {t('thinkTwice.purchase.unlink')}
        </Button>
      </div>
    );
  } else {
    let list;
    if (matches.isPending) {
      list = <Spinner size="sm" label={t('thinkTwice.purchase.matchesLoading')} />;
    } else if (matches.isError) {
      list = (
        <div className="flex flex-wrap items-center gap-3 text-sm">
          <p className="text-fg">{t('thinkTwice.purchase.matchesError')}</p>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              void matches.refetch();
            }}
          >
            {t('common.retry')}
          </Button>
        </div>
      );
    } else if (matches.data.length === 0) {
      list = <p className="text-sm text-fg-muted">{t('thinkTwice.purchase.noMatches')}</p>;
    } else {
      list = (
        <ul className="divide-y divide-line">
          {matches.data.map((match) => {
            const title =
              match.merchant_name || match.description || t('thinkTwice.purchase.untitled');
            const reasons = matchReasons(match.reason_codes, t);
            return (
              <li
                key={match.transaction_id}
                className="flex flex-wrap items-start justify-between gap-3 py-3 first:pt-0 last:pb-0"
              >
                <div className="min-w-0 flex-1 space-y-1">
                  <p className="font-semibold break-words text-fg">{title}</p>
                  <p className="text-sm text-fg-muted">
                    {formatLocalDate(match.local_date, formatLocale)}
                    {reasons.length > 0 ? ` · ${reasons.join(' · ')}` : ''}
                  </p>
                </div>
                <div className="flex flex-wrap items-center gap-3">
                  <MoneyText money={match.amount} className="font-semibold text-fg" />
                  <Button
                    size="sm"
                    loading={link.isPending && link.variables === match.transaction_id}
                    aria-label={t('thinkTwice.purchase.linkThisNamed', { title })}
                    onClick={() => {
                      linkTo(match.transaction_id, false);
                    }}
                  >
                    {t('thinkTwice.purchase.linkThis')}
                  </Button>
                </div>
              </li>
            );
          })}
        </ul>
      );
    }
    content = (
      <div className="space-y-4">
        <p className="text-sm text-fg-muted">{t('thinkTwice.purchase.matchHelp')}</p>
        {error ? (
          <Alert tone="danger" live="assertive">
            {error}
          </Alert>
        ) : null}
        {list}
        <div className="flex flex-wrap gap-3">
          <Button
            variant="secondary"
            onClick={() => {
              setPickerError(null);
              setPicking(true);
            }}
          >
            <Icon name="search" className="size-4" />
            {t('thinkTwice.purchase.pick')}
          </Button>
          <Button
            variant="secondary"
            onClick={() => {
              setRecording(true);
            }}
          >
            <Icon name="plus" className="size-4" />
            {t('thinkTwice.purchase.record')}
          </Button>
        </div>
      </div>
    );
  }

  return (
    <Card title={t('thinkTwice.purchase.title')}>
      {content}
      {!linked ? (
        <>
          <TransactionPickerDialog
            open={picking}
            onOpenChange={setPicking}
            title={t('thinkTwice.purchase.pickTitle')}
            description={t('thinkTwice.purchase.pickBody')}
            search={{ types: ['expense'] }}
            confirmLabel={t('thinkTwice.purchase.linkThis')}
            pending={link.isPending}
            error={pickerError}
            onConfirm={(transactionId) => {
              linkTo(transactionId, true);
            }}
          />
          <RecordPurchaseDialog
            key={item.version}
            item={item}
            open={recording}
            onOpenChange={setRecording}
          />
        </>
      ) : null}
      <ConfirmDialog
        open={unlinking}
        onOpenChange={setUnlinking}
        title={t('thinkTwice.purchase.unlinkTitle')}
        description={t('thinkTwice.purchase.unlinkBody')}
        confirmLabel={t('thinkTwice.purchase.unlinkConfirm')}
        pending={unlink.isPending}
        error={unlinkError}
        onConfirm={() => {
          if (unlink.isPending) return;
          setUnlinkError(null);
          unlink.mutate(undefined, {
            onSuccess: () => {
              toast.show({ tone: 'success', title: t('thinkTwice.purchase.unlinked') });
              setUnlinking(false);
            },
            onError: (failure) => {
              setUnlinkError(thinkTwiceErrorMessage(failure, t));
            },
          });
        }}
      />
    </Card>
  );
}
