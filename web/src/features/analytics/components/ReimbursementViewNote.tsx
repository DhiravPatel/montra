import type { Money } from '@/shared/api/types';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import {
  claimsReimbursedNote,
  type ReimbursementView,
  reimbursementViewKey,
} from '../reimbursementView';

/** " · Spending here is net of …" after a card's description; nothing when the view is unknown. */
export function ReimbursementViewText({ view }: { view: ReimbursementView | undefined }) {
  const { t } = useI18n();
  const key = reimbursementViewKey(view);
  return key ? <> · {t(key)}</> : null;
}

/** What employers paid back in one currency, said the way the view treats it; nothing when unknown. */
export function ClaimsReimbursedLine({
  view,
  reimbursed,
}: {
  view: ReimbursementView | undefined;
  reimbursed: Money | undefined;
}) {
  const { t } = useI18n();
  const format = useFormatMoney();
  const note = claimsReimbursedNote(view, reimbursed);
  if (!note) return null;
  return <p className="text-sm text-fg-muted">{t(note.key, { amount: format(note.money) })}</p>;
}
