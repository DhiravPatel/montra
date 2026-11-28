import { useMutation } from '@tanstack/react-query';
import { useId, useState } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyText } from '@/shared/components/MoneyText';
import { TextArea } from '@/shared/components/TextArea';
import { FormAlert } from '@/shared/forms/FormAlert';
import type { Money } from '@/shared/api/types';
import { compareDecimal } from '@/shared/formatting/decimal';
import { formatDateTime, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { Translate } from '@/shared/i18n/types';
import { loansApi, useLoanFinancialYears, useLoanSchedule, useLoanTimeline } from '../api';
import { loanErrorMessage } from '../errors';
import { csvProblemLabel, eventKindLabel, timelineKindLabel } from '../labels';
import type {
  LoanDetail,
  LoanEventKind,
  LoanLenderCSVResult,
  LoanSchedule,
  LoanTimelineEntry,
} from '../types';
import { useLoanAction } from '../useLoanAction';
import { ExplanationList } from './Explanation';
import { canLink } from '../rules';
import { QueryState } from './States';
import { ScrollRegion } from './ScrollRegion';

/** Interest and principal per Indian financial year (April–March), scheduled and paid. */
export function FinancialYearsCard({ loan }: { loan: LoanDetail }) {
  const { t, formatLocale } = useI18n();
  const years = useLoanFinancialYears(loan.id);
  let content;
  if (years.isPending || years.isError) {
    content = (
      <QueryState
        isPending={years.isPending}
        error={years.error}
        retrying={years.isFetching}
        onRetry={() => {
          void years.refetch();
        }}
        loadingLabel={t('loans.fy.loading')}
        errorTitle={t('loans.fy.error')}
        titleAs="h3"
      />
    );
  } else if (years.data.years.length === 0) {
    content = <p className="text-sm text-fg-muted">{t('loans.fy.none')}</p>;
  } else {
    content = (
      <div className="space-y-4">
        <ScrollRegion label={t('loans.fy.caption')}>
          <table className="w-full min-w-max border-collapse text-sm">
            <caption className="sr-only">{t('loans.fy.caption')}</caption>
            <thead>
              <tr className="border-b border-line">
                <th scope="col" className="py-2 pe-4 text-start font-medium text-fg-muted">
                  {t('loans.fy.year')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.fy.interestScheduled')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.fy.interestPaid')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.fy.principalScheduled')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.fy.principalPaid')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.fy.charges')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.fy.installments')}
                </th>
              </tr>
            </thead>
            <tbody>
              {years.data.years.map((year) => (
                <tr key={year.fy} className="border-b border-line last:border-b-0">
                  <th scope="row" className="py-2 pe-4 text-start font-normal text-fg">
                    <span className="block font-medium">
                      {t('loans.fy.label', { fy: year.fy })}
                    </span>
                    <span className="block text-xs text-fg-muted">
                      {formatLocalDate(year.from, formatLocale)} –{' '}
                      {formatLocalDate(year.to, formatLocale)}
                    </span>
                  </th>
                  <td className="py-2 pe-4 text-end tabular-nums">
                    <MoneyText money={year.interest_scheduled} />
                  </td>
                  <td className="py-2 pe-4 text-end tabular-nums">
                    <MoneyText money={year.interest_paid} />
                  </td>
                  <td className="py-2 pe-4 text-end tabular-nums">
                    <MoneyText money={year.principal_scheduled} />
                  </td>
                  <td className="py-2 pe-4 text-end tabular-nums">
                    <MoneyText money={year.principal_paid} />
                  </td>
                  <td className="py-2 pe-4 text-end tabular-nums">
                    <MoneyText money={year.charges} />
                  </td>
                  <td className="py-2 pe-4 text-end tabular-nums">
                    {t('loans.fy.paidOf', {
                      paid: year.paid_installments,
                      count: year.installments,
                    })}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </ScrollRegion>
        <ExplanationList explanations={years.data.explanations} />
      </div>
    );
  }
  return (
    <Card title={t('loans.fy.title')} description={t('loans.fy.description')}>
      {content}
    </Card>
  );
}

function timelineText(entry: LoanTimelineEntry, t: Translate): string {
  const parts = [t(timelineKindLabel[entry.kind])];
  const { kind, installments, installment, rows } = entry.params;
  if (typeof kind === 'string' && Object.hasOwn(eventKindLabel, kind)) {
    parts.push(t(eventKindLabel[kind as LoanEventKind]));
  }
  if (Array.isArray(installments)) {
    const numbers = installments.filter((value): value is number => typeof value === 'number');
    if (numbers.length > 0) {
      parts.push(t('loans.timeline.installments', { numbers: numbers.join(', ') }));
    }
  } else if (typeof installments === 'number') {
    parts.push(t('loans.timeline.count', { count: installments }));
  }
  if (typeof installment === 'number') {
    parts.push(t('loans.timeline.installments', { numbers: String(installment) }));
  }
  if (typeof rows === 'number') parts.push(t('loans.timeline.rows', { count: rows }));
  return parts.join(' · ');
}

/** What happened to the loan, newest first (numbers and kinds only). */
export function TimelineCard({ loan }: { loan: LoanDetail }) {
  const { t, formatLocale } = useI18n();
  const timeline = useLoanTimeline(loan.id);
  let content;
  if (timeline.isPending || timeline.isError) {
    content = (
      <QueryState
        isPending={timeline.isPending}
        error={timeline.error}
        retrying={timeline.isFetching}
        onRetry={() => {
          void timeline.refetch();
        }}
        loadingLabel={t('loans.timeline.loading')}
        errorTitle={t('loans.timeline.error')}
        titleAs="h3"
      />
    );
  } else if (timeline.data.length === 0) {
    content = <p className="text-sm text-fg-muted">{t('loans.timeline.none')}</p>;
  } else {
    content = (
      <ol className="space-y-3">
        {timeline.data.map((entry) => {
          const at = parseTimestamp(entry.created_at);
          return (
            <li key={entry.id} className="border-s-2 border-line ps-3">
              <p className="text-sm font-medium text-fg">{timelineText(entry, t)}</p>
              {at ? (
                <p className="text-xs text-fg-muted">
                  <time dateTime={entry.created_at}>{formatDateTime(at, formatLocale)}</time>
                </p>
              ) : null}
            </li>
          );
        })}
      </ol>
    );
  }
  return <Card title={t('loans.timeline.title')}>{content}</Card>;
}

/** The lender's CSV holds at most this many characters (the parse endpoint's limit). */
const LENDER_CSV_MAX = 200_000;

/**
 * "As per lender schedule": the loan follows the lender's own table when it
 * rounds differently. Importing opens a dialog; "Use Montra's formula" goes
 * back (the lender's tables are kept).
 */
export function LenderScheduleCard({ loan }: { loan: LoanDetail }) {
  const { t } = useI18n();
  const [importing, setImporting] = useState(false);
  const [confirmFormula, setConfirmFormula] = useState(false);
  const formula = useLoanAction(
    loan.id,
    () => loansApi.useFormula(loan.id, loan.version),
    'loans.lender.formulaUsed',
    () => {
      setConfirmFormula(false);
    },
  );
  if (!canLink(loan)) return null;
  return (
    <Card title={t('loans.lender.title')} description={t('loans.lender.description')}>
      <div className="space-y-4">
        {loan.method === 'lender_schedule' ? (
          <p className="text-sm text-fg">{t('loans.lender.inUse')}</p>
        ) : null}
        <div className="flex flex-wrap gap-3">
          <Button
            size="sm"
            variant="secondary"
            onClick={() => {
              setImporting(true);
            }}
          >
            {t('loans.lender.import')}
          </Button>
          {loan.method === 'lender_schedule' ? (
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                setConfirmFormula(true);
              }}
            >
              {t('loans.lender.useFormula')}
            </Button>
          ) : null}
        </div>
      </div>
      <LenderImportDialog
        loan={loan}
        open={importing}
        onClose={() => {
          setImporting(false);
        }}
      />
      <ConfirmDialog
        open={confirmFormula}
        onOpenChange={(next) => {
          if (!next) {
            setConfirmFormula(false);
            formula.clearError();
          }
        }}
        tone="primary"
        title={t('loans.lender.useFormula')}
        description={t('loans.lender.useFormulaBody')}
        confirmLabel={t('loans.lender.useFormula')}
        pending={formula.pending}
        error={formula.error}
        onConfirm={() => {
          formula.run(undefined);
        }}
      />
    </Card>
  );
}

/**
 * Import the lender's table: paste it or choose a CSV file, read it (the
 * API parses it; nothing is saved), review each row beside Montra's
 * current schedule, then save it as the schedule.
 */
export function LenderImportDialog({
  loan,
  open,
  onClose,
}: {
  loan: LoanDetail;
  open: boolean;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const [busy, setBusy] = useState(false);
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      title={t('loans.lender.importTitle')}
      description={t('loans.lender.importHelp')}
      busy={busy}
      size="lg"
    >
      {open ? <LenderImportForm loan={loan} onClose={onClose} onBusy={setBusy} /> : null}
    </Dialog>
  );
}

/** Montra's installment and interest per row number, from the loan's current schedule. */
function montraRows(schedule: LoanSchedule | undefined) {
  const byNumber = new Map<number, { installment: Money; interest: Money }>();
  for (const row of schedule?.rows ?? []) {
    if (row.kind === 'foreclosure') continue;
    if (schedule?.method === 'lender_schedule') {
      const formula = row.formula;
      if (formula && !formula.missing && formula.installment && formula.interest) {
        byNumber.set(row.number, { installment: formula.installment, interest: formula.interest });
      }
    } else {
      byNumber.set(row.number, { installment: row.installment, interest: row.interest });
    }
  }
  return byNumber;
}

function LenderImportForm({
  loan,
  onClose,
  onBusy,
}: {
  loan: LoanDetail;
  onClose: () => void;
  onBusy: (busy: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const [csv, setCsv] = useState('');
  const [parsed, setParsed] = useState<LoanLenderCSVResult | null>(null);
  const [fileError, setFileError] = useState<string | undefined>();
  const fileId = useId();
  const fileHelpId = useId();
  const schedule = useLoanSchedule(loan.id);
  const montra = montraRows(schedule.data);
  const parse = useMutation({
    mutationFn: (text: string) => loansApi.parseLenderSchedule(loan.currency, text),
    onSuccess: (result) => {
      setParsed(result);
    },
  });
  const save = useLoanAction(
    loan.id,
    (result: LoanLenderCSVResult) =>
      loansApi.replaceLenderSchedule(
        loan.id,
        loan.version,
        result.rows.map((row) => ({
          number: row.number,
          due_on: row.due_on,
          installment: row.installment.amount,
          interest: row.interest.amount,
          principal: row.principal.amount,
        })),
      ),
    'loans.lender.saved',
    () => {
      onBusy(false);
      onClose();
    },
  );
  const change = (text: string) => {
    setCsv(text);
    setParsed(null);
    parse.reset();
    save.clearError();
  };
  const readFile = async (file: File | undefined) => {
    setFileError(undefined);
    if (!file) return;
    try {
      const text = await file.text();
      if (text.length > LENDER_CSV_MAX) {
        setFileError(t('loans.lender.fileTooLarge'));
        return;
      }
      change(text);
    } catch {
      setFileError(t('loans.lender.fileError'));
    }
  };
  return (
    <div className="space-y-4">
      <TextArea
        label={t('loans.lender.paste')}
        help={t('loans.lender.pasteHelp')}
        rows={6}
        maxLength={LENDER_CSV_MAX}
        value={csv}
        onChange={(event) => {
          change(event.target.value);
        }}
      />
      <div className="space-y-1">
        <label htmlFor={fileId} className="block text-sm font-medium text-fg">
          {t('loans.lender.file')}
        </label>
        <input
          id={fileId}
          type="file"
          accept=".csv,.tsv,.txt,text/csv,text/plain,text/tab-separated-values"
          aria-describedby={fileHelpId}
          aria-invalid={fileError ? true : undefined}
          className="block w-full text-sm text-fg file:me-3 file:min-h-11 file:rounded-md file:border file:border-line file:bg-surface file:px-3 file:text-sm file:font-medium file:text-fg"
          onChange={(event) => {
            void readFile(event.target.files?.[0]);
            event.target.value = '';
          }}
        />
        <p id={fileHelpId} className="text-sm text-fg-muted">
          {t('loans.lender.fileHelp')}
        </p>
        {fileError ? (
          <p className="text-sm text-danger" role="alert">
            {fileError}
          </p>
        ) : null}
      </div>
      {parse.isError ? <FormAlert message={loanErrorMessage(parse.error, t)} /> : null}
      <Button
        size="sm"
        variant="secondary"
        disabled={csv.trim() === ''}
        loading={parse.isPending}
        onClick={() => {
          parse.mutate(csv);
        }}
      >
        {t('loans.lender.read')}
      </Button>
      {parsed ? (
        <section aria-label={t('loans.lender.review')} className="space-y-3">
          <h3 className="font-semibold text-fg">{t('loans.lender.review')}</h3>
          {parsed.problems.length > 0 ? (
            <Alert tone="warning" title={t('loans.lender.problems')}>
              <ul className="list-disc space-y-1 ps-5">
                {parsed.problems.map((problem) => (
                  <li key={`${problem.line}-${problem.problem}`}>
                    {t('loans.lender.problemLine', {
                      line: problem.line,
                      problem: t(csvProblemLabel[problem.problem]),
                    })}
                  </li>
                ))}
              </ul>
            </Alert>
          ) : null}
          <p className="text-sm text-fg">
            {t('loans.lender.rowsRead', { count: parsed.rows.length })}
          </p>
          {parsed.rows.length > 0 ? (
            <>
              <ScrollRegion
                label={t('loans.lender.reviewCaption')}
                className="max-h-80 overflow-auto rounded-lg border border-line"
              >
                <table className="w-full min-w-max border-collapse text-sm">
                  <caption className="sr-only">{t('loans.lender.reviewCaption')}</caption>
                  <thead className="bg-surface-muted">
                    <tr>
                      <th scope="col" className="px-3 py-2 text-start font-medium text-fg-muted">
                        {t('loans.schedule.number')}
                      </th>
                      <th scope="col" className="px-3 py-2 text-start font-medium text-fg-muted">
                        {t('loans.schedule.dueOn')}
                      </th>
                      <th scope="col" className="px-3 py-2 text-end font-medium text-fg-muted">
                        {t('loans.schedule.installment')}
                      </th>
                      <th scope="col" className="px-3 py-2 text-end font-medium text-fg-muted">
                        {t('loans.schedule.interest')}
                      </th>
                      <th scope="col" className="px-3 py-2 text-end font-medium text-fg-muted">
                        {t('loans.schedule.principal')}
                      </th>
                      <th scope="col" className="px-3 py-2 text-end font-medium text-fg-muted">
                        {t('loans.lender.montraInstallment')}
                      </th>
                      <th scope="col" className="px-3 py-2 text-end font-medium text-fg-muted">
                        {t('loans.lender.montraInterest')}
                      </th>
                      <th scope="col" className="px-3 py-2 text-start font-medium text-fg-muted">
                        {t('loans.lender.compare')}
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {parsed.rows.map((row) => {
                      const ours = montra.get(row.number);
                      const same =
                        ours !== undefined &&
                        compareDecimal(ours.installment.amount, row.installment.amount) === 0 &&
                        compareDecimal(ours.interest.amount, row.interest.amount) === 0;
                      return (
                        <tr key={row.number} className="border-t border-line">
                          <th scope="row" className="px-3 py-2 text-start font-normal">
                            {row.number}
                          </th>
                          <td className="px-3 py-2 whitespace-nowrap">
                            {formatLocalDate(row.due_on, formatLocale)}
                          </td>
                          <td className="px-3 py-2 text-end tabular-nums">
                            <MoneyText money={row.installment} />
                          </td>
                          <td className="px-3 py-2 text-end tabular-nums">
                            <MoneyText money={row.interest} />
                          </td>
                          <td className="px-3 py-2 text-end tabular-nums">
                            <MoneyText money={row.principal} />
                          </td>
                          <td className="px-3 py-2 text-end tabular-nums">
                            {ours ? <MoneyText money={ours.installment} /> : null}
                          </td>
                          <td className="px-3 py-2 text-end tabular-nums">
                            {ours ? <MoneyText money={ours.interest} /> : null}
                          </td>
                          <td className="px-3 py-2">
                            {schedule.data === undefined
                              ? null
                              : ours === undefined
                                ? t('loans.lender.noMontraRow')
                                : same
                                  ? t('loans.lender.same')
                                  : t('loans.lender.differs')}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </ScrollRegion>
              <p className="text-sm text-fg-muted">{t('loans.lender.compareNote')}</p>
            </>
          ) : null}
        </section>
      ) : null}
      <FormAlert message={save.error} />
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button variant="secondary" disabled={save.pending} onClick={onClose}>
          {t('common.cancel')}
        </Button>
        <Button
          disabled={!parsed || parsed.rows.length === 0 || parsed.problems.length > 0}
          loading={save.pending}
          onClick={() => {
            if (!parsed) return;
            onBusy(true);
            void save.runAsync(parsed).catch(() => {
              onBusy(false);
            });
          }}
        >
          {t('loans.lender.save')}
        </Button>
      </div>
    </div>
  );
}
