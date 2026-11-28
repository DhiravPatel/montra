import { useT } from '@/shared/i18n/I18nContext';
import { addedByText } from '../labels';
import type { GiftAddedBy } from '../types';

/** Who added an entry: you, the owner or co-editor by name, or "a former editor". */
export function AddedBy({ addedBy }: { addedBy: GiftAddedBy }) {
  const t = useT();
  return <span className="text-sm text-fg-muted">{addedByText(addedBy, t)}</span>;
}
