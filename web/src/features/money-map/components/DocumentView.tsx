import { Icon } from '@/shared/components/Icon';
import { formatDate, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { entryTitle, fieldFacts, liveSummary } from '../format';
import { sectionLabel } from '../labels';
import type { MoneyMapDocument } from '../types';

/**
 * A read-only copy exactly as a contact sees it: the permitted sections,
 * "Snapshot as of {date}" and the disclaimer. Used by the snapshot viewer
 * and by "Preview as {contact}".
 */
export function DocumentView({ doc }: { doc: MoneyMapDocument }) {
  const { t, formatLocale } = useI18n();
  const at = parseTimestamp(doc.snapshot_at);
  return (
    <article className="space-y-6" aria-label={t('moneyMap.doc.label', { name: doc.owner_name })}>
      <p className="text-sm font-medium text-fg">
        {doc.kind === 'preview'
          ? t('moneyMap.doc.previewAsOf', { date: at ? formatDate(at, formatLocale) : '' })
          : t('moneyMap.doc.snapshotAsOf', { date: at ? formatDate(at, formatLocale) : '' })}
      </p>
      {doc.sections.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('moneyMap.doc.noSections')}</p>
      ) : null}
      {doc.sections.map((section) => (
        <section
          key={section.key}
          aria-labelledby={`doc-${section.key}`}
          className="rounded-lg bg-surface-muted p-4 sm:p-5"
        >
          <h2 id={`doc-${section.key}`} className="mb-3 text-base font-bold tracking-tight text-fg">
            {t(sectionLabel[section.key])}
          </h2>
          {/* Only the owner's preview says so; a contact's copy shows the masked text as is. */}
          {doc.kind === 'preview' && section.masked ? (
            <p className="mb-3 flex items-start gap-1.5 text-sm text-fg-muted">
              <Icon name="eye-off" className="mt-0.5 size-4" />
              <span>{t('moneyMap.doc.sectionMasked')}</span>
            </p>
          ) : null}
          {section.key === 'letter' ? (
            section.letter ? (
              <p className="whitespace-pre-wrap text-sm text-fg">{section.letter}</p>
            ) : (
              <p className="text-sm text-fg-muted">{t('moneyMap.doc.noLetter')}</p>
            )
          ) : section.items.length === 0 ? (
            <p className="text-sm text-fg-muted">{t('moneyMap.doc.emptySection')}</p>
          ) : (
            <ul className="divide-y divide-line">
              {section.items.map((item, index) => {
                const facts = fieldFacts(item.fields, t, formatLocale);
                return (
                  // Items have no IDs of their own in a copy; their order is fixed.
                  <li key={index} className="py-3 first:pt-0 last:pb-0">
                    <p className="font-semibold text-fg">
                      {entryTitle(item.fields, item.record, t)}
                    </p>
                    {item.record?.available ? (
                      <p className="text-sm text-fg-muted">
                        {liveSummary(item.record, t, formatLocale)}
                      </p>
                    ) : null}
                    {facts.length > 0 ? (
                      <dl className="mt-1 grid gap-x-4 gap-y-1 text-sm sm:grid-cols-[max-content_1fr]">
                        {facts.map((fact) => (
                          <div key={fact.label} className="contents">
                            <dt className="text-fg-muted">{fact.label}</dt>
                            <dd className="whitespace-pre-wrap text-fg">{fact.value}</dd>
                          </div>
                        ))}
                      </dl>
                    ) : null}
                  </li>
                );
              })}
            </ul>
          )}
        </section>
      ))}
      {/* The server's disclaimer is English; show it in the interface language. */}
      <p className="text-sm text-fg-muted">{t('moneyMap.disclaimer')}</p>
    </article>
  );
}
