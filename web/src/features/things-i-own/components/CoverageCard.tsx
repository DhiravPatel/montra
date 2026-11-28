import { useState } from 'react';
import { hasErrorCode, isApiError } from '@/shared/api/errors';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextField } from '@/shared/components/TextField';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate, isLocalDate } from '@/shared/formatting/dates';
import { decimalToInput, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { ownedApi } from '../api';
import { ownedErrorMessage, ownedFieldMessage } from '../errors';
import { useItemMutation } from '../hooks';
import { COVERAGE_KINDS, coverageKindLabel } from '../labels';
import type {
  OwnedCoverage,
  OwnedCoverageKind,
  OwnedCoverageWrite,
  OwnedItemDetail,
} from '../types';
import { DialogButtons } from './DialogButtons';
import { useItemAction } from './useItemAction';

const POLICY_REF = /^[A-Za-z0-9]{1,4}$/;

type Errors = Partial<Record<'provider' | 'startsOn' | 'endsOn' | 'policyRef' | 'cost', string>>;

const serverField: Readonly<Record<string, keyof Errors>> = {
  provider: 'provider',
  starts_on: 'startsOn',
  ends_on: 'endsOn',
  policy_ref_label: 'policyRef',
  cost: 'cost',
};

function CoverageDialog({
  item,
  coverage,
  open,
  onOpenChange,
}: {
  item: OwnedItemDetail;
  /** Null: add a new one. */
  coverage: OwnedCoverage | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const currency = coverage?.cost?.currency ?? item.price.currency;
  const exponent = exponentFor(currencies.data, currency);
  const [kind, setKind] = useState<OwnedCoverageKind>(coverage?.kind ?? 'extended_warranty');
  const [provider, setProvider] = useState(coverage?.provider ?? '');
  const [startsOn, setStartsOn] = useState(coverage?.starts_on ?? '');
  const [endsOn, setEndsOn] = useState(coverage?.ends_on ?? '');
  const [policyRef, setPolicyRef] = useState(coverage?.policy_ref_label ?? '');
  const [cost, setCost] = useState(
    coverage?.cost && !coverage.cost_transaction_id
      ? decimalToInput(coverage.cost.amount, formatLocale)
      : '',
  );
  const [errors, setErrors] = useState<Errors>({});
  const [error, setError] = useState<string | null>(null);
  const mutation = useItemMutation(item.id, (body: OwnedCoverageWrite) =>
    coverage
      ? ownedApi.updateCoverage(item.id, coverage.id, body)
      : ownedApi.addCoverage(item.id, body),
  );

  const submit = () => {
    if (mutation.isPending) return;
    const next: Errors = {};
    if (!provider.trim()) next.provider = t('thingsIOwn.coverage.providerRequired');
    if (!isLocalDate(endsOn)) next.endsOn = t('thingsIOwn.coverage.endsRequired');
    if (startsOn && !isLocalDate(startsOn)) next.startsOn = t('validation.dateInvalid');
    else if (startsOn && isLocalDate(endsOn) && startsOn > endsOn) {
      next.startsOn = t('thingsIOwn.coverage.startsAfterEnd');
    }
    if (policyRef.trim() && !POLICY_REF.test(policyRef.trim())) {
      next.policyRef = t('thingsIOwn.errors.masked_only');
    }
    let exactCost = '';
    if (cost.trim()) {
      const parsed = normalizeDecimalInput(cost, formatLocale, { exponent, allowZero: true });
      if (parsed.ok) exactCost = parsed.value;
      else next.cost = decimalIssueMessage(parsed.issue, t, currency, exponent);
    }
    setErrors(next);
    if (Object.values(next).some(Boolean)) return;
    setError(null);
    const body: OwnedCoverageWrite = {
      version: item.version,
      kind,
      provider: provider.trim(),
      ends_on: endsOn,
      ...(startsOn ? { starts_on: startsOn } : {}),
      ...(policyRef.trim() ? { policy_ref_label: policyRef.trim() } : {}),
      ...(coverage?.cost_transaction_id
        ? { cost_transaction_id: coverage.cost_transaction_id }
        : {}),
      ...(exactCost && !coverage?.cost_transaction_id
        ? { cost: exactCost, cost_currency: currency }
        : {}),
    };
    mutation.mutate(body, {
      onSuccess: () => {
        onOpenChange(false);
      },
      onError: (failure) => {
        if (isApiError(failure) && hasErrorCode(failure, 'VALIDATION_ERROR')) {
          const fields: Errors = {};
          const rest: string[] = [];
          for (const detail of failure.details) {
            const key = serverField[detail.field?.replace(/^body\./, '') ?? ''];
            if (key) fields[key] = ownedFieldMessage(detail, t);
            else rest.push(ownedFieldMessage(detail, t));
          }
          setErrors(fields);
          setError(rest.length > 0 ? rest.join(' ') : null);
          return;
        }
        setError(ownedErrorMessage(failure, t));
      },
    });
  };

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={mutation.isPending}
      title={coverage ? t('thingsIOwn.coverage.editTitle') : t('thingsIOwn.coverage.addTitle')}
      description={t('thingsIOwn.coverage.dialogHelp')}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <FormAlert message={error} />
        <RadioGroup
          legend={t('thingsIOwn.coverage.kind')}
          value={kind}
          onChange={setKind}
          options={COVERAGE_KINDS.map((value) => ({ value, label: t(coverageKindLabel[value]) }))}
        />
        <TextField
          label={t('thingsIOwn.coverage.provider')}
          maxLength={80}
          autoComplete="off"
          value={provider}
          error={errors.provider}
          onChange={(event) => {
            setProvider(event.target.value);
          }}
        />
        <div className="grid gap-4 sm:grid-cols-2">
          <TextField
            label={t('thingsIOwn.coverage.startsOn')}
            type="date"
            optional
            value={startsOn}
            error={errors.startsOn}
            onChange={(event) => {
              setStartsOn(event.target.value);
            }}
          />
          <TextField
            label={t('thingsIOwn.coverage.endsOn')}
            type="date"
            value={endsOn}
            error={errors.endsOn}
            onChange={(event) => {
              setEndsOn(event.target.value);
            }}
          />
        </div>
        <TextField
          label={t('thingsIOwn.coverage.policyRef')}
          optional
          maxLength={4}
          autoComplete="off"
          help={t('thingsIOwn.coverage.policyRefHelp')}
          value={policyRef}
          error={errors.policyRef}
          onChange={(event) => {
            setPolicyRef(event.target.value);
          }}
        />
        {coverage?.cost_transaction_id ? (
          <p className="text-sm text-fg-muted">{t('thingsIOwn.coverage.costLinked')}</p>
        ) : (
          <MoneyField
            label={t('thingsIOwn.coverage.cost')}
            optional
            currency={currency}
            help={t('thingsIOwn.coverage.costHelp')}
            value={cost}
            error={errors.cost}
            onChange={(event) => {
              setCost(event.target.value);
            }}
          />
        )}
        <DialogButtons
          pending={mutation.isPending}
          onCancel={() => {
            onOpenChange(false);
          }}
          submitLabel={t('common.save')}
        />
      </form>
    </Dialog>
  );
}

/** The warranty and every extended warranty or insurance on the item (spec §5.4 A). */
export function CoverageCard({ item, editable }: { item: OwnedItemDetail; editable: boolean }) {
  const { t, formatLocale } = useI18n();
  const [editing, setEditing] = useState<OwnedCoverage | 'new' | null>(null);
  const [removing, setRemoving] = useState<OwnedCoverage | null>(null);
  const remove = useItemAction(
    item.id,
    (coverage: OwnedCoverage) => ownedApi.removeCoverage(item.id, coverage.id, item.version),
    'thingsIOwn.coverage.removed',
    () => {
      setRemoving(null);
    },
  );
  const date = (value: string) => formatLocalDate(value, formatLocale);
  const warranty = item.warranty;
  return (
    <Card
      title={t('thingsIOwn.coverage.cardTitle')}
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
            {t('thingsIOwn.coverage.add')}
          </Button>
        ) : undefined
      }
    >
      <ul className="space-y-4">
        {item.return_closes_on ? (
          <li className="space-y-1">
            <p className="font-semibold text-fg">{t('thingsIOwn.coverage.returnWindow')}</p>
            <p className="text-sm text-fg-muted">
              {t('thingsIOwn.coverage.returnUntil', {
                count: item.return_window_days ?? 0,
                date: date(item.return_closes_on),
              })}
            </p>
          </li>
        ) : null}
        {warranty ? (
          <li className="space-y-1">
            <p className="font-semibold text-fg">{t('thingsIOwn.coverage.warranty')}</p>
            <p className="text-sm text-fg-muted">
              {t('thingsIOwn.coverage.warrantyRange', {
                count: warranty.months,
                from: date(warranty.start_on),
                to: date(warranty.ends_on),
              })}
            </p>
            {warranty.starts === 'installation' ? (
              <p className="text-sm text-fg-muted">{t('thingsIOwn.coverage.fromInstallation')}</p>
            ) : null}
            {warranty.starts === 'carried_over' ? (
              <p className="text-sm text-fg-muted">{t('thingsIOwn.form.carriedOver')}</p>
            ) : null}
          </li>
        ) : (
          <li className="text-sm text-fg-muted">{t('thingsIOwn.coverage.noWarranty')}</li>
        )}
        {item.coverages.map((coverage) => (
          <li key={coverage.id} className="space-y-1 border-t border-line pt-4">
            <div className="flex flex-wrap items-center gap-2">
              <p className="font-semibold text-fg">
                {t(coverageKindLabel[coverage.kind])}: {coverage.provider}
              </p>
              <StatusBadge
                tone={coverage.active ? 'success' : 'neutral'}
                icon={coverage.active ? 'shield-check' : 'shield'}
              >
                {coverage.active
                  ? t('thingsIOwn.coverage.active')
                  : t('thingsIOwn.coverage.inactive')}
              </StatusBadge>
            </div>
            <p className="text-sm text-fg-muted">
              {coverage.starts_on
                ? t('thingsIOwn.coverage.range', {
                    from: date(coverage.starts_on),
                    to: date(coverage.ends_on),
                  })
                : t('thingsIOwn.coverage.until', { date: date(coverage.ends_on) })}
            </p>
            {coverage.policy_ref_label ? (
              <p className="text-sm text-fg-muted">
                {t('thingsIOwn.coverage.policyEnding', { last: coverage.policy_ref_label })}
              </p>
            ) : null}
            {coverage.cost ? (
              <p className="text-sm text-fg-muted">
                {t('thingsIOwn.coverage.costLabel')} <MoneyText money={coverage.cost} />
              </p>
            ) : null}
            {editable ? (
              <div className="flex flex-wrap gap-2 pt-1">
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setEditing(coverage);
                  }}
                >
                  <Icon name="pencil" className="size-4" />
                  {t('thingsIOwn.coverage.edit', { provider: coverage.provider })}
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    remove.reset();
                    setRemoving(coverage);
                  }}
                >
                  <Icon name="trash" className="size-4" />
                  {t('thingsIOwn.coverage.remove', { provider: coverage.provider })}
                </Button>
              </div>
            ) : null}
          </li>
        ))}
      </ul>
      {editing ? (
        <CoverageDialog
          key={editing === 'new' ? 'new' : editing.id}
          item={item}
          coverage={editing === 'new' ? null : editing}
          open
          onOpenChange={(open) => {
            if (!open) setEditing(null);
          }}
        />
      ) : null}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title={t('thingsIOwn.coverage.removeTitle')}
        description={t('thingsIOwn.coverage.removeBody')}
        confirmLabel={t('thingsIOwn.coverage.removeConfirm')}
        pending={remove.pending}
        error={remove.error}
        onConfirm={() => {
          if (removing) remove.run(removing);
        }}
      />
    </Card>
  );
}
