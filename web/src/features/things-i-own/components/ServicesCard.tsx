import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { TextLink } from '@/shared/components/TextLink';
import { transactionPath } from '@/shared/config/paths';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { TransactionPickerDialog } from '@/shared/finance/components/TransactionPickerDialog';
import { accountGroups } from '@/shared/finance/options';
import { useAccounts, writableAccounts } from '@/shared/finance/reference';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate, isLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { ownedApi } from '../api';
import { SERVICE_KINDS, serviceKindLabel, usageUnitLabel } from '../labels';
import type {
  OwnedItemDetail,
  OwnedService,
  OwnedServiceInput,
  OwnedServiceKind,
  OwnedUsageUnit,
} from '../types';
import { DialogButtons } from './DialogButtons';
import { useItemAction } from './useItemAction';
import { UploadButton } from './UploadButton';

type CostMode = 'none' | 'typed' | 'expense' | 'link';
type Errors = Partial<Record<'servicedOn' | 'cost' | 'account' | 'link' | 'reading', string>>;

function ServiceDialog({
  item,
  unit,
  onClose,
}: {
  item: OwnedItemDetail;
  unit: OwnedUsageUnit | undefined;
  onClose: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const currencies = useCurrencies();
  const accounts = useAccounts();
  const idempotency = useIdempotencyKey();
  const currency = item.price.currency;
  const exponent = exponentFor(currencies.data, currency);
  const today = todayInTimeZone(user.timezone);
  const [kind, setKind] = useState<OwnedServiceKind>(
    item.schedules.length > 0 ? 'scheduled_service' : 'repair',
  );
  const [servicedOn, setServicedOn] = useState(today);
  const [provider, setProvider] = useState('');
  const [costMode, setCostMode] = useState<CostMode>('none');
  const [cost, setCost] = useState('');
  const [accountId, setAccountId] = useState('');
  const [linked, setLinked] = useState('');
  const [picking, setPicking] = useState(false);
  const [underWarranty, setUnderWarranty] = useState(false);
  const [reading, setReading] = useState('');
  const [scheduleId, setScheduleId] = useState(item.schedules[0]?.id ?? '');
  const [notes, setNotes] = useState('');
  const [jobCard, setJobCard] = useState<{ id: string; name: string } | null>(null);
  const [uploading, setUploading] = useState(false);
  const [errors, setErrors] = useState<Errors>({});
  const choices = writableAccounts(accounts.data).filter(
    (account) => account.currency === currency,
  );
  const action = useItemAction(
    item.id,
    (body: OwnedServiceInput) => ownedApi.addService(item.id, body, idempotency.key),
    'thingsIOwn.service.added',
    () => {
      idempotency.renew();
      onClose();
    },
  );

  const submit = () => {
    if (uploading) return;
    const next: Errors = {};
    if (!isLocalDate(servicedOn)) next.servicedOn = t('validation.dateInvalid');
    else if (servicedOn > today) next.servicedOn = t('thingsIOwn.service.future');
    let exact = '';
    if (costMode === 'typed' || costMode === 'expense') {
      const parsed = normalizeDecimalInput(cost, formatLocale, {
        exponent,
        allowZero: costMode === 'typed',
      });
      if (parsed.ok) exact = parsed.value;
      else next.cost = decimalIssueMessage(parsed.issue, t, currency, exponent);
    }
    if (costMode === 'expense' && !accountId)
      next.account = t('thingsIOwn.service.accountRequired');
    if (costMode === 'link' && !linked) next.link = t('thingsIOwn.service.linkRequired');
    const readingValue = reading.trim();
    if (readingValue && !/^\d+$/.test(readingValue))
      next.reading = t('thingsIOwn.usage.readingInvalid');
    setErrors(next);
    if (Object.values(next).some(Boolean)) return;
    action.run({
      version: item.version,
      kind,
      serviced_on: servicedOn,
      ...(provider.trim() ? { provider: provider.trim() } : {}),
      ...(costMode === 'typed' ? { cost: exact, cost_currency: currency } : {}),
      ...(costMode === 'expense'
        ? { cost: exact, cost_currency: currency, create_expense: { account_id: accountId } }
        : {}),
      ...(costMode === 'link' ? { transaction_id: linked } : {}),
      ...(underWarranty ? { under_warranty: true } : {}),
      ...(readingValue ? { reading: Number(readingValue) } : {}),
      ...(kind === 'scheduled_service' && scheduleId ? { schedule_id: scheduleId } : {}),
      ...(notes.trim() ? { notes: notes.trim() } : {}),
      ...(jobCard ? { documents: [{ file_id: jobCard.id, kind: 'job_card' as const }] } : {}),
    });
  };

  return (
    <Dialog
      open
      size="lg"
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      busy={action.pending}
      title={t('thingsIOwn.service.addTitle')}
      description={t('thingsIOwn.service.dialogHelp')}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <FormAlert message={action.error} />
        <Select
          label={t('thingsIOwn.service.kind')}
          options={SERVICE_KINDS.map((value) => ({ value, label: t(serviceKindLabel[value]) }))}
          value={kind}
          onChange={(event) => {
            const value = SERVICE_KINDS.find((option) => option === event.target.value);
            if (value) setKind(value);
          }}
        />
        {kind === 'scheduled_service' && item.schedules.length > 0 ? (
          <Select
            label={t('thingsIOwn.service.schedule')}
            optional
            placeholder={t('common.none')}
            help={t('thingsIOwn.service.scheduleHelp')}
            options={item.schedules.map((schedule) => ({
              value: schedule.id,
              label: schedule.label,
            }))}
            value={scheduleId}
            onChange={(event) => {
              setScheduleId(event.target.value);
            }}
          />
        ) : null}
        <div className="grid gap-4 sm:grid-cols-2">
          <TextField
            label={t('thingsIOwn.service.date')}
            type="date"
            max={today}
            value={servicedOn}
            error={errors.servicedOn}
            onChange={(event) => {
              setServicedOn(event.target.value);
            }}
          />
          <TextField
            label={t('thingsIOwn.service.provider')}
            optional
            maxLength={80}
            autoComplete="off"
            value={provider}
            onChange={(event) => {
              setProvider(event.target.value);
            }}
          />
        </div>
        <RadioGroup<CostMode>
          legend={t('thingsIOwn.service.costMode')}
          variant="cards"
          value={costMode}
          onChange={setCostMode}
          options={[
            { value: 'none', label: t('thingsIOwn.service.costNone') },
            { value: 'typed', label: t('thingsIOwn.service.costTyped') },
            {
              value: 'expense',
              label: t('thingsIOwn.service.costExpense'),
              description: t('thingsIOwn.service.costExpenseHelp'),
            },
            { value: 'link', label: t('thingsIOwn.service.costLink') },
          ]}
        />
        {costMode === 'typed' || costMode === 'expense' ? (
          <MoneyField
            label={t('thingsIOwn.service.cost')}
            currency={currency}
            value={cost}
            error={errors.cost}
            onChange={(event) => {
              setCost(event.target.value);
            }}
          />
        ) : null}
        {costMode === 'expense' ? (
          choices.length === 0 ? (
            <p className="text-sm text-fg-muted">
              {t('thingsIOwn.service.noAccount', { currency })}
            </p>
          ) : (
            <Select
              label={t('thingsIOwn.service.account')}
              placeholder={t('thingsIOwn.service.accountChoose')}
              groups={accountGroups(choices, t)}
              value={accountId}
              error={errors.account}
              onChange={(event) => {
                setAccountId(event.target.value);
              }}
            />
          )
        ) : null}
        {costMode === 'link' ? (
          <div className="space-y-2">
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                setPicking(true);
              }}
            >
              <Icon name="link" className="size-4" />
              {linked ? t('thingsIOwn.service.linkChange') : t('thingsIOwn.service.linkChoose')}
            </Button>
            {linked ? (
              <p className="text-sm text-fg">{t('thingsIOwn.service.linkChosen')}</p>
            ) : null}
            {errors.link ? (
              <p role="alert" className="text-sm text-danger">
                {errors.link}
              </p>
            ) : null}
          </div>
        ) : null}
        <Checkbox
          label={t('thingsIOwn.service.underWarranty')}
          checked={underWarranty}
          onChange={(event) => {
            setUnderWarranty(event.target.checked);
          }}
        />
        {unit ? (
          <TextField
            label={t('thingsIOwn.service.reading', { unit: t(usageUnitLabel[unit]) })}
            optional
            inputMode="numeric"
            value={reading}
            error={errors.reading}
            onChange={(event) => {
              setReading(event.target.value);
            }}
          />
        ) : null}
        <TextArea
          label={t('thingsIOwn.service.notes')}
          optional
          maxLength={1000}
          value={notes}
          onChange={(event) => {
            setNotes(event.target.value);
          }}
        />
        {jobCard ? (
          <p className="flex flex-wrap items-center gap-2 text-sm text-fg">
            <Icon name="file-text" className="size-4 text-fg-muted" />
            {t('thingsIOwn.service.jobCardAttached', { name: jobCard.name })}
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setJobCard(null);
              }}
            >
              {t('thingsIOwn.form.removeFile', { name: jobCard.name })}
            </Button>
          </p>
        ) : (
          <UploadButton
            purpose="owned_item_document"
            label={t('thingsIOwn.service.addJobCard')}
            help={t('thingsIOwn.form.paperHelp')}
            onBusyChange={setUploading}
            onUploaded={(file) => {
              setJobCard({
                id: file.id,
                name: file.original_filename ?? t('thingsIOwn.form.unnamedFile'),
              });
            }}
          />
        )}
        <DialogButtons
          pending={action.pending || uploading}
          onCancel={onClose}
          submitLabel={t('thingsIOwn.service.save')}
        />
      </form>
      <TransactionPickerDialog
        open={picking}
        onOpenChange={setPicking}
        title={t('thingsIOwn.service.linkTitle')}
        search={{ types: ['expense'] }}
        confirmLabel={t('thingsIOwn.service.linkConfirm')}
        onConfirm={(transactionId) => {
          setLinked(transactionId);
          setPicking(false);
        }}
      />
    </Dialog>
  );
}

/** Services and repairs, newest first; voided entries stay for history and count nowhere. */
export function ServicesCard({
  item,
  unit,
  editable,
}: {
  item: OwnedItemDetail;
  unit: OwnedUsageUnit | undefined;
  editable: boolean;
}) {
  const { t, formatLocale } = useI18n();
  const [adding, setAdding] = useState(false);
  const [voiding, setVoiding] = useState<OwnedService | null>(null);
  const voidAction = useItemAction(
    item.id,
    (service: OwnedService) => ownedApi.voidService(item.id, service.id, item.version),
    'thingsIOwn.service.voided',
    () => {
      setVoiding(null);
    },
  );
  return (
    <Card
      title={t('thingsIOwn.service.title')}
      actions={
        editable ? (
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setAdding(true);
            }}
          >
            <Icon name="plus" className="size-4" />
            {t('thingsIOwn.service.add')}
          </Button>
        ) : undefined
      }
    >
      {item.services.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('thingsIOwn.service.empty')}</p>
      ) : (
        <ul className="space-y-4">
          {item.services.map((service) => (
            <li key={service.id} className="space-y-1 border-b border-line pb-4 last:border-b-0">
              <div className="flex flex-wrap items-center gap-2">
                <p
                  className={
                    service.voided
                      ? 'font-medium text-fg-muted line-through'
                      : 'font-medium text-fg'
                  }
                >
                  {t(serviceKindLabel[service.kind])}
                </p>
                {service.voided ? (
                  <StatusBadge tone="neutral" icon="ban">
                    {t('thingsIOwn.service.voidedBadge')}
                  </StatusBadge>
                ) : null}
                {service.under_warranty ? (
                  <StatusBadge tone="success" icon="shield-check">
                    {t('thingsIOwn.service.underWarrantyBadge')}
                  </StatusBadge>
                ) : null}
              </div>
              <p className="text-sm text-fg-muted">
                {formatLocalDate(service.serviced_on, formatLocale)}
                {service.provider ? ` · ${service.provider}` : ''}
                {service.reading !== undefined
                  ? ` · ${t('thingsIOwn.usage.readingValue', { reading: service.reading, unit: unit ? t(usageUnitLabel[unit]) : '' })}`
                  : ''}
              </p>
              {service.cost ? (
                <p className="text-sm text-fg">
                  <MoneyText money={service.cost} />
                  {service.transaction_id ? (
                    <>
                      {' · '}
                      <TextLink to={transactionPath(service.transaction_id)}>
                        {t('thingsIOwn.service.openExpense')}
                      </TextLink>
                    </>
                  ) : null}
                </p>
              ) : null}
              {service.notes ? (
                <p className="text-sm whitespace-pre-line break-words text-fg">{service.notes}</p>
              ) : null}
              {editable && !service.voided ? (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    voidAction.reset();
                    setVoiding(service);
                  }}
                >
                  <Icon name="ban" className="size-4" />
                  {t('thingsIOwn.service.void', {
                    kind: t(serviceKindLabel[service.kind]),
                    date: formatLocalDate(service.serviced_on, formatLocale),
                  })}
                </Button>
              ) : null}
            </li>
          ))}
        </ul>
      )}
      {adding ? (
        <ServiceDialog
          item={item}
          unit={unit}
          onClose={() => {
            setAdding(false);
          }}
        />
      ) : null}
      <ConfirmDialog
        open={voiding !== null}
        onOpenChange={(open) => {
          if (!open) setVoiding(null);
        }}
        title={t('thingsIOwn.service.voidTitle')}
        description={t('thingsIOwn.service.voidBody')}
        confirmLabel={t('thingsIOwn.service.voidConfirm')}
        pending={voidAction.pending}
        error={voidAction.error}
        onConfirm={() => {
          if (voiding) voidAction.run(voiding);
        }}
      />
    </Card>
  );
}
