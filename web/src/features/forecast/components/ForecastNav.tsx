import { SubNav } from '@/shared/components/SubNav';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';

/** Pills across the three forecast screens. */
export function ForecastNav() {
  const t = useT();
  return (
    <SubNav
      label={t('forecast.nav.label')}
      items={[
        { to: paths.forecast, label: t('forecast.nav.forecast'), icon: 'line-chart', end: true },
        { to: paths.forecastPlanned, label: t('forecast.nav.planned'), icon: 'calendar' },
        { to: paths.forecastSettings, label: t('forecast.nav.settings'), icon: 'sliders' },
      ]}
    />
  );
}
