import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ChartTable } from '@/shared/components/charts/ChartFrame';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Disclosure } from '@/shared/components/Disclosure';
import { Fact, Facts } from '@/shared/components/Facts';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { Select } from '@/shared/components/Select';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import {
  paths,
  policyEditPath,
  taxEntryNewPath,
  ownedItemPath,
  transactionPath,
} from '@/shared/config/paths';
import { formatLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { insuranceApi, usePolicy } from '../api';
import { ClaimStatusBadge, DueStateBadge, PolicyStatusBadge } from '../components/Badges';
import { BackLink } from '../components/BackLink';
import { ClaimDialog } from '../components/ClaimDialog';
import { DocumentList } from '../components/DocumentList';
import { DocumentUpload } from '../components/DocumentUpload';
import { PayDialog } from '../components/PayDialog';
import { RenewDialog } from '../components/RenewDialog';
import { insuranceErrorMessage, isNotFound, isStalePolicy } from '../errors';
import { insuranceKeys } from '../keys';
import { END_STATUSES, frequencyLabel, policyKindLabel, policyStatusLook } from '../labels';
import { usePolicyAction } from '../usePolicyAction';
import type { Claim, EndStatus, PolicyDetail, PremiumDue, PremiumPayment } from '../types';

/** A payment's state in words: counts, removed, or its transaction voided. */
function paymentState(payment: PremiumPayment, t: ReturnType<typeof useI18n>['t']): string {
  if (payment.removed) return t('insurance.payment.removed');
  if (!payment.counts) {
    return payment.transaction?.deleted
      ? t('insurance.payment.deleted')
      : t('insurance.payment.voided');
  }
  return payment.source === 'recorded'
    ? t('insurance.payment.recorded')
    : t('insurance.payment.linked');
}

function PolicyBody({ detail, today }: { detail: PolicyDetail; today: string }) {
  const { t, formatLocale } = useI18n();
  const navigate = useNavigate();
  const toast = useToast();
  const queryClient = useQueryClient();
  const policy = detail.policy;
  const term = policy.term;
  const [paying, setPaying] = useState<PremiumDue | null>(null);
  const [renewing, setRenewing] = useState(false);
  const [claimDialog, setClaimDialog] = useState<{ claim?: Claim } | null>(null);
  const [removingPayment, setRemovingPayment] = useState<PremiumPayment | null>(null);
  const [deletingClaim, setDeletingClaim] = useState<Claim | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const [deletePending, setDeletePending] = useState(false);
  const [endStatus, setEndStatus] = useState<EndStatus>('matured');
  const [endDate, setEndDate] = useState(today);
  const [error, setError] = useState<{ message: string; stale: boolean } | null>(null);
  const run = usePolicyAction(policy.id, (fn: () => Promise<PolicyDetail>) => fn());
  function act(fn: () => Promise<PolicyDetail>, done?: () => void) {
    setError(null);
    run.mutate(fn, {
      onSuccess: () => done?.(),
      onError: (failure) => {
        setError({
          message: insuranceErrorMessage(failure, t, formatLocale),
          stale: isStalePolicy(failure),
        });
      },
    });
  }
  const unpaid = (due: PremiumDue) => due.state !== 'paid';
  return (
    <div className="space-y-6">
      {error ? (
        <Alert
          tone={error.stale ? 'warning' : 'danger'}
          live="assertive"
          title={error.stale ? t('insurance.reloaded') : t('insurance.actionFailed')}
        >
          {error.message}
        </Alert>
      ) : null}
      {policy.status === 'lapsed' ? (
        <Alert tone="danger" title={t('insurance.detail.lapsedTitle')}>
          {t('insurance.detail.lapsedBody', {
            date: policy.lapsed_on ? formatLocalDate(policy.lapsed_on, formatLocale) : '',
          })}
        </Alert>
      ) : policy.status === 'in_grace' && policy.grace_ends_on ? (
        <Alert tone="warning" title={t('insurance.detail.graceTitle')}>
          {t('insurance.detail.graceBody', {
            date: formatLocalDate(policy.grace_ends_on, formatLocale),
          })}
        </Alert>
      ) : null}
      {policy.term_ended && detail.actions.end ? (
        <Alert tone="info" title={t('insurance.detail.termEndedTitle')}>
          {t('insurance.detail.termEndedBody')}
        </Alert>
      ) : null}

      <Card>
        <Facts>
          <Fact label={t('insurance.field.status')}>
            <PolicyStatusBadge status={policy.status} />
          </Fact>
          <Fact label={t('insurance.field.kind')}>{t(policyKindLabel[policy.kind])}</Fact>
          {policy.insurer_label ? (
            <Fact label={t('insurance.field.insurer')}>{policy.insurer_label}</Fact>
          ) : null}
          {policy.ref_last4 ? (
            <Fact label={t('insurance.field.ref')}>{`•••• ${policy.ref_last4}`}</Fact>
          ) : null}
          {term.cover ? (
            <Fact label={t('insurance.field.cover')}>
              <MoneyText money={term.cover} className="text-2xl font-bold tracking-tight" />
            </Fact>
          ) : null}
          {term.premium && term.frequency ? (
            <Fact label={t('insurance.field.premium')}>
              <MoneyText money={term.premium} /> · {t(frequencyLabel[term.frequency])}
              {policy.premium_per_year ? (
                <span className="block text-sm text-fg-muted">
                  {t('insurance.detail.perYear')} <MoneyText money={policy.premium_per_year} />
                </span>
              ) : null}
            </Fact>
          ) : null}
          <Fact label={t('insurance.detail.term')}>
            {formatLocalDate(term.start_on, formatLocale)} →{' '}
            {term.end_on ? formatLocalDate(term.end_on, formatLocale) : t('insurance.policy.noEnd')}
          </Fact>
          <Fact label={t('insurance.detail.nextDue')}>
            {policy.next_due_on
              ? formatLocalDate(policy.next_due_on, formatLocale)
              : term.premium
                ? t('insurance.policy.allPaid')
                : t('insurance.policy.noPremium')}
          </Fact>
          <Fact label={t('insurance.field.graceDays')}>{String(term.grace_days)}</Fact>
          {policy.covered_people.length > 0 ? (
            <Fact label={t('insurance.field.covered')}>{policy.covered_people.join(', ')}</Fact>
          ) : null}
          {policy.nominees.length > 0 ? (
            <Fact label={t('insurance.field.nominees')}>{policy.nominees.join(', ')}</Fact>
          ) : null}
          {detail.agent_label || detail.agent_phone ? (
            <Fact label={t('insurance.field.agentLabel')}>
              {detail.agent_label}
              {detail.agent_phone ? (
                <a
                  href={`tel:${detail.agent_phone.replace(/[^\d+]/g, '')}`}
                  className="block text-accent underline-offset-4 hover:underline"
                >
                  {detail.agent_phone}
                </a>
              ) : null}
            </Fact>
          ) : null}
          {policy.vehicle ? (
            <Fact label={t('insurance.field.vehicle')}>
              <Link
                to={ownedItemPath(policy.vehicle.id)}
                className="text-accent underline-offset-4 hover:underline"
              >
                {policy.vehicle.name}
              </Link>
            </Fact>
          ) : null}
          {detail.top_up_note ? (
            <Fact label={t('insurance.field.topUp')}>{detail.top_up_note}</Fact>
          ) : null}
          {detail.room_rent_note ? (
            <Fact label={t('insurance.field.roomRent')}>{detail.room_rent_note}</Fact>
          ) : null}
          {policy.ended_on ? (
            <Fact label={t('insurance.detail.endedOn')}>
              {formatLocalDate(policy.ended_on, formatLocale)}
            </Fact>
          ) : null}
          {detail.reinstated_on ? (
            <Fact label={t('insurance.detail.reinstatedOn')}>
              {formatLocalDate(detail.reinstated_on, formatLocale)}
            </Fact>
          ) : null}
        </Facts>
        <div className="mt-4 flex flex-wrap gap-2">
          {detail.actions.edit ? (
            <ButtonLink to={policyEditPath(policy.id)} variant="secondary">
              {t('insurance.edit.title')}
            </ButtonLink>
          ) : null}
          {detail.actions.reinstate ? (
            <Button
              loading={run.isPending}
              onClick={() => {
                act(() => insuranceApi.reinstate(policy.id, policy.version));
              }}
            >
              {t('insurance.detail.reinstate')}
            </Button>
          ) : null}
          {detail.actions.renew ? (
            <Button
              variant="secondary"
              onClick={() => {
                setRenewing(true);
              }}
            >
              {t('insurance.renew.title')}
            </Button>
          ) : null}
          {detail.actions.reopen ? (
            <Button
              variant="secondary"
              loading={run.isPending}
              onClick={() => {
                act(() => insuranceApi.reopen(policy.id, policy.version));
              }}
            >
              {t('insurance.detail.reopen')}
            </Button>
          ) : null}
        </div>
        {detail.actions.reinstate ? (
          <p className="mt-2 text-sm text-fg-muted">{t('insurance.detail.reinstateHelp')}</p>
        ) : null}
        {detail.actions.end ? (
          <Disclosure summary={t('insurance.end.title')} className="mt-4">
            <div className="flex flex-wrap items-end gap-3">
              <Select
                label={t('insurance.end.how')}
                value={endStatus}
                onChange={(event) => {
                  setEndStatus(event.target.value as EndStatus);
                }}
                options={END_STATUSES.map((value) => ({
                  value,
                  label: t(policyStatusLook[value].label),
                }))}
              />
              <TextField
                type="date"
                label={t('insurance.end.date')}
                value={endDate}
                max={today}
                onChange={(event) => {
                  setEndDate(event.target.value);
                }}
              />
              <Button
                variant="secondary"
                loading={run.isPending}
                onClick={() => {
                  act(() =>
                    insuranceApi.end(policy.id, {
                      version: policy.version,
                      status: endStatus,
                      date: endDate,
                    }),
                  );
                }}
              >
                {t('insurance.end.save')}
              </Button>
            </div>
            <p className="mt-2 text-sm text-fg-muted">{t('insurance.end.help')}</p>
          </Disclosure>
        ) : null}
      </Card>

      <Card title={t('insurance.schedule.title')} description={t('insurance.schedule.description')}>
        {detail.schedule.length === 0 ? (
          <p className="text-sm text-fg-muted">
            {term.premium ? t('insurance.schedule.none') : t('insurance.schedule.noPremium')}
          </p>
        ) : (
          <div className="overflow-x-auto">
            <ChartTable
              caption={t('insurance.schedule.title')}
              columns={[
                t('insurance.schedule.due'),
                t('insurance.schedule.state'),
                t('insurance.schedule.amount'),
                t('insurance.schedule.graceEnds'),
                t('insurance.schedule.actions'),
              ]}
              rows={detail.schedule.map((due) => ({
                key: due.due_on,
                cells: [
                  formatLocalDate(due.due_on, formatLocale),
                  <DueStateBadge key="s" state={due.state} />,
                  <MoneyText key="a" money={due.amount} />,
                  formatLocalDate(due.grace_ends_on, formatLocale),
                  unpaid(due) && detail.actions.pay_premium ? (
                    <Button
                      key="p"
                      size="sm"
                      onClick={() => {
                        setPaying(due);
                      }}
                    >
                      {t('insurance.schedule.pay')}
                      <span className="sr-only">
                        {' '}
                        · {formatLocalDate(due.due_on, formatLocale)}
                      </span>
                    </Button>
                  ) : (
                    ''
                  ),
                ],
              }))}
            />
          </div>
        )}
      </Card>

      <Card title={t('insurance.payments.title')}>
        {detail.payments.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('insurance.payments.none')}</p>
        ) : (
          <ul className="divide-y divide-line">
            {detail.payments.map((payment) => (
              <li
                key={payment.id}
                className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3.5 first:pt-0 last:pb-0"
              >
                <div className="min-w-0">
                  <p className="font-semibold text-fg">
                    {t('insurance.payments.for', {
                      date: formatLocalDate(payment.due_on, formatLocale),
                      term: payment.term_no,
                    })}
                  </p>
                  <p className="text-sm text-fg-muted">
                    {t('insurance.payments.paidOn', {
                      date: formatLocalDate(payment.paid_on, formatLocale),
                    })}{' '}
                    · {paymentState(payment, t)}
                  </p>
                  {payment.transaction ? (
                    <Link
                      to={transactionPath(payment.transaction.id)}
                      className="text-sm text-accent underline-offset-4 hover:underline"
                    >
                      {t('insurance.payments.openTransaction')}
                    </Link>
                  ) : null}
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {payment.counts ? (
                    <StatusBadge tone="success" icon="check-circle">
                      {t('insurance.payments.counts')}
                    </StatusBadge>
                  ) : (
                    <StatusBadge tone="neutral" icon="x-circle">
                      {t('insurance.payments.notCounting')}
                    </StatusBadge>
                  )}
                  <MoneyText
                    money={payment.amount}
                    className={payment.counts ? 'font-semibold' : 'font-semibold line-through'}
                  />
                  {payment.tax_saver && payment.transaction ? (
                    <ButtonLink
                      size="sm"
                      variant="secondary"
                      to={taxEntryNewPath(
                        payment.tax_saver.year,
                        payment.tax_saver.category,
                        payment.transaction.id,
                      )}
                    >
                      {t('insurance.payments.addToTaxSaver')}
                    </ButtonLink>
                  ) : null}
                  {!payment.removed ? (
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        setRemovingPayment(payment);
                      }}
                    >
                      {t('insurance.payments.remove')}
                    </Button>
                  ) : null}
                </div>
              </li>
            ))}
          </ul>
        )}
        <p className="mt-3 text-sm text-fg-muted">{t('insurance.payments.taxSaverHelp')}</p>
      </Card>

      <Card
        title={t('insurance.claims.title')}
        actions={
          detail.actions.add_claim ? (
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                setClaimDialog({});
              }}
            >
              {t('insurance.claim.addTitle')}
            </Button>
          ) : null
        }
      >
        {detail.claims.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('insurance.claims.none')}</p>
        ) : (
          <ul className="space-y-3">
            {detail.claims.map((claim) => (
              <li key={claim.id} className="space-y-2 rounded-lg bg-surface-muted p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p className="font-semibold text-fg">
                    {claim.what_for} · {formatLocalDate(claim.claim_date, formatLocale)}
                  </p>
                  <ClaimStatusBadge status={claim.status} />
                </div>
                <p className="text-sm text-fg">
                  {t('insurance.claims.claimed')} <MoneyText money={claim.claimed} />
                  {claim.settled ? (
                    <>
                      {' · '}
                      {t('insurance.claims.settled')} <MoneyText money={claim.settled} />
                    </>
                  ) : null}
                </p>
                {claim.transaction ? (
                  <Link
                    to={transactionPath(claim.transaction.id)}
                    className="text-sm text-accent underline-offset-4 hover:underline"
                  >
                    {t('insurance.claims.openIncome')}
                  </Link>
                ) : null}
                <DocumentList
                  documents={claim.documents}
                  detaching={run.isPending}
                  onDetach={(fileId) => {
                    act(() => insuranceApi.detachClaimDocument(claim.id, fileId));
                  }}
                />
                <DocumentUpload
                  label={t('insurance.claims.attach')}
                  onUploaded={async (file) => {
                    const next = await insuranceApi.attachClaimDocument(claim.id, file.id);
                    queryClient.setQueryData(insuranceKeys.policy(policy.id), next);
                    void queryClient.invalidateQueries({ queryKey: insuranceKeys.all });
                  }}
                />
                <div className="flex flex-wrap gap-2">
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => {
                      setClaimDialog({ claim });
                    }}
                  >
                    {t('insurance.claim.editTitle')}
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => {
                      setDeletingClaim(claim);
                    }}
                  >
                    {t('insurance.claims.delete')}
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </Card>

      <Card
        title={t('insurance.documents.title')}
        description={t('insurance.documents.description')}
      >
        <div className="space-y-3">
          <DocumentList
            documents={detail.documents}
            detaching={run.isPending}
            onDetach={(fileId) => {
              act(() => insuranceApi.detachDocument(policy.id, fileId));
            }}
          />
          <DocumentUpload
            label={t('insurance.documents.attach')}
            onUploaded={async (file) => {
              const next = await insuranceApi.attachDocument(policy.id, file.id);
              queryClient.setQueryData(insuranceKeys.policy(policy.id), next);
              void queryClient.invalidateQueries({ queryKey: insuranceKeys.all });
            }}
          />
        </div>
      </Card>

      {detail.terms.length > 1 ? (
        <Card title={t('insurance.terms.title')}>
          <ol className="space-y-2 text-sm">
            {detail.terms.map((item) => (
              <li key={item.term_no} className="rounded-lg bg-surface-muted p-4">
                <p className="font-semibold text-fg">
                  {t('insurance.terms.number', { number: item.term_no })}
                  {item.current ? ` · ${t('insurance.terms.current')}` : ''}
                </p>
                <p className="text-fg-muted">
                  {formatLocalDate(item.start_on, formatLocale)} →{' '}
                  {item.end_on
                    ? formatLocalDate(item.end_on, formatLocale)
                    : t('insurance.policy.noEnd')}
                </p>
                <p className="text-fg">
                  {item.cover ? (
                    <>
                      {t('insurance.field.cover')}: <MoneyText money={item.cover} />
                    </>
                  ) : null}
                  {item.premium && item.frequency ? (
                    <>
                      {item.cover ? ' · ' : ''}
                      {t('insurance.field.premium')}: <MoneyText money={item.premium} /> (
                      {t(frequencyLabel[item.frequency])})
                    </>
                  ) : null}
                </p>
              </li>
            ))}
          </ol>
        </Card>
      ) : null}

      {detail.notes ? (
        <Card title={t('insurance.field.notes')}>
          <p className="text-sm whitespace-pre-wrap">{detail.notes}</p>
        </Card>
      ) : null}

      {detail.actions.delete ? (
        <Card title={t('insurance.delete.title')}>
          <p className="text-sm text-fg-muted">{t('insurance.delete.help')}</p>
          <Button
            variant="danger"
            className="mt-3"
            onClick={() => {
              setDeleteError(null);
              setDeleting(true);
            }}
          >
            {t('insurance.delete.action')}
          </Button>
        </Card>
      ) : null}
      <p className="text-sm text-fg-muted">
        {detail.disclaimer ? t('insurance.disclaimer') : null}
      </p>

      {paying ? (
        <PayDialog
          detail={detail}
          due={paying}
          today={today}
          onOpenChange={(open) => {
            if (!open) setPaying(null);
          }}
        />
      ) : null}
      {renewing ? <RenewDialog detail={detail} onOpenChange={setRenewing} /> : null}
      {claimDialog ? (
        <ClaimDialog
          detail={detail}
          {...(claimDialog.claim ? { claim: claimDialog.claim } : {})}
          today={today}
          onOpenChange={(open) => {
            if (!open) setClaimDialog(null);
          }}
        />
      ) : null}
      <ConfirmDialog
        open={removingPayment !== null}
        onOpenChange={(open) => {
          if (!open) setRemovingPayment(null);
        }}
        title={t('insurance.payments.removeTitle')}
        description={t('insurance.payments.removeBody')}
        confirmLabel={t('insurance.payments.remove')}
        pending={run.isPending}
        onConfirm={() => {
          const payment = removingPayment;
          if (!payment) return;
          act(
            () => insuranceApi.removePayment(policy.id, payment.id),
            () => {
              setRemovingPayment(null);
            },
          );
        }}
      />
      <ConfirmDialog
        open={deletingClaim !== null}
        onOpenChange={(open) => {
          if (!open) setDeletingClaim(null);
        }}
        title={t('insurance.claims.deleteTitle')}
        description={t('insurance.claims.deleteBody')}
        confirmLabel={t('insurance.claims.delete')}
        pending={run.isPending}
        onConfirm={() => {
          const claim = deletingClaim;
          if (!claim) return;
          act(
            () => insuranceApi.deleteClaim(claim.id, claim.version),
            () => {
              setDeletingClaim(null);
            },
          );
        }}
      />
      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={t('insurance.delete.confirmTitle', { label: policy.label })}
        description={t('insurance.delete.confirmBody')}
        confirmLabel={t('insurance.delete.action')}
        pending={deletePending}
        error={deleteError}
        onConfirm={() => {
          setDeletePending(true);
          setDeleteError(null);
          insuranceApi
            .remove(policy.id, policy.version)
            .then(() => {
              queryClient.removeQueries({ queryKey: insuranceKeys.policy(policy.id) });
              void queryClient.invalidateQueries({ queryKey: insuranceKeys.all });
              toast.show({ tone: 'success', title: t('insurance.delete.done') });
              void navigate(paths.insurance);
            })
            .catch((failure: unknown) => {
              setDeleteError(insuranceErrorMessage(failure, t, formatLocale));
              if (isStalePolicy(failure))
                void queryClient.invalidateQueries({ queryKey: insuranceKeys.all });
            })
            .finally(() => {
              setDeletePending(false);
            });
        }}
      />
    </div>
  );
}

/** One policy: summary, premium schedule, payments, claims, documents and terms. */
export function PolicyPage() {
  const { t } = useI18n();
  const user = useCurrentUser();
  const { policyId = '' } = useParams();
  const policy = usePolicy(policyId);
  useDocumentTitle(policy.data?.policy.label ?? t('insurance.detail.title'));
  const today = todayInTimeZone(user.timezone);
  let body;
  if (policy.isPending) body = <LoadingState label={t('insurance.loading')} />;
  else if (policy.isError) {
    body = isNotFound(policy.error) ? (
      <EmptyState
        titleAs="h2"
        icon="search"
        title={t('insurance.notFound.title')}
        description={t('insurance.notFound.body')}
        action={<ButtonLink to={paths.insurance}>{t('insurance.back')}</ButtonLink>}
      />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('insurance.error')}
        error={policy.error}
        retrying={policy.isFetching}
        onRetry={() => {
          void policy.refetch();
        }}
      />
    );
  } else body = <PolicyBody detail={policy.data} today={today} />;
  return (
    <>
      <BackLink to={paths.insurance} label={t('insurance.back')} />
      <PageHeader
        title={policy.data?.policy.label ?? t('insurance.detail.title')}
        description={policy.data ? t(policyKindLabel[policy.data.policy.kind]) : undefined}
      />
      {body}
    </>
  );
}
