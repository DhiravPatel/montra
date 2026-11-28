import { decimalToInput } from '@/shared/formatting/decimal';
import type { PolicyFormValues } from './components/PolicyForm';
import { cleanDecimal, sameLabels, splitLabels } from './form';
import type { PolicyDetail, PolicyInput, PolicyPatch } from './types';

export function emptyPolicyForm(currency: string, today: string): PolicyFormValues {
  return {
    kind: 'health',
    label: '',
    insurer: '',
    ref: '',
    currency,
    covered: '',
    nominees: '',
    agentLabel: '',
    agentPhone: '',
    notes: '',
    topUp: '',
    roomRent: '',
    vehicleId: '',
    startOn: today,
    endOn: '',
    cover: '',
    premium: '',
    frequency: '',
    dueOn: '',
    graceDays: '30',
  };
}

/** The edit form, filled from the stored policy (the date is the next premium). */
export function policyFormFrom(detail: PolicyDetail, locale: string): PolicyFormValues {
  const policy = detail.policy;
  const term = policy.term;
  return {
    kind: policy.kind,
    label: policy.label,
    insurer: policy.insurer_label ?? '',
    ref: policy.ref_last4 ?? '',
    currency: policy.currency,
    covered: policy.covered_people.join('\n'),
    nominees: policy.nominees.join('\n'),
    agentLabel: detail.agent_label ?? '',
    agentPhone: detail.agent_phone ?? '',
    notes: detail.notes ?? '',
    topUp: detail.top_up_note ?? '',
    roomRent: detail.room_rent_note ?? '',
    vehicleId: policy.vehicle?.id ?? '',
    startOn: term.start_on,
    endOn: term.end_on ?? '',
    cover: term.cover ? decimalToInput(term.cover.amount, locale) : '',
    premium: term.premium ? decimalToInput(term.premium.amount, locale) : '',
    frequency: term.frequency ?? '',
    dueOn: policy.next_due_on ?? '',
    graceDays: String(term.grace_days),
  };
}

/** A new policy's body (empty optional fields are left out). */
export function createBody(values: PolicyFormValues): PolicyInput {
  const text = (value: string) => value.trim();
  const covered = splitLabels(values.covered);
  const nominees = splitLabels(values.nominees);
  return {
    kind: values.kind,
    label: text(values.label),
    currency: values.currency,
    start_on: values.startOn,
    ...(text(values.insurer) ? { insurer_label: text(values.insurer) } : {}),
    ...(text(values.ref) ? { ref_last4: text(values.ref) } : {}),
    ...(covered.length ? { covered_people: covered } : {}),
    ...(nominees.length ? { nominees } : {}),
    ...(text(values.agentLabel) ? { agent_label: text(values.agentLabel) } : {}),
    ...(text(values.agentPhone) ? { agent_phone: text(values.agentPhone) } : {}),
    ...(text(values.notes) ? { notes: text(values.notes) } : {}),
    ...(values.kind === 'health' && text(values.topUp) ? { top_up_note: text(values.topUp) } : {}),
    ...(values.kind === 'health' && text(values.roomRent)
      ? { room_rent_note: text(values.roomRent) }
      : {}),
    ...(values.kind === 'motor' && values.vehicleId ? { owned_item_id: values.vehicleId } : {}),
    ...(values.endOn ? { end_on: values.endOn } : {}),
    ...(cleanDecimal(values.cover) ? { cover: cleanDecimal(values.cover) } : {}),
    ...(cleanDecimal(values.premium) && values.frequency
      ? {
          premium: cleanDecimal(values.premium),
          frequency: values.frequency,
          ...(values.dueOn ? { first_due_on: values.dueOn } : {}),
        }
      : {}),
    ...(values.graceDays.trim() ? { grace_days: Number(values.graceDays) } : {}),
  };
}

/**
 * Only the fields that changed (spec §2.5): text is cleared with "", lists
 * replace the whole list. The next premium date is sent only when changed.
 */
export function patchBody(
  before: PolicyFormValues,
  after: PolicyFormValues,
  version: number,
  termsLocked: boolean,
): PolicyPatch {
  const body: PolicyPatch = { version };
  const text = (key: keyof PolicyFormValues) => after[key].trim() !== before[key].trim();
  if (text('label')) body.label = after.label.trim();
  if (text('insurer')) body.insurer_label = after.insurer.trim();
  if (text('ref')) body.ref_last4 = after.ref.trim();
  const covered = splitLabels(after.covered);
  if (!sameLabels(covered, splitLabels(before.covered))) body.covered_people = covered;
  const nominees = splitLabels(after.nominees);
  if (!sameLabels(nominees, splitLabels(before.nominees))) body.nominees = nominees;
  if (text('agentLabel')) body.agent_label = after.agentLabel.trim();
  if (text('agentPhone')) body.agent_phone = after.agentPhone.trim();
  if (text('notes')) body.notes = after.notes.trim();
  if (text('topUp')) body.top_up_note = after.topUp.trim();
  if (text('roomRent')) body.room_rent_note = after.roomRent.trim();
  if (after.vehicleId !== before.vehicleId) body.owned_item_id = after.vehicleId;
  if (termsLocked) return body;
  if (after.startOn !== before.startOn) body.start_on = after.startOn;
  if (after.endOn !== before.endOn) body.end_on = after.endOn;
  if (cleanDecimal(after.cover) !== cleanDecimal(before.cover))
    body.cover = cleanDecimal(after.cover);
  if (cleanDecimal(after.premium) !== cleanDecimal(before.premium)) {
    body.premium = cleanDecimal(after.premium);
  }
  if (after.frequency !== before.frequency && after.frequency) body.frequency = after.frequency;
  if (after.dueOn !== before.dueOn && after.dueOn) body.next_due_on = after.dueOn;
  if (after.graceDays.trim() !== before.graceDays.trim() && after.graceDays.trim()) {
    body.grace_days = Number(after.graceDays);
  }
  return body;
}
