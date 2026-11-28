import { SubNav } from '@/shared/components/SubNav';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';

/** The Think Twice area: the list, stats, cooling-off rules and opinions friends asked for. */
export function ThinkTwiceNav() {
  const t = useT();
  return (
    <SubNav
      label={t('thinkTwice.nav.label')}
      items={[
        { to: paths.thinkTwice, label: t('thinkTwice.nav.list'), icon: 'list', end: true },
        { to: paths.thinkTwiceStats, label: t('thinkTwice.nav.stats'), icon: 'bar-chart' },
        { to: paths.thinkTwiceSettings, label: t('thinkTwice.nav.settings'), icon: 'sliders' },
        { to: paths.thinkTwiceBuddy, label: t('thinkTwice.nav.buddy'), icon: 'users' },
      ]}
    />
  );
}
