import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ChartTable } from '@/shared/components/charts/ChartFrame';
import { Disclosure } from '@/shared/components/Disclosure';
import { Fact, Facts } from '@/shared/components/Facts';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { TextField } from '@/shared/components/TextField';
import { holdingPath, paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { investmentsApi, useHolding, useSipSuggestions } from '../api';
import { BackLink } from '../components/BackLink';
import { EditDialog } from '../components/EditDialog';
import { FlowDialog } from '../components/FlowDialog';
import { MatureDialog } from '../components/MatureDialog';
import { MaturityBlock } from '../components/MaturityBlock';
import { ValueDialog } from '../components/ValueDialog';
import { ValuesChart } from '../components/ValuesChart';
import { XirrSummary } from '../components/XirrSummary';
import { investmentErrorMessage, isNotFound, isStaleHolding } from '../errors';
import { todayIn } from '../form';
import { investmentKeys } from '../keys';
import { flowKindLabel, goldFormLabel, holdingTypeLabel, statusLabel } from '../labels';
import { useHoldingAction } from '../useHoldingAction';
import type { HoldingDetail } from '../types';

function SipSuggestions({ detail }: { detail: HoldingDetail }) {
  const { t, formatLocale } = useI18n();
  const id = detail.holding.id;
  const sip = useSipSuggestions(id, Boolean(detail.holding.sip) && !detail.holding.archived);
  const idempotency = useIdempotencyKey();
  const [error, setError] = useState<string | null>(null);
  const queryClient = useQueryClient();
  const accept = useHoldingAction(
    id,
    (vars: { due: string; transactionId: string; date: string; amount: string }) =>
      investmentsApi.addFlow(
        id,
        {
          kind: 'sip',
          date: vars.date,
          amount: vars.amount,
          transaction_id: vars.transactionId,
          sip_due_on: vars.due,
        },
        idempotency.key,
      ),
  );
  if (!detail.holding.sip || !sip.data) return null;
  return (
    <Card title={t('investments.sip.title')} description={sip.data.rule}>
      {sip.data.due.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('investments.sip.none')}</p>
      ) : (
        <ul className="space-y-3 text-sm">
          {sip.data.due.map((due) => (
            <li key={due.due_on} className="space-y-2 rounded-lg bg-surface-muted p-4">
              <p className="font-semibold text-fg">
                {t('investments.sip.due', { date: formatLocalDate(due.due_on, formatLocale) })} ·{' '}
                <MoneyText money={due.amount} />
              </p>
              {due.recorded ? (
                <StatusBadge tone="success" icon="check-circle">
                  {t('investments.sip.recorded')}
                </StatusBadge>
              ) : due.candidates.length === 0 ? (
                <p className="text-fg-muted">{t('investments.sip.noMatch')}</p>
              ) : (
                <ul className="mt-2 space-y-2">
                  {due.candidates.map((candidate) => (
                    <li
                      key={candidate.transaction_id}
                      className="flex flex-wrap items-center justify-between gap-2"
                    >
                      <span>
                        {formatLocalDate(candidate.local_date, formatLocale)} ·{' '}
                        {candidate.account_name}
                        {candidate.description ? ` · ${candidate.description}` : ''}
                      </span>
                      <Button
                        size="sm"
                        variant="secondary"
                        loading={accept.isPending}
                        onClick={() => {
                          setError(null);
                          accept.mutate(
                            {
                              due: due.due_on,
                              transactionId: candidate.transaction_id,
                              date: candidate.local_date,
                              amount: candidate.amount.amount,
                            },
                            {
                              onSuccess: () => {
                                idempotency.renew();
                                void queryClient.invalidateQueries({
                                  queryKey: investmentKeys.sip(id),
                                });
                              },
                              onError: (failure) => {
                                setError(investmentErrorMessage(failure, t, formatLocale));
                              },
                            },
                          );
                        }}
                      >
                        {t('investments.sip.accept')}
                      </Button>
                    </li>
                  ))}
                </ul>
              )}
            </li>
          ))}
        </ul>
      )}
      {error ? (
        <p role="alert" className="mt-2 text-sm text-danger">
          {error}
        </p>
      ) : null}
    </Card>
  );
}

function HoldingBody({ detail, today }: { detail: HoldingDetail; today: string }) {
  const { t, formatLocale } = useI18n();
  const navigate = useNavigate();
  const holding = detail.holding;
  const [flowOpen, setFlowOpen] = useState(false);
  const [valueOpen, setValueOpen] = useState(false);
  const [matureOpen, setMatureOpen] = useState(false);
  const [editOpen, setEditOpen] = useState(false);
  const [closeDate, setCloseDate] = useState(today);
  const [error, setError] = useState<{ message: string; stale: boolean } | null>(null);
  const run = useHoldingAction(holding.id, (fn: () => Promise<HoldingDetail>) => fn());
  function act(fn: () => Promise<HoldingDetail>) {
    setError(null);
    run.mutate(fn, {
      onError: (failure) => {
        // A stale holding is reloaded by useHoldingAction; say so.
        setError({
          message: investmentErrorMessage(failure, t, formatLocale),
          stale: isStaleHolding(failure),
        });
      },
    });
  }
  return (
    <div className="space-y-6">
      {error ? (
        <Alert
          tone={error.stale ? 'warning' : 'danger'}
          live="assertive"
          title={error.stale ? t('investments.reloaded') : t('investments.actionFailed')}
        >
          {error.message}
        </Alert>
      ) : null}
      <Card>
        <Facts>
          <Fact label={t('investments.column.value')}>
            <MoneyText money={holding.value.amount} className="text-2xl font-bold tracking-tight" />
            <span className="block text-sm text-fg-muted">
              {holding.value.source === 'recorded' && holding.value.as_of
                ? t('investments.value.asOf', {
                    date: formatLocalDate(holding.value.as_of, formatLocale),
                  })
                : holding.value.source === 'closed'
                  ? t('investments.value.closed')
                  : t('investments.value.atCost')}
            </span>
            {holding.value.stale ? (
              <StatusBadge tone="warning" icon="clock">
                {t('investments.value.stale')}
              </StatusBadge>
            ) : null}
          </Fact>
          <Fact label={t('investments.portfolio.netInvested')}>
            <MoneyText money={holding.net_invested} />
          </Fact>
          <Fact label={t('investments.portfolio.gain')}>
            <MoneyText money={holding.gain} emphasis="signed" />
          </Fact>
          <Fact label={t('investments.portfolio.xirr')}>
            <XirrSummary xirr={detail.xirr} />
          </Fact>
          <Fact label={t('investments.field.type')}>
            {t(holdingTypeLabel[holding.holding_type])}
            {holding.gold_form ? ` · ${t(goldFormLabel[holding.gold_form])}` : ''}
          </Fact>
          <Fact label={t('investments.field.status')}>{t(statusLabel[holding.status])}</Fact>
          {holding.institution_label ? (
            <Fact label={t('investments.field.institution')}>{holding.institution_label}</Fact>
          ) : null}
          {holding.ref_last4 ? (
            <Fact label={t('investments.field.ref')}>{`•••• ${holding.ref_last4}`}</Fact>
          ) : null}
          {holding.linked_account ? (
            <Fact label={t('investments.field.account')}>
              {holding.linked_account.name}
              <span className="block text-sm text-fg-muted">
                {holding.counted_in_account
                  ? t('investments.account.counted')
                  : t('investments.account.cashPart')}
              </span>
            </Fact>
          ) : null}
        </Facts>
        <div className="mt-4 flex flex-wrap gap-2">
          {detail.actions.edit ? (
            <Button
              variant="secondary"
              onClick={() => {
                setEditOpen(true);
              }}
            >
              {t('investments.edit.title')}
            </Button>
          ) : null}
          {detail.actions.add_value ? (
            <Button
              onClick={() => {
                setValueOpen(true);
              }}
            >
              {t('investments.value.add')}
            </Button>
          ) : null}
          {detail.actions.add_flow ? (
            <Button
              variant="secondary"
              onClick={() => {
                setFlowOpen(true);
              }}
            >
              {t('investments.flow.add')}
            </Button>
          ) : null}
          {detail.actions.record_maturity ? (
            <Button
              variant="secondary"
              onClick={() => {
                setMatureOpen(true);
              }}
            >
              {t('investments.mature.title')}
            </Button>
          ) : null}
          {detail.actions.archive ? (
            <Button
              variant="ghost"
              loading={run.isPending}
              onClick={() => {
                act(() => investmentsApi.archive(holding.id, holding.version));
              }}
            >
              {t('investments.archive')}
            </Button>
          ) : null}
          {detail.actions.restore ? (
            <Button
              variant="secondary"
              loading={run.isPending}
              onClick={() => {
                act(() => investmentsApi.restore(holding.id, holding.version));
              }}
            >
              {t('investments.restore')}
            </Button>
          ) : null}
        </div>
        {detail.actions.close ? (
          <Disclosure summary={t('investments.close.title')} className="mt-4">
            <div className="flex flex-wrap items-end gap-2">
              <TextField
                type="date"
                label={t('investments.close.date')}
                value={closeDate}
                onChange={(event) => {
                  setCloseDate(event.target.value);
                }}
              />
              <Button
                variant="danger"
                loading={run.isPending}
                onClick={() => {
                  act(() => investmentsApi.close(holding.id, holding.version, closeDate));
                }}
              >
                {t('investments.close.save')}
              </Button>
            </div>
          </Disclosure>
        ) : null}
      </Card>

      {detail.maturity ? (
        <Card title={t('investments.maturity.title')}>
          <MaturityBlock maturity={detail.maturity} />
          {holding.maturity?.reminders.length ? (
            <p className="mt-3 text-sm text-fg-muted">{t('investments.maturity.reminders')}</p>
          ) : null}
          {detail.schedule.length > 0 ? (
            <Disclosure summary={t('investments.schedule.title')} className="mt-4">
              <div className="overflow-x-auto">
                <ChartTable
                  caption={t('investments.schedule.title')}
                  columns={[
                    t('investments.column.number'),
                    t('investments.column.date'),
                    t('investments.column.kind'),
                    t('investments.column.balance'),
                  ]}
                  rows={detail.schedule.map((row) => ({
                    key: `${row.n}-${row.kind}`,
                    cells: [
                      String(row.n),
                      formatLocalDate(row.date, formatLocale),
                      t(`investments.schedule.kind.${row.kind}`),
                      <MoneyText key="b" money={row.balance} />,
                    ],
                  }))}
                />
              </div>
            </Disclosure>
          ) : null}
        </Card>
      ) : holding.maturity ? (
        <Card title={t('investments.maturity.title')}>
          <p>
            {t('investments.maturity.on', {
              date: formatLocalDate(holding.maturity.date, formatLocale),
            })}
          </p>
        </Card>
      ) : null}

      {detail.projection ? (
        <Card title={t('investments.projection.title')}>
          <p className="font-semibold text-fg">
            {t('investments.projection.label', { rate: detail.projection.rate_percent })}
          </p>
          <p className="mt-1">
            <MoneyText
              money={detail.projection.value}
              className="text-2xl font-bold tracking-tight"
            />{' '}
            {t('investments.projection.by', {
              date: formatLocalDate(detail.projection.to_date, formatLocale),
              years: detail.projection.years,
            })}
          </p>
          <Disclosure summary={t('investments.maturity.showCalculation')} className="mt-3">
            <div className="space-y-3 text-sm">
              <p className="font-mono text-fg" data-testid="projection-formula">
                {detail.projection.formula}
              </p>
              <Facts>
                <Fact label={t('investments.projection.from')}>
                  <MoneyText money={detail.projection.from} />
                </Fact>
                <Fact label={t('investments.field.projectionContribution')}>
                  <MoneyText money={detail.projection.contribution} />
                </Fact>
                <Fact label={t('investments.field.rate')}>
                  {t('investments.percent', { value: detail.projection.rate_percent })}
                </Fact>
                <Fact label={t('investments.projection.years')}>
                  {String(detail.projection.years)}
                </Fact>
                <Fact label={t('investments.maturity.exact')}>
                  <span className="tabular-nums" data-testid="projection-exact">
                    {detail.projection.exact.decimal}
                  </span>
                </Fact>
                <Fact label={t('investments.maturity.rounding')}>
                  <span className="tabular-nums">
                    {t('investments.maturity.roundingValue', {
                      exact: detail.projection.exact.decimal,
                      rounded: detail.projection.exact.rounded.amount,
                      difference: detail.projection.exact.rounding_difference,
                    })}
                  </span>
                </Fact>
              </Facts>
              {detail.projection.rows.length > 0 ? (
                <div className="overflow-x-auto">
                  <ChartTable
                    caption={t('investments.projection.rows')}
                    columns={[
                      t('investments.projection.year'),
                      t('investments.projection.opening'),
                      t('investments.projection.added'),
                      t('investments.projection.closing'),
                    ]}
                    rows={detail.projection.rows.map((row) => ({
                      key: String(row.year),
                      cells: [
                        String(row.year),
                        <MoneyText key="o" money={row.opening} />,
                        <MoneyText key="a" money={row.added} />,
                        <MoneyText key="c" money={row.closing} />,
                      ],
                    }))}
                  />
                </div>
              ) : null}
            </div>
          </Disclosure>
        </Card>
      ) : null}

      <Card title={t('investments.values.title')}>
        <ValuesChart detail={detail} />
        {detail.values.length > 0 ? (
          <div className="mt-4 overflow-x-auto">
            <ChartTable
              caption={t('investments.values.title')}
              columns={[
                t('investments.column.date'),
                t('investments.column.value'),
                t('investments.column.detail'),
                t('investments.column.actions'),
              ]}
              rows={detail.values.map((value) => ({
                key: value.id,
                cells: [
                  formatLocalDate(value.date, formatLocale),
                  <MoneyText
                    key="v"
                    money={value.value}
                    className={value.voided ? 'line-through' : undefined}
                  />,
                  value.voided
                    ? t('investments.voided')
                    : value.quantity && value.unit_price
                      ? t('investments.values.quantityPrice', {
                          quantity: value.quantity,
                          price: value.unit_price,
                          exact: value.exact?.decimal ?? '',
                        })
                      : '',
                  value.voided ? (
                    ''
                  ) : (
                    <Button
                      key="void"
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        act(() => investmentsApi.voidValue(holding.id, value.id));
                      }}
                    >
                      {t('investments.void')}
                    </Button>
                  ),
                ],
              }))}
            />
          </div>
        ) : null}
      </Card>

      <Card title={t('investments.flows.title')}>
        {detail.flows.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('investments.flows.none')}</p>
        ) : (
          <div className="overflow-x-auto">
            <ChartTable
              caption={t('investments.flows.title')}
              columns={[
                t('investments.column.date'),
                t('investments.column.kind'),
                t('investments.column.amount'),
                t('investments.column.detail'),
                t('investments.column.actions'),
              ]}
              rows={detail.flows.map((flow) => ({
                key: flow.id,
                cells: [
                  formatLocalDate(flow.date, formatLocale),
                  t(flowKindLabel[flow.kind]),
                  <MoneyText
                    key="a"
                    money={flow.signed}
                    emphasis="signed"
                    className={flow.voided ? 'line-through' : undefined}
                  />,
                  [
                    flow.voided ? t('investments.voided') : null,
                    flow.units ? t('investments.flows.units', { units: flow.units }) : null,
                    flow.transaction ? t('investments.flows.linked') : null,
                  ]
                    .filter(Boolean)
                    .join(' · '),
                  flow.voided ? (
                    ''
                  ) : (
                    <Button
                      key="void"
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        act(() => investmentsApi.voidFlow(holding.id, flow.id));
                      }}
                    >
                      {t('investments.void')}
                    </Button>
                  ),
                ],
              }))}
            />
          </div>
        )}
        <p className="mt-3 text-sm text-fg-muted">
          {t('investments.flows.totals')} <MoneyText money={detail.put_in} /> /{' '}
          <MoneyText money={detail.taken_out} />
        </p>
      </Card>

      <SipSuggestions detail={detail} />

      {detail.renewal_chain.length > 1 ? (
        <Card title={t('investments.chain.title')}>
          <ol className="list-decimal space-y-1 ps-5 text-sm">
            {detail.renewal_chain.map((link) => (
              <li key={link.id}>
                {link.current ? (
                  <span className="font-medium">{link.label}</span>
                ) : (
                  <Link
                    to={holdingPath(link.id)}
                    className="text-accent underline-offset-2 hover:underline"
                  >
                    {link.label}
                  </Link>
                )}{' '}
                · {formatLocalDate(link.started_on, formatLocale)}
                {link.maturity_date
                  ? ` → ${formatLocalDate(link.maturity_date, formatLocale)}`
                  : ''}{' '}
                · {t(statusLabel[link.status])}
              </li>
            ))}
          </ol>
        </Card>
      ) : null}
      {detail.notes ? (
        <Card title={t('investments.field.notes')}>
          <p className="whitespace-pre-wrap text-sm">{detail.notes}</p>
        </Card>
      ) : null}
      <p className="text-sm text-fg-muted">{t('investments.notAdvice')}</p>

      <FlowDialog holdingId={holding.id} open={flowOpen} onOpenChange={setFlowOpen} today={today} />
      <ValueDialog
        holdingId={holding.id}
        holdingType={holding.holding_type}
        open={valueOpen}
        onOpenChange={setValueOpen}
        today={today}
      />
      {editOpen ? <EditDialog detail={detail} open onOpenChange={setEditOpen} /> : null}
      {detail.actions.record_maturity ? (
        <MatureDialog
          detail={detail}
          open={matureOpen}
          onOpenChange={setMatureOpen}
          onDone={(next) => {
            if (next.holding.renewed_to_id) void navigate(holdingPath(next.holding.renewed_to_id));
          }}
        />
      ) : null}
    </div>
  );
}

/** One holding: value, gain, XIRR, maturity with its calculation, schedule, values chart, flows. */
export function HoldingPage() {
  const { t } = useI18n();
  const user = useCurrentUser();
  const { holdingId = '' } = useParams();
  const holding = useHolding(holdingId);
  useDocumentTitle(holding.data?.holding.label ?? t('investments.detail.title'));
  const today = todayIn(user.timezone);
  let body;
  if (holding.isPending) body = <LoadingState label={t('investments.loading')} />;
  else if (holding.isError) {
    body = isNotFound(holding.error) ? (
      <EmptyState
        titleAs="h2"
        icon="search"
        title={t('investments.notFound.title')}
        description={t('investments.notFound.body')}
      />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('investments.error')}
        error={holding.error}
        retrying={holding.isFetching}
        onRetry={() => {
          void holding.refetch();
        }}
      />
    );
  } else body = <HoldingBody detail={holding.data} today={today} />;
  return (
    <>
      <BackLink to={paths.investments} label={t('investments.backToPortfolio')} />
      <PageHeader
        title={holding.data?.holding.label ?? t('investments.detail.title')}
        description={
          holding.data ? t(holdingTypeLabel[holding.data.holding.holding_type]) : undefined
        }
      />
      {body}
    </>
  );
}
