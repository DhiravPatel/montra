import { Checkbox } from '@/shared/components/Checkbox';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { TextField } from '@/shared/components/TextField';
import { useT } from '@/shared/i18n/I18nContext';
import { RULE_KINDS, ruleHelp, ruleLabel, ruleSummary } from '../labels';
import { ruleFields, type RuleOverrideValue, type RuleSource } from '../ruleOverride';
import type { GiftRule, GiftRuleKind } from '../types';

/**
 * "Use my register's rule" or "Use a different rule for this event": the
 * same fixed rules as the register (with shagun rounding), for this event
 * only. Switching to this event's rule starts from the register's rule.
 */
export function RuleOverrideFields({
  value,
  onChange,
  registerRule,
  error,
}: {
  value: RuleOverrideValue;
  onChange: (value: RuleOverrideValue) => void;
  registerRule: GiftRule | undefined;
  error?: string | undefined;
}) {
  const t = useT();
  return (
    <div className="space-y-4">
      <RadioGroup<RuleSource>
        legend={t('gifts.override.legend')}
        variant="cards"
        value={value.source}
        onChange={(source) => {
          onChange(
            source === 'event' && value.source === 'register'
              ? { source, ...ruleFields(registerRule) }
              : { ...value, source },
          );
        }}
        options={[
          {
            value: 'register',
            label: t('gifts.override.register'),
            description: registerRule
              ? t('gifts.override.registerHelp', { rule: ruleSummary(registerRule, t) })
              : undefined,
          },
          {
            value: 'event',
            label: t('gifts.override.event'),
            description: t('gifts.override.eventHelp'),
          },
        ]}
      />
      {value.source === 'event' ? (
        <div className="space-y-4 border-s-2 border-line ps-4">
          <RadioGroup<GiftRuleKind>
            legend={t('gifts.override.rule')}
            variant="cards"
            value={value.kind}
            onChange={(kind) => {
              onChange({ ...value, kind });
            }}
            options={RULE_KINDS.map((kind) => ({
              value: kind,
              label: t(ruleLabel[kind]),
              description: t(ruleHelp[kind]),
            }))}
          />
          {value.kind === 'last_plus_percent' ? (
            <TextField
              label={t('gifts.settings.percent')}
              inputMode="numeric"
              value={value.percent}
              error={error}
              className="max-w-40"
              onChange={(e) => {
                onChange({ ...value, percent: e.target.value });
              }}
            />
          ) : null}
          <Checkbox
            label={t('gifts.settings.rounding')}
            description={t('gifts.settings.roundingHelp')}
            checked={value.rounding}
            onChange={(e) => {
              onChange({ ...value, rounding: e.target.checked });
            }}
          />
        </div>
      ) : null}
    </div>
  );
}
