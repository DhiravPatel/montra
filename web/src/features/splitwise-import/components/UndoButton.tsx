import { useState } from 'react';
import { useAnnounce } from '@/shared/accessibility/AnnouncerContext';
import { Button } from '@/shared/components/Button';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useT } from '@/shared/i18n/I18nContext';
import { splitwiseErrorMessage } from '../errors';
import { useImportAction } from '../useImportAction';

/**
 * Undo an import: every record it added is removed, so the group is exactly
 * as before. Offered while no member changed any of them (the server
 * re-checks and explains when someone did).
 */
export function UndoButton({
  groupId,
  batchId,
  version,
  count,
  label,
}: {
  groupId: string;
  batchId: string;
  version: number;
  count: number;
  /** Names the import for screen readers when several are listed. */
  label?: string;
}) {
  const t = useT();
  const toast = useToast();
  const announce = useAnnounce();
  const [open, setOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const undo = useImportAction(groupId);
  return (
    <>
      <Button
        variant="secondary"
        size="sm"
        aria-label={label}
        onClick={() => {
          setError(null);
          setOpen(true);
        }}
      >
        <Icon name="undo" className="size-4" />
        {t('splitwise.undo.button')}
      </Button>
      <ConfirmDialog
        open={open}
        onOpenChange={(next) => {
          if (!undo.isPending) setOpen(next);
        }}
        title={t('splitwise.undo.title')}
        description={t('splitwise.undo.body', { count })}
        confirmLabel={t('splitwise.undo.confirm')}
        tone="danger"
        pending={undo.isPending}
        error={error}
        onConfirm={() => {
          if (undo.isPending) return;
          setError(null);
          undo.mutate(
            { batchId, action: 'undo', version },
            {
              onSuccess: (batch) => {
                setOpen(false);
                const message = t('splitwise.undo.done', { count: batch.imported_count || count });
                toast.show({ tone: 'success', title: message });
                announce(message);
              },
              onError: (failure) => {
                setError(splitwiseErrorMessage(failure, t));
              },
            },
          );
        }}
      />
    </>
  );
}
