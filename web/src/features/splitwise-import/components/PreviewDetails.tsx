import { Alert } from '@/shared/components/Alert';
import { Card } from '@/shared/components/Card';
import { Fact, Facts } from '@/shared/components/Facts';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { formatLocalDateRange } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { isKnown, skipReasonLabel } from '../labels';
import { personName } from '../people';
import type { GroupDetail, SplitwiseCurrencyCheck, SplitwisePreview } from '../types';
import { TableFrame, tdClass, tdEndClass, thClass, thEndClass } from './TableFrame';

interface PreviewProps {
  preview: SplitwisePreview;
  group: GroupDetail;
  myId: string;
}

/** Counts, date range and currencies of the rows to import. */
export function PreviewCounts({ preview }: { preview: SplitwisePreview }) {
  const { t, formatLocale } = useI18n();
  const range =
    preview.date_from && preview.date_to
      ? formatLocalDateRange(preview.date_from, preview.date_to, formatLocale)
      : t('splitwise.preview.noDates');
  return (
    <Facts>
      <Fact label={t('splitwise.preview.expenses')}>
        <span data-testid="count-expenses">{preview.expenses}</span>
      </Fact>
      <Fact label={t('splitwise.preview.netExpenses')}>
        <span className="block">{preview.net_expenses}</span>
        {preview.net_expenses > 0 ? (
          <span className="block text-sm text-fg-muted">{t('splitwise.preview.netHelp')}</span>
        ) : null}
      </Fact>
      <Fact label={t('splitwise.preview.payments')}>
        <span data-testid="count-payments">{preview.payments}</span>
      </Fact>
      {preview.already_imported > 0 ? (
        <Fact label={t('splitwise.preview.alreadyImported')}>{preview.already_imported}</Fact>
      ) : null}
      <Fact label={t('splitwise.preview.skipped')}>{preview.skipped_count}</Fact>
      <Fact label={t('splitwise.preview.dates')}>{range}</Fact>
      <Fact label={t('splitwise.preview.currencies')}>
        {preview.currencies.length > 0
          ? preview.currencies.join(', ')
          : t('splitwise.preview.none')}
      </Fact>
      <Fact label={t('splitwise.preview.groupCurrency')}>{preview.group_currency}</Fact>
    </Facts>
  );
}

function CheckTable({
  check,
  group,
  myId,
}: { check: SplitwiseCurrencyCheck } & Omit<PreviewProps, 'preview'>) {
  const { t } = useI18n();
  const caption = t('splitwise.check.caption', { currency: check.currency });
  return (
    <div className="space-y-3">
      <h3 className="flex flex-wrap items-center gap-2 text-base font-bold tracking-tight text-fg">
        {caption}
        {check.equal ? (
          <span className="inline-flex items-center gap-1 text-sm font-medium text-success">
            <Icon name="check-circle" className="size-4" />
            {t('splitwise.check.allMatch')}
          </span>
        ) : (
          <span className="inline-flex items-center gap-1 text-sm font-medium text-danger">
            <Icon name="alert-triangle" className="size-4" />
            {t('splitwise.check.someDiffer')}
          </span>
        )}
      </h3>
      {check.missing_total ? (
        <Alert tone="warning">
          {t('splitwise.check.missingTotal', { currency: check.currency })}
        </Alert>
      ) : null}
      <TableFrame label={caption}>
        <table className="w-full text-sm">
          <caption className="sr-only">{caption}</caption>
          <thead>
            <tr className="border-b border-line text-fg-muted">
              <th scope="col" className={thClass}>
                {t('splitwise.check.name')}
              </th>
              <th scope="col" className={thEndClass}>
                {t('splitwise.check.imported')}
              </th>
              <th scope="col" className={thEndClass}>
                {t('splitwise.check.fileTotal')}
              </th>
              <th scope="col" className={thEndClass}>
                {t('splitwise.check.difference')}
              </th>
              <th scope="col" className={thClass}>
                {t('splitwise.check.result')}
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-line">
            {check.members.map((member) => (
              <tr key={member.name}>
                <th scope="row" className={`${thClass} text-fg`}>
                  <span className="block">{member.name}</span>
                  {member.user_id ? (
                    <span className="block text-xs font-normal text-fg-muted">
                      {personName(group, member.user_id, myId, t)}
                    </span>
                  ) : null}
                </th>
                <td className={tdEndClass}>
                  <MoneyText money={member.imported} />
                </td>
                <td className={tdEndClass}>
                  <MoneyText money={member.file_total} />
                </td>
                <td className={tdEndClass}>
                  <MoneyText money={member.difference} signDisplay="exceptZero" />
                </td>
                <td className={tdClass}>
                  {member.equal ? (
                    <span className="inline-flex items-center gap-1 text-success">
                      <Icon name="check" className="size-4" />
                      {t('splitwise.check.match')}
                    </span>
                  ) : (
                    <span className="inline-flex items-center gap-1 font-medium text-danger">
                      <Icon name="x-circle" className="size-4" />
                      {t('splitwise.check.mismatch')}
                    </span>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </TableFrame>
    </div>
  );
}

/** Every member's rebuilt balance against the file's Total balance row, per currency. */
export function BalanceChecks({ preview, group, myId }: PreviewProps) {
  const { t } = useI18n();
  return (
    <Card title={t('splitwise.check.title')} description={t('splitwise.check.description')}>
      <div className="space-y-6">
        {preview.balanced ? (
          <Alert tone="success" title={t('splitwise.check.balancedTitle')}>
            {t('splitwise.check.balancedBody')}
          </Alert>
        ) : (
          <Alert tone="danger" title={t('splitwise.check.unbalancedTitle')}>
            {t('splitwise.check.unbalancedBody')}
          </Alert>
        )}
        {preview.checks.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('splitwise.check.empty')}</p>
        ) : (
          preview.checks.map((check) => (
            <CheckTable key={check.currency} check={check} group={group} myId={myId} />
          ))
        )}
      </div>
    </Card>
  );
}

/** Each member's change to their group balance once imported (in the group currency). */
export function GroupChange({ preview, group, myId }: PreviewProps) {
  const { t } = useI18n();
  const caption = t('splitwise.change.caption', { currency: preview.group_currency });
  return (
    <Card title={t('splitwise.change.title')} description={t('splitwise.change.description')}>
      {preview.group_change.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('splitwise.change.empty')}</p>
      ) : (
        <TableFrame label={caption}>
          <table className="w-full text-sm">
            <caption className="sr-only">{caption}</caption>
            <thead>
              <tr className="border-b border-line text-fg-muted">
                <th scope="col" className={thClass}>
                  {t('splitwise.change.member')}
                </th>
                <th scope="col" className={thEndClass}>
                  {t('splitwise.change.change')}
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {preview.group_change.map((line) => (
                <tr key={line.name}>
                  <th scope="row" className={`${thClass} text-fg`}>
                    <span className="block">{personName(group, line.user_id, myId, t)}</span>
                    <span className="block text-xs font-normal text-fg-muted">
                      {t('splitwise.change.asNamed', { name: line.name })}
                    </span>
                  </th>
                  <td className={tdEndClass}>
                    <MoneyText money={line.change} emphasis="signed" />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </TableFrame>
      )}
    </Card>
  );
}

/** Rows that will not be imported, with the reason for each. */
export function SkippedRows({ preview }: { preview: SplitwisePreview }) {
  const { t } = useI18n();
  if (preview.skipped_count === 0) return null;
  const caption = t('splitwise.skipped.caption');
  return (
    <Card
      title={t('splitwise.skipped.title', { count: preview.skipped_count })}
      description={t('splitwise.skipped.description')}
    >
      <div className="space-y-3">
        <TableFrame label={caption}>
          <table className="w-full text-sm">
            <caption className="sr-only">{caption}</caption>
            <thead>
              <tr className="border-b border-line text-fg-muted">
                <th scope="col" className={thClass}>
                  {t('splitwise.skipped.line')}
                </th>
                <th scope="col" className={thClass}>
                  {t('splitwise.skipped.row')}
                </th>
                <th scope="col" className={thClass}>
                  {t('splitwise.skipped.reason')}
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {preview.skipped.map((row) => (
                <tr key={row.line}>
                  <th scope="row" className={`${thClass} tabular-nums text-fg`}>
                    {row.line}
                  </th>
                  <td className={`${tdClass} break-words`}>
                    {row.description || t('splitwise.skipped.noDescription')}
                  </td>
                  <td className={tdClass}>
                    {isKnown(skipReasonLabel, row.reason)
                      ? t(skipReasonLabel[row.reason])
                      : t('splitwise.skip.other')}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </TableFrame>
        {preview.skipped_count > preview.skipped.length ? (
          <p className="text-sm text-fg-muted">
            {t('splitwise.skipped.more', {
              shown: preview.skipped.length,
              count: preview.skipped_count,
            })}
          </p>
        ) : null}
      </div>
    </Card>
  );
}
