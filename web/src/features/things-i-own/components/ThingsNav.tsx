import { SubNav } from '@/shared/components/SubNav';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';

/** The Things I Own area: the list, the home inventory and the prompt settings. */
export function ThingsNav() {
  const t = useT();
  return (
    <SubNav
      label={t('thingsIOwn.nav.label')}
      items={[
        { to: paths.thingsIOwn, label: t('thingsIOwn.nav.list'), icon: 'list', end: true },
        { to: paths.thingsIOwnInventory, label: t('thingsIOwn.nav.inventory'), icon: 'table' },
        { to: paths.thingsIOwnSettings, label: t('thingsIOwn.nav.settings'), icon: 'sliders' },
      ]}
    />
  );
}
