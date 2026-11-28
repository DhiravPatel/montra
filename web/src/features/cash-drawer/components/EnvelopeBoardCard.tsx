import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { Skeleton } from '@/shared/components/Skeleton';
import { useToast } from '@/shared/components/toast/ToastContext';
import { accountCashCountPath, withQuery } from '@/shared/config/paths';
import { invalidateFinance } from '@/shared/finance/keys';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cashDrawerApi, useEnvelopeBoard } from '../api';
import { cashDrawerErrorMessage } from '../errors';
import type { Envelope } from '../types';
import { CashExpenseDialog } from './CashExpenseDialog';
import { EnvelopeDialog, MoveDialog, SplitDialog } from './EnvelopeDialogs';

/**
 * Envelope board (§7.3 C): each envelope's balance against its target and
 * Unassigned; together they always equal the drawer's balance. After an ATM
 * withdrawal (`fillPrompt`) it offers to fill the envelopes (§7.3 C.3).
 */
export function EnvelopeBoardCard({
  accountId,
  active,
  fillPrompt = false,
  onFillPromptClose,
}: {
  accountId: string;
  active: boolean;
  /** Cash just came in (an ATM withdrawal): offer to fill the envelopes. */
  fillPrompt?: boolean;
  onFillPromptClose?: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const board = useEnvelopeBoard(accountId);
  const [editing, setEditing] = useState<Envelope | null>(null);
  const [envelopeOpen, setEnvelopeOpen] = useState(false);
  const [splitOpen, setSplitOpen] = useState(false);
  const [moveOpen, setMoveOpen] = useState(false);
  const [expenseOpen, setExpenseOpen] = useState(false);
  const [archiving, setArchiving] = useState<Envelope | null>(null);
  const [archiveError, setArchiveError] = useState<string | null>(null);
  const closeArchive = () => {
    setArchiving(null);
    setArchiveError(null);
  };
  const archive = useMutation({
    mutationFn: (e: Envelope) => cashDrawerApi.archiveEnvelope(e.id, e.version),
    onSuccess: () => {
      void invalidateFinance(queryClient);
      toast.show({ tone: 'success', title: t('cashDrawer.envelopes.archived') });
      closeArchive();
    },
    onError: async (e, envelope) => {
      if (hasErrorCode(e, 'VERSION_CONFLICT')) {
        // Changed elsewhere: reload the board and ask again with the fresh version.
        const fresh = await board.refetch();
        const latest = fresh.data?.envelopes.find(
          (x) => x.id === envelope.id && x.status === 'active',
        );
        if (latest) {
          setArchiving(latest);
          setArchiveError(t('cashDrawer.envelopes.archiveReloaded'));
          return;
        }
        toast.show({ tone: 'info', title: t('cashDrawer.envelopes.gone') });
        closeArchive();
        return;
      }
      toast.show({ tone: 'danger', title: cashDrawerErrorMessage(e, t, formatLocale) });
      if (hasErrorCode(e, 'NOT_FOUND')) void board.refetch();
      closeArchive();
    },
  });

  let body;
  if (board.isPending) {
    body = <Skeleton className="h-32 w-full" />;
  } else if (board.isError) {
    body = (
      <Alert tone="danger" title={t('cashDrawer.envelopes.error')}>
        <Button
          size="sm"
          variant="secondary"
          onClick={() => {
            void board.refetch();
          }}
        >
          {t('common.retry')}
        </Button>
      </Alert>
    );
  } else {
    const b = board.data;
    const hasEnvelopes = b.envelopes.some((e) => e.status === 'active');
    body = (
      <div className="space-y-4">
        {fillPrompt && active && hasEnvelopes ? (
          <Alert tone="info" live="polite" title={t('cashDrawer.fillPrompt.title')}>
            <p>{t('cashDrawer.fillPrompt.body')}</p>
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                // The split starts from the balance: wait for the one with the withdrawal.
                loading={board.isFetching}
                onClick={() => {
                  onFillPromptClose?.();
                  setSplitOpen(true);
                }}
              >
                {t('cashDrawer.fillPrompt.fill')}
              </Button>
              <Button
                size="sm"
                variant="secondary"
                onClick={() => {
                  onFillPromptClose?.();
                }}
              >
                {t('cashDrawer.fillPrompt.dismiss')}
              </Button>
            </div>
          </Alert>
        ) : null}
        {b.envelopes.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('cashDrawer.envelopes.empty')}</p>
        ) : (
          <ul className="grid gap-3 sm:grid-cols-2">
            {b.envelopes.map((e) => (
              <li key={e.id} className="rounded-lg bg-surface-muted p-4">
                <div className="flex items-start gap-3">
                  <span
                    className="mt-1.5 size-3.5 shrink-0 rounded-full"
                    style={{ backgroundColor: e.color }}
                    aria-hidden="true"
                  />
                  <div className="min-w-0 flex-1">
                    <h3 className="font-semibold text-fg">{e.name}</h3>
                    <p className="text-2xl font-bold tracking-tight text-fg">
                      <MoneyText money={e.balance} emphasis={e.negative ? 'signed' : 'none'} />
                    </p>
                    {e.monthly_target ? (
                      <p className="text-sm text-fg-muted">
                        {t('cashDrawer.envelopes.targetOf')} <MoneyText money={e.monthly_target} />
                      </p>
                    ) : null}
                    {e.category_name ? (
                      <p className="text-sm text-fg-muted">
                        {t('cashDrawer.envelopes.linkedTo', { name: e.category_name })}
                      </p>
                    ) : null}
                    {e.negative ? (
                      <p className="text-sm font-medium text-danger">
                        <Icon name="alert-triangle" className="me-1 inline size-4" />
                        {t('cashDrawer.envelopes.negative')}
                      </p>
                    ) : null}
                  </div>
                </div>
                {active ? (
                  <div className="mt-3 flex flex-wrap gap-2">
                    <ButtonLink
                      size="sm"
                      variant="secondary"
                      to={withQuery(accountCashCountPath(accountId), { envelope: e.id })}
                    >
                      {t('cashDrawer.envelopes.count', { name: e.name })}
                    </ButtonLink>
                    <Button
                      size="sm"
                      variant="ghost"
                      aria-label={t('cashDrawer.envelopes.edit', { name: e.name })}
                      onClick={() => {
                        setEditing(e);
                        setEnvelopeOpen(true);
                      }}
                    >
                      <Icon name="pencil" className="size-4" />
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      aria-label={t('cashDrawer.envelopes.archive', { name: e.name })}
                      onClick={() => {
                        setArchiving(e);
                      }}
                    >
                      <Icon name="archive" className="size-4" />
                    </Button>
                  </div>
                ) : null}
              </li>
            ))}
          </ul>
        )}
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-surface-muted px-4 py-3">
          <p>
            <span className="text-sm text-fg-muted">{t('cashDrawer.envelopes.unassigned')}: </span>
            <MoneyText money={b.unassigned} emphasis="signed" className="font-semibold" />
          </p>
          <p className="text-sm text-fg-muted">
            {t('cashDrawer.envelopes.sumNote')} <MoneyText money={b.balance} />
          </p>
        </div>
        {active ? (
          <div className="flex flex-wrap gap-2">
            <Button
              className="min-h-12"
              onClick={() => {
                setEditing(null);
                setEnvelopeOpen(true);
              }}
            >
              <Icon name="plus" className="size-4" />
              {t('cashDrawer.envelopes.add')}
            </Button>
            {b.envelopes.length > 0 ? (
              <>
                <Button
                  variant="secondary"
                  className="min-h-12"
                  onClick={() => {
                    setSplitOpen(true);
                  }}
                >
                  {t('cashDrawer.envelopes.fill')}
                </Button>
                <Button
                  variant="secondary"
                  className="min-h-12"
                  onClick={() => {
                    setMoveOpen(true);
                  }}
                >
                  <Icon name="arrow-left-right" className="size-4" />
                  {t('cashDrawer.envelopes.move')}
                </Button>
              </>
            ) : null}
            <Button
              variant="secondary"
              className="min-h-12"
              onClick={() => {
                setExpenseOpen(true);
              }}
            >
              {t('cashDrawer.expense.open')}
            </Button>
          </div>
        ) : null}
        <EnvelopeDialog
          board={b}
          envelope={editing}
          open={envelopeOpen}
          onOpenChange={setEnvelopeOpen}
        />
        <SplitDialog board={b} open={splitOpen} onOpenChange={setSplitOpen} />
        <MoveDialog board={b} open={moveOpen} onOpenChange={setMoveOpen} />
        <CashExpenseDialog board={b} open={expenseOpen} onOpenChange={setExpenseOpen} />
        <ConfirmDialog
          open={archiving !== null}
          onOpenChange={(open) => {
            if (!open) closeArchive();
          }}
          title={t('cashDrawer.envelopes.archiveTitle', { name: archiving?.name ?? '' })}
          description={t('cashDrawer.envelopes.archiveBody')}
          confirmLabel={t('cashDrawer.envelopes.archiveConfirm')}
          tone="primary"
          pending={archive.isPending}
          error={archiveError}
          onConfirm={() => {
            if (archiving) {
              setArchiveError(null);
              archive.mutate(archiving);
            }
          }}
        />
      </div>
    );
  }
  return (
    <Card
      title={t('cashDrawer.envelopes.title')}
      description={t('cashDrawer.envelopes.description')}
    >
      {body}
    </Card>
  );
}
