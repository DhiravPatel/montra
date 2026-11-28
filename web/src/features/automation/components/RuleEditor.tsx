import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { FieldError } from '@/shared/components/FieldParts';
import { Icon } from '@/shared/components/Icon';
import { RadioGroup } from '@/shared/components/RadioGroup';
import type { SelectGroup } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { automationRulePath, paths } from '@/shared/config/paths';
import { currencyOptions, exponentFor, useCurrencies } from '@/shared/currency/api';
import { accountGroups, categoryOptions, paymentMethodOptions } from '@/shared/finance/options';
import { useAccounts, useCategories, usePaymentMethods, useTags } from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useDebouncedValue } from '@/shared/hooks/useDebouncedValue';
import { useI18n } from '@/shared/i18n/I18nContext';
import {
  automationApi,
  invalidateAutomation,
  useDrawers,
  useGroups,
  usePreview,
  useRules,
} from '../api';
import {
  draftFromRule,
  draftToInput,
  emptyDraft,
  MAX_ACTIONS,
  MAX_CONDITIONS,
  NAME_MAX,
  newAction,
  newCondition,
  previewBlocked,
  RULE_SOURCES,
  type RuleDraft,
} from '../draft';
import { automationErrorMessage, draftIssueMessage, serverFieldErrors } from '../errors';
import { automationKeys } from '../keys';
import type { ActionKind, AutomationPreviewInput, AutomationRule } from '../types';
import { ActionRow } from './ActionRow';
import { ApplyToPastCard } from './ApplyToPastCard';
import { ConditionRow } from './ConditionRow';
import { PreviewPanel } from './PreviewPanel';

const PREVIEW_DELAY_MS = 500;

/** The inputs a condition or action row shows an error under. */
const CONDITION_INPUTS = new Set([
  'field',
  'operator',
  'text',
  'ref_id',
  'value',
  'amount',
  'amount_to',
  'currency',
  'day',
  'day_to',
]);
const ACTION_INPUTS = new Set(['kind', 'ref_id', 'tag_ids', 'text']);

/**
 * Paths the editor shows next to an input (a row's other paths, such as
 * `actions[1].split`, go to its selector); anything else goes to the summary.
 */
function inputPath(path: string): string | null {
  if (path === 'name' || path === 'sources') return path;
  const sub = /^(conditions|actions)\[(\d+)\](?:\.([a-z_]+))?(?:\[\d+\])?$/.exec(path);
  if (!sub) return null;
  const [, list, index, field] = sub;
  const row = `${String(list)}[${String(index)}]`;
  const known = list === 'conditions' ? CONDITION_INPUTS : ACTION_INPUTS;
  if (!field || !known.has(field)) return `${row}.${list === 'conditions' ? 'field' : 'kind'}`;
  return `${row}.${field}`;
}

/**
 * The rule editor (§5.5): name, ALL/ANY, the condition and action
 * builders, sources and the two switches, with the live preview beside it.
 * A new rule is created with an Idempotency-Key (kept while the same draft
 * is retried); a saved rule is changed with its version.
 */
export function RuleEditor({
  rule: latest,
  onReload,
}: {
  rule: AutomationRule | null;
  /** Start over from the saved rule (after a save, or when it changed elsewhere). */
  onReload: (refetch: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const navigate = useNavigate();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const formRef = useRef<HTMLFormElement>(null);
  // The version being edited: a background refetch must never move a save
  // (or a run) onto a newer version the person has not seen. A stale save
  // answers 409 VERSION_CONFLICT and the page reloads the latest rule.
  const [rule] = useState(latest);
  const defaultCurrency = user.base_currency;
  const [draft, setDraft] = useState<RuleDraft>(() =>
    rule ? draftFromRule(rule, formatLocale) : emptyDraft(defaultCurrency),
  );
  const [submitted, setSubmitted] = useState(false);
  const [serverErrors, setServerErrors] = useState<Record<string, string>>({});
  const [summary, setSummary] = useState<string | null>(null);
  const [focusTick, setFocusTick] = useState(0);

  const rules = useRules();
  const categories = useCategories();
  const accounts = useAccounts();
  const tags = useTags();
  const paymentMethods = usePaymentMethods();
  const currencies = useCurrencies();
  const needsEnvelopes = draft.actions.some((a) => a.kind === 'assign_envelope');
  const needsGroups = draft.actions.some((a) => a.kind === 'propose_group');
  const drawers = useDrawers(needsEnvelopes);
  const groups = useGroups(needsGroups);

  const exponent = (code: string) => exponentFor(currencies.data, code);
  const { input, issues } = draftToInput(draft, { locale: formatLocale, exponent });
  const savedInput = useMemo(
    () =>
      rule
        ? JSON.stringify(
            draftToInput(draftFromRule(rule, formatLocale), { locale: formatLocale, exponent })
              .input,
          )
        : '',
    // The saved rule only changes on reload; currencies only refine exponents.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [rule, formatLocale, currencies.data],
  );
  const dirty = rule !== null && JSON.stringify(input) !== savedInput;

  // The live preview: the draft as it stands, a moment after typing stops.
  const blocked = previewBlocked(issues);
  const previewInput: AutomationPreviewInput | null = blocked
    ? null
    : { rule: { ...input, name: issues.name ? t('automation.editor.previewName') : input.name } };
  const debounced = useDebouncedValue(
    previewInput ? JSON.stringify(previewInput) : '',
    PREVIEW_DELAY_MS,
  );
  const preview = usePreview(debounced ? (JSON.parse(debounced) as AutomationPreviewInput) : null);

  useEffect(() => {
    if (focusTick === 0) return;
    const invalid = formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]');
    invalid?.focus();
  }, [focusTick]);

  const save = useMutation({
    mutationFn: () =>
      rule
        ? automationApi.update(rule.id, { version: rule.version, ...input })
        : automationApi.create(input, idempotency.key),
    onSuccess: async (saved) => {
      idempotency.renew();
      queryClient.setQueryData(automationKeys.rule(saved.id), saved);
      await invalidateAutomation(queryClient);
      toast.show({ tone: 'success', title: t('automation.editor.saved') });
      if (!rule) void navigate(automationRulePath(saved.id), { replace: true });
      else onReload(false);
    },
    onError: (error) => {
      const fields = serverFieldErrors(error, t);
      const unmatched = Object.entries(fields)
        .filter(([path]) => inputPath(path) === null)
        .map(([, message]) => message);
      const mapped: Record<string, string> = {};
      for (const [path, message] of Object.entries(fields)) {
        const at = inputPath(path);
        if (at && !mapped[at]) mapped[at] = message;
      }
      setServerErrors(mapped);
      setSummary(unmatched.length > 0 ? unmatched.join(' ') : automationErrorMessage(error, t));
      if (hasErrorCode(error, 'VERSION_CONFLICT')) onReload(true);
      setFocusTick((tick) => tick + 1);
    },
  });

  const update = (next: Partial<RuleDraft>) => {
    setDraft((current) => ({ ...current, ...next }));
  };

  const errorFor = (path: string): string | undefined => {
    if (serverErrors[path]) return serverErrors[path];
    const issue = submitted ? issues[path] : undefined;
    if (!issue) return undefined;
    const match = /^conditions\[(\d+)\]/.exec(path);
    const currency = match ? (draft.conditions[Number(match[1])]?.currency ?? '') : '';
    return draftIssueMessage(issue, t, currency, exponent(currency));
  };

  const conditionOptions = {
    categories: categories.data ? categoryOptions(categories.data, t, formatLocale) : [],
    accounts: accounts.data ? accountGroups(accounts.data, t) : [],
    tags: tags.data ?? [],
    paymentMethods: paymentMethods.data ? paymentMethodOptions(paymentMethods.data, t) : [],
    currencies: currencyOptions(currencies.data, formatLocale),
    defaultCurrency,
  };
  const envelopeGroups: SelectGroup[] = (drawers.data ?? []).map((drawer) => ({
    label: drawer.account_name,
    options: drawer.envelopes.map((envelope) => ({ value: envelope.id, label: envelope.name })),
  }));
  const actionOptions = {
    categories: conditionOptions.categories,
    tags: conditionOptions.tags,
    envelopes: envelopeGroups,
    envelopesLoading: drawers.isPending && needsEnvelopes,
    groups: (groups.data ?? [])
      .filter((group) => group.status === 'active')
      .map((group) => ({ value: group.id, label: group.name })),
    groupsLoading: groups.isPending && needsGroups,
    unavailable: new Set<string>(rules.data?.unavailable_actions ?? []),
  };
  const savedActions = new Map((rule?.actions ?? []).map((a, i) => [i, a]));
  const referenceError = [categories, accounts, tags, paymentMethods].find((q) => q.isError);

  return (
    <div className="grid gap-6 lg:grid-cols-5">
      <form
        ref={formRef}
        noValidate
        aria-label={rule ? t('automation.editor.editTitle') : t('automation.editor.newTitle')}
        className="space-y-6 lg:col-span-3"
        onSubmit={(event) => {
          event.preventDefault();
          setSubmitted(true);
          setServerErrors({});
          setSummary(null);
          if (Object.keys(issues).length > 0) {
            setSummary(t('automation.errors.validation'));
            setFocusTick((tick) => tick + 1);
            return;
          }
          save.mutate();
        }}
      >
        <FormAlert message={summary} />
        {referenceError ? (
          <Alert tone="warning">{t('automation.editor.pickersError')}</Alert>
        ) : null}
        <Card title={t('automation.editor.basics')}>
          <div className="space-y-4">
            <TextField
              id="rule-name"
              label={t('automation.editor.name')}
              help={t('automation.editor.nameHelp')}
              maxLength={NAME_MAX}
              value={draft.name}
              error={errorFor('name')}
              onChange={(event) => {
                update({ name: event.target.value });
              }}
            />
            <Checkbox
              id="rule-enabled"
              label={t('automation.editor.enabled')}
              description={t('automation.editor.enabledHelp')}
              checked={draft.enabled}
              onChange={(event) => {
                update({ enabled: event.target.checked });
              }}
            />
          </div>
        </Card>

        <Card
          title={t('automation.editor.conditions')}
          description={t('automation.editor.conditionsHelp', { count: MAX_CONDITIONS })}
        >
          <div className="space-y-4">
            <RadioGroup
              legend={t('automation.editor.matchMode')}
              value={draft.matchMode}
              onChange={(matchMode) => {
                update({ matchMode });
              }}
              options={[
                { value: 'all', label: t('automation.editor.matchAll') },
                { value: 'any', label: t('automation.editor.matchAny') },
              ]}
            />
            {draft.conditions.map((condition, index) => (
              <ConditionRow
                key={condition.key}
                condition={condition}
                index={index}
                options={conditionOptions}
                canRemove={draft.conditions.length > 1}
                errorFor={errorFor}
                onChange={(next) => {
                  update({
                    conditions: draft.conditions.map((c) => (c.key === next.key ? next : c)),
                  });
                }}
                onRemove={() => {
                  update({ conditions: draft.conditions.filter((c) => c.key !== condition.key) });
                }}
              />
            ))}
            {errorFor('conditions') ? (
              <FieldError id="conditions-error">{errorFor('conditions')}</FieldError>
            ) : null}
            <Button
              variant="secondary"
              disabled={draft.conditions.length >= MAX_CONDITIONS}
              onClick={() => {
                update({
                  conditions: [...draft.conditions, newCondition('description', defaultCurrency)],
                });
              }}
            >
              <Icon name="plus" className="size-4" />
              {t('automation.editor.addCondition')}
            </Button>
          </div>
        </Card>

        <Card
          title={t('automation.editor.actions')}
          description={t('automation.editor.actionsHelp', { count: MAX_ACTIONS })}
        >
          <div className="space-y-4">
            {draft.actions.map((action, index) => {
              const used = new Set<ActionKind>(
                draft.actions.filter((a) => a.key !== action.key).map((a) => a.kind),
              );
              return (
                <ActionRow
                  key={action.key}
                  action={action}
                  index={index}
                  options={actionOptions}
                  usedKinds={used}
                  saved={savedActions.get(index)}
                  canRemove={draft.actions.length > 1}
                  errorFor={errorFor}
                  onChange={(next) => {
                    update({ actions: draft.actions.map((a) => (a.key === next.key ? next : a)) });
                  }}
                  onRemove={() => {
                    update({ actions: draft.actions.filter((a) => a.key !== action.key) });
                  }}
                />
              );
            })}
            <Button
              variant="secondary"
              disabled={draft.actions.length >= MAX_ACTIONS}
              onClick={() => {
                const used = new Set(draft.actions.map((a) => a.kind));
                const unavailable = actionOptions.unavailable;
                const kind =
                  (
                    [
                      'set_category',
                      'add_tags',
                      'set_merchant',
                      'append_note',
                      'remove_tags',
                      'notify',
                    ] as const
                  ).find((k) => !used.has(k) && !unavailable.has(k)) ?? 'notify';
                update({ actions: [...draft.actions, newAction(kind)] });
              }}
            >
              <Icon name="plus" className="size-4" />
              {t('automation.editor.addAction')}
            </Button>
          </div>
        </Card>

        <Card title={t('automation.editor.when')}>
          <div className="space-y-4">
            <fieldset className="space-y-2" aria-describedby="sources-help">
              <legend className="text-sm font-medium text-fg">
                {t('automation.editor.sources')}
              </legend>
              <p id="sources-help" className="text-sm text-fg-muted">
                {t('automation.editor.sourcesHelp')}
              </p>
              <div className="grid gap-2 sm:grid-cols-2">
                {RULE_SOURCES.map((source) => (
                  <Checkbox
                    key={source}
                    id={`rule-source-${source}`}
                    label={t(`automation.source.${source}`)}
                    checked={draft.sources.includes(source)}
                    aria-invalid={errorFor('sources') ? true : undefined}
                    onChange={(event) => {
                      update({
                        sources: event.target.checked
                          ? [...draft.sources, source]
                          : draft.sources.filter((s) => s !== source),
                      });
                    }}
                  />
                ))}
              </div>
              {errorFor('sources') ? (
                <FieldError id="sources-error">{errorFor('sources')}</FieldError>
              ) : null}
            </fieldset>
            <Checkbox
              id="rule-run-on-edit"
              label={t('automation.editor.runOnEdit')}
              description={t('automation.editor.runOnEditHelp')}
              checked={draft.runOnEdit}
              onChange={(event) => {
                update({ runOnEdit: event.target.checked });
              }}
            />
            <Checkbox
              id="rule-overwrite"
              label={t('automation.editor.overwrite')}
              description={t('automation.editor.overwriteHelp')}
              checked={draft.overwriteManual}
              onChange={(event) => {
                update({ overwriteManual: event.target.checked });
              }}
            />
          </div>
        </Card>

        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <ButtonLink to={paths.automation} variant="secondary">
            {t('common.cancel')}
          </ButtonLink>
          <Button type="submit" loading={save.isPending}>
            {rule ? t('automation.editor.saveChanges') : t('automation.editor.create')}
          </Button>
        </div>
      </form>
      <div className="space-y-6 lg:col-span-2">
        <PreviewPanel preview={preview} blocked={blocked} />
        {rule ? (
          <ApplyToPastCard
            rule={rule}
            dirty={dirty}
            onStale={() => {
              onReload(true);
            }}
          />
        ) : null}
      </div>
    </div>
  );
}
