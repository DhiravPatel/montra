import { StatusBadge } from '@/shared/components/StatusBadge';
import { useT } from '@/shared/i18n/I18nContext';
import { badgeLook, statusLook } from '../labels';
import type { OwnedItem } from '../types';

/** Status, coverage badges and service due, always as icon + text (never color alone). */
export function ItemBadges({
  item,
}: {
  item: Pick<OwnedItem, 'status' | 'badges' | 'service_due'>;
}) {
  const t = useT();
  const status = statusLook[item.status];
  return (
    <ul className="flex flex-wrap gap-2" aria-label={t('thingsIOwn.badges.label')}>
      {item.status !== 'owned' ? (
        <li>
          <StatusBadge tone={status.tone} icon={status.icon}>
            {t(status.label)}
          </StatusBadge>
        </li>
      ) : null}
      {item.badges.map((badge) => {
        const look = badgeLook[badge];
        return (
          <li key={badge}>
            <StatusBadge tone={look.tone} icon={look.icon}>
              {t(look.label)}
            </StatusBadge>
          </li>
        );
      })}
      {item.service_due ? (
        <li>
          <StatusBadge tone="warning" icon="wrench">
            {t('thingsIOwn.badge.service_due')}
          </StatusBadge>
        </li>
      ) : null}
    </ul>
  );
}
