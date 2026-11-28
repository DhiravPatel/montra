import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextField } from '@/shared/components/TextField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate, isLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { ownedApi } from '../api';
import { usageUnitLabel } from '../labels';
import type { OwnedItemDetail, OwnedSchedule, OwnedScheduleWrite, OwnedUsageUnit } from '../types';
import { DialogButtons } from './DialogButtons';
import { useItemAction } from './useItemAction';

type Errors = Partial<Record<'label' | 'months' | 'usage' | 'lastService' | 'every', string>>;

function whole(value: string): number | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  return /^\d+$/.test(trimmed) ? Number(trimmed) : Number.NaN;
}

function ScheduleDialog({
  item,
  unit,
  schedule,
  onClose,
}: {
  item: OwnedItemDetail;
  unit: OwnedUsageUnit | undefined;
  schedule: OwnedSchedule | null;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const [label, setLabel] = useState(schedule?.label ?? '');
  const [months, setMonths] = useState(schedule?.every_months ? String(schedule.every_months) : '');
  const [usage, setUsage] = useState(schedule?.every_usage ? String(schedule.every_usage) : '');
  const [lastService, setLastService] = useState(schedule?.last_service_on ?? '');
  const [errors, setErrors] = useState<Errors>({});
  const action = useItemAction(
    item.id,
    (body: OwnedScheduleWrite) =>
      schedule
        ? ownedApi.updateSchedule(item.id, schedule.id, body)
        : ownedApi.addSchedule(item.id, body),
    schedule ? 'thingsIOwn.schedule.saved' : 'thingsIOwn.schedule.added',
    onClose,
  );

  const submit = () => {
    const next: Errors = {};
    if (!label.trim()) next.label = t('thingsIOwn.schedule.labelRequired');
    const everyMonths = whole(months);
    const everyUsage = whole(usage);
    if (
      everyMonths !== null &&
      (Number.isNaN(everyMonths) || everyMonths < 1 || everyMonths > 120)
    ) {
      next.months = t('thingsIOwn.schedule.monthsRange');
    }
    if (
      everyUsage !== null &&
      (Number.isNaN(everyUsage) || everyUsage < 1 || everyUsage > 10_000_000)
    ) {
      next.usage = t('thingsIOwn.schedule.usageRange');
    }
    if (everyMonths === null && everyUsage === null)
      next.every = t('thingsIOwn.schedule.everyRequired');
    if (lastService && !isLocalDate(lastService)) next.lastService = t('validation.dateInvalid');
    setErrors(next);
    if (Object.values(next).some(Boolean)) return;
    action.run({
      version: item.version,
      label: label.trim(),
      ...(everyMonths ? { every_months: everyMonths } : {}),
      ...(everyUsage ? { every_usage: everyUsage } : {}),
      ...(lastService ? { last_service_on: lastService } : {}),
    });
  };

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      busy={action.pending}
      title={schedule ? t('thingsIOwn.schedule.editTitle') : t('thingsIOwn.schedule.addTitle')}
      description={t('thingsIOwn.schedule.dialogHelp')}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <FormAlert message={action.error ?? errors.every ?? null} />
        <TextField
          label={t('thingsIOwn.schedule.label')}
          maxLength={80}
          autoComplete="off"
          help={t('thingsIOwn.schedule.labelHelp')}
          value={label}
          error={errors.label}
          onChange={(event) => {
            setLabel(event.target.value);
          }}
        />
        <TextField
          label={t('thingsIOwn.schedule.everyMonths')}
          optional
          inputMode="numeric"
          value={months}
          error={errors.months}
          onChange={(event) => {
            setMonths(event.target.value);
          }}
        />
        {unit ? (
          <TextField
            label={t('thingsIOwn.schedule.everyUsage', { unit: t(usageUnitLabel[unit]) })}
            optional
            inputMode="numeric"
            help={t('thingsIOwn.schedule.whicheverFirst')}
            value={usage}
            error={errors.usage}
            onChange={(event) => {
              setUsage(event.target.value);
            }}
          />
        ) : (
          <p className="text-sm text-fg-muted">{t('thingsIOwn.schedule.usageNeedsUnit')}</p>
        )}
        <TextField
          label={t('thingsIOwn.schedule.lastService')}
          type="date"
          optional
          help={t('thingsIOwn.schedule.lastServiceHelp')}
          value={lastService}
          error={errors.lastService}
          onChange={(event) => {
            setLastService(event.target.value);
          }}
        />
        <DialogButtons pending={action.pending} onCancel={onClose} submitLabel={t('common.save')} />
      </form>
    </Dialog>
  );
}

/** Service schedules: by time, by usage, or both (whichever comes first). */
export function SchedulesCard({
  item,
  unit,
  editable,
}: {
  item: OwnedItemDetail;
  unit: OwnedUsageUnit | undefined;
  editable: boolean;
}) {
  const { t, formatLocale } = useI18n();
  const [editing, setEditing] = useState<OwnedSchedule | 'new' | null>(null);
  const [removing, setRemoving] = useState<OwnedSchedule | null>(null);
  const remove = useItemAction(
    item.id,
    (schedule: OwnedSchedule) => ownedApi.removeSchedule(item.id, schedule.id, item.version),
    'thingsIOwn.schedule.removed',
    () => {
      setRemoving(null);
    },
  );
  const unitText = unit ? t(usageUnitLabel[unit]) : '';
  return (
    <Card
      title={t('thingsIOwn.schedule.title')}
      actions={
        editable ? (
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setEditing('new');
            }}
          >
            <Icon name="plus" className="size-4" />
            {t('thingsIOwn.schedule.add')}
          </Button>
        ) : undefined
      }
    >
      {item.schedules.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('thingsIOwn.schedule.empty')}</p>
      ) : (
        <ul className="space-y-4">
          {item.schedules.map((schedule) => {
            const rules = [
              schedule.every_months
                ? t('thingsIOwn.schedule.everyMonthsText', { count: schedule.every_months })
                : null,
              schedule.every_usage
                ? t('thingsIOwn.schedule.everyUsageText', {
                    count: schedule.every_usage,
                    unit: unitText,
                  })
                : null,
            ].filter(Boolean);
            return (
              <li key={schedule.id} className="space-y-1 border-b border-line pb-4 last:border-b-0">
                <div className="flex flex-wrap items-center gap-2">
                  <p className="font-semibold text-fg">{schedule.label}</p>
                  {schedule.due ? (
                    <StatusBadge tone="warning" icon="wrench">
                      {t('thingsIOwn.badge.service_due')}
                    </StatusBadge>
                  ) : null}
                </div>
                <p className="text-sm text-fg-muted">{rules.join(t('thingsIOwn.schedule.or'))}</p>
                <p className="text-sm text-fg-muted">
                  {t('thingsIOwn.schedule.lastServiceText', {
                    date: formatLocalDate(schedule.last_service_on, formatLocale),
                  })}
                  {schedule.next_due_on
                    ? ` · ${t('thingsIOwn.schedule.nextOn', { date: formatLocalDate(schedule.next_due_on, formatLocale) })}`
                    : ''}
                  {schedule.next_due_reading !== undefined
                    ? ` · ${t('thingsIOwn.schedule.nextAt', { reading: schedule.next_due_reading, unit: unitText })}`
                    : ''}
                </p>
                {editable ? (
                  <div className="flex flex-wrap gap-2 pt-1">
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        setEditing(schedule);
                      }}
                    >
                      <Icon name="pencil" className="size-4" />
                      {t('thingsIOwn.schedule.edit', { label: schedule.label })}
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        remove.reset();
                        setRemoving(schedule);
                      }}
                    >
                      <Icon name="trash" className="size-4" />
                      {t('thingsIOwn.schedule.remove', { label: schedule.label })}
                    </Button>
                  </div>
                ) : null}
              </li>
            );
          })}
        </ul>
      )}
      {editing ? (
        <ScheduleDialog
          key={editing === 'new' ? 'new' : editing.id}
          item={item}
          unit={unit}
          schedule={editing === 'new' ? null : editing}
          onClose={() => {
            setEditing(null);
          }}
        />
      ) : null}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title={t('thingsIOwn.schedule.removeTitle')}
        description={t('thingsIOwn.schedule.removeBody')}
        confirmLabel={t('thingsIOwn.schedule.removeConfirm')}
        pending={remove.pending}
        error={remove.error}
        onConfirm={() => {
          if (removing) remove.run(removing);
        }}
      />
    </Card>
  );
}
