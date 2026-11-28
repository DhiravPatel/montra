import { SubNav } from '@/shared/components/SubNav';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';

/** Your map, and the people who named you as a trusted contact. */
export function MoneyMapNav() {
  const t = useT();
  return (
    <SubNav
      label={t('moneyMap.nav.label')}
      items={[
        { to: paths.moneyMap, label: t('moneyMap.nav.mine'), icon: 'book-open', end: true },
        { to: paths.moneyMapTrusted, label: t('moneyMap.nav.trusted'), icon: 'users' },
      ]}
    />
  );
}
