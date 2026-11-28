import { useQueryClient } from '@tanstack/react-query';
import { type SyntheticEvent, useState } from 'react';
import { useParams } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { MoneyField } from '@/shared/components/MoneyField';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { TextLink } from '@/shared/components/TextLink';
import { taxYearPath } from '@/shared/config/paths';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { taxApi, useTaxDocuments } from '../api';
import { DocumentsList } from '../components/DocumentsList';
import { LimitsNotice } from '../components/LimitsNotice';
import { TaxNotFound, TaxQueryState } from '../components/States';
import { yearParam } from '../years';
import { mapTaxFieldErrors } from '../errors';
import { formatMonth, monthsOfYear } from '../format';
import { frequencyLabel } from '../labels';
import { taxKeys } from '../keys';
import type { RentFrequency, TaxRentReceiptsInput } from '../types';
import { useDownloadDocument } from '../useOpenFile';

type Field = 'tenant' | 'landlord' | 'property' | 'rent' | 'from' | 'to';

const serverFields: Readonly<Record<string, Field>> = {
  tenant_name: 'tenant',
  landlord_name: 'landlord',
  property_label: 'property',
  monthly_rent: 'rent',
  from_month: 'from',
  to_month: 'to',
};

/**
 * The rent receipt form. There is no PAN field: the PDF prints a blank
 * "Landlord PAN" line for the person to fill in by hand, and Montra never
 * asks for or stores a PAN.
 */
function RentForm({ year }: { year: number }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const { download } = useDownloadDocument();
  const { key, renew } = useIdempotencyKey();
  const months = monthsOfYear(year);
  const [tenant, setTenant] = useState('');
  const [landlord, setLandlord] = useState('');
  const [property, setProperty] = useState('');
  const [rent, setRent] = useState('');
  const [from, setFrom] = useState(months[0] ?? '');
  const [to, setTo] = useState(months[months.length - 1] ?? '');
  const [frequency, setFrequency] = useState<RentFrequency>('monthly');
  const [errors, setErrors] = useState<Partial<Record<Field, string>>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [made, setMade] = useState<{ id: string; count: number; fy: string } | null>(null);

  const submit = async (event: SyntheticEvent) => {
    event.preventDefault();
    if (saving) return;
    setFormError(null);
    setMade(null);
    const found: Partial<Record<Field, string>> = {};
    if (!tenant.trim()) found.tenant = t('taxSaver.rent.tenantRequired');
    if (!landlord.trim()) found.landlord = t('taxSaver.rent.landlordRequired');
    if (!property.trim()) found.property = t('taxSaver.rent.propertyRequired');
    const amount = normalizeDecimalInput(rent, formatLocale, { exponent: 2 });
    if (!amount.ok) found.rent = decimalIssueMessage(amount.issue, t, 'INR', 2);
    if (from > to) found.to = t('taxSaver.rent.toAfterFrom');
    setErrors(found);
    if (Object.keys(found).length > 0 || !amount.ok) {
      setFormError(t('taxSaver.form.fixErrors'));
      return;
    }
    const body: TaxRentReceiptsInput = {
      tenant_name: tenant.trim(),
      landlord_name: landlord.trim(),
      property_label: property.trim(),
      monthly_rent: amount.value,
      from_month: from,
      to_month: to,
      frequency,
    };
    setSaving(true);
    try {
      const document = await taxApi.rentReceipts(year, body, key);
      renew();
      void queryClient.invalidateQueries({ queryKey: taxKeys.documents(year) });
      setMade({ id: document.id, count: document.receipt_count, fy: document.fy });
      toast.show({
        tone: 'success',
        title: t('taxSaver.rent.made', { count: document.receipt_count }),
      });
    } catch (failure) {
      const mapped = mapTaxFieldErrors(failure, serverFields, t, formatLocale);
      setErrors(mapped.fields);
      setFormError(mapped.rest.length > 0 ? mapped.rest.join(' ') : t('taxSaver.form.fixErrors'));
    } finally {
      setSaving(false);
    }
  };

  const monthOptions = months.map((month) => ({
    value: month,
    label: formatMonth(month, formatLocale),
  }));
  return (
    <form onSubmit={(event) => void submit(event)} noValidate className="max-w-2xl space-y-5">
      <FormAlert message={formError} />
      {made ? (
        <Alert tone="success" title={t('taxSaver.rent.made', { count: made.count })} live="polite">
          <Button
            size="sm"
            onClick={() => {
              void download(made.id, 'pdf', `rent-receipts-${made.fy}.pdf`);
            }}
          >
            <Icon name="download" className="size-4" />
            {t('taxSaver.rent.download')}
          </Button>
        </Alert>
      ) : null}
      <TextField
        label={t('taxSaver.rent.tenant')}
        value={tenant}
        maxLength={120}
        autoComplete="name"
        error={errors.tenant}
        onChange={(event) => {
          setTenant(event.target.value);
        }}
      />
      <TextField
        label={t('taxSaver.rent.landlord')}
        value={landlord}
        maxLength={120}
        autoComplete="off"
        error={errors.landlord}
        onChange={(event) => {
          setLandlord(event.target.value);
        }}
      />
      <TextField
        label={t('taxSaver.rent.property')}
        help={t('taxSaver.rent.propertyHelp')}
        value={property}
        maxLength={200}
        autoComplete="off"
        error={errors.property}
        onChange={(event) => {
          setProperty(event.target.value);
        }}
      />
      <MoneyField
        label={t('taxSaver.rent.monthlyRent')}
        currency="INR"
        value={rent}
        error={errors.rent}
        onChange={(event) => {
          setRent(event.target.value);
        }}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <Select
          label={t('taxSaver.rent.from')}
          options={monthOptions}
          value={from}
          error={errors.from}
          onChange={(event) => {
            setFrom(event.target.value);
          }}
        />
        <Select
          label={t('taxSaver.rent.to')}
          options={monthOptions}
          value={to}
          error={errors.to}
          onChange={(event) => {
            setTo(event.target.value);
          }}
        />
      </div>
      <RadioGroup<RentFrequency>
        legend={t('taxSaver.rent.frequency')}
        value={frequency}
        onChange={setFrequency}
        options={[
          { value: 'monthly', label: t(frequencyLabel.monthly) },
          { value: 'quarterly', label: t(frequencyLabel.quarterly) },
        ]}
      />
      <Alert tone="info" title={t('taxSaver.rent.panTitle')}>
        {t('taxSaver.rent.panBody')}
      </Alert>
      <div className="flex justify-end">
        <Button type="submit" loading={saving}>
          {t('taxSaver.rent.submit')}
        </Button>
      </div>
    </form>
  );
}

/**
 * Rent receipt generator (WAVE3 §6.2): one receipt per month or per quarter
 * as a private, expiring PDF. Rent is tracked only: no HRA exemption is
 * computed.
 */
export function TaxRentReceiptsPage() {
  const { t } = useI18n();
  const params = useParams();
  const year = yearParam(params.year ?? null);
  const documents = useTaxDocuments(year);
  useDocumentTitle(t('taxSaver.rent.title'));
  if (year === null) {
    return (
      <>
        <PageHeader title={t('taxSaver.rent.title')} />
        <TaxNotFound />
      </>
    );
  }
  return (
    <>
      <PageHeader
        title={t('taxSaver.rent.title')}
        description={
          <TextLink to={taxYearPath(year)}>
            <Icon name="arrow-left" className="me-1 inline size-4" />
            {t('taxSaver.backToYear', { fy: documents.data?.limits.fy ?? String(year) })}
          </TextLink>
        }
      />
      {documents.isPending || documents.isError ? (
        <TaxQueryState
          isPending={documents.isPending}
          error={documents.error}
          retrying={documents.isFetching}
          onRetry={() => {
            void documents.refetch();
          }}
          loadingLabel={t('taxSaver.documents.loading')}
          errorTitle={t('taxSaver.documents.error')}
          year={year}
        />
      ) : (
        <div className="space-y-6">
          <LimitsNotice limits={documents.data.limits} />
          <Card title={t('taxSaver.rent.formTitle')} description={t('taxSaver.rent.description')}>
            <RentForm year={year} />
          </Card>
          <Card title={t('taxSaver.rent.madeTitle')}>
            <DocumentsList
              documents={documents.data.documents.filter((item) => item.kind === 'rent_receipts')}
              emptyText={t('taxSaver.rent.none')}
            />
          </Card>
        </div>
      )}
    </>
  );
}
