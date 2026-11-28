import { SubNav } from '@/shared/components/SubNav';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';

/** Accounts and payment methods are two views of the same area. */
export function AccountsSubNav() {
  const t = useT();
  return (
    <SubNav
      label={t('accounts.subnav.label')}
      items={[
        { to: paths.accounts, label: t('accounts.subnav.accounts'), icon: 'wallet', end: true },
        {
          to: paths.paymentMethods,
          label: t('accounts.subnav.paymentMethods'),
          icon: 'credit-card',
        },
      ]}
    />
  );
}
