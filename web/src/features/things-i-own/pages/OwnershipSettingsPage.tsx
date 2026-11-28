import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { MoneyField } from '@/shared/components/MoneyField';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { currencyOptions, exponentFor, useCurrencies } from '@/shared/currency/api';
import { categoryOptions } from '@/shared/finance/options';
import { useCategories } from '@/shared/finance/reference';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalToInput, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { ownedApi, useOwnershipSettings } from '../api';
import { ThingsNav } from '../components/ThingsNav';
import { ownedErrorMessage } from '../errors';
import { ownedKeys } from '../keys';
import type { OwnershipSettings, OwnershipSettingsInput } from '../types';

type Rule = OwnershipSettings['category_rule'];
const MAX_CATEGORIES = 50;

function SettingsForm({
  settings,
  conflict,
  onConflict,
}: {
  settings: OwnershipSettings;
  /** The last save met a newer version (kept by the page: the form remounts on reload). */
  conflict: boolean;
  onConflict: (conflict: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const currencies = useCurrencies();
  const categories = useCategories();
  const [enabled, setEnabled] = useState(settings.prompt_enabled);
  const [currency, setCurrency] = useState(settings.prompt_threshold.currency);
  const [threshold, setThreshold] = useState(
    decimalToInput(settings.prompt_threshold.amount, formatLocale),
  );
  const [rule, setRule] = useState<Rule>(settings.category_rule);
  const [chosen, setChosen] = useState<Set<string>>(() => new Set(settings.category_ids));
  const [thresholdError, setThresholdError] = useState<string | undefined>();
  const [categoriesError, setCategoriesError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const mutation = useMutation({
    mutationFn: (body: OwnershipSettingsInput) => ownedApi.updateSettings(body),
    onSuccess: (saved) => {
      queryClient.setQueryData(ownedKeys.settings(), saved);
    },
  });
  const exponent = exponentFor(currencies.data, currency);
  const options = categoryOptions(
    categories.data ?? [],
    t,
    formatLocale,
    (category) => category.kind !== 'income' && category.status === 'active',
  );

  const submit = () => {
    if (mutation.isPending) return;
    setError(null);
    const parsed = normalizeDecimalInput(threshold, formatLocale, { exponent, allowZero: true });
    setThresholdError(
      parsed.ok ? undefined : decimalIssueMessage(parsed.issue, t, currency, exponent),
    );
    const ids = [...chosen];
    const needsCategories = rule === 'chosen' && ids.length === 0;
    setCategoriesError(needsCategories ? t('thingsIOwn.settings.categoriesRequired') : undefined);
    if (!parsed.ok || needsCategories) return;
    mutation.mutate(
      {
        version: settings.version,
        prompt_enabled: enabled,
        prompt_threshold: parsed.value,
        prompt_currency: currency,
        category_rule: rule,
        ...(rule === 'chosen' ? { category_ids: ids } : {}),
      },
      {
        onSuccess: () => {
          onConflict(false);
          toast.show({ tone: 'success', title: t('thingsIOwn.settings.saved') });
        },
        onError: (failure) => {
          if (hasErrorCode(failure, 'VERSION_CONFLICT')) {
            onConflict(true);
            void queryClient.invalidateQueries({ queryKey: ownedKeys.settings() });
            return;
          }
          setError(ownedErrorMessage(failure, t));
        },
      },
    );
  };

  return (
    <form
      noValidate
      className="space-y-6"
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
    >
      {conflict ? (
        <Alert tone="warning" live="assertive" title={t('finance.conflict.title')}>
          {t('thingsIOwn.settings.changedElsewhere')}
        </Alert>
      ) : null}
      <FormAlert message={error} />
      <Checkbox
        label={t('thingsIOwn.settings.enabled')}
        description={t('thingsIOwn.settings.enabledHelp')}
        checked={enabled}
        onChange={(event) => {
          setEnabled(event.target.checked);
        }}
      />
      <fieldset className="space-y-4" disabled={!enabled}>
        <legend className="text-sm font-semibold text-fg">{t('thingsIOwn.settings.when')}</legend>
        <div className="grid gap-4 sm:grid-cols-2">
          <Select
            label={t('thingsIOwn.settings.currency')}
            options={currencyOptions(
              currencies.data,
              formatLocale,
              settings.prompt_threshold.currency,
            )}
            help={t('thingsIOwn.settings.currencyHelp')}
            value={currency}
            onChange={(event) => {
              setCurrency(event.target.value);
            }}
          />
          <MoneyField
            label={t('thingsIOwn.settings.threshold')}
            currency={currency}
            help={t('thingsIOwn.settings.thresholdHelp')}
            value={threshold}
            error={thresholdError}
            onChange={(event) => {
              setThreshold(event.target.value);
            }}
          />
        </div>
        <RadioGroup<Rule>
          legend={t('thingsIOwn.settings.rule')}
          variant="cards"
          value={rule}
          onChange={setRule}
          options={[
            {
              value: 'default_names',
              label: t('thingsIOwn.settings.ruleDefault'),
              description: t('thingsIOwn.settings.ruleDefaultHelp', {
                names: settings.default_categories.join(', '),
              }),
            },
            {
              value: 'chosen',
              label: t('thingsIOwn.settings.ruleChosen'),
              description: t('thingsIOwn.settings.ruleChosenHelp'),
            },
          ]}
        />
        {rule === 'chosen' ? (
          <fieldset className="space-y-2">
            <legend className="text-sm font-medium text-fg">
              {t('thingsIOwn.settings.categories')}
            </legend>
            {categories.isPending ? (
              <LoadingState label={t('common.loading')} />
            ) : categories.isError ? (
              <ErrorState
                title={t('thingsIOwn.form.categoriesError')}
                error={categories.error}
                retrying={categories.isFetching}
                onRetry={() => {
                  void categories.refetch();
                }}
              />
            ) : options.length === 0 ? (
              <p className="text-sm text-fg-muted">{t('thingsIOwn.settings.noCategories')}</p>
            ) : (
              <div className="grid max-h-80 gap-1 overflow-y-auto sm:grid-cols-2">
                {options.map((option) => (
                  <Checkbox
                    key={option.value}
                    label={option.label}
                    checked={chosen.has(option.value)}
                    disabled={!chosen.has(option.value) && chosen.size >= MAX_CATEGORIES}
                    onChange={(event) => {
                      setChosen((current) => {
                        const next = new Set(current);
                        if (event.target.checked) next.add(option.value);
                        else next.delete(option.value);
                        return next;
                      });
                    }}
                  />
                ))}
              </div>
            )}
            {categoriesError ? (
              <p role="alert" className="text-sm text-danger">
                {categoriesError}
              </p>
            ) : null}
          </fieldset>
        ) : null}
      </fieldset>
      <div className="flex justify-end">
        <Button type="submit" loading={mutation.isPending}>
          {t('common.save')}
        </Button>
      </div>
    </form>
  );
}

/** "Track warranty?" on large purchases: on or off, the amount and the categories (spec §5.4 A). */
export function OwnershipSettingsPage() {
  const { t } = useI18n();
  useDocumentTitle(t('thingsIOwn.settings.title'));
  const settings = useOwnershipSettings();
  const [conflict, setConflict] = useState(false);
  let content;
  if (settings.isPending) content = <LoadingState label={t('thingsIOwn.settings.loading')} />;
  else if (settings.isError) {
    content = hasErrorCode(settings.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('thingsIOwn.settings.error')}
        error={settings.error}
        retrying={settings.isFetching}
        onRetry={() => {
          void settings.refetch();
        }}
      />
    );
  } else {
    content = (
      <Card
        title={t('thingsIOwn.settings.promptTitle')}
        description={t('thingsIOwn.settings.promptHelp')}
      >
        <SettingsForm
          key={settings.data.version}
          settings={settings.data}
          conflict={conflict}
          onConflict={setConflict}
        />
      </Card>
    );
  }
  return (
    <>
      <PageHeader
        title={t('thingsIOwn.settings.title')}
        description={t('thingsIOwn.settings.description')}
      />
      <ThingsNav />
      {content}
    </>
  );
}
