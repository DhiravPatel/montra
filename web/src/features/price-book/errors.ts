import { type FieldIssue, hasErrorCode, isApiError } from '@/shared/api/errors';
import {
  detailCount,
  detailParam,
  errorDetail,
  fieldIssueMessage,
} from '@/shared/finance/domainErrors';
import { describeError } from '@/shared/i18n/describeError';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/**
 * Coded My Price Book answers (422 DOMAIN_RULE_VIOLATION, 409 CONFLICT and
 * coded VALIDATION_ERROR details), each in the interface language. The
 * server's English text is never shown for a code this map knows.
 */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  product_name_taken: 'priceBook.errors.product_name_taken',
  price_already_added: 'priceBook.errors.price_already_added',
  product_archived: 'priceBook.errors.product_archived',
  product_already_archived: 'priceBook.errors.product_archived',
  product_not_archived: 'priceBook.errors.product_not_archived',
  linked_to_transaction: 'priceBook.errors.linked_to_transaction',
  receipt_not_reviewed: 'priceBook.errors.receipt_not_reviewed',
  receipt_incomplete: 'priceBook.errors.receipt_incomplete',
  transaction_voided: 'priceBook.errors.transaction_voided',
  fuel_unit: 'priceBook.errors.fuel_unit',
  unit_dimension: 'priceBook.errors.unit_dimension',
  unit_locked: 'priceBook.errors.unit_locked',
  fuel_has_fills: 'priceBook.errors.fuel_has_fills',
  basket_empty: 'priceBook.errors.basket_empty',
  snapshot_exists: 'priceBook.errors.snapshot_exists',
  vehicle_ended: 'priceBook.errors.vehicle_ended',
  vehicle_needs_km: 'priceBook.errors.vehicle_needs_km',
  not_fuel: 'priceBook.errors.not_fuel',
  fuel_vehicle_required: 'priceBook.errors.fuel_vehicle_required',
  fuel_fill_required: 'priceBook.errors.fuel_fill_required',
  odometer_out_of_order: 'priceBook.errors.odometer_out_of_order',
  contains_secret: 'priceBook.errors.contains_secret',
};

const limitMessages: Readonly<Record<string, MessageKey>> = {
  tracked_products: 'priceBook.errors.limitProducts',
  price_points: 'priceBook.errors.limitPoints',
};

function codeMessage(code: string, params: unknown, t: Translate): string | null {
  if (code === 'record_limit_reached') {
    const limit = detailCount(params, 'limit');
    const resource = detailParam(params, 'resource');
    const key = resource ? limitMessages[resource] : undefined;
    if (limit === null || !key) return t('priceBook.errors.limitGeneric');
    return t(key, { count: limit });
  }
  const key = codeMessages[code];
  return key ? t(key) : null;
}

/** A field problem in the interface language (this feature's codes, then the shared ones). */
export function priceBookFieldMessage(detail: FieldIssue, t: Translate): string {
  const own = detail.code ? codeMessage(detail.code, detail.params, t) : null;
  return own ?? fieldIssueMessage(detail, t);
}

/**
 * A failed write's problems placed next to their fields: `body.<field>`
 * details by `fields`, and coded rules that concern one field by
 * `ruleFields` (e.g. odometer_out_of_order → the odometer). `message` is
 * what the form's alert says: what no field took, else a pointer to the
 * fields, else the whole error.
 */
export function placePriceBookErrors<F extends string>(
  error: unknown,
  t: Translate,
  fields: Readonly<Record<string, F>>,
  ruleFields: Readonly<Record<string, F>> = {},
): { fields: Partial<Record<F, string>>; message: string } {
  const placed: Partial<Record<F, string>> = {};
  const rest: string[] = [];
  if (isApiError(error) && hasErrorCode(error, 'VALIDATION_ERROR')) {
    for (const detail of error.details) {
      const field = fields[(detail.field ?? '').replace(/^body\./, '')];
      const message = priceBookFieldMessage(detail, t);
      if (field) placed[field] ??= message;
      else rest.push(message);
    }
  } else {
    const coded = errorDetail(error);
    const field = coded ? ruleFields[coded.code] : undefined;
    const message = coded ? codeMessage(coded.code, coded.params, t) : null;
    if (field && message) placed[field] = message;
  }
  const anyPlaced = Object.keys(placed).length > 0;
  return {
    fields: placed,
    message:
      rest.length > 0
        ? rest.join(' ')
        : anyPlaced
          ? t('priceBook.form.fixFields')
          : priceBookErrorMessage(error, t),
  };
}

/** The coded reason of a failed write, or null (see errorDetail). */
export function priceBookErrorCode(error: unknown): string | null {
  return errorDetail(error)?.code ?? null;
}

/**
 * A failed Price Book write: coded answers first, then field problems,
 * then a stale version (the screen reloads the record), then the generic
 * text for the error code.
 */
export function priceBookErrorMessage(error: unknown, t: Translate): string {
  if (isApiError(error) && hasErrorCode(error, 'VALIDATION_ERROR') && error.details.length > 0) {
    return error.details.map((detail) => priceBookFieldMessage(detail, t)).join(' ');
  }
  const coded = errorDetail(error);
  if (coded) {
    const message = codeMessage(coded.code, coded.params, t);
    if (message) return message;
  }
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('priceBook.errors.changedElsewhere');
  if (hasErrorCode(error, 'IDEMPOTENCY_CONFLICT')) return t('finance.errors.maybeSaved');
  if (hasErrorCode(error, 'NOT_FOUND')) return t('priceBook.errors.notFound');
  return describeError(error, t);
}

/** The record changed elsewhere (a stale version or an archive state that moved): reload it. */
export function isStaleError(error: unknown): boolean {
  const code = priceBookErrorCode(error);
  return (
    hasErrorCode(error, 'VERSION_CONFLICT') ||
    code === 'product_archived' ||
    code === 'product_already_archived' ||
    code === 'product_not_archived'
  );
}
