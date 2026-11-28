import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { paths } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';

export function NotFoundPage() {
  const t = useT();
  useDocumentTitle(t('notFound.title'));
  return (
    <div className="brand-backdrop">
      <div className="mx-auto max-w-2xl px-4 py-12 sm:px-6 sm:py-20">
        <div className="rounded-2xl border border-line bg-surface p-6 shadow-card sm:p-10">
          <span className="mb-5 inline-flex size-14 items-center justify-center rounded-2xl bg-accent-soft text-accent">
            <Icon name="search" className="size-6" />
          </span>
          <PageHeader title={t('notFound.title')} description={t('notFound.description')} />
          <ButtonLink to={paths.landing} variant="secondary">
            {t('notFound.home')}
          </ButtonLink>
        </div>
      </div>
    </div>
  );
}
