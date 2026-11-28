import { useT } from '@/shared/i18n/I18nContext';

/** What Kept means, word for word wherever Kept is shown (spec §4.6). */
export function KeptNote({ className }: { className?: string }) {
  const t = useT();
  return <p className={className ?? 'text-sm text-fg-muted'}>{t('thinkTwice.kept.note')}</p>;
}
