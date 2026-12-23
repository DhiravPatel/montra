import type {
  DocumentKind,
  RemindDays,
  RenewalDocument,
  RenewalDocumentInput,
  RenewalDocumentPatch,
} from './types';

/** Everything the form edits, as typed text. */
export interface RenewalFormValues {
  kind: DocumentKind;
  label: string;
  holder: string;
  ref: string;
  issuedOn: string;
  expiresOn: string;
  remindDays: RemindDays;
  remindersOn: boolean;
  renewalNote: string;
  notes: string;
}

export function emptyRenewalForm(): RenewalFormValues {
  return {
    kind: 'passport',
    label: '',
    holder: '',
    ref: '',
    issuedOn: '',
    expiresOn: '',
    remindDays: 30,
    remindersOn: true,
    renewalNote: '',
    notes: '',
  };
}

export function formFromDocument(d: RenewalDocument): RenewalFormValues {
  return {
    kind: d.kind,
    label: d.label,
    holder: d.holder_label ?? '',
    ref: d.ref_last4 ?? '',
    issuedOn: d.issued_on ?? '',
    expiresOn: d.expires_on,
    remindDays: d.remind_days_before,
    remindersOn: d.reminders_on,
    renewalNote: d.renewal_note ?? '',
    notes: d.notes ?? '',
  };
}

/**
 * Montra keeps at most the last 4 letters or digits of a document number:
 * the field never holds more (anything else typed is dropped), and the
 * server refuses a longer one anyway (masked_only).
 */
export function last4Input(value: string): string {
  return value
    .replace(/[^A-Za-z0-9]/g, '')
    .slice(-4)
    .toUpperCase();
}

function optional(value: string): string | undefined {
  const trimmed = value.trim();
  return trimmed ? trimmed : undefined;
}

export function createBody(v: RenewalFormValues): RenewalDocumentInput {
  const body: RenewalDocumentInput = {
    kind: v.kind,
    label: v.label.trim(),
    expires_on: v.expiresOn,
    remind_days_before: v.remindDays,
    reminders_on: v.remindersOn,
  };
  const holder = optional(v.holder);
  const ref = optional(v.ref);
  const issued = optional(v.issuedOn);
  const note = optional(v.renewalNote);
  const notes = optional(v.notes);
  if (holder) body.holder_label = holder;
  if (ref) body.ref_last4 = ref;
  if (issued) body.issued_on = issued;
  if (note) body.renewal_note = note;
  if (notes) body.notes = notes;
  return body;
}

/** Only what changed; "" clears an optional text or the issue date. */
export function patchBody(
  before: RenewalFormValues,
  v: RenewalFormValues,
  version: number,
): RenewalDocumentPatch {
  const body: RenewalDocumentPatch = { version };
  if (v.kind !== before.kind) body.kind = v.kind;
  if (v.label.trim() !== before.label) body.label = v.label.trim();
  if (v.holder.trim() !== before.holder) body.holder_label = v.holder.trim();
  if (v.ref.trim() !== before.ref) body.ref_last4 = v.ref.trim();
  if (v.issuedOn !== before.issuedOn) body.issued_on = v.issuedOn;
  if (v.expiresOn !== before.expiresOn) body.expires_on = v.expiresOn;
  if (v.remindDays !== before.remindDays) body.remind_days_before = v.remindDays;
  if (v.remindersOn !== before.remindersOn) body.reminders_on = v.remindersOn;
  if (v.renewalNote.trim() !== before.renewalNote) body.renewal_note = v.renewalNote.trim();
  if (v.notes.trim() !== before.notes) body.notes = v.notes.trim();
  return body;
}

/** Client checks before sending (the server checks everything again). */
export function checkForm(
  v: RenewalFormValues,
): Partial<Record<keyof RenewalFormValues, 'required' | 'issuedAfter'>> {
  const out: Partial<Record<keyof RenewalFormValues, 'required' | 'issuedAfter'>> = {};
  if (!v.label.trim()) out.label = 'required';
  if (!v.expiresOn) out.expiresOn = 'required';
  if (v.issuedOn && v.expiresOn && v.issuedOn > v.expiresOn) out.issuedOn = 'issuedAfter';
  return out;
}
