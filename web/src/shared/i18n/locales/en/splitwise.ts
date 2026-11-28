import type { Message } from '../../types';

/** English `splitwise` messages (source of truth for their keys). */
const messages = {
  // Import from Splitwise (WAVE3_FEATURES §7)
  'splitwise.title': 'Import from Splitwise',
  'splitwise.intro':
    'Bring a Splitwise group’s history into this group. Upload the group’s export, match each Splitwise name to a member, check that every balance matches the file exactly, then import. You can undo an import until someone changes one of its records.',
  'splitwise.introMember':
    'Imports from Splitwise into this group. Only group admins can import or undo.',
  'splitwise.new': 'New import',
  'splitwise.backToGroup': 'Back to the group',
  'splitwise.backToHistory': 'Back to import history',
  'splitwise.adminsOnly': 'Only group admins can import from Splitwise.',
  'splitwise.archivedTitle': 'This group is archived',
  'splitwise.archivedBody':
    'Restore the group to import from Splitwise. The history stays visible.',
  'splitwise.backToGroups': 'Back to groups',
  'splitwise.groupLoading': 'Loading the group…',
  'splitwise.groupError': 'We couldn’t load the group',
  'splitwise.groupNotFound': 'Group not found',
  'splitwise.groupNotFoundBody': 'It may have been deleted, or you’re no longer a member.',
  'splitwise.you': 'You',
  'splitwise.someone': 'Someone',

  'splitwise.status.draft': 'Draft',
  'splitwise.status.imported': 'Imported',
  'splitwise.status.undone': 'Undone',
  'splitwise.status.discarded': 'Discarded',

  'splitwise.history.title': 'Import history',
  'splitwise.history.description': 'Every Splitwise import into this group, newest first.',
  'splitwise.history.loading': 'Loading imports…',
  'splitwise.history.error': 'We couldn’t load the imports',
  'splitwise.history.empty': 'No imports yet',
  'splitwise.history.emptyBody':
    'Export the group from Splitwise as a spreadsheet (CSV) and upload it here.',
  'splitwise.history.emptyMemberBody': 'When a group admin imports from Splitwise, it shows here.',
  'splitwise.history.unnamed': 'Splitwise export',
  'splitwise.history.counts':
    'Expenses: {expenses} · Payments: {payments} · Skipped rows: {skipped}',
  'splitwise.history.importedCount': {
    one: '{count} record imported',
    other: '{count} records imported',
  },
  'splitwise.history.started': 'Started {date} by {name}',
  'splitwise.history.importedAt': 'Imported {date}',
  'splitwise.history.undoneAt': 'Undone {date}',
  'splitwise.history.continue': 'Continue',
  'splitwise.history.continueNamed': 'Continue the import of {name}',
  'splitwise.history.view': 'View',
  'splitwise.history.viewNamed': 'View the import of {name}',

  'splitwise.steps.label': 'Import steps',
  'splitwise.steps.position': 'Step {number} of {total}:',
  'splitwise.steps.done': '(done)',
  'splitwise.steps.upload': 'Upload',
  'splitwise.steps.members': 'Match members',
  'splitwise.steps.rates': 'Rates',
  'splitwise.steps.preview': 'Check and import',

  'splitwise.file.title': 'Upload the Splitwise export',
  'splitwise.file.description': 'A Splitwise group export in CSV format.',
  'splitwise.file.how1': 'In Splitwise, open the group and choose “Export as spreadsheet”.',
  'splitwise.file.how2': 'Save the CSV file without changing it.',
  'splitwise.file.how3': 'Upload it here. Nothing is imported until you confirm.',
  'splitwise.file.label': 'Splitwise export (CSV)',
  'splitwise.file.help': 'CSV only, up to {max} MB.',
  'splitwise.file.privacy':
    'Only you can see the uploaded file. It’s checked for malware before it’s read.',
  'splitwise.file.required': 'Choose the CSV file to upload.',
  'splitwise.file.type': 'Choose a .csv file exported from Splitwise.',
  'splitwise.file.empty': 'This file is empty.',
  'splitwise.file.tooLarge': 'The file is larger than {max} MB.',
  'splitwise.file.submit': 'Upload and read',
  'splitwise.file.checkAgain': 'Check again',
  'splitwise.file.cancelUpload': 'Cancel upload',
  'splitwise.file.cancelled': 'Upload cancelled.',
  'splitwise.file.failed': 'The upload didn’t finish. Check your connection and try again.',
  'splitwise.file.uploading': 'Uploading the file…',
  'splitwise.file.reading': 'Reading the export…',
  'splitwise.file.read': 'The export was read. Now match the members.',
  'splitwise.file.scanPendingTitle': 'Still checking the file',
  'splitwise.file.scanPendingBody':
    'We check every file for malware before reading it. We’ll try again in a moment, or you can check again yourself.',
  'splitwise.file.problem.generic':
    'This file can’t be imported. Export the group again from Splitwise.',
  'splitwise.file.problem.empty': 'The file is empty, or it has no header row.',
  'splitwise.file.problem.malformed':
    'The file can’t be read as a Splitwise export. Export the group again as CSV and upload it without editing.',
  'splitwise.file.problem.not_splitwise':
    'This isn’t a Splitwise group export. The header must be Date, Description, Category, Cost, Currency and then one column per member.',
  'splitwise.file.problem.too_large':
    'The file is too large. Splitwise exports may be at most 10 MB.',
  'splitwise.file.problem.too_many_rows': 'The file has too many rows. Export a shorter period.',
  'splitwise.file.problem.too_many_rowsMax': {
    one: 'The file has too many rows (at most {count}). Export a shorter period.',
    other: 'The file has too many rows (at most {count}). Export a shorter period.',
  },
  'splitwise.file.problem.too_many_columns': 'The file has too many member columns.',
  'splitwise.file.problem.too_many_columnsMax': {
    one: 'The file has too many member columns (at most {count} member).',
    other: 'The file has too many member columns (at most {count} members).',
  },
  'splitwise.file.problem.cell_too_long': 'A cell in the file is too long to read.',
  'splitwise.file.problem.duplicate_member': 'Two member columns have the same name.',
  'splitwise.file.problem.duplicate_memberNamed': 'Two member columns are both called “{name}”.',
  'splitwise.file.problem.no_total_row':
    'The file has no “Total balance” row. Export the whole group from Splitwise (Export as spreadsheet).',

  'splitwise.wizard.loading': 'Loading the import…',
  'splitwise.wizard.error': 'We couldn’t load this import',
  'splitwise.wizard.notFound': 'Import not found',
  'splitwise.wizard.notFoundBody': 'It may belong to another group, or the link is wrong.',
  'splitwise.wizard.file': 'File: {name}',
  'splitwise.wizard.reloaded': 'We loaded the latest version',

  'splitwise.members.title': 'Match each Splitwise name to a member',
  'splitwise.members.description':
    'Each name in the file must be one current member of this group. Members whose name is exactly the same are already chosen.',
  'splitwise.members.selectLabel': 'Group member for “{name}”',
  'splitwise.members.placeholder': 'Not matched yet',
  'splitwise.members.suggested': 'Suggested',
  'splitwise.members.suggestedHelp': 'Suggested because the names are exactly the same.',
  'splitwise.members.duplicate': '{member} already stands for “{name}”. Choose someone else.',
  'splitwise.members.fixDuplicates': 'A member can stand for only one Splitwise name.',
  'splitwise.members.unmappedTitle': {
    one: '{count} name isn’t matched yet',
    other: '{count} names aren’t matched yet',
  },
  'splitwise.members.unmappedNames': 'Not matched: {names}.',
  'splitwise.members.inviteFirst':
    'If someone isn’t in this group yet, invite them first. Once they join, come back and match them here.',
  'splitwise.members.inviteLink': 'Invite people to the group',
  'splitwise.members.mapAll': 'Match every name to a member to continue.',
  'splitwise.members.save': 'Save and continue',

  'splitwise.rates.title': 'Exchange rates',
  'splitwise.rates.description':
    'Some rows are in another currency than the group’s. Enter one rate for each currency.',
  'splitwise.rates.disclosureTitle': 'How the rate is used',
  'splitwise.rates.disclosure':
    'Each converted record keeps its original amount and shows the rate you enter here. Its {currency} amount is worked out from that rate.',
  'splitwise.rates.label': 'Rate: 1 {from} in {to}',
  'splitwise.rates.help': 'How many {to} one {from} is worth, for example 83.25.',
  'splitwise.rates.issue.empty': 'Enter a rate.',
  'splitwise.rates.issue.format': 'Enter the rate as a number, for example 83.25.',
  'splitwise.rates.issue.precision': 'Use at most 12 digits after the decimal point.',
  'splitwise.rates.issue.zero': 'The rate must be more than zero.',
  'splitwise.rates.issue.ambiguous':
    'We can’t tell which mark is the decimal point. Type the rate without thousands separators.',
  'splitwise.rates.save': 'Save and continue',

  'splitwise.preview.title': 'What will be imported',
  'splitwise.preview.description':
    'Expenses keep their dates from the file. Payments become confirmed settlements marked as imported.',
  'splitwise.preview.expenses': 'Expenses',
  'splitwise.preview.netExpenses': 'Net entries',
  'splitwise.preview.netHelp':
    'Rows with several payers become one entry labelled “imported (net)” that keeps every balance. The full cost goes in its notes.',
  'splitwise.preview.payments': 'Payments',
  'splitwise.preview.alreadyImported': 'Rows already imported',
  'splitwise.preview.skipped': 'Rows skipped',
  'splitwise.preview.dates': 'Dates',
  'splitwise.preview.noDates': 'No dated rows',
  'splitwise.preview.currencies': 'Currencies',
  'splitwise.preview.none': 'None',
  'splitwise.preview.groupCurrency': 'Group currency',
  'splitwise.preview.duplicateTitle': 'This file was already imported',
  'splitwise.preview.duplicateBody':
    'The same file was imported into this group before, so nothing new would be imported.',
  'splitwise.preview.duplicateLink': 'Open the earlier import',

  'splitwise.check.title': 'Balances check',
  'splitwise.check.description':
    'Each member’s balance rebuilt from the rows, against the file’s “Total balance” row. They must all be equal to import.',
  'splitwise.check.balancedTitle': 'Every balance matches the file',
  'splitwise.check.balancedBody':
    'After the import, each member’s balance from these records equals the file’s Total balance row exactly.',
  'splitwise.check.unbalancedTitle': 'Some balances don’t match the file',
  'splitwise.check.unbalancedBody':
    'The rows don’t add up to the file’s Total balance row, so this file can’t be imported. Export the group again from Splitwise and upload the new file.',
  'splitwise.check.empty': 'There are no balances to check.',
  'splitwise.check.caption': 'Balances in {currency}',
  'splitwise.check.allMatch': 'All match',
  'splitwise.check.someDiffer': 'Some differ',
  'splitwise.check.missingTotal':
    'The file has rows in {currency} but no Total balance row for it.',
  'splitwise.check.name': 'Splitwise name',
  'splitwise.check.imported': 'Rebuilt from rows',
  'splitwise.check.fileTotal': 'File’s Total balance',
  'splitwise.check.difference': 'Difference',
  'splitwise.check.result': 'Result',
  'splitwise.check.match': 'Matches',
  'splitwise.check.mismatch': 'Doesn’t match',

  'splitwise.change.title': 'Change to group balances',
  'splitwise.change.description':
    'How each member’s group balance changes once imported. Positive: they’ll be owed more.',
  'splitwise.change.caption': 'Change to each balance, in {currency}',
  'splitwise.change.member': 'Member',
  'splitwise.change.change': 'Change',
  'splitwise.change.asNamed': 'In the file: {name}',
  'splitwise.change.empty': 'No balance changes.',

  'splitwise.skipped.title': { one: '{count} row skipped', other: '{count} rows skipped' },
  'splitwise.skipped.description': 'These rows won’t be imported.',
  'splitwise.skipped.caption': 'Skipped rows',
  'splitwise.skipped.line': 'Line',
  'splitwise.skipped.row': 'Row',
  'splitwise.skipped.reason': 'Reason',
  'splitwise.skipped.noDescription': 'No description',
  'splitwise.skipped.more': {
    one: 'Showing {shown} of {count} skipped row.',
    other: 'Showing {shown} of {count} skipped rows.',
  },
  'splitwise.skip.zero_row': 'Every amount is zero',
  'splitwise.skip.unknown_currency': 'Unknown currency',
  'splitwise.skip.invalid_date': 'The date can’t be read',
  'splitwise.skip.invalid_amount': 'An amount can’t be read',
  'splitwise.skip.unbalanced': 'The members’ amounts don’t add up to zero',
  'splitwise.skip.payment_shape': 'A payment must be from one person to one other person',
  'splitwise.skip.malformed_row': 'The row can’t be read',
  'splitwise.skip.converted_too_small': 'Too small once converted at the rate',
  'splitwise.skip.other': 'Can’t be imported',

  'splitwise.blocker.title': 'You can’t import yet',
  'splitwise.blocker.not_admin': 'Only group admins can import.',
  'splitwise.blocker.group_archived': 'The group is archived. Restore it first.',
  'splitwise.blocker.already_imported': 'This file was already imported into the group.',
  'splitwise.blocker.members_unmapped': 'Some Splitwise names aren’t matched to a member yet.',
  'splitwise.blocker.members_unmappedNamed': 'Match these names to a member first: {names}.',
  'splitwise.blocker.rate_required': 'Enter a rate for each currency other than the group’s.',
  'splitwise.blocker.rate_requiredNamed': 'Enter a rate for: {currencies}.',
  'splitwise.blocker.totals_mismatch': 'The balances don’t match the file’s Total balance row.',
  'splitwise.blocker.nothing_to_import': 'Every row was already imported or skipped.',
  'splitwise.blocker.other': 'Something else needs to change first.',

  'splitwise.confirm.title': 'Import',
  'splitwise.confirm.description':
    'Everything is imported together, or nothing is. Members get one activity entry, not one per row.',
  'splitwise.confirm.button': { one: 'Import {count} record', other: 'Import {count} records' },
  'splitwise.confirm.progress': {
    one: 'Importing {count} record…',
    other: 'Importing {count} records…',
  },
  'splitwise.confirm.done': {
    one: 'Imported {count} record from Splitwise',
    other: 'Imported {count} records from Splitwise',
  },

  'splitwise.discard.button': 'Discard draft',
  'splitwise.discard.title': 'Discard this draft?',
  'splitwise.discard.body': 'Nothing was imported. You can upload the file again later.',
  'splitwise.discard.confirm': 'Discard draft',
  'splitwise.discard.done': 'Draft discarded',

  'splitwise.result.importedTitle': {
    one: 'Imported {count} record',
    other: 'Imported {count} records',
  },
  'splitwise.result.importedBody':
    'The group’s balances now include the Splitwise history. Imported records are marked “Imported from Splitwise”.',
  'splitwise.result.undoneTitle': 'This import was undone',
  'splitwise.result.undoneBody':
    'Every record it added was removed. The group is as it was before.',
  'splitwise.result.discardedTitle': 'This draft was discarded',
  'splitwise.result.draftTitle': 'Draft import',
  'splitwise.result.draftReadOnly': 'Only group admins can continue this import.',
  'splitwise.result.otherTitle': 'Splitwise import',
  'splitwise.result.file': 'File',
  'splitwise.result.status': 'Status',
  'splitwise.result.records': 'Records imported',
  'splitwise.result.importedAt': 'Imported',
  'splitwise.result.undoneAt': 'Undone',
  'splitwise.result.when': '{date} by {name}',
  'splitwise.result.parser': 'Reader version',
  'splitwise.result.balances': 'See balances',
  'splitwise.result.expenses': 'See expenses',
  'splitwise.result.group': 'Open the group',
  'splitwise.result.details': 'What was in the file',

  'splitwise.undo.button': 'Undo import',
  'splitwise.undo.buttonNamed': 'Undo the import of {name}',
  'splitwise.undo.title': 'Undo this import?',
  'splitwise.undo.body': {
    one: 'The {count} record this import added is removed, and balances go back to what they were. History is kept.',
    other:
      'The {count} records this import added are removed, and balances go back to what they were. History is kept.',
  },
  'splitwise.undo.confirm': 'Undo import',
  'splitwise.undo.done': {
    one: 'Import undone ({count} record)',
    other: 'Import undone ({count} records)',
  },
  'splitwise.undo.unavailableTitle': 'Undo isn’t available',
  'splitwise.undo.blocked': 'Undo isn’t available: {reason}',
  'splitwise.undoBlocked.expense_changed': 'a member changed an imported expense.',
  'splitwise.undoBlocked.settlement_changed': 'a member changed an imported payment.',
  'splitwise.undoBlocked.commented': 'a member commented on an imported record.',
  'splitwise.undoBlocked.disputed': 'a member disputed an imported record.',
  'splitwise.undoBlocked.personal_record':
    'a member linked an imported record to their own account.',
  'splitwise.undoBlocked.other': 'a member changed an imported record.',

  'splitwise.errors.splitwise_members_unmapped': {
    one: 'Match this name to a member first (invite them if they aren’t in the group): {names}.',
    other: 'Match these names to members first (invite anyone who isn’t in the group): {names}.',
  },
  'splitwise.errors.splitwise_members_unmappedGeneric':
    'Match every Splitwise name to a member first. Invite anyone who isn’t in the group yet.',
  'splitwise.errors.splitwise_rate_required': 'Enter a rate for: {currencies}.',
  'splitwise.errors.splitwise_rate_requiredGeneric':
    'Enter a rate for each currency other than the group’s.',
  'splitwise.errors.splitwise_totals_mismatch':
    'The rebuilt balances don’t match the file’s Total balance row, so nothing was imported.',
  'splitwise.errors.splitwise_nothing_to_import':
    'Every row of this file was already imported or skipped.',
  'splitwise.errors.splitwise_file_already_imported':
    'This file was already imported into the group. Nothing new to import.',
  'splitwise.errors.splitwise_rows_already_imported':
    'Some of these rows were imported meanwhile. We loaded the import again.',
  'splitwise.errors.splitwise_import_not_draft': 'This import was already confirmed or discarded.',
  'splitwise.errors.splitwise_import_not_imported': 'Only an imported batch can be undone.',
  'splitwise.errors.splitwise_import_changed':
    'This import can no longer be undone: {reason} Edit or delete those records one by one instead.',
  'splitwise.errors.splitwise_import_changedGeneric':
    'A member changed an imported record, so this import can no longer be undone.',
  'splitwise.errors.splitwise_name_unknown':
    '“{name}” isn’t a member column of this file. Upload the file again.',
  'splitwise.errors.splitwise_member_not_active':
    'Match “{name}” to a current member of the group. Invite them first if they aren’t in it.',
  'splitwise.errors.splitwise_member_twice':
    '“{name}” and “{other}” can’t both be the same member. Choose a different member for one of them.',
  'splitwise.errors.splitwise_rate_currency':
    '{currency} isn’t a currency of this file other than the group’s.',
  'splitwise.errors.splitwise_rate_invalid': 'Enter a positive exact rate for {currency}.',
  'splitwise.errors.group_archived': 'This group is archived. Restore it to make changes.',
  'splitwise.errors.file_scan_pending': 'We’re still checking this file. Try again in a moment.',
  'splitwise.errors.file_infected':
    'This file was blocked because it contains malware. Upload a clean copy.',
  'splitwise.errors.file_scan_failed': 'We couldn’t check this file for malware. Upload it again.',
  'splitwise.errors.fileNotReady': 'The upload isn’t ready yet. Upload the file again.',
  'splitwise.errors.members':
    'Check the matches: each Splitwise name needs a different current member.',
  'splitwise.errors.rates': 'Enter a positive rate for each currency.',
  'splitwise.errors.dailyCap':
    'You’ve read the most Splitwise exports allowed in a day. Try again later.',
  'splitwise.errors.dailyCapWait':
    'You’ve read the most Splitwise exports allowed in a day. Try again in {wait}.',
  'splitwise.errors.changedElsewhere':
    'Someone changed this import while you were looking. We loaded the latest version; check it and try again.',
  'splitwise.errors.maybeStarted': 'This may already have started. Check the import history.',
  'splitwise.errors.notFound': 'This import no longer exists.',
  'splitwise.errors.forbidden': 'Only group admins can do this.',
} as const satisfies Record<string, Message>;

export default messages;
