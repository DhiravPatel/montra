import { useState } from 'react';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextField } from '@/shared/components/TextField';
import { LoadingState } from '@/shared/components/states';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { loansApi } from '../api';
import { emptyEvent, type EventErrors, type EventField, type EventValues } from '../eventForm';
import { eventKindLabel, eventModeLabel, eventStatusLook } from '../labels';
import type { LoanDetail, LoanEvent, LoanEventCreate, LoanEventKind } from '../types';
import { useEventPreview } from '../useEventPreview';
import { useLoanAction } from '../useLoanAction';
import { ComparisonView } from './Comparison';
import { EventFields, PreviewProblem } from './EventFields';
import { canLink, canVoid } from '../rules';

const KINDS: readonly LoanEventKind[] = ['prepayment', 'rate_change', 'moratorium', 'foreclosure'];

const recordTitle = {
  prepayment: 'loans.event.record.prepayment',
  rate_change: 'loans.event.record.rate_change',
  moratorium: 'loans.event.record.moratorium',
  foreclosure: 'loans.event.record.foreclosure',
} as const;

function EventItem({
  loan,
  event,
  onVoid,
}: {
  loan: LoanDetail;
  event: LoanEvent;
  onVoid: (event: LoanEvent) => void;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const [confirming, setConfirming] = useState(false);
  const confirm = useLoanAction(
    loan.id,
    () => loansApi.confirmEvent(loan.id, event.id, loan.version),
    'loans.event.confirmed',
    () => {
      setConfirming(false);
    },
  );
  const look = eventStatusLook[event.status];
  const today = todayInTimeZone(user.timezone);
  const confirmable =
    canLink(loan) &&
    event.status === 'planned' &&
    !event.monthly &&
    event.on !== undefined &&
    event.on <= today;
  const voidable = canVoid(loan, event);
  const details = [
    event.on ? formatLocalDate(event.on, formatLocale) : null,
    event.from_installment
      ? t('loans.event.fromInstallmentShort', { number: event.from_installment })
      : null,
    event.months ? t('loans.months', { count: event.months }) : null,
    event.annual_rate ? t('loans.ratePercent', { rate: event.annual_rate }) : null,
    event.mode ? t(eventModeLabel[event.mode]) : null,
    event.monthly ? t('loans.event.everyMonth') : null,
  ].filter(Boolean);
  return (
    <li className="space-y-2 py-3">
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-medium text-fg">{t(eventKindLabel[event.kind])}</span>
        {event.amount ? <MoneyText money={event.amount} className="font-medium" /> : null}
        <StatusBadge tone={look.tone}>{t(look.label)}</StatusBadge>
      </div>
      {details.length > 0 ? <p className="text-sm text-fg-muted">{details.join(' · ')}</p> : null}
      {event.note ? <p className="text-sm text-fg">{event.note}</p> : null}
      {event.status === 'voided' && event.void_reason ? (
        <p className="text-sm text-fg-muted">
          {t('loans.event.voidReasonShown', { reason: event.void_reason })}
        </p>
      ) : null}
      {confirmable || voidable ? (
        <div className="flex flex-wrap gap-2">
          {confirmable ? (
            <Button
              size="sm"
              onClick={() => {
                setConfirming(true);
              }}
            >
              {t('loans.event.confirm')}
            </Button>
          ) : null}
          {voidable ? (
            <Button
              size="sm"
              variant="ghost"
              onClick={() => {
                onVoid(event);
              }}
            >
              {t('loans.event.void')}
            </Button>
          ) : null}
        </div>
      ) : null}
      <ConfirmDialog
        open={confirming}
        onOpenChange={(next) => {
          if (!next) {
            setConfirming(false);
            confirm.clearError();
          }
        }}
        tone="primary"
        title={t('loans.event.confirmTitle')}
        description={
          <span className="flex flex-wrap items-center gap-x-2">
            {event.amount ? <MoneyText money={event.amount} className="font-medium" /> : null}
            {event.on ? <span>{formatLocalDate(event.on, formatLocale)}</span> : null}
            <span>{t('loans.event.confirmBody')}</span>
          </span>
        }
        confirmLabel={t('loans.event.confirm')}
        pending={confirm.pending}
        error={confirm.error}
        onConfirm={() => {
          confirm.run(undefined);
        }}
      />
    </li>
  );
}

/** Prepayments, rate changes, moratoriums and a foreclosure: the loan's events, kept as history. */
export function EventsCard({ loan }: { loan: LoanDetail }) {
  const { t } = useI18n();
  const [recording, setRecording] = useState<LoanEventKind | null>(null);
  const [voiding, setVoiding] = useState<LoanEvent | null>(null);
  const open = canLink(loan);
  return (
    <Card title={t('loans.event.title')} description={t('loans.event.description')}>
      <div className="space-y-4">
        {open ? (
          <div className="flex flex-wrap gap-2">
            {KINDS.map((kind) => (
              <Button
                key={kind}
                size="sm"
                variant="secondary"
                onClick={() => {
                  setRecording(kind);
                }}
              >
                {t(recordTitle[kind])}
              </Button>
            ))}
          </div>
        ) : null}
        {loan.events.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('loans.event.none')}</p>
        ) : (
          <ul className="divide-y divide-line">
            {loan.events.map((event) => (
              <EventItem key={event.id} loan={loan} event={event} onVoid={setVoiding} />
            ))}
          </ul>
        )}
      </div>
      <RecordEventDialog
        loan={loan}
        kind={recording}
        onClose={() => {
          setRecording(null);
        }}
      />
      <VoidEventDialog
        loan={loan}
        event={voiding}
        onClose={() => {
          setVoiding(null);
        }}
      />
    </Card>
  );
}

function VoidEventDialog({
  loan,
  event,
  onClose,
}: {
  loan: LoanDetail;
  event: LoanEvent | null;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const [reason, setReason] = useState('');
  const action = useLoanAction(
    loan.id,
    (target: LoanEvent) => loansApi.voidEvent(loan.id, target.id, loan.version, reason.trim()),
    'loans.event.voided',
    () => {
      setReason('');
      onClose();
    },
  );
  const close = () => {
    setReason('');
    action.clearError();
    onClose();
  };
  return (
    <Dialog
      open={event !== null}
      onOpenChange={(next) => {
        if (!next) close();
      }}
      title={event ? t('loans.event.voidTitle', { kind: t(eventKindLabel[event.kind]) }) : ''}
      description={
        event?.kind === 'foreclosure' && loan.state === 'closed'
          ? t('loans.event.voidReopens')
          : t('loans.event.voidBody')
      }
      busy={action.pending}
    >
      <div className="space-y-4">
        <FormAlert message={action.error} />
        <TextField
          label={t('loans.event.voidReason')}
          optional
          maxLength={200}
          value={reason}
          onChange={(change) => {
            setReason(change.target.value);
          }}
        />
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <Button variant="secondary" disabled={action.pending} onClick={close}>
            {t('common.cancel')}
          </Button>
          <Button
            variant="danger"
            loading={action.pending}
            onClick={() => {
              if (event) action.run(event);
            }}
          >
            {t('loans.event.void')}
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

/**
 * Record a prepayment, rate change, moratorium or foreclosure. The old and
 * new schedules are shown side by side (a what-if with this one event)
 * before the person confirms; recording the same event gives exactly the
 * "after" schedule.
 */
function RecordEventDialog({
  loan,
  kind,
  onClose,
}: {
  loan: LoanDetail;
  kind: LoanEventKind | null;
  onClose: () => void;
}) {
  const { t } = useI18n();
  return (
    <Dialog
      open={kind !== null}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      title={kind ? t(recordTitle[kind]) : ''}
      description={t('loans.event.recordHelp')}
      size="lg"
    >
      {kind ? <RecordEventForm key={kind} loan={loan} kind={kind} onClose={onClose} /> : null}
    </Dialog>
  );
}

function RecordEventForm({
  loan,
  kind,
  onClose,
}: {
  loan: LoanDetail;
  kind: LoanEventKind;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const [values, setValues] = useState(() => emptyEvent(kind));
  const [errors, setErrors] = useState<EventErrors>({});
  const [key] = useState(newIdempotencyKey);
  const preview = useEventPreview(loan, values);
  const action = useLoanAction(
    loan.id,
    (body: LoanEventCreate) => loansApi.recordEvent(loan.id, body, key),
    kind === 'prepayment' && values.planned ? 'loans.event.planDone' : 'loans.event.recorded',
    onClose,
  );
  const set = <K extends EventField>(field: K, value: EventValues[K]) => {
    setValues((current) => ({ ...current, [field]: value }));
    setErrors((current) => (current[field] ? { ...current, [field]: undefined } : current));
  };
  const submit = () => {
    const { event, errors: found } = preview.parsed;
    setErrors(found);
    if (!event || !preview.current) return;
    action.run({
      ...event,
      version: loan.version,
      ...(kind === 'prepayment' && values.planned ? { planned: true } : {}),
    });
  };
  return (
    <div className="space-y-5">
      <FormAlert message={action.error} />
      <EventFields
        values={values}
        errors={errors}
        currency={loan.currency}
        onChange={set}
        showPlanned
        showNote
      />
      <section
        aria-label={t('loans.event.previewTitle')}
        aria-busy={preview.whatIf.isFetching}
        className="space-y-3"
      >
        <h3 className="font-semibold text-fg">{t('loans.event.previewTitle')}</h3>
        {preview.waiting ? (
          <p className="text-sm text-fg-muted">{t('loans.event.previewWaiting')}</p>
        ) : preview.whatIf.isError ? (
          <PreviewProblem
            error={preview.whatIf.error}
            values={values}
            onMode={(mode) => {
              set('mode', mode);
            }}
          />
        ) : preview.whatIf.data ? (
          <ComparisonView comparison={preview.whatIf.data} />
        ) : (
          <LoadingState label={t('loans.event.previewLoading')} />
        )}
      </section>
      {kind === 'foreclosure' ? (
        <Alert tone="info">{t('loans.event.foreclosureCloses')}</Alert>
      ) : null}
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button variant="secondary" disabled={action.pending} onClick={onClose}>
          {t('common.cancel')}
        </Button>
        <Button disabled={!preview.current} loading={action.pending} onClick={submit}>
          {t('loans.event.confirmRecord')}
        </Button>
      </div>
    </div>
  );
}
