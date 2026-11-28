import type { ReactNode } from 'react';
import { PageHeader } from '@/shared/components/PageHeader';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';

interface InfoPageProps {
  title: string;
  intro: ReactNode;
  meta?: ReactNode;
  children: ReactNode;
}

/** Long-form public page with a readable measure. */
export function InfoPage({ title, intro, meta, children }: InfoPageProps) {
  useDocumentTitle(title);
  return (
    <div className="brand-backdrop">
      <article className="mx-auto max-w-3xl px-4 py-10 sm:px-6 lg:py-16">
        <PageHeader title={title} description={intro} />
        {meta ? (
          <p className="-mt-2 mb-6 sm:-mt-3 sm:mb-8">
            <span className="inline-flex rounded-full border border-line bg-surface px-3 py-1 text-xs font-semibold text-fg-muted">
              {meta}
            </span>
          </p>
        ) : null}
        <div className="divide-y divide-line rounded-2xl border border-line bg-surface px-5 shadow-card sm:px-8">
          {children}
        </div>
      </article>
    </div>
  );
}

export function InfoSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="space-y-3 py-6 sm:py-8">
      <h2 className="text-xl font-bold tracking-tight text-fg">{title}</h2>
      <div className="space-y-3 leading-relaxed text-fg-muted [&_strong]:text-fg">{children}</div>
    </section>
  );
}

export function InfoList({ items }: { items: readonly ReactNode[] }) {
  return (
    <ul className="list-disc space-y-2 ps-5 marker:text-accent">
      {items.map((item, index) => (
        <li key={index}>{item}</li>
      ))}
    </ul>
  );
}
