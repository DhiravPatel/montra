import { Icon } from '@/shared/components/Icon';
import { IconButton } from '@/shared/components/IconButton';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { addedByLabel, quantityLabel, tickedByLabel } from '../labels';
import type { ShoppingItem } from '../types';
import { Estimate } from './Estimate';

interface Props {
  item: ShoppingItem;
  /** The tick shown: the server's, or a tick still on its way. */
  ticked: boolean;
  pending: boolean;
  canEdit: boolean;
  onTick: (ticked: boolean) => void;
  onEdit: () => void;
}

/**
 * One item, built for the store: the whole leading area is a large tick
 * target (at least 48 px), the state is a box with a check AND words (never
 * colour alone), and who ticked it is written out.
 */
export function ItemRow({ item, ticked, pending, canEdit, onTick, onEdit }: Props) {
  const t = useT();
  const qty = quantityLabel(t, item);
  const added = item.added_by ? addedByLabel(t, item.added_by) : null;
  return (
    <li className="flex min-h-14 items-stretch gap-2 py-2">
      <button
        type="button"
        role="checkbox"
        aria-checked={ticked}
        aria-busy={pending}
        disabled={!canEdit}
        aria-label={
          ticked
            ? t('shopping.items.untick', { name: item.name })
            : t('shopping.items.tick', { name: item.name })
        }
        onClick={() => {
          onTick(!ticked);
        }}
        className={cx(
          'flex min-h-12 min-w-0 flex-1 items-center gap-3 rounded-lg px-2 py-2 text-start',
          'transition-colors duration-150 hover:bg-surface-muted motion-reduce:transition-none',
          'focus-visible:outline-2 focus-visible:outline-focus disabled:cursor-default disabled:hover:bg-transparent',
        )}
      >
        <span
          aria-hidden="true"
          className={cx(
            'inline-flex size-8 shrink-0 items-center justify-center rounded-md border-2',
            ticked ? 'border-accent bg-accent text-on-accent' : 'border-line-strong bg-surface',
          )}
        >
          {ticked ? <Icon name="check-circle" className="size-5" /> : null}
        </span>
        <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
          <span
            className={cx('block font-semibold text-fg', ticked && 'text-fg-muted line-through')}
          >
            {item.name}
            {qty ? <span className="font-normal text-fg-muted"> · {qty}</span> : null}
          </span>
          {item.note ? <span className="block text-sm text-fg-muted">{item.note}</span> : null}
          {ticked && item.ticked_by ? (
            <span className="block text-sm text-fg-muted">{tickedByLabel(t, item.ticked_by)}</span>
          ) : null}
          {added ? <span className="block text-xs text-fg-muted">{added}</span> : null}
        </span>
        <span className="max-w-[45%] shrink-0">
          <Estimate item={item} />
        </span>
      </button>
      {canEdit ? (
        <IconButton
          icon="pencil"
          label={t('shopping.items.edit', { name: item.name })}
          onClick={onEdit}
          className="size-12 self-center"
        />
      ) : null}
    </li>
  );
}
