import { Component, type ReactNode } from 'react';
import { browserLocales, detectLanguage, resolveFormatLocale } from '@/shared/i18n/languages';
import { createTranslator } from '@/shared/i18n/translate';

interface State {
  failed: boolean;
}

/**
 * Last-resort boundary around the providers. It cannot rely on app context,
 * so it builds its own translator. Error details are not displayed or logged
 * here (they may contain user data); React reports them in development.
 */
export class AppErrorBoundary extends Component<{ children: ReactNode }, State> {
  override state: State = { failed: false };

  static getDerivedStateFromError(): State {
    return { failed: true };
  }

  // No componentDidCatch reporting yet: add one only with a privacy-reviewed
  // error reporter (spec §16: never send personal or financial data).

  override render(): ReactNode {
    if (!this.state.failed) return this.props.children;
    const lang = detectLanguage(browserLocales());
    const t = createTranslator(lang, resolveFormatLocale(lang, browserLocales()));
    return (
      <main id="main" className="brand-backdrop min-h-dvh px-4 py-16 sm:py-24">
        <div className="mx-auto max-w-lg rounded-2xl border border-line bg-surface p-6 text-center shadow-card sm:p-10">
          <h1 className="text-3xl font-extrabold tracking-tight text-fg">
            {t('states.crash.title')}
          </h1>
          <p className="mt-3 text-fg-muted">{t('states.crash.description')}</p>
          <button
            type="button"
            className="mt-6 inline-flex min-h-11 max-w-full items-center justify-center rounded-md border border-transparent bg-accent px-5 py-2 text-sm font-semibold text-on-accent shadow-card transition-colors duration-150 hover:bg-accent-hover motion-reduce:transition-none"
            onClick={() => {
              window.location.reload();
            }}
          >
            {t('states.crash.reload')}
          </button>
        </div>
      </main>
    );
  }
}
