import { useMutation } from '@tanstack/react-query';
import { useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { PageHeader } from '@/shared/components/PageHeader';
import { useToast } from '@/shared/components/toast/ToastContext';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { moneyMapApi, useSnapshot } from '../api';
import { Disclaimer } from '../components/Disclaimer';
import { DocumentView } from '../components/DocumentView';
import { moneyMapErrorMessage } from '../errors';

/** Saves a blob under a neutral name (no person's name in download lists). */
function saveFile(name: string, blob: Blob) {
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = name;
  link.rel = 'noopener';
  document.body.append(link);
  link.click();
  link.remove();
  // Some browsers read the file after the click returns; release it a minute later.
  setTimeout(() => {
    URL.revokeObjectURL(url);
  }, 60_000);
}

/**
 * The read-only copy released or shared with you: "Snapshot as of {date}",
 * the permitted sections and a watermarked PDF. Every view and download is
 * in the person's access log.
 */
export function MoneyMapSnapshotPage() {
  const t = useT();
  const { snapshotId = '' } = useParams();
  const snapshot = useSnapshot(snapshotId);
  const toast = useToast();
  const title = snapshot.data
    ? t('moneyMap.snapshot.title', { name: snapshot.data.owner_name })
    : t('moneyMap.snapshot.titleGeneric');
  useDocumentTitle(title);
  const download = useMutation({
    mutationFn: () => moneyMapApi.snapshotPdf(snapshotId),
    onSuccess: (blob) => {
      saveFile(`money-map-${new Date().toISOString().slice(0, 10)}.pdf`, blob);
      toast.show({ tone: 'success', title: t('moneyMap.snapshot.downloaded') });
    },
  });
  let content;
  if (snapshot.isPending) content = <LoadingState label={t('moneyMap.snapshot.loading')} />;
  else if (snapshot.isError && hasErrorCode(snapshot.error, 'FORBIDDEN')) {
    content = <PermissionDenied titleAs="h2" />;
  } else if (snapshot.isError) {
    content = hasErrorCode(snapshot.error, 'NOT_FOUND') ? (
      <EmptyState
        titleAs="h2"
        icon="lock"
        title={t('moneyMap.snapshot.notFound')}
        description={t('moneyMap.snapshot.notFoundBody')}
        action={<ButtonLink to={paths.moneyMapTrusted}>{t('moneyMap.snapshot.back')}</ButtonLink>}
      />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('moneyMap.snapshot.error')}
        error={snapshot.error}
        retrying={snapshot.isFetching}
        onRetry={() => {
          void snapshot.refetch();
        }}
      />
    );
  } else {
    content = (
      <div className="space-y-4">
        <FormAlert message={download.isError ? moneyMapErrorMessage(download.error, t) : null} />
        <p className="text-sm text-fg-muted">{t('moneyMap.snapshot.logged')}</p>
        <Card>
          <DocumentView doc={snapshot.data} />
        </Card>
      </div>
    );
  }
  return (
    <>
      <PageHeader
        title={title}
        description={t('moneyMap.snapshot.description')}
        actions={
          snapshot.data ? (
            <Button
              variant="secondary"
              size="sm"
              loading={download.isPending}
              onClick={() => {
                download.mutate();
              }}
            >
              {t('moneyMap.snapshot.download')}
            </Button>
          ) : null
        }
      />
      <Disclaimer />
      {content}
    </>
  );
}
