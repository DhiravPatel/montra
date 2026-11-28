import { type ReactNode, useState } from 'react';
import { AdjustBalanceDialog } from '@/features/accounts/components/AdjustBalanceDialog';
import { useAccount } from '@/features/accounts/api';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { accountPath, cardPath } from '@/shared/config/paths';
import { isZeroDecimal } from '@/shared/formatting/decimal';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { TextLink } from '@/shared/components/TextLink';
import { cardEmiKindLabel, closedReasonLabel, methodLabel, warningLabel } from '../labels';
import type { LoanDetail, LoanExplanation, LoanWarning } from '../types';
import { FigureExplanation } from './Explanation';
import { findExplanation } from '../explain';
import { NoCostCard } from './NoCostCard';
import { InstallmentStatusChip } from './ScheduleTable';

function Figure({
  label,
  children,
  explanation,
  strong,
}: {
  label: string;
  children: ReactNode;
  explanation?: LoanExplanation | undefined;
  strong?: boolean;
}) {
  return (
    <div className="rounded-lg bg-surface-muted p-4">
      <dt className="text-sm font-medium text-fg-muted">{label}</dt>
      <dd
        className={
          strong
            ? 'mt-1 text-2xl font-bold tracking-tight text-fg'
            : 'mt-1 text-lg font-bold tracking-tight text-fg'
        }
      >
        {children}
      </dd>
      {explanation ? (
        <dd>
          <FigureExplanation explanation={explanation} />
        </dd>
      ) : null}
    </div>
  );
}

/** What the schedule says: outstanding, EMI, the next EMI, end date and totals. */
export function LoanSummaryCard({ loan }: { loan: LoanDetail }) {
  const { t, formatLocale } = useI18n();
  const explain = (figure: LoanExplanation['figure']) => findExplanation(loan.explanations, figure);
  return (
    <Card title={t('loans.detail.summary')} description={t('loans.planBesideLedger')}>
      <div className="space-y-4">
        <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          <Figure label={t('loans.detail.outstanding')} explanation={explain('outstanding')} strong>
            <MoneyText money={loan.outstanding} />
          </Figure>
          <Figure
            label={t('loans.detail.emi')}
            explanation={explain('emi') ?? explain('tenure_from_emi')}
          >
            <MoneyText money={loan.emi} />
          </Figure>
          <Figure label={t('loans.detail.endOn')} explanation={explain('end_date')}>
            {formatLocalDate(loan.end_on, formatLocale)}
          </Figure>
          <Figure label={t('loans.detail.totalInterest')} explanation={explain('total_interest')}>
            <MoneyText money={loan.total_interest} />
          </Figure>
          <Figure label={t('loans.detail.totalPaid')} explanation={explain('total_paid')}>
            <MoneyText money={loan.totals.paid} />
          </Figure>
          <Figure label={t('loans.detail.progress')}>
            {t('loans.detail.paidOf', {
              paid: loan.paid_installments,
              count: loan.installments,
            })}
          </Figure>
        </dl>
        {loan.next_due ? (
          <p className="flex flex-wrap items-center gap-2 text-sm text-fg">
            {t('loans.detail.nextDue', {
              number: loan.next_due.number,
              date: formatLocalDate(loan.next_due.due_on, formatLocale),
            })}
            <MoneyText money={loan.next_due.amount} className="font-medium" />
            <InstallmentStatusChip status={loan.next_due.status} />
          </p>
        ) : null}
        {loan.closed_reason ? (
          <p className="text-sm text-fg">{t(closedReasonLabel[loan.closed_reason])}</p>
        ) : null}
        <dl className="grid gap-x-6 gap-y-2 text-sm sm:grid-cols-2">
          <div className="flex flex-wrap justify-between gap-2">
            <dt className="text-fg-muted">{t('loans.detail.principal')}</dt>
            <dd>
              <MoneyText money={loan.principal} />
            </dd>
          </div>
          <div className="flex flex-wrap justify-between gap-2">
            <dt className="text-fg-muted">{t('loans.detail.rate')}</dt>
            <dd>{t('loans.ratePercent', { rate: loan.annual_rate })}</dd>
          </div>
          <div className="flex flex-wrap justify-between gap-2">
            <dt className="text-fg-muted">{t('loans.detail.firstEmi')}</dt>
            <dd>
              <MoneyText money={loan.first_emi} />
            </dd>
          </div>
          <div className="flex flex-wrap justify-between gap-2">
            <dt className="text-fg-muted">{t('loans.detail.method')}</dt>
            <dd>{t(methodLabel[loan.method])}</dd>
          </div>
          <div className="flex flex-wrap justify-between gap-2">
            <dt className="text-fg-muted">{t('loans.detail.startOn')}</dt>
            <dd>{formatLocalDate(loan.terms.start_on, formatLocale)}</dd>
          </div>
          <div className="flex flex-wrap justify-between gap-2">
            <dt className="text-fg-muted">{t('loans.detail.emiDay')}</dt>
            <dd>{loan.terms.emi_day}</dd>
          </div>
          {loan.terms.processing_fee ? (
            <div className="flex flex-wrap justify-between gap-2">
              <dt className="text-fg-muted">{t('loans.detail.processingFee')}</dt>
              <dd>
                <MoneyText money={loan.terms.processing_fee} />
              </dd>
            </div>
          ) : null}
          {!isZeroDecimal(loan.totals.prepaid.amount) ? (
            <div className="flex flex-wrap justify-between gap-2">
              <dt className="text-fg-muted">{t('loans.totals.prepaid')}</dt>
              <dd>
                <MoneyText money={loan.totals.prepaid} />
              </dd>
            </div>
          ) : null}
          {!isZeroDecimal(loan.totals.rounding_difference.amount) ? (
            <div className="flex flex-wrap justify-between gap-2">
              <dt className="text-fg-muted">{t('loans.totals.roundingDifference')}</dt>
              <dd>
                <MoneyText money={loan.totals.rounding_difference} signDisplay="exceptZero" />
              </dd>
            </div>
          ) : null}
          {loan.lender_ref ? (
            <div className="flex flex-wrap justify-between gap-2">
              <dt className="text-fg-muted">{t('loans.detail.lenderRef')}</dt>
              <dd>{t('loans.detail.lenderRefValue', { ref: loan.lender_ref })}</dd>
            </div>
          ) : null}
        </dl>
        <FigureExplanation explanation={explain('rounding_difference')} />
        {loan.terms.notes ? (
          <p className="text-sm whitespace-pre-wrap text-fg">{loan.terms.notes}</p>
        ) : null}
        {loan.no_cost ? (
          <NoCostCard noCost={loan.no_cost} explanations={loan.explanations} />
        ) : null}
      </div>
    </Card>
  );
}

/**
 * Schedule versus account (WAVE3 §1.6): the account's ledger balance is the
 * truth. When the two differ both are shown, with the existing balance
 * adjustment offered (prefilled; the person reviews and submits it).
 * Montra never adjusts it by itself.
 */
export function AccountCheckCard({ loan }: { loan: LoanDetail }) {
  const { t } = useI18n();
  const check = loan.account;
  const account = useAccount(check.account_id);
  const [open, setOpen] = useState(false);
  return (
    <Card title={t('loans.account.title')}>
      <div className="space-y-3">
        <p className="text-sm text-fg">
          {t('loans.account.belongsTo')}{' '}
          <TextLink to={accountPath(check.account_id)}>{check.account_name}</TextLink>
        </p>
        <dl className="grid gap-3 sm:grid-cols-2">
          <Figure label={t('loans.account.scheduleSays')}>
            <MoneyText money={check.schedule_outstanding} />
          </Figure>
          <Figure label={t('loans.account.accountSays')}>
            <MoneyText money={check.account_owed} />
          </Figure>
        </dl>
        {check.loans_on_account > 1 ? (
          <p className="text-sm text-fg-muted">
            {t('loans.account.severalLoans', { count: check.loans_on_account })}
          </p>
        ) : null}
        {loan.card_purchase ? (
          <p className="text-sm text-fg">{t('loans.account.cardNotCompared')}</p>
        ) : check.matches ? (
          <p className="text-sm text-fg">{t('loans.account.matches')}</p>
        ) : (
          <Alert tone="warning" title={t('loans.account.differs')}>
            <div className="space-y-3">
              <p className="flex flex-wrap items-center gap-2">
                {t('loans.account.difference')}
                <MoneyText
                  money={check.difference}
                  signDisplay="exceptZero"
                  className="font-medium"
                />
              </p>
              <FigureExplanation
                explanation={findExplanation(loan.explanations, 'account_difference')}
              />
              <p>{t('loans.account.adjustHelp')}</p>
              <Button
                size="sm"
                variant="secondary"
                disabled={!account.data}
                onClick={() => {
                  setOpen(true);
                }}
              >
                {t('loans.account.adjust')}
              </Button>
            </div>
          </Alert>
        )}
      </div>
      {account.data && !loan.card_purchase ? (
        <AdjustBalanceDialog
          account={account.data}
          open={open}
          onOpenChange={setOpen}
          initial={{
            targetBalance: check.adjust_target_balance.amount,
            reason: t('loans.account.adjustReason'),
          }}
        />
      ) : null}
    </Card>
  );
}

/**
 * A card EMI: the purchase on a managed card this loan was created from,
 * with a link back to the card.
 */
export function CardPurchaseCard({ loan }: { loan: LoanDetail }) {
  const { t, formatLocale } = useI18n();
  const purchase = loan.card_purchase;
  if (!purchase) return null;
  return (
    <Card title={t('loans.cardPurchase.title')} description={t('loans.cardPurchase.description')}>
      <dl className="grid gap-3 sm:grid-cols-2">
        <Figure label={t('loans.cardPurchase.card')}>
          <TextLink to={cardPath(purchase.card_id)}>{purchase.card_name}</TextLink>
        </Figure>
        <Figure label={t('loans.cardPurchase.date')}>
          {formatLocalDate(purchase.purchase_on, formatLocale)}
        </Figure>
        <Figure label={t('loans.cardPurchase.amount')}>
          <MoneyText money={purchase.amount} />
        </Figure>
        <Figure label={t('loans.cardPurchase.kind')}>{t(cardEmiKindLabel[purchase.kind])}</Figure>
        {purchase.description ? (
          <Figure label={t('loans.cardPurchase.what')}>{purchase.description}</Figure>
        ) : null}
      </dl>
    </Card>
  );
}

/** Warnings the API raised about this loan, each with what it means. */
export function WarningBanners({
  warnings,
  skip = [],
}: {
  warnings: readonly LoanWarning[];
  skip?: readonly LoanWarning[];
}) {
  const { t } = useI18n();
  const shown = warnings.filter((warning) => !skip.includes(warning));
  if (shown.length === 0) return null;
  return (
    <div className="space-y-3">
      {shown.map((warning) => (
        <Alert key={warning} tone="warning" title={t(warningLabel[warning].title)}>
          {t(warningLabel[warning].body)}
        </Alert>
      ))}
    </div>
  );
}
