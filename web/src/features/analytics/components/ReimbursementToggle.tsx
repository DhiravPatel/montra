import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api } from '@/shared/api/client';
import { hasErrorCode } from '@/shared/api/errors';
import { apiData } from '@/shared/api/request';
import { Checkbox } from '@/shared/components/Checkbox';
import { invalidateFinance } from '@/shared/finance/keys';
import { FormAlert } from '@/shared/forms/FormAlert';
import { describeError } from '@/shared/i18n/describeError';
import { useT } from '@/shared/i18n/I18nContext';

const settingsKey = ['finance', 'claims', 'settings'] as const;

/**
 * "Net of reimbursements" (Reimbursement Claims, WAVE3 §4): one saved
 * setting, so Dashboard, Analytics and Reports always use the same view.
 * Turning it off shows gross spending (what employers paid back stays in).
 */
export function ReimbursementToggle() {
  const t = useT();
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const settings = useQuery({
    queryKey: settingsKey,
    queryFn: ({ signal }) => apiData(api.GET('/claims/settings', { signal })),
  });
  const save = useMutation({
    mutationFn: (net: boolean) =>
      apiData(
        api.PATCH('/claims/settings', {
          body: { version: settings.data?.version ?? 0, net_of_reimbursements: net },
        }),
      ),
    onSuccess: (next) => {
      queryClient.setQueryData(settingsKey, next);
    },
    // A change made elsewhere (409) or any failure: reload the setting and say so.
    onError: (failure) => {
      setError(
        hasErrorCode(failure, 'VERSION_CONFLICT')
          ? t('analytics.reimbursements.saveError')
          : describeError(failure, t),
      );
      void settings.refetch();
    },
    onSettled: () => invalidateFinance(queryClient),
  });
  if (!settings.isSuccess) return null;
  return (
    <div className="mb-5 space-y-2 px-1">
      <FormAlert message={error} />
      <Checkbox
        label={t('analytics.reimbursements.net')}
        description={t('analytics.reimbursements.netHelp')}
        checked={settings.data.net_of_reimbursements}
        disabled={save.isPending}
        onChange={(event) => {
          setError(null);
          save.mutate(event.target.checked);
        }}
      />
    </div>
  );
}
