import { SubNav } from '@/shared/components/SubNav';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';

/** Rules and the suggestions inbox are two views of one area. */
export function AutomationSubNav() {
  const t = useT();
  return (
    <SubNav
      label={t('automation.nav.label')}
      items={[
        { to: paths.automation, label: t('automation.nav.rules'), icon: 'sliders', end: true },
        { to: paths.automationSuggestions, label: t('automation.nav.suggestions'), icon: 'inbox' },
      ]}
    />
  );
}
