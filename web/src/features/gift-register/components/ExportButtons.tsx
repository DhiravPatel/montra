import { useMutation } from '@tanstack/react-query';
import { Button } from '@/shared/components/Button';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useT } from '@/shared/i18n/I18nContext';
import { giftApi } from '../api';
import { todayLocal } from '../amount';
import { giftErrorMessage } from '../errors';

/** Saves a blob under a neutral name (no family or event names in download lists). */
function saveFile(name: string, blob: Blob) {
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = name;
  link.rel = 'noopener';
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => {
    URL.revokeObjectURL(url);
  }, 0);
}

/** CSV or PDF of the register, or of one event. */
export function ExportButtons({ register, eventId = '' }: { register: string; eventId?: string }) {
  const t = useT();
  const download = useMutation({
    mutationFn: (format: 'csv' | 'pdf') => giftApi.export(register, eventId, format),
    onSuccess: (blob, format) => {
      const base = eventId ? 'gift-event' : 'gift-register';
      saveFile(`${base}-${todayLocal()}.${format}`, blob);
    },
  });
  return (
    <div className="space-y-2">
      <FormAlert message={download.isError ? giftErrorMessage(download.error, t) : null} />
      <div className="flex flex-wrap gap-2">
        <Button
          variant="secondary"
          size="sm"
          loading={download.isPending && download.variables === 'csv'}
          disabled={download.isPending}
          onClick={() => {
            download.mutate('csv');
          }}
        >
          {eventId ? t('gifts.export.eventCsv') : t('gifts.export.csv')}
        </Button>
        <Button
          variant="secondary"
          size="sm"
          loading={download.isPending && download.variables === 'pdf'}
          disabled={download.isPending}
          onClick={() => {
            download.mutate('pdf');
          }}
        >
          {eventId ? t('gifts.export.eventPdf') : t('gifts.export.pdf')}
        </Button>
      </div>
    </div>
  );
}
