import { useState } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { Select } from '@/shared/components/Select';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { useNow } from '@/shared/hooks/useNow';
import { useI18n } from '@/shared/i18n/I18nContext';
import { thinkTwiceApi } from '../api';
import { thinkTwiceCode, thinkTwiceErrorMessage } from '../errors';
import { useItemMutation } from '../hooks';
import type { WishlistItem } from '../types';
import { formatDecideAt, formatWaitHours, waitChoices } from '../wait';

interface ChangeWaitDialogProps {
  item: WishlistItem;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** "Wait longer" at the decision, or "Change the wait" while waiting. */
  title: string;
}

/**
 * A new wait counted from now. Ending before the rule's end needs an
 * explicit confirmation (422 shorter_wait_needs_confirmation), asked here.
 * A stale version reloads the item; the dialog keeps the choice and says
 * so, and the next try carries the reloaded version.
 */
export function ChangeWaitDialog({ item, open, onOpenChange, title }: ChangeWaitDialogProps) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const toast = useToast();
  const ruleWait = String(item.wait.rule_hours ?? item.wait.hours);
  const [hours, setHours] = useState(ruleWait);
  const [needsConfirm, setNeedsConfirm] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const mutation = useItemMutation(item.id, (confirm: boolean) =>
    thinkTwiceApi.wait(item.id, item.version, Number(hours), confirm),
  );
  const now = useNow();
  const end = new Date(now + Number(hours) * 3_600_000);

  const close = (next: boolean) => {
    if (!next) {
      setHours(ruleWait);
      setNeedsConfirm(false);
      setError(null);
    }
    onOpenChange(next);
  };

  const submit = (confirm: boolean) => {
    if (mutation.isPending) return;
    setError(null);
    mutation.mutate(confirm, {
      onSuccess: () => {
        toast.show({
          tone: 'success',
          title: t('thinkTwice.changeWait.done'),
          description: t('thinkTwice.preview.decideOn', {
            date: formatDecideAt(end, formatLocale, user.timezone),
          }),
        });
        close(false);
      },
      onError: (failure) => {
        if (thinkTwiceCode(failure) === 'shorter_wait_needs_confirmation' && !confirm) {
          setNeedsConfirm(true);
          return;
        }
        setError(thinkTwiceErrorMessage(failure, t));
      },
    });
  };

  return (
    <Dialog
      open={open}
      onOpenChange={close}
      title={title}
      description={t('thinkTwice.changeWait.description')}
      busy={mutation.isPending}
    >
      <div className="space-y-4">
        {error ? (
          <Alert tone="danger" live="assertive">
            {error}
          </Alert>
        ) : null}
        <Select
          label={t('thinkTwice.changeWait.label')}
          value={hours}
          options={waitChoices(item.wait.rule_hours, item.wait.hours).map((value) => ({
            value: String(value),
            label: formatWaitHours(t, value),
          }))}
          onChange={(event) => {
            setHours(event.target.value);
            setNeedsConfirm(false);
          }}
        />
        <p className="text-sm text-fg" aria-live="polite">
          {t('thinkTwice.preview.decideOn', {
            date: formatDecideAt(end, formatLocale, user.timezone),
          })}
        </p>
        {item.wait.rule_hours !== undefined ? (
          <p className="text-sm text-fg-muted">
            {t('thinkTwice.changeWait.rule', { wait: formatWaitHours(t, item.wait.rule_hours) })}
          </p>
        ) : null}
        {needsConfirm ? (
          <Alert tone="warning" live="assertive" title={t('thinkTwice.shorter.title')}>
            <p>{t('thinkTwice.changeWait.shorterBody')}</p>
          </Alert>
        ) : null}
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <Button
            variant="secondary"
            disabled={mutation.isPending}
            onClick={() => {
              close(false);
            }}
          >
            {t('common.cancel')}
          </Button>
          {needsConfirm ? (
            <Button
              loading={mutation.isPending}
              onClick={() => {
                submit(true);
              }}
            >
              {t('thinkTwice.shorter.confirm')}
            </Button>
          ) : (
            <Button
              loading={mutation.isPending}
              onClick={() => {
                submit(false);
              }}
            >
              {t('thinkTwice.changeWait.submit')}
            </Button>
          )}
        </div>
      </div>
    </Dialog>
  );
}
