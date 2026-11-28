import { Alert } from '@/shared/components/Alert';
import { Card } from '@/shared/components/Card';
import { LoadingState } from '@/shared/components/states';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { usePreview } from '../api';
import { automationErrorMessage } from '../errors';
import { PreviewResult } from './PreviewResult';

/**
 * The live preview beside the editor: what this draft would change in the
 * last 90 days. Updates a moment after the person stops typing; nothing
 * changes until they save (and saving acts only on new transactions).
 */
export function PreviewPanel({
  preview,
  blocked,
}: {
  preview: ReturnType<typeof usePreview>;
  /** The draft is incomplete: say what is missing instead of asking. */
  blocked: boolean;
}) {
  const { t } = useI18n();
  let content;
  if (blocked) {
    content = <p className="text-sm text-fg-muted">{t('automation.preview.blocked')}</p>;
  } else if (preview.isPending) {
    content = <LoadingState label={t('automation.preview.loading')} />;
  } else if (preview.isError) {
    content = <Alert tone="warning">{automationErrorMessage(preview.error, t)}</Alert>;
  } else {
    content = (
      <div aria-busy={preview.isFetching || undefined}>
        <PreviewResult preview={preview.data} />
      </div>
    );
  }
  return (
    <Card title={t('automation.preview.title')} description={t('automation.preview.description')}>
      <div aria-live="polite" aria-atomic="false">
        {preview.isFetching && !preview.isPending && !blocked ? (
          <p className="sr-only">{t('automation.preview.updating')}</p>
        ) : null}
        {content}
      </div>
    </Card>
  );
}
