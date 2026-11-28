import type { Translate } from '@/shared/i18n/types';
import { actLabel, disclaimerLabel } from './labels';
import type { TaxLimitsInfo } from './types';

/** "FY 2026-27". */
export function fyText(limits: Pick<TaxLimitsInfo, 'fy'>, t: Translate): string {
  return t('taxSaver.fy', { fy: limits.fy });
}

/** The Act the limits are recorded under, in the interface language (the API's label otherwise). */
export function actText(limits: Pick<TaxLimitsInfo, 'act' | 'act_label'>, t: Translate): string {
  return Object.hasOwn(actLabel, limits.act) ? t(actLabel[limits.act]) : limits.act_label;
}

/** The disclaimer in the interface language, by its code (the API's English text otherwise). */
export function disclaimerText(
  limits: Pick<TaxLimitsInfo, 'disclaimer_code' | 'disclaimer' | 'fy'>,
  t: Translate,
): string {
  return Object.hasOwn(disclaimerLabel, limits.disclaimer_code)
    ? t(disclaimerLabel[limits.disclaimer_code], { year: limits.fy })
    : limits.disclaimer;
}
