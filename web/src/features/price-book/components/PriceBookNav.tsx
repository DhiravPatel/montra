import { SubNav } from '@/shared/components/SubNav';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';

/** The Price Book area: the products, My inflation and the hint settings. */
export function PriceBookNav() {
  const t = useT();
  return (
    <SubNav
      label={t('priceBook.nav.label')}
      items={[
        { to: paths.priceBook, label: t('priceBook.nav.products'), icon: 'tag', end: true },
        { to: paths.priceBookInflation, label: t('priceBook.nav.inflation'), icon: 'trending-up' },
        { to: paths.priceBookSettings, label: t('priceBook.nav.settings'), icon: 'sliders' },
      ]}
    />
  );
}
