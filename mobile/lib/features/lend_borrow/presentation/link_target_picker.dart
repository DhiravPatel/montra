import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/accounts/presentation/account_picker.dart';
import 'package:montra_mobile/features/lend_borrow/application/lend_borrow_providers.dart';

/// Where the user records their own side of a loan or a repayment: a new
/// lending transfer in one of their accounts, or one of their existing
/// transactions (for example a bank transfer imported from a statement),
/// which becomes a lending transfer. Exactly one is set.
typedef LinkTarget = ({String? accountId, String? transactionId});

enum _LinkKind { account, existing }

/// Asks how to record the user's side of IOU [iou] (or of [repaymentId]):
/// a new lending transfer in an account, or a transaction they already
/// have. Returns null when they cancel.
Future<LinkTarget?> showLinkTargetPicker(
  BuildContext context, {
  required IouDetailDto iou,
  String? repaymentId,
  String? title,
}) async {
  final AppLocalizations l10n = context.l10n;
  final _LinkKind? kind = await showOptionSheet<_LinkKind>(
    context,
    title: title ?? l10n.lbLinkAccountTitle,
    options: <SheetOption<_LinkKind>>[
      SheetOption<_LinkKind>(
        value: _LinkKind.account,
        label: l10n.lbLinkNewTransfer,
        subtitle: l10n.lbLinkNewTransferHelp,
        icon: Icons.account_balance_wallet_outlined,
      ),
      SheetOption<_LinkKind>(
        value: _LinkKind.existing,
        label: l10n.lbLinkExisting,
        subtitle: l10n.lbLinkExistingHelp,
        icon: Icons.receipt_long_outlined,
      ),
    ],
  );
  if (kind == null || !context.mounted) {
    return null;
  }
  if (kind == _LinkKind.account) {
    final AccountDto? account = await showAccountPicker(
      context,
      currency: iou.currency,
      title: l10n.lbLinkAccountTitle,
    );
    return account == null
        ? null
        : (accountId: account.id, transactionId: null);
  }
  final String? transactionId = await Navigator.of(context).push<String>(
    MaterialPageRoute<String>(
      fullscreenDialog: true,
      builder: (BuildContext _) =>
          LinkCandidatesScreen(iouId: iou.id, repaymentId: repaymentId),
    ),
  );
  return transactionId == null
      ? null
      : (accountId: null, transactionId: transactionId);
}

/// The user's own transactions that could stand for their side of a loan
/// (or of one repayment): exactly the amount, within 30 days of its date,
/// closest first. Choosing one returns its ID; it becomes a lending
/// transfer, never income or spending.
class LinkCandidatesScreen extends ConsumerWidget {
  /// Creates the screen for IOU [iouId] (and repayment [repaymentId]).
  const LinkCandidatesScreen({
    required this.iouId,
    this.repaymentId,
    super.key,
  });

  /// The IOU.
  final String iouId;

  /// The repayment, or null for the money given.
  final String? repaymentId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final LinkCandidatesKey key = (iouId: iouId, repaymentId: repaymentId);
    final AsyncValue<List<LendingCandidate>> candidates = ref.watch(
      linkCandidatesProvider(key),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.lbLinkExistingTitle)),
      body: AsyncValueView<List<LendingCandidate>>(
        value: candidates,
        onRetry: () => ref.invalidate(linkCandidatesProvider(key)),
        isEmpty: (List<LendingCandidate> l) => l.isEmpty,
        empty: MessageStateView(
          icon: Icons.search_off,
          title: l10n.lbLinkCandidatesEmptyTitle,
          body: l10n.lbLinkCandidatesEmptyBody,
        ),
        data: (List<LendingCandidate> list) => ListView(
          padding: const EdgeInsets.only(bottom: Insets.xl),
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Text(l10n.lbLinkExistingExplain),
            ),
            for (final LendingCandidate c in list) _CandidateTile(candidate: c),
          ],
        ),
      ),
    );
  }
}

class _CandidateTile extends StatelessWidget {
  const _CandidateTile({required this.candidate});

  final LendingCandidate candidate;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final LendingCandidate c = candidate;
    final String title = <String?>[
      c.description,
      c.merchantName,
    ].whereType<String>().where((String t) => t.trim().isNotEmpty).join(' · ');
    final String kind = c.typeValue == LendingCandidateType.expense
        ? l10n.lbLinkCandidateExpense
        : l10n.lbLinkCandidateIncome;
    return MergeSemantics(
      child: ListTile(
        title: Text(title.isEmpty ? c.accountName : title),
        subtitle: Text(
          <String>[
            c.accountName,
            LocalDates.display(c.localDate, locale: locale),
            kind,
          ].join(' · '),
        ),
        trailing: MoneyText(c.amount),
        onTap: () => Navigator.of(context).pop(c.transactionId),
      ),
    );
  }
}
