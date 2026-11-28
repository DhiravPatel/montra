import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type SyntheticEvent, useState } from 'react';
import { useNavigate } from 'react-router';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyField } from '@/shared/components/MoneyField';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths } from '@/shared/config/paths';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalToInput } from '@/shared/formatting/decimal';
import { formatDate, formatRelativeTime, parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterGiftWrite, giftApi, useFriends, useRegister, useRegisterParam } from '../api';
import { readAmount } from '../amount';
import { CurrencySelect } from '../components/CurrencySelect';
import { GiftNav } from '../components/GiftNav';
import { QueryProblem } from '../components/QueryProblem';
import { RegisterBar } from '../components/RegisterBar';
import { giftErrorMessage } from '../errors';
import { giftKeys } from '../keys';
import { isRelation, RELATIONS, relationLabel, RULE_KINDS, ruleHelp, ruleLabel } from '../labels';
import type { GiftRegister, GiftRelation, GiftRuleKind } from '../types';

interface RelationRow {
  relation: GiftRelation;
  currency: string;
  amount: string;
}

/** The suggestion rule, shagun rounding, the relation table and the default currency. */
function RuleCard({ settings, register }: { settings: GiftRegister; register: string }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const currencies = useCurrencies();
  const [kind, setKind] = useState<GiftRuleKind>(settings.rule.kind);
  const [percent, setPercent] = useState(String(settings.rule.percent));
  const [rounding, setRounding] = useState(settings.rule.shagun_rounding);
  const [currency, setCurrency] = useState(settings.default_currency);
  const [rows, setRows] = useState<RelationRow[]>(
    settings.relation_amounts.map((a) => ({
      relation: a.relation,
      currency: a.amount.currency,
      amount: decimalToInput(a.amount.amount, formatLocale),
    })),
  );
  const [errors, setErrors] = useState<Record<string, string | undefined>>({});
  const save = useMutation({
    mutationFn: (relationAmounts: { relation: GiftRelation; currency: string; amount: string }[]) =>
      giftApi.updateRegister({
        ...(register ? { register_id: register } : {}),
        version: settings.version,
        default_currency: currency,
        rule: { kind, percent: Number(percent), shagun_rounding: rounding },
        relation_amounts: relationAmounts,
      }),
    onSuccess: (next) => {
      queryClient.setQueryData(giftKeys.register(register), next);
      afterGiftWrite(queryClient);
      toast.show({ tone: 'success', title: t('gifts.settings.saved') });
    },
  });
  const submit = (e: SyntheticEvent) => {
    e.preventDefault();
    const next: Record<string, string | undefined> = {};
    if (!/^\d{1,3}$/.test(percent.trim()) || Number(percent) > 100)
      next.percent = t('gifts.settings.percentInvalid');
    const amounts: { relation: GiftRelation; currency: string; amount: string }[] = [];
    const seen = new Set<string>();
    rows.forEach((row, i) => {
      const key = `${row.relation}:${row.currency}`;
      if (seen.has(key)) {
        next[`row${i}`] = t('gifts.settings.relationDuplicate');
        return;
      }
      seen.add(key);
      const r = readAmount(
        row.amount,
        formatLocale,
        row.currency,
        exponentFor(currencies.data, row.currency),
        t,
      );
      if (r.ok) amounts.push({ relation: row.relation, currency: row.currency, amount: r.value });
      else next[`row${i}`] = r.message;
    });
    setErrors(next);
    if (Object.values(next).some(Boolean)) return;
    save.mutate(amounts);
  };
  return (
    <Card title={t('gifts.settings.ruleTitle')} description={t('gifts.settings.ruleHelp')}>
      <form onSubmit={submit} className="space-y-5" noValidate>
        <FormAlert message={save.isError ? giftErrorMessage(save.error, t) : null} />
        <RadioGroup<GiftRuleKind>
          legend={t('gifts.settings.rule')}
          variant="cards"
          value={kind}
          onChange={setKind}
          options={RULE_KINDS.map((k) => ({
            value: k,
            label: t(ruleLabel[k]),
            description: t(ruleHelp[k]),
          }))}
        />
        {kind === 'last_plus_percent' ? (
          <TextField
            label={t('gifts.settings.percent')}
            inputMode="numeric"
            value={percent}
            error={errors.percent}
            className="max-w-40"
            onChange={(e) => {
              setPercent(e.target.value);
            }}
          />
        ) : null}
        <Checkbox
          label={t('gifts.settings.rounding')}
          description={t('gifts.settings.roundingHelp')}
          checked={rounding}
          onChange={(e) => {
            setRounding(e.target.checked);
          }}
        />
        <div className="max-w-sm">
          <CurrencySelect
            value={currency}
            onChange={setCurrency}
            label={t('gifts.settings.currency')}
          />
        </div>
        <fieldset className="space-y-3">
          <legend className="text-sm font-medium text-fg">
            {t('gifts.settings.relationTable')}
          </legend>
          <p className="text-sm text-fg-muted">{t('gifts.settings.relationTableHelp')}</p>
          {rows.length === 0 ? (
            <p className="text-sm text-fg-muted">{t('gifts.settings.relationEmpty')}</p>
          ) : null}
          {rows.map((row, i) => (
            <div key={i} className="grid gap-3 sm:grid-cols-[1fr_1fr_1fr_auto] sm:items-end">
              <Select
                label={t('gifts.settings.relationN', { n: i + 1 })}
                value={row.relation}
                options={RELATIONS.map((r) => ({ value: r, label: t(relationLabel[r]) }))}
                onChange={(e) => {
                  const v = e.target.value;
                  if (isRelation(v))
                    setRows((prev) => prev.map((x, j) => (j === i ? { ...x, relation: v } : x)));
                }}
              />
              <MoneyField
                label={t('gifts.settings.amountN', { n: i + 1 })}
                currency={row.currency}
                value={row.amount}
                error={errors[`row${i}`]}
                onChange={(e) => {
                  const amount = e.target.value;
                  setRows((prev) => prev.map((x, j) => (j === i ? { ...x, amount } : x)));
                }}
              />
              <CurrencySelect
                value={row.currency}
                label={t('gifts.settings.currencyN', { n: i + 1 })}
                onChange={(c) => {
                  setRows((prev) => prev.map((x, j) => (j === i ? { ...x, currency: c } : x)));
                }}
              />
              <Button
                variant="ghost"
                onClick={() => {
                  setRows((prev) => prev.filter((_, j) => j !== i));
                }}
              >
                <Icon name="trash" className="size-4" />
                <span className="sr-only">{t('gifts.settings.removeRelation', { n: i + 1 })}</span>
              </Button>
            </div>
          ))}
          {rows.length < 60 ? (
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                setRows((prev) => [...prev, { relation: 'friend', currency, amount: '' }]);
              }}
            >
              {t('gifts.settings.addRelation')}
            </Button>
          ) : null}
        </fieldset>
        <Button type="submit" loading={save.isPending}>
          {t('gifts.settings.save')}
        </Button>
      </form>
    </Card>
  );
}

/**
 * One co-editor (a friend) sees and edits the whole register once they
 * accept the invitation: inviting creates a pending invitation (it can be
 * cancelled), the co-editor shows only after they accept, and removing them
 * ends their access at once. A refused change (a stale version, an
 * invitation answered meanwhile) reloads the register.
 */
function CoEditorCard({ settings, register }: { settings: GiftRegister; register: string }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const shared = Boolean(settings.co_editor) || Boolean(settings.invitation);
  const friends = useFriends(!shared);
  const [friend, setFriend] = useState('');
  const [confirmRemove, setConfirmRemove] = useState(false);
  const key = giftKeys.register(register);
  const settle = (next: GiftRegister) => {
    queryClient.setQueryData(key, next);
    afterGiftWrite(queryClient);
  };
  const reload = () => {
    void queryClient.invalidateQueries({ queryKey: key });
  };
  const options = (friends.data ?? [])
    .filter((f) => f.connection === 'friend' && !f.blocked_by_me)
    .map((f) => ({ value: f.user_id, label: f.display_name }));
  const someone = t('gifts.register.someone');
  const invite = useMutation({
    mutationFn: (userId: string) => giftApi.inviteCoEditor(userId, settings.version),
    onSuccess: (next, userId) => {
      settle(next);
      setFriend('');
      const name =
        next.invitation?.invitee.display_name ??
        options.find((o) => o.value === userId)?.label ??
        someone;
      toast.show({ tone: 'success', title: t('gifts.coEditor.invited', { name }) });
    },
    onError: reload,
  });
  const cancel = useMutation({
    mutationFn: () => giftApi.cancelInvitation(settings.version),
    onSuccess: (next) => {
      settle(next);
      toast.show({ tone: 'success', title: t('gifts.coEditor.cancelled') });
    },
    onError: reload,
  });
  const remove = useMutation({
    mutationFn: () => giftApi.removeCoEditor(settings.version),
    onSuccess: (next) => {
      settle(next);
      setConfirmRemove(false);
      toast.show({ tone: 'success', title: t('gifts.coEditor.removed') });
    },
    onError: reload,
  });
  const coEditor = settings.co_editor;
  const invitation = settings.invitation;
  const since = parseTimestamp(coEditor?.since);
  const sent = parseTimestamp(invitation?.invited_at);
  return (
    <Card title={t('gifts.coEditor.title')} description={t('gifts.coEditor.help')}>
      {coEditor ? (
        <div className="space-y-3">
          <p className="text-fg">
            {t('gifts.coEditor.current', { name: coEditor.display_name ?? someone })}
          </p>
          {since ? (
            <p className="text-sm text-fg-muted">
              {t('gifts.coEditor.since', { date: formatDate(since, formatLocale) })}
            </p>
          ) : null}
          <FormAlert message={remove.isError ? giftErrorMessage(remove.error, t) : null} />
          <Button
            variant="danger"
            onClick={() => {
              setConfirmRemove(true);
            }}
          >
            {t('gifts.coEditor.remove')}
          </Button>
          <ConfirmDialog
            open={confirmRemove}
            onOpenChange={setConfirmRemove}
            title={t('gifts.coEditor.removeTitle')}
            description={t('gifts.coEditor.removeBody')}
            confirmLabel={t('gifts.coEditor.remove')}
            tone="danger"
            pending={remove.isPending}
            error={remove.isError ? giftErrorMessage(remove.error, t) : null}
            onConfirm={() => {
              remove.mutate();
            }}
          />
        </div>
      ) : invitation ? (
        <div className="space-y-3">
          <p className="flex items-center gap-2 font-medium text-fg">
            <Icon name="clock" className="size-4 shrink-0 text-fg-muted" />
            {t('gifts.coEditor.pending', { name: invitation.invitee.display_name ?? someone })}
          </p>
          <p className="text-sm text-fg-muted">
            {t('gifts.coEditor.pendingBody', {
              when: sent ? formatRelativeTime(sent, formatLocale) : '',
            })}
          </p>
          <FormAlert message={cancel.isError ? giftErrorMessage(cancel.error, t) : null} />
          <Button
            variant="secondary"
            loading={cancel.isPending}
            onClick={() => {
              cancel.mutate();
            }}
          >
            {t('gifts.coEditor.cancel')}
          </Button>
        </div>
      ) : (
        <form
          className="space-y-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (friend && !invite.isPending) invite.mutate(friend);
          }}
        >
          <FormAlert message={invite.isError ? giftErrorMessage(invite.error, t) : null} />
          <Select
            label={t('gifts.coEditor.friend')}
            help={t('gifts.coEditor.inviteHelp')}
            placeholder={
              friends.isPending
                ? t('gifts.coEditor.loading')
                : options.length === 0
                  ? t('gifts.coEditor.noFriends')
                  : t('gifts.coEditor.choose')
            }
            options={options}
            value={friend}
            disabled={friends.isPending || options.length === 0}
            onChange={(e) => {
              setFriend(e.target.value);
            }}
          />
          <Button type="submit" loading={invite.isPending} disabled={!friend}>
            {t('gifts.coEditor.invite')}
          </Button>
        </form>
      )}
    </Card>
  );
}

/** The co-editor's view: they can stop co-editing someone's register (access ends at once). */
function LeaveCard({ settings }: { settings: GiftRegister }) {
  const t = useI18n().t;
  const toast = useToast();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [confirm, setConfirm] = useState(false);
  const leave = useMutation({
    mutationFn: () => giftApi.leave(settings.id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: giftKeys.all });
      toast.show({ tone: 'success', title: t('gifts.leave.done') });
      void navigate(paths.gifts);
    },
  });
  return (
    <Card title={t('gifts.leave.title')} description={t('gifts.leave.help')}>
      <Button
        variant="danger"
        onClick={() => {
          setConfirm(true);
        }}
      >
        {t('gifts.leave.button')}
      </Button>
      <ConfirmDialog
        open={confirm}
        onOpenChange={setConfirm}
        title={t('gifts.leave.confirmTitle')}
        description={t('gifts.leave.confirmBody')}
        confirmLabel={t('gifts.leave.button')}
        tone="danger"
        pending={leave.isPending}
        error={leave.isError ? giftErrorMessage(leave.error, t) : null}
        onConfirm={() => {
          leave.mutate();
        }}
      />
    </Card>
  );
}

/** Gift Register settings: the suggestion rule, relation table, currency and the co-editor. */
export function GiftSettingsPage() {
  const { t } = useI18n();
  useDocumentTitle(t('gifts.settings.title'));
  const register = useRegisterParam();
  const settings = useRegister(register);
  return (
    <>
      <PageHeader title={t('gifts.settings.title')} />
      <RegisterBar />
      <GiftNav />
      {!settings.isSuccess ? (
        <QueryProblem
          isPending={settings.isPending}
          error={settings.error}
          retrying={settings.isFetching}
          onRetry={() => {
            void settings.refetch();
          }}
          loadingLabel={t('gifts.loading')}
          errorTitle={t('gifts.error')}
        />
      ) : (
        <div className="space-y-6">
          <RuleCard key={settings.data.version} settings={settings.data} register={register} />
          {settings.data.role === 'owner' ? (
            <CoEditorCard settings={settings.data} register={register} />
          ) : (
            <LeaveCard settings={settings.data} />
          )}
          <p className="text-sm text-fg-muted">
            {t('gifts.settings.usage', {
              gifts: settings.data.gift_count,
              maxGifts: settings.data.max_gifts,
              families: settings.data.family_count,
              maxFamilies: settings.data.max_families,
            })}
          </p>
        </div>
      )}
    </>
  );
}
