import { useState } from 'react';
import { useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useRule } from '../api';
import { RuleEditor } from '../components/RuleEditor';

function BackLink() {
  const { t } = useI18n();
  return (
    <p className="mb-2">
      <TextLink to={paths.automation}>
        <Icon name="arrow-left" className="me-1 inline size-4" />
        {t('automation.backToRules')}
      </TextLink>
    </p>
  );
}

/** A new rule (/automation/new). */
export function AutomationNewRulePage() {
  const { t } = useI18n();
  useDocumentTitle(t('automation.editor.newTitle'));
  return (
    <>
      <BackLink />
      <PageHeader
        title={t('automation.editor.newTitle')}
        description={t('automation.editor.description')}
      />
      <RuleEditor rule={null} onReload={() => undefined} />
    </>
  );
}

/** A saved rule (/automation/:ruleId): edit it, preview it and apply it to the past. */
export function AutomationRuleEditorPage() {
  const { t } = useI18n();
  const { ruleId = '' } = useParams();
  const rule = useRule(ruleId);
  const [generation, setGeneration] = useState(0);
  const [notice, setNotice] = useState<string | null>(null);
  useDocumentTitle(rule.data ? rule.data.name : t('automation.editor.editTitle'));

  if (!rule.isSuccess) {
    let state;
    if (rule.isPending) {
      state = (
        <LoadingState label={t('automation.editor.loading')}>
          <div className="space-y-6" aria-hidden="true">
            <Skeleton className="h-9 w-1/2" />
            <Skeleton className="h-64 w-full" />
          </div>
        </LoadingState>
      );
    } else if (hasErrorCode(rule.error, 'NOT_FOUND')) {
      state = (
        <EmptyState
          titleAs="h2"
          icon="sliders"
          title={t('automation.editor.notFound')}
          description={t('automation.editor.notFoundBody')}
          action={<ButtonLink to={paths.automation}>{t('automation.backToRules')}</ButtonLink>}
        />
      );
    } else {
      state = (
        <ErrorState
          titleAs="h2"
          title={t('automation.editor.error')}
          error={rule.error}
          retrying={rule.isFetching}
          onRetry={() => {
            void rule.refetch();
          }}
        />
      );
    }
    return (
      <>
        <BackLink />
        <PageHeader title={t('automation.editor.editTitle')} />
        {state}
      </>
    );
  }

  return (
    <>
      <BackLink />
      <PageHeader
        title={t('automation.editor.editHeading', { name: rule.data.name })}
        description={t('automation.editor.description')}
      />
      {notice ? (
        <Alert tone="warning" live="assertive" className="mb-6">
          {notice}
        </Alert>
      ) : null}
      <RuleEditor
        key={`${rule.data.id}-${String(generation)}`}
        rule={rule.data}
        onReload={(refetch) => {
          if (!refetch) {
            setNotice(null);
            setGeneration((n) => n + 1);
            return;
          }
          setNotice(t('automation.errors.changedReloaded'));
          void rule.refetch().then(() => {
            setGeneration((n) => n + 1);
          });
        }}
      />
    </>
  );
}
