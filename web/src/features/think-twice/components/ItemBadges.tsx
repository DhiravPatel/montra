import { StatusBadge } from '@/shared/components/StatusBadge';
import { useT } from '@/shared/i18n/I18nContext';
import { reviewLabel, statusLook } from '../labels';
import type { WishlistItem } from '../types';

/** Status, impulse, regret answer and buddy state, always as icon + text. */
export function ItemBadges({ item }: { item: WishlistItem }) {
  const t = useT();
  const look = statusLook[item.status];
  return (
    <div className="flex flex-wrap gap-2">
      <StatusBadge tone={look.tone} icon={look.icon}>
        {t(look.label)}
      </StatusBadge>
      {item.impulse ? (
        <StatusBadge tone="warning" icon="alert-triangle">
          {t('thinkTwice.badge.impulse')}
        </StatusBadge>
      ) : null}
      {item.review ? (
        <StatusBadge tone="neutral" icon="check">
          {t(reviewLabel[item.review.answer])}
        </StatusBadge>
      ) : null}
      {item.buddy ? (
        <StatusBadge tone="info" icon="users">
          {item.buddy.status === 'answered'
            ? t('thinkTwice.badge.buddyAnswered')
            : t('thinkTwice.badge.buddyPending')}
        </StatusBadge>
      ) : null}
    </div>
  );
}
