import type { ReactNode, Ref } from 'react';
import { Icon, type IconName } from '@/shared/components/Icon';
import { useT } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';

interface AuthCardProps {
  title: string;
  description?: ReactNode;
  children: ReactNode;
  footer?: ReactNode;
  headingRef?: Ref<HTMLHeadingElement>;
}

const points: readonly { icon: IconName; key: MessageKey }[] = [
  { icon: 'check-circle', key: 'auth.aside.free' },
  { icon: 'shield-check', key: 'auth.aside.private' },
  { icon: 'download', key: 'auth.aside.yours' },
];

/**
 * Single-task card used by sign-in, sign-up and recovery pages. On wide
 * screens a brand panel sits beside it; it says nothing the form needs, so
 * small screens show the form alone.
 */
export function AuthCard({ title, description, children, footer, headingRef }: AuthCardProps) {
  const t = useT();
  return (
    <div className="brand-backdrop min-h-full">
      <div className="mx-auto grid w-full max-w-md items-center gap-10 px-4 py-10 sm:py-16 lg:max-w-5xl lg:grid-cols-[minmax(0,1fr)_minmax(0,28rem)] lg:gap-14">
        <div className="hero-surface hidden rounded-2xl p-10 lg:block xl:p-12">
          <p className="text-4xl leading-[1.1] font-extrabold tracking-tight text-fg">
            {t('auth.aside.title')}
          </p>
          <p className="mt-4 max-w-sm text-base text-fg-muted">{t('auth.aside.body')}</p>
          <ul className="mt-10 space-y-4">
            {points.map((point) => (
              <li key={point.key} className="flex items-start gap-3 text-sm font-medium text-fg">
                <span className="inline-flex size-9 shrink-0 items-center justify-center rounded-full bg-surface-muted text-accent">
                  <Icon name={point.icon} className="size-4.5" />
                </span>
                <span className="pt-1.5">{t(point.key)}</span>
              </li>
            ))}
          </ul>
        </div>
        <div className="min-w-0">
          <div className="rounded-2xl border border-line bg-surface p-6 shadow-raised sm:p-8">
            <h1
              ref={headingRef}
              tabIndex={-1}
              data-page-heading=""
              className="text-3xl font-extrabold tracking-tight text-fg outline-none"
            >
              {title}
            </h1>
            {description ? <div className="mt-2 text-sm text-fg-muted">{description}</div> : null}
            <div className="mt-6">{children}</div>
          </div>
          {footer ? (
            <div className="mt-6 space-y-2 text-center text-sm text-fg-muted">{footer}</div>
          ) : null}
        </div>
      </div>
    </div>
  );
}
