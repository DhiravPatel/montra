import { useMutation, useQueryClient } from '@tanstack/react-query';
import { haptic } from '@/shared/utils/haptics';
import { useMemo, useState } from 'react';
import { useParams, useSearchParams } from 'react-router';
import { useAnnounce } from '@/shared/accessibility/AnnouncerContext';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { DenominationCounter } from '@/shared/components/DenominationCounter';
import { Disclosure } from '@/shared/components/Disclosure';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { Select } from '@/shared/components/Select';
import { TextLink } from '@/shared/components/TextLink';
import { FormAlert } from '@/shared/forms/FormAlert';
import { accountCashPath } from '@/shared/config/paths';
import {
  type CounterDenomination,
  denominationKey,
  sortDenominations,
} from '@/shared/finance/cashCount';
import { invalidateFinance } from '@/shared/finance/keys';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cashDrawerApi, useDenominations, useDrawer, useEnvelopeBoard } from '../api';
import { DrawerQueryState, DrawerSkeleton } from '../components/DrawerStates';
import { CountResult } from '../components/CountResult';
import { cashDrawerErrorMessage } from '../errors';
import { cashDrawerKeys } from '../keys';
import type { CashCount, Denomination } from '../types';

/**
 * Count cash (§7.3 A): a notes-and-coins counter with a live total, then
 * the result compared with the tracked balance and the resolve flow. One
 * envelope can be counted instead of the whole drawer (?envelope=<id>).
 */
export function CashCountPage() {
  const { t } = useI18n();
  useDocumentTitle(t('cashDrawer.count.documentTitle'));
  const { accountId = '' } = useParams();
  const drawer = useDrawer(accountId);
  if (!drawer.isSuccess) {
    return (
      <DrawerQueryState
        accountId={accountId}
        isPending={drawer.isPending}
        error={drawer.error}
        retrying={drawer.isFetching}
        onRetry={() => {
          void drawer.refetch();
        }}
      />
    );
  }
  return (
    <CountFlow
      accountId={accountId}
      accountName={drawer.data.account_name}
      currency={drawer.data.currency}
      active={drawer.data.status === 'active'}
    />
  );
}

function CountFlow({
  accountId,
  accountName,
  currency,
  active,
}: {
  accountId: string;
  accountName: string;
  currency: string;
  active: boolean;
}) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const announce = useAnnounce();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const [searchParams, setSearchParams] = useSearchParams();
  const envelopeId = searchParams.get('envelope') ?? '';
  const denominations = useDenominations(currency);
  const board = useEnvelopeBoard(accountId);
  const [quantities, setQuantities] = useState<Record<string, number>>({});
  const [added, setAdded] = useState<CounterDenomination[]>([]);
  const [count, setCount] = useState<CashCount | null>(null);
  const [error, setError] = useState<string | null>(null);

  const exponent = denominations.data?.exponent ?? 2;
  const visible = useMemo(() => {
    const fromServer = (denominations.data?.denominations ?? [])
      .filter((d: Denomination) => !d.hidden)
      .map((d: Denomination) => ({ kind: d.kind, value: d.value.amount }));
    const keys = new Set(fromServer.map(denominationKey));
    return sortDenominations(
      [...fromServer, ...added.filter((d) => !keys.has(denominationKey(d)))],
      exponent,
    );
  }, [denominations.data, added, exponent]);

  const [addFailure, setAddFailure] = useState<{
    denomination: CounterDenomination;
    reason: string;
  } | null>(null);
  const saveAdded = useMutation({
    mutationFn: (d: CounterDenomination) => {
      const saved = denominations.data?.denominations ?? [];
      const savedKeys = new Set(
        saved.map((x) => denominationKey({ kind: x.kind, value: x.value.amount })),
      );
      // Everything added on this counter and not saved yet: a second add made
      // before the first one's save finished must not drop the first.
      const unsaved = new Map<string, CounterDenomination>();
      for (const x of [...added, d]) {
        if (!savedKeys.has(denominationKey(x))) unsaved.set(denominationKey(x), x);
      }
      return cashDrawerApi.saveDenominations(currency, {
        denominations: [
          ...saved
            .filter((x) => x.custom || x.hidden)
            .map((x) => ({ kind: x.kind, value: x.value.amount, hidden: x.hidden })),
          ...[...unsaved.values()].map((x) => ({ kind: x.kind, value: x.value })),
        ],
      });
    },
    onSuccess: (set) => {
      setAddFailure(null);
      queryClient.setQueryData(cashDrawerKeys.denominations(currency), set);
    },
    onError: (e, d) => {
      // The denomination stays on this counter; say it was not remembered.
      setAddFailure({ denomination: d, reason: cashDrawerErrorMessage(e, t, formatLocale) });
    },
  });

  const create = useMutation({
    mutationFn: () =>
      cashDrawerApi.count(
        accountId,
        {
          ...(envelopeId ? { envelope_id: envelopeId } : {}),
          lines: visible
            .map((d) => ({
              kind: d.kind,
              value: d.value,
              quantity: quantities[denominationKey(d)] ?? 0,
            }))
            .filter((line) => line.quantity > 0),
        },
        idempotency.key,
      ),
    onSuccess: (result) => {
      idempotency.renew();
      setCount(result);
      announce(
        result.status === 'matched'
          ? t('cashDrawer.result.matchedTitle')
          : t('cashDrawer.result.differenceAnnounce'),
      );
      haptic(result.status === 'matched' ? 30 : [20, 40, 20]);
      void invalidateFinance(queryClient);
    },
    onError: (e) => {
      setError(cashDrawerErrorMessage(e, t, formatLocale));
    },
  });

  const envelopes = board.data?.envelopes.filter((e) => e.status === 'active') ?? [];
  const envelopeName = envelopes.find((e) => e.id === envelopeId)?.name;
  const back = (
    <p className="mb-2">
      <TextLink to={accountCashPath(accountId)}>
        <Icon name="arrow-left" className="me-1 inline size-4" />
        {t('cashDrawer.backToDrawer', { name: accountName })}
      </TextLink>
    </p>
  );

  if (count) {
    return (
      <>
        {back}
        <PageHeader title={t('cashDrawer.result.title', { name: accountName })} />
        <CountResult
          count={count}
          accountId={accountId}
          active={active}
          onChange={(next) => {
            setCount(next);
          }}
          onCountAgain={() => {
            setCount(null);
            setQuantities({});
          }}
        />
      </>
    );
  }

  return (
    <>
      {back}
      <PageHeader
        title={
          envelopeName
            ? t('cashDrawer.count.titleEnvelope', { name: envelopeName })
            : t('cashDrawer.count.title', { name: accountName })
        }
        description={t('cashDrawer.count.description')}
      />
      {!active ? (
        <Alert tone="warning" title={t('cashDrawer.inactive')} className="mb-4">
          {t('cashDrawer.inactiveBody')}
        </Alert>
      ) : null}
      {envelopes.length > 0 ? (
        <div className="mb-4 max-w-sm">
          <Select
            label={t('cashDrawer.count.what')}
            value={envelopeId}
            onChange={(event) => {
              const next = new URLSearchParams(searchParams);
              if (event.target.value) next.set('envelope', event.target.value);
              else next.delete('envelope');
              setSearchParams(next, { replace: true });
            }}
            options={[
              { value: '', label: t('cashDrawer.count.wholeDrawer') },
              ...envelopes.map((e) => ({ value: e.id, label: e.name })),
            ]}
          />
        </div>
      ) : null}
      <Card>
        {denominations.isPending ? (
          <DrawerSkeleton />
        ) : denominations.isError ? (
          <Alert tone="danger" title={t('cashDrawer.count.denominationsError')}>
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                void denominations.refetch();
              }}
            >
              {t('common.retry')}
            </Button>
          </Alert>
        ) : (
          <div className="space-y-5">
            {!denominations.data.has_defaults ? (
              <Alert tone="info" title={t('cashDrawer.count.noDefaults', { currency })}>
                {t('cashDrawer.count.noDefaultsBody')}
              </Alert>
            ) : null}
            <DenominationCounter
              label={t('cashDrawer.count.counterLabel', { name: envelopeName ?? accountName })}
              currency={currency}
              exponent={exponent}
              denominations={visible}
              quantities={quantities}
              onQuantityChange={(key, quantity) => {
                setQuantities((prev) => ({ ...prev, [key]: quantity }));
              }}
              onAddDenomination={(d) => {
                setAdded((prev) => [...prev, d]);
                setAddFailure(null);
                saveAdded.mutate(d);
              }}
            />
            {addFailure ? (
              <Alert
                tone="warning"
                live="assertive"
                title={t('cashDrawer.count.addSaveFailed', {
                  name: t(
                    addFailure.denomination.kind === 'note'
                      ? 'cashCounter.noteName'
                      : 'cashCounter.coinName',
                    { value: formatMoney({ amount: addFailure.denomination.value, currency }) },
                  ),
                })}
              >
                <p>{addFailure.reason}</p>
                <Button
                  size="sm"
                  variant="secondary"
                  loading={saveAdded.isPending}
                  onClick={() => {
                    saveAdded.mutate(addFailure.denomination);
                  }}
                >
                  {t('common.retry')}
                </Button>
              </Alert>
            ) : null}
            <Disclosure summary={t('cashDrawer.count.hiddenTitle')}>
              <HiddenDenominations currency={currency} all={denominations.data.denominations} />
            </Disclosure>
            <FormAlert message={error} />
            <div className="flex flex-wrap gap-3">
              <Button
                className="min-h-12 flex-1 sm:flex-none"
                loading={create.isPending}
                disabled={!active}
                onClick={() => {
                  setError(null);
                  create.mutate();
                }}
              >
                <Icon name="check" className="size-4" />
                {t('cashDrawer.count.done')}
              </Button>
              <Button
                variant="secondary"
                className="min-h-12"
                onClick={() => {
                  setQuantities({});
                }}
              >
                {t('cashDrawer.count.clear')}
              </Button>
            </div>
          </div>
        )}
      </Card>
    </>
  );
}

/** Shows or hides denominations on the counter (saved for this currency). */
function HiddenDenominations({
  currency,
  all,
}: {
  currency: string;
  all: readonly Denomination[];
}) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: (next: readonly Denomination[]) =>
      cashDrawerApi.saveDenominations(currency, {
        denominations: next
          .filter((d) => d.custom || d.hidden)
          .map((d) => ({ kind: d.kind, value: d.value.amount, hidden: d.hidden })),
      }),
    onSuccess: (set) => {
      setError(null);
      queryClient.setQueryData(cashDrawerKeys.denominations(currency), set);
    },
    onError: (e) => {
      setError(cashDrawerErrorMessage(e, t, formatLocale));
    },
  });
  return (
    <div className="space-y-2">
      <p className="text-sm text-fg-muted">{t('cashDrawer.count.hiddenHelp')}</p>
      <FormAlert message={error} />
      <ul className="grid gap-2 sm:grid-cols-2">
        {all.map((d) => {
          const name =
            d.kind === 'note'
              ? t('cashCounter.noteName', { value: formatMoney(d.value) })
              : t('cashCounter.coinName', { value: formatMoney(d.value) });
          return (
            <li key={`${d.kind}:${d.value.amount}`}>
              <label className="flex min-h-11 items-center gap-3">
                <input
                  type="checkbox"
                  className="size-5"
                  checked={!d.hidden}
                  disabled={save.isPending}
                  onChange={(event) => {
                    save.mutate(
                      all.map((x) => (x === d ? { ...x, hidden: !event.target.checked } : x)),
                    );
                  }}
                />
                <span>
                  {name}
                  {d.custom ? ` · ${t('cashDrawer.count.custom')}` : ''}
                </span>
              </label>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
