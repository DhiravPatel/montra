import { Button } from '@/shared/components/Button';
import { Icon, type IconName } from '@/shared/components/Icon';
import { useT } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';

const points: readonly { icon: IconName; title: MessageKey; body: MessageKey }[] = [
  { icon: 'check-circle', title: 'onboarding.welcome.free', body: 'onboarding.welcome.freeBody' },
  { icon: 'lock', title: 'onboarding.welcome.private', body: 'onboarding.welcome.privateBody' },
  { icon: 'pencil', title: 'onboarding.welcome.manual', body: 'onboarding.welcome.manualBody' },
];

interface WelcomeStepProps {
  onStart: () => void;
  onSkipAll: () => void;
  skipping: boolean;
}

export function WelcomeStep({ onStart, onSkipAll, skipping }: WelcomeStepProps) {
  const t = useT();
  return (
    <div className="space-y-6">
      <p className="text-fg">{t('onboarding.welcome.body')}</p>
      <ul className="grid gap-3 sm:grid-cols-3">
        {points.map((point) => (
          <li key={point.title} className="rounded-lg bg-surface-muted p-4">
            <span className="inline-flex size-10 items-center justify-center rounded-full bg-surface text-accent">
              <Icon name={point.icon} />
            </span>
            <p className="mt-3 font-semibold text-fg">{t(point.title)}</p>
            <p className="mt-1 text-sm text-fg-muted">{t(point.body)}</p>
          </li>
        ))}
      </ul>
      <p className="text-sm text-fg-muted">{t('onboarding.welcome.optional')}</p>
      <div className="flex flex-col-reverse gap-3 border-t border-line pt-6 sm:flex-row sm:justify-end">
        <Button variant="ghost" loading={skipping} onClick={onSkipAll}>
          {t('onboarding.skipAll')}
        </Button>
        <Button onClick={onStart} disabled={skipping}>
          {t('onboarding.welcome.start')}
        </Button>
      </div>
    </div>
  );
}
