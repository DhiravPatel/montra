import { useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { useMoneyMapHome, usePreview } from '../api';
import { Disclaimer } from '../components/Disclaimer';
import { DocumentView } from '../components/DocumentView';

/** "Preview as {contact}": exactly the copy they would get now. */
export function MoneyMapPreviewPage() {
  const t = useT();
  const { contactId = '' } = useParams();
  const home = useMoneyMapHome();
  const preview = usePreview(contactId);
  const name = home.data?.contacts.find((contact) => contact.id === contactId)?.display_name;
  const title = name ? t('moneyMap.preview.title', { name }) : t('moneyMap.preview.titleGeneric');
  useDocumentTitle(title);
  let content;
  if (preview.isPending) content = <LoadingState label={t('moneyMap.preview.loading')} />;
  else if (preview.isError && hasErrorCode(preview.error, 'FORBIDDEN')) {
    content = <PermissionDenied titleAs="h2" />;
  } else if (preview.isError) {
    content = hasErrorCode(preview.error, 'NOT_FOUND') ? (
      <EmptyState
        titleAs="h2"
        icon="alert-circle"
        title={t('moneyMap.preview.notFound')}
        description={t('moneyMap.notFoundBody')}
        action={<ButtonLink to={paths.moneyMap}>{t('moneyMap.backHome')}</ButtonLink>}
      />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('moneyMap.preview.error')}
        error={preview.error}
        retrying={preview.isFetching}
        onRetry={() => {
          void preview.refetch();
        }}
      />
    );
  } else {
    content = (
      <div className="space-y-4">
        {/* Text that looked like a full number, a password or an ID is masked in every copy. */}
        {preview.data.masked ? (
          <Alert tone="warning" title={t('moneyMap.preview.maskedTitle')}>
            {t('moneyMap.preview.masked')}
          </Alert>
        ) : null}
        <Card>
          <DocumentView doc={preview.data} />
        </Card>
      </div>
    );
  }
  return (
    <>
      <PageHeader
        title={title}
        description={t('moneyMap.preview.description')}
        actions={
          <ButtonLink to={paths.moneyMap} variant="secondary" size="sm">
            {t('moneyMap.backHome')}
          </ButtonLink>
        }
      />
      <Disclaimer />
      {content}
    </>
  );
}
