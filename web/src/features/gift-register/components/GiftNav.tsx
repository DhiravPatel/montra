import { SubNav } from '@/shared/components/SubNav';
import { paths, withQuery } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { useRegisterParam } from '../api';

/** The Gift Register area. A co-edited register stays open across the tabs (?register=). */
export function GiftNav() {
  const t = useT();
  const register = useRegisterParam();
  const to = (path: string) => withQuery(path, { register });
  return (
    <SubNav
      label={t('gifts.nav.label')}
      items={[
        { to: to(paths.gifts), label: t('gifts.nav.home'), icon: 'home', end: true },
        { to: to(paths.giftFamilies), label: t('gifts.nav.families'), icon: 'users' },
        { to: to(paths.giftEvents), label: t('gifts.nav.events'), icon: 'calendar' },
        { to: to(paths.giftSeasons), label: t('gifts.nav.seasons'), icon: 'pie-chart' },
        { to: to(paths.giftSettings), label: t('gifts.nav.settings'), icon: 'sliders' },
      ]}
    />
  );
}
