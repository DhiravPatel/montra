import { SubNav } from '@/shared/components/SubNav';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';

/** Pills across the Weekly Review screens. */
export function ReviewNav() {
  const t = useT();
  return (
    <SubNav
      label={t('weeklyReview.nav.label')}
      items={[
        {
          to: paths.review,
          label: t('weeklyReview.nav.thisWeek'),
          icon: 'check-circle',
          end: true,
        },
        { to: paths.reviewHistory, label: t('weeklyReview.nav.history'), icon: 'history' },
      ]}
    />
  );
}
