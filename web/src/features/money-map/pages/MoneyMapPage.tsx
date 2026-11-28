import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { PageHeader } from '@/shared/components/PageHeader';
import { ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { useMoneyMapHome } from '../api';
import { AccessLogCard } from '../components/AccessLogCard';
import { ContactsCard } from '../components/ContactsCard';
import { Disclaimer } from '../components/Disclaimer';
import { MoneyMapNav } from '../components/MoneyMapNav';
import { ReleaseCard } from '../components/ReleaseCard';
import { RulesCard } from '../components/RulesCard';
import { SectionsCard } from '../components/SectionsCard';
import { StartCard } from '../components/StartCard';

/**
 * Money Map home (spec §8.7): sections with completeness, review dates,
 * trusted contacts, release rules, where release stands and the access log.
 */
export function MoneyMapPage() {
  const t = useT();
  useDocumentTitle(t('moneyMap.documentTitle'));
  const home = useMoneyMapHome();
  /** A rules save refused as stale: said above the reloaded rules. */
  const [rulesConflict, setRulesConflict] = useState<string | null>(null);
  let content;
  if (home.isPending) content = <LoadingState label={t('moneyMap.loading')} />;
  else if (home.isError) {
    content = hasErrorCode(home.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('moneyMap.error')}
        error={home.error}
        retrying={home.isFetching}
        onRetry={() => {
          void home.refetch();
        }}
      />
    );
  } else if (!home.data.started) {
    content = <StartCard />;
  } else {
    content = (
      <div className="space-y-6">
        <ReleaseCard home={home.data} />
        <SectionsCard home={home.data} />
        <ContactsCard home={home.data} />
        <RulesCard
          key={home.data.version}
          home={home.data}
          conflict={rulesConflict}
          onConflictChange={setRulesConflict}
        />
        <AccessLogCard />
      </div>
    );
  }
  return (
    <>
      <PageHeader
        title={t('moneyMap.title')}
        description={t('moneyMap.description')}
        actions={
          <ButtonLink to={paths.moneyMapTrusted} variant="secondary" size="sm">
            {t('moneyMap.nav.trusted')}
          </ButtonLink>
        }
      />
      <MoneyMapNav />
      <Disclaimer />
      {content}
    </>
  );
}
