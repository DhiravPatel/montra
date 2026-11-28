import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Link } from 'react-router';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { policyPath } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatMoney } from '@/shared/formatting/money';
import { useI18n } from '@/shared/i18n/I18nContext';
import { insuranceApi } from '../api';
import { insuranceErrorMessage, insuranceFieldErrors } from '../errors';
import { cleanDecimal } from '../form';
import { insuranceKeys } from '../keys';
import { policyKindLabel } from '../labels';
import type { Cover, CoverFigure } from '../types';
import { PolicyStatusBadge } from './Badges';

type CoverKind = 'life' | 'health';

/** Set or remove the person's own target for one kind of cover in one currency. */
function TargetDialog({
  kind,
  currency,
  figure,
  open,
  onOpenChange,
}: {
  kind: CoverKind;
  currency: string;
  figure: CoverFigure;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const [value, setValue] = useState(figure.target?.amount ?? '');
  const [error, setError] = useState<string | null>(null);
  const [fieldError, setFieldError] = useState<string | undefined>();
  const save = useMutation({
    mutationFn: (target: string) => insuranceApi.setTarget({ cover_kind: kind, currency, target }),
    onSuccess: (overview) => {
      queryClient.setQueryData(insuranceKeys.overview(), overview);
      void queryClient.invalidateQueries({ queryKey: insuranceKeys.all });
      onOpenChange(false);
    },
    onError: (failure) => {
      setFieldError(insuranceFieldErrors(failure, t).target);
      setError(insuranceErrorMessage(failure, t, formatLocale));
    },
  });
  const title =
    kind === 'life'
      ? t('insurance.target.lifeTitle', { currency })
      : t('insurance.target.healthTitle', { currency });
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={title}
      description={t('insurance.target.help')}
      busy={save.isPending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          setError(null);
          setFieldError(undefined);
          const clean = cleanDecimal(value);
          if (!clean) {
            setFieldError(t('insurance.target.required'));
            return;
          }
          save.mutate(clean);
        }}
      >
        <FormAlert message={error} />
        <MoneyField
          label={t('insurance.target.amount')}
          currency={currency}
          value={value}
          error={fieldError}
          onChange={(event) => {
            setValue(event.target.value);
          }}
        />
        <div className="flex flex-wrap justify-end gap-2">
          {figure.target ? (
            <Button
              type="button"
              variant="ghost"
              loading={save.isPending}
              onClick={() => {
                setError(null);
                save.mutate('');
              }}
            >
              {t('insurance.target.remove')}
            </Button>
          ) : null}
          <Button
            type="button"
            variant="secondary"
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('insurance.cancel')}
          </Button>
          <Button type="submit" loading={save.isPending}>
            {t('insurance.target.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

/** One kind of cover in one currency: total, parts, formula and the target judgement. */
function CoverTile({
  kind,
  currency,
  figure,
  formula,
}: {
  kind: CoverKind;
  currency: string;
  figure: CoverFigure;
  formula: string;
}) {
  const { t, formatLocale } = useI18n();
  const [open, setOpen] = useState(false);
  const label = kind === 'life' ? t('insurance.cover.life') : t('insurance.cover.health');
  return (
    <div className="space-y-3 rounded-lg bg-surface-muted p-4">
      <div>
        <h3 className="text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">{label}</h3>
        <MoneyText
          money={figure.total}
          className="mt-1.5 block text-2xl font-bold tracking-tight text-fg"
        />
      </div>
      {figure.target_state === 'met' ? (
        <StatusBadge tone="success" icon="check-circle">
          {t('insurance.cover.targetMet')}
        </StatusBadge>
      ) : figure.target_state === 'below' && figure.shortfall ? (
        <StatusBadge tone="warning" icon="alert-triangle">
          {t('insurance.cover.belowTarget', {
            amount: formatMoney(figure.shortfall.amount, figure.shortfall.currency, formatLocale),
          })}
        </StatusBadge>
      ) : null}
      {figure.target ? (
        <p className="text-sm text-fg-muted">
          {t('insurance.cover.yourTarget', {
            amount: formatMoney(figure.target.amount, figure.target.currency, formatLocale),
          })}
        </p>
      ) : (
        <p className="text-sm text-fg-muted">{t('insurance.cover.noTarget')}</p>
      )}
      {figure.parts.length > 0 ? (
        <ul className="space-y-1 text-sm">
          {figure.parts.map((part) => (
            <li key={part.policy_id} className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <Link
                to={policyPath(part.policy_id)}
                className="font-medium text-accent underline-offset-4 hover:underline"
              >
                {part.label}
              </Link>
              <span className="text-fg-muted">{t(policyKindLabel[part.kind])}</span>
              <MoneyText money={part.cover} className="tabular-nums" />
              {part.status === 'in_grace' ? <PolicyStatusBadge status="in_grace" /> : null}
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-sm text-fg-muted">{t('insurance.cover.none')}</p>
      )}
      <p className="text-sm text-fg-muted">{formula}</p>
      <Button
        size="sm"
        variant="secondary"
        onClick={() => {
          setOpen(true);
        }}
      >
        {figure.target ? t('insurance.target.change') : t('insurance.target.set')}
        <span className="sr-only"> · {label}</span>
      </Button>
      {open ? (
        <TargetDialog kind={kind} currency={currency} figure={figure} open onOpenChange={setOpen} />
      ) : null}
    </div>
  );
}

/**
 * Cover on record (R4): life and health cover per currency, never added
 * across currencies, against the person's own targets. With no target, no
 * judgement is shown. Montra never recommends an amount of cover.
 */
export function CoverCard({ cover }: { cover: readonly Cover[] }) {
  const { t } = useI18n();
  return (
    <Card title={t('insurance.cover.title')} description={t('insurance.cover.description')}>
      {cover.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('insurance.cover.empty')}</p>
      ) : (
        <div className="space-y-6">
          {cover.map((entry) => (
            <section
              key={entry.currency}
              aria-label={t('insurance.cover.inCurrency', { currency: entry.currency })}
            >
              <h3 className="mb-2 font-semibold text-fg">
                {t('insurance.cover.inCurrency', { currency: entry.currency })}
              </h3>
              <div className="grid gap-3 md:grid-cols-2">
                <CoverTile
                  kind="life"
                  currency={entry.currency}
                  figure={entry.life}
                  formula={entry.life_formula}
                />
                <CoverTile
                  kind="health"
                  currency={entry.currency}
                  figure={entry.health}
                  formula={entry.health_formula}
                />
              </div>
            </section>
          ))}
        </div>
      )}
      <p className="mt-4 text-sm text-fg-muted">{t('insurance.cover.currenciesSeparate')}</p>
    </Card>
  );
}
