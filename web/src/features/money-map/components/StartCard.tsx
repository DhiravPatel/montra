import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useT } from '@/shared/i18n/I18nContext';
import { afterMapWrite, moneyMapApi } from '../api';
import { moneyMapErrorMessage } from '../errors';

/** The explainer before a map exists: what it is, what is never stored, how release works. */
export function StartCard() {
  const t = useT();
  const queryClient = useQueryClient();
  const start = useMutation({
    mutationFn: moneyMapApi.start,
    onSuccess: (home) => {
      afterMapWrite(queryClient, home);
    },
  });
  return (
    <Card title={t('moneyMap.start.title')} description={t('moneyMap.start.description')}>
      <div className="grid gap-3 text-sm text-fg lg:grid-cols-3">
        <section aria-labelledby="mm-what" className="space-y-1 rounded-lg bg-surface-muted p-4">
          <h3 id="mm-what" className="font-bold">
            {t('moneyMap.start.whatTitle')}
          </h3>
          <p className="text-fg-muted">{t('moneyMap.start.what')}</p>
        </section>
        <section aria-labelledby="mm-never" className="space-y-1 rounded-lg bg-surface-muted p-4">
          <h3 id="mm-never" className="font-bold">
            {t('moneyMap.start.neverTitle')}
          </h3>
          <p className="text-fg-muted">{t('moneyMap.start.never')}</p>
        </section>
        <section aria-labelledby="mm-release" className="space-y-1 rounded-lg bg-surface-muted p-4">
          <h3 id="mm-release" className="font-bold">
            {t('moneyMap.start.releaseTitle')}
          </h3>
          <p className="text-fg-muted">{t('moneyMap.start.release')}</p>
        </section>
        <div className="space-y-4 pt-2 lg:col-span-3">
          <FormAlert message={start.isError ? moneyMapErrorMessage(start.error, t) : null} />
          <Button
            loading={start.isPending}
            onClick={() => {
              start.mutate();
            }}
          >
            {t('moneyMap.start.action')}
          </Button>
        </div>
      </div>
    </Card>
  );
}
