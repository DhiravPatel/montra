import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Link, useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { Select } from '@/shared/components/Select';
import { EmptyState, LoadingState } from '@/shared/components/states';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import {
  paths,
  priceBookFillUpPath,
  priceBookProductPath,
  receiptPath,
  withQuery,
} from '@/shared/config/paths';
import { domainRuleCode } from '@/shared/finance/domainErrors';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { priceBookApi, useReceiptSuggestions } from '../api';
import { ExactPrice } from '../components/ExactPrice';
import { BackLink, LoadProblem } from '../components/LoadProblem';
import { PointResult } from '../components/PointResult';
import { priceBookErrorMessage } from '../errors';
import { usePriceFormat } from '../format';
import { readQuantity } from '../formValues';
import { matchTypeLabel, packUnitsFor, unitLabel } from '../labels';
import { priceBookKeys } from '../keys';
import type {
  PricePoint,
  PriceReceiptSuggestions,
  PriceUnit,
  ReceiptPricePointInput,
  ReceiptSuggestionLine,
} from '../types';

interface LineDraft {
  add: boolean;
  productId: string;
  packSize: string;
  packUnit: PriceUnit;
  quantity: string;
}

type Drafts = Record<string, LineDraft>;
type DraftErrors = Record<string, { packSize?: string; quantity?: string }>;

/** Matches that can be added here (a fuel product linked to a vehicle takes fill-ups only). */
function addable(line: ReceiptSuggestionLine) {
  return line.matches.filter(
    (match) => !match.already_added && !match.archived && !match.fill_up_required,
  );
}

function initialDrafts(data: PriceReceiptSuggestions): Drafts {
  const drafts: Drafts = {};
  for (const line of data.lines) {
    const first = addable(line)[0];
    if (!first) continue;
    drafts[line.line_item_id] = {
      add: true,
      productId: first.product_id,
      packSize: first.pack.size,
      packUnit: first.pack.unit,
      quantity: first.quantity,
    };
  }
  return drafts;
}

function LineCard({
  receiptId,
  line,
  draft,
  errors,
  onChange,
}: {
  receiptId: string;
  line: ReceiptSuggestionLine;
  draft: LineDraft | undefined;
  errors: { packSize?: string; quantity?: string } | undefined;
  onChange: (patch: Partial<LineDraft>) => void;
}) {
  const { t } = useI18n();
  const format = usePriceFormat();
  const title = line.description ?? t('priceBook.receipt.lineNumber', { number: line.position });
  const added = line.matches.filter((match) => match.already_added);
  const fillUps = line.matches.filter(
    (match) => match.fill_up_required && !match.already_added && !match.archived,
  );
  const options = addable(line);
  const product = options.find((match) => match.product_id === draft?.productId) ?? options[0];
  const packUnits = product ? packUnitsFor(product.unit) : [];
  const unchanged =
    product &&
    draft?.packSize === product.pack.size &&
    draft.packUnit === product.pack.unit &&
    draft.quantity === product.quantity;
  return (
    <li className="space-y-3 rounded-lg bg-surface-muted p-4 sm:p-5">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h3 className="font-semibold break-words text-fg">{title}</h3>
        <p className="text-sm text-fg-muted">
          {line.paid ? format.money(line.paid) : t('priceBook.receipt.noPrice')}
          {line.quantity
            ? ` · ${t('priceBook.receipt.lineQuantity', { quantity: line.quantity })}`
            : ''}
        </p>
      </div>
      {added.map((match) => (
        <p key={match.product_id} className="text-sm text-fg-muted">
          <Icon name="check" className="me-1 inline size-4" />
          {t('priceBook.receipt.alreadyAdded')}{' '}
          <Link
            to={priceBookProductPath(match.product_id)}
            className="underline underline-offset-4"
          >
            {match.name}
          </Link>
        </p>
      ))}
      {fillUps.map((match) => (
        <p key={match.product_id} className="text-sm text-fg-muted">
          <Icon name="info" className="me-1 inline size-4" />
          {t('priceBook.receipt.fillUpRequired')}{' '}
          <Link to={priceBookFillUpPath(match.product_id)} className="underline underline-offset-4">
            {t('priceBook.receipt.fillUpLink', { name: match.name })}
          </Link>
        </p>
      ))}
      {product && draft ? (
        <div className="space-y-3">
          <Checkbox
            label={t('priceBook.receipt.addTo', { name: product.name })}
            description={t('priceBook.receipt.matched', {
              rule: t(matchTypeLabel[product.match_type]),
              pattern: product.pattern,
            })}
            checked={draft.add}
            onChange={(event) => {
              onChange({ add: event.target.checked });
            }}
          />
          {draft.add ? (
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
              {options.length > 1 ? (
                <Select
                  label={t('priceBook.receipt.product')}
                  options={options.map((match) => ({ value: match.product_id, label: match.name }))}
                  value={product.product_id}
                  onChange={(event) => {
                    const next = options.find((match) => match.product_id === event.target.value);
                    if (next) {
                      onChange({
                        productId: next.product_id,
                        packSize: next.pack.size,
                        packUnit: next.pack.unit,
                        quantity: next.quantity,
                      });
                    }
                  }}
                />
              ) : null}
              <TextField
                label={t('priceBook.add.packSize')}
                inputMode="decimal"
                autoComplete="off"
                error={errors?.packSize}
                value={draft.packSize}
                onChange={(event) => {
                  onChange({ packSize: event.target.value });
                }}
              />
              <Select
                label={t('priceBook.add.packUnit')}
                options={packUnits.map((value) => ({ value, label: t(unitLabel[value]) }))}
                disabled={packUnits.length < 2}
                value={packUnits.includes(draft.packUnit) ? draft.packUnit : product.unit}
                onChange={(event) => {
                  const next = packUnits.find((value) => value === event.target.value);
                  if (next) onChange({ packUnit: next });
                }}
              />
              <TextField
                label={t('priceBook.add.quantity')}
                inputMode="decimal"
                autoComplete="off"
                error={errors?.quantity}
                value={draft.quantity}
                onChange={(event) => {
                  onChange({ quantity: event.target.value });
                }}
              />
            </div>
          ) : null}
          {draft.add && unchanged && product.preview_per_unit ? (
            <p className="text-sm text-fg-muted">
              {t('priceBook.receipt.preview')}{' '}
              <ExactPrice
                value={product.preview_per_unit}
                unit={product.unit}
                className="text-fg"
              />
            </p>
          ) : null}
        </div>
      ) : null}
      {line.matches.length === 0 && line.track ? (
        <ButtonLink
          to={withQuery(paths.priceBookNew, {
            receipt_id: receiptId,
            line_item_id: line.line_item_id,
          })}
          size="sm"
          variant="secondary"
        >
          <Icon name="plus" className="size-4" />
          {t('priceBook.receipt.track')}
        </ButtonLink>
      ) : null}
    </li>
  );
}

/**
 * Add a reviewed receipt's prices (spec §6.3 B): lines that match a
 * product's auto-capture rule are suggested with the pack size and
 * quantity to confirm or edit; confirmed lines become bought prices with
 * the receipt's date, store and currency. Unmatched lines can start a new
 * product ("Track this product").
 */
export function ReceiptPricesPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('priceBook.receipt.title'));
  const { receiptId = '' } = useParams();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const query = useReceiptSuggestions(receiptId);
  const [drafts, setDrafts] = useState<Drafts | null>(null);
  const [errors, setErrors] = useState<DraftErrors>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [saved, setSaved] = useState<PricePoint[] | null>(null);
  const save = useMutation({
    mutationFn: (items: ReceiptPricePointInput[]) =>
      priceBookApi.addReceiptPoints(receiptId, items, idempotency.key),
    onSuccess: () => {
      idempotency.renew();
      void queryClient.invalidateQueries({ queryKey: priceBookKeys.all });
    },
  });

  const back = <BackLink to={receiptPath(receiptId)} label={t('priceBook.receipt.back')} />;
  if (query.isPending) {
    return (
      <>
        {back}
        <LoadingState label={t('priceBook.receipt.loading')} />
      </>
    );
  }
  if (query.isError) {
    const rule = domainRuleCode(query.error)?.code;
    return (
      <>
        {back}
        <PageHeader title={t('priceBook.receipt.title')} />
        {rule === 'receipt_not_reviewed' || rule === 'receipt_incomplete' ? (
          <EmptyState
            titleAs="h2"
            icon="receipt"
            title={t('priceBook.receipt.notReady')}
            description={priceBookErrorMessage(query.error, t)}
            action={
              <ButtonLink to={receiptPath(receiptId)}>{t('priceBook.receipt.open')}</ButtonLink>
            }
          />
        ) : (
          <LoadProblem
            error={query.error}
            title={t('priceBook.receipt.error')}
            notFoundTitle={t('priceBook.receipt.notFound')}
            notFoundBody={t('priceBook.receipt.notFoundBody')}
            retrying={query.isFetching}
            onRetry={() => {
              void query.refetch();
            }}
          />
        )}
      </>
    );
  }

  const data = query.data;
  const current = drafts ?? initialDrafts(data);
  const units = new Map<string, PriceUnit>();
  for (const line of data.lines)
    for (const match of line.matches) units.set(match.product_id, match.unit);
  const description = [
    data.store?.name,
    data.receipt_date ? formatLocalDate(data.receipt_date, formatLocale) : null,
  ]
    .filter(Boolean)
    .join(' · ');

  if (saved) {
    return (
      <>
        {back}
        <PageHeader title={t('priceBook.receipt.savedTitle')} description={description} />
        <div className="space-y-6">
          {saved.map((point) => (
            <Card key={point.id}>
              <p className="mb-3">
                <Link
                  to={priceBookProductPath(point.product_id)}
                  className="font-semibold text-fg underline underline-offset-4"
                >
                  {data.lines
                    .flatMap((line) => line.matches)
                    .find((match) => match.product_id === point.product_id)?.name ??
                    t('priceBook.receipt.product')}
                </Link>
              </p>
              <PointResult point={point} unit={units.get(point.product_id) ?? 'piece'} />
            </Card>
          ))}
          <ButtonLink to={receiptPath(receiptId)} variant="secondary">
            {t('priceBook.receipt.back')}
          </ButtonLink>
        </div>
      </>
    );
  }

  const matchedLines = data.lines.filter((line) => line.matches.length > 0);
  const trackLines = data.lines.filter((line) => line.matches.length === 0 && line.track);
  const chosen = Object.entries(current).filter(([, draft]) => draft.add);

  const submit = () => {
    const nextErrors: DraftErrors = {};
    const items: ReceiptPricePointInput[] = [];
    for (const [lineId, draft] of chosen) {
      const packSize = readQuantity(draft.packSize, formatLocale);
      const quantity = readQuantity(draft.quantity, formatLocale);
      if (!packSize || !quantity) {
        nextErrors[lineId] = {
          ...(packSize ? {} : { packSize: t('priceBook.form.quantityInvalid') }),
          ...(quantity ? {} : { quantity: t('priceBook.form.quantityInvalid') }),
        };
        continue;
      }
      items.push({
        line_item_id: lineId,
        product_id: draft.productId,
        pack_size: packSize,
        pack_unit: draft.packUnit,
        quantity,
      });
    }
    setErrors(nextErrors);
    setFormError(null);
    if (Object.keys(nextErrors).length > 0) {
      setFormError(t('priceBook.form.fixFields'));
      return;
    }
    if (items.length === 0) {
      setFormError(t('priceBook.receipt.noneChosen'));
      return;
    }
    save.mutate(items, {
      onSuccess: (result) => {
        toast.show({
          tone: 'success',
          title: t('priceBook.receipt.done', { count: result.points.length }),
        });
        for (const point of result.points) {
          void queryClient.invalidateQueries({ queryKey: priceBookKeys.product(point.product_id) });
        }
        setSaved(result.points);
      },
      onError: (error) => {
        setFormError(priceBookErrorMessage(error, t));
        if (hasErrorCode(error, 'CONFLICT')) void query.refetch();
      },
    });
  };

  return (
    <>
      {back}
      <PageHeader title={t('priceBook.receipt.title')} description={description} />
      <div className="space-y-6">
        <Alert tone={data.found_count > 0 ? 'info' : 'neutral'}>
          <p>
            {data.found_count > 0
              ? t('priceBook.receipt.found', { count: data.found_count })
              : t('priceBook.receipt.noneFound')}
          </p>
          {data.added_count > 0 ? (
            <p>{t('priceBook.receipt.addedCount', { count: data.added_count })}</p>
          ) : null}
        </Alert>
        {matchedLines.length > 0 ? (
          <Card title={t('priceBook.receipt.matchedTitle')}>
            <form
              noValidate
              className="space-y-4"
              onSubmit={(event) => {
                event.preventDefault();
                submit();
              }}
            >
              <FormAlert message={formError} />
              <ul className="space-y-4">
                {matchedLines.map((line) => (
                  <LineCard
                    key={line.line_item_id}
                    receiptId={receiptId}
                    line={line}
                    draft={current[line.line_item_id]}
                    errors={errors[line.line_item_id]}
                    onChange={(patch) => {
                      const existing = current[line.line_item_id];
                      if (!existing) return;
                      setDrafts({ ...current, [line.line_item_id]: { ...existing, ...patch } });
                    }}
                  />
                ))}
              </ul>
              {data.found_count > 0 ? (
                <Button type="submit" loading={save.isPending}>
                  {t('priceBook.receipt.confirm', { count: chosen.length })}
                </Button>
              ) : null}
            </form>
          </Card>
        ) : null}
        {trackLines.length > 0 ? (
          <Card
            title={t('priceBook.receipt.unmatchedTitle')}
            description={t('priceBook.receipt.unmatchedHelp')}
          >
            <ul className="space-y-4">
              {trackLines.map((line) => (
                <LineCard
                  key={line.line_item_id}
                  receiptId={receiptId}
                  line={line}
                  draft={undefined}
                  errors={undefined}
                  onChange={() => undefined}
                />
              ))}
            </ul>
          </Card>
        ) : null}
        {data.lines.length === 0 ? (
          <EmptyState titleAs="h2" icon="receipt" title={t('priceBook.receipt.noLines')} />
        ) : null}
      </div>
    </>
  );
}
