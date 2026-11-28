import { useT } from '@/shared/i18n/I18nContext';
import { Icon } from './Icon';
import { TextLink } from './TextLink';

interface FilterNoticeProps {
  /** What the list is narrowed to, in words (no values that identify anyone). */
  label: string;
  /** Where "Show all" goes: the same screen without this filter. */
  clearTo: string;
}

/**
 * Says that a list is narrowed by a filter from a link (for example a
 * Weekly Review task) and offers the whole list. The text says it, not
 * colour.
 */
export function FilterNotice({ label, clearTo }: FilterNoticeProps) {
  const t = useT();
  return (
    <div
      role="status"
      className="mb-4 flex flex-wrap items-center gap-x-3 gap-y-1 rounded-lg bg-surface-muted p-3 text-sm text-fg"
      data-testid="filter-notice"
    >
      <Icon name="filter" className="size-4 shrink-0 text-fg-muted" />
      <p className="min-w-0 flex-1">
        <span className="font-semibold">{t('common.filtered')}</span> {label}
      </p>
      <TextLink to={clearTo}>{t('common.showAll')}</TextLink>
    </div>
  );
}
