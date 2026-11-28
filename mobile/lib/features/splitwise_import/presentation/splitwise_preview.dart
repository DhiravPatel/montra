import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/splitwise_import/domain/splitwise_import_display.dart';

/// The preview of an import (live while a draft, frozen once imported):
/// counts, dates and currencies, every member's rebuilt balance against
/// the file's Total balance row per currency, the change to each group
/// balance and the rows that will be skipped, with their reasons. Every
/// figure is the server's; nothing is recomputed here.
class SplitwisePreviewView extends StatelessWidget {
  /// Creates the preview of [preview].
  const SplitwisePreviewView({
    required this.preview,
    required this.names,
    super.key,
  });

  /// The server's preview.
  final SplitwisePreviewDto preview;

  /// Current member names by user ID (the Splitwise name is shown when a
  /// row is not mapped).
  final Map<String, String> names;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        SplitwiseSummaryCard(preview: preview),
        if (preview.netExpenses > 0) ...<Widget>[
          const SizedBox(height: Insets.sm),
          NoticeBanner(message: l10n.swiNetExplain),
        ],
        const SizedBox(height: Insets.md),
        NoticeBanner(
          tone: preview.balanced ? NoticeTone.success : NoticeTone.error,
          message: preview.balanced ? l10n.swiBalanced : l10n.swiNotBalanced,
        ),
        for (final SplitwiseCurrencyCheckDto check
            in preview.checks) ...<Widget>[
          const SizedBox(height: Insets.md),
          SplitwiseCheckCard(check: check, names: names),
        ],
        if (preview.groupChange.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          _GroupChangeCard(preview: preview, names: names),
        ],
        if (preview.skippedCount > 0) ...<Widget>[
          const SizedBox(height: Insets.md),
          _SkippedCard(preview: preview),
        ],
      ],
    );
  }
}

/// Counts, dates and currencies of an import.
class SplitwiseSummaryCard extends StatelessWidget {
  /// Creates the card.
  const SplitwiseSummaryCard({required this.preview, super.key});

  /// The server's preview.
  final SplitwisePreviewDto preview;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String? from = preview.dateFrom;
    final String? to = preview.dateTo;
    return SectionCard(
      title: l10n.swiSummaryTitle,
      children: <Widget>[
        DetailRow(label: l10n.swiPreviewExpenses, value: '${preview.expenses}'),
        if (preview.netExpenses > 0)
          DetailRow(
            label: l10n.swiPreviewNetExpenses,
            value: '${preview.netExpenses}',
          ),
        DetailRow(label: l10n.swiPreviewPayments, value: '${preview.payments}'),
        if (preview.alreadyImported > 0)
          DetailRow(
            label: l10n.swiPreviewAlready,
            value: '${preview.alreadyImported}',
          ),
        DetailRow(
          label: l10n.swiPreviewSkipped,
          value: '${preview.skippedCount}',
        ),
        if (from != null && to != null)
          DetailRow(
            label: l10n.swiPreviewDates,
            value: LocalDates.displayRange(from, to, locale: locale),
          ),
        if (preview.currencies.isNotEmpty)
          DetailRow(
            label: l10n.swiPreviewCurrencies,
            value: preview.currencies.join(', '),
          ),
        DetailRow(
          label: l10n.swiPreviewGroupCurrency,
          value: preview.groupCurrency,
        ),
      ],
    );
  }
}

/// One currency's comparison: per member, the imported balance, the file's
/// Total balance, the difference and whether they are equal. Rows wrap
/// instead of forming columns, so they stay readable at large text sizes.
class SplitwiseCheckCard extends ConsumerWidget {
  /// Creates the card.
  const SplitwiseCheckCard({
    required this.check,
    required this.names,
    super.key,
  });

  /// The currency's check.
  final SplitwiseCurrencyCheckDto check;

  /// Current member names by user ID.
  final Map<String, String> names;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    return SectionCard(
      title: l10n.swiChecksTitle(check.currency),
      children: <Widget>[
        if (check.missingTotal)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.xs,
            ),
            child: NoticeBanner(
              tone: NoticeTone.error,
              message: l10n.swiMissingTotal(check.currency),
            ),
          ),
        for (final SplitwiseMemberCheckDto m in check.members)
          Builder(
            builder: (BuildContext context) {
              final String name = names[m.userId] ?? m.name;
              final String status = m.equal ? l10n.swiEqual : l10n.swiNotEqual;
              final String imported = formatMoney(context, ref, m.imported);
              final String total = formatMoney(context, ref, m.fileTotal);
              final String difference = formatMoney(context, ref, m.difference);
              return Semantics(
                container: true,
                label: l10n.swiMemberCheckSemantics(
                  name,
                  imported,
                  total,
                  difference,
                  status,
                ),
                excludeSemantics: true,
                child: Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: Insets.md,
                    vertical: Insets.sm,
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Wrap(
                        spacing: Insets.sm,
                        runSpacing: Insets.xs,
                        crossAxisAlignment: WrapCrossAlignment.center,
                        children: <Widget>[
                          Text(name, style: theme.textTheme.titleSmall),
                          StatusLabel(
                            text: status,
                            tone: m.equal
                                ? StatusTone.positive
                                : StatusTone.caution,
                          ),
                        ],
                      ),
                      const SizedBox(height: Insets.xs),
                      Wrap(
                        spacing: Insets.md,
                        runSpacing: Insets.xs,
                        children: <Widget>[
                          Text('${l10n.swiColImported}: $imported'),
                          Text('${l10n.swiColFileTotal}: $total'),
                          Text('${l10n.swiColDifference}: $difference'),
                        ],
                      ),
                    ],
                  ),
                ),
              );
            },
          ),
      ],
    );
  }
}

class _GroupChangeCard extends ConsumerWidget {
  const _GroupChangeCard({required this.preview, required this.names});

  final SplitwisePreviewDto preview;
  final Map<String, String> names;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return SectionCard(
      title: l10n.swiGroupChangeTitle,
      children: <Widget>[
        for (final SplitwiseMemberChangeDto c in preview.groupChange)
          DetailRow(
            label: names[c.userId] ?? c.name,
            value: c.change.amountMinor > 0
                ? l10n.swiGroupChangeOwed(
                    formatMoney(context, ref, unsignedMoney(c.change)),
                  )
                : c.change.amountMinor < 0
                ? l10n.swiGroupChangeOwes(
                    formatMoney(context, ref, unsignedMoney(c.change)),
                  )
                : l10n.swiGroupChangeNone,
          ),
      ],
    );
  }
}

class _SkippedCard extends StatefulWidget {
  const _SkippedCard({required this.preview});

  final SplitwisePreviewDto preview;

  @override
  State<_SkippedCard> createState() => _SkippedCardState();
}

class _SkippedCardState extends State<_SkippedCard> {
  static const int _initial = 10;
  bool _all = false;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final SplitwisePreviewDto p = widget.preview;
    final List<SplitwiseSkippedRowDto> rows = _all
        ? p.skipped
        : p.skipped.take(_initial).toList();
    final int unlisted = p.skippedCount - p.skipped.length;
    return SectionCard(
      title: l10n.swiSkippedTitle(p.skippedCount),
      children: <Widget>[
        for (final SplitwiseSkippedRowDto r in rows)
          ListTile(
            dense: true,
            title: Text(l10n.swiSkippedLine(r.line, r.description)),
            subtitle: Text(splitwiseSkipReason(l10n, r.reason)),
          ),
        if (!_all && p.skipped.length > _initial)
          Align(
            alignment: AlignmentDirectional.centerStart,
            child: TextButton(
              onPressed: () => setState(() => _all = true),
              child: Text(l10n.swiShowAll),
            ),
          ),
        if (unlisted > 0)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(l10n.swiSkippedMore(unlisted)),
          ),
      ],
    );
  }
}
