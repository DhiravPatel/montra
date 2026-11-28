import { useMutation } from '@tanstack/react-query';
import { useState } from 'react';
import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { ownedItemPath, paths } from '@/shared/config/paths';
import { formatFileSize } from '@/shared/files/uploadChecks';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatDateTime, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { ownedApi, useInventory } from '../api';
import { downloadFromLink } from '../files';
import { Estimated } from '../components/Estimated';
import { ThingsNav } from '../components/ThingsNav';
import { ownedErrorMessage } from '../errors';
import { groupByLabel, statusLook, valuationLabel } from '../labels';
import type {
  InventoryExport,
  InventoryExportInput,
  InventoryGroupBy,
  InventoryTotal,
  InventoryValuation,
} from '../types';

const GROUP_BYS = ['room', 'category'] as const satisfies readonly InventoryGroupBy[];
const VALUATIONS = ['value', 'purchase'] as const satisfies readonly InventoryValuation[];

/** Per-currency totals (never added together), each labelled "estimated" when it is. */
function Totals({
  totals,
  label,
  hero = false,
}: {
  totals: readonly InventoryTotal[];
  label: string;
  /** The page's headline figure: one hero tile per currency. */
  hero?: boolean;
}) {
  const { t } = useI18n();
  if (totals.length === 0)
    return <p className="text-sm text-fg-muted">{t('thingsIOwn.inventory.noTotals')}</p>;
  if (hero) {
    return (
      <ul className={cx('grid gap-4', totals.length > 1 && 'lg:grid-cols-2')} aria-label={label}>
        {totals.map((total) => (
          <li
            key={total.value.currency}
            className="hero-surface flex flex-wrap items-center gap-x-4 gap-y-3 rounded-2xl p-5 sm:p-7"
          >
            <MoneyText
              money={total.value}
              className="text-4xl font-extrabold tracking-tight text-fg sm:text-5xl"
            />
            {total.estimated ? <Estimated onHero /> : null}
          </li>
        ))}
      </ul>
    );
  }
  return (
    <ul className="mt-1 space-y-1" aria-label={label}>
      {totals.map((total) => (
        <li key={total.value.currency} className="flex flex-wrap items-center gap-2">
          <MoneyText money={total.value} className="text-2xl font-bold tracking-tight text-fg" />
          {total.estimated ? <Estimated /> : null}
        </li>
      ))}
    </ul>
  );
}

function ExportCard({
  groupBy,
  valuation,
}: {
  groupBy: InventoryGroupBy;
  valuation: InventoryValuation;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const idempotency = useIdempotencyKey();
  const [format, setFormat] = useState<InventoryExportInput['format']>('pdf');
  const [photos, setPhotos] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [ready, setReady] = useState<InventoryExport | null>(null);
  const [downloading, setDownloading] = useState(false);
  const create = useMutation({
    mutationFn: (body: InventoryExportInput) => ownedApi.exportInventory(body, idempotency.key),
    onSuccess: () => {
      idempotency.renew();
    },
  });
  const expires = ready ? parseTimestamp(ready.expires_at) : null;

  const download = async (file: InventoryExport) => {
    if (downloading) return;
    setDownloading(true);
    setError(null);
    try {
      const access = await ownedApi.exportAccess(file.file_id);
      downloadFromLink(access.url, access.filename || `inventory.${file.format}`);
    } catch (failure) {
      setError(ownedErrorMessage(failure, t));
    } finally {
      setDownloading(false);
    }
  };

  return (
    <Card
      title={t('thingsIOwn.inventory.exportTitle')}
      description={t('thingsIOwn.inventory.exportHelp')}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (create.isPending) return;
          setError(null);
          setReady(null);
          create.mutate(
            {
              format,
              group_by: groupBy,
              valuation,
              ...(format === 'pdf' && photos ? { photos: true } : {}),
            },
            {
              onSuccess: (file) => {
                setReady(file);
              },
              onError: (failure) => {
                setError(ownedErrorMessage(failure, t));
              },
            },
          );
        }}
      >
        <FormAlert message={error} />
        <RadioGroup
          legend={t('thingsIOwn.inventory.format')}
          value={format}
          onChange={setFormat}
          options={[
            { value: 'pdf', label: t('thingsIOwn.inventory.pdf') },
            { value: 'csv', label: t('thingsIOwn.inventory.csv') },
          ]}
        />
        {format === 'pdf' ? (
          <Checkbox
            label={t('thingsIOwn.inventory.photos')}
            description={t('thingsIOwn.inventory.photosHelp')}
            checked={photos}
            onChange={(event) => {
              setPhotos(event.target.checked);
            }}
          />
        ) : null}
        <Button type="submit" loading={create.isPending}>
          <Icon name="file-text" className="size-4" />
          {t('thingsIOwn.inventory.export')}
        </Button>
      </form>
      {ready ? (
        <section
          aria-labelledby="inventory-export-ready"
          className="mt-5 space-y-2 rounded-lg bg-surface-muted p-4"
        >
          <h3 id="inventory-export-ready" className="font-semibold text-fg">
            {t('thingsIOwn.inventory.ready')}
          </h3>
          <p className="text-sm text-fg-muted">
            {ready.format === 'pdf' ? t('thingsIOwn.inventory.pdf') : t('thingsIOwn.inventory.csv')}
            {' · '}
            {formatFileSize(ready.size_bytes, formatLocale)}
            {expires
              ? ` · ${t('thingsIOwn.pack.until', { date: formatDateTime(expires, formatLocale, user.timezone) })}`
              : ''}
          </p>
          <Button
            size="sm"
            loading={downloading}
            onClick={() => {
              void download(ready);
            }}
          >
            <Icon name="download" className="size-4" />
            {t('thingsIOwn.inventory.download')}
          </Button>
        </section>
      ) : null}
      <p className="mt-4 text-sm text-fg-muted">{t('thingsIOwn.pack.private')}</p>
    </Card>
  );
}

/**
 * Home inventory (spec §5.4 G): items still yours by room or category, with
 * per-currency totals by current value (depreciation shown as estimated) or
 * purchase price, exportable as PDF or CSV for insurance.
 */
export function InventoryPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('thingsIOwn.inventory.title'));
  const [groupBy, setGroupBy] = useState<InventoryGroupBy>('room');
  const [valuation, setValuation] = useState<InventoryValuation>('value');
  const inventory = useInventory(groupBy, valuation);

  let content;
  if (inventory.isPending) {
    content = <LoadingState label={t('thingsIOwn.inventory.loading')} />;
  } else if (inventory.isError) {
    content = hasErrorCode(inventory.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('thingsIOwn.inventory.error')}
        error={inventory.error}
        retrying={inventory.isFetching}
        onRetry={() => {
          void inventory.refetch();
        }}
      />
    );
  } else if (inventory.data.count === 0) {
    content = (
      <EmptyState
        titleAs="h2"
        icon="package"
        title={t('thingsIOwn.inventory.empty')}
        description={t('thingsIOwn.inventory.emptyBody')}
        action={
          <ButtonLink to={paths.thingsIOwnNew}>
            <Icon name="plus" className="size-4" />
            {t('thingsIOwn.add')}
          </ButtonLink>
        }
      />
    );
  } else {
    const data = inventory.data;
    content = (
      <div className="space-y-6" aria-busy={inventory.isFetching}>
        <Card title={t('thingsIOwn.inventory.totalTitle')}>
          <p className="mb-4 text-sm text-fg-muted">
            {t('thingsIOwn.inventory.count', { count: data.count })} ·{' '}
            {t(valuationLabel[data.valuation])}
          </p>
          <Totals totals={data.totals} label={t('thingsIOwn.inventory.totalTitle')} hero />
        </Card>
        {data.groups.map((group) => {
          const label =
            group.label ??
            (data.group_by === 'room'
              ? t('thingsIOwn.inventory.noRoom')
              : t('thingsIOwn.inventory.noCategory'));
          return (
            <Card key={group.key || 'none'} title={label}>
              <div className="space-y-4">
                <div>
                  <p className="text-sm text-fg-muted">
                    {t('thingsIOwn.inventory.count', { count: group.count })}
                  </p>
                  <Totals
                    totals={group.totals}
                    label={t('thingsIOwn.inventory.groupTotal', { group: label })}
                  />
                </div>
                <div className="overflow-x-auto">
                  <table className="w-full min-w-[28rem] text-sm">
                    <caption className="sr-only">{label}</caption>
                    <thead>
                      <tr className="border-b border-line text-fg-muted">
                        <th scope="col" className="py-2.5 pe-3 text-start font-semibold">
                          {t('thingsIOwn.inventory.item')}
                        </th>
                        <th scope="col" className="py-2.5 pe-3 text-start font-semibold">
                          {t('thingsIOwn.inventory.serial')}
                        </th>
                        <th scope="col" className="py-2.5 pe-3 text-start font-semibold">
                          {t('thingsIOwn.inventory.bought')}
                        </th>
                        <th scope="col" className="py-2.5 text-end font-semibold">
                          {t('thingsIOwn.inventory.value')}
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {group.items.map((item) => (
                        <tr key={item.id} className="border-b border-line last:border-b-0">
                          <th scope="row" className="py-3 pe-3 text-start font-normal">
                            <Link
                              to={ownedItemPath(item.id)}
                              className="font-semibold text-fg underline-offset-4 hover:underline"
                            >
                              {item.name}
                            </Link>
                            <span className="block text-fg-muted">
                              {[
                                item.model,
                                item.status !== 'owned' ? t(statusLook[item.status].label) : null,
                              ]
                                .filter(Boolean)
                                .join(' · ')}
                            </span>
                          </th>
                          <td className="py-3 pe-3 break-all text-fg-muted">
                            {item.serial_number ?? '—'}
                          </td>
                          <td className="py-3 pe-3 whitespace-nowrap text-fg-muted">
                            {formatLocalDate(item.purchased_on, formatLocale)}
                          </td>
                          <td className="py-3 text-end">
                            <span className="inline-flex flex-wrap items-center justify-end gap-2">
                              <MoneyText money={item.value.amount} />
                              {item.value.estimated ? <Estimated /> : null}
                            </span>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            </Card>
          );
        })}
      </div>
    );
  }

  return (
    <>
      <PageHeader
        title={t('thingsIOwn.inventory.title')}
        description={t('thingsIOwn.inventory.description')}
      />
      <ThingsNav />
      <div className="mb-6 flex flex-wrap gap-6">
        <RadioGroup
          legend={t('thingsIOwn.inventory.groupByLegend')}
          value={groupBy}
          onChange={setGroupBy}
          options={GROUP_BYS.map((value) => ({ value, label: t(groupByLabel[value]) }))}
        />
        <RadioGroup
          legend={t('thingsIOwn.inventory.valuationLegend')}
          value={valuation}
          onChange={setValuation}
          help={t('thingsIOwn.inventory.valuationHelp')}
          options={VALUATIONS.map((value) => ({ value, label: t(valuationLabel[value]) }))}
        />
      </div>
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="lg:col-span-2">{content}</div>
        <div>
          <ExportCard groupBy={groupBy} valuation={valuation} />
        </div>
      </div>
    </>
  );
}
