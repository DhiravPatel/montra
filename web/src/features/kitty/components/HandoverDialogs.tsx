import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { Select } from '@/shared/components/Select';
import { decimalToInput } from '@/shared/formatting/decimal';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { readAmount } from '../amount';
import { kittyApi } from '../api';
import { usePersonName } from '../person';
import type { GroupDetail, KittyDetail, KittyHandover } from '../types';
import { useKittyAction } from '../useKittyAction';
import { DialogButtons } from './Dialogs';

/**
 * Hand the kitty over (spec §1.6 G): pick an active group member; they must
 * accept. `replacement`: a group admin chooses a new holder because the
 * holder deleted their account (the admin may choose themselves).
 */
export function HandOverDialog({
  kitty,
  group,
  meId,
  open,
  onOpenChange,
  replacement = false,
}: {
  kitty: KittyDetail;
  group: GroupDetail;
  meId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  replacement?: boolean;
}) {
  const { t } = useI18n();
  const idempotency = useIdempotencyKey();
  const [to, setTo] = useState('');
  const [missing, setMissing] = useState(false);
  const action = useKittyAction(
    kitty.id,
    (toUserId: string) => kittyApi.handOver(kitty.id, toUserId, idempotency.key),
    'kitty.handover.doneAsked',
    {
      onDone: () => {
        idempotency.renew();
        setTo('');
        onOpenChange(false);
      },
    },
  );
  const candidates = group.members.filter(
    (member) =>
      member.status === 'active' &&
      member.user_id !== kitty.holder.user_id &&
      (replacement || member.user_id !== meId),
  );
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          setTo('');
          setMissing(false);
          action.clearError();
        }
        onOpenChange(next);
      }}
      title={replacement ? t('kitty.handover.replaceTitle') : t('kitty.handover.title')}
      description={replacement ? t('kitty.handover.replaceBody') : t('kitty.handover.body')}
      busy={action.pending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (!to) {
            setMissing(true);
            return;
          }
          action.run(to);
        }}
      >
        <FormAlert message={action.error} />
        <p className="text-sm text-fg">
          {t('kitty.handover.cash')}{' '}
          <MoneyText money={kitty.cash_on_hand} className="font-semibold" />
        </p>
        <Select
          label={t('kitty.handover.to')}
          placeholder={t('kitty.handover.choose')}
          options={candidates.map((member) => ({
            value: member.user_id,
            label: member.display_name,
          }))}
          value={to}
          error={missing ? t('kitty.handover.choose') : undefined}
          onChange={(event) => {
            setTo(event.target.value);
            setMissing(false);
          }}
        />
        <DialogButtons
          pending={action.pending}
          submitLabel={t('kitty.handover.submit')}
          onCancel={() => {
            onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}

/**
 * Accept a handover: the new holder confirms the amount actually received.
 * A difference from cash on hand is recorded as a discrepancy attributed to
 * the outgoing holder. A replacement (the holder deleted their account)
 * receives nothing: the cash on hand becomes that discrepancy.
 */
export function AcceptHandoverDialog({
  kitty,
  handover,
  open,
  onOpenChange,
}: {
  kitty: KittyDetail;
  handover: KittyHandover;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const name = usePersonName();
  const [received, setReceived] = useState(() =>
    decimalToInput(kitty.cash_on_hand.amount, formatLocale),
  );
  const [error, setError] = useState<string | undefined>(undefined);
  const replacement = handover.replacement;
  const action = useKittyAction(
    kitty.id,
    (amount: string | null) =>
      kittyApi.actOnHandover(kitty.id, handover.id, 'accept', {
        version: handover.version,
        ...(amount === null ? {} : { received: amount }),
      }),
    'kitty.handover.doneAccepted',
    {
      onDone: () => {
        onOpenChange(false);
      },
    },
  );
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) action.clearError();
        onOpenChange(next);
      }}
      title={replacement ? t('kitty.handover.replaceAcceptTitle') : t('kitty.handover.acceptTitle')}
      description={
        replacement
          ? t('kitty.handover.replaceAcceptBody')
          : t('kitty.handover.acceptBody', { name: name(handover.from) })
      }
      busy={action.pending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (replacement) {
            action.run(null);
            return;
          }
          const amount = readAmount(received, kitty.currency, formatLocale, t, { allowZero: true });
          if (!amount.ok) {
            setError(amount.error);
            return;
          }
          action.run(amount.value);
        }}
      >
        <FormAlert message={action.error} />
        <p className="text-sm text-fg">
          {t('kitty.handover.cash')}{' '}
          <MoneyText money={kitty.cash_on_hand} className="font-semibold" />
        </p>
        {replacement ? null : (
          <MoneyField
            label={t('kitty.handover.received')}
            currency={kitty.currency}
            help={t('kitty.handover.receivedHelp')}
            value={received}
            error={error}
            onChange={(event) => {
              setReceived(event.target.value);
              setError(undefined);
            }}
          />
        )}
        <DialogButtons
          pending={action.pending}
          submitLabel={t('kitty.handover.accept')}
          onCancel={() => {
            onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}
