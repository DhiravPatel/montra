import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useRules, useSuggestions } from '../api';
import { AutomationSubNav } from '../components/AutomationSubNav';
import { RuleList } from '../components/RuleList';
import { RunsCard } from '../components/RunsCard';

/** How many proposals wait in the inbox (nothing when it cannot be read). */
function SuggestionsBanner() {
  const { t } = useI18n();
  const pending = useSuggestions('pending');
  const count = pending.data?.length ?? 0;
  if (count === 0) return null;
  return (
    <Alert tone="info" title={t('automation.list.suggestionsWaiting', { count })} className="mb-6">
      <TextLink to={paths.automationSuggestions}>{t('automation.list.openSuggestions')}</TextLink>
    </Alert>
  );
}

/** The rules list (/automation): order, stats, switches, and the latest runs. */
export function AutomationRulesPage() {
  const { t } = useI18n();
  useDocumentTitle(t('automation.title'));
  const rules = useRules();
  const atCap = rules.isSuccess && rules.data.rules.length >= rules.data.max_rules;

  let content;
  if (rules.isPending) {
    content = (
      <LoadingState label={t('automation.list.loading')}>
        <div className="space-y-3" aria-hidden="true">
          <Skeleton className="h-28 w-full" />
          <Skeleton className="h-28 w-full" />
        </div>
      </LoadingState>
    );
  } else if (rules.isError) {
    content = (
      <ErrorState
        titleAs="h2"
        title={t('automation.list.error')}
        error={rules.error}
        retrying={rules.isFetching}
        onRetry={() => {
          void rules.refetch();
        }}
      />
    );
  } else if (rules.data.rules.length === 0) {
    content = (
      <EmptyState
        titleAs="h2"
        icon="sliders"
        title={t('automation.list.empty')}
        description={t('automation.list.emptyBody')}
        action={<ButtonLink to={paths.automationNew}>{t('automation.list.new')}</ButtonLink>}
      />
    );
  } else {
    const list = rules.data;
    content = (
      <Card
        title={t('automation.list.heading')}
        description={t('automation.list.headingHelp', {
          count: list.rules.length,
          max: list.max_rules,
        })}
      >
        {atCap ? (
          <Alert tone="warning" className="mb-4">
            {t('automation.errors.ruleLimit', { count: list.max_rules })}
          </Alert>
        ) : null}
        {list.unavailable_actions.length > 0 ? (
          <p className="mb-4 text-sm text-fg-muted">
            {t('automation.list.unavailableNote', {
              actions: list.unavailable_actions
                .map((kind) => t(`automation.action.${kind}`))
                .join(', '),
            })}
          </p>
        ) : null}
        <RuleList list={list} atCap={atCap} />
      </Card>
    );
  }

  return (
    <>
      <PageHeader
        title={t('automation.title')}
        description={t('automation.description')}
        actions={
          atCap ? (
            <Button disabled>
              <Icon name="plus" className="size-4" />
              {t('automation.list.new')}
            </Button>
          ) : (
            <ButtonLink to={paths.automationNew}>
              <Icon name="plus" className="size-4" />
              {t('automation.list.new')}
            </ButtonLink>
          )
        }
      />
      <AutomationSubNav />
      <SuggestionsBanner />
      <div className="space-y-6">
        {content}
        <RunsCard />
      </div>
    </>
  );
}
