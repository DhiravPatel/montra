import { SubNav } from '@/shared/components/SubNav';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';

/** Pills across the health check screens. */
export function HealthNav() {
  const t = useT();
  return (
    <SubNav
      label={t('healthCheck.nav.label')}
      items={[
        { to: paths.healthCheck, label: t('healthCheck.nav.check'), icon: 'scale', end: true },
        { to: paths.healthCheckSettings, label: t('healthCheck.nav.settings'), icon: 'sliders' },
      ]}
    />
  );
}
