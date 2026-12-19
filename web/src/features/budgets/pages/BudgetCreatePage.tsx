import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useNavigate, useSearchParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { budgetPath, paths } from '@/shared/config/paths';
import { financeKeys, invalidateFinance } from '@/shared/finance/keys';
import type { BudgetInput } from '@/shared/finance/types';
import { todayInTimeZone } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n, useT } from '@/shared/i18n/I18nContext';
import { budgetsApi, useBudget } from '../api';
import { BudgetForm } from '../components/BudgetForm';
import {
  type BudgetFormValues,
  copiedBudgetValues,
  newBudgetValues,
  toBudgetInput,
} from '../formValues';

/** A new budget, empty or (`?from=<budget>`) filled in from one of your own. */
export function BudgetCreatePage() {
  const [params] = useSearchParams();
  const from = params.get('from');
  return from ? <CopyBudget key={from} budgetId={from} /> : <NewBudget />;
}

function NewBudget() {
  const t = useT();
  useDocumentTitle(t('budgets.create.title'));
  const user = useCurrentUser();
  return (
    <>
      <PageHeader title={t('budgets.create.title')} description={t('budgets.create.description')} />
      <CreateForm
        initialValues={newBudgetValues(user.base_currency, todayInTimeZone(user.timezone))}
        cancelTo={paths.budgets}
      />
    </>
  );
}

function CopyBudget({ budgetId }: { budgetId: string }) {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('budgets.copy.title'));
  const user = useCurrentUser();
  const query = useBudget(budgetId);

  if (query.isPending) return <LoadingState label={t('budgets.detail.loading')} />;
  if (query.isError) {
    if (hasErrorCode(query.error, 'NOT_FOUND')) {
      return (
        <EmptyState
          titleAs="h2"
          icon="pie-chart"
          title={t('budgets.notFound')}
          description={t('budgets.notFoundBody')}
          action={<ButtonLink to={paths.budgets}>{t('budgets.backToList')}</ButtonLink>}
        />
      );
    }
    return (
      <ErrorState
        titleAs="h2"
        title={t('budgets.detail.error')}
        error={query.error}
        retrying={query.isFetching}
        onRetry={() => {
          void query.refetch();
        }}
      />
    );
  }
  const budget = query.data;
  if (budget.access !== 'owner') {
    return (
      <PermissionDenied
        titleAs="h2"
        title={t('budgets.copy.notYours')}
        description={t('budgets.copy.notYoursBody')}
      />
    );
  }
  return (
    <>
      <PageHeader
        title={t('budgets.copy.title')}
        description={t('budgets.copy.description', { name: budget.name })}
      />
      <div className="mb-6">
        <Alert tone="info">{t('budgets.copy.note')}</Alert>
      </div>
      <CreateForm
        initialValues={copiedBudgetValues(
          budget,
          formatLocale,
          todayInTimeZone(user.timezone),
          (name) => t('budgets.copy.name', { name }),
        )}
        cancelTo={budgetPath(budget.id)}
      />
    </>
  );
}

function CreateForm({
  initialValues,
  cancelTo,
}: {
  initialValues: BudgetFormValues;
  cancelTo: string;
}) {
  const t = useT();
  const toast = useToast();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const create = useMutation({
    mutationFn: (body: BudgetInput) => budgetsApi.create(body),
    onSuccess: (budget) => {
      queryClient.setQueryData(financeKeys.budget(budget.id), budget);
      void invalidateFinance(queryClient);
    },
  });
  return (
    <Card>
      <BudgetForm
        mode="create"
        initialValues={initialValues}
        submitLabel={t('budgets.create.submit')}
        secondaryAction={
          <ButtonLink to={cancelTo} variant="ghost">
            {t('common.cancel')}
          </ButtonLink>
        }
        onSubmit={async (values, amounts) => {
          if (create.isPending) return;
          const budget = await create.mutateAsync(toBudgetInput(values, amounts));
          toast.show({ tone: 'success', title: t('budgets.create.done') });
          void navigate(budgetPath(budget.id));
        }}
      />
    </Card>
  );
}
