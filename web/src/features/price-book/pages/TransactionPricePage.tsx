import { useState } from 'react';
import { useParams } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { Fact, Facts } from '@/shared/components/Facts';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { Select } from '@/shared/components/Select';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import {
  paths,
  priceBookProductPath,
  priceBookVehiclePath,
  transactionPath,
} from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { priceBookApi, usePickerProducts, usePriceBookTransaction } from '../api';
import { BackLink, LoadProblem } from '../components/LoadProblem';
import { PointResult } from '../components/PointResult';
import { placePriceBookErrors } from '../errors';
import { usePriceFormat } from '../format';
import { NOTE_MAX, readQuantity } from '../formValues';
import { useProductAction } from '../hooks';
import { packUnitsFor, unitLabel } from '../labels';
import { takesFillsOnly } from '../pointForm';
import type {
  FuelFillInput,
  PricePoint,
  PricePointInput,
  PriceUnit,
  TrackedProduct,
} from '../types';

interface FillValues {
  litres: string;
  odometer: string;
  fullTank: boolean;
  note: string;
}

type FillErrors = Partial<Record<'litres' | 'odometer' | 'note', string>>;

/** API field (without `body.`) → fill-up field. */
const fillFields: Readonly<Record<string, keyof FillErrors>> = {
  litres: 'litres',
  odometer_km: 'odometer',
  full_tank: 'odometer',
  note: 'note',
};

/** Coded rules about one fill-up field. */
const fillRuleFields: Readonly<Record<string, keyof FillErrors>> = {
  odometer_out_of_order: 'odometer',
};

interface Saved {
  point: PricePoint;
  product: TrackedProduct;
  /** A fill-up: whether the tank was filled to full. */
  fullTank?: boolean | undefined;
}

function AddForm({
  transactionId,
  products,
}: {
  transactionId: string;
  products: TrackedProduct[];
}) {
  const { t, formatLocale } = useI18n();
  const pointKey = useIdempotencyKey();
  const fillKey = useIdempotencyKey();
  const [productId, setProductId] = useState(products[0]?.id ?? '');
  const product = products.find((item) => item.id === productId) ?? products[0];
  const [amount, setAmount] = useState('');
  const [unit, setUnit] = useState<PriceUnit | ''>('');
  const [error, setError] = useState<string | undefined>();
  const [fill, setFill] = useState<FillValues>({
    litres: '',
    odometer: '',
    fullTank: true,
    note: '',
  });
  const [fillErrors, setFillErrors] = useState<FillErrors>({});
  const [fillAlert, setFillAlert] = useState<string | null>(null);
  const [saved, setSaved] = useState<Saved | null>(null);
  const add = useProductAction(
    product?.id ?? '',
    (input: PricePointInput) => priceBookApi.addPoint(product?.id ?? '', input, pointKey.key),
    'priceBook.transaction.done',
    (result) => {
      pointKey.renew();
      setSaved({ point: result.point, product: result.product });
    },
  );
  const addFill = useProductAction(
    product?.id ?? '',
    (input: FuelFillInput) => priceBookApi.addFuelFill(product?.id ?? '', input, fillKey.key),
    'priceBook.fuel.savedTitle',
    (result) => {
      fillKey.renew();
      setSaved({
        point: result.point,
        product: result.product,
        fullTank: result.point.fuel?.full_tank ?? fill.fullTank,
      });
    },
    (failure) => {
      const placed = placePriceBookErrors(failure, t, fillFields, fillRuleFields);
      setFillErrors(placed.fields);
      setFillAlert(placed.message);
    },
  );
  if (!product) return null;
  const asFill = takesFillsOnly(product);
  const units = packUnitsFor(product.unit);
  const chosenUnit = unit && units.includes(unit) ? unit : product.unit;
  const setFillValue = (patch: Partial<FillValues>) => {
    setFill((current) => ({ ...current, ...patch }));
  };

  if (saved) {
    const vehicleId = saved.product.vehicle_item_id;
    return (
      <div className="space-y-4">
        <PointResult point={saved.point} unit={saved.product.unit} />
        {saved.fullTank === undefined ? null : (
          <p className="text-sm text-fg-muted">
            {saved.fullTank ? t('priceBook.fuel.savedFull') : t('priceBook.fuel.savedPartial')}
          </p>
        )}
        <div className="flex flex-wrap gap-3">
          <ButtonLink to={priceBookProductPath(saved.product.id)}>
            {t('priceBook.transaction.openProduct', { name: saved.product.name })}
          </ButtonLink>
          {saved.fullTank !== undefined && vehicleId ? (
            <ButtonLink to={priceBookVehiclePath(vehicleId)} variant="secondary">
              {t('priceBook.fuel.open')}
            </ButtonLink>
          ) : null}
        </div>
      </div>
    );
  }

  const picker = (
    <Select
      label={t('priceBook.transaction.product')}
      options={products.map((item) => ({ value: item.id, label: item.name }))}
      value={product.id}
      onChange={(event) => {
        setProductId(event.target.value);
        setUnit('');
        setError(undefined);
        setFillErrors({});
        setFillAlert(null);
        add.reset();
        addFill.reset();
      }}
    />
  );

  if (asFill) {
    return (
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (addFill.pending) return;
          const next: FillErrors = {};
          const litres = readQuantity(fill.litres, formatLocale);
          if (!litres) next.litres = t('priceBook.form.quantityInvalid');
          const odometer = fill.odometer.trim();
          if (!/^\d{1,9}$/.test(odometer)) next.odometer = t('priceBook.fuel.odometerInvalid');
          const note = fill.note.trim();
          if (note.length > NOTE_MAX) next.note = t('priceBook.form.tooLong', { count: NOTE_MAX });
          setFillErrors(next);
          setFillAlert(null);
          if (Object.keys(next).length > 0 || !litres) return;
          // The total is the expense amount: no price, total or currency is sent.
          addFill.run({
            transaction_id: transactionId,
            litres,
            odometer_km: Number(odometer),
            full_tank: fill.fullTank,
            ...(note ? { note } : {}),
          });
        }}
      >
        <FormAlert message={fillAlert} />
        {picker}
        <p className="text-sm text-fg-muted">
          {t('priceBook.transaction.fillHelp', {
            vehicle: product.vehicle_name ?? t('priceBook.fuel.noVehicle'),
          })}
        </p>
        <div className="grid gap-4 sm:grid-cols-2">
          <TextField
            label={t('priceBook.fuel.litres')}
            inputMode="decimal"
            autoComplete="off"
            error={fillErrors.litres}
            value={fill.litres}
            onChange={(event) => {
              setFillValue({ litres: event.target.value });
            }}
          />
          <TextField
            label={t('priceBook.fuel.odometer')}
            help={t('priceBook.fuel.odometerHelp')}
            inputMode="numeric"
            autoComplete="off"
            error={fillErrors.odometer}
            value={fill.odometer}
            onChange={(event) => {
              setFillValue({ odometer: event.target.value });
            }}
          />
        </div>
        <Checkbox
          label={t('priceBook.fuel.fullTank')}
          description={t('priceBook.fuel.fullTankHelp')}
          checked={fill.fullTank}
          onChange={(event) => {
            setFillValue({ fullTank: event.target.checked });
          }}
        />
        <TextArea
          label={t('priceBook.add.note')}
          optional
          rows={2}
          maxLength={NOTE_MAX}
          error={fillErrors.note}
          value={fill.note}
          onChange={(event) => {
            setFillValue({ note: event.target.value });
          }}
        />
        <Button type="submit" loading={addFill.pending}>
          {t('priceBook.fuel.save')}
        </Button>
      </form>
    );
  }

  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        const size = readQuantity(amount, formatLocale);
        if (!size) {
          setError(t('priceBook.form.quantityInvalid'));
          return;
        }
        setError(undefined);
        // The price is the transaction amount: one "pack" of the size bought.
        add.run({
          transaction_id: transactionId,
          pack_size: size,
          pack_unit: chosenUnit,
          quantity: '1',
        });
      }}
    >
      <FormAlert message={add.error} />
      {picker}
      <div className="grid gap-4 sm:grid-cols-2">
        <TextField
          label={t('priceBook.transaction.amount')}
          help={t('priceBook.transaction.amountHelp')}
          inputMode="decimal"
          autoComplete="off"
          error={error}
          value={amount}
          onChange={(event) => {
            setAmount(event.target.value);
          }}
        />
        <Select
          label={t('priceBook.transaction.unit')}
          options={units.map((value) => ({ value, label: t(unitLabel[value]) }))}
          disabled={units.length < 2}
          value={chosenUnit}
          onChange={(event) => {
            const next = units.find((value) => value === event.target.value);
            if (next) setUnit(next);
          }}
        />
      </div>
      <Button type="submit" loading={add.pending}>
        {t('priceBook.transaction.save')}
      </Button>
    </form>
  );
}

/**
 * "Add to Price Book" from one of your expenses (spec §6.3 B): pick the
 * product and say how much you bought; the price is the expense amount
 * (your share of a group expense), with its date, currency and merchant.
 */
export function TransactionPricePage() {
  const { t } = useI18n();
  const format = usePriceFormat();
  useDocumentTitle(t('priceBook.transaction.title'));
  const { transactionId = '' } = useParams();
  const transaction = usePriceBookTransaction(transactionId);
  const products = usePickerProducts();
  const back = (
    <BackLink to={transactionPath(transactionId)} label={t('priceBook.transaction.back')} />
  );
  const header = (
    <PageHeader
      title={t('priceBook.transaction.title')}
      description={t('priceBook.transaction.description')}
    />
  );

  if (transaction.isPending || products.isPending) {
    return (
      <>
        {back}
        {header}
        <LoadingState label={t('priceBook.transaction.loading')} />
      </>
    );
  }
  if (transaction.isError) {
    return (
      <>
        {back}
        {header}
        <LoadProblem
          error={transaction.error}
          title={t('priceBook.transaction.error')}
          notFoundTitle={t('priceBook.transaction.notFound')}
          notFoundBody={t('priceBook.transaction.notFoundBody')}
          retrying={transaction.isFetching}
          onRetry={() => {
            void transaction.refetch();
          }}
        />
      </>
    );
  }
  if (products.isError) {
    return (
      <>
        {back}
        {header}
        <ErrorState
          titleAs="h2"
          title={t('priceBook.list.error')}
          error={products.error}
          retrying={products.isFetching}
          onRetry={() => {
            void products.refetch();
          }}
        />
      </>
    );
  }
  const expense = transaction.data;
  const usable =
    expense.owned &&
    (expense.type === 'expense' || expense.type === 'group_expense') &&
    expense.status !== 'voided';
  const amount = expense.personal_share ?? expense.amount;
  return (
    <>
      {back}
      {header}
      <div className="space-y-6">
        <Card title={t('priceBook.transaction.expense')}>
          <Facts>
            <Fact label={t('priceBook.transaction.paid')}>{format.money(amount)}</Fact>
            <Fact label={t('priceBook.add.date')}>{format.date(expense.local_date)}</Fact>
            <Fact label={t('priceBook.points.store')}>
              {expense.merchant?.name ?? t('priceBook.noStore')}
            </Fact>
            {expense.description ? (
              <Fact label={t('priceBook.transaction.descriptionLabel')}>{expense.description}</Fact>
            ) : null}
          </Facts>
        </Card>
        {!usable ? (
          <Alert tone="info">{t('priceBook.transaction.notUsable')}</Alert>
        ) : products.data.length === 0 ? (
          <EmptyState
            titleAs="h2"
            icon="tag"
            title={t('priceBook.transaction.noProducts')}
            description={t('priceBook.transaction.noProductsBody')}
            action={
              <ButtonLink to={paths.priceBookNew}>
                <Icon name="plus" className="size-4" />
                {t('priceBook.add')}
              </ButtonLink>
            }
          />
        ) : (
          <Card title={t('priceBook.transaction.formTitle')}>
            <AddForm transactionId={expense.id} products={products.data} />
          </Card>
        )}
      </div>
    </>
  );
}
