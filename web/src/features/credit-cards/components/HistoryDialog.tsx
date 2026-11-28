import { Dialog } from '@/shared/components/Dialog';
import { MoneyText } from '@/shared/components/MoneyText';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { formatDateTime, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useStatementHistory } from '../api';
import { revisionChangeLabel } from '../labels';
import { QueryState } from './States';

/** Every revision of a recorded statement (recorded, edited, voided), newest first. */
export function HistoryDialog({
  cardId,
  statementId,
  onClose,
}: {
  cardId: string;
  statementId: string | null;
  onClose: () => void;
}) {
  const { t } = useI18n();
  return (
    <Dialog
      open={statementId !== null}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      title={t('creditCards.history.title')}
      description={t('creditCards.history.description')}
      size="lg"
    >
      {statementId ? <HistoryBody cardId={cardId} statementId={statementId} /> : null}
    </Dialog>
  );
}

function HistoryBody({ cardId, statementId }: { cardId: string; statementId: string }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const history = useStatementHistory(cardId, statementId);
  if (history.isPending || history.isError) {
    return (
      <QueryState
        isPending={history.isPending}
        error={history.error}
        retrying={history.isFetching}
        onRetry={() => {
          void history.refetch();
        }}
        loadingLabel={t('creditCards.history.loading')}
        errorTitle={t('creditCards.history.error')}
        titleAs="p"
      />
    );
  }
  const data = history.data;
  return (
    <div className="space-y-3">
      <p className="text-sm text-fg">
        {t('creditCards.history.for', {
          date: formatLocalDate(data.statement_date, formatLocale),
        })}
        {data.voided ? ` ${t('creditCards.history.voided')}` : ''}
      </p>
      <ol className="space-y-3">
        {data.revisions.map((revision) => {
          const at = parseTimestamp(revision.created_at);
          return (
            <li key={revision.revision} className="rounded-lg bg-surface-muted p-4 text-sm">
              <p className="font-semibold text-fg">
                {t('creditCards.history.revision', {
                  number: revision.revision,
                  change: t(revisionChangeLabel[revision.change]),
                })}
                {at ? (
                  <span className="font-normal text-fg-muted">
                    {' · '}
                    {formatDateTime(at, formatLocale, user.timezone)}
                  </span>
                ) : null}
              </p>
              <dl className="mt-2 grid gap-x-4 gap-y-1 sm:grid-cols-2">
                <div>
                  <dt className="text-fg-muted">{t('creditCards.statement.amount')}</dt>
                  <dd>
                    <MoneyText money={revision.statement_amount} />
                  </dd>
                </div>
                <div>
                  <dt className="text-fg-muted">{t('creditCards.statement.minimum')}</dt>
                  <dd>
                    <MoneyText money={revision.minimum_due} />
                  </dd>
                </div>
                <div>
                  <dt className="text-fg-muted">{t('creditCards.statement.dueDate')}</dt>
                  <dd>{formatLocalDate(revision.due_date, formatLocale)}</dd>
                </div>
                {revision.reward_points !== undefined ? (
                  <div>
                    <dt className="text-fg-muted">{t('creditCards.statement.points')}</dt>
                    <dd>{revision.reward_points.toLocaleString(formatLocale)}</dd>
                  </div>
                ) : null}
              </dl>
            </li>
          );
        })}
      </ol>
    </div>
  );
}
