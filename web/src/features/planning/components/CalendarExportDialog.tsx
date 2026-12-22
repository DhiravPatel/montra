import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { describeError } from '@/shared/i18n/describeError';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { useToast } from '@/shared/components/toast/ToastContext';
import { financeKeys } from '@/shared/finance/keys';
import { todayInTimeZone } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { downloadTextFile } from '@/shared/utils/clipboard';
import { planningApi } from '../api';
import { EXPORT_RANGES, type ExportRange, calendarEvents, exportWindows } from '../calendarExport';
import { buildIcs } from '../ics';

/**
 * Download what is coming up as an .ics file for a phone or desktop
 * calendar. Built on this device from GET /calendar; nothing new is stored
 * or shared. Amounts are left out unless asked for.
 */
export function CalendarExportDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const user = useCurrentUser();
  const toast = useToast();
  const queryClient = useQueryClient();
  const formatMoney = useFormatMoney();
  const [range, setRange] = useState<ExportRange>('90');
  const [includeAmounts, setIncludeAmounts] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const download = async () => {
    setPending(true);
    setError(null);
    try {
      const today = todayInTimeZone(user.timezone);
      const pages = await Promise.all(
        exportWindows(today, Number(range)).map(({ from, to }) =>
          queryClient.query({
            queryKey: financeKeys.calendar(from, to),
            queryFn: ({ signal }) => planningApi.calendar(from, to, signal),
          }),
        ),
      );
      const events = calendarEvents(pages.flat(), {
        t,
        includeAmounts,
        // Asked for explicitly, so shown even while amounts are hidden on screen.
        formatAmount: (amount) => formatMoney(amount, { reveal: true }),
      });
      if (events.length === 0) {
        setError(t('calendar.export.nothing'));
        return;
      }
      downloadTextFile(
        `montra-calendar-${today}.ics`,
        buildIcs(events, { calendarName: t('calendar.export.calendarName') }),
        'text/calendar;charset=utf-8',
      );
      toast.show({
        tone: 'success',
        title: t('calendar.export.done', { count: events.length }),
      });
      onOpenChange(false);
    } catch (failure) {
      setError(describeError(failure, t));
    } finally {
      setPending(false);
    }
  };

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('calendar.export.title')}
      description={t('calendar.export.body')}
      busy={pending}
    >
      <div className="space-y-5">
        <RadioGroup
          legend={t('calendar.export.range')}
          value={range}
          onChange={setRange}
          options={EXPORT_RANGES.map((value) => ({
            value,
            label: t(`calendar.export.range.${value}`),
          }))}
        />
        <Checkbox
          label={t('calendar.export.amounts')}
          description={t('calendar.export.amountsHelp')}
          checked={includeAmounts}
          onChange={(event) => {
            setIncludeAmounts(event.target.checked);
          }}
        />
        {error ? (
          <Alert tone="danger" live="assertive">
            {error}
          </Alert>
        ) : null}
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <Button
            variant="secondary"
            disabled={pending}
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('common.cancel')}
          </Button>
          <Button
            loading={pending}
            onClick={() => {
              void download();
            }}
          >
            {t('calendar.export.download')}
          </Button>
        </div>
      </div>
    </Dialog>
  );
}
