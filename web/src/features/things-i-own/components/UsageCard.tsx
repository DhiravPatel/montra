import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { TextField } from '@/shared/components/TextField';
import { TextLink } from '@/shared/components/TextLink';
import { ownedItemEditPath, priceBookVehiclePath } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate, isLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { ownedApi } from '../api';
import { usageMethodLabel, usageUnitLabel } from '../labels';
import type { OwnedItemDetail, OwnedUsageEntry, OwnedUsageMethod, OwnedUsageUnit } from '../types';
import { useItemAction } from './useItemAction';

const LIST_LIMIT = 10;

/** "Used it" check-ins, or odometer / hours readings, for cost per use (spec §5.4 C–D). */
export function UsageCard({
  item,
  method,
  unit,
  editable,
}: {
  item: OwnedItemDetail;
  method: OwnedUsageMethod | undefined;
  unit: OwnedUsageUnit | undefined;
  editable: boolean;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const today = todayInTimeZone(user.timezone);
  const checkInKey = useIdempotencyKey();
  const readingKey = useIdempotencyKey();
  const [reading, setReading] = useState('');
  const [readingOn, setReadingOn] = useState(today);
  const [readingError, setReadingError] = useState<string | undefined>();
  const [removing, setRemoving] = useState<OwnedUsageEntry | null>(null);
  const checkIn = useItemAction(
    item.id,
    () => ownedApi.checkIn(item.id, { recorded_on: today }, checkInKey.key),
    'thingsIOwn.usage.checkedIn',
    () => {
      checkInKey.renew();
    },
  );
  const addReading = useItemAction(
    item.id,
    (input: { reading: number; on: string }) =>
      ownedApi.addReading(
        item.id,
        { reading: input.reading, recorded_on: input.on },
        readingKey.key,
      ),
    'thingsIOwn.usage.readingAdded',
    () => {
      readingKey.renew();
      setReading('');
    },
  );
  const remove = useItemAction(
    item.id,
    (entry: OwnedUsageEntry) => ownedApi.removeUsage(item.id, entry.id, item.version),
    'thingsIOwn.usage.removed',
    () => {
      setRemoving(null);
    },
  );
  const unitText = unit ? t(usageUnitLabel[unit]) : '';
  const entries = item.usage.slice(0, LIST_LIMIT);
  const entryText = (entry: OwnedUsageEntry) =>
    entry.kind === 'check_in'
      ? t('thingsIOwn.usage.checkIn')
      : t('thingsIOwn.usage.readingValue', { reading: entry.reading ?? 0, unit: unitText });

  return (
    <Card
      title={t('thingsIOwn.usage.title')}
      description={
        method
          ? t('thingsIOwn.costPerUse.method', { method: t(usageMethodLabel[method]) })
          : undefined
      }
    >
      <div className="space-y-4">
        {!method ? (
          <p className="text-sm text-fg-muted">
            {t('thingsIOwn.usage.none')}{' '}
            {editable ? (
              <TextLink to={ownedItemEditPath(item.id)}>
                {t('thingsIOwn.costPerUse.setUp')}
              </TextLink>
            ) : null}
          </p>
        ) : null}
        {method === 'estimated' ? (
          <p className="text-sm text-fg-muted">{t('thingsIOwn.usage.estimatedNote')}</p>
        ) : null}
        {unit === 'km' ? (
          // A vehicle: its fill-ups in My Price Book give mileage and add odometer readings here.
          <p className="text-sm">
            <TextLink to={priceBookVehiclePath(item.id)}>
              {t('thingsIOwn.usage.fuelAndMileage')}
            </TextLink>
            <span className="block text-fg-muted">{t('thingsIOwn.usage.fuelAndMileageHelp')}</span>
          </p>
        ) : null}
        {method === 'check_ins' ? (
          <div className="space-y-2">
            <FormAlert message={checkIn.error} />
            <p className="text-fg">{t('thingsIOwn.usage.checkIns', { count: item.check_ins })}</p>
            {editable ? (
              <Button
                loading={checkIn.pending}
                onClick={() => {
                  checkIn.run(undefined);
                }}
              >
                <Icon name="check" className="size-4" />
                {t('thingsIOwn.usage.usedIt')}
              </Button>
            ) : null}
          </div>
        ) : null}
        {method === 'readings' ? (
          <div className="space-y-3">
            {item.latest_reading !== undefined ? (
              <p className="text-fg">
                {t('thingsIOwn.usage.latest', { reading: item.latest_reading, unit: unitText })}
              </p>
            ) : (
              <p className="text-sm text-fg-muted">{t('thingsIOwn.usage.noReadings')}</p>
            )}
            {editable ? (
              <form
                noValidate
                className="space-y-3"
                onSubmit={(event) => {
                  event.preventDefault();
                  const value = reading.trim();
                  if (!/^\d+$/.test(value)) {
                    setReadingError(t('thingsIOwn.usage.readingInvalid'));
                    return;
                  }
                  if (!isLocalDate(readingOn) || readingOn > today) {
                    setReadingError(t('validation.dateInvalid'));
                    return;
                  }
                  setReadingError(undefined);
                  addReading.run({ reading: Number(value), on: readingOn });
                }}
              >
                <FormAlert message={addReading.error} />
                <div className="grid gap-3 sm:grid-cols-2">
                  <TextField
                    label={t('thingsIOwn.usage.reading', { unit: unitText })}
                    inputMode="numeric"
                    value={reading}
                    error={readingError}
                    onChange={(event) => {
                      setReading(event.target.value);
                    }}
                  />
                  <TextField
                    label={t('thingsIOwn.usage.readingOn')}
                    type="date"
                    max={today}
                    value={readingOn}
                    onChange={(event) => {
                      setReadingOn(event.target.value);
                    }}
                  />
                </div>
                <Button type="submit" variant="secondary" loading={addReading.pending}>
                  {t('thingsIOwn.usage.addReading')}
                </Button>
              </form>
            ) : null}
          </div>
        ) : null}
        {entries.length > 0 ? (
          <div className="space-y-2">
            <h3 className="text-sm font-semibold text-fg">{t('thingsIOwn.usage.recent')}</h3>
            <ul className="space-y-2">
              {entries.map((entry) => (
                <li key={entry.id} className="flex flex-wrap items-center gap-2 text-sm">
                  <span className="text-fg">{entryText(entry)}</span>
                  <span className="text-fg-muted">
                    {formatLocalDate(entry.recorded_on, formatLocale)}
                    {entry.source === 'price_book'
                      ? ` · ${t('thingsIOwn.usage.fromPriceBook')}`
                      : ''}
                  </span>
                  {editable && entry.source === 'manual' ? (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        remove.reset();
                        setRemoving(entry);
                      }}
                    >
                      <Icon name="trash" className="size-4" />
                      <span className="sr-only">
                        {t('thingsIOwn.usage.remove', {
                          what: entryText(entry),
                          date: formatLocalDate(entry.recorded_on, formatLocale),
                        })}
                      </span>
                    </Button>
                  ) : null}
                </li>
              ))}
            </ul>
          </div>
        ) : null}
      </div>
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title={t('thingsIOwn.usage.removeTitle')}
        description={t('thingsIOwn.usage.removeBody')}
        confirmLabel={t('thingsIOwn.usage.removeConfirm')}
        pending={remove.pending}
        error={remove.error}
        onConfirm={() => {
          if (removing) remove.run(removing);
        }}
      />
    </Card>
  );
}
