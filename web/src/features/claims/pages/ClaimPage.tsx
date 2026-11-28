import { useState } from 'react';
import { useParams } from 'react-router';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Fact, Facts } from '@/shared/components/Facts';
import { Icon } from '@/shared/components/Icon';
import { IconButton } from '@/shared/components/IconButton';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatDateTime, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { claimsApi, useClaim } from '../api';
import {
  ApproveDialog,
  CancelDialog,
  CloseDialog,
  PackDialog,
  PaymentDialog,
  SubmitDialog,
} from '../components/ClaimDialogs';
import { AddExpensesDialog, EditClaimDialog } from '../components/ClaimEditDialogs';
import { ClaimQueryState } from '../components/ClaimStates';
import { claimsErrorMessage } from '../errors';
import { packPartLabel, statusLabel, statusTone, timelineLabel } from '../labels';
import type { Claim, ClaimPack, ClaimPayment } from '../types';
import { useClaimAction } from '../useClaimAction';

type Open = 'edit' | 'add' | 'submit' | 'approve' | 'payment' | 'close' | 'cancel' | 'pack' | null;

function downloadFromLink(url: string, filename: string): void {
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  anchor.rel = 'noopener';
  document.body.append(anchor);
  anchor.click();
  anchor.remove();
}

function Totals({ claim }: { claim: Claim }) {
  const { t } = useI18n();
  const tot = claim.totals;
  const decided =
    claim.status === 'approved' || claim.status === 'paid' || claim.status === 'closed';
  return (
    <Card title={t('claims.totals.title')}>
      <Facts>
        <Fact label={t('claims.totals.claimed')}>
          <MoneyText money={tot.claimed} />
        </Fact>
        {claim.status === 'submitted' ? (
          <Fact label={t('claims.totals.awaiting')}>
            <MoneyText money={tot.awaiting_approval} />
          </Fact>
        ) : null}
        {decided ? (
          <>
            <Fact label={t('claims.totals.approved')}>
              <MoneyText money={tot.approved} />
            </Fact>
            <Fact label={t('claims.totals.rejected')}>
              <MoneyText money={tot.rejected} />
            </Fact>
            <Fact label={t('claims.totals.paid')}>
              <MoneyText money={tot.paid} />
            </Fact>
            <Fact label={t('claims.totals.outstanding')}>
              <MoneyText money={tot.outstanding} className="font-semibold" />
            </Fact>
          </>
        ) : null}
        {tot.other_income.amount_minor > 0 ? (
          <Fact label={t('claims.totals.otherIncome')}>
            <MoneyText money={tot.other_income} />
          </Fact>
        ) : null}
        {tot.written_off.amount_minor > 0 ? (
          <Fact label={t('claims.totals.writtenOff')}>
            <MoneyText money={tot.written_off} />
          </Fact>
        ) : null}
      </Facts>
      {decided ? <p className="mt-3 text-sm text-fg-muted">{t('claims.totals.formula')}</p> : null}
    </Card>
  );
}

function Items({ claim, onAdd }: { claim: Claim; onAdd: () => void }) {
  const { t, formatLocale } = useI18n();
  const canRemove = claim.actions.includes('remove_items');
  const canAdd = claim.actions.includes('add_items');
  const remove = useClaimAction(
    claim.id,
    (itemId: string) => claimsApi.removeItem(claim.id, itemId, claim.version),
    'claims.items.removed',
  );
  return (
    <Card
      title={t('claims.items.title')}
      actions={
        canAdd ? (
          <Button variant="secondary" size="sm" onClick={onAdd}>
            <Icon name="plus" className="size-4" />
            {t('claims.items.add')}
          </Button>
        ) : undefined
      }
    >
      <FormAlert message={remove.error} />
      {claim.items.length === 0 ? (
        <EmptyState
          titleAs="p"
          icon="receipt"
          title={t('claims.items.empty')}
          description={t('claims.items.emptyBody')}
        />
      ) : (
        <ul>
          {claim.items.map((item) => {
            const name = item.description ?? item.merchant_name ?? t('claims.items.noDescription');
            return (
              <li
                key={item.id}
                className="flex flex-wrap items-start justify-between gap-3 border-b border-line py-3.5 first:pt-0 last:border-b-0 last:pb-0"
              >
                <div className="min-w-0 space-y-1">
                  <p className="font-semibold text-fg">{name}</p>
                  <p className="text-sm text-fg-muted">
                    {[
                      formatLocalDate(item.spent_on, formatLocale),
                      item.category?.name,
                      item.merchant_name,
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </p>
                  {item.fx_rate ? (
                    <p className="text-sm text-fg-muted">
                      {t('claims.items.rate', {
                        rate: item.fx_rate,
                        delta: item.rounding_delta ?? '0',
                      })}
                    </p>
                  ) : null}
                  <div className="flex flex-wrap gap-1.5">
                    {item.decision === 'rejected' && item.rejected_to ? (
                      <StatusBadge tone="neutral">
                        {t(`claims.items.rejected.${item.rejected_to}`)}
                      </StatusBadge>
                    ) : null}
                    {item.approved_amount ? (
                      <StatusBadge tone="info">
                        {t('claims.items.approved')}
                        <MoneyText money={item.approved_amount} />
                      </StatusBadge>
                    ) : null}
                    {item.reimbursed.amount_minor > 0 ? (
                      <StatusBadge tone="success">
                        {t('claims.items.reimbursed')}
                        <MoneyText money={item.reimbursed} />
                      </StatusBadge>
                    ) : null}
                    {item.has_receipt ? (
                      <StatusBadge tone="neutral" icon="paperclip">
                        {t('claims.items.receipt')}
                      </StatusBadge>
                    ) : null}
                  </div>
                </div>
                <div className="flex items-start gap-2 text-end">
                  <div>
                    <MoneyText money={item.claim_amount} className="font-semibold" />
                    {item.fx_rate ? (
                      <p className="text-sm text-fg-muted">
                        <MoneyText money={item.expense_amount} />
                      </p>
                    ) : null}
                  </div>
                  {canRemove ? (
                    <IconButton
                      icon="trash"
                      label={t('claims.items.remove', { name })}
                      onClick={() => {
                        void remove.submit(item.id);
                      }}
                    />
                  ) : null}
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </Card>
  );
}

function Payments({ claim }: { claim: Claim }) {
  const { t, formatLocale } = useI18n();
  const [removing, setRemoving] = useState<ClaimPayment | null>(null);
  const [voidToo, setVoidToo] = useState(false);
  const remove = useClaimAction(
    claim.id,
    (p: { id: string; voidTx: boolean }) =>
      claimsApi.removePayment(claim.id, p.id, claim.version, p.voidTx),
    'claims.payments.removedToast',
  );
  const editable = claim.status === 'approved' || claim.status === 'paid';
  return (
    <Card title={t('claims.payments.title')}>
      {claim.payments.length === 0 ? (
        <p className="text-fg">{t('claims.payments.empty')}</p>
      ) : (
        <ul>
          {claim.payments.map((p) => (
            <li
              key={p.id}
              className="flex flex-wrap items-start justify-between gap-3 border-b border-line py-3.5 first:pt-0 last:border-b-0 last:pb-0"
            >
              <div className="space-y-1">
                <p className={p.removed ? 'text-fg-muted line-through' : 'font-semibold text-fg'}>
                  <MoneyText money={p.amount} /> · {formatLocalDate(p.received_on, formatLocale)}
                </p>
                <p className="text-sm text-fg-muted">
                  {p.origin === 'recorded'
                    ? t('claims.payments.recorded')
                    : t('claims.payments.linked')}
                  {p.other_income.amount_minor > 0 ? ` · ${t('claims.payments.otherIncome')}` : ''}
                  {p.other_income.amount_minor > 0 ? <MoneyText money={p.other_income} /> : null}
                  {p.removed ? ` · ${t('claims.payments.removed')}` : ''}
                </p>
              </div>
              {editable && !p.removed ? (
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => {
                    setVoidToo(false);
                    remove.clearError();
                    setRemoving(p);
                  }}
                >
                  {t('claims.payments.remove')}
                </Button>
              ) : null}
            </li>
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title={t('claims.payments.removeTitle')}
        description={
          <div className="space-y-3">
            <p>{t('claims.payments.removeBody')}</p>
            {removing?.origin === 'recorded' ? (
              <Checkbox
                label={t('claims.payments.voidToo')}
                checked={voidToo}
                onChange={(event) => {
                  setVoidToo(event.target.checked);
                }}
              />
            ) : null}
          </div>
        }
        confirmLabel={t('claims.payments.removeConfirm')}
        tone="danger"
        pending={remove.pending}
        error={remove.error}
        onConfirm={() => {
          if (!removing) return;
          void remove.submit({ id: removing.id, voidTx: voidToo }).then((ok) => {
            if (ok) setRemoving(null);
          });
        }}
      />
    </Card>
  );
}

function Packs({ claim }: { claim: Claim }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const [busy, setBusy] = useState<string | null>(null);
  const download = async (pack: ClaimPack, file: 'pdf' | 'csv') => {
    setBusy(`${pack.id}-${file}`);
    try {
      const access = await claimsApi.packAccess(claim.id, pack.id, file);
      downloadFromLink(access.url, access.filename || `claim-pack.${file}`);
    } catch (failure) {
      toast.show({ tone: 'danger', title: claimsErrorMessage(failure, t, formatLocale) });
    } finally {
      setBusy(null);
    }
  };
  return (
    <Card title={t('claims.packs.title')}>
      {claim.packs.length === 0 ? (
        <p className="text-fg">{t('claims.packs.empty')}</p>
      ) : (
        <ul>
          {claim.packs.map((pack) => {
            const created = parseTimestamp(pack.created_at);
            return (
              <li
                key={pack.id}
                className="space-y-2 border-b border-line py-3.5 first:pt-0 last:border-b-0 last:pb-0"
              >
                <p className="font-semibold text-fg">
                  {t('claims.packs.item', {
                    date: created ? formatDateTime(created, formatLocale) : pack.created_at,
                  })}
                </p>
                <p className="text-sm text-fg-muted">
                  {pack.parts.length === 0
                    ? t('claims.packs.summaryOnly')
                    : t('claims.packs.parts', {
                        parts: pack.parts.map((p) => t(packPartLabel[p])).join(', '),
                      })}
                </p>
                {pack.expired ? (
                  <p className="text-sm text-fg-muted">{t('claims.packs.expired')}</p>
                ) : (
                  <div className="flex flex-wrap gap-2">
                    <Button
                      variant="secondary"
                      size="sm"
                      loading={busy === `${pack.id}-pdf`}
                      onClick={() => {
                        void download(pack, 'pdf');
                      }}
                    >
                      <Icon name="download" className="size-4" />
                      {t('claims.packs.downloadPdf')}
                    </Button>
                    {pack.has_csv ? (
                      <Button
                        variant="secondary"
                        size="sm"
                        loading={busy === `${pack.id}-csv`}
                        onClick={() => {
                          void download(pack, 'csv');
                        }}
                      >
                        <Icon name="download" className="size-4" />
                        {t('claims.packs.downloadCsv')}
                      </Button>
                    ) : null}
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </Card>
  );
}

function Timeline({ claim }: { claim: Claim }) {
  const { t, formatLocale } = useI18n();
  return (
    <Card title={t('claims.timeline.title')}>
      <ol className="space-y-2">
        {claim.timeline.map((event, index) => {
          const at = parseTimestamp(event.at);
          return (
            <li key={`${event.kind}-${index}`} className="text-sm text-fg">
              <span className="font-medium">{t(timelineLabel[event.kind])}</span>
              {event.on_date
                ? ` ${t('claims.timeline.on', { date: formatLocalDate(event.on_date, formatLocale) })}`
                : ''}
              {at ? (
                <span className="text-fg-muted"> · {formatDateTime(at, formatLocale)}</span>
              ) : null}
            </li>
          );
        })}
      </ol>
    </Card>
  );
}

/** One claim: details, totals, items, payments, timeline and packs, with the actions it allows. */
export function ClaimPage() {
  const { t, formatLocale } = useI18n();
  const { claimId = '' } = useParams();
  const claim = useClaim(claimId);
  const [open, setOpen] = useState<Open>(null);
  useDocumentTitle(claim.data?.title ?? t('claims.documentTitle'));
  if (!claim.isSuccess) {
    return (
      <ClaimQueryState
        isPending={claim.isPending}
        error={claim.error}
        retrying={claim.isFetching}
        onRetry={() => {
          void claim.refetch();
        }}
      />
    );
  }
  const c = claim.data;
  const can = (a: Claim['actions'][number]) => c.actions.includes(a);
  const dialog = (name: Exclude<Open, null>) => ({
    claim: c,
    open: open === name,
    onOpenChange: (next: boolean) => {
      setOpen(next ? name : null);
    },
  });
  return (
    <>
      <p className="mb-2">
        <TextLink to={paths.claims}>
          <Icon name="arrow-left" className="me-1 inline size-4" />
          {t('claims.back')}
        </TextLink>
      </p>
      <PageHeader
        title={c.title}
        description={
          <StatusBadge tone={statusTone[c.status]}>{t(statusLabel[c.status])}</StatusBadge>
        }
        actions={
          <div className="flex flex-wrap gap-2">
            {can('submit') ? (
              <Button
                onClick={() => {
                  setOpen('submit');
                }}
              >
                {t('claims.action.submit')}
              </Button>
            ) : null}
            {can('approve') ? (
              <Button
                onClick={() => {
                  setOpen('approve');
                }}
              >
                {t('claims.action.approve')}
              </Button>
            ) : null}
            {can('record_payment') ? (
              <Button
                onClick={() => {
                  setOpen('payment');
                }}
              >
                {t('claims.action.recordPayment')}
              </Button>
            ) : null}
            {can('edit') ? (
              <Button
                variant="secondary"
                onClick={() => {
                  setOpen('edit');
                }}
              >
                {t('claims.action.edit')}
              </Button>
            ) : null}
            {can('export') ? (
              <Button
                variant="secondary"
                onClick={() => {
                  setOpen('pack');
                }}
              >
                {t('claims.action.export')}
              </Button>
            ) : null}
            {can('close') ? (
              <Button
                variant="secondary"
                onClick={() => {
                  setOpen('close');
                }}
              >
                {t('claims.action.close')}
              </Button>
            ) : null}
            {can('cancel') ? (
              <Button
                variant="ghost"
                onClick={() => {
                  setOpen('cancel');
                }}
              >
                {t('claims.action.cancel')}
              </Button>
            ) : null}
          </div>
        }
      />
      <div className="space-y-6">
        <Card>
          <Facts>
            <Fact label={t('claims.detail.payer')}>{c.payer_name}</Fact>
            <Fact label={t('claims.detail.currency')}>{c.currency}</Fact>
            {c.period_from || c.period_to ? (
              <Fact label={t('claims.detail.period')}>
                {[c.period_from, c.period_to]
                  .map((d) => (d ? formatLocalDate(d, formatLocale) : '…'))
                  .join(' – ')}
              </Fact>
            ) : null}
            {c.reference_label ? (
              <Fact label={t('claims.detail.reference')}>{c.reference_label}</Fact>
            ) : null}
            {c.submitted_on ? (
              <Fact label={t('claims.detail.submittedOn')}>
                {formatLocalDate(c.submitted_on, formatLocale)}
              </Fact>
            ) : null}
            {c.approved_on ? (
              <Fact label={t('claims.detail.approvedOn')}>
                {formatLocalDate(c.approved_on, formatLocale)}
              </Fact>
            ) : null}
            {c.paid_on ? (
              <Fact label={t('claims.detail.paidOn')}>
                {formatLocalDate(c.paid_on, formatLocale)}
              </Fact>
            ) : null}
            {c.closed_on ? (
              <Fact label={t('claims.detail.closedOn')}>
                {formatLocalDate(c.closed_on, formatLocale)}
              </Fact>
            ) : null}
          </Facts>
          {c.waiting_days !== undefined ? (
            <p className="mt-3 text-sm text-fg">
              {t('claims.detail.waiting', { count: c.waiting_days })}
            </p>
          ) : null}
          {c.notes ? (
            <p className="mt-3 whitespace-pre-line text-sm text-fg">
              <span className="font-medium">{t('claims.detail.notes')}: </span>
              {c.notes}
            </p>
          ) : null}
        </Card>
        <Totals claim={c} />
        <Items
          claim={c}
          onAdd={() => {
            setOpen('add');
          }}
        />
        <Payments claim={c} />
        <Timeline claim={c} />
        <Packs claim={c} />
      </div>
      {can('edit') && open === 'edit' ? <EditClaimDialog {...dialog('edit')} /> : null}
      {can('add_items') && open === 'add' ? <AddExpensesDialog {...dialog('add')} /> : null}
      {can('submit') ? <SubmitDialog {...dialog('submit')} /> : null}
      {can('approve') && open === 'approve' ? <ApproveDialog {...dialog('approve')} /> : null}
      {can('record_payment') && open === 'payment' ? (
        <PaymentDialog {...dialog('payment')} />
      ) : null}
      {can('close') ? <CloseDialog {...dialog('close')} /> : null}
      {can('cancel') ? <CancelDialog {...dialog('cancel')} /> : null}
      {can('export') && open === 'pack' ? <PackDialog {...dialog('pack')} /> : null}
    </>
  );
}
