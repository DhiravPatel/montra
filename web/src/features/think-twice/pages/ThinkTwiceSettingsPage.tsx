import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { IconButton } from '@/shared/components/IconButton';
import { MoneyField } from '@/shared/components/MoneyField';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { currencyOptions, exponentFor, useCurrencies } from '@/shared/currency/api';
import { invalidateFinance } from '@/shared/finance/keys';
import { categoryOptions } from '@/shared/finance/options';
import { useCategories } from '@/shared/finance/reference';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalToInput, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { thinkTwiceApi, useThinkTwiceSettings } from '../api';
import { ThinkTwiceNav } from '../components/ThinkTwiceNav';
import { thinkTwiceErrorMessage, tierErrorMessages } from '../errors';
import { thinkTwiceKeys } from '../keys';
import { isRegretCheckDays, REGRET_CHECK_DAYS } from '../labels';
import type {
  RegretCheckDays,
  WishlistCategoryWait,
  WishlistSettings,
  WishlistSettingsInput,
} from '../types';
import { formatWaitHours, MAX_WAIT_HOURS, waitChoices } from '../wait';

const MAX_TIERS = 8;

type Unit = 'hours' | 'days';

interface TierRow {
  key: number;
  min: string;
  wait: string;
  unit: Unit;
}

interface RowErrors {
  min?: string;
  wait?: string;
}

let rowKey = 0;

function toRows(settings: WishlistSettings, locale: string): TierRow[] {
  return settings.tiers.map((tier) => {
    rowKey += 1;
    const days = tier.wait_hours % 24 === 0;
    return {
      key: rowKey,
      min: decimalToInput(tier.min_amount.amount, locale),
      wait: String(days ? tier.wait_hours / 24 : tier.wait_hours),
      unit: days ? 'days' : 'hours',
    };
  });
}

function useSaveSettings() {
  const queryClient = useQueryClient();
  return (settings: WishlistSettings) => {
    queryClient.setQueryData(thinkTwiceKeys.settings(), settings);
    void invalidateFinance(queryClient);
  };
}

function RulesCard({
  settings,
  conflict,
  onConflict,
  onSaved,
}: {
  settings: WishlistSettings;
  /** The last save met a newer version (the page reloaded it, so this card is new). */
  conflict: boolean;
  onConflict: () => void;
  onSaved: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const currencies = useCurrencies();
  const saved = useSaveSettings();
  const [currency, setCurrency] = useState(settings.currency);
  const [rows, setRows] = useState(() => toRows(settings, formatLocale));
  const [days, setDays] = useState<RegretCheckDays>(settings.regret_check_days);
  const [purchaseAlerts, setPurchaseAlerts] = useState(settings.purchase_match_alerts);
  const [rowErrors, setRowErrors] = useState<Record<number, RowErrors>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: (body: WishlistSettingsInput) => thinkTwiceApi.updateSettings(body),
    onSuccess: saved,
  });

  const update = (key: number, change: Partial<TierRow>) => {
    setRows((current) => current.map((row) => (row.key === key ? { ...row, ...change } : row)));
  };

  const submit = () => {
    if (save.isPending) return;
    setFormError(null);
    const exponent = exponentFor(currencies.data, currency);
    const errors: Record<number, RowErrors> = {};
    const tiers: WishlistSettingsInput['tiers'] = [];
    rows.forEach((row, index) => {
      const problems: RowErrors = {};
      let min = '0';
      if (index > 0) {
        const exact = normalizeDecimalInput(row.min, formatLocale, { exponent });
        if (exact.ok) min = exact.value;
        else problems.min = decimalIssueMessage(exact.issue, t, currency, exponent);
      }
      const count = /^\d{1,4}$/.test(row.wait.trim()) ? Number(row.wait.trim()) : 0;
      const hours = row.unit === 'days' ? count * 24 : count;
      if (hours < 1 || hours > MAX_WAIT_HOURS) problems.wait = t('thinkTwice.settings.waitRange');
      if (problems.min || problems.wait) errors[row.key] = problems;
      tiers.push({ min_amount: min, wait_hours: hours });
    });
    setRowErrors(errors);
    if (Object.keys(errors).length > 0) return;
    save.mutate(
      {
        version: settings.version,
        currency,
        tiers,
        regret_check_days: days,
        purchase_match_alerts: purchaseAlerts,
      },
      {
        onSuccess: () => {
          onSaved();
          toast.show({ tone: 'success', title: t('thinkTwice.settings.saved') });
        },
        onError: (failure) => {
          const tierProblems = tierErrorMessages(failure, t);
          if (tierProblems.length > 0) setFormError(tierProblems.join(' '));
          else if (hasErrorCode(failure, 'VERSION_CONFLICT')) {
            // Reload the rules; the page keeps saying why the form changed.
            setFormError(t('thinkTwice.settings.conflict'));
            onConflict();
          } else setFormError(thinkTwiceErrorMessage(failure, t));
        },
      },
    );
  };

  return (
    <Card
      title={t('thinkTwice.settings.rulesTitle')}
      description={t('thinkTwice.settings.rulesDescription')}
    >
      <form
        noValidate
        className="space-y-6"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <FormAlert message={formError ?? (conflict ? t('thinkTwice.settings.conflict') : null)} />
        <Select
          label={t('thinkTwice.settings.currency')}
          help={t('thinkTwice.settings.currencyHelp')}
          className="sm:max-w-xs"
          options={currencyOptions(currencies.data, formatLocale, settings.currency)}
          value={currency}
          onChange={(event) => {
            setCurrency(event.target.value);
          }}
        />
        <fieldset className="space-y-4">
          <legend className="text-sm font-semibold text-fg">
            {t('thinkTwice.settings.tiers')}
          </legend>
          <ol className="space-y-4">
            {rows.map((row, index) => {
              const number = index + 1;
              const errors = rowErrors[row.key] ?? {};
              return (
                <li
                  key={row.key}
                  className="grid items-start gap-3 rounded-lg bg-surface-muted p-4 sm:grid-cols-[1fr_8rem_8rem_auto]"
                >
                  {index === 0 ? (
                    <MoneyField
                      label={t('thinkTwice.settings.tierFrom', { index: number })}
                      currency={currency}
                      value="0"
                      readOnly
                      help={t('thinkTwice.settings.firstTier')}
                    />
                  ) : (
                    <MoneyField
                      label={t('thinkTwice.settings.tierFrom', { index: number })}
                      currency={currency}
                      value={row.min}
                      error={errors.min}
                      onChange={(event) => {
                        update(row.key, { min: event.target.value });
                      }}
                    />
                  )}
                  <TextField
                    label={t('thinkTwice.settings.tierWait', { index: number })}
                    inputMode="numeric"
                    maxLength={4}
                    autoComplete="off"
                    value={row.wait}
                    error={errors.wait}
                    onChange={(event) => {
                      update(row.key, { wait: event.target.value });
                    }}
                  />
                  <Select
                    label={t('thinkTwice.settings.tierUnit', { index: number })}
                    value={row.unit}
                    options={[
                      { value: 'days', label: t('thinkTwice.settings.unitDays') },
                      { value: 'hours', label: t('thinkTwice.settings.unitHours') },
                    ]}
                    onChange={(event) => {
                      update(row.key, { unit: event.target.value === 'hours' ? 'hours' : 'days' });
                    }}
                  />
                  {index > 0 ? (
                    <IconButton
                      icon="trash"
                      label={t('thinkTwice.settings.removeTier', { index: number })}
                      className="sm:mt-7"
                      onClick={() => {
                        setRows((current) => current.filter((item) => item.key !== row.key));
                      }}
                    />
                  ) : (
                    <span aria-hidden="true" />
                  )}
                </li>
              );
            })}
          </ol>
          {rows.length < MAX_TIERS ? (
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                rowKey += 1;
                setRows((current) => [
                  ...current,
                  { key: rowKey, min: '', wait: '', unit: 'days' },
                ]);
              }}
            >
              <Icon name="plus" className="size-4" />
              {t('thinkTwice.settings.addTier')}
            </Button>
          ) : null}
          <p className="text-sm text-fg-muted">{t('thinkTwice.settings.tiersHelp')}</p>
        </fieldset>
        <RadioGroup
          legend={t('thinkTwice.settings.regretDays')}
          help={t('thinkTwice.settings.regretDaysHelp')}
          value={String(days)}
          onChange={(value) => {
            const next = Number(value);
            if (isRegretCheckDays(next)) setDays(next);
          }}
          options={REGRET_CHECK_DAYS.map((value) => ({
            value: String(value),
            label: t('thinkTwice.wait.days', { count: value }),
          }))}
        />
        <p className="text-sm text-fg-muted">{t('thinkTwice.settings.existingKeep')}</p>
        <Checkbox
          label={t('thinkTwice.settings.purchaseAlerts')}
          description={t('thinkTwice.settings.purchaseAlertsHelp')}
          checked={purchaseAlerts}
          onChange={(event) => {
            setPurchaseAlerts(event.target.checked);
          }}
        />
        <div className="flex justify-end">
          <Button type="submit" loading={save.isPending}>
            {t('thinkTwice.settings.save')}
          </Button>
        </div>
      </form>
    </Card>
  );
}

function CategoryWaitsCard({ settings }: { settings: WishlistSettings }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const categories = useCategories();
  const saved = useSaveSettings();
  const [categoryId, setCategoryId] = useState('');
  const [hours, setHours] = useState('168');
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const [removing, setRemoving] = useState<WishlistCategoryWait | null>(null);
  const [removeError, setRemoveError] = useState<string | null>(null);
  const set = useMutation({
    mutationFn: (input: { categoryId: string; hours: number }) =>
      thinkTwiceApi.setCategoryWait(input.categoryId, {
        min_wait_hours: input.hours,
        source: 'manual',
      }),
    onSuccess: saved,
  });
  const remove = useMutation({
    mutationFn: (id: string) => thinkTwiceApi.deleteCategoryWait(id),
    onSuccess: saved,
  });

  const choices = categoryOptions(
    categories.data ?? [],
    t,
    formatLocale,
    (category) => category.kind !== 'income' && category.status === 'active',
  );

  return (
    <Card
      title={t('thinkTwice.settings.categoryTitle')}
      description={t('thinkTwice.settings.categoryDescription')}
    >
      <div className="space-y-6">
        {settings.category_waits.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('thinkTwice.settings.categoryEmpty')}</p>
        ) : (
          <ul className="divide-y divide-line">
            {settings.category_waits.map((override) => (
              <li
                key={override.category_id}
                className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0"
              >
                <div className="min-w-0">
                  <p className="font-semibold text-fg">{override.category_name}</p>
                  <p className="text-sm text-fg-muted">
                    {t('thinkTwice.settings.atLeast', {
                      wait: formatWaitHours(t, override.min_wait_hours),
                    })}
                    {override.source === 'regret_suggestion'
                      ? ` · ${t('thinkTwice.settings.fromSuggestion')}`
                      : ''}
                  </p>
                </div>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={t('thinkTwice.settings.removeOverrideNamed', {
                    category: override.category_name,
                  })}
                  onClick={() => {
                    setRemoveError(null);
                    setRemoving(override);
                  }}
                >
                  <Icon name="trash" className="size-4" />
                  {t('thinkTwice.settings.removeOverride')}
                </Button>
              </li>
            ))}
          </ul>
        )}
        <form
          noValidate
          className="space-y-4 border-t border-line pt-5"
          onSubmit={(event) => {
            event.preventDefault();
            if (set.isPending) return;
            if (!categoryId) {
              setFieldError(t('thinkTwice.settings.categoryRequired'));
              return;
            }
            setFieldError(undefined);
            setError(null);
            set.mutate(
              { categoryId, hours: Number(hours) },
              {
                onSuccess: () => {
                  toast.show({ tone: 'success', title: t('thinkTwice.settings.overrideSaved') });
                  setCategoryId('');
                },
                onError: (failure) => {
                  setError(thinkTwiceErrorMessage(failure, t));
                },
              },
            );
          }}
        >
          <h3 className="text-sm font-semibold text-fg">{t('thinkTwice.settings.addOverride')}</h3>
          {error ? (
            <Alert tone="danger" live="assertive">
              {error}
            </Alert>
          ) : null}
          {categories.isError ? (
            <p role="alert" className="text-sm text-danger">
              {t('thinkTwice.form.categoriesError')}
            </p>
          ) : null}
          <div className="grid gap-4 sm:grid-cols-2">
            <Select
              label={t('thinkTwice.settings.category')}
              placeholder={t('thinkTwice.settings.categoryChoose')}
              options={choices}
              value={categoryId}
              error={fieldError}
              disabled={categories.isPending}
              onChange={(event) => {
                setCategoryId(event.target.value);
              }}
            />
            <Select
              label={t('thinkTwice.settings.minimumWait')}
              options={waitChoices().map((value) => ({
                value: String(value),
                label: formatWaitHours(t, value),
              }))}
              value={hours}
              onChange={(event) => {
                setHours(event.target.value);
              }}
            />
          </div>
          <Button type="submit" variant="secondary" loading={set.isPending}>
            {t('thinkTwice.settings.saveOverride')}
          </Button>
        </form>
      </div>
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title={t('thinkTwice.settings.removeTitle')}
        description={t('thinkTwice.settings.removeBody', {
          category: removing?.category_name ?? '',
        })}
        confirmLabel={t('thinkTwice.settings.removeOverride')}
        pending={remove.isPending}
        error={removeError}
        onConfirm={() => {
          if (!removing || remove.isPending) return;
          setRemoveError(null);
          remove.mutate(removing.category_id, {
            onSuccess: () => {
              toast.show({ tone: 'success', title: t('thinkTwice.settings.overrideRemoved') });
              setRemoving(null);
            },
            onError: (failure) => {
              setRemoveError(thinkTwiceErrorMessage(failure, t));
            },
          });
        }}
      />
    </Card>
  );
}

/** Cooling-off rules: price tiers, the regret-check delay and category minimums (spec §4.4). */
export function ThinkTwiceSettingsPage() {
  const { t } = useI18n();
  useDocumentTitle(t('thinkTwice.settings.title'));
  const queryClient = useQueryClient();
  const settings = useThinkTwiceSettings();
  const [conflict, setConflict] = useState(false);
  const currencies = useCurrencies();

  let content;
  if (settings.isPending || currencies.isPending) {
    content = <LoadingState label={t('thinkTwice.settings.loading')} />;
  } else if (settings.isError) {
    content = hasErrorCode(settings.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('thinkTwice.settings.error')}
        error={settings.error}
        retrying={settings.isFetching}
        onRetry={() => {
          void settings.refetch();
        }}
      />
    );
  } else {
    content = (
      <div className="space-y-6">
        {/* Remount with the saved values after each save (new version). */}
        <RulesCard
          key={settings.data.version}
          settings={settings.data}
          conflict={conflict}
          onConflict={() => {
            setConflict(true);
            void queryClient.invalidateQueries({ queryKey: thinkTwiceKeys.settings() });
          }}
          onSaved={() => {
            setConflict(false);
          }}
        />
        <CategoryWaitsCard settings={settings.data} />
      </div>
    );
  }

  return (
    <>
      <PageHeader
        title={t('thinkTwice.settings.title')}
        description={t('thinkTwice.settings.description')}
      />
      <ThinkTwiceNav />
      {content}
    </>
  );
}
