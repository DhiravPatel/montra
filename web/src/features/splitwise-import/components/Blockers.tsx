import { Alert } from '@/shared/components/Alert';
import { useT } from '@/shared/i18n/I18nContext';
import { blockerLabel, isKnown } from '../labels';
import type { SplitwiseBatch } from '../types';

/** Why the import can't be confirmed yet, one reason per line. */
export function Blockers({ batch, id }: { batch: SplitwiseBatch; id?: string }) {
  const t = useT();
  if (batch.blockers.length === 0) return null;
  return (
    <div id={id}>
      <Alert tone="warning" title={t('splitwise.blocker.title')}>
        <ul className="list-disc space-y-1 ps-5">
          {batch.blockers.map((blocker) => (
            <li key={blocker}>
              {isKnown(blockerLabel, blocker)
                ? blocker === 'members_unmapped' && batch.unmapped.length > 0
                  ? t('splitwise.blocker.members_unmappedNamed', {
                      names: batch.unmapped.join(', '),
                    })
                  : blocker === 'rate_required'
                    ? t('splitwise.blocker.rate_requiredNamed', {
                        currencies: batch.rates
                          .filter((rate) => !rate.rate)
                          .map((rate) => rate.currency)
                          .join(', '),
                      })
                    : t(blockerLabel[blocker])
                : t('splitwise.blocker.other')}
            </li>
          ))}
        </ul>
      </Alert>
    </div>
  );
}
