import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { MoneyField } from '@/shared/components/MoneyField';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths } from '@/shared/config/paths';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { accountLabel } from '@/shared/finance/labels';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalToInput, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { forecastApi, useForecastSettings } from '../api';
import { ForecastNav } from '../components/ForecastNav';
import { forecastErrorMessage, forecastFieldErrors } from '../errors';
import { forecastKeys } from '../keys';
import {
  HORIZONS,
  type ForecastAccountSettingInput,
  type ForecastSettings,
  type ForecastSettingsInput,
  type HorizonDays,
} from '../types';

interface AccountDraft {
  spending: boolean;
  buffer: string;
  isDefault: boolean;
}

function SettingsForm({
  settings,
  onStale,
}: {
  settings: ForecastSettings;
  onStale: (message: string | null) => void;
}) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const currencies = useCurrencies();
  const [horizon, setHorizon] = useState<HorizonDays>(settings.horizon_days);
  const [includePending, setIncludePending] = useState(settings.include_pending);
  const [alertLow, setAlertLow] = useState(settings.alert_low_balance);
  const [alertPlanned, setAlertPlanned] = useState(settings.alert_planned_overdue);
  const [drafts, setDrafts] = useState<Record<string, AccountDraft>>(() =>
    Object.fromEntries(
      settings.accounts.map((account) => [
        account.account_id,
        {
          spending: account.spending,
          buffer: /[1-9]/.test(account.buffer.amount)
            ? decimalToInput(account.buffer.amount, formatLocale)
            : '',
          isDefault: account.default_for_unassigned,
        },
      ]),
    ),
  );
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: (body: ForecastSettingsInput) => forecastApi.saveSettings(body),
    onSuccess: (saved) => {
      queryClient.setQueryData(forecastKeys.settings(), saved);
      void queryClient.invalidateQueries({ queryKey: forecastKeys.all });
    },
  });

  function update(id: string, change: Partial<AccountDraft>) {
    setDrafts((current) => {
      const next = { ...current };
      const base = next[id] ?? { spending: false, buffer: '', isDefault: false };
      next[id] = { ...base, ...change };
      // At most one default account per currency: choosing one clears the others.
      if (change.isDefault) {
        const currency = settings.accounts.find((a) => a.account_id === id)?.currency;
        for (const other of settings.accounts) {
          const draft = next[other.account_id];
          if (other.account_id !== id && other.currency === currency && draft?.isDefault) {
            next[other.account_id] = { ...draft, isDefault: false };
          }
        }
      }
      return next;
    });
  }

  function submit(event: { preventDefault: () => void }) {
    event.preventDefault();
    setErrors({});
    setFormError(null);
    const fieldErrors: Record<string, string> = {};
    const accounts: ForecastAccountSettingInput[] = [];
    for (const account of settings.accounts) {
      if (account.is_liability) continue;
      const draft = drafts[account.account_id];
      if (!draft) continue;
      let buffer = '';
      if (draft.buffer.trim()) {
        const exponent = exponentFor(currencies.data, account.currency);
        const parsed = normalizeDecimalInput(draft.buffer, formatLocale, {
          exponent,
          allowZero: true,
        });
        if (!parsed.ok) {
          fieldErrors[account.account_id] = decimalIssueMessage(
            parsed.issue,
            t,
            account.currency,
            exponent,
          );
          continue;
        }
        buffer = /[1-9]/.test(parsed.value) ? parsed.value : '';
      }
      // The list replaces the saved one: every spending, buffered or default account.
      if (draft.spending || buffer || draft.isDefault) {
        accounts.push({
          account_id: account.account_id,
          ...(draft.spending ? { spending: true } : {}),
          ...(buffer ? { buffer } : {}),
          ...(draft.isDefault ? { default_for_unassigned: true } : {}),
        });
      }
    }
    if (Object.keys(fieldErrors).length > 0) {
      setErrors(fieldErrors);
      return;
    }
    save.mutate(
      {
        horizon_days: horizon,
        include_pending: includePending,
        alert_low_balance: alertLow,
        alert_planned_overdue: alertPlanned,
        accounts,
        version: settings.version,
      },
      {
        onSuccess: () => {
          onStale(null);
          toast.show({ tone: 'success', title: t('forecast.settings.saved') });
        },
        onError: (error) => {
          if (hasErrorCode(error, 'VERSION_CONFLICT')) {
            // Saved somewhere else: reload what is saved now and say so.
            onStale(forecastErrorMessage(error, t, formatLocale));
            void queryClient.invalidateQueries({ queryKey: forecastKeys.settings() });
            return;
          }
          // accounts[i].buffer → the account's id.
          const byField = forecastFieldErrors(error, t, formatLocale);
          const mapped: Record<string, string> = {};
          for (const [field, message] of Object.entries(byField)) {
            const index = /^accounts\[(\d+)\]/.exec(field)?.[1];
            const id = index === undefined ? undefined : accounts[Number(index)]?.account_id;
            if (id) mapped[id] = message;
          }
          setErrors(mapped);
          setFormError(forecastErrorMessage(error, t, formatLocale));
        },
      },
    );
  }

  return (
    <form noValidate onSubmit={submit} className="space-y-6">
      <FormAlert message={formError} />
      {settings.spending_source === 'default' ? (
        <Alert tone="info">{t('forecast.settings.defaultSource')}</Alert>
      ) : null}
      <Card title={t('forecast.settings.forecastTitle')}>
        <div className="space-y-4">
          <RadioGroup
            legend={t('forecast.horizon.label')}
            variant="segmented"
            value={String(horizon) as `${HorizonDays}`}
            onChange={(value) => {
              setHorizon(Number(value) as HorizonDays);
            }}
            options={HORIZONS.map((days) => ({
              value: String(days) as `${HorizonDays}`,
              label: t('forecast.horizon.days', { count: days }),
            }))}
          />
          <Checkbox
            label={t('forecast.pending.label')}
            description={t('forecast.settings.pendingHelp')}
            checked={includePending}
            onChange={(event) => {
              setIncludePending(event.target.checked);
            }}
          />
        </div>
      </Card>
      <Card
        title={t('forecast.settings.accountsTitle')}
        description={t('forecast.settings.accountsHelp')}
      >
        <ul className="divide-y divide-line">
          {settings.accounts.map((account) => {
            const draft = drafts[account.account_id] ?? {
              spending: false,
              buffer: '',
              isDefault: false,
            };
            const disabled = account.is_liability;
            return (
              <li
                key={account.account_id}
                className="space-y-3 py-4"
                data-testid="settings-account"
              >
                <fieldset className="space-y-3" disabled={disabled}>
                  <legend className="font-semibold break-words">
                    {account.name}{' '}
                    <span className="font-normal text-fg-muted">
                      · {t(accountLabel(account))} · {account.currency}
                    </span>
                  </legend>
                  {disabled ? (
                    <p className="text-sm text-fg-muted">{t('forecast.settings.liability')}</p>
                  ) : null}
                  <div className="grid gap-4 sm:grid-cols-2">
                    <div className="space-y-3">
                      <Checkbox
                        label={t('forecast.settings.spending')}
                        description={t('forecast.settings.spendingHelp')}
                        checked={!disabled && draft.spending}
                        onChange={(event) => {
                          update(account.account_id, { spending: event.target.checked });
                        }}
                      />
                      <Checkbox
                        label={t('forecast.settings.default', { currency: account.currency })}
                        description={t('forecast.settings.defaultHelp')}
                        checked={!disabled && draft.isDefault}
                        onChange={(event) => {
                          update(account.account_id, { isDefault: event.target.checked });
                        }}
                      />
                    </div>
                    <MoneyField
                      label={t('forecast.settings.buffer', { name: account.name })}
                      help={t('forecast.settings.bufferHelp')}
                      optional
                      currency={account.currency}
                      value={disabled ? '' : draft.buffer}
                      error={errors[account.account_id]}
                      onChange={(event) => {
                        update(account.account_id, { buffer: event.target.value });
                      }}
                    />
                  </div>
                </fieldset>
              </li>
            );
          })}
        </ul>
      </Card>
      <Card
        title={t('forecast.settings.alertsTitle')}
        description={t('forecast.settings.alertsHelp')}
      >
        <div className="space-y-4">
          <Checkbox
            label={t('forecast.settings.alertLow')}
            description={t('forecast.settings.alertLowText')}
            checked={alertLow}
            onChange={(event) => {
              setAlertLow(event.target.checked);
            }}
          />
          <Checkbox
            label={t('forecast.settings.alertPlanned')}
            description={t('forecast.settings.alertPlannedText')}
            checked={alertPlanned}
            onChange={(event) => {
              setAlertPlanned(event.target.checked);
            }}
          />
        </div>
      </Card>
      <div>
        <Button type="submit" loading={save.isPending}>
          {t('forecast.settings.save')}
        </Button>
      </div>
    </form>
  );
}

/**
 * Forecast settings (WAVE4 §1): horizon, include pending, spending
 * accounts, buffers and the default account per currency (cards and loans
 * shown but disabled), and the two alerts (off by default).
 */
export function ForecastSettingsPage() {
  const { t } = useI18n();
  useDocumentTitle(t('forecast.settings.title'));
  const settings = useForecastSettings();
  const [stale, setStale] = useState<string | null>(null);
  let body;
  if (settings.isPending) body = <LoadingState label={t('forecast.settings.loading')} />;
  else if (settings.isError) {
    body = hasErrorCode(settings.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('forecast.settings.error')}
        error={settings.error}
        retrying={settings.isFetching}
        onRetry={() => {
          void settings.refetch();
        }}
      />
    );
  } else if (settings.data.accounts.length === 0) {
    body = (
      <EmptyState
        titleAs="h2"
        icon="wallet"
        title={t('forecast.empty.title')}
        description={t('forecast.empty.body')}
        action={<ButtonLink to={paths.accounts}>{t('forecast.empty.action')}</ButtonLink>}
      />
    );
  } else {
    // Re-mounted after each save or reload, so the form shows what is saved.
    body = (
      <SettingsForm
        key={`${String(settings.data.version)}-${String(settings.dataUpdatedAt)}`}
        settings={settings.data}
        onStale={setStale}
      />
    );
  }
  return (
    <>
      <PageHeader
        title={t('forecast.settings.title')}
        description={t('forecast.settings.description')}
      />
      <ForecastNav />
      {stale ? (
        <div className="mb-6">
          <Alert tone="warning" live="assertive" title={t('forecast.reloaded')}>
            {stale}
          </Alert>
        </div>
      ) : null}
      {body}
    </>
  );
}
