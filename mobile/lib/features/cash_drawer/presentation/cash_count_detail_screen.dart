import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/cash_drawer/application/cash_drawer_providers.dart';
import 'package:montra_mobile/features/cash_drawer/domain/cash_drawer_display.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/cash_count_screen.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/count_parts.dart';

/// One past count of a cash account: what was counted (value × quantity),
/// the total, what Montra expected and the difference, the status and what
/// was done, the transactions recorded for it and whether the balance
/// changed since. An open count can be resolved right here.
class CashCountDetailScreen extends ConsumerStatefulWidget {
  /// Creates the screen for count [countId] of cash account [accountId].
  const CashCountDetailScreen({
    required this.accountId,
    required this.countId,
    super.key,
  });

  /// The cash account in the location.
  final String accountId;

  /// The count.
  final String countId;

  @override
  ConsumerState<CashCountDetailScreen> createState() =>
      _CashCountDetailScreenState();
}

class _CashCountDetailScreenState extends ConsumerState<CashCountDetailScreen> {
  /// The count the resolve panel answered with, until the reload has it.
  CashCountDto? _local;

  CashCountDto? _latest(CashCountDto? fromServer) {
    final CashCountDto? local = _local;
    if (local == null || local.id != widget.countId) {
      return fromServer;
    }
    if (fromServer == null || local.version > fromServer.version) {
      return local;
    }
    return fromServer;
  }

  void _retry() => ref.invalidate(cashCountProvider(widget.countId));

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CashCountDto> value = ref.watch(
      cashCountProvider(widget.countId),
    );
    final CashCountDto? count = _latest(value.value);
    final Widget body;
    if (count != null && count.accountId != widget.accountId) {
      // A count of another account: the same answer as an unknown one.
      body = _notFound(context);
    } else if (count != null) {
      body = _CountDetail(
        count: count,
        onResolved: (CashCountDto next) => setState(() => _local = next),
      );
    } else if (value.hasError && !value.isLoading) {
      body = isDrawerNotFound(value.error!)
          ? _notFound(context)
          : ErrorStateView(error: value.error!, onRetry: _retry);
    } else {
      body = LoadingStateView(label: l10n.cashDrawerCountDetailLoading);
    }
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.cashDrawerCountDetailTitle),
        bottom: value.isLoading && value.hasValue
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
      ),
      body: body,
    );
  }

  Widget _notFound(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return MessageStateView(
      icon: Icons.receipt_long_outlined,
      title: l10n.cashDrawerCountDetailNotFound,
      body: l10n.cashDrawerCountDetailNotFoundBody,
      action: FilledButton(
        onPressed: () => context.go(AppRoutes.cashDrawer(widget.accountId)),
        child: Text(l10n.cashDrawerResultToDrawer),
      ),
    );
  }
}

class _CountDetail extends ConsumerWidget {
  const _CountDetail({required this.count, required this.onResolved});

  final CashCountDto count;
  final ValueChanged<CashCountDto> onResolved;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String? envelopeName = count.envelopeName;
    final CashCountDtoResolution? resolution = count.resolution;
    final String? note = count.note;
    final Money? openDifference = count.openDifference;
    final bool open = count.status == CashCountDtoStatus.open;
    return ListView(
      padding: const EdgeInsets.all(Insets.md),
      children: <Widget>[
        if (count.balanceChangedSince) ...<Widget>[
          NoticeBanner(
            key: const ValueKey<String>('count-changed-since'),
            message: <String>[
              l10n.cashDrawerHistoryChangedSince,
              if (count.changedBy case final Money by)
                l10n.cashDrawerHistoryChangedBy(formatMoney(context, ref, by)),
            ].join(' '),
          ),
          const SizedBox(height: Insets.md),
        ],
        SectionCard(
          key: const ValueKey<String>('count-summary'),
          children: <Widget>[
            DetailRow(
              label: l10n.cashDrawerCountDetailWhen,
              value: formatDateTime(count.countedAt, locale: locale),
            ),
            if (envelopeName != null)
              DetailRow(
                label: l10n.cashDrawerEnvelopeLabel,
                value: envelopeName,
              ),
            DetailRow(
              label: l10n.cashDrawerCountDetailStatus,
              semanticsValue: countStatusLabel(l10n, count.status.json),
              child: StatusLabel(
                text: countStatusLabel(l10n, count.status.json),
                tone: countStatusTone(count.status.json),
              ),
            ),
            if (resolution != null)
              DetailRow(
                label: l10n.cashDrawerCountDetailResolution,
                value: countResolutionLabel(l10n, resolution),
              ),
            if (note != null && note.isNotEmpty)
              DetailRow(label: l10n.cashDrawerCountDetailNote, value: note),
          ],
        ),
        const SizedBox(height: Insets.md),
        SectionCard(
          key: const ValueKey<String>('count-figures'),
          children: <Widget>[
            DetailRow(
              label: l10n.cashDrawerResultCounted,
              semanticsValue: formatMoney(context, ref, count.total),
              child: MoneyText(count.total),
            ),
            DetailRow(
              label: envelopeName == null
                  ? l10n.cashDrawerResultExpected
                  : l10n.cashDrawerResultExpectedEnvelope(envelopeName),
              semanticsValue: formatMoney(context, ref, count.expected),
              child: MoneyText(count.expected),
            ),
            DetailRow(
              label: l10n.cashDrawerResultDifference,
              semanticsValue: formatMoney(context, ref, count.difference),
              child: MoneyText(count.difference),
            ),
            if (!open && openDifference != null)
              DetailRow(
                label: l10n.cashDrawerCountDetailOpenDifference,
                semanticsValue: formatMoney(context, ref, openDifference),
                child: MoneyText(openDifference),
              ),
          ],
        ),
        const SizedBox(height: Insets.md),
        if (open) ...<Widget>[
          ResolvePanel(
            key: ValueKey<String>('resolve-${count.id}'),
            count: count,
            onResolved: onResolved,
          ),
          const SizedBox(height: Insets.md),
        ],
        CountLinesCard(
          key: const ValueKey<String>('count-lines'),
          lines: count.lines,
        ),
        const SizedBox(height: Insets.md),
        CountTransactionsCard(
          key: const ValueKey<String>('count-transactions'),
          transactions: count.transactions,
        ),
        const SizedBox(height: Insets.lg),
      ],
    );
  }
}
