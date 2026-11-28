import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/cash_drawer/domain/cash_drawer_display.dart';

/// The notes and coins of a count: value × quantity = subtotal per line.
class CountLinesCard extends ConsumerWidget {
  /// Creates the card for [lines].
  const CountLinesCard({required this.lines, super.key});

  /// The counted lines.
  final List<CashCountLineDto> lines;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return SectionCard(
      title: l10n.cashDrawerCountDetailLines,
      children: <Widget>[
        if (lines.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.sm,
            ),
            child: Text(l10n.cashDrawerCountDetailNoLines),
          ),
        for (final CashCountLineDto line in lines)
          DetailRow(
            label: l10n.cashDrawerCountDetailLine(
              _lineName(context, ref, line),
              line.quantity,
            ),
            semanticsValue: formatMoney(context, ref, line.subtotal),
            child: MoneyText(line.subtotal),
          ),
        const SizedBox(height: Insets.sm),
      ],
    );
  }

  String _lineName(BuildContext context, WidgetRef ref, CashCountLineDto line) {
    final AppLocalizations l10n = context.l10n;
    final String value = formatMoney(context, ref, line.value);
    return line.kind == CashCountLineDtoKind.coin
        ? l10n.cashCounterCoinName(value)
        : l10n.cashCounterNoteName(value);
  }
}

/// The transactions recorded for a count: forgotten expenses or income,
/// forgotten ATM withdrawals (the cash side of a bank transfer) and the
/// unexplained adjustment. Each opens its transaction (or transfer).
class CountTransactionsCard extends ConsumerWidget {
  /// Creates the card for [transactions].
  const CountTransactionsCard({required this.transactions, super.key});

  /// The recorded transactions.
  final List<CashCountTransactionDto> transactions;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return SectionCard(
      title: l10n.cashDrawerCountDetailTransactions,
      children: <Widget>[
        if (transactions.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.sm,
            ),
            child: Text(l10n.cashDrawerCountDetailNoTransactions),
          ),
        for (final CashCountTransactionDto t in transactions)
          _tile(context, t, locale),
      ],
    );
  }

  Widget _tile(BuildContext context, CashCountTransactionDto t, String locale) {
    final AppLocalizations l10n = context.l10n;
    // With a description_code the description is only text the person
    // typed; without one, an older adjustment or ATM transfer carries the
    // server's English default text, which is not shown.
    final String? description =
        t.descriptionCode != null ||
            (t.role != CashCountTransactionDtoRole.unexplained &&
                t.typeValue != CashCountTransactionDtoType.transfer)
        ? t.description
        : null;
    final bool voided =
        t.status == CashCountTransactionDtoStatus.voided ||
        t.status == CashCountTransactionDtoStatus.reversed;
    final String? transferId = t.transferId;
    final String route =
        t.typeValue == CashCountTransactionDtoType.transfer &&
            transferId != null
        ? AppRoutes.transferDetail(transferId)
        : AppRoutes.transactionDetail(t.transactionId);
    return ListTile(
      minTileHeight: 56,
      title: Text(countTransactionLabel(l10n, t)),
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            <String>[
              LocalDates.display(t.localDate, locale: locale),
              ?description,
            ].join(' · '),
          ),
          if (voided)
            Padding(
              padding: const EdgeInsets.only(top: Insets.xs),
              child: StatusLabel(text: l10n.cashDrawerCountTxVoided),
            ),
        ],
      ),
      trailing: ConstrainedBox(
        constraints: BoxConstraints(
          maxWidth: MediaQuery.sizeOf(context).width * 0.4,
        ),
        child: MoneyText(
          t.amount,
          flow: t.direction == CashCountTransactionDtoDirection.outflow
              ? MoneyFlow.outflow
              : MoneyFlow.inflow,
          style: Theme.of(context).textTheme.titleMedium,
          textAlign: TextAlign.end,
        ),
      ),
      onTap: () => context.push(route),
    );
  }
}
