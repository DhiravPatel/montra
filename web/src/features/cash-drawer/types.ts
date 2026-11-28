import type { components } from '@/shared/api/schema';

/** Cash Drawer types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type Drawer = Schemas['CashDrawerDTO'];
export type DrawerSettingsPatch = Schemas['CashDrawerSettingsPatch'];
export type ReminderFrequency = Drawer['reminder_frequency'];
export type DenominationSet = Schemas['CashDenominationSetDTO'];
export type Denomination = Schemas['CashDenominationDTO'];
export type DenominationsInput = Schemas['CashDenominationsInput'];
export type CashCount = Schemas['CashCountDTO'];
export type CashCountInput = Schemas['CashCountInput'];
export type CountStatus = CashCount['status'];
export type CountResolution = NonNullable<CashCount['resolution']>;
/** A transaction a count recorded: a forgotten item or the unexplained adjustment. */
export type CountTransaction = Schemas['CashCountTransactionDTO'];
export type ResolveInput = Schemas['CashResolveInput'];
export type ForgottenItemInput = Schemas['CashForgottenItemInput'];
export type ForgottenItemType = ForgottenItemInput['type'];
export type EnvelopeBoard = Schemas['CashEnvelopeBoardDTO'];
export type Envelope = Schemas['CashEnvelopeDTO'];
export type EnvelopeInput = Schemas['CashEnvelopeInput'];
export type EnvelopePatch = Schemas['CashEnvelopePatch'];
export type SplitInput = Schemas['CashSplitInput'];
export type MoveInput = Schemas['CashMoveInput'];
export type CashExpenseInput = Schemas['CashExpenseInput'];
export type EnvelopeSpend = Schemas['CashEnvelopeSpendDTO'];
export type EnvelopeTransaction = Schemas['CashEnvelopeTransactionDTO'];
export type WithdrawalInput = Schemas['CashWithdrawalInput'];
export type DepositInput = Schemas['CashDepositInput'];
export type Transfer = Schemas['TransferDTO'];
export type LeakReport = Schemas['CashLeakReport'];
export type LeakAccount = Schemas['CashLeakAccountDTO'];
