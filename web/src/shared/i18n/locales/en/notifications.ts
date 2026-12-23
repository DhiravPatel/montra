import type { Message } from '../../types';

/** English `notifications` messages (source of truth for their keys). */
const messages = {
  // Notifications: center, bell, settings, browser notifications and unsubscribe
  'notifications.bell.label': 'Notifications',
  'notifications.bell.labelNone': 'Notifications, none unread',
  'notifications.bell.labelCount': {
    one: 'Notifications, {count} unread',
    other: 'Notifications, {count} unread',
  },
  'notifications.center.title': 'Notifications',
  'notifications.center.description':
    'Updates about your money, groups and account. Opening one marks it as read.',
  'notifications.center.loading': 'Loading notifications…',
  'notifications.center.error': 'We couldn’t load your notifications',
  'notifications.center.empty.inbox': 'You’re all caught up',
  'notifications.center.empty.inboxBody':
    'New notifications about your money, groups and account will show up here.',
  'notifications.center.empty.unread': 'No unread notifications',
  'notifications.center.empty.archived': 'Nothing archived',
  'notifications.center.empty.archivedBody':
    'Notifications you archive, and ones from categories you turned off in Montra, are kept here.',
  'notifications.center.empty.category': 'There’s nothing here about {category}.',
  'notifications.center.showing': {
    one: 'Showing {count} notification',
    other: 'Showing {count} notifications',
  },
  'notifications.center.markAllRead': 'Mark all as read',
  'notifications.center.allRead': {
    one: 'Marked {count} notification as read',
    other: 'Marked {count} notifications as read',
  },
  'notifications.center.nothingToMark': 'Everything was already read',
  'notifications.center.allReadFailed': 'We couldn’t mark your notifications as read',
  'notifications.center.settings': 'Notification settings',
  'notifications.center.view': 'Show',
  'notifications.center.view.inbox': 'Inbox',
  'notifications.center.view.unread': 'Unread',
  'notifications.center.view.archived': 'Archived',
  'notifications.center.category': 'Category',
  'notifications.center.allCategories': 'All categories',
  'notifications.item.new': 'New',
  'notifications.item.markRead': 'Mark as read',
  'notifications.item.markUnread': 'Mark as unread',
  'notifications.item.archive': 'Archive',
  'notifications.item.unarchive': 'Move to inbox',
  'notifications.item.archived': 'Notification archived',
  'notifications.item.unarchived': 'Notification moved to your inbox',
  'notifications.item.gone': 'That notification no longer exists.',
  'notifications.item.updateFailed': 'We couldn’t update that notification',
  'notifications.category.budget': 'Budgets',
  'notifications.category.bill': 'Bills',
  'notifications.category.subscription': 'Subscriptions',
  'notifications.category.recurring': 'Recurring payments',
  'notifications.category.goal': 'Goals',
  'notifications.category.think_twice': 'Think Twice',
  'notifications.category.import': 'Statement imports',
  'notifications.category.receipt': 'Receipts',
  'notifications.category.insight': 'Insights',
  'notifications.category.automation': 'Automation rules',
  'notifications.category.group': 'Groups',
  'notifications.category.settlement': 'Settle-ups',
  'notifications.category.lend_borrow': 'Lend & Borrow',
  'notifications.category.kitty': 'Kitty',
  'notifications.category.gift_register': 'Gift register',
  'notifications.category.ownership': 'Things I own',
  'notifications.category.money_map': 'Money Map',
  'notifications.category.loans': 'Loans & EMIs',
  'notifications.category.cards': 'Credit cards',
  'notifications.category.investments': 'Investments',
  'notifications.category.forecast': 'Cash-flow forecast',
  'notifications.category.tax_saver': 'Tax Saver',
  'notifications.category.insurance': 'Insurance',
  'notifications.category.renewals': 'Renewals',
  'notifications.category.health_check': 'Health check',
  'notifications.category.weekly_review': 'Weekly review',
  'notifications.category.year_in_review': 'Year in Review',
  'notifications.category.trip': 'Trips',
  'notifications.category.social': 'Friends',
  'notifications.category.community': 'Communities',
  'notifications.category.challenge': 'Challenges',
  'notifications.category.security': 'Security',
  'notifications.category.account': 'Your Montra account',
  'notifications.category.export': 'Exports and reports',
  'notifications.category.system': 'Montra updates',
  'notifications.category.other': 'Other',
  'notifications.categoryHelp.budget': 'When you get close to or go over a budget.',
  'notifications.categoryHelp.bill': 'Bills that are due soon or overdue.',
  'notifications.categoryHelp.subscription': 'Trials ending and renewals coming up.',
  'notifications.categoryHelp.recurring':
    'Scheduled payments that are due or couldn’t be recorded.',
  'notifications.categoryHelp.goal': 'Goal progress, shared goals and contribution reminders.',
  'notifications.categoryHelp.think_twice':
    'Items ready for a decision, friends’ opinions and “Worth it?” checks.',
  'notifications.categoryHelp.import': 'When a statement import finishes or needs a look.',
  'notifications.categoryHelp.receipt': 'When a receipt is ready to review.',
  'notifications.categoryHelp.insight': 'Patterns Montra notices in your spending.',
  'notifications.categoryHelp.automation':
    'A rule flagged a transaction, suggested adding one to a group, or finished applying to past transactions.',
  'notifications.categoryHelp.group': 'Activity in your groups, like new expenses and members.',
  'notifications.categoryHelp.settlement': 'Settle-ups in your groups.',
  'notifications.categoryHelp.gift_register':
    'An event in your gift register coming up, season budget alerts, and when someone shares a register with you.',
  'notifications.categoryHelp.kitty':
    'Group kitties: being added or asked to hold one, contributions to confirm, low balance, top-ups and closing.',
  'notifications.categoryHelp.lend_borrow':
    'Loans and things you share with a friend: confirmations, repayments, reminders and promise dates.',
  'notifications.categoryHelp.ownership':
    'Return windows closing, warranties and cover ending, and services due for items you track.',
  'notifications.categoryHelp.money_map':
    'Check-ins, requests for access to your Money Map, and people who named you as a trusted contact. Check-ins and access requests always reach you.',
  'notifications.categoryHelp.loans':
    'An EMI due in 3 days, an overdue EMI, and when a loan’s schedule changes.',
  'notifications.categoryHelp.cards':
    'A card payment due in 3 days, a statement ready to record, and an overdue card payment.',
  'notifications.categoryHelp.investments':
    'Deposits maturing in 30 and 7 days, and the monthly reminder to update your values if you turn it on.',
  'notifications.categoryHelp.forecast':
    'A balance that may run low in the coming days, and a planned item whose date has passed. Both are off until you turn them on in Forecast settings. Never an amount or a name.',
  'notifications.categoryHelp.tax_saver':
    'A reminder in December and January to gather your investment proofs.',
  'notifications.categoryHelp.insurance':
    'Premiums due in 30, 7 and 1 days, a policy in its grace period, and a policy ending in 30 days. Never the insurer or an amount.',
  'notifications.categoryHelp.renewals':
    'A document expires soon (on your chosen lead time), in 7 days or today, or has expired. Never its name or number.',
  'notifications.categoryHelp.health_check':
    'When your monthly health check is ready (off until you turn it on in the health check settings). Never a figure.',
  'notifications.categoryHelp.weekly_review':
    '“Your weekly review is ready”, once a week on the day and time you choose (off until you turn it on in the weekly review). Never a count or a name.',
  'notifications.categoryHelp.year_in_review':
    'When your year in review or monthly recap is ready. Never shows amounts.',
  'notifications.categoryHelp.trip': 'Trips starting, and trips that ended with open balances.',
  'notifications.categoryHelp.social': 'Friend requests.',
  'notifications.categoryHelp.community': 'Mentions, replies and membership in communities.',
  'notifications.categoryHelp.challenge': 'Milestones in challenges you joined.',
  'notifications.categoryHelp.security': 'Sign-in alerts and password or two-step changes.',
  'notifications.categoryHelp.account': 'Important notices about your Montra account.',
  'notifications.categoryHelp.export': 'When your data export or a report is ready.',
  'notifications.categoryHelp.system': 'Occasional notices about Montra itself.',
  'notifications.section.money': 'Your money',
  'notifications.section.people': 'People and groups',
  'notifications.section.account': 'Account and security',
  'notifications.section.other': 'Other',
  'notifications.channel.in_app': 'In Montra',
  'notifications.channel.email': 'Email',
  'notifications.channel.web_push': 'Browser',
  'notifications.channel.push': 'Phone app',
  'notifications.timing.immediate': 'Right away',
  'notifications.timing.followDaily': 'With your account setting (daily summary)',
  'notifications.timing.followWeekly': 'With your account setting (weekly summary)',
  'notifications.timing.daily': 'In the daily summary',
  'notifications.timing.weekly': 'In the weekly summary',
  'notifications.settings.title': 'Notification settings',
  'notifications.settings.description': 'Choose what Montra tells you about, and how.',
  'notifications.settings.center': 'Open notifications',
  'notifications.settings.accountError': 'We couldn’t load your email and quiet hours settings',
  'notifications.prefs.title': 'What you’re notified about',
  'notifications.prefs.description': 'Choose where each kind of notification reaches you.',
  'notifications.prefs.loading': 'Loading your preferences…',
  'notifications.prefs.error': 'We couldn’t load your notification preferences',
  'notifications.prefs.alwaysOn.title': 'Security and account notifications are always on',
  'notifications.prefs.alwaysOn.body':
    'Sign-in alerts, password and two-step changes, and other notices about your account always appear in Montra and are always emailed, because they protect your account. You choose everything else.',
  'notifications.prefs.alwaysOnShort': 'Always on in Montra and by email',
  'notifications.prefs.lockedChannel': 'Always on',
  'notifications.prefs.inAppHelp':
    'Turning off “In Montra” for a category files its new notifications straight into Archived, so nothing is lost.',
  'notifications.prefs.deviceHelp':
    'Browser and phone notifications only arrive where you’ve turned them on.',
  'notifications.prefs.digestOff':
    'Email timing per category: “Right away” sends each optional email on its own; a daily or weekly summary holds that category’s emails for the summary. Urgent emails are always sent right away.',
  'notifications.prefs.digestDaily':
    'Your account setting is a daily summary, so categories set to “With your account setting” wait for it. Choose a weekly summary for a category to hold its emails longer, or a daily one to keep them in the daily summary. Urgent emails are always sent right away.',
  'notifications.prefs.digestWeekly':
    'Your account setting is a weekly summary, so categories set to “With your account setting” wait for it. Choose a daily summary for a category to get its emails sooner. Urgent emails are always sent right away.',
  'notifications.prefs.groupRows':
    'Some groups have their own notification settings, which apply to those groups instead.',
  'notifications.prefs.emailTiming': 'Email timing',
  'notifications.prefs.save': 'Save preferences',
  'notifications.prefs.discard': 'Undo changes',
  'notifications.prefs.unsaved': {
    one: '{count} unsaved change',
    other: '{count} unsaved changes',
  },
  'notifications.prefs.saved': 'Notification preferences saved',
  'notifications.digest.title': 'Email summaries',
  'notifications.digest.description': 'Get optional emails one by one, or together in a summary.',
  'notifications.digest.legend': 'Optional emails',
  'notifications.digest.off': 'Send them as they happen',
  'notifications.digest.offHelp': 'Each optional email arrives on its own.',
  'notifications.digest.daily': 'Daily summary',
  'notifications.digest.dailyHelp': 'One email each morning, around 8:00, listing what happened.',
  'notifications.digest.weekly': 'Weekly summary',
  'notifications.digest.weeklyHelp': 'One email on Monday mornings, listing what happened.',
  'notifications.digest.always':
    'Security and account emails, and urgent ones, are always sent right away.',
  'notifications.digest.save': 'Save email setting',
  'notifications.digest.saved': 'Email summary setting saved',
  'notifications.quiet.title': 'Quiet hours',
  'notifications.quiet.description':
    'Browser, phone and email notifications wait until quiet hours end. They still appear in Montra, and security alerts and urgent notices always come through.',
  'notifications.quiet.enable': 'Pause notifications during quiet hours',
  'notifications.quiet.enableHelp': 'Times are in your time zone ({timeZone}).',
  'notifications.quiet.start': 'From',
  'notifications.quiet.end': 'Until',
  'notifications.quiet.timeInvalid': 'Enter a time like 22:00.',
  'notifications.quiet.sameTime': 'Choose an end time different from the start time.',
  'notifications.quiet.save': 'Save quiet hours',
  'notifications.quiet.saved': 'Quiet hours saved',
  'notifications.push.title': 'Browser notifications',
  'notifications.push.description':
    'Get notified in this browser even when Montra isn’t open. Notifications show a short summary, never amounts.',
  'notifications.push.checking': 'Checking this browser…',
  'notifications.push.on': 'On for this browser',
  'notifications.push.onHelp':
    'You’ll get a short notification here when something needs your attention.',
  'notifications.push.off': 'Off for this browser',
  'notifications.push.offHelp': 'Your browser will ask for your permission first.',
  'notifications.push.turnOn': 'Turn on browser notifications',
  'notifications.push.turnOff': 'Turn off for this browser',
  'notifications.push.turnedOn': 'Browser notifications are on for this browser',
  'notifications.push.turnedOff': 'Browser notifications are off for this browser',
  'notifications.push.unsupported.title': 'This browser can’t show notifications',
  'notifications.push.unsupported.body':
    'It doesn’t support notifications from websites, or they’re turned off. You’ll still find everything in your notifications in Montra.',
  'notifications.push.notConfigured.title': 'Browser notifications aren’t available on this server',
  'notifications.push.notConfigured.body':
    'This Montra server isn’t set up to send them. You’ll still find everything in your notifications in Montra, and by email if you choose.',
  'notifications.push.blocked.title': 'Notifications are blocked in this browser',
  'notifications.push.blocked.body':
    'To allow them, change the notification setting for this site in your browser, then reload this page.',
  'notifications.push.blockedNow':
    'Your browser blocked notifications for Montra. To allow them, change the notification setting for this site in your browser, then reload this page.',
  'notifications.push.dismissed':
    'You didn’t allow notifications, so nothing changed. You can try again any time.',
  'notifications.push.serviceUnsupported':
    'Montra can’t send notifications through this browser’s push service yet. Try another browser.',
  'notifications.push.workerFailed':
    'Montra couldn’t start notifications in this browser. Reload the page and try again.',
  'notifications.push.browserFailed':
    'This browser couldn’t set up notifications. Try again later.',
  'notifications.push.configError': 'We couldn’t check whether browser notifications are available',
  'notifications.push.reregister.title': 'This browser needs to be registered again',
  'notifications.push.reregister.body':
    'Browser notifications end with each sign-in, so a shared browser never keeps getting them after you sign out. Register this browser again to keep getting them here.',
  'notifications.push.reregister.stoppedBody':
    'The push service stopped delivering to this browser. Register it again to resume notifications here.',
  'notifications.push.reregister.action': 'Register this browser again',
  'notifications.push.sessionNote':
    'A browser stays registered until you sign out of it. After signing in again, register it again from this page.',
  'notifications.devices.title': 'Browsers and devices receiving notifications',
  'notifications.devices.description':
    'Everything registered on your account. Montra never shows their addresses or keys.',
  'notifications.devices.loading': 'Loading browsers and devices…',
  'notifications.devices.error': 'We couldn’t load your browsers and devices',
  'notifications.devices.empty': 'No browser or device is registered for notifications.',
  'notifications.devices.kind.webpush': 'Browser',
  'notifications.devices.kind.fcm': 'Phone app',
  'notifications.devices.thisBrowser': 'This browser',
  'notifications.devices.stopped': 'Stopped',
  'notifications.devices.stoppedHelp':
    'The push service stopped delivering to it. Register it again from that browser or device to resume.',
  'notifications.devices.added': 'Added {date}',
  'notifications.devices.lastUsed': 'Last notification {date}',
  'notifications.devices.neverUsed': 'No notifications sent yet',
  'notifications.devices.remove': 'Remove',
  'notifications.devices.removeFor': 'Remove {device}',
  'notifications.devices.removeTitle': 'Remove this browser or device?',
  'notifications.devices.removeBody':
    '{device} will stop getting notifications until it is registered again. Nothing else changes.',
  'notifications.devices.removeConfirm': 'Remove',
  'notifications.devices.removed': 'Removed. It won’t get notifications any more.',
  'notifications.unsubscribe.title': 'Unsubscribe from emails',
  'notifications.unsubscribe.confirm.category': 'Stop getting emails about {category}?',
  'notifications.unsubscribe.confirm.generic': 'Stop getting this kind of email?',
  'notifications.unsubscribe.confirm.action': 'Unsubscribe',
  'notifications.unsubscribe.stillSent':
    'Security and account emails, like sign-in alerts, are still sent because they protect your account.',
  'notifications.unsubscribe.manage': 'Manage notification settings',
  'notifications.unsubscribe.done.title': 'You’re unsubscribed',
  'notifications.unsubscribe.done.body':
    'You won’t get emails about {category} any more. You can turn them back on in your notification settings.',
  'notifications.unsubscribe.missing.title': 'This link is incomplete',
  'notifications.unsubscribe.missing.body':
    'Open the unsubscribe link from your email again, or change your email settings in Montra.',
  'notifications.unsubscribe.invalid.title': 'This link has expired or isn’t valid',
  'notifications.unsubscribe.invalid.body':
    'Unsubscribe links work for 60 days. You can still change your email settings in Montra.',
  'notifications.unsubscribe.alwaysOn.title': 'These emails can’t be turned off',
  'notifications.unsubscribe.alwaysOn.body':
    'Security and account emails, like sign-in alerts, protect your account, so Montra always sends them.',
  'notifications.unsubscribe.failed': 'We couldn’t unsubscribe you',
  'notifications.category.claims': 'Reimbursement claims',
  'notifications.categoryHelp.claims': 'A reminder when a claim has waited 30 days for money.',
} as const satisfies Record<string, Message>;

export default messages;
