import { SubNav } from '@/shared/components/SubNav';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';

export function InvestmentsNav() {
  const t = useT();
  return (
    <SubNav
      label={t('investments.nav.label')}
      items={[
        {
          to: paths.investments,
          label: t('investments.nav.portfolio'),
          icon: 'pie-chart',
          end: true,
        },
        { to: paths.netWorth, label: t('investments.nav.netWorth'), icon: 'line-chart' },
      ]}
    />
  );
}
