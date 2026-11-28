import { hasErrorCode, isApiError } from '@/shared/api/errors';
import { detailCount, detailParam, errorDetail } from '@/shared/finance/domainErrors';
import { formatWait } from '@/shared/i18n/formatWait';
import { describeError } from '@/shared/i18n/describeError';
import type { MessageKey, Translate } from '@/shared/i18n/types';
import { fileProblemLabel, isKnown, undoBlockedLabel } from './labels';

/** Coded answers without values (422 rules and 409 conflicts). */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  splitwise_totals_mismatch: 'splitwise.errors.splitwise_totals_mismatch',
  splitwise_nothing_to_import: 'splitwise.errors.splitwise_nothing_to_import',
  splitwise_file_already_imported: 'splitwise.errors.splitwise_file_already_imported',
  splitwise_rows_already_imported: 'splitwise.errors.splitwise_rows_already_imported',
  splitwise_import_not_draft: 'splitwise.errors.splitwise_import_not_draft',
  splitwise_import_not_imported: 'splitwise.errors.splitwise_import_not_imported',
  group_archived: 'splitwise.errors.group_archived',
  file_scan_pending: 'splitwise.errors.file_scan_pending',
  file_infected: 'splitwise.errors.file_infected',
  file_scan_failed: 'splitwise.errors.file_scan_failed',
};

/** Codes that mean the import moved on elsewhere: the screen reloads it. */
const STALE_CODES: ReadonlySet<string> = new Set([
  'splitwise_import_not_draft',
  'splitwise_import_not_imported',
  'splitwise_rows_already_imported',
  'splitwise_file_already_imported',
  'splitwise_import_changed',
  'group_archived',
]);

const CODED = ['DOMAIN_RULE_VIOLATION', 'CONFLICT', 'VALIDATION_ERROR'] as const;

/** The reason code of a coded answer, or null. */
export function splitwiseCode(error: unknown): string | null {
  return errorDetail(error, [...CODED])?.code ?? null;
}

/** The file is still being checked for malware: retry after this many seconds. */
export function scanPendingWait(error: unknown): number | null {
  if (splitwiseCode(error) !== 'file_scan_pending') return null;
  const wait = isApiError(error) ? error.retryAfterSeconds : null;
  return wait !== null && wait > 0 ? Math.min(wait, 60) : 5;
}

/** A list param ("A, B" or "USD,EUR") as clean items. */
function listParam(params: unknown, key: string): string[] {
  return (detailParam(params, key) ?? '')
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean);
}

function fileProblemMessage(params: unknown, t: Translate): string {
  const reason = detailParam(params, 'reason') ?? '';
  if (!isKnown(fileProblemLabel, reason)) return t('splitwise.file.problem.generic');
  switch (reason) {
    case 'too_many_rows':
    case 'too_many_columns': {
      const max = detailCount(params, 'max');
      return max === null
        ? t(fileProblemLabel[reason])
        : t(
            reason === 'too_many_rows'
              ? 'splitwise.file.problem.too_many_rowsMax'
              : 'splitwise.file.problem.too_many_columnsMax',
            { count: max },
          );
    }
    case 'duplicate_member': {
      const name = detailParam(params, 'name');
      return name
        ? t('splitwise.file.problem.duplicate_memberNamed', { name })
        : t(fileProblemLabel[reason]);
    }
    default:
      return t(fileProblemLabel[reason]);
  }
}

/** Coded answers in the interface language (with their values). Null for anything else. */
export function splitwiseRuleMessage(error: unknown, t: Translate): string | null {
  const detail = errorDetail(error, [...CODED]);
  if (!detail) return null;
  const { code, params } = detail;
  switch (code) {
    case 'splitwise_file_invalid':
      return fileProblemMessage(params, t);
    case 'splitwise_members_unmapped': {
      const names = listParam(params, 'names');
      return names.length > 0
        ? t('splitwise.errors.splitwise_members_unmapped', {
            count: names.length,
            names: names.join(', '),
          })
        : t('splitwise.errors.splitwise_members_unmappedGeneric');
    }
    case 'splitwise_rate_required': {
      const currencies = listParam(params, 'currencies');
      return currencies.length > 0
        ? t('splitwise.errors.splitwise_rate_required', { currencies: currencies.join(', ') })
        : t('splitwise.errors.splitwise_rate_requiredGeneric');
    }
    case 'splitwise_import_changed': {
      const reason = detailParam(params, 'reason') ?? '';
      return isKnown(undoBlockedLabel, reason)
        ? t('splitwise.errors.splitwise_import_changed', { reason: t(undoBlockedLabel[reason]) })
        : t('splitwise.errors.splitwise_import_changedGeneric');
    }
    // Field answers to a PATCH (VALIDATION_ERROR detail codes).
    case 'splitwise_name_unknown':
    case 'splitwise_member_not_active': {
      const name = detailParam(params, 'name');
      if (!name) return t('splitwise.errors.members');
      return code === 'splitwise_name_unknown'
        ? t('splitwise.errors.splitwise_name_unknown', { name })
        : t('splitwise.errors.splitwise_member_not_active', { name });
    }
    case 'splitwise_member_twice': {
      const name = detailParam(params, 'name');
      const other = detailParam(params, 'other');
      return name && other
        ? t('splitwise.errors.splitwise_member_twice', { name, other })
        : t('splitwise.errors.members');
    }
    case 'splitwise_rate_currency':
    case 'splitwise_rate_invalid': {
      const currency = detailParam(params, 'currency');
      if (!currency) return t('splitwise.errors.rates');
      return code === 'splitwise_rate_currency'
        ? t('splitwise.errors.splitwise_rate_currency', { currency })
        : t('splitwise.errors.splitwise_rate_invalid', { currency });
    }
    default: {
      const key = codeMessages[code];
      return key ? t(key) : null;
    }
  }
}

/** Field problems the server names on a PATCH or a create. */
function fieldMessage(error: unknown, t: Translate): string | null {
  if (!hasErrorCode(error, 'VALIDATION_ERROR')) return null;
  const fields = error.details.map((detail) => detail.field ?? '');
  if (fields.includes('body.file_id')) return t('splitwise.errors.fileNotReady');
  if (fields.includes('body.members')) return t('splitwise.errors.members');
  if (fields.includes('body.rates')) return t('splitwise.errors.rates');
  return null;
}

/**
 * A failed import action: coded answers first, then the daily cap, a stale
 * version (the screen reloads), permissions and the generic text.
 */
export function splitwiseErrorMessage(error: unknown, t: Translate): string {
  const rule = splitwiseRuleMessage(error, t);
  if (rule) return rule;
  const field = fieldMessage(error, t);
  if (field) return field;
  if (hasErrorCode(error, 'RATE_LIMITED') && error.details.some((d) => d.code === 'daily_cap')) {
    const wait = error.retryAfterSeconds;
    return wait && wait > 0
      ? t('splitwise.errors.dailyCapWait', { wait: formatWait(t, wait) })
      : t('splitwise.errors.dailyCap');
  }
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('splitwise.errors.changedElsewhere');
  if (hasErrorCode(error, 'IDEMPOTENCY_CONFLICT')) return t('splitwise.errors.maybeStarted');
  if (hasErrorCode(error, 'CONFLICT')) return t('splitwise.errors.fileNotReady');
  if (hasErrorCode(error, 'NOT_FOUND')) return t('splitwise.errors.notFound');
  if (hasErrorCode(error, 'FORBIDDEN')) return t('splitwise.errors.forbidden');
  return describeError(error, t);
}

/** The import changed elsewhere (or can no longer do this): reload it. */
export function isStaleError(error: unknown): boolean {
  if (hasErrorCode(error, 'VERSION_CONFLICT') || hasErrorCode(error, 'FORBIDDEN')) return true;
  const code = splitwiseCode(error);
  return code !== null && STALE_CODES.has(code);
}
