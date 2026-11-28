import { Alert } from '@/shared/components/Alert';
import { useT } from '@/shared/i18n/I18nContext';

/** Montra makes no legal claim (spec §8.2): shown on every Money Map screen. */
export function Disclaimer() {
  const t = useT();
  return (
    <Alert tone="info" title={t('moneyMap.disclaimerTitle')} className="mb-6">
      {t('moneyMap.disclaimer')}
    </Alert>
  );
}
