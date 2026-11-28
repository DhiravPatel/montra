import { useState } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { decimalToInput, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { thinkTwiceApi } from '../api';
import { thinkTwiceErrorMessage } from '../errors';
import { useItemMutation } from '../hooks';
import { isOpen } from '../labels';
import type { WishlistItemDetail } from '../types';
import { PriceChange } from './PriceChange';

function UpdatePriceDialog({
  item,
  open,
  onOpenChange,
}: {
  item: WishlistItemDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const currencies = useCurrencies();
  const currency = item.price.currency;
  const [value, setValue] = useState(() => decimalToInput(item.price.amount, formatLocale));
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const mutation = useItemMutation(item.id, (price: string) =>
    thinkTwiceApi.update(item.id, { version: item.version, price }),
  );

  const submit = () => {
    if (mutation.isPending) return;
    setError(null);
    const exponent = exponentFor(currencies.data, currency);
    const exact = normalizeDecimalInput(value, formatLocale, { exponent });
    if (!exact.ok) {
      setFieldError(decimalIssueMessage(exact.issue, t, currency, exponent));
      return;
    }
    setFieldError(undefined);
    if (exact.value === item.price.amount) {
      onOpenChange(false);
      return;
    }
    mutation.mutate(exact.value, {
      onSuccess: () => {
        toast.show({ tone: 'success', title: t('thinkTwice.price.updated') });
        onOpenChange(false);
      },
      onError: (failure) => {
        setError(thinkTwiceErrorMessage(failure, t));
      },
    });
  };

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('thinkTwice.price.updateTitle')}
      description={t('thinkTwice.price.updateBody')}
      busy={mutation.isPending}
      size="sm"
    >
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
        <MoneyField
          label={t('thinkTwice.price.newPrice')}
          currency={currency}
          value={value}
          error={fieldError}
          onChange={(event) => {
            setValue(event.target.value);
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
            {t('thinkTwice.price.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

/** Every price with its date, oldest first, and "Update price" while the item is open. */
export function PriceHistoryCard({ item }: { item: WishlistItemDetail }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const [updating, setUpdating] = useState(false);
  const open = isOpen(item.status);
  return (
    <Card
      title={t('thinkTwice.price.historyTitle')}
      description={<PriceChange change={item.price_change} />}
      actions={
        open ? (
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setUpdating(true);
            }}
          >
            <Icon name="pencil" className="size-4" />
            {t('thinkTwice.price.update')}
          </Button>
        ) : undefined
      }
    >
      {item.price_history.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('thinkTwice.price.historyEmpty')}</p>
      ) : (
        <ol className="divide-y divide-line">
          {item.price_history.map((point, index) => {
            const at = parseTimestamp(point.recorded_at);
            return (
              <li
                key={`${point.recorded_at}-${String(index)}`}
                className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 py-3 first:pt-0 last:pb-0"
              >
                <span className="text-sm text-fg-muted">
                  {at ? (
                    <time dateTime={point.recorded_at}>
                      {formatDateTime(at, formatLocale, user.timezone)}
                    </time>
                  ) : null}
                  {' · '}
                  {point.source === 'added'
                    ? t('thinkTwice.price.sourceAdded')
                    : t('thinkTwice.price.sourceUpdated')}
                </span>
                <MoneyText money={point.price} className="font-semibold text-fg" />
              </li>
            );
          })}
        </ol>
      )}
      {open ? (
        <UpdatePriceDialog
          key={item.version}
          item={item}
          open={updating}
          onOpenChange={setUpdating}
        />
      ) : null}
    </Card>
  );
}
