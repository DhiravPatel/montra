import { useState } from 'react';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Disclosure } from '@/shared/components/Disclosure';
import { Icon } from '@/shared/components/Icon';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { describeError } from '@/shared/i18n/describeError';
import { useI18n } from '@/shared/i18n/I18nContext';
import { trackItemPath, useDismissTrackPrompt, useTrackPrompt } from '../trackPrompt';

/**
 * The gentle "Track warranty?" card on a large expense (spec §5.4 A), shown
 * only when the person's rule matches; "Why am I seeing this" names the
 * rule, and "Don't ask again for this" hides it for this expense for good.
 * Nothing shows while it loads or when the prompt can't be read.
 */
export function TrackItemCard({ transactionId }: { transactionId: string }) {
  const { t } = useI18n();
  const toast = useToast();
  const formatMoney = useFormatMoney();
  const prompt = useTrackPrompt(transactionId, true);
  const dismiss = useDismissTrackPrompt(transactionId);
  const [error, setError] = useState<string | null>(null);
  if (!prompt.data?.show) return null;
  const data = prompt.data;
  return (
    <section
      aria-labelledby="track-warranty-title"
      className="space-y-3 rounded-2xl border border-line bg-surface p-5 shadow-card"
    >
      <h2
        id="track-warranty-title"
        className="flex items-center gap-2 text-lg font-bold tracking-tight text-fg"
      >
        <Icon name="shield-check" className="size-5 text-accent" />
        {t('transactions.track.title')}
      </h2>
      <p className="text-fg">{t('transactions.track.body')}</p>
      <FormAlert message={error} />
      <Disclosure summary={t('transactions.track.why')}>
        <p className="text-sm text-fg">
          {data.category_name
            ? t('transactions.track.reason', {
                amount: formatMoney(data.threshold),
                category: data.category_name,
              })
            : t('transactions.track.reasonNoCategory', { amount: formatMoney(data.threshold) })}
        </p>
        <p className="mt-1 text-sm text-fg-muted">{t('transactions.track.settingsHint')}</p>
      </Disclosure>
      <div className="flex flex-wrap gap-2">
        <ButtonLink to={trackItemPath(transactionId)} size="sm">
          <Icon name="plus" className="size-4" />
          {t('transactions.track.action')}
        </ButtonLink>
        <Button
          size="sm"
          variant="secondary"
          loading={dismiss.isPending}
          onClick={() => {
            setError(null);
            dismiss.mutate(undefined, {
              onSuccess: () => {
                toast.show({ tone: 'success', title: t('transactions.track.dismissed') });
              },
              onError: (failure) => {
                setError(describeError(failure, t));
              },
            });
          }}
        >
          {t('transactions.track.dismiss')}
        </Button>
        <ButtonLink to={paths.thingsIOwnSettings} size="sm" variant="ghost">
          {t('transactions.track.settings')}
        </ButtonLink>
      </div>
    </section>
  );
}
