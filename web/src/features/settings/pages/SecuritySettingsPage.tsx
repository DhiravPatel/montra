import { PageHeader } from '@/shared/components/PageHeader';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { ChangePasswordCard } from '../components/ChangePasswordCard';
import { LinkedAccountsCard } from '../components/LinkedAccountsCard';
import { PasskeysCard } from '../components/PasskeysCard';
import { SessionsCard } from '../components/SessionsCard';
import { SignOutEverywhereCard } from '../components/SignOutEverywhereCard';
import { TwoStepCard } from '../components/TwoStepCard';
import { HelpGuideLink } from '@/shared/help/HelpGuideLink';

export function SecuritySettingsPage() {
  const t = useT();
  useDocumentTitle(t('settings.security.title'));
  return (
    <>
      <PageHeader
        help={<HelpGuideLink guide="twoStep" />}
        title={t('settings.security.title')}
        description={t('settings.security.description')}
      />
      <div className="space-y-6">
        <PasskeysCard />
        <TwoStepCard />
        <LinkedAccountsCard />
        <SessionsCard />
        <ChangePasswordCard />
        {/* The destructive action is kept apart from everyday security settings. */}
        <div className="border-t border-line pt-6">
          <SignOutEverywhereCard />
        </div>
      </div>
    </>
  );
}
