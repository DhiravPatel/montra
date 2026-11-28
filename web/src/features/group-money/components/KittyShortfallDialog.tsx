import { Button, ButtonLink } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { FormAlert } from '@/shared/forms/FormAlert';
import { kittyPath, withQuery } from '@/shared/config/paths';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useT } from '@/shared/i18n/I18nContext';
import type { KittyShortfall } from '../kittyPayer';

/**
 * The kitty has less cash than the expense (spec §1.6 C3). The holder is
 * asked whether they paid the extra themselves (an advance the kitty owes
 * them); "No" sends them to record a contribution first. Anyone else is
 * refused, with a shortcut that opens the kitty's top-up request.
 */
export function KittyShortfallDialog({
  shortfall,
  groupId,
  kittyId,
  pending,
  error,
  onAdvance,
  onClose,
}: {
  shortfall: KittyShortfall | null;
  groupId: string;
  kittyId: string;
  pending: boolean;
  error: string | null;
  onAdvance: () => void;
  onClose: () => void;
}) {
  const t = useT();
  const formatMoney = useFormatMoney();
  const open = shortfall !== null;
  const money = (amount: string) =>
    shortfall ? formatMoney({ amount, currency: shortfall.currency }) : '';
  const available = shortfall ? money(shortfall.available) : '';
  const extra = shortfall ? money(shortfall.shortfall) : '';
  const kitty = shortfall?.kittyId ?? kittyId;
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      busy={pending}
      title={
        shortfall?.canAdvance
          ? t('groupMoney.kitty.advanceTitle', { available, shortfall: extra })
          : t('groupMoney.kitty.shortTitle')
      }
      description={
        shortfall?.canAdvance
          ? t('groupMoney.kitty.advanceBody')
          : t('groupMoney.kitty.shortBody', { available, shortfall: extra })
      }
    >
      <div className="space-y-4">
        <FormAlert message={error} />
        {shortfall?.canAdvance ? (
          <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
            <ButtonLink
              variant="secondary"
              to={withQuery(kittyPath(groupId, kitty), { tab: 'contributions' })}
            >
              {t('groupMoney.kitty.advanceNo')}
            </ButtonLink>
            <Button loading={pending} onClick={onAdvance}>
              {t('groupMoney.kitty.advanceYes')}
            </Button>
          </div>
        ) : (
          <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
            <Button variant="secondary" onClick={onClose}>
              {t('common.close')}
            </Button>
            <ButtonLink to={withQuery(kittyPath(groupId, kitty), { open: 'top-up' })}>
              {t('groupMoney.kitty.requestTopUp')}
            </ButtonLink>
          </div>
        )}
      </div>
    </Dialog>
  );
}
