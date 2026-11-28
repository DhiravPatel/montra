import { useState } from 'react';
import { Link } from 'react-router';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { MoneyText } from '@/shared/components/MoneyText';
import { EmptyState } from '@/shared/components/states';
import { cardCyclePath } from '@/shared/config/paths';
import {
  formatDateTime,
  formatLocalDate,
  formatLocalDateRange,
  parseTimestamp,
} from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cardsApi } from '../api';
import type { CardDetail, CardStatementView, CardVoidedStatement } from '../types';
import { useCardAction } from '../useCardAction';
import { HistoryDialog } from './HistoryDialog';
import { ScrollRegion } from './ScrollRegion';
import type { StatementDialogMode } from './StatementDialog';
import { CardStatusChip, EstimateBadge } from './States';

const head = 'px-3 py-2 text-start font-medium text-fg-muted';
const headEnd = 'px-3 py-2 text-end font-medium text-fg-muted';

/**
 * The last 12 closed cycles: the recorded statement next to Montra's
 * total with the difference and status, or Montra's estimate. Each opens
 * its cycle comparison; recorded ones can be edited, voided or traced.
 */
export function StatementsCard({
  card,
  onStatement,
}: {
  card: CardDetail;
  onStatement: (mode: StatementDialogMode) => void;
}) {
  const { t, formatLocale } = useI18n();
  const [voiding, setVoiding] = useState<CardStatementView | null>(null);
  const [history, setHistory] = useState<string | null>(null);
  const voidAction = useCardAction(
    card.id,
    (view: CardStatementView) =>
      cardsApi.voidStatement(card.id, view.statement_id ?? '', view.version ?? 1),
    'creditCards.statement.voided',
    () => {
      setVoiding(null);
    },
  );
  const writable = !card.archived;
  const caption = t('creditCards.statements.caption');
  return (
    <Card
      title={t('creditCards.statements.title')}
      description={t('creditCards.statements.description')}
    >
      {card.statements.length === 0 ? (
        <EmptyState titleAs="h3" icon="file-text" title={t('creditCards.statements.empty')} />
      ) : (
        <ScrollRegion label={caption} className="rounded-lg border border-line">
          <table className="w-full min-w-max border-collapse text-sm">
            <caption className="sr-only">{caption}</caption>
            <thead className="bg-surface-muted">
              <tr className="border-b border-line">
                <th scope="col" className={head}>
                  {t('creditCards.statements.date')}
                </th>
                <th scope="col" className={headEnd}>
                  {t('creditCards.statements.statement')}
                </th>
                <th scope="col" className={headEnd}>
                  {t('creditCards.statements.montra')}
                </th>
                <th scope="col" className={headEnd}>
                  {t('creditCards.statements.difference')}
                </th>
                <th scope="col" className={head}>
                  {t('creditCards.statements.status')}
                </th>
                <th scope="col" className={head}>
                  {t('creditCards.statements.actions')}
                </th>
              </tr>
            </thead>
            <tbody>
              {card.statements.map((view) => {
                const date = formatLocalDate(view.statement_date, formatLocale);
                return (
                  <tr key={view.statement_date} className="border-b border-line last:border-b-0">
                    <th scope="row" className="px-3 py-2 text-start font-medium text-fg">
                      <span className="block">{date}</span>
                      <span className="block text-xs font-normal text-fg-muted">
                        {formatLocalDateRange(view.cycle_start, view.statement_date, formatLocale)}
                      </span>
                    </th>
                    <td className="px-3 py-2 text-end">
                      {view.recorded && view.statement_amount ? (
                        <MoneyText money={view.statement_amount} />
                      ) : (
                        <span className="inline-flex flex-wrap items-center justify-end gap-2">
                          {view.estimate_amount ? <MoneyText money={view.estimate_amount} /> : null}
                          <EstimateBadge />
                        </span>
                      )}
                    </td>
                    <td className="px-3 py-2 text-end">
                      <MoneyText money={view.montra.total} />
                    </td>
                    <td className="px-3 py-2 text-end">
                      {view.difference ? (
                        <MoneyText money={view.difference} signDisplay="exceptZero" />
                      ) : (
                        <span className="text-fg-muted">
                          {t('creditCards.statements.noDifference')}
                        </span>
                      )}
                    </td>
                    <td className="px-3 py-2">
                      <CardStatusChip status={view.status} />
                    </td>
                    <td className="px-3 py-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <Link
                          to={cardCyclePath(card.id, view.statement_date)}
                          className="inline-flex min-h-9 items-center text-accent underline underline-offset-4"
                          aria-label={t('creditCards.statements.compareLabel', { date })}
                        >
                          {t('creditCards.statements.compare')}
                        </Link>
                        {view.recorded && view.statement_id ? (
                          <>
                            {writable ? (
                              <Button
                                size="sm"
                                variant="ghost"
                                aria-label={t('creditCards.statements.editLabel', { date })}
                                onClick={() => {
                                  onStatement({
                                    kind: 'edit',
                                    statementId: view.statement_id ?? '',
                                  });
                                }}
                              >
                                {t('creditCards.statements.edit')}
                              </Button>
                            ) : null}
                            <Button
                              size="sm"
                              variant="ghost"
                              aria-label={t('creditCards.statements.historyLabel', { date })}
                              onClick={() => {
                                setHistory(view.statement_id ?? null);
                              }}
                            >
                              {t('creditCards.statements.history')}
                            </Button>
                            {writable ? (
                              <Button
                                size="sm"
                                variant="ghost"
                                aria-label={t('creditCards.statements.voidLabel', { date })}
                                onClick={() => {
                                  setVoiding(view);
                                }}
                              >
                                {t('creditCards.statements.void')}
                              </Button>
                            ) : null}
                          </>
                        ) : writable ? (
                          <Button
                            size="sm"
                            variant="secondary"
                            aria-label={t('creditCards.statements.recordLabel', { date })}
                            onClick={() => {
                              onStatement({ kind: 'record', statementDate: view.statement_date });
                            }}
                          >
                            {t('creditCards.statements.record')}
                          </Button>
                        ) : null}
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </ScrollRegion>
      )}
      {card.voided_statements.length > 0 ? (
        <VoidedStatements
          voided={card.voided_statements}
          onHistory={(id) => {
            setHistory(id);
          }}
        />
      ) : null}
      <ConfirmDialog
        open={voiding !== null}
        onOpenChange={(next) => {
          if (!next) {
            setVoiding(null);
            voidAction.clearError();
          }
        }}
        title={t('creditCards.statement.voidTitle')}
        description={t('creditCards.statement.voidBody')}
        confirmLabel={t('creditCards.statements.void')}
        pending={voidAction.pending}
        error={voidAction.error}
        onConfirm={() => {
          if (voiding) voidAction.run(voiding);
        }}
      />
      <HistoryDialog
        cardId={card.id}
        statementId={history}
        onClose={() => {
          setHistory(null);
        }}
      />
    </Card>
  );
}

/** Voided statements, newest first: each still opens its history. */
function VoidedStatements({
  voided,
  onHistory,
}: {
  voided: readonly CardVoidedStatement[];
  onHistory: (statementId: string) => void;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  return (
    <section aria-labelledby="card-voided" className="mt-6 space-y-2">
      <h3 id="card-voided" className="font-semibold text-fg">
        {t('creditCards.voided.title')}
      </h3>
      <p className="text-sm text-fg-muted">{t('creditCards.voided.description')}</p>
      <ul className="divide-y divide-line overflow-hidden rounded-lg bg-surface-muted">
        {voided.map((item) => {
          const date = formatLocalDate(item.statement_date, formatLocale);
          const at = parseTimestamp(item.voided_at);
          return (
            <li
              key={item.id}
              className="flex flex-col gap-1 px-4 py-3 text-sm sm:flex-row sm:items-center sm:justify-between"
            >
              <span className="min-w-0">
                <span className="block font-medium text-fg">
                  {t('creditCards.voided.statement', { date })}
                </span>
                {at ? (
                  <span className="block text-fg-muted">
                    {t('creditCards.voided.at', {
                      when: formatDateTime(at, formatLocale, user.timezone),
                    })}
                  </span>
                ) : null}
              </span>
              <Button
                size="sm"
                variant="ghost"
                aria-label={t('creditCards.voided.historyLabel', { date })}
                onClick={() => {
                  onHistory(item.id);
                }}
              >
                {t('creditCards.statements.history')}
              </Button>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
