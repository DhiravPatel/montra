import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalToInput, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { Translate } from '@/shared/i18n/types';
import { healthApi, useHealthSettings } from '../api';
import { HealthNav } from '../components/HealthNav';
import { healthErrorMessage, healthFieldErrors } from '../errors';
import { healthKeys } from '../keys';
import { coverKindLabel, formatPercentBP, measureName, thresholdsText } from '../labels';
import {
  MEASURE_KEYS,
  type CoverKind,
  type HealthSettings,
  type HealthSettingsInput,
  type HealthThresholdSet,
  type HealthThresholdsInput,
  type MeasureKey,
} from '../types';

type RatioKey =
  'savings_rate' | 'debt_load' | 'card_utilization' | 'budgets_kept' | 'bills_on_time';
const RATIO_KEYS: readonly RatioKey[] = [
  'savings_rate',
  'debt_load',
  'card_utilization',
  'budgets_kept',
  'bills_on_time',
];

/** One measure's threshold fields as typed (strings), and whether the person changed them. */
interface Draft {
  custom: boolean;
  good: string;
  attention: string;
  goodShare: string;
  required: CoverKind[];
}

function bpToInput(bp: number | null | undefined, locale: string): string {
  const v = bp ?? 0;
  const sign = v < 0 ? '-' : '';
  const abs = Math.abs(v);
  return decimalToInput(
    `${sign}${Math.trunc(abs / 100)}.${String(abs % 100).padStart(2, '0')}`,
    locale,
  );
}

function draftFrom(key: MeasureKey, th: HealthThresholdSet, locale: string): Draft {
  const custom = !th.is_default;
  switch (key) {
    case 'cushion':
      return {
        custom,
        good: decimalToInput(th.good_months ?? '', locale),
        attention: decimalToInput(th.attention_months ?? '', locale),
        goodShare: '',
        required: [],
      };
    case 'cover_on_record':
      return { custom, good: '', attention: '', goodShare: '', required: [...(th.required ?? [])] };
    case 'records_up_to_date':
      return {
        custom,
        good: String(th.good_days ?? ''),
        attention: String(th.attention_days ?? ''),
        goodShare: bpToInput(th.good_uncategorized_bp, locale),
        required: [],
      };
    default:
      return {
        custom,
        good: bpToInput(th.good_bp, locale),
        attention: bpToInput(th.attention_bp, locale),
        goodShare: '',
        required: [],
      };
  }
}

/** A typed percentage ("30", "30.5", "-5") as basis points, or null. */
function percentToBP(value: string, locale: string, allowNegative: boolean): number | null {
  const parsed = normalizeDecimalInput(value, locale, {
    exponent: 2,
    allowZero: true,
    allowNegative,
  });
  if (!parsed.ok) return null;
  return Number(parsed.value.replace('.', ''));
}

function monthsValue(value: string, locale: string): string | null {
  const parsed = normalizeDecimalInput(value, locale, { exponent: 2, allowZero: true });
  return parsed.ok ? parsed.value : null;
}

function daysValue(value: string): number | null {
  return /^\d{1,3}$/.test(value.trim()) ? Number(value.trim()) : null;
}

/** Builds the thresholds body (only the measures the person changed) and field errors. */
function thresholdsBody(
  drafts: Readonly<Record<MeasureKey, Draft>>,
  t: Translate,
  locale: string,
): { body: HealthThresholdsInput; errors: Record<string, string> } {
  const body: HealthThresholdsInput = {};
  const errors: Record<string, string> = {};
  const invalid = t('healthCheck.settings.invalidNumber');
  const c = drafts.cushion;
  if (c.custom) {
    const good = monthsValue(c.good, locale);
    const attention = monthsValue(c.attention, locale);
    if (good === null) errors['thresholds.cushion.good_months'] = invalid;
    if (attention === null) errors['thresholds.cushion.attention_months'] = invalid;
    if (good !== null && attention !== null)
      body.cushion = { good_months: good, attention_months: attention };
  }
  for (const key of RATIO_KEYS) {
    const d = drafts[key];
    if (!d.custom) continue;
    const good = percentToBP(d.good, locale, key === 'savings_rate');
    const attention = percentToBP(d.attention, locale, key === 'savings_rate');
    if (good === null) errors[`thresholds.${key}.good_bp`] = invalid;
    if (attention === null) errors[`thresholds.${key}.attention_bp`] = invalid;
    if (good !== null && attention !== null) body[key] = { good_bp: good, attention_bp: attention };
  }
  const cover = drafts.cover_on_record;
  if (cover.custom) {
    if (cover.required.length === 0)
      errors['thresholds.cover_on_record.required'] = t(
        'healthCheck.errors.cover_required_invalid',
      );
    else body.cover_on_record = { required: cover.required };
  }
  const r = drafts.records_up_to_date;
  if (r.custom) {
    const goodDays = daysValue(r.good);
    const attentionDays = daysValue(r.attention);
    const share = percentToBP(r.goodShare, locale, false);
    if (goodDays === null) errors['thresholds.records_up_to_date.good_days'] = invalid;
    if (attentionDays === null) errors['thresholds.records_up_to_date.attention_days'] = invalid;
    if (share === null) errors['thresholds.records_up_to_date.good_uncategorized_bp'] = invalid;
    if (goodDays !== null && attentionDays !== null && share !== null) {
      body.records_up_to_date = {
        good_days: goodDays,
        attention_days: attentionDays,
        good_uncategorized_bp: share,
      };
    }
  }
  return { body, errors };
}

function ThresholdFields({
  measure,
  current,
  defaults,
  draft,
  errors,
  onChange,
  onReset,
}: {
  measure: MeasureKey;
  current: HealthThresholdSet;
  defaults: HealthThresholdSet;
  draft: Draft;
  errors: Readonly<Record<string, string>>;
  onChange: (change: Partial<Draft>) => void;
  onReset: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const name = t(measureName[measure]);
  const err = (field: string) => errors[`thresholds.${measure}.${field}`];
  const set = (change: Partial<Draft>) => {
    onChange({ ...change, custom: true });
  };
  let fields;
  if (measure === 'cover_on_record') {
    fields = (
      <div className="space-y-2">
        {(['health', 'life'] as const).map((kind) => (
          <Checkbox
            key={kind}
            label={t('healthCheck.settings.requireCover', { kind: t(coverKindLabel[kind]) })}
            checked={draft.required.includes(kind)}
            onChange={(event) => {
              set({
                required: event.target.checked
                  ? [...draft.required.filter((k) => k !== kind), kind]
                  : draft.required.filter((k) => k !== kind),
              });
            }}
          />
        ))}
        {err('required') ? <p className="text-sm text-danger">{err('required')}</p> : null}
      </div>
    );
  } else if (measure === 'records_up_to_date') {
    fields = (
      <div className="grid gap-4 sm:grid-cols-3">
        <TextField
          label={t('healthCheck.settings.goodDays', { name })}
          inputMode="numeric"
          value={draft.good}
          error={err('good_days')}
          onChange={(e) => {
            set({ good: e.target.value });
          }}
        />
        <TextField
          label={t('healthCheck.settings.goodShare', { name })}
          inputMode="decimal"
          value={draft.goodShare}
          error={err('good_uncategorized_bp')}
          onChange={(e) => {
            set({ goodShare: e.target.value });
          }}
        />
        <TextField
          label={t('healthCheck.settings.attentionDays', { name })}
          inputMode="numeric"
          value={draft.attention}
          error={err('attention_days')}
          onChange={(e) => {
            set({ attention: e.target.value });
          }}
        />
      </div>
    );
  } else {
    const months = measure === 'cushion';
    const lower = current.direction === 'lower_is_better';
    fields = (
      <div className="grid gap-4 sm:grid-cols-2">
        <TextField
          label={t(
            months
              ? 'healthCheck.settings.goodMonths'
              : lower
                ? 'healthCheck.settings.goodAtMost'
                : 'healthCheck.settings.goodAtLeast',
            { name },
          )}
          inputMode="decimal"
          value={draft.good}
          error={err(months ? 'good_months' : 'good_bp')}
          onChange={(e) => {
            set({ good: e.target.value });
          }}
        />
        <TextField
          label={t(
            months
              ? 'healthCheck.settings.attentionMonths'
              : lower
                ? 'healthCheck.settings.attentionAbove'
                : 'healthCheck.settings.attentionBelow',
            { name },
          )}
          inputMode="decimal"
          value={draft.attention}
          error={err(months ? 'attention_months' : 'attention_bp')}
          onChange={(e) => {
            set({ attention: e.target.value });
          }}
        />
      </div>
    );
  }
  return (
    <fieldset
      className="space-y-3 border-t border-line pt-4 first:border-t-0 first:pt-0"
      data-testid="threshold-fields"
    >
      <legend className="font-semibold text-fg">{name}</legend>
      <p className="text-sm text-fg-muted">
        {t('healthCheck.settings.ruleOfThumbIs', {
          text: thresholdsText(defaults, t, formatLocale),
        })}
      </p>
      {fields}
      {draft.custom ? (
        <Button variant="ghost" size="sm" onClick={onReset}>
          {t('healthCheck.settings.useRuleOfThumb', { name })}
        </Button>
      ) : (
        <p className="text-sm text-fg-muted">{t('healthCheck.settings.usingRuleOfThumb')}</p>
      )}
    </fieldset>
  );
}

function setOf(thresholds: HealthSettings['thresholds'], key: MeasureKey): HealthThresholdSet {
  return thresholds[key];
}

function SettingsForm({
  settings,
  onStale,
}: {
  settings: HealthSettings;
  onStale: (message: string | null) => void;
}) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [drafts, setDrafts] = useState<Record<MeasureKey, Draft>>(
    () =>
      Object.fromEntries(
        MEASURE_KEYS.map((key) => [
          key,
          draftFrom(key, setOf(settings.thresholds, key), formatLocale),
        ]),
      ) as Record<MeasureKey, Draft>,
  );
  const [liquidSource, setLiquidSource] = useState(settings.liquid_source);
  const [liquid, setLiquid] = useState<ReadonlySet<string>>(
    () =>
      new Set(
        settings.accounts.filter((a) => a.liquid && !a.is_liability).map((a) => a.account_id),
      ),
  );
  const [essential, setEssential] = useState<ReadonlySet<string>>(
    () => new Set(settings.categories.filter((c) => c.essential).map((c) => c.category_id)),
  );
  const [hidden, setHidden] = useState<ReadonlySet<MeasureKey>>(
    () => new Set(settings.hidden_measures),
  );
  const [notify, setNotify] = useState(settings.notify_monthly);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: (body: HealthSettingsInput) => healthApi.saveSettings(body),
    onSuccess: (saved) => {
      queryClient.setQueryData(healthKeys.settings(), saved);
      void queryClient.invalidateQueries({ queryKey: healthKeys.all });
    },
  });
  const toggle = <T,>(set: ReadonlySet<T>, value: T, on: boolean): ReadonlySet<T> => {
    const next = new Set(set);
    if (on) next.add(value);
    else next.delete(value);
    return next;
  };

  function submit(event: { preventDefault: () => void }) {
    event.preventDefault();
    setErrors({});
    setFormError(null);
    const { body: thresholds, errors: fieldErrors } = thresholdsBody(drafts, t, formatLocale);
    if (Object.keys(fieldErrors).length > 0) {
      setErrors(fieldErrors);
      setFormError(t('healthCheck.settings.fixErrors'));
      return;
    }
    const body: HealthSettingsInput = {
      thresholds,
      liquid_source: liquidSource,
      liquid_account_ids:
        liquidSource === 'chosen'
          ? settings.accounts.filter((a) => liquid.has(a.account_id)).map((a) => a.account_id)
          : [],
      essential_category_ids: settings.categories
        .filter((c) => essential.has(c.category_id))
        .map((c) => c.category_id),
      hidden_measures: MEASURE_KEYS.filter((k) => hidden.has(k)),
      notify_monthly: notify,
      version: settings.version,
    };
    save.mutate(body, {
      onSuccess: () => {
        onStale(null);
        toast.show({ tone: 'success', title: t('healthCheck.settings.saved') });
      },
      onError: (error) => {
        if (hasErrorCode(error, 'VERSION_CONFLICT')) {
          onStale(healthErrorMessage(error, t, formatLocale));
          void queryClient.invalidateQueries({ queryKey: healthKeys.settings() });
          return;
        }
        setErrors(healthFieldErrors(error, t));
        setFormError(healthErrorMessage(error, t, formatLocale));
      },
    });
  }

  const assets = settings.accounts.filter((a) => !a.is_liability);
  const parents = settings.categories.filter((c) => !c.parent_id);
  const children = (id: string) => settings.categories.filter((c) => c.parent_id === id);
  return (
    <form noValidate onSubmit={submit} className="space-y-6">
      <FormAlert message={formError} />
      <Card
        title={t('healthCheck.settings.thresholdsTitle')}
        description={t('healthCheck.settings.thresholdsHelp')}
      >
        <div className="space-y-4">
          {MEASURE_KEYS.map((key) => (
            <ThresholdFields
              key={key}
              measure={key}
              current={setOf(settings.thresholds, key)}
              defaults={setOf(settings.defaults, key)}
              draft={drafts[key]}
              errors={errors}
              onChange={(change) => {
                setDrafts((d) => ({ ...d, [key]: { ...d[key], ...change } }));
              }}
              onReset={() => {
                setDrafts((d) => ({
                  ...d,
                  [key]: {
                    ...draftFrom(key, setOf(settings.defaults, key), formatLocale),
                    custom: false,
                  },
                }));
              }}
            />
          ))}
        </div>
      </Card>
      <Card
        title={t('healthCheck.settings.liquidTitle')}
        description={t('healthCheck.settings.liquidHelp')}
      >
        <RadioGroup
          legend={t('healthCheck.settings.liquidSource')}
          variant="cards"
          value={liquidSource}
          onChange={setLiquidSource}
          options={[
            {
              value: 'default',
              label: t('healthCheck.settings.liquidDefault'),
              description: t('healthCheck.liquidDefault'),
            },
            {
              value: 'chosen',
              label: t('healthCheck.settings.liquidChosen'),
              description: t('healthCheck.settings.liquidChosenHelp'),
            },
          ]}
        />
        {liquidSource === 'chosen' ? (
          assets.length === 0 ? (
            <p className="mt-4 text-sm text-fg-muted">{t('healthCheck.settings.noAccounts')}</p>
          ) : (
            <fieldset className="mt-4 space-y-2">
              <legend className="mb-1 text-sm font-medium text-fg">
                {t('healthCheck.settings.liquidAccounts')}
              </legend>
              {assets.map((a) => (
                <Checkbox
                  key={a.account_id}
                  label={`${a.name} · ${a.currency}`}
                  checked={liquid.has(a.account_id)}
                  onChange={(e) => {
                    setLiquid((s) => toggle(s, a.account_id, e.target.checked));
                  }}
                />
              ))}
            </fieldset>
          )
        ) : null}
        <p className="mt-3 text-sm text-fg-muted">{t('healthCheck.settings.liabilitiesNever')}</p>
        {errors.liquid_account_ids ? (
          <p className="mt-2 text-sm text-danger">{errors.liquid_account_ids}</p>
        ) : null}
      </Card>
      <Card
        title={t('healthCheck.settings.essentialTitle')}
        description={t('healthCheck.settings.essentialHelp')}
      >
        {parents.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('healthCheck.settings.noCategories')}</p>
        ) : (
          <fieldset className="space-y-2">
            <legend className="sr-only">{t('healthCheck.settings.essentialTitle')}</legend>
            {parents.map((c) => (
              <div key={c.category_id} className="space-y-2">
                <Checkbox
                  label={c.name}
                  checked={essential.has(c.category_id)}
                  onChange={(e) => {
                    setEssential((s) => toggle(s, c.category_id, e.target.checked));
                  }}
                />
                {children(c.category_id).map((child) => (
                  <Checkbox
                    key={child.category_id}
                    className="ms-7"
                    label={child.name}
                    description={
                      essential.has(c.category_id)
                        ? t('healthCheck.settings.includedWithParent')
                        : undefined
                    }
                    checked={essential.has(child.category_id) || essential.has(c.category_id)}
                    disabled={essential.has(c.category_id)}
                    onChange={(e) => {
                      setEssential((s) => toggle(s, child.category_id, e.target.checked));
                    }}
                  />
                ))}
              </div>
            ))}
          </fieldset>
        )}
      </Card>
      <Card
        title={t('healthCheck.settings.hiddenTitle')}
        description={t('healthCheck.settings.hiddenHelp')}
      >
        <fieldset className="space-y-2">
          <legend className="sr-only">{t('healthCheck.settings.hiddenTitle')}</legend>
          {MEASURE_KEYS.map((key) => (
            <Checkbox
              key={key}
              label={t('healthCheck.settings.hide', { name: t(measureName[key]) })}
              checked={hidden.has(key)}
              onChange={(e) => {
                setHidden((s) => toggle(s, key, e.target.checked));
              }}
            />
          ))}
        </fieldset>
      </Card>
      <Card title={t('healthCheck.settings.notifyTitle')}>
        <Checkbox
          label={t('healthCheck.settings.notify')}
          description={t('healthCheck.settings.notifyHelp')}
          checked={notify}
          onChange={(e) => {
            setNotify(e.target.checked);
          }}
        />
      </Card>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" loading={save.isPending}>
          {t('healthCheck.settings.save')}
        </Button>
      </div>
      <p className="text-sm text-fg-muted">
        {t('healthCheck.settings.exampleNote', { example: formatPercentBP(3000, formatLocale) })}
      </p>
    </form>
  );
}

/** Health check settings: thresholds, liquid accounts, essential categories, hidden measures, the monthly notice. */
export function HealthSettingsPage() {
  const { t } = useI18n();
  useDocumentTitle(t('healthCheck.settings.title'));
  const settings = useHealthSettings();
  const [stale, setStale] = useState<string | null>(null);
  let body;
  if (settings.isPending) body = <LoadingState label={t('healthCheck.settings.loading')} />;
  else if (settings.isError) {
    body = hasErrorCode(settings.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('healthCheck.settings.error')}
        error={settings.error}
        retrying={settings.isFetching}
        onRetry={() => {
          void settings.refetch();
        }}
      />
    );
  } else {
    body = <SettingsForm key={settings.data.version} settings={settings.data} onStale={setStale} />;
  }
  return (
    <>
      <PageHeader
        title={t('healthCheck.settings.title')}
        description={t('healthCheck.settings.description')}
      />
      <HealthNav />
      {stale ? (
        <Alert tone="warning" title={t('healthCheck.reloaded')} className="mb-6">
          {stale}
        </Alert>
      ) : null}
      {body}
    </>
  );
}
