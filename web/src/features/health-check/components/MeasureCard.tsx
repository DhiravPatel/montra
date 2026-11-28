import { Disclosure } from '@/shared/components/Disclosure';
import { MoneyText } from '@/shared/components/MoneyText';
import { TextLink } from '@/shared/components/TextLink';
import { healthMeasurePath, paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import {
  figureText,
  formulaText,
  inputLabel,
  measureName,
  partNote,
  periodText,
  reasonText,
  thresholdsText,
} from '../labels';
import type { HealthInput, HealthMeasure } from '../types';
import { BandBadge } from './BandBadge';

const yesNoInputs = new Set<HealthInput['label_code']>([
  'health_cover_recorded',
  'life_cover_recorded',
]);

function InputValue({ input }: { input: HealthInput }) {
  const { t, formatLocale } = useI18n();
  if (input.amount) return <MoneyText money={input.amount} />;
  if (input.date) return <>{formatLocalDate(input.date, formatLocale)}</>;
  if (input.count !== undefined) {
    if (yesNoInputs.has(input.label_code)) {
      return <>{input.count > 0 ? t('healthCheck.yes') : t('healthCheck.no')}</>;
    }
    return <>{new Intl.NumberFormat(formatLocale).format(input.count)}</>;
  }
  return null;
}

/** How a measure is worked out: formula, rounding, period, inputs with links, the records behind them. */
export function MeasureWorking({ measure }: { measure: HealthMeasure }) {
  const { t, formatLocale } = useI18n();
  return (
    <div className="space-y-4 text-sm">
      <p className="text-fg">{t(formulaText[measure.formula_code])}</p>
      {measure.rounding !== 'none' ? (
        <p className="text-fg-muted">
          {measure.rounding === 'down'
            ? t('healthCheck.rounding.down')
            : t('healthCheck.rounding.up')}
        </p>
      ) : null}
      <p className="text-fg-muted">
        {t(periodText[measure.period.code], {
          from: formatLocalDate(measure.period.from, formatLocale),
          to: formatLocalDate(measure.period.to, formatLocale),
        })}
      </p>
      {measure.inputs.length > 0 ? (
        <dl
          className="divide-y divide-line rounded-lg bg-surface-muted p-4"
          data-testid="measure-inputs"
        >
          {measure.inputs.map((input) => (
            <div
              key={input.label_code}
              className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 py-2 first:pt-0 last:pb-0"
            >
              <dt className="text-fg-muted">
                <TextLink to={input.link}>{t(inputLabel[input.label_code])}</TextLink>
              </dt>
              <dd className="font-semibold text-fg tabular-nums">
                <InputValue input={input} />
              </dd>
            </div>
          ))}
        </dl>
      ) : null}
      {measure.parts && measure.parts.length > 0 ? (
        <div>
          <h3 className="mb-2 font-semibold text-fg">{t('healthCheck.parts.title')}</h3>
          <ul className="divide-y divide-line">
            {measure.parts.map((part) => (
              <li
                key={`${part.kind}:${part.id}`}
                className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 py-2"
              >
                <span className="min-w-0">
                  <TextLink to={part.link}>{part.label}</TextLink>
                  {part.note_code ? (
                    <span className="block text-fg-muted">{t(partNote[part.note_code])}</span>
                  ) : null}
                </span>
                <span className="text-end text-fg tabular-nums">
                  {part.amount ? <MoneyText money={part.amount} /> : null}
                  {part.limit ? (
                    <span className="block text-fg-muted">
                      {t('healthCheck.parts.limit')} <MoneyText money={part.limit} />
                    </span>
                  ) : null}
                </span>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      {measure.not_included.length > 0 ? (
        <p className="text-fg-muted">
          {t('healthCheck.notIncluded', { currencies: measure.not_included.join(', ') })}
        </p>
      ) : null}
    </div>
  );
}

/**
 * One measure: its band in words, its figure, the thresholds in use and,
 * on demand, exactly how it was worked out. Nothing tells the person what
 * to do: it only links to where the inputs live.
 */
export function MeasureCard({
  measure,
  historyLink = true,
}: {
  measure: HealthMeasure;
  historyLink?: boolean;
}) {
  const { t, formatLocale } = useI18n();
  const name = t(measureName[measure.key]);
  const figure = figureText(measure, t, formatLocale);
  const headingId = `measure-${measure.key}`;
  return (
    <article
      aria-labelledby={headingId}
      data-testid="health-measure"
      data-band={measure.band}
      className="rounded-2xl border border-line bg-surface p-5 shadow-card sm:p-6"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <h2 id={headingId} className="text-lg font-bold tracking-tight text-fg">
          {name}
        </h2>
        <BandBadge band={measure.band} />
      </div>
      <div className="mt-4 rounded-lg bg-surface-muted p-4">
        {figure ? (
          <p className="text-2xl font-bold tracking-tight break-words text-fg sm:text-3xl">
            {figure}
          </p>
        ) : measure.reason ? (
          <p className="text-fg">
            {t(reasonText[measure.reason])}{' '}
            <TextLink to={measure.link}>
              {measure.link === paths.healthCheckSettings
                ? t('healthCheck.chooseEssentials')
                : t('healthCheck.goToInputs')}
            </TextLink>
          </p>
        ) : null}
        <p className="mt-2 text-sm text-fg-muted">
          {thresholdsText(measure.thresholds, t, formatLocale)}{' '}
          {measure.thresholds.is_default
            ? t('healthCheck.ruleOfThumb')
            : t('healthCheck.yourThreshold')}
        </p>
      </div>
      <Disclosure summary={t('healthCheck.howWorkedOut')} className="mt-3">
        <MeasureWorking measure={measure} />
      </Disclosure>
      <div className="mt-2 flex flex-wrap gap-x-4 gap-y-2 text-sm">
        <TextLink to={measure.link}>{t('healthCheck.whereInputsLive')}</TextLink>
        {historyLink ? (
          <TextLink
            to={healthMeasurePath(measure.key)}
            aria-label={t('healthCheck.historyOf', { name })}
          >
            {t('healthCheck.historyLink')}
          </TextLink>
        ) : null}
      </div>
    </article>
  );
}
