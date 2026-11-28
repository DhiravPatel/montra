import type { ReactNode } from 'react';
import { useT } from '@/shared/i18n/I18nContext';

interface AlternativeSignInProps {
  /** Whether any alternative is available (the divider renders only then). */
  show: boolean;
  children: ReactNode;
}

/** "or" divider plus the alternative sign-in buttons (passkey, Google). */
export function AlternativeSignIn({ show, children }: AlternativeSignInProps) {
  const t = useT();
  if (!show) return null;
  return (
    <div className="space-y-4" data-alternative-sign-in="">
      <div
        className="flex items-center gap-3 text-xs font-bold tracking-[0.08em] text-fg-muted uppercase"
        aria-hidden="true"
      >
        <span className="h-px flex-1 bg-line" />
        {t('auth.passkey.or')}
        <span className="h-px flex-1 bg-line" />
      </div>
      <div className="space-y-3">{children}</div>
    </div>
  );
}
