import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { isReauthCancelled, useReauth } from '@/shared/auth/reauth/ReauthContext';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { useToast } from '@/shared/components/toast/ToastContext';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useT } from '@/shared/i18n/I18nContext';
import { afterMapWrite, moneyMapApi } from '../api';
import { moneyMapErrorMessage, moneyMapFieldErrors, moneyMapRuleCode } from '../errors';
import { moneyMapKeys } from '../keys';
import type { MoneyMapHome, MoneyMapRulesInput } from '../types';

type Inactivity = `${MoneyMapRulesInput['inactivity_days']}`;
type Waiting = `${MoneyMapRulesInput['waiting_days']}`;
type Mode = MoneyMapRulesInput['request_mode'];

const INACTIVITY: readonly Inactivity[] = ['30', '60', '90', '180'];
const WAITING: readonly Waiting[] = ['3', '7', '14'];

/**
 * Release rules (spec §8.4): inactivity, check-ins, the waiting period, who
 * can ask and whether contacts are told. Saving needs a recent
 * re-authentication; the first save records the money_map_release consent.
 */
export function RulesCard({
  home,
  conflict,
  onConflictChange,
}: {
  home: MoneyMapHome;
  /**
   * Said after a save was refused because the map changed elsewhere. Kept by
   * the page: the form starts over with the reloaded rules.
   */
  conflict?: string | null;
  onConflictChange?: (message: string | null) => void;
}) {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const { withReauth } = useReauth();
  const { rules, consent } = home;
  const [enabled, setEnabled] = useState(rules.saved_at ? rules.enabled : true);
  const [inactivity, setInactivity] = useState<Inactivity>(`${rules.inactivity_days}`);
  const [waiting, setWaiting] = useState<Waiting>(`${rules.waiting_days}`);
  const [mode, setMode] = useState<Mode>(rules.request_mode);
  const [notify, setNotify] = useState(rules.notify_contacts);
  const [agreed, setAgreed] = useState(false);
  const [agreeError, setAgreeError] = useState<string | undefined>();
  const [modeError, setModeError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: (body: MoneyMapRulesInput) => withReauth(() => moneyMapApi.saveRules(body)),
    onSuccess: (next) => {
      setError(null);
      onConflictChange?.(null);
      afterMapWrite(queryClient, next);
      toast.show({ tone: 'success', title: t('moneyMap.rules.saved') });
    },
    onError: (failure) => {
      if (isReauthCancelled(failure)) return;
      if (hasErrorCode(failure, 'VERSION_CONFLICT')) {
        // Never save over rules changed elsewhere: reload them and say so.
        onConflictChange?.(moneyMapErrorMessage(failure, t));
        void queryClient.invalidateQueries({ queryKey: moneyMapKeys.home() });
        return;
      }
      const fields = moneyMapFieldErrors(failure, t);
      if (fields.consent_version) setAgreeError(fields.consent_version);
      const message = moneyMapErrorMessage(failure, t);
      if (moneyMapRuleCode(failure) === 'two_contacts_needed') setModeError(message);
      setError(message);
    },
  });
  const needsConsent = !consent.recorded;
  return (
    <Card title={t('moneyMap.rules.title')} description={t('moneyMap.rules.description')}>
      <form
        noValidate
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault();
          if (needsConsent && !agreed) {
            setAgreeError(t('moneyMap.rules.consentRequired'));
            return;
          }
          setAgreeError(undefined);
          setModeError(undefined);
          save.mutate({
            version: home.version,
            enabled,
            inactivity_days: Number(inactivity) as MoneyMapRulesInput['inactivity_days'],
            waiting_days: Number(waiting) as MoneyMapRulesInput['waiting_days'],
            request_mode: mode,
            notify_contacts: notify,
            ...(needsConsent ? { consent_version: consent.version } : {}),
          });
        }}
      >
        <FormAlert tone="warning" message={conflict} />
        <FormAlert message={error} />
        <Checkbox
          label={t('moneyMap.rules.enabled')}
          description={t('moneyMap.rules.enabledHelp')}
          checked={enabled}
          onChange={(event) => {
            setEnabled(event.target.checked);
          }}
        />
        <RadioGroup<Inactivity>
          legend={t('moneyMap.rules.inactivity')}
          help={t('moneyMap.rules.inactivityHelp')}
          value={inactivity}
          onChange={setInactivity}
          options={INACTIVITY.map((days) => ({
            value: days,
            label: t('moneyMap.rules.days', { count: Number(days) }),
          }))}
        />
        <p className="text-sm text-fg-muted">
          {t('moneyMap.rules.checkIns', { count: rules.check_ins, days: rules.grace_days })}
        </p>
        <RadioGroup<Waiting>
          legend={t('moneyMap.rules.waiting')}
          help={t('moneyMap.rules.waitingHelp')}
          value={waiting}
          onChange={setWaiting}
          options={WAITING.map((days) => ({
            value: days,
            label: t('moneyMap.rules.days', { count: Number(days) }),
          }))}
        />
        <RadioGroup<Mode>
          legend={t('moneyMap.rules.mode')}
          variant="cards"
          value={mode}
          error={modeError}
          onChange={setMode}
          options={[
            {
              value: 'any_one',
              label: t('moneyMap.rules.anyOne'),
              description: t('moneyMap.rules.anyOneHelp'),
            },
            {
              value: 'two_required',
              label: t('moneyMap.rules.twoRequired'),
              description: t('moneyMap.rules.twoRequiredHelp'),
            },
          ]}
        />
        <Checkbox
          label={t('moneyMap.rules.notify')}
          description={t('moneyMap.rules.notifyHelp')}
          checked={notify}
          onChange={(event) => {
            setNotify(event.target.checked);
          }}
        />
        <Alert tone="warning" title={t('moneyMap.rules.recallTitle')}>
          {t('moneyMap.rules.recall')}
        </Alert>
        {needsConsent ? (
          <Checkbox
            label={t('moneyMap.rules.consent')}
            description={t('moneyMap.rules.consentHelp', { version: consent.version })}
            checked={agreed}
            error={agreeError}
            onChange={(event) => {
              setAgreed(event.target.checked);
            }}
          />
        ) : null}
        <div className="flex justify-end">
          <Button type="submit" loading={save.isPending}>
            {t('moneyMap.rules.save')}
          </Button>
        </div>
      </form>
    </Card>
  );
}
