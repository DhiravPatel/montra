import type { Message } from '../../types';

/** English `taxSaver` messages (source of truth for their keys). */
const messages = {
  // Shared
  'taxSaver.title': 'Tax Saver',
  'taxSaver.description':
    'Track deductions per financial year against the limits, keep proofs and make rent receipts. A tracker, not tax advice: Montra never computes your tax or picks a regime.',
  'taxSaver.fy': 'FY {fy}',
  'taxSaver.formerly': 'formerly {section}',
  'taxSaver.backToOverview': 'Back to Tax Saver',
  'taxSaver.backToYear': 'Back to FY {fy}',
  'taxSaver.backToCategory': 'Back to {category}',
  'taxSaver.notFound': 'Not found',
  'taxSaver.notFoundBody': 'It may have been removed, or the link is wrong.',
  'taxSaver.unsupported.title': 'No limits table for this year',
  'taxSaver.unsupported.body':
    'Montra has no limits table for this financial year yet, so it cannot track it.',

  // Limits table: FY, Act, disclaimer, review status
  'taxSaver.limits.region': 'Limits for FY {fy}',
  'taxSaver.limits.pendingReview': 'Pending review',
  'taxSaver.limits.about': 'About these limits',
  'taxSaver.limits.source': 'Where they come from',
  'taxSaver.limits.reviewNote': 'Still to be reviewed',
  'taxSaver.limits.notAdvice': 'Not tax advice',
  'taxSaver.limits.notAdviceBody':
    'Montra records amounts against the limits. It does not compute tax, choose a regime or work out an HRA exemption.',
  'taxSaver.disclaimer.limits_as_recorded_old_regime_check_professional':
    'Limits for FY {year} as recorded by Montra. These deductions apply only under the old tax regime. Check with a tax professional.',
  'taxSaver.act.income_tax_act_1961': 'Income-tax Act, 1961',
  'taxSaver.act.income_tax_act_2025': 'Income-tax Act, 2025',

  // Categories
  'taxSaver.category.investments_and_insurance': 'Investments and insurance',
  'taxSaver.category.home_loan_principal': 'Home-loan principal',
  'taxSaver.category.nps_additional': 'NPS (additional)',
  'taxSaver.category.health_insurance_self_family': 'Health insurance: you and family',
  'taxSaver.category.health_insurance_parents': 'Health insurance: parents',
  'taxSaver.category.preventive_health_checkup': 'Preventive health check-ups',
  'taxSaver.category.education_loan_interest': 'Education-loan interest',
  'taxSaver.category.home_loan_interest_self_occupied': 'Home-loan interest (self-occupied)',
  'taxSaver.category.savings_interest': 'Savings interest',
  'taxSaver.category.donations': 'Donations',
  'taxSaver.category.rent_paid': 'Rent paid',
  'taxSaver.within.investments_and_insurance': 'the investments and insurance limit',
  'taxSaver.within.health_insurance': 'the health insurance limits',

  // Year overview
  'taxSaver.year.picker': 'Financial year',
  'taxSaver.year.current': 'this year',
  'taxSaver.year.locked': 'locked',
  'taxSaver.year.lockedBadge': 'Locked',
  'taxSaver.year.loading': 'Loading the financial year…',
  'taxSaver.year.error': 'We couldn’t load this financial year',
  'taxSaver.year.entryCount': {
    one: '{count} entry of {max} allowed this year',
    other: '{count} entries of {max} allowed this year',
  },
  'taxSaver.year.choicesTitle': 'This year’s choices',
  'taxSaver.categories.title': 'Deductions by section',
  'taxSaver.categories.description':
    'Each total is your entries plus the confirmed amounts pulled from Loans and Investments. The bar stops at the limit; anything over it is shown separately.',
  'taxSaver.categories.empty': 'Nothing tracked yet',
  'taxSaver.categories.emptyBody':
    'Add an entry by hand or from a transaction, or add a home or education loan to pull its amounts.',
  'taxSaver.warning.table_pending_review': 'These limits are pending review',
  'taxSaver.warning.table_pending_reviewBody':
    'Montra has not yet checked this year’s limits table. Treat the limits as provisional.',
  'taxSaver.warning.pending_sources': 'Amounts waiting for you',
  'taxSaver.warning.pending_sourcesBody':
    'Confirm each amount pulled from Loans and Investments before it counts.',
  'taxSaver.warning.investments_not_connected': 'Investments are not pulled yet',
  'taxSaver.warning.investments_not_connectedBody':
    'PPF, ELSS and NPS contributions are not pulled from Investments yet. Enter them by hand.',
  'taxSaver.warning.non_inr_sources_skipped': 'Some amounts are not counted',
  'taxSaver.warning.non_inr_sources_skippedBody':
    'Loans or holdings in another currency are not counted: the Tax Saver tracks Indian rupees only.',

  // Category bars
  'taxSaver.bar.label': '{category} against its limit',
  'taxSaver.bar.countedOf': '{counted} of {limit} counted',
  'taxSaver.bar.remaining': '{amount} room left',
  'taxSaver.bar.full': 'Limit reached',
  'taxSaver.bar.excess': '{amount} over the limit, not counted',
  'taxSaver.bar.tracked': '{amount} tracked (no limit)',
  'taxSaver.bar.total': '{amount} in total',
  'taxSaver.bar.within': 'Counted inside {other}.',
  'taxSaver.bar.senior': 'Senior-citizen limit',
  'taxSaver.breakdown.entered': 'Entered',
  'taxSaver.breakdown.pulled': 'Pulled',
  'taxSaver.breakdown.included': 'Counted inside',
  'taxSaver.breakdown.donation50': '50 % eligible',
  'taxSaver.breakdown.donation100': '100 % eligible',
  'taxSaver.breakdown.checkupSelf': 'Check-ups: you and family',
  'taxSaver.breakdown.checkupParents': 'Check-ups: parents',
  'taxSaver.breakdown.entries': 'Entries',
  'taxSaver.explain.how': 'How is {figure} calculated?',
  'taxSaver.explain.formula': 'Formula',
  'taxSaver.explain.inputs': 'Inputs',
  'taxSaver.explain.equals': 'equals',
  'taxSaver.explain.result': 'Counted',
  'taxSaver.explain.rounding': 'Rounding',
  'taxSaver.explain.roundingNone': 'None (exact paise)',
  'taxSaver.explain.yes': 'Yes',
  'taxSaver.explain.input.entered': 'Your entries',
  'taxSaver.explain.input.pulled': 'Confirmed pulled amounts',
  'taxSaver.explain.input.included': 'Amounts counted inside',
  'taxSaver.explain.input.limit': 'Limit',
  'taxSaver.explain.input.senior_variant': 'Senior-citizen limit',

  // Pulled sources
  'taxSaver.sources.title': 'Pulled from Loans and Investments',
  'taxSaver.sources.description':
    'Amounts paid this financial year. Each counts only after you confirm it, and stays live until you lock the year.',
  'taxSaver.sources.snapshot':
    'The snapshot taken when this year was locked. Unlock the year to use live amounts again.',
  'taxSaver.sources.pendingTitle': 'Confirm before they count',
  'taxSaver.sources.pending': {
    one: '{count} pulled amount is waiting for you to confirm or ignore it.',
    other: '{count} pulled amounts are waiting for you to confirm or ignore them.',
  },
  'taxSaver.sources.empty': 'Nothing to pull for this year yet.',
  'taxSaver.sources.emptyNoLoans':
    'Nothing to pull. Home and education loans, and PPF, ELSS and NPS holdings appear here.',
  'taxSaver.sources.linesFor': 'Amounts from {name}',
  'taxSaver.sources.line': '{part} → {category}',
  'taxSaver.sources.noLines': 'Nothing paid in this financial year.',
  'taxSaver.sources.notInr':
    'Not counted: this is in {currency}, and the Tax Saver tracks rupees only.',
  'taxSaver.sources.countIn': 'Where {name} counts',
  'taxSaver.sources.confirm': 'Confirm',
  'taxSaver.sources.confirmNamed': 'Confirm {name}',
  'taxSaver.sources.ignore': 'Ignore',
  'taxSaver.sources.ignoreNamed': 'Ignore {name}',
  'taxSaver.source.kind.loan': 'Loan',
  'taxSaver.source.kind.investment': 'Investment',
  'taxSaver.source.detail.home': 'Home loan',
  'taxSaver.source.detail.education': 'Education loan',
  'taxSaver.source.detail.ppf': 'PPF',
  'taxSaver.source.detail.elss': 'ELSS',
  'taxSaver.source.detail.nps': 'NPS',
  'taxSaver.source.hint.confirm_only_if_elssDetail': 'Mutual fund',
  'taxSaver.source.hint.confirm_only_if_elss':
    'Mutual fund: confirm only if this is an ELSS (tax-saving) fund; otherwise ignore it.',
  'taxSaver.source.status.pending': 'Waiting for you',
  'taxSaver.source.status.confirmed': 'Counted',
  'taxSaver.source.status.ignored': 'Ignored',
  'taxSaver.source.status.notCounted': 'Not counted',
  'taxSaver.source.part.interest_paid': 'Interest paid',
  'taxSaver.source.part.principal_paid': 'Principal paid',
  'taxSaver.source.part.contribution': 'Contributions',

  // Senior choices and lock
  'taxSaver.senior.legend': 'Senior citizens this year',
  'taxSaver.senior.self': 'I am a senior citizen',
  'taxSaver.senior.selfHelp':
    'Uses the senior-citizen limits for your own and your family’s health insurance and for savings interest.',
  'taxSaver.senior.parents': 'A parent is a senior citizen',
  'taxSaver.senior.parentsHelp':
    'Uses the senior-citizen limit for your parents’ health insurance.',
  'taxSaver.senior.save': 'Save choices',
  'taxSaver.senior.saved': 'Choices saved',
  'taxSaver.lock.heading': 'Lock the year',
  'taxSaver.lock.help':
    'Locking takes a snapshot of the pulled amounts and stops changes to entries. You can still attach proofs.',
  'taxSaver.lock.lock': 'Lock this year',
  'taxSaver.lock.locked': 'Year locked',
  'taxSaver.lock.lockedOn': 'Snapshot taken {date}',
  'taxSaver.lock.lockedHelp':
    'Entries can’t be added, changed or removed. You can still attach proofs.',
  'taxSaver.lock.unlock': 'Unlock',
  'taxSaver.lock.unlocked': 'Year unlocked',
  'taxSaver.lock.confirmTitle': 'Unlock FY {fy}?',
  'taxSaver.lock.confirmBody':
    'The snapshot is dropped and the pulled amounts follow Loans and Investments again. Entries can be changed again.',
  'taxSaver.lock.confirm': 'Unlock and drop the snapshot',

  // Settings
  'taxSaver.settings.title': 'Tax Saver settings',
  'taxSaver.settings.loading': 'Loading your settings…',
  'taxSaver.settings.error': 'We couldn’t load your settings',
  'taxSaver.settings.reminders': 'Remind me to gather proofs',
  'taxSaver.settings.remindersHelp':
    'One notification in December and one in January. It never contains amounts.',
  'taxSaver.settings.pinned': 'Keep on the dashboard all year',
  'taxSaver.settings.pinnedHelp': 'Otherwise the dashboard shows it from January to March only.',
  'taxSaver.settings.save': 'Save settings',
  'taxSaver.settings.saved': 'Settings saved',

  // Entries
  'taxSaver.entries.title': 'Entries',
  'taxSaver.entries.loading': 'Loading entries…',
  'taxSaver.entries.error': 'We couldn’t load the entries',
  'taxSaver.entries.empty': 'No entries here',
  'taxSaver.entries.emptyBody': 'Add one by hand or from a transaction, with its proof.',
  'taxSaver.entries.emptyLocked': 'This year is locked, so no entries can be added.',
  'taxSaver.entries.showRemoved': 'Show removed entries',
  'taxSaver.entries.lockedTitle': 'This year is locked',
  'taxSaver.entries.lockedNote':
    'Entries can’t be added, changed or removed until you unlock the year. You can still attach proofs.',
  'taxSaver.entry.title': 'Entry',
  'taxSaver.entry.add': 'Add entry',
  'taxSaver.entry.addSubmit': 'Add entry',
  'taxSaver.entry.added': 'Entry added',
  'taxSaver.entry.newTitle': 'Add a Tax Saver entry',
  'taxSaver.entry.newDescription':
    'By hand, or from one of your transactions. Never enter a PAN, Aadhaar or a full policy or account number.',
  'taxSaver.entry.editTitle': 'Edit entry',
  'taxSaver.entry.edit': 'Edit',
  'taxSaver.entry.editNamed': 'Edit {name}',
  'taxSaver.entry.save': 'Save changes',
  'taxSaver.entry.saved': 'Entry saved',
  'taxSaver.entry.cannotEdit': 'This entry can’t be changed',
  'taxSaver.entry.remove': 'Remove',
  'taxSaver.entry.removeNamed': 'Remove {name}',
  'taxSaver.entry.removeTitle': 'Remove this entry?',
  'taxSaver.entry.removeBody':
    '“{name}” stops counting. It is kept as history, with its proofs, and can’t be changed again.',
  'taxSaver.entry.removed': 'Entry removed',
  'taxSaver.entry.removedBadge': 'Removed',
  'taxSaver.entry.removedOn': 'Removed {date}',
  'taxSaver.entry.fromTransaction': 'From a transaction',
  'taxSaver.entry.openTransaction': 'Open the transaction',
  'taxSaver.entry.refShort': 'Ref. ending {last4}',
  'taxSaver.entry.loading': 'Loading the entry…',
  'taxSaver.entry.error': 'We couldn’t load this entry',
  'taxSaver.entry.detailsTitle': 'Details',
  'taxSaver.entry.amount': 'Amount',
  'taxSaver.entry.category': 'Category',
  'taxSaver.entry.date': 'Date',
  'taxSaver.entry.year': 'Financial year',

  // Entry form
  'taxSaver.form.mode': 'How to add it',
  'taxSaver.form.manual': 'By hand',
  'taxSaver.form.fromTransaction': 'From a transaction',
  'taxSaver.form.category': 'Category',
  'taxSaver.form.categoryChoose': 'Choose a category',
  'taxSaver.form.categoryRequired': 'Choose a category.',
  'taxSaver.form.transaction': 'Transaction',
  'taxSaver.form.transactionNone': 'No transaction chosen yet.',
  'taxSaver.form.transactionRequired': 'Choose a transaction.',
  'taxSaver.form.transactionLoading': 'Loading the transaction…',
  'taxSaver.form.transactionUnavailable': 'This transaction can’t be shown.',
  'taxSaver.form.chooseTransaction': 'Choose a transaction',
  'taxSaver.form.changeTransaction': 'Choose another transaction',
  'taxSaver.form.transactionHelp':
    'A posted rupee transaction dated in this financial year: money out (money in for savings interest). A transaction backs one entry.',
  'taxSaver.form.pickTitle': 'Choose a transaction',
  'taxSaver.form.pickBody': 'Your rupee transactions in FY {fy}.',
  'taxSaver.form.pickConfirm': 'Use this transaction',
  'taxSaver.form.description': 'Description',
  'taxSaver.form.descriptionHelp': 'What it is, like “Health insurance premium”.',
  'taxSaver.form.descriptionFromTx': 'Leave it to use the transaction’s description.',
  'taxSaver.form.descriptionRequired': 'Describe what it is.',
  'taxSaver.form.amount': 'Amount',
  'taxSaver.form.amountFromTx': 'Defaults to the transaction’s amount; it can’t be more.',
  'taxSaver.form.date': 'Date',
  'taxSaver.form.dateHelp': 'Between {from} and {to}.',
  'taxSaver.form.dateInYear': 'Choose a date in this financial year.',
  'taxSaver.form.dateFromTx': 'Date: the transaction’s date.',
  'taxSaver.form.checkupFor': 'Who it was for',
  'taxSaver.form.checkupRequired': 'Say who the check-up was for.',
  'taxSaver.form.eligibility': 'Eligibility you choose',
  'taxSaver.form.eligibilityHelp':
    'Montra records your choice; it does not work out a qualifying amount.',
  'taxSaver.form.eligibilityRequired': 'Choose 50 % or 100 %.',
  'taxSaver.form.reference': 'Reference (last 4 characters)',
  'taxSaver.form.referenceHelp':
    'Only the last 4 letters or digits of a policy or receipt number. Never the full number.',
  'taxSaver.form.notes': 'Notes',
  'taxSaver.form.notesHelp': 'Never a PAN, Aadhaar, card, account or policy number.',
  'taxSaver.form.proofs': 'Proofs',
  'taxSaver.form.proofAdd': 'Add a proof',
  'taxSaver.form.proofRemove': 'Don’t attach {name}',
  'taxSaver.form.fixErrors': 'Check the highlighted fields.',
  'taxSaver.checkupFor.self_family': 'You and family',
  'taxSaver.checkupFor.parents': 'Parents',
  'taxSaver.eligibility.50': '50 % eligible',
  'taxSaver.eligibility.100': '100 % eligible',

  // Proofs
  'taxSaver.proof.title': 'Proofs',
  'taxSaver.proof.description':
    'Receipts, certificates and agreements, stored privately. They count toward your storage.',
  'taxSaver.proof.heading': { one: '{count} proof', other: '{count} proofs' },
  'taxSaver.proof.none': 'No proof attached yet.',
  'taxSaver.proof.attach': 'Attach a proof',
  'taxSaver.proof.attached': 'Proof attached',
  'taxSaver.proof.detached': 'Proof removed from the entry',
  'taxSaver.proof.detachNamed': 'Remove {name} from this entry',
  'taxSaver.proof.openNamed': 'Open {name}',
  'taxSaver.proof.unnamed': 'Proof {number}',
  'taxSaver.proof.openFailed': 'We couldn’t open this proof',
  'taxSaver.proof.uploading': 'Uploading…',
  'taxSaver.proof.help':
    'A photo (JPEG, PNG, WebP or HEIC) or a PDF, up to 15 MB. Photos lose their location and other details before upload.',
  'taxSaver.proof.type': 'Choose a photo (JPEG, PNG, WebP or HEIC) or a PDF.',

  // Documents (rent receipts, proof packs)
  'taxSaver.documents.title': 'Documents',
  'taxSaver.documents.description': 'Private PDFs that expire. Download them while they last.',
  'taxSaver.documents.listTitle': 'Your documents',
  'taxSaver.documents.loading': 'Loading your documents…',
  'taxSaver.documents.error': 'We couldn’t load your documents',
  'taxSaver.documents.none': 'No documents for this year yet.',
  'taxSaver.documents.kind.rent_receipts': 'Rent receipts',
  'taxSaver.documents.kind.proof_pack': 'Proof pack',
  'taxSaver.documents.item': '{kind}, made {date}',
  'taxSaver.documents.receipts': { one: '{count} receipt', other: '{count} receipts' },
  'taxSaver.documents.expires': 'available until {date}',
  'taxSaver.documents.expired': 'Expired. Make a new one.',
  'taxSaver.documents.downloadPdf': 'Download PDF',
  'taxSaver.documents.downloadPdfNamed': 'Download PDF: {name}',
  'taxSaver.documents.downloadCsv': 'Download CSV',
  'taxSaver.documents.downloadCsvNamed': 'Download CSV: {name}',
  'taxSaver.documents.downloadFailed': 'We couldn’t download this file',

  // Rent receipts
  'taxSaver.rent.title': 'Rent receipts',
  'taxSaver.rent.link': 'Make rent receipts',
  'taxSaver.rent.linkHelp': 'A PDF with one receipt per month or quarter.',
  'taxSaver.rent.formTitle': 'Make rent receipts',
  'taxSaver.rent.description':
    'Rent is tracked only: Montra prints receipts and never computes an HRA exemption.',
  'taxSaver.rent.tenant': 'Tenant’s name',
  'taxSaver.rent.tenantRequired': 'Enter the tenant’s name.',
  'taxSaver.rent.landlord': 'Landlord’s name',
  'taxSaver.rent.landlordRequired': 'Enter the landlord’s name.',
  'taxSaver.rent.property': 'Property address',
  'taxSaver.rent.propertyHelp': 'As you want it printed on the receipts.',
  'taxSaver.rent.propertyRequired': 'Enter the property’s address.',
  'taxSaver.rent.monthlyRent': 'Monthly rent',
  'taxSaver.rent.from': 'From month',
  'taxSaver.rent.to': 'To month',
  'taxSaver.rent.toAfterFrom': 'Choose a month on or after the first one.',
  'taxSaver.rent.frequency': 'One receipt per',
  'taxSaver.rent.frequency.monthly': 'Month',
  'taxSaver.rent.frequency.quarterly': 'Quarter',
  'taxSaver.rent.panTitle': 'The landlord’s PAN line is left blank',
  'taxSaver.rent.panBody':
    'Each receipt prints a blank “Landlord PAN” line for you to fill in by hand. Montra never asks for or stores a PAN.',
  'taxSaver.rent.submit': 'Make receipts',
  'taxSaver.rent.made': {
    one: '{count} rent receipt is ready',
    other: '{count} rent receipts are ready',
  },
  'taxSaver.rent.download': 'Download receipts (PDF)',
  'taxSaver.rent.madeTitle': 'Rent receipts you made',
  'taxSaver.rent.none': 'No rent receipts for this year yet.',

  // Proof pack
  'taxSaver.pack.title': 'Proof pack',
  'taxSaver.pack.link': 'Export a proof pack',
  'taxSaver.pack.linkHelp': 'A PDF and a CSV for your employer’s investment declaration.',
  'taxSaver.pack.formTitle': 'Export a proof pack',
  'taxSaver.pack.description':
    'Every entry and confirmed pulled amount of the year, by section, as a PDF and a CSV. Totals are what you recorded, not a tax computation.',
  'taxSaver.pack.includeProofs': 'Include the proof files',
  'taxSaver.pack.includeProofsHelp':
    'Pictures become pages and PDFs are attached inside. A pack can hold up to 40 MB of proofs.',
  'taxSaver.pack.submit': 'Export proof pack',
  'taxSaver.pack.made': 'Your proof pack is ready',

  // Errors
  'taxSaver.errors.notFound': 'This was not found. It may have been removed.',
  'taxSaver.errors.expired': 'This document has expired. Make it again.',
  'taxSaver.errors.changedElsewhere':
    'This changed somewhere else, so we reloaded it. Check it and try again.',
  'taxSaver.errors.tax_year_locked':
    'This financial year is locked. Unlock it to change its entries.',
  'taxSaver.errors.tax_year_not_locked': 'This financial year is not locked.',
  'taxSaver.errors.unlock_not_confirmed':
    'Confirm that the snapshot is dropped before unlocking the year.',
  'taxSaver.errors.tax_year_not_supported':
    'Montra has no limits table for this financial year yet.',
  'taxSaver.errors.date_outside_year': 'Choose a date in this financial year.',
  'taxSaver.errors.date_outside_yearRange': 'Choose a date between {from} and {to}.',
  'taxSaver.errors.entry_removed':
    'This entry was removed. It is kept as history and can’t change.',
  'taxSaver.errors.transaction_not_usable':
    'This transaction can’t back an entry: choose a posted rupee transaction in this financial year.',
  'taxSaver.errors.transaction_already_used':
    'This transaction already backs another Tax Saver entry.',
  'taxSaver.errors.currency_not_inr': 'The Tax Saver tracks Indian rupees only.',
  'taxSaver.errors.amount_exceeds_transaction': 'The amount can’t be more than the transaction’s.',
  'taxSaver.errors.proof_not_ready':
    'This file isn’t ready yet. Wait for the upload, then attach it.',
  'taxSaver.errors.proof_already_attached': 'This file is already attached to the entry.',
  'taxSaver.errors.record_limit_reached': {
    one: 'You can keep up to {count} entry per financial year. Remove ones you no longer need.',
    other: 'You can keep up to {count} entries per financial year. Remove ones you no longer need.',
  },
  'taxSaver.errors.record_limit_reached_proofs': {
    one: 'An entry can have up to {count} proof.',
    other: 'An entry can have up to {count} proofs.',
  },
  'taxSaver.errors.limitGeneric': 'You’ve reached a fair-use limit.',
  'taxSaver.errors.tax_year_empty':
    'Add an entry or confirm a pulled amount before exporting a proof pack.',
  'taxSaver.errors.tax_pack_no_proofs':
    'No entry has a proof yet. Attach proofs, or export without them.',
  'taxSaver.errors.tax_pack_too_large':
    'The proofs are too large for one pack (40 MB). Export it without proofs.',
  'taxSaver.errors.tax_amount_too_large': 'These amounts are too large to add up.',
  'taxSaver.errors.masked_only':
    'Keep only the last 4 letters or digits of the reference, never the full number.',
  'taxSaver.errors.contains_secret':
    'Remove the PAN, Aadhaar, card, account or policy number. Montra never stores them.',
  'taxSaver.errors.location':
    'This photo records where it was taken. Take a screenshot of it or save it as a PDF, then try again.',
} as const satisfies Record<string, Message>;

export default messages;
